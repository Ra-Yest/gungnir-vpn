package enginesim

import (
	"context"
	"errors"
	"io"
	"net"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

type failingWriter struct {
	err error
}

func (f failingWriter) Write([]byte) (int, error) {
	return 0, f.err
}

func TestServeConnNoGoroutineLeak(t *testing.T) {
	sc, err := LoadScenarioFile("scenarios/happy-path.yaml")
	if err != nil {
		t.Fatalf("LoadScenarioFile: %v", err)
	}
	sim, err := NewSimulator(sc, WithTimeScale(0))
	if err != nil {
		t.Fatalf("NewSimulator: %v", err)
	}

	srvCtx, srvCancel := context.WithCancel(context.Background())
	defer srvCancel()

	runBurst := func(n int) {
		for i := 0; i < n; i++ {
			c1, c2 := net.Pipe()
			done := make(chan error, 1)
			go func() {
				done <- ServeConn(srvCtx, sim, c1)
			}()
			_ = c2.Close()
			select {
			case <-done:
			case <-time.After(time.Second):
				t.Fatal("ServeConn did not exit after peer closed")
			}
			_ = c1.Close()
		}
	}

	// Warm up runtime and settle baseline goroutine count.
	runBurst(5)
	runtime.GC()
	time.Sleep(20 * time.Millisecond)
	base := runtime.NumGoroutine()

	const burst = 50
	runBurst(burst)
	runtime.GC()
	time.Sleep(30 * time.Millisecond)
	after := runtime.NumGoroutine()

	if after-base > 5 {
		t.Fatalf("goroutine leak detected: baseline=%d after %d ServeConn calls=%d", base, burst, after)
	}
}

func TestServeStreamWriteErrorDoesNotDeadlock(t *testing.T) {
	sc, err := LoadScenarioFile("scenarios/happy-path.yaml")
	if err != nil {
		t.Fatalf("LoadScenarioFile: %v", err)
	}
	sim, err := NewSimulator(sc, WithTimeScale(0))
	if err != nil {
		t.Fatalf("NewSimulator: %v", err)
	}

	reqLine := `{"jsonrpc":"2.0","id":"1","method":"state.snapshot"}` + "\n"
	// More than outCh capacity (128) lines to ensure ServeStream breaks out instead of blocking.
	input := strings.Repeat(reqLine, 200)
	writeErr := errors.New("broken writer")

	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	done := make(chan error, 1)
	go func() {
		done <- ServeStream(ctx, sim, strings.NewReader(input), failingWriter{err: writeErr})
	}()

	select {
	case err := <-done:
		if !errors.Is(err, writeErr) {
			t.Fatalf("ServeStream err=%v, want %v", err, writeErr)
		}
	case <-ctx.Done():
		t.Fatal("ServeStream deadlocked after writer failure")
	}
}

func TestClientContiguousEventsWithoutPriorSnapshot(t *testing.T) {
	sc, err := LoadScenarioFile("scenarios/happy-path.yaml")
	if err != nil {
		t.Fatalf("LoadScenarioFile: %v", err)
	}
	sim, err := NewSimulator(sc, WithTimeScale(0))
	if err != nil {
		t.Fatalf("NewSimulator: %v", err)
	}

	c1, c2 := net.Pipe()
	srvCtx, srvCancel := context.WithCancel(context.Background())
	defer srvCancel()
	go func() { _ = ServeConn(srvCtx, sim, c1) }()

	var gapCount atomic.Int32
	var resyncCount atomic.Int32
	client := NewClient(
		c2,
		WithOnSeqGap(func(expected, got int64) {
			gapCount.Add(1)
		}),
		WithOnResync(func(rpc.StateSnapshot) {
			resyncCount.Add(1)
		}),
	)
	defer client.Close()

	// Feed contiguous events seq=1, 2, 3 plus a duplicate seq=2 directly, without prior StateSnapshot.
	makeEv := func(seq int64) rpc.EventEnvelope {
		raw, err := rpc.EncodeEvent(seq, rpc.EventTypeStateChanged, rpc.StateChangedEvent{
			State:         rpc.ConnectionStateStarting,
			PreviousState: rpc.ConnectionStateIdle,
			Mode:          rpc.OperationModeVPN,
		})
		if err != nil {
			t.Fatalf("EncodeEvent: %v", err)
		}
		env, err := rpc.ParseEvent(raw)
		if err != nil {
			t.Fatalf("ParseEvent: %v", err)
		}
		return env
	}

	client.handleIncomingEvent(makeEv(1))
	client.handleIncomingEvent(makeEv(2))
	client.handleIncomingEvent(makeEv(2)) // duplicate must be dropped
	client.handleIncomingEvent(makeEv(3))

	if got := gapCount.Load(); got != 0 {
		t.Fatalf("unexpected seq gaps without prior snapshot: got %d, want 0", got)
	}
	if got := resyncCount.Load(); got != 0 {
		t.Fatalf("unexpected resyncs without prior snapshot: got %d, want 0", got)
	}
	if got := client.LastSeq(); got != 3 {
		t.Fatalf("LastSeq=%d, want 3", got)
	}
	// Exactly 3 events (seq 1, 2, 3) should be queued; duplicate seq 2 was dropped.
	for wantSeq := int64(1); wantSeq <= 3; wantSeq++ {
		select {
		case ev := <-client.Events():
			if ev.Seq != wantSeq {
				t.Fatalf("queued event seq=%d, want %d", ev.Seq, wantSeq)
			}
		default:
			t.Fatalf("missing queued event seq=%d", wantSeq)
		}
	}
	select {
	case extra := <-client.Events():
		t.Fatalf("unexpected extra queued event: %+v", extra)
	default:
	}

	// Now simulate a genuine gap (seq=5 after seq=3).
	var gotExpected, gotSeq int64
	gapSeen := make(chan struct{}, 1)
	resyncSeen := make(chan rpc.StateSnapshot, 1)
	client.onSeqGap = func(expected, got int64) {
		gotExpected = expected
		gotSeq = got
		select {
		case gapSeen <- struct{}{}:
		default:
		}
	}
	client.onResync = func(snap rpc.StateSnapshot) {
		select {
		case resyncSeen <- snap:
		default:
		}
	}

	client.handleIncomingEvent(makeEv(5))

	select {
	case <-gapSeen:
		if gotExpected != 4 || gotSeq != 5 {
			t.Fatalf("gap=(%d,%d), want (4,5)", gotExpected, gotSeq)
		}
	case <-time.After(time.Second):
		t.Fatal("expected gap callback for seq 5 after seq 3")
	}
	select {
	case <-resyncSeen:
	case <-time.After(time.Second):
		t.Fatal("expected resync callback after true gap")
	}
	_ = io.Discard
}

func TestConnectPreservesAddedSubscriptionsAndSettings(t *testing.T) {
	sc, err := LoadScenarioFile("scenarios/happy-path.yaml")
	if err != nil {
		t.Fatalf("LoadScenarioFile: %v", err)
	}
	sim, err := NewSimulator(sc, WithTimeScale(0))
	if err != nil {
		t.Fatalf("NewSimulator: %v", err)
	}

	c1, c2 := net.Pipe()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	go func() { _ = ServeConn(ctx, sim, c1) }()

	client := NewClient(c2)
	defer client.Close()

	if _, err := client.Hello(ctx, rpc.HelloRequest{Protocol: 1}); err != nil {
		t.Fatalf("Hello: %v", err)
	}

	var addResp rpc.SubscriptionAddResponse
	if err := client.Call(ctx, rpc.MethodSubscriptionAdd, rpc.SubscriptionAddRequest{URL: "https://panel.example.invalid/custom"}, &addResp); err != nil {
		t.Fatalf("subscription.add: %v", err)
	}
	addedSub := addResp.Subscription

	var cfg rpc.Settings
	if err := client.Call(ctx, rpc.MethodSettingsGet, rpc.EmptyParams{}, &cfg); err != nil {
		t.Fatalf("settings.get: %v", err)
	}
	cfg.RUServicesDirect = true
	cfg.Mode = rpc.OperationModeHybrid
	cfg.DomainRules = []rpc.DomainRule{{Pattern: "custom.example.org", Action: rpc.DomainRuleActionDirect}}
	var setResp rpc.SettingsSetResponse
	if err := client.Call(ctx, rpc.MethodSettingsSet, rpc.SettingsSetRequest{Settings: cfg}, &setResp); err != nil {
		t.Fatalf("settings.set: %v", err)
	}

	connResp, err := client.Connect(ctx, rpc.ConnectRequest{
		SubscriptionID: addedSub.ID,
		EntryID:        addedSub.Entries[0].ID,
	})
	if err != nil {
		t.Fatalf("connect with added subscription: %v", err)
	}
	if connResp.Mode != rpc.OperationModeHybrid {
		t.Fatalf("connect mode=%q, want preserved settings mode hybrid", connResp.Mode)
	}
	waitForState(t, sim, rpc.ConnectionStateConnectedVerified, 2*time.Second)

	listResp, err := client.SubscriptionList(ctx)
	if err != nil {
		t.Fatalf("subscription.list after connect: %v", err)
	}
	found := false
	for _, sub := range listResp.Subscriptions {
		if sub.ID == addedSub.ID {
			found = true
			break
		}
	}
	if !found {
		t.Fatalf("added subscription %q was wiped on connect", addedSub.ID)
	}

	var gotCfg rpc.Settings
	if err := client.Call(ctx, rpc.MethodSettingsGet, rpc.EmptyParams{}, &gotCfg); err != nil {
		t.Fatalf("settings.get after connect: %v", err)
	}
	if !gotCfg.RUServicesDirect || gotCfg.Mode != rpc.OperationModeHybrid || len(gotCfg.DomainRules) != 1 {
		t.Fatalf("settings were wiped on connect: %+v", gotCfg)
	}
}
