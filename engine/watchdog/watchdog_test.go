package watchdog

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
	"google.golang.org/protobuf/encoding/protowire"
)

type testSOCKS5Proxy struct {
	ln      net.Listener
	port    int
	user    string
	pass    string
	mu      sync.Mutex
	targets []string
	wg      sync.WaitGroup
}

func startTestSOCKS5Proxy(t *testing.T, user, pass string) *testSOCKS5Proxy {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen socks5: %v", err)
	}
	p := &testSOCKS5Proxy{ln: ln, port: ln.Addr().(*net.TCPAddr).Port, user: user, pass: pass}
	p.wg.Add(1)
	go func() {
		defer p.wg.Done()
		for {
			c, err := p.ln.Accept()
			if err != nil {
				return
			}
			p.wg.Add(1)
			go func(conn net.Conn) {
				defer p.wg.Done()
				defer conn.Close()
				p.handleConn(conn)
			}(c)
		}
	}()
	t.Cleanup(func() {
		_ = ln.Close()
		p.wg.Wait()
	})
	return p
}

func (p *testSOCKS5Proxy) proxiedTargets() []string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return append([]string(nil), p.targets...)
}

func (p *testSOCKS5Proxy) handleConn(c net.Conn) {
	var hdr [2]byte
	if _, err := io.ReadFull(c, hdr[:]); err != nil || hdr[0] != 0x05 {
		return
	}
	methods := make([]byte, int(hdr[1]))
	if _, err := io.ReadFull(c, methods); err != nil {
		return
	}
	if p.user != "" || p.pass != "" {
		_, _ = c.Write([]byte{0x05, 0x02})
		var ah [2]byte
		if _, err := io.ReadFull(c, ah[:]); err != nil || ah[0] != 0x01 {
			return
		}
		u := make([]byte, int(ah[1]))
		if _, err := io.ReadFull(c, u); err != nil {
			return
		}
		var pl [1]byte
		if _, err := io.ReadFull(c, pl[:]); err != nil {
			return
		}
		pw := make([]byte, int(pl[0]))
		if _, err := io.ReadFull(c, pw); err != nil {
			return
		}
		if string(u) != p.user || string(pw) != p.pass {
			_, _ = c.Write([]byte{0x01, 0x01})
			return
		}
		_, _ = c.Write([]byte{0x01, 0x00})
	} else {
		_, _ = c.Write([]byte{0x05, 0x00})
	}
	var req [4]byte
	if _, err := io.ReadFull(c, req[:]); err != nil || req[0] != 0x05 || req[1] != 0x01 {
		return
	}
	var host string
	switch req[3] {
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
		var dl [1]byte
		if _, err := io.ReadFull(c, dl[:]); err != nil {
			return
		}
		dom := make([]byte, int(dl[0]))
		if _, err := io.ReadFull(c, dom); err != nil {
			return
		}
		host = string(dom)
	default:
		return
	}
	var pb [2]byte
	if _, err := io.ReadFull(c, pb[:]); err != nil {
		return
	}
	target := net.JoinHostPort(host, strconv.Itoa(int(binary.BigEndian.Uint16(pb[:]))))
	p.mu.Lock()
	p.targets = append(p.targets, target)
	p.mu.Unlock()

	up, err := net.DialTimeout("tcp", target, 2*time.Second)
	if err != nil {
		_, _ = c.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	defer up.Close()
	_, _ = c.Write([]byte{0x05, 0x00, 0x00, 0x01, 127, 0, 0, 1, 0, 0})

	var wg sync.WaitGroup
	wg.Add(2)
	go func() { defer wg.Done(); _, _ = io.Copy(up, c); _ = up.Close() }()
	go func() { defer wg.Done(); _, _ = io.Copy(c, up); _ = c.Close() }()
	wg.Wait()
}

func loadTraceFixture(t *testing.T, name string) TraceFixture {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "traces", name))
	if err != nil {
		t.Fatalf("read trace %s: %v", name, err)
	}
	var fix TraceFixture
	if err := json.Unmarshal(raw, &fix); err != nil {
		t.Fatalf("unmarshal trace %s: %v", name, err)
	}
	return fix
}

