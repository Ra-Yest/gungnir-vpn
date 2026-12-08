package patcher

import (
	"net/netip"
	"net/url"
	"strings"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
)

const defaultBootstrapDNS = "1.1.1.1"

// SanitizeDNS inspects and sanitizes a provider's Xray `dns` section under the
// default IPV6_POLICY_BLOCK policy.
func SanitizeDNS(dnsObj map[string]any, bootstrapDNS string) (map[string]any, bool) {
	return SanitizeDNSWithPolicy(dnsObj, bootstrapDNS, enginev1.Ipv6Policy_IPV6_POLICY_BLOCK)
}

// SanitizeDNSWithPolicy inspects and sanitizes a provider's Xray `dns` section so that
// Windows can safely run `xray.exe -set-dns=false` (TDD v3.5 ADR-003 Rule 8) while
// enforcing the configured Ipv6Policy:
//   - IPV6_POLICY_BLOCK: forces queryStrategy="UseIPv4", strips IPv6 DNS servers, and
//     falls back to a safe IPv4 server if only IPv6 servers remain after sanitization.
//   - IPV6_POLICY_ROUTE_VIA_TUN / IPV6_POLICY_DIRECT: sets queryStrategy="UseIP" and
//     preserves safe IPv4/IPv6 DNS servers.
//
// If ALL provider servers are unsafe for `-set-dns=false` (e.g. localhost or bare DoH
// without dns.hosts mappings), preserves the cloned servers and returns
// requireSystemDnsFallback = true so the daemon falls back to `-set-dns=true`.
func SanitizeDNSWithPolicy(dnsObj map[string]any, bootstrapDNS string, policy enginev1.Ipv6Policy) (map[string]any, bool) {
	resolvedPolicy := resolveIpv6Policy(policy)
	queryStrategy := dnsQueryStrategyForPolicy(resolvedPolicy)
	fallbackIP := normalizeBootstrapDNSForPolicy(bootstrapDNS, resolvedPolicy)

	if len(dnsObj) == 0 {
		return map[string]any{
			"queryStrategy": queryStrategy,
			"servers":       []any{fallbackIP},
		}, false
	}

	cloned := cloneMap(dnsObj)
	cloned["queryStrategy"] = queryStrategy
	hosts := extractValidDNSHostsForPolicy(cloned["hosts"], resolvedPolicy)

	rawServers, hasServers := cloned["servers"].([]any)
	if !hasServers || len(rawServers) == 0 {
		cloned["servers"] = []any{fallbackIP}
		return cloned, false
	}

	safeServers := make([]any, 0, len(rawServers))
	for _, entry := range rawServers {
		if isDNSServerSafeForNoSetDNS(entry, hosts) {
			safeServers = append(safeServers, entry)
		}
	}

	if len(safeServers) == 0 {
		// Safe sanitization is impossible: all provider servers are unsafe
		// (e.g. only localhost or bare DoH domains without dns.hosts mappings).
		// Signal daemon to fall back to -set-dns=true and keep config intact
		// so patch(patch(x)) == patch(x) remains strictly idempotent.
		return cloned, true
	}

	if resolvedPolicy == enginev1.Ipv6Policy_IPV6_POLICY_BLOCK {
		ipv4Only := make([]any, 0, len(safeServers))
		for _, entry := range safeServers {
			if !isIPv6DNSServer(entry) {
				ipv4Only = append(ipv4Only, entry)
			}
		}
		if len(ipv4Only) == 0 {
			cloned["servers"] = []any{fallbackIP}
			return cloned, false
		}
		cloned["servers"] = ipv4Only
		return cloned, false
	}

	cloned["servers"] = safeServers
	return cloned, false
}

func dnsQueryStrategyForPolicy(policy enginev1.Ipv6Policy) string {
	if resolveIpv6Policy(policy) == enginev1.Ipv6Policy_IPV6_POLICY_BLOCK {
		return DefaultIPv4DomainStrategy
	}
	return DefaultSockoptDomainStrategy
}

func normalizeBootstrapDNS(bootstrapDNS string) string {
	return normalizeBootstrapDNSForPolicy(bootstrapDNS, enginev1.Ipv6Policy_IPV6_POLICY_BLOCK)
}

func normalizeBootstrapDNSForPolicy(bootstrapDNS string, policy enginev1.Ipv6Policy) string {
	s := strings.TrimSpace(bootstrapDNS)
	if addr, err := netip.ParseAddr(s); err == nil && !addr.IsLoopback() && !addr.IsUnspecified() {
		unmapped := addr.Unmap()
		if resolveIpv6Policy(policy) == enginev1.Ipv6Policy_IPV6_POLICY_BLOCK && unmapped.Is6() {
			return defaultBootstrapDNS
		}
		return unmapped.String()
	}
	return defaultBootstrapDNS
}

