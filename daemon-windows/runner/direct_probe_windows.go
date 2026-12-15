//go:build windows

package runner

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"sort"
	"strings"
	"syscall"
	"time"
	"unsafe"

	"github.com/gungnir-vpn/gungnir-vpn/engine/watchdog"
	"golang.org/x/sys/windows"
)

const (
	// Win32 socket options for binding outbound sockets to a specific interface index.
	ipUnicastIF   = 31 // IP_UNICAST_IF (IPPROTO_IP)
	ipv6UnicastIF = 31 // IPV6_UNICAST_IF (IPPROTO_IPV6)
)

// PhysicalInterfaceResolver returns the Windows interface index (IfIndex) of the
// active physical network interface to use for bypassing the TUN adapter.
type PhysicalInterfaceResolver func(ctx context.Context) (uint32, error)

// DirectProberConfig configures PhysicalDirectProber.
type DirectProberConfig struct {
	URLs        []string
	Timeout     time.Duration
	UserAgent   string
	ResolveIf   PhysicalInterfaceResolver
	DialTimeout time.Duration
}

// PhysicalDirectProber implements watchdog.DirectProber by binding probe sockets
// to the active Windows physical interface via IP_UNICAST_IF / IPV6_UNICAST_IF,
// bypassing the TUN default route to distinguish dead tunnel from ISP outage.
type PhysicalDirectProber struct {
	urls        []string
	timeout     time.Duration
	dialTimeout time.Duration
	userAgent   string
	resolveIf   PhysicalInterfaceResolver
}

var _ watchdog.DirectProber = (*PhysicalDirectProber)(nil)

// NewPhysicalDirectProber constructs a PhysicalDirectProber satisfying watchdog.DirectProber.
func NewPhysicalDirectProber(cfg DirectProberConfig) *PhysicalDirectProber {
	resolve := cfg.ResolveIf
	if resolve == nil {
		resolve = ActivePhysicalInterfaceIndex
	}
	dialTimeout := cfg.DialTimeout
	if dialTimeout <= 0 {
		dialTimeout = 3 * time.Second
	}
	return &PhysicalDirectProber{
		urls:        append([]string(nil), cfg.URLs...),
		timeout:     cfg.Timeout,
		dialTimeout: dialTimeout,
		userAgent:   cfg.UserAgent,
		resolveIf:   resolve,
	}
}

// ProbeDirectInternet executes a direct HTTP probe bound to the active physical
// Windows network interface, bypassing TUN.
func (p *PhysicalDirectProber) ProbeDirectInternet(ctx context.Context) (bool, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	ifIndex, err := p.resolveIf(ctx)
	if err != nil {
		return false, err
	}
	if ifIndex == 0 {
		return false, errors.New("runner: no active physical network interface")
	}

	hp := p.httpProber(ifIndex)
	defer hp.Client.CloseIdleConnections()
	return hp.ProbeDirectInternet(ctx)
}

func (p *PhysicalDirectProber) httpProber(ifIndex uint32) *watchdog.HTTPDirectProber {
	dialer := &net.Dialer{
		Timeout: p.dialTimeout,
		Control: func(network, _ string, c syscall.RawConn) error {
			return BindSocketToInterface(network, c, ifIndex)
		},
	}

	client := &http.Client{
		Transport: &http.Transport{
			DisableKeepAlives: true,
			DialContext:       dialer.DialContext,
		},
		// Socket binding happens after name resolution; never follow redirects to hostnames.
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	urls := p.urls
	if len(urls) == 0 {
		urls = watchdog.DefaultDirectProbeURLs
	}
	return &watchdog.HTTPDirectProber{
		URLs:      urls,
		Timeout:   p.timeout,
		UserAgent: p.userAgent,
		Client:    client,
	}
}

// BindSocketToInterface binds a Windows socket to the specified physical interface
// index using IP_UNICAST_IF (IPv4) or IPV6_UNICAST_IF (IPv6).
func BindSocketToInterface(network string, rawConn syscall.RawConn, ifIndex uint32) error {
	if rawConn == nil {
		return errors.New("runner: nil RawConn")
	}
	if ifIndex == 0 {
		return errors.New("runner: interface index must be > 0")
	}

	var sockErr error
	ctrlErr := rawConn.Control(func(fd uintptr) {
		switch strings.ToLower(network) {
		case "tcp6", "udp6", "ip6":
			sockErr = setIPv6UnicastIF(fd, ifIndex)
		case "tcp4", "udp4", "ip4", "tcp", "udp", "ip":
			sockErr = setIPv4UnicastIF(fd, ifIndex)
		default:
			sockErr = fmt.Errorf("runner: unsupported socket network %q", network)
		}
	})
	if ctrlErr != nil {
		return fmt.Errorf("runner: RawConn.Control: %w", ctrlErr)
	}
	if sockErr != nil {
		return fmt.Errorf("runner: bind socket to ifIndex %d (%s): %w", ifIndex, network, sockErr)
	}
	return nil
}

// setIPv4UnicastIF sets IP_UNICAST_IF on an IPv4 Windows socket.
// Per Win32 documentation, IP_UNICAST_IF expects the 32-bit interface index in
// network byte order (big-endian) without unsafe pointer casts.
func setIPv4UnicastIF(fd uintptr, ifIndex uint32) error {
	var netOrder [4]byte
	binary.BigEndian.PutUint32(netOrder[:], ifIndex)
	val := int(binary.LittleEndian.Uint32(netOrder[:]))
	return windows.SetsockoptInt(windows.Handle(fd), windows.IPPROTO_IP, ipUnicastIF, val)
}

// setIPv6UnicastIF sets IPV6_UNICAST_IF on an IPv6 Windows socket.
// Per Win32 documentation, IPV6_UNICAST_IF expects the interface index in host byte order.
func setIPv6UnicastIF(fd uintptr, ifIndex uint32) error {
	return windows.SetsockoptInt(windows.Handle(fd), windows.IPPROTO_IPV6, ipv6UnicastIF, int(ifIndex))
}

// ActivePhysicalInterfaceIndex discovers the lowest-metric active Windows physical
// network interface (excluding loopback and TUN/Wintun/WireGuard adapters) that
// has a routable unicast address and default gateway/route.
func ActivePhysicalInterfaceIndex(ctx context.Context) (uint32, error) {
	if ctx != nil && ctx.Err() != nil {
		return 0, ctx.Err()
	}

	defaultRouteMetrics := collectDefaultRouteMetrics()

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
			return 0, errors.New("runner: no network adapters available")
		}
		if lastErr != windows.ERROR_BUFFER_OVERFLOW {
			return 0, fmt.Errorf("runner: GetAdaptersAddresses: %w", lastErr)
		}
	}
	if lastErr != nil {
		return 0, fmt.Errorf("runner: GetAdaptersAddresses: %w", lastErr)
	}

	var candidates []physicalInterfaceCandidate

	aa := (*windows.IpAdapterAddresses)(unsafe.Pointer(&buf[0]))
	for aa != nil {
		if aa.OperStatus == windows.IfOperStatusUp && !isVirtualOrTunnelAdapter(aa) && aa.IfIndex > 0 {
			hasGateway := aa.FirstGatewayAddress != nil
			routeMetric, hasDefRoute := defaultRouteMetrics[aa.Luid]
			if (hasGateway || hasDefRoute) && hasRoutableUnicastAddr(aa.FirstUnicastAddress) {
				ifaceMetric := aa.Ipv4Metric
				if ifaceMetric == 0 {
					ifaceMetric = aa.Ipv6Metric
				}
				effMetric := ifaceMetric
				if hasDefRoute {
					effMetric += routeMetric
				}
				candidates = append(candidates, physicalInterfaceCandidate{
					ifIndex:         aa.IfIndex,
					hasDefaultRoute: hasDefRoute,
					effectiveMetric: effMetric,
					ifaceMetric:     ifaceMetric,
				})
			}
		}
		aa = aa.Next
	}

	best := selectBestPhysicalInterface(candidates)
	if best == 0 {
		return 0, errors.New("runner: no active physical network interface found")
	}
	return best, nil
}

