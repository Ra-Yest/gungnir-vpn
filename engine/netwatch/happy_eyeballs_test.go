package netwatch

import (
	"context"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

type stubDoHResolver struct {
	calls atomic.Int32
	fn    func(context.Context, string) ([]netip.Addr, error)
}

func (s *stubDoHResolver) Resolve(ctx context.Context, host string) ([]netip.Addr, error) {
	s.calls.Add(1)
	return s.fn(ctx, host)
}

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

func TestHappyEyeballsStartsDoHAt800msAndAcceptsFirstValid(t *testing.T) {
	directRelease := make(chan struct{})
	defer close(directRelease)

	var directCanceled atomic.Bool
	directSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
			directCanceled.Store(true)
		case <-directRelease:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer directSrv.Close()

	var capturedHost string
	dohTarget := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedHost = r.Host
		_, _ = w.Write([]byte("sub-via-doh"))
	}))
	defer dohTarget.Close()

	targetURL, _ := url.Parse(dohTarget.URL)
	directURL, _ := url.Parse(directSrv.URL)
	resolver := &stubDoHResolver{fn: func(_ context.Context, host string) ([]netip.Addr, error) {
		if host != "example.com" {
			t.Fatalf("unexpected host: %q", host)
		}
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	}}
	directClient := &http.Client{
		Transport: roundTripFunc(func(r *http.Request) (*http.Response, error) {
			cloned := r.Clone(r.Context())
			cloned.URL.Scheme, cloned.URL.Host, cloned.RequestURI = "https", directURL.Host, ""
			return directSrv.Client().Transport.RoundTrip(cloned)
		}),
		Timeout: 5 * time.Second,
	}
	fetcher := NewSubscriptionFetcher(FetcherConfig{
		DirectClient: directClient, DoHBaseTransport: dohTarget.Client().Transport.(*http.Transport).Clone(), DoHResolver: resolver,
	})

	start := time.Now()
	res, err := fetcher.Fetch(context.Background(), FetchRequest{
		URL: "https://example.com:" + targetURL.Port() + "/sub/token", ConnectionState: rpc.ConnectionStateIdle,
	})
	if err != nil || time.Since(start) < 750*time.Millisecond {
		t.Fatalf("Fetch failed or too fast: err=%v elapsed=%v", err, time.Since(start))
	}
	if res.Route != RouteDoH || !res.FallbackUsed || res.ResolvedIP != "127.0.0.1" || string(res.Body) != "sub-via-doh" ||
		capturedHost != "example.com:"+targetURL.Port() || resolver.calls.Load() != 1 {
		t.Fatalf("unexpected DoH result: %+v host=%q calls=%d", res, capturedHost, resolver.calls.Load())
	}
	for deadline := time.Now().Add(500 * time.Millisecond); !directCanceled.Load() && time.Now().Before(deadline); {
		time.Sleep(5 * time.Millisecond)
	}
	if !directCanceled.Load() {
		t.Fatal("expected losing direct request context to be canceled")
	}
}

func TestHappyEyeballsDirectWinsBeforeDelayAndEarlyFailureTriggersDoH(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("fast-direct")) }))
	defer srv.Close()

	resolver := &stubDoHResolver{fn: func(_ context.Context, _ string) ([]netip.Addr, error) {
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	}}
	fetcher := NewSubscriptionFetcher(FetcherConfig{DirectClient: srv.Client(), DoHResolver: resolver, DoHDelay: 800 * time.Millisecond})
	res, err := fetcher.Fetch(context.Background(), FetchRequest{URL: srv.URL + "/sub"})
	if err != nil || res.Route != RouteDirect || res.FallbackUsed || resolver.calls.Load() != 0 {
		t.Fatalf("unexpected early direct result: res=%+v err=%v calls=%d", res, err, resolver.calls.Load())
	}

	parsed, _ := url.Parse(srv.URL)
	fetcher2 := NewSubscriptionFetcher(FetcherConfig{
		DirectClient:     &http.Client{Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) { return nil, errors.New("ECONNREFUSED") })},
		DoHBaseTransport: srv.Client().Transport.(*http.Transport).Clone(),
		DoHResolver:      resolver, DoHDelay: 800 * time.Millisecond,
	})
	start := time.Now()
	res2, err := fetcher2.Fetch(context.Background(), FetchRequest{URL: "https://example.com:" + parsed.Port() + "/sub"})
	if err != nil || time.Since(start) >= 500*time.Millisecond || res2.Route != RouteDoH || !res2.FallbackUsed {
		t.Fatalf("unexpected early-error fallback: res=%+v err=%v elapsed=%v", res2, err, time.Since(start))
	}
}

