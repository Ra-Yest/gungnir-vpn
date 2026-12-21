package netwatch

import (
	"context"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
)

type fakeProbe struct {
	mu   sync.Mutex
	snap NetworkSnapshot
	err  error
}

func (p *fakeProbe) set(snap NetworkSnapshot) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.snap = snap
}

func (p *fakeProbe) Snapshot(_ context.Context) (NetworkSnapshot, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.err != nil {
		return NetworkSnapshot{}, p.err
	}
	return cloneSnapshot(p.snap), nil
}

type fakeWatcher struct {
	mu      sync.Mutex
	started bool
	closed  bool
	signal  func(string)
	onStart func()
}

func (w *fakeWatcher) Start(_ context.Context, signal func(string)) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.onStart != nil {
		w.onStart()
	}
	w.signal = signal
	w.started = true
	return nil
}

func (w *fakeWatcher) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closed = true
	return nil
}

func TestComputeFingerprintDeterminismAndSSIDExclusion(t *testing.T) {
	t.Parallel()

	base := ComputeFingerprint(FingerprintInput{
		Transport:     enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI,
		InterfaceName: "Wi-Fi",
		GatewayIPs:    []string{"192.168.1.1", "fe80::1"},
		DNSServers:    []string{"8.8.8.8", "1.1.1.1", "8.8.8.8"},
		SSIDHint:      "Home-5G",
		CountryCode:   "ru",
		ASN:           "as12345",
	})

	reorderedAndDifferentSSID := ComputeFingerprint(FingerprintInput{
		Transport:     enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI,
		InterfaceName: "WLAN-Adapter-2",
		GatewayIPs:    []string{"fe80::1", "::ffff:192.168.1.1"},
		DNSServers:    []string{"1.1.1.1", "8.8.8.8"},
		SSIDHint:      "CoffeeShop-Free",
		CountryCode:   "RU",
		ASN:           "AS12345",
	})

	if base.FingerprintID != reorderedAndDifferentSSID.FingerprintID {
		t.Fatalf("expected identical fingerprint ID regardless of SSID, iface name, or IP order: %q vs %q",
			base.FingerprintID, reorderedAndDifferentSSID.FingerprintID)
	}
	if base.ToProto().GetSsidHint() != "Home-5G" {
		t.Fatalf("expected SSIDHint preserved for UI display, got %q", base.ToProto().GetSsidHint())
	}

	diffTransport := ComputeFingerprint(FingerprintInput{
		Transport:   enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_ETHERNET,
		GatewayIPs:  []string{"192.168.1.1", "fe80::1"},
		DNSServers:  []string{"1.1.1.1", "8.8.8.8"},
		CountryCode: "RU",
		ASN:         "AS12345",
	})
	if diffTransport.FingerprintID == base.FingerprintID {
		t.Fatalf("expected different fingerprint ID when transport changes")
	}

	diffDNS := ComputeFingerprint(FingerprintInput{
		Transport:   enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI,
		GatewayIPs:  []string{"192.168.1.1", "fe80::1"},
		DNSServers:  []string{"9.9.9.9"},
		CountryCode: "RU",
		ASN:         "AS12345",
	})
	if diffDNS.FingerprintID == base.FingerprintID {
		t.Fatalf("expected different fingerprint ID when DNS changes")
	}

	diffGeo := ComputeFingerprint(FingerprintInput{
		Transport:   enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI,
		GatewayIPs:  []string{"192.168.1.1", "fe80::1"},
		DNSServers:  []string{"1.1.1.1", "8.8.8.8"},
		CountryCode: "FI",
		ASN:         "AS24940",
	})
	if diffGeo.FingerprintID == base.FingerprintID {
		t.Fatalf("expected different fingerprint ID when cached geo ASN/country changes")
	}
}