func TestTraceReplay_LargeHTTPUpload_NeverFalseTriggers(t *testing.T) {
	fix := loadTraceFixture(t, "large_http_upload.json")
	res := ReplayTrace(fix)
	if res.HeadProbes == 0 || res.DirectProbes != 0 || len(res.EmittedReasons) != 0 {
		t.Fatalf("large upload must probe HEAD and never trigger: head=%d direct=%d reasons=%v", res.HeadProbes, res.DirectProbes, res.EmittedReasons)
	}
	res2 := ReplayTrace(fix)
	if res2.HeadProbes != res.HeadProbes || len(res2.EmittedReasons) != 0 {
		t.Fatalf("replay not idempotent: %+v vs %+v", res, res2)
	}
}

func TestTraceReplay_Stall16KBCounter_With2ConsecutiveHysteresis(t *testing.T) {
	fix := loadTraceFixture(t, "stall_16kb_counter.json")
	res := ReplayTrace(fix)
	if len(res.EmittedReasons) != 1 || res.EmittedReasons[0] != enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB {
		t.Fatalf("expected single NODE_STALL_16KB, got %v", res.EmittedReasons)
	}
	foundPending := false
	for _, d := range res.Decisions {
		if d.Action == ActionNone && d.Confirmations == 1 && strings.Contains(d.Detail, "pending hysteresis") {
			foundPending = true
			break
		}
	}
	if !foundPending {
		t.Fatalf("expected 1st confirmation pending hysteresis; decisions=%+v", res.Decisions)
	}
}

func TestTraceReplay_DeadPipeVsNetDown(t *testing.T) {
	fix := loadTraceFixture(t, "dead_pipe_vs_net_down.json")
	resDeadPipe := ReplayTrace(fix)
	if len(resDeadPipe.EmittedReasons) != 1 || resDeadPipe.EmittedReasons[0] != enginev1.ReasonCode_REASON_CODE_DEAD_PIPE {
		t.Fatalf("expected DEAD_PIPE, got %v", resDeadPipe.EmittedReasons)
	}
	directDown := false
	for i := range fix.Steps {
		if fix.Steps[i].DirectInternetAlive != nil {
			fix.Steps[i].DirectInternetAlive = &directDown
		}
	}
	resNetDown := ReplayTrace(fix)
	if len(resNetDown.EmittedReasons) != 1 || resNetDown.EmittedReasons[0] != enginev1.ReasonCode_REASON_CODE_NET_DOWN {
		t.Fatalf("expected NET_DOWN when direct internet down, got %v", resNetDown.EmittedReasons)
	}
}