func TestHappyEyeballsVPNFirstAndFallback(t *testing.T) {
	var vpnHits, directHits atomic.Int32
	vpnSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { vpnHits.Add(1); _, _ = w.Write([]byte("from-vpn")) }))
	defer vpnSrv.Close()
	directSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { directHits.Add(1); _, _ = w.Write([]byte("from-direct")) }))
	defer directSrv.Close()

	unusedResolver := &stubDoHResolver{fn: func(_ context.Context, _ string) ([]netip.Addr, error) { return nil, errors.New("unused") }}
	fetcher := NewSubscriptionFetcher(FetcherConfig{VPNClient: vpnSrv.Client(), DirectClient: directSrv.Client(), DoHResolver: unusedResolver})
	res, err := fetcher.Fetch(context.Background(), FetchRequest{URL: vpnSrv.URL + "/sub", ConnectionState: rpc.ConnectionStateConnectedVerified})
	if err != nil || res.Route != RouteVPN || res.FallbackUsed || string(res.Body) != "from-vpn" || vpnHits.Load() != 1 || directHits.Load() != 0 {
		t.Fatalf("unexpected VPN-first result: res=%+v err=%v hits=%d/%d", res, err, vpnHits.Load(), directHits.Load())
	}

	fetcherFallback := NewSubscriptionFetcher(FetcherConfig{
		VPNClient:    &http.Client{Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) { return nil, errors.New("vpn broken") })},
		DirectClient: directSrv.Client(), DoHResolver: unusedResolver,
	})
	res2, err := fetcherFallback.Fetch(context.Background(), FetchRequest{URL: directSrv.URL + "/sub", ConnectionState: rpc.ConnectionStateConnectedVerified})
	if err != nil || res2.Route != RouteDirect || !res2.FallbackUsed || string(res2.Body) != "from-direct" {
		t.Fatalf("unexpected VPN fallback result: res=%+v err=%v", res2, err)
	}
}