func TestObserverFirstWatcherCallback(t *testing.T) {
	t.Parallel()
	for _, tc := range []struct {
		name, reason string
		changed      bool
		startErr     error
	}{
		{"same route", "route_change", false, nil},
		{"same interface", "interface_change", false, nil},
		{"new gateway", "route_change", true, nil},
		{"probe fallback", "interface_change", false, errors.New("unavailable")},
	} {
		t.Run(tc.name, func(t *testing.T) {
			snap := NetworkSnapshot{IfName: "Wi-Fi", GatewayIPs: []string{"192.168.1.1"}, HasConnectivity: true}
			probe := &fakeProbe{snap: snap, err: tc.startErr}
			watcher := &fakeWatcher{}
			obs := NewObserver(ObserverConfig{Probe: probe, Watcher: watcher, Debounce: 20 * time.Millisecond})
			if err := obs.Start(context.Background()); err != nil {
				t.Fatal(err)
			}
			defer obs.Stop()
			probe.mu.Lock()
			probe.err = nil
			probe.mu.Unlock()
			obs.SetGeoHint("RU", "AS1")
			if !tc.changed && tc.startErr == nil {
				watcher.signal(tc.reason)
				assertNoEvent(t, obs.Events(), 120*time.Millisecond)
			}
			if tc.startErr == nil {
				snap.GatewayIPs = []string{"192.168.1.2"}
				probe.set(snap)
			}
			watcher.signal(tc.reason)
			ev := awaitEvent(t, obs.Events(), time.Second)
			if ev.Kind != EventNetChanged || ev.NetChanged.Epoch != 1 || ev.NetChanged.Reason != tc.reason {
				t.Fatalf("unexpected first change: %+v", ev)
			}
		})
	}
}

func TestObserverRegistrationGap(t *testing.T) {
	t.Parallel()
	a := NetworkSnapshot{IfName: "Wi-Fi", HasConnectivity: true}
	b := NetworkSnapshot{IfName: "Ethernet", HasConnectivity: true}
	for _, tc := range []struct {
		name       string
		afterStart bool
		want       []NetworkSnapshot
	}{
		{"return before flush", false, []NetworkSnapshot{a}},
		{"return after flush", false, []NetworkSnapshot{b, a}},
		{"change after Start and return before flush", true, []NetworkSnapshot{a}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			probe := &fakeProbe{snap: a}
			watcher := &fakeWatcher{}
			if !tc.afterStart {
				watcher.onStart = func() { probe.set(b) }
			}
			obs := NewObserver(ObserverConfig{Probe: probe, Watcher: watcher, Debounce: 100 * time.Millisecond})
			ctx := context.Background()
			if err := obs.Start(ctx); err != nil {
				t.Fatal(err)
			}
			defer obs.Stop()
			if tc.afterStart {
				probe.set(b)
				watcher.signal("interface_change")
			}
			if got, _, err := obs.Current(ctx); err != nil || got.IfName != b.IfName {
				t.Fatalf("Current: got %q, err %v, want %q", got.IfName, err, b.IfName)
			}
			for i, want := range tc.want {
				if want.IfName == a.IfName {
					probe.set(a)
					watcher.signal("interface_change")
				}
				ev := awaitEvent(t, obs.Events(), time.Second)
				if ev.Kind != EventNetChanged || ev.NetChanged.IfName != want.IfName || ev.NetChanged.Epoch != uint64(i+1) {
					t.Fatalf("expected change to %s, got %+v", want.IfName, ev.NetChanged)
				}
			}
		})
	}
}

