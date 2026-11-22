package netwatch

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"errors"
	"math/big"
	"net"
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

func newHostTLSServer(t *testing.T, dnsName string, handler http.Handler) *httptest.Server {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey: %v", err)
	}
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(1),
		Subject:      pkix.Name{CommonName: dnsName},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(time.Hour),
		KeyUsage:     x509.KeyUsageKeyEncipherment | x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
		DNSNames:     []string{dnsName},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	if err != nil {
		t.Fatalf("CreateCertificate: %v", err)
	}
	srv := httptest.NewUnstartedServer(handler)
	srv.TLS = &tls.Config{
		Certificates: []tls.Certificate{{Certificate: [][]byte{der}, PrivateKey: key}},
	}
	srv.StartTLS()
	t.Cleanup(srv.Close)
	return srv
}

func TestSubscriptionFetcherRejectsUnsafeRedirects(t *testing.T) {
	var httpTargetHits atomic.Int32
	plainSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		httpTargetHits.Add(1)
		_, _ = w.Write([]byte("insecure"))
	}))
	defer plainSrv.Close()

	redirectToHTTP := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, plainSrv.URL+"/leak", http.StatusFound)
	}))
	defer redirectToHTTP.Close()

	redirectToUserinfo := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, _ := url.Parse(redirectToHTTP.URL)
		http.Redirect(w, r, "https://secret:token@"+u.Host+"/leak", http.StatusMovedPermanently)
	}))
	defer redirectToUserinfo.Close()

	for _, tc := range []struct {
		name string
		srv  *httptest.Server
	}{
		{name: "downgrade_http", srv: redirectToHTTP},
		{name: "userinfo", srv: redirectToUserinfo},
	} {
		t.Run(tc.name+"_direct", func(t *testing.T) {
			fetcher := NewSubscriptionFetcher(FetcherConfig{
				DirectClient: tc.srv.Client(),
				DoHResolver:  &stubDoHResolver{fn: func(_ context.Context, _ string) ([]netip.Addr, error) { return nil, errors.New("no doh") }},
			})
			if _, err := fetcher.Fetch(context.Background(), FetchRequest{URL: tc.srv.URL + "/sub"}); err == nil {
				t.Fatal("expected unsafe redirect to be rejected on direct route")
			}
		})
		t.Run(tc.name+"_vpn", func(t *testing.T) {
			fetcher := NewSubscriptionFetcher(FetcherConfig{
				VPNClient:    tc.srv.Client(),
				DirectClient: tc.srv.Client(),
				DoHResolver:  &stubDoHResolver{fn: func(_ context.Context, _ string) ([]netip.Addr, error) { return nil, errors.New("no doh") }},
			})
			if _, err := fetcher.Fetch(context.Background(), FetchRequest{
				URL:             tc.srv.URL + "/sub",
				ConnectionState: rpc.ConnectionStateConnectedVerified,
			}); err == nil {
				t.Fatal("expected unsafe redirect to be rejected on VPN route")
			}
		})
	}

	// Verify RouteDoH also rejects http:// redirect targets.
	u, _ := url.Parse(redirectToHTTP.URL)
	fetcherDoH := NewSubscriptionFetcher(FetcherConfig{
		DirectClient:     &http.Client{Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) { return nil, errors.New("direct blocked") })},
		DoHBaseTransport: redirectToHTTP.Client().Transport.(*http.Transport).Clone(),
		DoHResolver:      &stubDoHResolver{fn: func(_ context.Context, _ string) ([]netip.Addr, error) { return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil }},
	})
	if _, err := fetcherDoH.Fetch(context.Background(), FetchRequest{URL: "https://example.com:" + u.Port() + "/sub"}); err == nil {
		t.Fatal("expected unsafe redirect to be rejected on DoH route")
	}
	if httpTargetHits.Load() != 0 {
		t.Fatalf("expected insecure redirect target never to be contacted, got %d hits", httpTargetHits.Load())
	}
}

