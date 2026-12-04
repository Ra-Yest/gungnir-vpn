//go:build windows

package netwatch

import (
	"context"
	"fmt"
	"net/netip"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"unsafe"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"golang.org/x/sys/windows"
)

const (
	ifTypeWWANPP  uint32 = 243
	ifTypeWWANPP2 uint32 = 244
)

func newPlatformProbe() NetworkProbe {
	return &windowsNetworkProbe{}
}

func newPlatformWatcher() PlatformWatcher {
	return &windowsWatcher{}
}

type windowsWatcher struct {
	mu          sync.Mutex
	started     bool
	closed      atomic.Bool
	ifaceHandle windows.Handle
	routeHandle windows.Handle
	ifaceCB     uintptr
	routeCB     uintptr
	onSignal    func(string)
}

func (w *windowsWatcher) Start(_ context.Context, onSignal func(reason string)) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.started {
		return nil
	}
	w.closed.Store(false)
	w.onSignal = onSignal

	if w.ifaceCB == 0 {
		w.ifaceCB = windows.NewCallback(func(_, _, _ uintptr) uintptr {
			if !w.closed.Load() && w.onSignal != nil {
				w.onSignal("interface_change")
			}
			return 0
		})
	}
	if w.routeCB == 0 {
		w.routeCB = windows.NewCallback(func(_, _, _ uintptr) uintptr {
			if !w.closed.Load() && w.onSignal != nil {
				w.onSignal("route_change")
			}
			return 0
		})
	}

	if err := windows.NotifyIpInterfaceChange(
		windows.AF_UNSPEC,
		w.ifaceCB,
		nil,
		false,
		&w.ifaceHandle,
	); err != nil {
		return fmt.Errorf("NotifyIpInterfaceChange: %w", err)
	}

	if err := windows.NotifyRouteChange2(
		windows.AF_UNSPEC,
		w.routeCB,
		nil,
		false,
		&w.routeHandle,
	); err != nil {
		if w.ifaceHandle != 0 {
			_ = windows.CancelMibChangeNotify2(w.ifaceHandle)
			w.ifaceHandle = 0
		}
		return fmt.Errorf("NotifyRouteChange2: %w", err)
	}

	w.started = true
	return nil
}

func (w *windowsWatcher) Close() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if !w.started {
		return nil
	}
	w.closed.Store(true)

	var firstErr error
	if w.ifaceHandle != 0 {
		if err := windows.CancelMibChangeNotify2(w.ifaceHandle); err != nil && firstErr == nil {
			firstErr = err
		}
		w.ifaceHandle = 0
	}
	if w.routeHandle != 0 {
		if err := windows.CancelMibChangeNotify2(w.routeHandle); err != nil && firstErr == nil {
			firstErr = err
		}
		w.routeHandle = 0
	}
	w.started = false
	return firstErr
}

type windowsNetworkProbe struct{}

func (p *windowsNetworkProbe) Snapshot(ctx context.Context) (NetworkSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return NetworkSnapshot{}, err
	}
	return probeWindowsNetwork()
}

type adapterCandidate struct {
	ifIndex         uint32
	luid            uint64
	ifName          string
	transport       enginev1.NetworkTransportType
	metric          uint32
	effectiveMetric uint32
	gateways        []string
	dnsServers      []string
	hasDefault      bool
	hasDefRoute     bool
	hasUnicast      bool
}

