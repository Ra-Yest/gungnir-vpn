package enginesim

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

func TestAllScenariosDeterministicReplay(t *testing.T) {
	all, err := LoadAllScenarios("scenarios")
	if err != nil {
		t.Fatalf("LoadAllScenarios: %v", err)
	}

	expected := map[string]struct {
		state  rpc.ConnectionState
		reason string
	}{
		"happy-path":        {rpc.ConnectionStateConnectedVerified, ""},
		"stall-16kb":        {rpc.ConnectionStateConnectedVerified, ""},
		"stub-subscription": {rpc.ConnectionStateAttention, string(rpc.ReasonSubStub)},
		"hwid-limit":        {rpc.ConnectionStateAttention, string(rpc.ReasonHwidLimit)},
		"quota-90":          {rpc.ConnectionStateAttention, string(rpc.ReasonSubQuota)},
		"offline-flap":      {rpc.ConnectionStateConnectedVerified, ""},
		"core-crash":        {rpc.ConnectionStateFault, string(rpc.ReasonCoreCrash)},
		"expired":           {rpc.ConnectionStateAttention, string(rpc.ReasonSubExpired)},
		"rollback-applying": {rpc.ConnectionStateConnectedVerified, string(rpc.ReasonRollbackApplied)},
	}

	for _, name := range RequiredScenarioNames {
		sc := all[name]
		t.Run(name, func(t *testing.T) {
			sim, err := NewSimulator(sc, WithTimeScale(0), WithNowFunc(func() int64 { return 1795251000 }))
			if err != nil {
				t.Fatalf("NewSimulator: %v", err)
			}

			evCh, unsub := sim.Subscribe(len(sc.Steps) + 8)
			defer unsub()

			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			if err := sim.PlaySync(ctx); err != nil {
				t.Fatalf("PlaySync: %v", err)
			}

			log := sim.EventLog()
			if len(log) != len(sc.Steps) {
				t.Fatalf("event count=%d, want %d", len(log), len(sc.Steps))
			}

			for i, env := range log {
				wantSeq := int64(i + 1)
				if env.Seq != wantSeq {
					t.Fatalf("event[%d].Seq=%d, want %d", i, env.Seq, wantSeq)
				}
				select {
				case line := <-evCh:
					parsed, err := rpc.ParseEvent(bytes.TrimSpace(line))
					if err != nil {
						t.Fatalf("ParseEvent: %v", err)
					}
					if parsed.Seq != wantSeq {
						t.Fatalf("streamed seq=%d, want %d", parsed.Seq, wantSeq)
					}
				default:
					t.Fatalf("missing streamed event for seq=%d", wantSeq)
				}
			}

			snap := sim.Snapshot()
			if snap.Seq != int64(len(sc.Steps)) {
				t.Fatalf("final snapshot seq=%d, want %d", snap.Seq, len(sc.Steps))
			}
			want := expected[name]
			if snap.State != want.state {
				t.Fatalf("final state=%q, want %q", snap.State, want.state)
			}
			gotReason := ""
			if snap.ReasonCode != nil {
				gotReason = *snap.ReasonCode
			}
			if gotReason != want.reason {
				t.Fatalf("final reason=%q, want %q", gotReason, want.reason)
			}
		})
	}
}