func TestObserverDebounceBurstAndIdempotency(t *testing.T) {
	t.Parallel()

	probe := &fakeProbe{
		snap: NetworkSnapshot{
			IfName:          "Wi-Fi",
			Transport:       enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI,
			GatewayIPs:      []string{"192.168.1.1"},
			DNSServers:      []string{"1.1.1.1"},
			HasConnectivity: true,
		},
	}
	watcher := &fakeWatcher{}
	obs := NewObserver(ObserverConfig{
		Debounce:        60 * time.Millisecond,
		OfflineDebounce: 60 * time.Millisecond,
		Probe:           probe,
		Watcher:         watcher,
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	if err := obs.Start(ctx); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	if err := obs.Start(ctx); !errors.Is(err, ErrObserverAlreadyRunning) {
		t.Fatalf("expected ErrObserverAlreadyRunning on duplicate Start, got %v", err)
	}
	defer func() {
		_ = obs.Stop()
		_ = obs.Stop() // idempotent Stop
	}()

	// Neither startup nor the orchestrator's initial fingerprint read is a change.
	for _, tc := range []struct {
		name string
		read bool
	}{
		{"start", false},
		{"current", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if tc.read {
				if _, _, err := obs.Current(ctx); err != nil {
					t.Fatal(err)
				}
			}
			assertNoEvent(t, obs.Events(), 120*time.Millisecond)
		})
	}

	// Emit a rapid burst of 6 interface/route events within ~20ms.
	for i := 0; i < 6; i++ {
		if i%2 == 0 {
			obs.NotifySignal("interface_change")
		} else {
			obs.NotifySignal("route_change")
		}
		time.Sleep(4 * time.Millisecond)
	}

	ev := awaitEvent(t, obs.Events(), 500*time.Millisecond)
	if ev.Kind != EventNetChanged || ev.NetChanged == nil {
		t.Fatalf("expected EventNetChanged, got %+v", ev)
	}
	if ev.NetChanged.IfName != "Wi-Fi" || ev.NetChanged.Epoch != 1 {
		t.Fatalf("unexpected NetChanged payload: %+v", ev.NetChanged)
	}

	// Ensure burst collapsed into strictly ONE event.
	assertNoEvent(t, obs.Events(), 120*time.Millisecond)

	// Repeat signal with identical network state must NOT emit duplicate NetChanged.
	obs.NotifySignal("route_change")
	assertNoEvent(t, obs.Events(), 120*time.Millisecond)

	// DNS-only change on the same interface must emit NetChanged with incremented epoch.
	probe.set(NetworkSnapshot{
		IfName:          "Wi-Fi",
		Transport:       enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI,
		GatewayIPs:      []string{"192.168.1.1"},
		DNSServers:      []string{"8.8.8.8"},
		HasConnectivity: true,
	})
	obs.NotifySignal("interface_change")
	ev2 := awaitEvent(t, obs.Events(), 500*time.Millisecond)
	if ev2.Kind != EventNetChanged || ev2.NetChanged == nil {
		t.Fatalf("expected second EventNetChanged on DNS update, got %+v", ev2)
	}
	if ev2.NetChanged.Epoch != 2 || len(ev2.NetChanged.DNS) != 1 || ev2.NetChanged.DNS[0] != "8.8.8.8" {
		t.Fatalf("unexpected second NetChanged: %+v", ev2.NetChanged)
	}
}

func TestObserverOfflineTransientRecoveryAndPowerBroadcast(t *testing.T) {
	t.Parallel()

	probe := &fakeProbe{
		snap: NetworkSnapshot{
			IfName:          "Ethernet",
			Transport:       enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_ETHERNET,
			GatewayIPs:      []string{"10.0.0.1"},
			DNSServers:      []string{"10.0.0.1"},
			HasConnectivity: true,
		},
	}
	obs := NewObserver(ObserverConfig{
		Debounce:        50 * time.Millisecond,
		OfflineDebounce: 70 * time.Millisecond,
		Probe:           probe,
		Watcher:         &fakeWatcher{},
	})

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	if err := obs.Start(ctx); err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer func() { _ = obs.Stop() }()

	// Initial online event.
	obs.NotifySignal("initial")
	ev1 := awaitEvent(t, obs.Events(), 500*time.Millisecond)
	if ev1.Kind != EventNetChanged {
		t.Fatalf("expected initial NetChanged, got %+v", ev1)
	}

	// Transient connectivity drop (< OfflineDebounce) must NOT trigger Offline.
	probe.set(NetworkSnapshot{HasConnectivity: false})
	obs.NotifySignal("link_flap_down")
	time.Sleep(25 * time.Millisecond)
	probe.set(NetworkSnapshot{
		IfName:          "Ethernet",
		Transport:       enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_ETHERNET,
		GatewayIPs:      []string{"10.0.0.1"},
		DNSServers:      []string{"10.0.0.1"},
		HasConnectivity: true,
	})
	obs.NotifySignal("link_flap_up")
	assertNoEvent(t, obs.Events(), 120*time.Millisecond)

	// Sustained connectivity drop (>= OfflineDebounce) triggers Offline.
	probe.set(NetworkSnapshot{HasConnectivity: false})
	obs.NotifySignal("cable_unplugged")
	evOff := awaitEvent(t, obs.Events(), 500*time.Millisecond)
	if evOff.Kind != EventOffline || evOff.Offline == nil {
		t.Fatalf("expected EventOffline, got %+v", evOff)
	}

	// Duplicate offline signal while already offline must not spam Offline events.
	obs.NotifySignal("still_down")
	assertNoEvent(t, obs.Events(), 110*time.Millisecond)

	// Connectivity returns -> NetChanged fires with higher epoch.
	probe.set(NetworkSnapshot{
		IfName:          "Ethernet",
		Transport:       enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_ETHERNET,
		GatewayIPs:      []string{"10.0.0.1"},
		DNSServers:      []string{"10.0.0.1"},
		HasConnectivity: true,
	})
	obs.NotifySignal("cable_plugged")
	evBack := awaitEvent(t, obs.Events(), 500*time.Millisecond)
	if evBack.Kind != EventNetChanged || evBack.NetChanged.Epoch <= evOff.Offline.Epoch {
		t.Fatalf("expected NetChanged after recovery with incremented epoch, got %+v", evBack)
	}

	// PowerBroadcast Suspend -> Resume emits PowerSuspend, PowerResume, and NetChanged even if FP unchanged.
	obs.NotifyPowerBroadcast(PowerSuspend)
	evSusp := awaitEvent(t, obs.Events(), 500*time.Millisecond)
	if evSusp.Kind != EventPowerSuspend {
		t.Fatalf("expected EventPowerSuspend, got %+v", evSusp)
	}

	obs.NotifyPowerBroadcast(PowerResume)
	evRes := awaitEvent(t, obs.Events(), 500*time.Millisecond)
	if evRes.Kind != EventPowerResume {
		t.Fatalf("expected EventPowerResume, got %+v", evRes)
	}
	evResumeNet := awaitEvent(t, obs.Events(), 500*time.Millisecond)
	if evResumeNet.Kind != EventNetChanged || evResumeNet.NetChanged.Epoch <= evBack.NetChanged.Epoch {
		t.Fatalf("expected EventNetChanged on resume with incremented epoch, got %+v", evResumeNet)
	}
}

func TestBuiltinDoHWireEncodeDecodeAndNegative(t *testing.T) {
	t.Parallel()

	// Serve a local RFC 8484 DoH endpoint over TLS without external internet.
	dohSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Content-Type") != dohMimeType {
			http.Error(w, "bad content-type", http.StatusUnsupportedMediaType)
			return
		}
		qBytes, err := io.ReadAll(r.Body)
		if err != nil || len(qBytes) < 12 {
			http.Error(w, "bad dns query", http.StatusBadRequest)
			return
		}
		qTypeOffset := len(qBytes) - 4
		qType := binary.BigEndian.Uint16(qBytes[qTypeOffset : qTypeOffset+2])

		var resp []byte
		if qType == dnsTypeA {
			resp = buildTestDNSResponse(qBytes, dnsTypeA, []byte{127, 0, 0, 1}, 0)
		} else {
			resp = buildTestDNSResponse(qBytes, dnsTypeAAAA, nil, 0)
		}
		w.Header().Set("Content-Type", dohMimeType)
		_, _ = w.Write(resp)
	}))
	defer dohSrv.Close()

	resolver := NewBuiltinDoHResolver([]string{dohSrv.URL}, dohSrv.Client())
	addrs, err := resolver.Resolve(context.Background(), "panel.example.test")
	if err != nil {
		t.Fatalf("Resolve failed: %v", err)
	}
	if len(addrs) != 1 || addrs[0] != netip.MustParseAddr("127.0.0.1") {
		t.Fatalf("expected [127.0.0.1], got %v", addrs)
	}

	// Negative test: RCODE=3 (NXDOMAIN) and truncated DNS wire responses.
	if _, err := decodeDNSResponse([]byte{0x01, 0x02}); err == nil {
		t.Fatalf("expected error on truncated DNS header")
	}
	nx := buildTestDNSResponse(mustEncodeQuery(t, "missing.test", dnsTypeA), dnsTypeA, nil, 3)
	if _, err := decodeDNSResponse(nx); err == nil {
		t.Fatalf("expected error on DNS RCODE=3")
	}
}