// extractValidDNSHosts returns the set of lowercased domain names in dns.hosts
// that resolve to at least one valid non-loopback IP address.
func extractValidDNSHosts(rawHosts any) map[string]bool {
	return extractValidDNSHostsForPolicy(rawHosts, enginev1.Ipv6Policy_IPV6_POLICY_DIRECT)
}

func extractValidDNSHostsForPolicy(rawHosts any, policy enginev1.Ipv6Policy) map[string]bool {
	out := make(map[string]bool)
	m, ok := rawHosts.(map[string]any)
	if !ok {
		return out
	}
	requireIPv4 := resolveIpv6Policy(policy) == enginev1.Ipv6Policy_IPV6_POLICY_BLOCK
	for rawKey, val := range m {
		key := strings.ToLower(strings.TrimSpace(rawKey))
		key = strings.TrimPrefix(key, "domain:")
		key = strings.TrimPrefix(key, "full:")
		if key == "" {
			continue
		}
		if hasValidNonLoopbackIPForPolicy(val, requireIPv4) {
			out[key] = true
		}
	}
	return out
}

func hasValidNonLoopbackIPForPolicy(val any, requireIPv4 bool) bool {
	switch v := val.(type) {
	case string:
		return isValidNonLoopbackIPForPolicy(v, requireIPv4)
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && isValidNonLoopbackIPForPolicy(s, requireIPv4) {
				return true
			}
		}
	}
	return false
}

func isValidNonLoopbackIPForPolicy(s string, requireIPv4 bool) bool {
	addr, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil {
		return false
	}
	unmapped := addr.Unmap()
	if unmapped.IsLoopback() || unmapped.IsUnspecified() {
		return false
	}
	if requireIPv4 && unmapped.Is6() {
		return false
	}
	return true
}

func extractDNSServerAddress(entry any) string {
	switch v := entry.(type) {
	case string:
		return strings.TrimSpace(v)
	case map[string]any:
		addr, ok := v["address"].(string)
		if !ok {
			return ""
		}
		return strings.TrimSpace(addr)
	default:
		return ""
	}
}

func isIPv6DNSServer(entry any) bool {
	address := extractDNSServerAddress(entry)
	if address == "" {
		return false
	}
	trimmed := strings.TrimSuffix(strings.TrimPrefix(address, "["), "]")
	if addr, err := netip.ParseAddr(trimmed); err == nil {
		return addr.Unmap().Is6()
	}
	if ap, err := netip.ParseAddrPort(address); err == nil {
		return ap.Addr().Unmap().Is6()
	}
	if strings.Contains(address, "://") {
		u, err := url.Parse(address)
		if err != nil || u.Hostname() == "" {
			return false
		}
		host := strings.TrimSpace(u.Hostname())
		if addr, err := netip.ParseAddr(host); err == nil {
			return addr.Unmap().Is6()
		}
	}
	return false
}

func isDNSServerSafeForNoSetDNS(entry any, hosts map[string]bool) bool {
	address := extractDNSServerAddress(entry)
	if address == "" {
		return false
	}

	lower := strings.ToLower(address)
	if lower == "localhost" || strings.HasPrefix(lower, "localhost:") {
		return false
	}
	if lower == "fakedns" {
		return true
	}

	// Plain IP literal (e.g. "1.1.1.1", "8.8.8.8", "2606:4700:4700::1111").
	if addr, err := netip.ParseAddr(address); err == nil {
		return !addr.IsLoopback() && !addr.IsUnspecified()
	}

	// Plain IP:port (e.g. "1.1.1.1:53").
	if ap, err := netip.ParseAddrPort(address); err == nil {
		return !ap.Addr().IsLoopback() && !ap.Addr().IsUnspecified()
	}

	// URL-form DNS server: https://, https+local://, tls://, quic://, quic+local://, tcp://, udp://, etc.
	if strings.Contains(address, "://") {
		u, err := url.Parse(address)
		if err != nil || u.Hostname() == "" {
			return false
		}
		host := strings.ToLower(strings.TrimSpace(u.Hostname()))
		if host == "localhost" {
			return false
		}
		if addr, err := netip.ParseAddr(host); err == nil {
			return !addr.IsLoopback() && !addr.IsUnspecified()
		}
		// Bare domain DoH/DoT/DoQ: safe ONLY if mapped to a valid non-loopback IP in dns.hosts.
		return hosts[host]
	}

	// Any other bare hostname without scheme is unsafe unless mapped in dns.hosts.
	return hosts[lower]
}