func TestDoHRedirectToDifferentHTTPSHostAndRelativeRedirect(t *testing.T) {
	var seenSNI atomic.Value
	var seenHost atomic.Value
	targetSrv := newHostTLSServer(t, "cdn.other.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.TLS != nil {
			seenSNI.Store(r.TLS.ServerName)
		}
		seenHost.Store(r.Host)
		_, _ = w.Write([]byte("final-cdn-payload"))
	}))
	targetURL, _ := url.Parse(targetSrv.URL)

	var originRedirectedHost atomic.Value
	originSrv := newHostTLSServer(t, "sub.origin.example", http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/start":
			http.Redirect(w, r, "/step2", http.StatusFound)
		case "/step2":
			originRedirectedHost.Store(r.Host)
			http.Redirect(w, r, "https://cdn.other.example:"+targetURL.Port()+"/final", http.StatusFound)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	originURL, _ := url.Parse(originSrv.URL)

	combinedPool := x509.NewCertPool()
	for _, certBytes := range [][]byte{originSrv.TLS.Certificates[0].Certificate[0], targetSrv.TLS.Certificates[0].Certificate[0]} {
		c, err := x509.ParseCertificate(certBytes)
		if err != nil {
			t.Fatalf("ParseCertificate: %v", err)
		}
		combinedPool.AddCert(c)
	}

	var openConns atomic.Int32
	var closedConns atomic.Int32
	trackConnState := func(srv *httptest.Server) {
		srv.Config.ConnState = func(_ net.Conn, state http.ConnState) {
			switch state {
			case http.StateNew:
				openConns.Add(1)
			case http.StateClosed:
				closedConns.Add(1)
			}
		}
	}
	trackConnState(originSrv)
	trackConnState(targetSrv)

	dialer := &net.Dialer{Timeout: 2 * time.Second}
	dohBase := &http.Transport{
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: combinedPool},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			if strings.EqualFold(addr, "cdn.other.example:"+targetURL.Port()) {
				addr = targetURL.Host
			}
			return dialer.DialContext(ctx, network, addr)
		},
	}

	fetcher := NewSubscriptionFetcher(FetcherConfig{
		DirectClient:     &http.Client{Transport: roundTripFunc(func(_ *http.Request) (*http.Response, error) { return nil, errors.New("direct failed") })},
		DoHBaseTransport: dohBase,
		DoHResolver: &stubDoHResolver{fn: func(_ context.Context, host string) ([]netip.Addr, error) {
			if host != "sub.origin.example" {
				return nil, errors.New("unexpected host")
			}
			return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
		}},
	})

	res, err := fetcher.Fetch(context.Background(), FetchRequest{
		URL: "https://sub.origin.example:" + originURL.Port() + "/start",
	})
	if err != nil {
		t.Fatalf("DoH cross-host redirect failed: %v", err)
	}
	if string(res.Body) != "final-cdn-payload" || res.Route != RouteDoH || !res.FallbackUsed {
		t.Fatalf("unexpected fetch result: %+v", res)
	}
	if got := originRedirectedHost.Load(); got != "sub.origin.example:"+originURL.Port() {
		t.Fatalf("relative redirect did not preserve Host header: got %v", got)
	}
	if got := seenSNI.Load(); got != "cdn.other.example" {
		t.Fatalf("expected redirected SNI cdn.other.example, got %v", got)
	}
	if got := seenHost.Load(); got != "cdn.other.example:"+targetURL.Port() {
		t.Fatalf("expected redirected Host cdn.other.example:%s, got %v", targetURL.Port(), got)
	}

	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) && closedConns.Load() < openConns.Load() {
		time.Sleep(10 * time.Millisecond)
	}
	if openConns.Load() == 0 || closedConns.Load() < openConns.Load() {
		t.Fatalf("expected ephemeral DoH connections to close immediately: opened=%d closed=%d", openConns.Load(), closedConns.Load())
	}
}