func TestHappyEyeballs800msDoHFallbackAndHeaders(t *testing.T) {
	t.Parallel()

	var seenHost atomic.Value
	var seenIfNoneMatch atomic.Value
	var seenIfModSince atomic.Value
	var seenHWID atomic.Value
	var reqCount atomic.Int32

	subSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		seenHost.Store(r.Host)
		seenIfNoneMatch.Store(r.Header.Get("If-None-Match"))
		seenIfModSince.Store(r.Header.Get("If-Modified-Since"))
		seenHWID.Store(r.Header.Get("X-HWID"))

		n := reqCount.Add(1)
		if n == 1 {
			w.Header().Set("ETag", `"etag-v1"`)
			w.Header().Set("Last-Modified", "Wed, 25 Nov 2026 12:00:00 GMT")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte(`[{"remarks":"FI-1"}]`))
			return
		}
		w.WriteHeader(http.StatusNotModified)
	}))
	defer subSrv.Close()

	subURL, err := url.Parse(subSrv.URL)
	if err != nil {
		t.Fatalf("parse subSrv URL: %v", err)
	}
	_, port, err := net.SplitHostPort(subURL.Host)
	if err != nil {
		t.Fatalf("split subSrv host/port: %v", err)
	}

	// Local DoH server returning 127.0.0.1 for sub.example.test.
	var dohCalls atomic.Int32
	dohSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		dohCalls.Add(1)
		qBytes, _ := io.ReadAll(r.Body)
		qType := binary.BigEndian.Uint16(qBytes[len(qBytes)-4 : len(qBytes)-2])
		var rdata []byte
		if qType == dnsTypeA {
			rdata = []byte{127, 0, 0, 1}
		}
		w.Header().Set("Content-Type", dohMimeType)
		_, _ = w.Write(buildTestDNSResponse(qBytes, qType, rdata, 0))
	}))
	defer dohSrv.Close()

	// Create a cert-trusting TLS config pointing at subSrv's cert pool, keeping ServerName override.
	subCertPool := subSrv.Client().Transport.(*http.Transport).TLSClientConfig.RootCAs
	dohResolver := NewBuiltinDoHResolver([]string{dohSrv.URL}, dohSrv.Client())

	// Direct dialer intentionally stalls when dialing sub.example.test so 800ms DoH leg wins.
	var directAttempted atomic.Bool
	fetcher := NewFetcher(FetcherConfig{
		DoHDelay:    DefaultDoHDelay, // Exact 800ms per TDD v3.5 ADR-008
		Timeout:     4 * time.Second,
		DoHResolver: dohResolver,
		DirectDialer: func(ctx context.Context, network, addr string) (net.Conn, error) {
			host, _, _ := net.SplitHostPort(addr)
			if host == "sub.example.test" {
				directAttempted.Store(true)
				<-ctx.Done()
				return nil, ctx.Err()
			}
			var d net.Dialer
			return d.DialContext(ctx, network, addr)
		},
		TLSConfigHook: func(_ string) *tls.Config {
			// Local httptest TLS cert is issued for 127.0.0.1/example.com, so skip verify in this loopback harness.
			return &tls.Config{RootCAs: subCertPool, InsecureSkipVerify: true}
		},
	})

	start := time.Now()
	res, err := fetcher.Fetch(context.Background(), FetchRequest{
		URL:          "https://sub.example.test:" + port + "/sub",
		ETag:         `"etag-v0"`,
		LastModified: "Tue, 24 Nov 2026 12:00:00 GMT",
		HWID:         "WIN-12345678-ABCDEF",
		DeviceOS:     "Windows",
	})
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Fetch with 800ms DoH fallback failed: %v", err)
	}
	if !directAttempted.Load() {
		t.Fatalf("expected direct leg to start before DoH fallback")
	}
	if elapsed < 750*time.Millisecond {
		t.Fatalf("expected DoH leg to wait ~800ms before firing, elapsed=%v", elapsed)
	}
	if res.Path != FetchPathDoH || !res.DoHUsed || res.ResolvedIP != "127.0.0.1" {
		t.Fatalf("expected FetchPathDoH via 127.0.0.1, got path=%s doh=%v ip=%s", res.Path, res.DoHUsed, res.ResolvedIP)
	}
	if dohCalls.Load() == 0 {
		t.Fatalf("expected DoH resolver to be called")
	}
	if got := seenHost.Load(); got != "sub.example.test:"+port {
		t.Fatalf("expected preserved Host header %q, got %v", "sub.example.test:"+port, got)
	}
	if seenIfNoneMatch.Load() != `"etag-v0"` || seenIfModSince.Load() != "Tue, 24 Nov 2026 12:00:00 GMT" {
		t.Fatalf("conditional cache headers not propagated: ETag=%v IMS=%v", seenIfNoneMatch.Load(), seenIfModSince.Load())
	}
	if seenHWID.Load() != "WIN-12345678-ABCDEF" {
		t.Fatalf("expected X-HWID header, got %v", seenHWID.Load())
	}

	// Conditional re-fetch returning 304 Not Modified.
	res304, err := fetcher.Fetch(context.Background(), FetchRequest{
		URL:          "https://sub.example.test:" + port + "/sub",
		ETag:         res.ETag,
		LastModified: res.LastModified,
	})
	if err != nil {
		t.Fatalf("conditional 304 fetch failed: %v", err)
	}
	if !res304.NotModified || res304.StatusCode != http.StatusNotModified {
		t.Fatalf("expected 304 NotModified, got status=%d notModified=%v", res304.StatusCode, res304.NotModified)
	}
	if res304.ETag != `"etag-v1"` || res304.LastModified != "Wed, 25 Nov 2026 12:00:00 GMT" {
		t.Fatalf("expected preserved ETag/LastModified on 304, got %q / %q", res304.ETag, res304.LastModified)
	}
}