func TestSubscriptionFetcherCachingHeadersAndHTTP404HWID(t *testing.T) {
	const payload, expectedETag, expectedLM = "vless://uuid@example.com:443", `"sub-etag-42"`, "Wed, 21 Oct 2026 07:28:00 GMT"
	var sawINM, sawIMS string
	var mode atomic.Int32
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		sawINM, sawIMS = r.Header.Get("If-None-Match"), r.Header.Get("If-Modified-Since")
		switch mode.Load() {
		case 0:
			w.Header().Set("ETag", expectedETag)
			w.Header().Set("Last-Modified", expectedLM)
			w.Header().Set("Date", "Sat, 21 Nov 2026 12:00:00 GMT")
			_, _ = w.Write([]byte(payload))
		case 1:
			w.Header().Set("ETag", expectedETag)
			w.WriteHeader(http.StatusNotModified)
		case 2:
			w.Header().Set("X-Hwid-Active", "true")
			w.Header().Set("X-Hwid-Limit", "3")
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	fetcher := NewSubscriptionFetcher(FetcherConfig{DirectClient: srv.Client()})
	res1, err := fetcher.Fetch(context.Background(), FetchRequest{URL: srv.URL + "/sub"})
	wantSum := sha256.Sum256([]byte(payload))
	wantHex := hex.EncodeToString(wantSum[:])
	if err != nil || res1.ETag != expectedETag || res1.LastModified != expectedLM || res1.BodySHA256 != wantHex || res1.ServerDate == nil {
		t.Fatalf("unexpected initial fetch: res=%+v err=%v", res1, err)
	}

	mode.Store(1)
	res2, err := fetcher.Fetch(context.Background(), FetchRequest{URL: srv.URL + "/sub", ETag: res1.ETag, LastModified: res1.LastModified, PreviousBodySHA256: res1.BodySHA256})
	if err != nil || sawINM != expectedETag || sawIMS != expectedLM || !res2.NotModified || !res2.BodyUnchanged || res2.BodySHA256 != wantHex {
		t.Fatalf("unexpected 304 result: res=%+v err=%v inm=%q ims=%q", res2, err, sawINM, sawIMS)
	}

	mode.Store(0)
	res3, err := fetcher.Fetch(context.Background(), FetchRequest{URL: srv.URL + "/sub", PreviousBodySHA256: res1.BodySHA256})
	if err != nil || res3.NotModified || !res3.BodyUnchanged {
		t.Fatalf("expected BodyUnchanged on identical 200 body: res=%+v err=%v", res3, err)
	}

	mode.Store(2)
	res4, err := fetcher.Fetch(context.Background(), FetchRequest{URL: srv.URL + "/sub"})
	if err != nil || res4.StatusCode != http.StatusNotFound || res4.Headers.Get("X-Hwid-Limit") != "3" {
		t.Fatalf("unexpected 404 HWID result: res=%+v err=%v", res4, err)
	}
}

func TestHTTPDoHResolverRFC8484WireFormat(t *testing.T) {
	dohSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqBytes, err := io.ReadAll(r.Body)
		if r.Header.Get("Content-Type") != "application/dns-message" || err != nil || len(reqBytes) < 17 {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		qtype := binary.BigEndian.Uint16(reqBytes[len(reqBytes)-4 : len(reqBytes)-2])
		resp := append([]byte(nil), reqBytes...)
		resp[2], resp[3] = 0x81, 0x80
		binary.BigEndian.PutUint16(resp[6:8], 1)
		ans := []byte{0xC0, 0x0C, 0x00, byte(qtype), 0x00, 0x01, 0x00, 0x00, 0x00, 0x3C}
		if qtype == 1 {
			ans = append(ans, 0x00, 0x04, 93, 184, 216, 34)
		} else {
			v6 := netip.MustParseAddr("2606:2800:220:1:248:1893:25c8:1946").As16()
			ans = append(append(ans, 0x00, 0x10), v6[:]...)
		}
		w.Header().Set("Content-Type", "application/dns-message")
		_, _ = w.Write(append(resp, ans...))
	}))
	defer dohSrv.Close()
	defer dohSrv.Client().CloseIdleConnections()

	addrs, err := NewHTTPDoHResolver([]string{dohSrv.URL}, dohSrv.Client()).Resolve(context.Background(), "example.com")
	if err != nil || len(addrs) != 2 || addrs[0].String() != "93.184.216.34" || addrs[1].String() != "2606:2800:220:1:248:1893:25c8:1946" {
		t.Fatalf("unexpected DoH resolution: addrs=%+v err=%v", addrs, err)
	}
}

func TestUpdateIntervalJitterAndSchemeValidation(t *testing.T) {
	base, override := 10*time.Hour, int64(6)
	if ApplyUpdateJitter(base, 0.0) != 9*time.Hour || ApplyUpdateJitter(base, 0.5) != 10*time.Hour || ApplyUpdateJitter(base, 1.0) != 11*time.Hour {
		t.Fatal("unexpected jitter output")
	}
	if got := ComputeUpdateInterval(12, &override, func() float64 { return 1.0 }); got != 6*time.Hour+36*time.Minute {
		t.Fatalf("expected 6h36m, got %v", got)
	}
	if BackoffDelay(0, time.Minute, 10*time.Minute) != time.Minute || BackoffDelay(3, time.Minute, 10*time.Minute) != 8*time.Minute || BackoffDelay(5, time.Minute, 10*time.Minute) != 10*time.Minute {
		t.Fatal("unexpected backoff sequence")
	}
	if _, err := ValidateSubscriptionURL("http://example.com/sub", false); err == nil {
		t.Fatal("expected http:// rejection")
	}
	if _, err := ValidateSubscriptionURL("https://user@evil.example/sub", false); err == nil {
		t.Fatal("expected userinfo rejection")
	}
	if u, err := ValidateSubscriptionURL("https://example.com/sub", false); err != nil || !strings.EqualFold(u.Scheme, "https") {
		t.Fatalf("expected valid https URL, got u=%v err=%v", u, err)
	}
}
