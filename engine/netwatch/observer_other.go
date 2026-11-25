//go:build !windows

package netwatch

import (
	"context"
	"net"
	"strings"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
)

func newPlatformProbe() NetworkProbe {
	return &genericNetworkProbe{}
}

func newPlatformWatcher() PlatformWatcher {
	return &noopPlatformWatcher{}
}

type noopPlatformWatcher struct{}

func (w *noopPlatformWatcher) Start(_ context.Context, _ func(string)) error { return nil }
func (w *noopPlatformWatcher) Close() error                                 { return nil }

type genericNetworkProbe struct{}

func (p *genericNetworkProbe) Snapshot(ctx context.Context) (NetworkSnapshot, error) {
	if err := ctx.Err(); err != nil {
		return NetworkSnapshot{}, err
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return NetworkSnapshot{}, err
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		if strings.HasPrefix(strings.ToLower(iface.Name), "utun") || strings.HasPrefix(strings.ToLower(iface.Name), "tun") {
			continue
		}
		addrs, err := iface.Addrs()
		if err != nil || len(addrs) == 0 {
			continue
		}
		for _, a := range addrs {
			if ipNet, ok := a.(*net.IPNet); ok && !ipNet.IP.IsLoopback() && !ipNet.IP.IsLinkLocalUnicast() {
				return NetworkSnapshot{
					IfName:          iface.Name,
					IfIndex:         uint32(iface.Index),
					Transport:       enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_OTHER,
					HasConnectivity: true,
				}, nil
			}
		}
	}
	return NetworkSnapshot{
		Transport:       enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_OTHER,
		HasConnectivity: false,
	}, nil
}
