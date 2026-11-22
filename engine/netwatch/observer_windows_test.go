//go:build windows

package netwatch

import (
	"context"
	"testing"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

func TestWindowsBridgeSnapshotAndWatchLifecycle(t *testing.T) {
	bridge := NewWindowsBridge()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	ch, err := bridge.Watch(ctx)
	if err != nil || ch == nil {
		t.Fatalf("Watch failed: ch=%v err=%v", ch, err)
	}
	if ch2, err := bridge.Watch(ctx); err != nil || ch2 != ch {
		t.Fatalf("expected idempotent Watch, got ch=%v err=%v", ch2, err)
	}

	bridge.SetCachedGeo("DE", "AS24940")
	snap, err := bridge.Snapshot(ctx)
	if err != nil {
		t.Fatalf("Snapshot failed: %v", err)
	}
	if snap.Country != "DE" || snap.ASN != "AS24940" {
		t.Fatalf("expected cached geo DE/AS24940, got %q/%q", snap.Country, snap.ASN)
	}
	if snap.Online {
		if snap.InterfaceName == "" || isVirtualTunnelAdapter(snap.InterfaceName, "") || snap.Fingerprint() == "" {
			t.Fatalf("unexpected online windows snapshot: %+v", snap)
		}
	}

	if err := bridge.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	if err := bridge.Close(); err != nil {
		t.Fatalf("second Close failed: %v", err)
	}
	if _, err := bridge.Watch(ctx); err == nil {
		t.Fatal("expected Watch after Close to fail")
	}
}

func TestWindowsIfTypeMappingAndVirtualFilter(t *testing.T) {
	cases := map[uint32]rpc.NetworkTransport{
		ifTypeIEEE80211:      rpc.NetworkTransportWifi,
		ifTypeEthernetCsmacd: rpc.NetworkTransportEthernet,
		ifTypeWwanpp2:        rpc.NetworkTransportCellular,
		9999:                 rpc.NetworkTransportUnknown,
	}
	for ifType, want := range cases {
		if got := mapWinIfType(ifType); got != want {
			t.Fatalf("mapWinIfType(%d) = %q, want %q", ifType, got, want)
		}
	}
	if !isVirtualTunnelAdapter("utun10", "Wintun Userspace Tunnel") {
		t.Fatal("expected utun10/Wintun to be filtered as virtual tunnel")
	}
	if isVirtualTunnelAdapter("Wi-Fi", "Intel(R) Wi-Fi 6 AX200") {
		t.Fatal("physical Wi-Fi adapter should not be filtered")
	}
}