func TestLivePhase2_MajorityAndAsyncLocationViaProbeInbound(t *testing.T) {
	auth := patcher.ProbeAuth{Username: "p-test", Password: "secret-probe-pass"}
	proxy := startTestSOCKS5Proxy(t, auth.Username, auth.Password)
	payload64K := bytes.Repeat([]byte("A"), Phase2NormalBytes)

	srv1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(payload64K) }))
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(payload64K) }))
	srv3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(http.StatusServiceUnavailable) }))
	locSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"exitIp":"95.216.10.20","countryCode":"de"}`))
	}))
	defer srv1.Close()
	defer srv2.Close()
	defer srv3.Close()
	defer locSrv.Close()

	ctx := context.Background()
	st, err := store.Open(ctx, ":memory:")
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer st.Close()
	subStore, err := store.NewSubscriptionStore(st)
	if err != nil {
		t.Fatalf("new sub store: %v", err)
	}
	entryID := "entry-live-01"
	if err := subStore.SaveSubscription(ctx, store.StoredSubscription{ID: "sub-1", Title: "Test Sub"}, &subscription.ParsedSubscription{
		Entries: []subscription.ServerEntry{{EntryID: entryID, Remarks: "DE-1", Class: subscription.ClassSingle}},
	}); err != nil {
		t.Fatalf("seed subscription: %v", err)
	}

	wd := New(Config{Clock: NewSyntheticClock(time.Date(2026, 11, 26, 12, 0, 0, 0, time.UTC)), GeoStore: subStore})
	defer wd.Close()

	target := Phase2Target{
		EntryID:     entryID,
		Endpoint:    ProbeEndpoint{Host: "127.0.0.1", Port: proxy.port, Auth: auth},
		Profile:     enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL,
		Timeout:     4 * time.Second,
		URLs:        []string{srv1.URL, srv2.URL, srv3.URL},
		LocationURL: locSrv.URL,
	}
	res := wd.VerifyPhase2(ctx, target)
	wd.WaitAsyncGeo()
	if !res.Passed || res.TargetBytes != Phase2NormalBytes || res.PassedCount != 2 {
		t.Fatalf("expected Phase 2 majority (2/3) pass, got %+v", res)
	}
	srvRow, err := subStore.GetServer(ctx, entryID)
	if err != nil || srvRow.GeoCache == nil || srvRow.GeoCache.ExitIP != "95.216.10.20" || srvRow.GeoCache.CountryCode != "DE" {
		t.Fatalf("expected SQLite geo_cache {95.216.10.20, DE}, got %+v (err=%v)", srvRow, err)
	}
	locHost := mustHostPort(t, locSrv.URL)
	targets := proxy.proxiedTargets()
	foundLoc := false
	for _, tgt := range targets {
		if tgt == locHost {
			foundLoc = true
			break
		}
	}
	if len(targets) < 4 || !foundLoc {
		t.Fatalf("expected all Phase 2 + locationUrl routed through SOCKS5 probe-inbound; targets=%v", targets)
	}
	if res2 := wd.VerifyPhase2(ctx, target); !res2.Passed {
		t.Fatalf("repeat VerifyPhase2 failed: %+v", res2)
	}
	wd.WaitAsyncGeo()
}

func TestLivePhase2_16KBStallHarness_AndEcoProfile(t *testing.T) {
	auth := patcher.ProbeAuth{Username: "p-stall", Password: "pw"}
	proxy := startTestSOCKS5Proxy(t, auth.Username, auth.Password)
	chunk16K := bytes.Repeat([]byte("S"), Phase2EcoBytes)
	makeStall := func() *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Length", strconv.Itoa(Phase2NormalBytes))
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(chunk16K)
			if f, ok := w.(http.Flusher); ok {
				f.Flush()
			}
			<-r.Context().Done()
		}))
	}
	s1, s2, s3 := makeStall(), makeStall(), makeStall()
	defer s1.Close()
	defer s2.Close()
	defer s3.Close()

	wd := New(Config{Clock: NewRealClock()})
	defer wd.Close()

	normalRes := wd.VerifyPhase2(context.Background(), Phase2Target{
		EntryID:  "entry-stall",
		Endpoint: ProbeEndpoint{Host: "127.0.0.1", Port: proxy.port, Auth: auth},
		Profile:  enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL,
		Timeout:  350 * time.Millisecond,
		URLs:     []string{s1.URL, s2.URL, s3.URL},
	})
	if normalRes.Passed || normalRes.ReasonCode != enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB {
		t.Fatalf("expected NODE_STALL_16KB on live 16 KiB stall, got %+v", normalRes)
	}
	ecoRes := wd.VerifyPhase2(context.Background(), Phase2Target{
		EntryID:  "entry-eco",
		Endpoint: ProbeEndpoint{Host: "127.0.0.1", Port: proxy.port, Auth: auth},
		Profile:  enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO,
		Timeout:  2 * time.Second,
		URLs:     []string{s1.URL, s2.URL, s3.URL},
	})
	if !ecoRes.Passed || ecoRes.TargetBytes != Phase2EcoBytes {
		t.Fatalf("expected Economy 16 KiB Phase 2 pass, got %+v", ecoRes)
	}
}

func TestStatsPolling_ExpvarPrimary_AndGRPCStatsServiceFallback(t *testing.T) {
	var failExpvar atomic.Bool
	expvarSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if failExpvar.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(`{"stats":{"outbound":{"proxy-de":{"uplink":12000,"downlink":48000},"direct":{"uplink":500,"downlink":900}}}}`))
	}))
	defer expvarSrv.Close()

	grpcValues := map[string]int64{
		"outbound>>>proxy-de>>>traffic>>>uplink":   22000,
		"outbound>>>proxy-de>>>traffic>>>downlink": 88000,
		"outbound>>>direct>>>traffic>>>uplink":     700,
		"outbound>>>direct>>>traffic>>>downlink":   1100,
	}
	h2cProtocols := new(http.Protocols)
	h2cProtocols.SetUnencryptedHTTP2(true)
	grpcLn, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen grpc: %v", err)
	}
	grpcSrv := &http.Server{
		Protocols: h2cProtocols,
		Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			raw, _ := io.ReadAll(r.Body)
			msgLen := int(binary.BigEndian.Uint32(raw[1:5]))
			name := decodeTestGetStatsName(raw[5 : 5+msgLen])
			val, ok := grpcValues[name]
			w.Header().Set("Content-Type", "application/grpc")
			if !ok {
				w.Header().Set("Grpc-Status", "5")
				w.WriteHeader(http.StatusOK)
				return
			}
			respMsg := encodeTestGetStatsResponse(name, val)
			frame := make([]byte, 5+len(respMsg))
			binary.BigEndian.PutUint32(frame[1:5], uint32(len(respMsg)))
			copy(frame[5:], respMsg)
			w.Header().Set("Trailer", "Grpc-Status")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(frame)
			w.Header().Set("Grpc-Status", "0")
		}),
	}
	go func() { _ = grpcSrv.Serve(grpcLn) }()
	defer grpcSrv.Close()

	src := &FallbackStatsSource{
		Primary:  NewExpvarStatsClient(mustPort(t, expvarSrv.URL), nil),
		Fallback: NewGRPCStatsClient(grpcLn.Addr().(*net.TCPAddr).Port, nil),
	}
	snap1, err := src.PollOutbound(context.Background(), "proxy-de", "direct")
	if err != nil || snap1.Backend != StatsBackendExpvar || snap1.Active.Downlink != 48000 {
		t.Fatalf("unexpected expvar snapshot: %+v err=%v", snap1, err)
	}
	if _, err := src.PollOutbound(t.Context(), "unknown", "direct"); err == nil {
		t.Fatal("missing expvar and gRPC counters reported as zero traffic")
	}
	failExpvar.Store(true)
	snap2, err := src.PollOutbound(context.Background(), "proxy-de", "direct")
	if err != nil || snap2.Backend != StatsBackendGRPC || snap2.Active.Downlink != 88000 || snap2.Direct.Uplink != 700 {
		t.Fatalf("unexpected grpc fallback snapshot: %+v err=%v", snap2, err)
	}
}

func TestWatchdogPoolDegradation(t *testing.T) {
	for _, tc := range []struct {
		name    string
		down    uint64
		otherUp uint64
		wantTag string
		reason  enginev1.ReasonCode
	}{
		{"stall", 16384, 0, "b", enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB},
		{"dead pipe", 65536, 0, "b", enginev1.ReasonCode_REASON_CODE_DEAD_PIPE},
		{"ambiguous", 65536, 2048, "pool", enginev1.ReasonCode_REASON_CODE_DEAD_PIPE},
	} {
		t.Run(tc.name, func(t *testing.T) {
			clk := NewSyntheticClock(time.Time{})
			var counters atomic.Value
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				_ = json.NewEncoder(w).Encode(map[string]any{"stats": map[string]any{"outbound": counters.Load()}})
			}))
			defer srv.Close()
			var degraded Signal
			wd := New(Config{
				Clock:        clk,
				Prober:       &stubProber{headFn: func(context.Context, ProbeEndpoint, string) error { return io.EOF }},
				DirectProber: DirectProberFunc(func(context.Context) (bool, error) { return true, nil }),
				OnSignal: func(sig Signal) {
					if sig.Kind == SignalDegraded {
						degraded = sig
					}
				},
			})
			defer wd.Close()
			if err := wd.StartSession(t.Context(), SessionConfig{
				OutboundTag: "pool", PoolTags: []string{"a", "b", "b"}, DisableLoop: true,
				Ports: patcher.AllocatedPorts{ProbePort: 19001, MetricsPort: mustPort(t, srv.URL)},
			}); err != nil {
				t.Fatal(err)
			}
			step := func(sec time.Duration, aUp, bUp, bDown uint64) Decision {
				t.Helper()
				clk.Set(sec * time.Second)
				counters.Store(map[string]TrafficCounters{
					"a": {Uplink: 100000 + aUp}, "b": {Uplink: bUp, Downlink: bDown},
					"unrelated": {Downlink: uint64(sec) * 100000},
				})
				got, err := wd.Step(t.Context())
				if err != nil {
					t.Fatal(err)
				}
				return got
			}
			step(0, 0, 0, 0)
			if d := step(1, 0, 1024, tc.down); d.Speed.GetVpnTotalRxBytes() != tc.down || d.Speed.GetVpnTotalTxBytes() != 1024 {
				t.Fatalf("incorrect pool totals: %+v", d.Speed)
			}
			step(10, tc.otherUp, 4096, tc.down)
			step(11, tc.otherUp, 8192, tc.down)
			if degraded.OutboundTag != tc.wantTag || degraded.ReasonCode != tc.reason {
				t.Fatalf("unexpected signal: %+v", degraded)
			}
		})
	}
}

func TestDetector_IdleOnlyCanary_Normal45s_AndEco120s(t *testing.T) {
	detNormal := NewDetector(DefaultDetectorConfig(enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL), 0)
	detNormal.EvaluateSample(0, CounterSnapshot{ActiveTag: "p"})
	for _, sec := range []int64{20, 40, 60} {
		if dec := detNormal.EvaluateSample(time.Duration(sec)*time.Second, CounterSnapshot{
			ActiveTag: "p", Active: TrafficCounters{Uplink: uint64(sec * 100), Downlink: uint64(sec * 200)},
		}); dec.Action == ActionProbeCanary {
			t.Fatalf("canary must not fire during active traffic at %ds", sec)
		}
	}
	if dec := detNormal.EvaluateSample(104*time.Second, CounterSnapshot{ActiveTag: "p", Active: TrafficCounters{Uplink: 6000, Downlink: 12000}}); dec.Action == ActionProbeCanary {
		t.Fatalf("normal canary fired early at 44s idle")
	}
	if dec := detNormal.EvaluateSample(105*time.Second, CounterSnapshot{ActiveTag: "p", Active: TrafficCounters{Uplink: 6000, Downlink: 12000}}); dec.Action != ActionProbeCanary {
		t.Fatalf("expected normal canary at 45s idle, got %s", dec.Action)
	}

	detEco := NewDetector(DefaultDetectorConfig(enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO), 0)
	detEco.EvaluateSample(0, CounterSnapshot{ActiveTag: "p"})
	for _, sec := range []int64{45, 90, 119} {
		if dec := detEco.EvaluateSample(time.Duration(sec)*time.Second, CounterSnapshot{ActiveTag: "p"}); dec.Action == ActionProbeCanary {
			t.Fatalf("eco canary fired early at %ds", sec)
		}
	}
	if dec := detEco.EvaluateSample(120*time.Second, CounterSnapshot{ActiveTag: "p"}); dec.Action != ActionProbeCanary {
		t.Fatalf("expected eco canary at 120s idle, got %s", dec.Action)
	}
}

func TestDetector_NetChanged30sSoftStartHysteresis(t *testing.T) {
	clk := NewSyntheticClock(time.Time{})
	det := NewDetector(DefaultDetectorConfig(enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL), clk.Now())
	det.NotifyNetChanged(clk.Now(), DefaultNetChangedSoftStart)
	det.EvaluateSample(clk.Now(), CounterSnapshot{ActiveTag: "p"})

	clk.Set(1 * time.Second)
	det.EvaluateSample(clk.Now(), CounterSnapshot{ActiveTag: "p", Active: TrafficCounters{Uplink: 2048, Downlink: 16384}})
	for _, sec := range []int64{10, 11, 14} {
		clk.Set(time.Duration(sec) * time.Second)
		dec := det.EvaluateSample(clk.Now(), CounterSnapshot{ActiveTag: "p", Active: TrafficCounters{Uplink: uint64(sec * 1024), Downlink: 16384}})
		if !dec.InSoftStart || dec.Action != ActionNone {
			t.Fatalf("expected soft-start to suppress trigger at %ds, got %+v", sec, dec)
		}
	}
	clk.Set(31 * time.Second)
	dec1 := det.EvaluateSample(clk.Now(), CounterSnapshot{ActiveTag: "p", Active: TrafficCounters{Uplink: 40000, Downlink: 16384}})
	if dec1.InSoftStart || dec1.Action != ActionNone || dec1.Confirmations != 1 {
		t.Fatalf("expected 1st confirmation after 30s soft-start, got %+v", dec1)
	}
	clk.Set(32 * time.Second)
	dec2 := det.EvaluateSample(clk.Now(), CounterSnapshot{ActiveTag: "p", Active: TrafficCounters{Uplink: 44000, Downlink: 16384}})
	if dec2.Action != ActionEmitDegraded || dec2.ReasonCode != enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB {
		t.Fatalf("expected NODE_STALL_16KB on 2nd confirmation, got %+v", dec2)
	}
}

type fakeStatsSource struct {
	mu   sync.Mutex
	snap CounterSnapshot
}

func (f *fakeStatsSource) set(up, down uint64) {
	f.mu.Lock()
	f.snap = CounterSnapshot{ActiveTag: "proxy-1", Active: TrafficCounters{Uplink: up, Downlink: down}, Backend: StatsBackendExpvar}
	f.mu.Unlock()
}

func (f *fakeStatsSource) PollOutbound(_ context.Context, _, _ string) (CounterSnapshot, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.snap, nil
}

func TestWatchdog_LiveTwoPhaseDeadPipe_AndNetDown_AndIdempotentLifecycle(t *testing.T) {
	auth := patcher.ProbeAuth{Username: "p-wd", Password: "pw"}
	proxy := startTestSOCKS5Proxy(t, auth.Username, auth.Password)
	var headFail atomic.Bool
	var directAlive atomic.Bool
	directAlive.Store(true)

	headSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if headFail.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	directSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !directAlive.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer headSrv.Close()
	defer directSrv.Close()

	clk := NewSyntheticClock(time.Time{})
	stats := &fakeStatsSource{}
	wd := New(Config{
		Clock:        clk,
		DirectProber: &HTTPDirectProber{URLs: []string{directSrv.URL}, Timeout: 2 * time.Second},
		HeadURL:      headSrv.URL,
	})
	defer wd.Close()

	cfg := SessionConfig{
		EntryID: "entry-1", OutboundTag: "proxy-1",
		Ports: patcher.AllocatedPorts{ProbePort: proxy.port, MetricsPort: 1, APIPort: 2}, ProbeAuth: auth,
		Profile: enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL, StatsOverride: stats, DisableLoop: true,
	}
	if err := wd.StartSession(context.Background(), cfg); err != nil {
		t.Fatalf("first StartSession: %v", err)
	}
	if err := wd.StartSession(context.Background(), cfg); err != nil {
		t.Fatalf("repeat StartSession: %v", err)
	}

	stats.set(0, 0)
	_, _ = wd.Step(context.Background())
	clk.Set(1 * time.Second)
	stats.set(2048, 65536)
	_, _ = wd.Step(context.Background())

	headFail.Store(true)
	clk.Set(10 * time.Second)
	stats.set(10000, 65536)
	if dec1, _ := wd.Step(context.Background()); dec1.Action != ActionNone || dec1.Confirmations != 1 {
		t.Fatalf("expected 1st dead-pipe pending hysteresis, got %+v", dec1)
	}
	clk.Set(11 * time.Second)
	stats.set(14000, 65536)
	if dec2, _ := wd.Step(context.Background()); dec2.Action != ActionEmitDegraded || dec2.ReasonCode != enginev1.ReasonCode_REASON_CODE_DEAD_PIPE {
		t.Fatalf("expected DEAD_PIPE on 2nd confirmation, got %+v", dec2)
	}

	directAlive.Store(false)
	clk.Set(12 * time.Second)
	stats.set(18000, 65536)
	_, _ = wd.Step(context.Background())
	clk.Set(13 * time.Second)
	stats.set(22000, 65536)
	if decNet, _ := wd.Step(context.Background()); decNet.Action != ActionEmitNetDown || decNet.ReasonCode != enginev1.ReasonCode_REASON_CODE_NET_DOWN {
		t.Fatalf("expected NET_DOWN when direct internet down, got %+v", decNet)
	}
	wd.StopSession()
	wd.StopSession()
}

func TestNegative_InvalidInputsAndLimits(t *testing.T) {
	if _, err := ParseExpvarStats([]byte(`not-json`), "proxy", "direct"); err == nil {
		t.Fatalf("expected error for malformed JSON")
	}
	if _, err := ParseExpvarStats([]byte(`{"memstats":{}}`), "proxy", "direct"); err == nil {
		t.Fatalf("expected error for missing stats.outbound")
	}
	if _, err := ParseExpvarStats([]byte(`{"stats":{"outbound":{"proxy":{"uplink":-5}}}}`), "proxy", "direct"); err == nil {
		t.Fatalf("expected error for negative counter")
	}

	pc := NewProbeClient(NewSyntheticClock(time.Time{}))
	if res := pc.VerifyPhase2(context.Background(), Phase2Target{Endpoint: ProbeEndpoint{Port: 0}}); res.Passed || res.ReasonCode != enginev1.ReasonCode_REASON_CODE_CONFIG_INVALID {
		t.Fatalf("expected CONFIG_INVALID for port=0, got %+v", res)
	}
	if err := pc.ProbeHead(context.Background(), ProbeEndpoint{Port: -1}, DefaultHeadURL); err == nil {
		t.Fatalf("expected error for invalid ProbeHead port")
	}

	proxy := startTestSOCKS5Proxy(t, "good-user", "good-pass")
	locSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ip":"1.2.3.4","countryCode":"US"}`))
	}))
	bigSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(bytes.Repeat([]byte("X"), MaxLocationBodyBytes+10))
	}))
	defer locSrv.Close()
	defer bigSrv.Close()

	if _, err := pc.FetchLocation(context.Background(), ProbeEndpoint{Host: "127.0.0.1", Port: proxy.port, Auth: patcher.ProbeAuth{Username: "bad", Password: "wrong"}}, locSrv.URL); err == nil {
		t.Fatalf("expected SOCKS5 auth rejection")
	}
	if _, err := pc.FetchLocation(context.Background(), ProbeEndpoint{Host: "127.0.0.1", Port: proxy.port, Auth: patcher.ProbeAuth{Username: "good-user", Password: "good-pass"}}, bigSrv.URL); err == nil {
		t.Fatalf("expected error for >64 KiB locationUrl body")
	}
	if _, _, err := ParseLocationResponse([]byte(`{"ip":"not-an-ip","countryCode":"DE"}`)); err == nil {
		t.Fatalf("expected error for invalid exit IP")
	}
	if ip, cc, err := ParseLocationResponse([]byte("ip=198.51.100.42\nloc=NL\n")); err != nil || ip != "198.51.100.42" || cc != "NL" {
		t.Fatalf("expected cloudflare trace parse {198.51.100.42, NL}, got {%s, %s} err=%v", ip, cc, err)
	}

	wd := New(Config{})
	defer wd.Close()
	if err := wd.StartSession(context.Background(), SessionConfig{OutboundTag: "", Ports: patcher.AllocatedPorts{ProbePort: proxy.port}}); err == nil {
		t.Fatalf("expected error for empty outbound tag")
	}
	if err := wd.StartSession(context.Background(), SessionConfig{OutboundTag: "proxy", Ports: patcher.AllocatedPorts{ProbePort: 0}}); err == nil {
		t.Fatalf("expected error for invalid probe port")
	}

	for _, raw := range DefaultDirectProbeURLs {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || net.ParseIP(u.Hostname()) == nil {
			t.Fatalf("DefaultDirectProbeURLs must be numeric HTTPS IPs, got %q", raw)
		}
	}
	redirSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://unreachable.invalid/", http.StatusFound)
	}))
	defer redirSrv.Close()
	if ok, err := (&HTTPDirectProber{URLs: []string{redirSrv.URL}, Timeout: 2 * time.Second}).ProbeDirectInternet(context.Background()); err != nil || !ok {
		t.Fatalf("HTTPDirectProber must stop on redirect without DNS lookup, got ok=%v err=%v", ok, err)
	}
}