func TestFetchProbeInboundAndFallbackAndNegative(t *testing.T) {
	t.Parallel()

	var directHits atomic.Int32
	subSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/404-hwid" {
			w.Header().Set("x-hwid-active", "true")
			w.Header().Set("x-hwid-limit", "3")
			w.Header().Set("x-hwid-max-devices-reached", "true")
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.Header.Get("X-From-Test") == "" {
			directHits.Add(1)
		}
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte(`[{"remarks":"DE-1"}]`))
	}))
	defer subSrv.Close()

	// Spin up an in-process SOCKS5 server requiring RFC 1929 username/password auth.
	socksAddr, closeSocks := startTestSOCKS5Server(t, "probe-user", "probe-pass")
	defer closeSocks()

	var dohCalls atomic.Int32
	dohStub := &stubDoHResolver{fn: func(_ context.Context, _ string) ([]netip.Addr, error) {
		dohCalls.Add(1)
		return []netip.Addr{netip.MustParseAddr("127.0.0.1")}, nil
	}}

	fetcher := NewFetcher(FetcherConfig{
		DoHDelay:    200 * time.Millisecond,
		Timeout:     3 * time.Second,
		DoHResolver: dohStub,
	})

	// 1. Connected{verified: true}: MUST use probe-inbound SOCKS5 proxy first.
	resProbe, err := fetcher.Fetch(context.Background(), FetchRequest{
		URL:            subSrv.URL + "/sub",
		TunnelVerified: true,
		ProbeProxy: &ProbeProxyConfig{
			Address:  socksAddr,
			Username: "probe-user",
			Password: "probe-pass",
		},
	})
	if err != nil {
		t.Fatalf("probe fetch failed: %v", err)
	}
	if resProbe.Path != FetchPathProbe || string(resProbe.Body) != `[{"remarks":"DE-1"}]` {
		t.Fatalf("expected FetchPathProbe, got path=%s body=%q", resProbe.Path, string(resProbe.Body))
	}

	// 2. When probe-inbound fails (bad auth or closed proxy), falls back to direct.
	resFallback, err := fetcher.Fetch(context.Background(), FetchRequest{
		URL:            subSrv.URL + "/sub",
		TunnelVerified: true,
		ProbeProxy: &ProbeProxyConfig{
			Address:  socksAddr,
			Username: "wrong-user",
			Password: "wrong-pass",
		},
	})
	if err != nil {
		t.Fatalf("probe->direct fallback failed: %v", err)
	}
	if resFallback.Path != FetchPathDirect {
		t.Fatalf("expected FetchPathDirect fallback, got %s", resFallback.Path)
	}

	// 3. Direct succeeds fast -> DoH never called.
	if dohCalls.Load() != 0 {
		t.Fatalf("expected zero DoH calls when direct succeeded fast, got %d", dohCalls.Load())
	}

	// 4. HTTP 404 with x-hwid-* headers is returned intact for subscription.Parser.
	res404, err := fetcher.Fetch(context.Background(), FetchRequest{
		URL: subSrv.URL + "/404-hwid",
	})
	if err != nil {
		t.Fatalf("expected HTTP 404 to return FetchResult without transport error, got %v", err)
	}
	if res404.StatusCode != http.StatusNotFound || res404.Headers.Get("x-hwid-limit") != "3" {
		t.Fatalf("expected 404 with x-hwid-limit=3, got status=%d headers=%v", res404.StatusCode, res404.Headers)
	}

	// 5. Negative tests: invalid URL, invalid HWID, both legs fail.
	if _, err := fetcher.Fetch(context.Background(), FetchRequest{URL: "ftp://invalid.example/sub"}); err == nil {
		t.Fatalf("expected error for unsupported URL scheme")
	}
	if _, err := fetcher.Fetch(context.Background(), FetchRequest{URL: subSrv.URL, HWID: "bad"}); err == nil {
		t.Fatalf("expected error for invalid X-HWID")
	}

	failingFetcher := NewFetcher(FetcherConfig{
		DoHDelay: 10 * time.Millisecond,
		Timeout:  300 * time.Millisecond,
		DirectDialer: func(_ context.Context, _, _ string) (net.Conn, error) {
			return nil, errors.New("dial blocked")
		},
		DoHResolver: &stubDoHResolver{fn: func(_ context.Context, _ string) ([]netip.Addr, error) {
			return nil, errors.New("doh blocked")
		}},
	})
	if _, err := failingFetcher.Fetch(context.Background(), FetchRequest{URL: "https://unreachable.example.test/sub"}); err == nil {
		t.Fatalf("expected error when both direct and DoH fail")
	}
}

