//go:build windows

package netwatch

import (
	"cmp"
	"context"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"unsafe"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

const (
	afUnspec, afInet, afInet6 = 0, 2, 23
	errBufOvf                 = 111
	errNoData                 = 232
	gaaFlags                  = 0x0002 | 0x0004 | 0x0080 // skip anycast/multicast + include gateways
	ifOperStatusUp            = 1
	ifTypeEthernetCsmacd      = 6
	ifTypeSoftwareLoopback    = 24
	ifTypeFastEther           = 62
	ifTypeFastEtherFX         = 69
	ifTypeIEEE80211           = 71
	ifTypeGigabitEthernet     = 117
	ifTypeTunnel              = 131
	ifTypeWwanpp              = 243
	ifTypeWwanpp2             = 244
)

var (
	iphlpapi                    = syscall.NewLazyDLL("iphlpapi.dll")
	procNotifyIpInterfaceChange = iphlpapi.NewProc("NotifyIpInterfaceChange")
	procNotifyRouteChange2      = iphlpapi.NewProc("NotifyRouteChange2")
	procCancelMibChangeNotify2  = iphlpapi.NewProc("CancelMibChangeNotify2")
	procGetAdaptersAddresses    = iphlpapi.NewProc("GetAdaptersAddresses")

	winBridgeRegistry sync.Map
	winBridgeNextID   atomic.Uintptr
	winCallbackOnce   sync.Once
	winCallbackAddr   uintptr
)

func getWinNotifyCallback() uintptr {
	winCallbackOnce.Do(func() {
		winCallbackAddr = syscall.NewCallback(func(callerContext, row, notificationType uintptr) uintptr {
			if val, ok := winBridgeRegistry.Load(callerContext); ok {
				notifyNonBlocking(val.(chan struct{}))
			}
			return 0
		})
	})
	return winCallbackAddr
}

type socketAddress struct {
	Sockaddr       *syscall.RawSockaddrAny
	SockaddrLength int32
}

// ipAdapterAddrNode matches IP_ADAPTER_DNS_SERVER_ADDRESS_XP and IP_ADAPTER_GATEWAY_ADDRESS_LH.
type ipAdapterAddrNode struct {
	Length, Reserved uint32
	Next             *ipAdapterAddrNode
	Address          socketAddress
}

type ipAdapterAddresses struct {
	Length, IfIndex                            uint32
	Next                                       *ipAdapterAddresses
	AdapterName                                *byte
	FirstUnicast, FirstAnycast, FirstMulticast uintptr
	FirstDnsServerAddress                      *ipAdapterAddrNode
	DnsSuffix, Description, FriendlyName       *uint16
	PhysicalAddress                            [syscall.MAX_ADAPTER_ADDRESS_LENGTH]byte
	PhysicalAddressLength, Flags, Mtu, IfType  uint32
	OperStatus, Ipv6IfIndex                    uint32
	ZoneIndices                                [16]uint32
	FirstPrefix                                uintptr
	TransmitLinkSpeed, ReceiveLinkSpeed        uint64
	FirstWinsServerAddress                     uintptr
	FirstGatewayAddress                        *ipAdapterAddrNode
}

// WindowsBridge implements PlatformBridge using Windows IP Helper APIs
// (NotifyIpInterfaceChange, NotifyRouteChange2, GetAdaptersAddresses).
type WindowsBridge struct {
	mu                    sync.Mutex
	country, asn          string
	notifyID              uintptr
	notifyCh              chan struct{}
	ifHandle, routeHandle syscall.Handle
	stopAfterFunc         func() bool
	watching, closed      bool
}

// NewPlatformBridge returns the native Windows PlatformBridge.
func NewPlatformBridge() PlatformBridge { return NewWindowsBridge() }

// NewWindowsBridge constructs a WindowsBridge ready to watch interface and route notifications.
func NewWindowsBridge() *WindowsBridge {
	return &WindowsBridge{notifyID: winBridgeNextID.Add(1), notifyCh: make(chan struct{}, 1)}
}

// SetCachedGeo updates cached country/ASN metadata included in snapshots.
func (b *WindowsBridge) SetCachedGeo(country, asn string) {
	b.mu.Lock()
	b.country, b.asn = strings.TrimSpace(country), strings.TrimSpace(asn)
	b.mu.Unlock()
	notifyNonBlocking(b.notifyCh)
}

// Watch subscribes to NotifyIpInterfaceChange and NotifyRouteChange2 and
// returns a notification channel signaled on network changes.
func (b *WindowsBridge) Watch(ctx context.Context) (<-chan struct{}, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.closed {
		return nil, errors.New("windows netwatch bridge is closed")
	}
	if b.watching {
		return b.notifyCh, nil
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if err := iphlpapi.Load(); err != nil {
		return nil, err
	}

	winBridgeRegistry.Store(b.notifyID, b.notifyCh)
	cb := getWinNotifyCallback()

	var ifHandle, routeHandle syscall.Handle
	if r1, _, _ := procNotifyIpInterfaceChange.Call(afUnspec, cb, b.notifyID, 0, uintptr(unsafe.Pointer(&ifHandle))); r1 != 0 {
		winBridgeRegistry.Delete(b.notifyID)
		return nil, syscall.Errno(r1)
	}
	if r2, _, _ := procNotifyRouteChange2.Call(afUnspec, cb, b.notifyID, 0, uintptr(unsafe.Pointer(&routeHandle))); r2 != 0 {
		procCancelMibChangeNotify2.Call(uintptr(ifHandle))
		winBridgeRegistry.Delete(b.notifyID)
		return nil, syscall.Errno(r2)
	}

	b.ifHandle, b.routeHandle, b.watching = ifHandle, routeHandle, true
	b.stopAfterFunc = context.AfterFunc(ctx, func() { _ = b.Close() })
	return b.notifyCh, nil
}

// Close cancels active Windows notification handles and cleans up registry state.
func (b *WindowsBridge) Close() error {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil
	}
	b.closed = true
	ifH, routeH, notifyID, stopAfter := b.ifHandle, b.routeHandle, b.notifyID, b.stopAfterFunc
	b.ifHandle, b.routeHandle, b.stopAfterFunc, b.watching = 0, 0, nil, false
	b.mu.Unlock()

	if stopAfter != nil {
		stopAfter()
	}

	var errs []error
	for _, h := range []syscall.Handle{ifH, routeH} {
		if h != 0 {
			if r1, _, _ := procCancelMibChangeNotify2.Call(uintptr(h)); r1 != 0 {
				errs = append(errs, syscall.Errno(r1))
			}
		}
	}
	winBridgeRegistry.Delete(notifyID)
	return errors.Join(errs...)
}

// Snapshot queries GetAdaptersAddresses and selects the primary physical
// upstream interface snapshot without requiring SSID or location permissions.
func (b *WindowsBridge) Snapshot(_ context.Context) (Snapshot, error) {
	b.mu.Lock()
	country, asn := b.country, b.asn
	b.mu.Unlock()

	snap, err := probeWindowsSnapshot()
	if err != nil {
		return Snapshot{}, err
	}
	snap.Country, snap.ASN = country, asn
	return snap, nil
}

type winAdapterCandidate struct {
	snap  Snapshot
	score int
	speed uint64
}

func probeWindowsSnapshot() (Snapshot, error) {
	if err := iphlpapi.Load(); err != nil {
		return Snapshot{}, err
	}
	return probeWindowsSnapshotWith(callGetAdaptersAddresses)
}

func callGetAdaptersAddresses(buf []byte, size *uint32) uintptr {
	r1, _, _ := procGetAdaptersAddresses.Call(afUnspec, gaaFlags, 0, uintptr(unsafe.Pointer(&buf[0])), uintptr(unsafe.Pointer(size)))
	return r1
}

func probeWindowsSnapshotWith(call func(buf []byte, size *uint32) uintptr) (Snapshot, error) {
	size := uint32(16384)
	var buf []byte
	for attempt := range 4 {
		buf = make([]byte, size)
		r1 := call(buf, &size)
		if r1 == 0 {
			break
		}
		if r1 == errNoData {
			return Snapshot{Online: false}, nil
		}
		if r1 != errBufOvf || attempt == 3 {
			return Snapshot{}, syscall.Errno(r1)
		}
	}

	return selectBestAdapter((*ipAdapterAddresses)(unsafe.Pointer(&buf[0]))), nil
}

func selectBestAdapter(head *ipAdapterAddresses) Snapshot {
	var candidates []winAdapterCandidate
	for cur := head; cur != nil; cur = cur.Next {
		if cur.OperStatus != ifOperStatusUp || cur.IfType == ifTypeSoftwareLoopback || cur.IfType == ifTypeTunnel {
			continue
		}
		friendly, desc := utf16PtrToString(cur.FriendlyName), utf16PtrToString(cur.Description)
		if isVirtualTunnelAdapter(friendly, desc) {
			continue
		}
		gateways := collectGatewayIPs(cur.FirstGatewayAddress)
		if len(gateways) == 0 {
			continue
		}
		dns := collectDNSIPs(cur.FirstDnsServerAddress)
		transport := mapWinIfType(cur.IfType)
		name := cmp.Or(friendly, desc)
		score := 4
		if len(dns) > 0 {
			score += 2
		}
		if transport != rpc.NetworkTransportUnknown {
			score++
		}
		candidates = append(candidates, winAdapterCandidate{
			snap:  Snapshot{InterfaceName: name, Transport: transport, GatewayIP: gateways[0], DNSServers: dns, Online: true},
			score: score, speed: cur.TransmitLinkSpeed,
		})
	}

	if len(candidates) == 0 {
		return Snapshot{Online: false}
	}
	slices.SortStableFunc(candidates, func(a, b winAdapterCandidate) int {
		return cmp.Or(cmp.Compare(b.score, a.score), cmp.Compare(b.speed, a.speed))
	})
	return candidates[0].snap
}

func mapWinIfType(ifType uint32) rpc.NetworkTransport {
	switch ifType {
	case ifTypeIEEE80211:
		return rpc.NetworkTransportWifi
	case ifTypeEthernetCsmacd, ifTypeFastEther, ifTypeFastEtherFX, ifTypeGigabitEthernet:
		return rpc.NetworkTransportEthernet
	case ifTypeWwanpp, ifTypeWwanpp2:
		return rpc.NetworkTransportCellular
	default:
		return rpc.NetworkTransportUnknown
	}
}

func isVirtualTunnelAdapter(friendly, desc string) bool {
	combined := strings.ToLower(friendly + " " + desc)
	for _, token := range []string{"wintun", "utun", "wireguard", "tap-windows", "openvpn"} {
		if strings.Contains(combined, token) {
			return true
		}
	}
	return false
}

func walkAdapterAddrs(head *ipAdapterAddrNode, fn func(netip.Addr)) {
	for cur := head; cur != nil; cur = cur.Next {
		if addr, ok := socketAddressToAddr(cur.Address); ok && !addr.IsUnspecified() {
			fn(addr)
		}
	}
}

func collectGatewayIPs(head *ipAdapterAddrNode) []string {
	var v4, v6 []string
	walkAdapterAddrs(head, func(addr netip.Addr) {
		if addr.IsLoopback() {
			return
		}
		if addr.Is4() {
			v4 = append(v4, addr.String())
		} else {
			v6 = append(v6, addr.String())
		}
	})
	return append(v4, v6...)
}

func collectDNSIPs(head *ipAdapterAddrNode) []string {
	var raw []string
	walkAdapterAddrs(head, func(addr netip.Addr) {
		// Skip Windows site-local IPv6 stateless DNS placeholders fec0:0:0:ffff::/64.
		if addr.Is6() && strings.HasPrefix(addr.String(), "fec0:0:0:ffff::") {
			return
		}
		raw = append(raw, addr.String())
	})
	return NormalizeDNSServers(raw)
}

func socketAddressToAddr(sa socketAddress) (netip.Addr, bool) {
	if sa.Sockaddr == nil || sa.SockaddrLength < 2 {
		return netip.Addr{}, false
	}
	switch sa.Sockaddr.Addr.Family {
	case afInet:
		if sa.SockaddrLength < int32(unsafe.Sizeof(syscall.RawSockaddrInet4{})) {
			return netip.Addr{}, false
		}
		return netip.AddrFrom4((*syscall.RawSockaddrInet4)(unsafe.Pointer(sa.Sockaddr)).Addr).Unmap(), true
	case afInet6:
		if sa.SockaddrLength < int32(unsafe.Sizeof(syscall.RawSockaddrInet6{})) {
			return netip.Addr{}, false
		}
		return netip.AddrFrom16((*syscall.RawSockaddrInet6)(unsafe.Pointer(sa.Sockaddr)).Addr).Unmap(), true
	default:
		return netip.Addr{}, false
	}
}

func utf16PtrToString(p *uint16) string {
	if p == nil {
		return ""
	}
	var buf []uint16
	for i := range 4096 {
		ch := *(*uint16)(unsafe.Add(unsafe.Pointer(p), uintptr(i)*2))
		if ch == 0 {
			break
		}
		buf = append(buf, ch)
	}
	return syscall.UTF16ToString(buf)
}
