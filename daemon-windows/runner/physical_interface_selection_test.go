//go:build windows

package runner

import "testing"

func TestIsVirtualAdapterNameOrDescFiltersVPNAndVMInterfaces(t *testing.T) {
	virtualCases := []struct {
		name string
		desc string
	}{
		{name: "Radmin VPN", desc: "Famatech Radmin VPN Ethernet Adapter"},
		{name: "Tailscale", desc: "Tailscale Tunnel"},
		{name: "Ethernet", desc: "VirtualBox Host-Only Ethernet Adapter"},
		{name: "VMware Network Adapter VMnet8", desc: "VMware Virtual Ethernet Adapter"},
		{name: "vEthernet (Default Switch)", desc: "Hyper-V Virtual Ethernet Adapter"},
		{name: "Wintun", desc: "Wintun Userspace Tunnel"},
		{name: "ZeroTier One", desc: "ZeroTier Virtual Port"},
	}
	for _, tc := range virtualCases {
		if !isVirtualAdapterNameOrDesc(tc.name, tc.desc) {
			t.Fatalf("expected virtual adapter (%q / %q) to be filtered", tc.name, tc.desc)
		}
	}

	physicalCases := []struct {
		name string
		desc string
	}{
		{name: "Беспроводная сеть", desc: "Intel(R) Wi-Fi 6E AX211 160MHz"},
		{name: "Ethernet", desc: "Realtek PCIe GbE Family Controller"},
		{name: "USB Ethernet", desc: "ASIX USB to Gigabit Ethernet Family Adapter"},
	}
	for _, tc := range physicalCases {
		if isVirtualAdapterNameOrDesc(tc.name, tc.desc) {
			t.Fatalf("physical adapter (%q / %q) was falsely filtered as virtual", tc.name, tc.desc)
		}
	}
}

func TestSelectBestPhysicalInterfacePrefersDefaultRouteAndLowestEffectiveMetric(t *testing.T) {
	candidates := []physicalInterfaceCandidate{
		{
			ifIndex:         23,
			hasDefaultRoute: true,
			ifaceMetric:     1,
			effectiveMetric: 1 + 9256, // e.g. high-route-metric secondary adapter
		},
		{
			ifIndex:         9,
			hasDefaultRoute: false, // gateway without default route
			ifaceMetric:     5,
			effectiveMetric: 5,
		},
		{
			ifIndex:         20,
			hasDefaultRoute: true,
			ifaceMetric:     35,
			effectiveMetric: 35 + 0, // real Wi-Fi primary default route
		},
	}

	if got := selectBestPhysicalInterface(candidates); got != 20 {
		t.Fatalf("selectBestPhysicalInterface() = %d, want 20", got)
	}
	if got := selectBestPhysicalInterface(nil); got != 0 {
		t.Fatalf("selectBestPhysicalInterface(nil) = %d, want 0", got)
	}
}