func mustHostPort(t *testing.T, rawURL string) string {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse url %s: %v", rawURL, err)
	}
	return u.Host
}

func mustPort(t *testing.T, rawURL string) int {
	t.Helper()
	u, err := url.Parse(rawURL)
	if err != nil {
		t.Fatalf("parse url %s: %v", rawURL, err)
	}
	p, err := strconv.Atoi(u.Port())
	if err != nil {
		t.Fatalf("parse port %s: %v", rawURL, err)
	}
	return p
}

func decodeTestGetStatsName(b []byte) string {
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return ""
		}
		b = b[n:]
		if num == 1 && typ == protowire.BytesType {
			s, m := protowire.ConsumeString(b)
			if m < 0 {
				return ""
			}
			return s
		}
		m := protowire.ConsumeFieldValue(num, typ, b)
		if m < 0 {
			return ""
		}
		b = b[m:]
	}
	return ""
}

func encodeTestGetStatsResponse(name string, value int64) []byte {
	var stat []byte
	stat = protowire.AppendTag(stat, 1, protowire.BytesType)
	stat = protowire.AppendString(stat, name)
	stat = protowire.AppendTag(stat, 2, protowire.VarintType)
	stat = protowire.AppendVarint(stat, uint64(value))
	var resp []byte
	resp = protowire.AppendTag(resp, 1, protowire.BytesType)
	resp = protowire.AppendBytes(resp, stat)
	return resp
}