func TestAll16RPCMethodsAndValidationGuards(t *testing.T) {
	sc, err := LoadScenarioFile("scenarios/happy-path.yaml")
	if err != nil {
		t.Fatalf("LoadScenarioFile: %v", err)
	}
	sim, err := NewSimulator(sc, WithTimeScale(0), WithRequireSessionToken(true), WithNowFunc(func() int64 { return 1795252000 }))
	if err != nil {
		t.Fatalf("NewSimulator: %v", err)
	}

	c1, c2 := net.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go func() { _ = ServeConn(ctx, sim, c1) }()

	client := NewClient(c2)
	defer client.Close()

	// Before hello, calling state.snapshot must fail due to WithRequireSessionToken(true).
	if _, err := client.StateSnapshot(ctx); err == nil {
		t.Fatal("expected error before hello when requireSessionToken=true")
	}

	// 1. hello
	helloResp, err := client.Hello(ctx, rpc.HelloRequest{ClientVersion: "test", Platform: "windows", Protocol: 1})
	if err != nil {
		t.Fatalf("hello: %v", err)
	}
	if helloResp.Protocol != rpc.ProtocolVersion || helloResp.SessionToken == "" || helloResp.XrayVersion != SimulatedXrayVersion {
		t.Fatalf("unexpected hello response: %+v", helloResp)
	}

	// 2. state.snapshot
	snap, err := client.StateSnapshot(ctx)
	if err != nil {
		t.Fatalf("state.snapshot: %v", err)
	}
	if snap.Seq != 0 || snap.State != rpc.ConnectionStateIdle {
		t.Fatalf("unexpected initial snapshot: %+v", snap)
	}

	// 3. subscription.add (valid + rejected schemes)
	if err := client.Call(ctx, rpc.MethodSubscriptionAdd, rpc.SubscriptionAddRequest{URL: "file:///C:/Windows/win.ini"}, nil); err == nil {
		t.Fatal("expected file:// subscription URL to be rejected")
	}
	var addResp rpc.SubscriptionAddResponse
	if err := client.Call(ctx, rpc.MethodSubscriptionAdd, rpc.SubscriptionAddRequest{URL: "https://panel.example.invalid/cabinet"}, &addResp); err != nil {
		t.Fatalf("subscription.add: %v", err)
	}
	if addResp.Subscription.ID == "" || len(addResp.Subscription.Entries) == 0 {
		t.Fatalf("unexpected added subscription: %+v", addResp.Subscription)
	}

	// 4. subscription.refresh
	var refResp rpc.SubscriptionRefreshResponse
	if err := client.Call(ctx, rpc.MethodSubscriptionRefresh, rpc.SubscriptionRefreshRequest{SubscriptionID: addResp.Subscription.ID}, &refResp); err != nil {
		t.Fatalf("subscription.refresh: %v", err)
	}
	if refResp.UpdatedAtUnix != 1795252000 || len(refResp.Subscriptions) < 2 {
		t.Fatalf("unexpected refresh response: %+v", refResp)
	}

	// 5. subscription.list
	listResp, err := client.SubscriptionList(ctx)
	if err != nil {
		t.Fatalf("subscription.list: %v", err)
	}
	if len(listResp.Subscriptions) < 2 {
		t.Fatalf("expected >= 2 subscriptions, got %d", len(listResp.Subscriptions))
	}

	// 6. server.select
	var selResp rpc.ServerSelectResponse
	if err := client.Call(ctx, rpc.MethodServerSelect, rpc.ServerSelectRequest{
		SubscriptionID: "sub-primary",
		EntryID:        "entry-de-02",
	}, &selResp); err != nil {
		t.Fatalf("server.select: %v", err)
	}
	if selResp.SelectedEntryID != "entry-de-02" {
		t.Fatalf("selectedEntryId=%q, want entry-de-02", selResp.SelectedEntryID)
	}

	// 7. connect & 8. disconnect
	connResp, err := client.Connect(ctx, rpc.ConnectRequest{Mode: rpc.OperationModeHybrid})
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if connResp.Mode != rpc.OperationModeHybrid {
		t.Fatalf("connect mode=%q, want hybrid", connResp.Mode)
	}
	waitForState(t, sim, rpc.ConnectionStateConnectedVerified, 2*time.Second)

	discResp, err := client.Disconnect(ctx)
	if err != nil {
		t.Fatalf("disconnect: %v", err)
	}
	if discResp.State != rpc.ConnectionStateIdle {
		t.Fatalf("disconnect state=%q, want Idle", discResp.State)
	}

	// 9. settings.get & 10. settings.set
	var cfg rpc.Settings
	if err := client.Call(ctx, rpc.MethodSettingsGet, rpc.EmptyParams{}, &cfg); err != nil {
		t.Fatalf("settings.get: %v", err)
	}
	badMTU := int64(1000)
	badCfg := cfg
	badCfg.MTU = &badMTU
	if err := client.Call(ctx, rpc.MethodSettingsSet, rpc.SettingsSetRequest{Settings: badCfg}, nil); err == nil {
		t.Fatal("expected out-of-range MTU to be rejected")
	}

	cfg.RUServicesDirect = true
	cfg.DomainRules = []rpc.DomainRule{{Pattern: "corp.example.com", Action: rpc.DomainRuleActionDirect}}
	var setResp rpc.SettingsSetResponse
	if err := client.Call(ctx, rpc.MethodSettingsSet, rpc.SettingsSetRequest{Settings: cfg}, &setResp); err != nil {
		t.Fatalf("settings.set: %v", err)
	}
	if !setResp.Applied || !setResp.Settings.RUServicesDirect {
		t.Fatalf("unexpected settings.set response: %+v", setResp)
	}

	// 11. speed.sparkline
	var sparkResp rpc.SpeedSparklineResponse
	if err := client.Call(ctx, rpc.MethodSpeedSparkline, rpc.SpeedSparklineRequest{Points: 10}, &sparkResp); err != nil {
		t.Fatalf("speed.sparkline: %v", err)
	}
	if sparkResp.IntervalSeconds != 1 || len(sparkResp.Samples) == 0 {
		t.Fatalf("unexpected sparkline response: %+v", sparkResp)
	}

	// 12. timeline.list (with rollback-applying or happy-path empty slice check)
	var tlResp rpc.TimelineListResponse
	if err := client.Call(ctx, rpc.MethodTimelineList, rpc.TimelineListRequest{Limit: 20}, &tlResp); err != nil {
		t.Fatalf("timeline.list: %v", err)
	}
	if tlResp.Events == nil {
		t.Fatal("timeline.list events slice must be non-nil")
	}

	// 13. route.test
	var routeUser rpc.RouteTestResult
	if err := client.Call(ctx, rpc.MethodRouteTest, rpc.RouteTestRequest{Target: "api.corp.example.com"}, &routeUser); err != nil {
		t.Fatalf("route.test user: %v", err)
	}
	if routeUser.OutboundTag != "direct" || routeUser.MatchedRuleSource != "user" {
		t.Fatalf("unexpected route.test user result: %+v", routeUser)
	}
	var routeRU rpc.RouteTestResult
	if err := client.Call(ctx, rpc.MethodRouteTest, rpc.RouteTestRequest{Target: "gosuslugi.ru"}, &routeRU); err != nil {
		t.Fatalf("route.test ru: %v", err)
	}
	if routeRU.OutboundTag != "direct" || routeRU.MatchedRuleSource != "ru-preset" {
		t.Fatalf("unexpected route.test ru result: %+v", routeRU)
	}

	// 14. net.reset
	var netResp rpc.NetResetResponse
	if err := client.Call(ctx, rpc.MethodNetReset, rpc.EmptyParams{}, &netResp); err != nil {
		t.Fatalf("net.reset: %v", err)
	}
	if !netResp.OK || !netResp.WFPCleared {
		t.Fatalf("unexpected net.reset response: %+v", netResp)
	}

	// 15. discord.clearCache
	var discCache rpc.DiscordClearCacheResponse
	if err := client.Call(ctx, rpc.MethodDiscordClearCache, rpc.EmptyParams{}, &discCache); err != nil {
		t.Fatalf("discord.clearCache: %v", err)
	}
	if !discCache.OK || len(discCache.ClearedChannels) != 4 {
		t.Fatalf("unexpected discord.clearCache response: %+v", discCache)
	}

	// 16. diagnostics.export
	var diagResp rpc.DiagnosticsExportResponse
	if err := client.Call(ctx, rpc.MethodDiagnosticsExport, rpc.DiagnosticsExportRequest{IncludeLogs: true}, &diagResp); err != nil {
		t.Fatalf("diagnostics.export: %v", err)
	}
	if !diagResp.Masked || !strings.Contains(diagResp.Content, "MASKED") {
		t.Fatalf("unexpected diagnostics.export response: %+v", diagResp)
	}

	// Security & size guards via HandleLine
	rawJSONReq := []byte(`{"jsonrpc":"2.0","id":"sec-1","method":"state.snapshot","params":{"rawJson":"{}"}}`)
	errBytes := sim.HandleLine(rawJSONReq, &SessionContext{HelloCalled: true, SessionToken: helloResp.SessionToken})
	var errResp rpc.RpcResponse
	if err := rpc.DecodeStrict(errBytes, &errResp); err != nil || errResp.Error == nil {
		t.Fatalf("expected error response for rawJson, got %s", string(errBytes))
	}

	unknownMethodReq := []byte(`{"jsonrpc":"2.0","id":"unk-1","method":"shell.exec"}`)
	errBytes = sim.HandleLine(unknownMethodReq, &SessionContext{HelloCalled: true, SessionToken: helloResp.SessionToken})
	if err := rpc.DecodeStrict(errBytes, &errResp); err != nil || errResp.Error == nil || errResp.Error.Code != rpcCodeMethodNotFound {
		t.Fatalf("expected -32601 for unknown method, got %s", string(errBytes))
	}
}