func TestRefreshJitterPlusMinus10Percent(t *testing.T) {
	t.Parallel()

	base := 100 * time.Second
	if minD := ApplyJitter(base, DefaultRefreshJitterRatio, func() float64 { return 0.0 }); minD != 90*time.Second {
		t.Fatalf("expected 90s at u=0, got %v", minD)
	}
	if midD := ApplyJitter(base, DefaultRefreshJitterRatio, func() float64 { return 0.5 }); midD != 100*time.Second {
		t.Fatalf("expected 100s at u=0.5, got %v", midD)
	}
	maxD := ApplyJitter(base, DefaultRefreshJitterRatio, func() float64 { return 1.0 })
	if maxD < 109*time.Second || maxD > 110*time.Second {
		t.Fatalf("expected ~110s at u=1, got %v", maxD)
	}

	for i := 0; i < 50; i++ {
		d := NextRefreshInterval(10, nil)
		if d < 9*time.Hour || d > 11*time.Hour {
			t.Fatalf("NextRefreshInterval(10h) out of +-10%% bounds: %v", d)
		}
	}
}

type stubDoHResolver struct {
	fn func(ctx context.Context, host string) ([]netip.Addr, error)
}

func (s *stubDoHResolver) Resolve(ctx context.Context, host string) ([]netip.Addr, error) {
	return s.fn(ctx, host)
}