func probeWindowsNetwork() (NetworkSnapshot, error) {
	defaultRoutes, err := collectDefaultRouteInterfaces()
	if err != nil {
		defaultRoutes = nil
	}

	var size uint32 = 16384
	var buf []byte
	var lastErr error
	for attempt := 0; attempt < 4; attempt++ {
		if size == 0 {
			size = 16384
		}
		buf = make([]byte, size)
		lastErr = windows.GetAdaptersAddresses(
			windows.AF_UNSPEC,
			windows.GAA_FLAG_INCLUDE_GATEWAYS,
			0,
			(*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0])),
			&size,
		)
		if lastErr == nil {
			break
		}
		if lastErr == windows.ERROR_NO_DATA {
			return NetworkSnapshot{
				Transport:       enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_OTHER,
				HasConnectivity: false,
			}, nil
		}
		if lastErr != windows.ERROR_BUFFER_OVERFLOW {
			return NetworkSnapshot{}, fmt.Errorf("netwatch: GetAdaptersAddresses: %w", lastErr)
		}
	}
	if lastErr != nil {
		return NetworkSnapshot{}, fmt.Errorf("netwatch: GetAdaptersAddresses: %w", lastErr)
	}

	var candidates []adapterCandidate
	aa := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
	for aa != nil {
		if aa.OperStatus == windows.IfOperStatusUp && !isIgnoredAdapter(aa) {
			ifName := windows.UTF16PtrToString(aa.FriendlyName)
			gateways := collectGateways(aa.FirstGatewayAddress)
			rInfo, hasDefRoute := defaultRoutes[aa.Luid]
			if hasDefRoute && len(rInfo.gateways) > 0 {
				gateways = append(gateways, rInfo.gateways...)
			}
			gateways = canonicalizeAddrList(gateways)
			dnsServers := collectDNSServers(aa.FirstDnsServerAddress)
			hasUnicast := hasRoutableUnicast(aa.FirstUnicastAddress)
			hasDefault := hasDefRoute || len(gateways) > 0

			if hasUnicast && hasDefault {
				metric := aa.Ipv4Metric
				if metric == 0 {
					metric = aa.Ipv6Metric
				}
				effMetric := metric
				if hasDefRoute {
					effMetric += rInfo.minRouteMetric
				}
				candidates = append(candidates, adapterCandidate{
					ifIndex:         aa.IfIndex,
					luid:            aa.Luid,
					ifName:          ifName,
					transport:       classifyWindowsTransport(aa.IfType),
					metric:          metric,
					effectiveMetric: effMetric,
					gateways:        gateways,
					dnsServers:      dnsServers,
					hasDefault:      hasDefault,
					hasDefRoute:     hasDefRoute,
					hasUnicast:      hasUnicast,
				})
			}
		}
		aa = aa.Next
	}

	if len(candidates) == 0 {
		return NetworkSnapshot{
			Transport:       enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_OTHER,
			HasConnectivity: false,
		}, nil
	}

	sort.SliceStable(candidates, func(i, j int) bool {
		if candidates[i].hasDefRoute != candidates[j].hasDefRoute {
			return candidates[i].hasDefRoute
		}
		if candidates[i].effectiveMetric != candidates[j].effectiveMetric {
			return candidates[i].effectiveMetric < candidates[j].effectiveMetric
		}
		if candidates[i].metric != candidates[j].metric {
			return candidates[i].metric < candidates[j].metric
		}
		return candidates[i].ifIndex < candidates[j].ifIndex
	})

	best := candidates[0]
	return NetworkSnapshot{
		IfName:          best.ifName,
		IfIndex:         best.ifIndex,
		Transport:       best.transport,
		GatewayIPs:      best.gateways,
		DNSServers:      best.dnsServers,
		HasConnectivity: true,
	}, nil
}

const ifTypePropVirtual uint32 = 53

func isIgnoredAdapter(aa *windows.IpAdapterAddresses) bool {
	if aa.IfType == windows.IF_TYPE_SOFTWARE_LOOPBACK || aa.IfType == windows.IF_TYPE_TUNNEL || aa.IfType == ifTypePropVirtual {
		return true
	}
	name := strings.ToLower(windows.UTF16PtrToString(aa.FriendlyName))
	desc := strings.ToLower(windows.UTF16PtrToString(aa.Description))
	for _, marker := range []string{
		"utun", "wintun", "wireguard", "loopback", "teredo", "isatap", "6to4",
		"radmin", "famatech", "tailscale", "zerotier", "hamachi",
		"virtualbox", "vbox", "vmware", "hyper-v", "vethernet",
		"openvpn", "tap-windows", "protonvpn", "mullvad", "nordlynx",
		"amnezia", "sing-box", "nekobox", "tun2socks",
	} {
		if strings.Contains(name, marker) || strings.Contains(desc, marker) {
			return true
		}
	}
	return false
}