func TestOversizedIncomingMessageRejected(t *testing.T) {
	sc, err := LoadScenarioFile("scenarios/happy-path.yaml")
	if err != nil {
		t.Fatalf("LoadScenarioFile: %v", err)
	}
	sim, err := NewSimulator(sc, WithTimeScale(0))
	if err != nil {
		t.Fatalf("NewSimulator: %v", err)
	}

	oversized := fmt.Sprintf(`{"jsonrpc":"2.0","id":"big-1","method":"route.test","params":{"target":%q}}`, strings.Repeat("a", rpc.MaxMessageBytes+100)) + "\n"
	var out bytes.Buffer
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	if err := ServeStream(ctx, sim, strings.NewReader(oversized), &out); err != nil {
		t.Fatalf("ServeStream: %v", err)
	}
	var resp rpc.RpcResponse
	if err := rpc.DecodeStrict(bytes.TrimSpace(out.Bytes()), &resp); err != nil || resp.Error == nil {
		t.Fatalf("expected RpcError for oversized message, got %q (err=%v)", out.String(), err)
	}
}

func TestTCPIntegrationHelloSnapshotConnectDisconnect(t *testing.T) {
	sc, err := LoadScenarioFile("scenarios/stall-16kb.yaml")
	if err != nil {
		t.Fatalf("LoadScenarioFile: %v", err)
	}
	sim, err := NewSimulator(sc, WithTimeScale(0))
	if err != nil {
		t.Fatalf("NewSimulator: %v", err)
	}

	ln, err := Listen("tcp://127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	srvCtx, srvCancel := context.WithCancel(context.Background())
	defer srvCancel()
	srvDone := make(chan error, 1)
	go func() {
		srvDone <- ServeListener(srvCtx, sim, ln)
	}()

	addr := "tcp://" + ln.Addr().String()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := Dial(ctx, addr)
	if err != nil {
		t.Fatalf("Dial(%s): %v", addr, err)
	}
	defer client.Close()

	hello, err := client.Hello(ctx, rpc.HelloRequest{ClientVersion: "it-test", Platform: "go", Protocol: 1})
	if err != nil {
		t.Fatalf("Hello: %v", err)
	}
	if hello.Protocol != 1 {
		t.Fatalf("protocol=%d, want 1", hello.Protocol)
	}

	snap0, err := client.StateSnapshot(ctx)
	if err != nil {
		t.Fatalf("StateSnapshot: %v", err)
	}
	if snap0.Seq != 0 || snap0.State != rpc.ConnectionStateIdle {
		t.Fatalf("unexpected initial snapshot: %+v", snap0)
	}

	if _, err := client.Connect(ctx, rpc.ConnectRequest{}); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	// Collect all scenario events and verify strictly monotonic seq=1..N.
	var lastSeq int64
	for i := 0; i < len(sc.Steps); i++ {
		select {
		case env := <-client.Events():
			if env.Seq != lastSeq+1 {
				t.Fatalf("non-monotonic seq: got %d after %d", env.Seq, lastSeq)
			}
			lastSeq = env.Seq
		case <-ctx.Done():
			t.Fatalf("timed out waiting for event %d/%d", i+1, len(sc.Steps))
		}
	}

	snapAfterConnect, err := client.StateSnapshot(ctx)
	if err != nil {
		t.Fatalf("StateSnapshot after connect: %v", err)
	}
	if snapAfterConnect.State != rpc.ConnectionStateConnectedVerified || snapAfterConnect.Seq != int64(len(sc.Steps)) {
		t.Fatalf("unexpected snapshot after replay: %+v", snapAfterConnect)
	}

	disc, err := client.Disconnect(ctx)
	if err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	if disc.State != rpc.ConnectionStateIdle {
		t.Fatalf("Disconnect state=%q, want Idle", disc.State)
	}

	// Expect Stopping and Idle events emitted with monotonic seq.
	for _, wantState := range []rpc.ConnectionState{rpc.ConnectionStateStopping, rpc.ConnectionStateIdle} {
		select {
		case env := <-client.Events():
			if env.Seq != lastSeq+1 {
				t.Fatalf("disconnect seq=%d, want %d", env.Seq, lastSeq+1)
			}
			lastSeq = env.Seq
			var ev rpc.StateChangedEvent
			if err := rpc.DecodeStrict(env.Payload, &ev); err != nil {
				t.Fatalf("DecodeStrict StateChanged: %v", err)
			}
			if ev.State != wantState {
				t.Fatalf("disconnect event state=%q, want %q", ev.State, wantState)
			}
		case <-ctx.Done():
			t.Fatalf("timed out waiting for disconnect event %q", wantState)
		}
	}

	snapEnd, err := client.StateSnapshot(ctx)
	if err != nil {
		t.Fatalf("StateSnapshot after disconnect: %v", err)
	}
	if snapEnd.State != rpc.ConnectionStateIdle || snapEnd.Seq != lastSeq {
		t.Fatalf("unexpected final snapshot: %+v (lastSeq=%d)", snapEnd, lastSeq)
	}

	srvCancel()
	if err := <-srvDone; err != nil {
		t.Fatalf("ServeListener: %v", err)
	}
}

func TestTCPIntegrationSeqGapHandling(t *testing.T) {
	sc, err := LoadScenarioFile("scenarios/happy-path.yaml")
	if err != nil {
		t.Fatalf("LoadScenarioFile: %v", err)
	}
	// Use a small positive scale so events trickle in cleanly over the TCP proxy.
	sim, err := NewSimulator(sc, WithTimeScale(0.01))
	if err != nil {
		t.Fatalf("NewSimulator: %v", err)
	}

	ln, err := Listen("tcp://127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	srvCtx, srvCancel := context.WithCancel(context.Background())
	defer srvCancel()
	go func() { _ = ServeListener(srvCtx, sim, ln) }()

	// Create a TCP connection and wrap it with a filter that drops EventEnvelope seq==2.
	rawConn, err := net.DialTimeout("tcp", ln.Addr().String(), 2*time.Second)
	if err != nil {
		t.Fatalf("net.DialTimeout: %v", err)
	}
	dropConn := newDropSeqConn(rawConn, 2)

	var (
		mu          sync.Mutex
		gapExpected int64
		gapGot      int64
	)
	gapDetected := make(chan struct{}, 1)
	resynced := make(chan rpc.StateSnapshot, 1)

	client := NewClient(
		dropConn,
		WithOnSeqGap(func(expected, got int64) {
			mu.Lock()
			gapExpected = expected
			gapGot = got
			mu.Unlock()
			select {
			case gapDetected <- struct{}{}:
			default:
			}
		}),
		WithOnResync(func(snap rpc.StateSnapshot) {
			select {
			case resynced <- snap:
			default:
			}
		}),
	)
	defer client.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if _, err := client.Hello(ctx, rpc.HelloRequest{Protocol: 1}); err != nil {
		t.Fatalf("Hello: %v", err)
	}
	if _, err := client.StateSnapshot(ctx); err != nil {
		t.Fatalf("initial StateSnapshot: %v", err)
	}
	if _, err := client.Connect(ctx, rpc.ConnectRequest{}); err != nil {
		t.Fatalf("Connect: %v", err)
	}

	select {
	case <-gapDetected:
	case <-ctx.Done():
		t.Fatal("timed out waiting for seq gap detection")
	}

	mu.Lock()
	if gapExpected != 2 || gapGot != 3 {
		t.Fatalf("expected gap (expected=2, got=3), got (%d, %d)", gapExpected, gapGot)
	}
	mu.Unlock()

	select {
	case snap := <-resynced:
		if snap.Seq < 3 {
			t.Fatalf("expected resynced snapshot seq >= 3, got %d", snap.Seq)
		}
		if client.LastSeq() < snap.Seq {
			t.Fatalf("client LastSeq=%d < resynced snap.Seq=%d", client.LastSeq(), snap.Seq)
		}
	case <-ctx.Done():
		t.Fatal("timed out waiting for automatic state.snapshot resync")
	}
}

func TestStdioStreamIntegration(t *testing.T) {
	sc, err := LoadScenarioFile("scenarios/core-crash.yaml")
	if err != nil {
		t.Fatalf("LoadScenarioFile: %v", err)
	}
	sim, err := NewSimulator(sc, WithTimeScale(0))
	if err != nil {
		t.Fatalf("NewSimulator: %v", err)
	}

	// Pair two io.Pipe streams to simulate stdin/stdout.
	srvInR, cliOutW := io.Pipe()
	cliInR, srvOutW := io.Pipe()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	go func() {
		_ = ServeStream(ctx, sim, srvInR, srvOutW)
	}()

	rwc := struct {
		io.Reader
		io.Writer
		io.Closer
	}{
		Reader: cliInR,
		Writer: cliOutW,
		Closer: closerFunc(func() error {
			_ = cliOutW.Close()
			_ = cliInR.Close()
			return nil
		}),
	}
	client := NewClient(rwc)
	defer client.Close()

	if _, err := client.Hello(ctx, rpc.HelloRequest{Protocol: 1}); err != nil {
		t.Fatalf("stdio Hello: %v", err)
	}
	if _, err := client.Connect(ctx, rpc.ConnectRequest{}); err != nil {
		t.Fatalf("stdio Connect: %v", err)
	}
	waitForState(t, sim, rpc.ConnectionStateFault, 2*time.Second)
	snap, err := client.StateSnapshot(ctx)
	if err != nil {
		t.Fatalf("stdio StateSnapshot: %v", err)
	}
	if snap.State != rpc.ConnectionStateFault || snap.ReasonCode == nil || *snap.ReasonCode != string(rpc.ReasonCoreCrash) {
		t.Fatalf("unexpected stdio snapshot: %+v", snap)
	}
}

func waitForState(t *testing.T, sim *Simulator, want rpc.ConnectionState, timeout time.Duration) {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for time.Now().Before(deadline) {
		if sim.Snapshot().State == want {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatalf("timed out waiting for state %q (current=%q)", want, sim.Snapshot().State)
}

type closerFunc func() error

func (f closerFunc) Close() error { return f() }

// dropSeqConn wraps a net.Conn and drops one specific EventEnvelope seq on Read to simulate IPC packet/frame loss.
type dropSeqConn struct {
	net.Conn
	dropSeq int64
	r       io.Reader
}

func newDropSeqConn(inner net.Conn, dropSeq int64) *dropSeqConn {
	pr, pw := io.Pipe()
	go func() {
		defer pw.Close()
		br := bufio.NewReader(inner)
		for {
			line, err := br.ReadBytes('\n')
			if len(line) > 0 {
				var probe struct {
					Seq     int64  `json:"seq"`
					JSONRPC string `json:"jsonrpc"`
				}
				if jErr := json.Unmarshal(bytes.TrimSpace(line), &probe); jErr == nil && probe.JSONRPC == "" && probe.Seq == dropSeq {
					// Drop this EventEnvelope deliberately so Client detects a seq gap.
				} else if _, wErr := pw.Write(line); wErr != nil {
					return
				}
			}
			if err != nil {
				if !errors.Is(err, io.EOF) {
					_ = pw.CloseWithError(err)
				}
				return
			}
		}
	}()
	return &dropSeqConn{Conn: inner, dropSeq: dropSeq, r: pr}
}

func (d *dropSeqConn) Read(p []byte) (int, error) {
	return d.r.Read(p)
}