func awaitEvent(t *testing.T, ch <-chan Event, timeout time.Duration) Event {
	t.Helper()
	select {
	case ev := <-ch:
		return ev
	case <-time.After(timeout):
		t.Fatalf("timed out after %v waiting for event", timeout)
		return Event{}
	}
}

func assertNoEvent(t *testing.T, ch <-chan Event, wait time.Duration) {
	t.Helper()
	select {
	case ev := <-ch:
		t.Fatalf("unexpected event emitted during quiet window: %+v", ev)
	case <-time.After(wait):
	}
}

func mustEncodeQuery(t *testing.T, host string, qtype uint16) []byte {
	t.Helper()
	b, err := encodeDNSQuery(host, qtype)
	if err != nil {
		t.Fatalf("encodeDNSQuery: %v", err)
	}
	return b
}

func buildTestDNSResponse(query []byte, rrType uint16, rdata []byte, rcode uint16) []byte {
	resp := make([]byte, len(query))
	copy(resp, query)
	// QR=1, RD=1, RA=1 + rcode
	binary.BigEndian.PutUint16(resp[2:4], 0x8180|(rcode&0x0F))
	if len(rdata) == 0 {
		binary.BigEndian.PutUint16(resp[6:8], 0)
		return resp
	}
	binary.BigEndian.PutUint16(resp[6:8], 1)
	// Compressed pointer to question QNAME at offset 12 (0xC00C).
	resp = append(resp, 0xC0, 0x0C)
	var tail [10]byte
	binary.BigEndian.PutUint16(tail[0:2], rrType)
	binary.BigEndian.PutUint16(tail[2:4], dnsClassIN)
	binary.BigEndian.PutUint32(tail[4:8], 60)
	binary.BigEndian.PutUint16(tail[8:10], uint16(len(rdata)))
	resp = append(resp, tail[:]...)
	resp = append(resp, rdata...)
	return resp
}