func classifyWindowsTransport(ifType uint32) enginev1.NetworkTransportType {
	switch ifType {
	case windows.IF_TYPE_IEEE80211:
		return enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI
	case windows.IF_TYPE_ETHERNET_CSMACD, 117:
		return enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_ETHERNET
	case ifTypeWWANPP, ifTypeWWANPP2:
		return enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR
	default:
		return enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_OTHER
	}
}

func hasRoutableUnicast(u *windows.IpAdapterUnicastAddress) bool {
	for cur := u; cur != nil; cur = cur.Next {
		ip := cur.Address.IP()
		if ip == nil {
			continue
		}
		addr, ok := netip.AddrFromSlice(ip)
		if !ok {
			continue
		}
		addr = addr.Unmap()
		if !addr.IsLoopback() && !addr.IsLinkLocalUnicast() && !addr.IsUnspecified() {
			return true
		}
	}
	return false
}

func collectGateways(g *windows.IpAdapterGatewayAddress) []string {
	var out []string
	for cur := g; cur != nil; cur = cur.Next {
		if ip := cur.Address.IP(); ip != nil {
			if addr, ok := netip.AddrFromSlice(ip); ok {
				addr = addr.Unmap()
				if !addr.IsUnspecified() {
					out = append(out, addr.String())
				}
			}
		}
	}
	return out
}

var windowsStatelessDNSv6Prefix = netip.MustParsePrefix("fec0:0:0:ffff::/64")

func collectDNSServers(d *windows.IpAdapterDnsServerAdapter) []string {
	var out []string
	for cur := d; cur != nil; cur = cur.Next {
		if ip := cur.Address.IP(); ip != nil {
			if addr, ok := netip.AddrFromSlice(ip); ok {
				addr = addr.Unmap()
				if addr.IsUnspecified() || windowsStatelessDNSv6Prefix.Contains(addr) {
					continue
				}
				out = append(out, addr.String())
			}
		}
	}
	return canonicalizeAddrList(out)
}

type defaultRouteInfo struct {
	gateways       []string
	minRouteMetric uint32
	hasMetric      bool
}

func collectDefaultRouteInterfaces() (map[uint64]defaultRouteInfo, error) {
	var table *windows.MibIpForwardTable2
	if err := windows.GetIpForwardTable2(windows.AF_UNSPEC, &table); err != nil {
		return nil, err
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))

	res := make(map[uint64]defaultRouteInfo)
	if table == nil || table.NumEntries == 0 {
		return res, nil
	}
	rows := unsafe.Slice(&table.Table[0], table.NumEntries)
	for i := range rows {
		r := &rows[i]
		if r.DestinationPrefix.PrefixLength != 0 || r.Loopback != 0 {
			continue
		}
		var nh string
		switch r.NextHop.Family {
		case windows.AF_INET:
			sa := (*windows.RawSockaddrInet4)(unsafe.Pointer(&r.NextHop))
			addr := netip.AddrFrom4(sa.Addr)
			if !addr.IsUnspecified() {
				nh = addr.String()
			}
		case windows.AF_INET6:
			sa := (*windows.RawSockaddrInet6)(unsafe.Pointer(&r.NextHop))
			addr := netip.AddrFrom16(sa.Addr).Unmap()
			if !addr.IsUnspecified() {
				nh = addr.String()
			}
		}
		info := res[r.InterfaceLuid]
		if !info.hasMetric || r.Metric < info.minRouteMetric {
			info.minRouteMetric = r.Metric
			info.hasMetric = true
		}
		if nh != "" {
			info.gateways = append(info.gateways, nh)
		}
		res[r.InterfaceLuid] = info
	}
	return res, nil
}