type physicalInterfaceCandidate struct {
	ifIndex         uint32
	hasDefaultRoute bool
	effectiveMetric uint32
	ifaceMetric     uint32
}

func selectBestPhysicalInterface(candidates []physicalInterfaceCandidate) uint32 {
	if len(candidates) == 0 {
		return 0
	}
	sorted := append([]physicalInterfaceCandidate(nil), candidates...)
	sort.SliceStable(sorted, func(i, j int) bool {
		if sorted[i].hasDefaultRoute != sorted[j].hasDefaultRoute {
			return sorted[i].hasDefaultRoute
		}
		if sorted[i].effectiveMetric != sorted[j].effectiveMetric {
			return sorted[i].effectiveMetric < sorted[j].effectiveMetric
		}
		if sorted[i].ifaceMetric != sorted[j].ifaceMetric {
			return sorted[i].ifaceMetric < sorted[j].ifaceMetric
		}
		return sorted[i].ifIndex < sorted[j].ifIndex
	})
	return sorted[0].ifIndex
}

const ifTypePropVirtual uint32 = 53

func isVirtualOrTunnelAdapter(aa *windows.IpAdapterAddresses) bool {
	if aa.IfType == windows.IF_TYPE_SOFTWARE_LOOPBACK || aa.IfType == windows.IF_TYPE_TUNNEL || aa.IfType == ifTypePropVirtual {
		return true
	}
	name := strings.ToLower(windows.UTF16PtrToString(aa.FriendlyName))
	desc := strings.ToLower(windows.UTF16PtrToString(aa.Description))
	return isVirtualAdapterNameOrDesc(name, desc)
}

func isVirtualAdapterNameOrDesc(name, desc string) bool {
	lowerName := strings.ToLower(name)
	lowerDesc := strings.ToLower(desc)
	for _, marker := range []string{
		"utun", "wintun", "wireguard", "loopback", "teredo", "isatap", "6to4",
		"radmin", "famatech", "tailscale", "zerotier", "hamachi",
		"virtualbox", "vbox", "vmware", "hyper-v", "vethernet",
		"openvpn", "tap-windows", "protonvpn", "mullvad", "nordlynx",
		"amnezia", "sing-box", "nekobox", "tun2socks",
	} {
		if strings.Contains(lowerName, marker) || strings.Contains(lowerDesc, marker) {
			return true
		}
	}
	return false
}

func hasRoutableUnicastAddr(u *windows.IpAdapterUnicastAddress) bool {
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

func collectDefaultRouteMetrics() map[uint64]uint32 {
	var table *windows.MibIpForwardTable2
	if err := windows.GetIpForwardTable2(windows.AF_UNSPEC, &table); err != nil || table == nil {
		return nil
	}
	defer windows.FreeMibTable(unsafe.Pointer(table))

	out := make(map[uint64]uint32)
	if table.NumEntries == 0 {
		return out
	}
	rows := unsafe.Slice(&table.Table[0], table.NumEntries)
	for i := range rows {
		if rows[i].DestinationPrefix.PrefixLength == 0 && rows[i].Loopback == 0 {
			if prev, exists := out[rows[i].InterfaceLuid]; !exists || rows[i].Metric < prev {
				out[rows[i].InterfaceLuid] = rows[i].Metric
			}
		}
	}
	return out
}
