package netwatch

import (
	"testing"
	"time"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

type fakeClock struct{ now time.Time }

func newFakeClock() *fakeClock               { return &fakeClock{now: time.Unix(1_700_000_000, 0)} }
func (c *fakeClock) Now() time.Time          { return c.now }
func (c *fakeClock) Advance(d time.Duration) { c.now = c.now.Add(d) }

func netSnap(iface string, tr rpc.NetworkTransport, gw string, dns ...string) Snapshot {
	return Snapshot{
		InterfaceName: iface,
		Transport:     tr,
		GatewayIP:     gw,
		DNSServers:    dns,
		Online:        true,
	}
}

func TestComputeFingerprintDeterministicWithoutSSIDOrLocation(t *testing.T) {
	a := ComputeFingerprint(FingerprintInput{
		Transport: rpc.NetworkTransportWifi, GatewayIP: "192.168.1.1",
		DNSServers: []string{"8.8.8.8", "1.1.1.1", "8.8.8.8"}, Country: "de", ASN: "as24940",
	})
	b := ComputeFingerprint(FingerprintInput{
		Transport: "wifi", GatewayIP: " 192.168.1.1 ",
		DNSServers: []string{"1.1.1.1", " 8.8.8.8 "}, Country: "DE", ASN: "AS24940",
	})
	if a != b {
		t.Fatalf("expected identical fingerprints regardless of DNS order/whitespace/case: %q vs %q", a, b)
	}

	c := ComputeFingerprint(FingerprintInput{
		Transport: rpc.NetworkTransportWifi, GatewayIP: "192.168.1.2",
		DNSServers: []string{"1.1.1.1", "8.8.8.8"}, Country: "DE", ASN: "AS24940",
	})
	if a == c {
		t.Fatalf("expected different gateway IP to produce different fingerprint: %q", a)
	}

	gOnly := ComputeFingerprint(FingerprintInput{Transport: rpc.NetworkTransportEthernet, GatewayIP: "10.0.0.1"})
	dOnly := ComputeFingerprint(FingerprintInput{Transport: rpc.NetworkTransportEthernet, DNSServers: []string{"10.0.0.1"}})
	if gOnly == dOnly {
		t.Fatalf("expected gateway-only and dns-only fingerprints to differ: %q", gOnly)
	}

	v4 := ComputeFingerprint(FingerprintInput{
		Transport: rpc.NetworkTransportCellular, GatewayIP: "10.0.0.1", DNSServers: []string{"1.1.1.1"},
	})
	v4Mapped := ComputeFingerprint(FingerprintInput{
		Transport: rpc.NetworkTransportCellular, GatewayIP: "::ffff:10.0.0.1", DNSServers: []string{"::ffff:1.1.1.1"},
	})
	if v4 != v4Mapped {
		t.Fatalf("expected IPv4 and IPv4-mapped IPv6 to match: %q vs %q", v4, v4Mapped)
	}
}

func TestDebounceSuppressesTransientDropAndEmitsOfflineAfter3s(t *testing.T) {
	clk := newFakeClock()
	wifi := netSnap("wlan0", rpc.NetworkTransportWifi, "192.168.1.1", "1.1.1.1")
	offline := Snapshot{InterfaceName: "wlan0", Transport: rpc.NetworkTransportWifi, Online: false}
	d := NewDebouncer(Config{Clock: clk, Initial: &wifi})

	// Transient drop for 2.9s should be suppressed.
	if ev, ok := d.Observe(offline); ok {
		t.Fatalf("unexpected immediate offline event: %+v", ev)
	}
	clk.Advance(2900 * time.Millisecond)
	if ev, ok := d.Poll(); ok {
		t.Fatalf("unexpected offline event before 3s: %+v", ev)
	}
	if ev, ok := d.Observe(wifi); ok {
		t.Fatalf("unexpected event on recovery before 3s: %+v", ev)
	}
	clk.Advance(5 * time.Second)
	if ev, ok := d.Poll(); ok {
		t.Fatalf("unexpected delayed event after recovery: %+v", ev)
	}
	if d.Epoch() != 1 {
		t.Fatalf("expected epoch to remain 1, got %d", d.Epoch())
	}

	// Sustained drop >= 3s must emit Offline.
	if ev, ok := d.Observe(offline); ok {
		t.Fatalf("unexpected immediate offline event: %+v", ev)
	}
	clk.Advance(2999 * time.Millisecond)
	if _, ok := d.Poll(); ok {
		t.Fatalf("expected no offline event at 2999ms")
	}
	clk.Advance(1 * time.Millisecond)
	ev, ok := d.Poll()
	if !ok || ev.Online || ev.Epoch != 2 {
		t.Fatalf("expected offline event at 3000ms with epoch 2, got ok=%v ev=%+v", ok, ev)
	}
}

func TestDebounceWifiCellularEthernetTransitions(t *testing.T) {
	clk := newFakeClock()
	d := NewDebouncer(Config{Clock: clk})

	wifi := netSnap("wlan0", rpc.NetworkTransportWifi, "192.168.1.1", "192.168.1.1")
	ev, ok := d.Observe(wifi)
	if !ok || ev.Epoch != 1 || ev.Transport != rpc.NetworkTransportWifi || !ev.Online {
		t.Fatalf("expected initial wifi event epoch 1, got ok=%v ev=%+v", ok, ev)
	}

	lte := netSnap("rmnet0", rpc.NetworkTransportCellular, "10.12.0.1", "10.12.0.2")
	if _, ok := d.Observe(lte); ok {
		t.Fatalf("expected cellular transition to be debounced")
	}
	clk.Advance(3 * time.Second)
	ev, ok = d.Poll()
	if !ok || ev.Epoch != 2 || ev.Transport != rpc.NetworkTransportCellular || ev.Fingerprint != lte.Fingerprint() {
		t.Fatalf("expected cellular event epoch 2, got ok=%v ev=%+v", ok, ev)
	}

	eth := netSnap("eth0", rpc.NetworkTransportEthernet, "172.16.0.1", "9.9.9.9", "1.1.1.1")
	if _, ok := d.Observe(eth); ok {
		t.Fatalf("expected ethernet transition to be debounced")
	}
	deadline, hasDeadline := d.NextDeadline()
	if !hasDeadline || !deadline.Equal(clk.Now().Add(3*time.Second)) {
		t.Fatalf("unexpected deadline: has=%v deadline=%v", hasDeadline, deadline)
	}
	clk.Advance(3 * time.Second)
	ev, ok = d.Poll()
	if !ok || ev.Epoch != 3 || ev.Transport != rpc.NetworkTransportEthernet || ev.Fingerprint != eth.Fingerprint() {
		t.Fatalf("expected ethernet event epoch 3, got ok=%v ev=%+v", ok, ev)
	}
}

func TestDebounceWifiRoamingFlap(t *testing.T) {
	clk := newFakeClock()
	ap1 := netSnap("wlan0", rpc.NetworkTransportWifi, "192.168.10.1", "192.168.10.1")
	ap2 := netSnap("wlan0", rpc.NetworkTransportWifi, "192.168.20.1", "192.168.20.1")
	d := NewDebouncer(Config{Clock: clk, Initial: &ap1})

	// Rapid roaming flap between AP1, brief offline, and AP2 under 3s each.
	d.Observe(Snapshot{InterfaceName: "wlan0", Transport: rpc.NetworkTransportWifi, Online: false})
	clk.Advance(1 * time.Second)
	if ev, ok := d.Observe(ap2); ok {
		t.Fatalf("unexpected event during roaming flap: %+v", ev)
	}
	clk.Advance(1500 * time.Millisecond)
	if ev, ok := d.Observe(ap1); ok {
		t.Fatalf("unexpected event on return to AP1: %+v", ev)
	}
	clk.Advance(1 * time.Second)
	if ev, ok := d.Observe(ap2); ok {
		t.Fatalf("unexpected event on switch to AP2: %+v", ev)
	}
	clk.Advance(2 * time.Second)
	if ev, ok := d.Poll(); ok {
		t.Fatalf("unexpected event before AP2 settles for 3s: %+v", ev)
	}

	// Once AP2 stays stable for the full 3s, NetChanged fires once.
	clk.Advance(1 * time.Second)
	ev, ok := d.Poll()
	if !ok || ev.Epoch != 2 || ev.Fingerprint != ap2.Fingerprint() || !ev.Online {
		t.Fatalf("unexpected settled event: ok=%v ev=%+v", ok, ev)
	}
}