func startTestSOCKS5Server(t *testing.T, expectedUser, expectedPass string) (string, func()) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen socks5: %v", err)
	}

	var wg sync.WaitGroup
	wg.Add(1)
	go func() {
		defer wg.Done()
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go handleSOCKS5Conn(conn, expectedUser, expectedPass)
		}
	}()

	return ln.Addr().String(), func() {
		_ = ln.Close()
		wg.Wait()
	}
}

func handleSOCKS5Conn(c net.Conn, expectedUser, expectedPass string) {
	defer c.Close()
	var hdr [2]byte
	if _, err := io.ReadFull(c, hdr[:]); err != nil || hdr[0] != 0x05 {
		return
	}
	methods := make([]byte, hdr[1])
	if _, err := io.ReadFull(c, methods); err != nil {
		return
	}
	// Require RFC 1929 username/password auth (0x02).
	_, _ = c.Write([]byte{0x05, 0x02})

	var ver [2]byte
	if _, err := io.ReadFull(c, ver[:]); err != nil || ver[0] != 0x01 {
		return
	}
	user := make([]byte, ver[1])
	if _, err := io.ReadFull(c, user); err != nil {
		return
	}
	var pLen [1]byte
	if _, err := io.ReadFull(c, pLen[:]); err != nil {
		return
	}
	pass := make([]byte, pLen[0])
	if _, err := io.ReadFull(c, pass); err != nil {
		return
	}
	if string(user) != expectedUser || string(pass) != expectedPass {
		_, _ = c.Write([]byte{0x01, 0x01})
		return
	}
	_, _ = c.Write([]byte{0x01, 0x00})

	var reqHdr [4]byte
	if _, err := io.ReadFull(c, reqHdr[:]); err != nil || reqHdr[1] != 0x01 {
		return
	}
	var host string
	switch reqHdr[3] {
	case 0x01:
		var ip [4]byte
		if _, err := io.ReadFull(c, ip[:]); err != nil {
			return
		}
		host = net.IP(ip[:]).String()
	case 0x04:
		var ip [16]byte
		if _, err := io.ReadFull(c, ip[:]); err != nil {
			return
		}
		host = net.IP(ip[:]).String()
	case 0x03:
		var l [1]byte
		if _, err := io.ReadFull(c, l[:]); err != nil {
			return
		}
		dom := make([]byte, l[0])
		if _, err := io.ReadFull(c, dom); err != nil {
			return
		}
		host = string(dom)
	default:
		return
	}
	var portBuf [2]byte
	if _, err := io.ReadFull(c, portBuf[:]); err != nil {
		return
	}
	port := int(binary.BigEndian.Uint16(portBuf[:]))

	upstream, err := net.DialTimeout("tcp", net.JoinHostPort(host, itoa(port)), 2*time.Second)
	if err != nil {
		_, _ = c.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	defer upstream.Close()
	_, _ = c.Write([]byte{0x05, 0x00, 0x00, 0x01, 127, 0, 0, 1, 0, 0})

	var cp sync.WaitGroup
	cp.Add(2)
	go func() { defer cp.Done(); _, _ = io.Copy(upstream, c) }()
	go func() { defer cp.Done(); _, _ = io.Copy(c, upstream) }()
	cp.Wait()
}

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var buf [12]byte
	i := len(buf)
	for n > 0 {
		i--
		buf[i] = byte('0' + n%10)
		n /= 10
	}
	return string(buf[i:])
}
