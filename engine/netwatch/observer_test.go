package netwatch

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

type syncFakeClock struct {
	mu  sync.RWMutex
	now time.Time
}

func newSyncFakeClock() *syncFakeClock           { return &syncFakeClock{now: time.Unix(1_700_000_000, 0)} }
func (c *syncFakeClock) Now() time.Time          { c.mu.RLock(); defer c.mu.RUnlock(); return c.now }
func (c *syncFakeClock) Advance(d time.Duration) { c.mu.Lock(); c.now = c.now.Add(d); c.mu.Unlock() }

type fakeTimer struct {
	ch      chan time.Time
	onReset func()
}

func newFakeTimer(onReset func()) *fakeTimer    { return &fakeTimer{ch: make(chan time.Time, 1), onReset: onReset} }
func (t *fakeTimer) C() <-chan time.Time        { return t.ch }
func (t *fakeTimer) Stop() bool                 { return true }
func (t *fakeTimer) Fire(now time.Time)         { select { case t.ch <- now: default: } }
func (t *fakeTimer) Reset(_ time.Duration) bool { if t.onReset != nil { t.onReset() }; return true }

func waitEvent(t *testing.T, ch <-chan rpc.NetChangedEvent) rpc.NetChangedEvent {
	t.Helper()
	select {
	case ev := <-ch:
		return ev
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for NetChangedEvent")
		return rpc.NetChangedEvent{}
	}
}

func assertNoEvent(t *testing.T, ch <-chan rpc.NetChangedEvent, wait time.Duration) {
	t.Helper()
	select {
	case ev := <-ch:
		t.Fatalf("unexpected NetChangedEvent: %+v", ev)
	case <-time.After(wait):
	}
}

func TestObserverEmitsDebouncedNetChangedAndPowerResume(t *testing.T) {
	clk := newSyncFakeClock()
	var mu sync.Mutex
	var latest *fakeTimer
	timerArmedCh := make(chan struct{}, 8)
	signalArmed := func() { notifyNonBlocking(timerArmedCh) }
	newTimer := func(_ time.Duration) Timer {
		ft := newFakeTimer(signalArmed)
		mu.Lock(); latest = ft; mu.Unlock()
		signalArmed()
		return ft
	}

	bridge := NewAndroidBridge(&AndroidNetworkReport{
		InterfaceName: "wlan0", Transport: "wifi", GatewayIP: "192.168.1.1",
		DNSServers: []string{"1.1.1.1", "8.8.8.8"}, Online: true,
	})
	defer bridge.Close()

	obs := NewObserver(ObserverConfig{Provider: bridge, Watcher: bridge, Debounce: 3 * time.Second, Clock: clk, NewTimer: newTimer})
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	errCh := make(chan error, 1)
	go func() { errCh <- obs.Run(ctx) }()

	if ev1 := waitEvent(t, obs.Events()); ev1.Epoch != 1 || !ev1.Online || ev1.Transport != rpc.NetworkTransportWifi || ev1.InterfaceName != "wlan0" {
		t.Fatalf("unexpected initial event: %+v", ev1)
	}

	// Transient drop followed by recovery before 3s emits nothing.
	bridge.ReportLost()
	<-timerArmedCh
	assertNoEvent(t, obs.Events(), 20*time.Millisecond)
	clk.Advance(2 * time.Second)
	bridge.ReportNetwork(AndroidNetworkReport{
		InterfaceName: "wlan0", Transport: "wifi", GatewayIP: "192.168.1.1",
		DNSServers: []string{"8.8.8.8", "1.1.1.1"}, Online: true,
	})
	assertNoEvent(t, obs.Events(), 20*time.Millisecond)
	if obs.Epoch() != 1 {
		t.Fatalf("expected epoch 1 after transient drop, got %d", obs.Epoch())
	}

	// Persistent switch to cellular emits after full 3s debounce.
	bridge.ReportNetwork(AndroidNetworkReport{
		InterfaceName: "rmnet0", Transport: "cellular", GatewayIP: "10.12.0.1", DNSServers: []string{"10.12.0.2"}, Online: true,
	})
	<-timerArmedCh
	assertNoEvent(t, obs.Events(), 20*time.Millisecond)
	clk.Advance(3 * time.Second)
	mu.Lock(); ft := latest; mu.Unlock()
	ft.Fire(clk.Now())

	ev2 := waitEvent(t, obs.Events())
	if ev2.Epoch != 2 || ev2.Transport != rpc.NetworkTransportCellular || !ev2.Online {
		t.Fatalf("unexpected cellular event: %+v", ev2)
	}

	// PowerBroadcast resume forces a NetChanged emission even when fingerprint is unchanged.
	obs.NotifyPowerResume()
	if ev3 := waitEvent(t, obs.Events()); ev3.Epoch != 3 || ev3.Fingerprint != ev2.Fingerprint {
		t.Fatalf("expected power resume epoch 3 with same fingerprint, got %+v", ev3)
	}
	if last, ok := obs.LastEvent(); !ok || last.Epoch != 3 {
		t.Fatalf("unexpected LastEvent: ok=%v last=%+v", ok, last)
	}

	bridge.SetCachedGeo("nl", "as60068")
	if snap, err := bridge.Snapshot(ctx); err != nil || snap.Country != "nl" || snap.ASN != "as60068" {
		t.Fatalf("unexpected geo snapshot: snap=%+v err=%v", snap, err)
	}
	bridge.SetScreenOff(true)
	if !bridge.IsScreenOff() {
		t.Fatal("expected IsScreenOff() to be true")
	}
	bridge.SetScreenOff(false)
	if bridge.IsScreenOff() {
		t.Fatal("expected IsScreenOff() to be false")
	}

	cancel()
	if err := <-errCh; err != context.Canceled {
		t.Fatalf("expected context.Canceled on shutdown, got %v", err)
	}
}
