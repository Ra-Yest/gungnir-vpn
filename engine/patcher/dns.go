package patcher

import (
	"net/netip"
	"net/url"
	"strings"
)

const defaultBootstrapDNS = "1.1.1.1"

// SanitizeDNS inspects and sanitizes a provider's Xray `dns` section so that
// Windows can safely run `xray.exe -set-dns=false` (TDD v3.5 ADR-003 Rule 8).
//
// Unsafe entries for `-set-dns=false`:
//   - "localhost" or loopback IP addresses (127.0.0.0/8, ::1)
//   - DoH/DoT/DoQ servers (https://, https+local://, tls://, quic://, h2c://, tcp://, udp://)
//     whose host is a bare domain name without a valid non-loopback IP mapping in dns.hosts.
//
// Behavior:
//   - If dnsObj is nil/empty, creates a minimal safe dns section using bootstrapDNS (default "1.1.1.1")
//     and returns requireSystemDnsFallback = false.
//   - If dnsObj has servers, removes unsafe entries. If at least one safe server remains,
//     returns the sanitized dns section and requireSystemDnsFallback = false.
//   - If ALL provider servers are unsafe (so safe sanitization is impossible without losing
//     the provider's DNS configuration), preserves the cloned dns section and returns
//     requireSystemDnsFallback = true so the daemon falls back to `-set-dns=true`.
func SanitizeDNS(dnsObj map[string]any, bootstrapDNS string) (map[string]any, bool) {
	fallbackIP := normalizeBootstrapDNS(bootstrapDNS)

	if len(dnsObj) == 0 {
		return map[string]any{
			"servers": []any{fallbackIP},
		}, false
	}

	cloned := cloneMap(dnsObj)
	hosts := extractValidDNSHosts(cloned["hosts"])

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

	cloned["servers"] = safeServers
	return cloned, false
}

func normalizeBootstrapDNS(bootstrapDNS string) string {
	s := strings.TrimSpace(bootstrapDNS)
	if addr, err := netip.ParseAddr(s); err == nil && !addr.IsLoopback() && !addr.IsUnspecified() {
		return addr.Unmap().String()
	}
	return defaultBootstrapDNS
}

// extractValidDNSHosts returns the set of lowercased domain names in dns.hosts
// that resolve to at least one valid non-loopback IP address.
func extractValidDNSHosts(rawHosts any) map[string]bool {
	out := make(map[string]bool)
	m, ok := rawHosts.(map[string]any)
	if !ok {
		return out
	}
	for rawKey, val := range m {
		key := strings.ToLower(strings.TrimSpace(rawKey))
		key = strings.TrimPrefix(key, "domain:")
		key = strings.TrimPrefix(key, "full:")
		if key == "" {
			continue
		}
		if hasValidNonLoopbackIP(val) {
			out[key] = true
		}
	}
	return out
}

func hasValidNonLoopbackIP(val any) bool {
	switch v := val.(type) {
	case string:
		return isValidNonLoopbackIP(v)
	case []any:
		for _, item := range v {
			if s, ok := item.(string); ok && isValidNonLoopbackIP(s) {
				return true
			}
		}
	}
	return false
}

func isValidNonLoopbackIP(s string) bool {
	addr, err := netip.ParseAddr(strings.TrimSpace(s))
	if err != nil {
		return false
	}
	return !addr.IsLoopback() && !addr.IsUnspecified()
}

func isDNSServerSafeForNoSetDNS(entry any, hosts map[string]bool) bool {
	var address string
	switch v := entry.(type) {
	case string:
		address = strings.TrimSpace(v)
	case map[string]any:
		addr, ok := v["address"].(string)
		if !ok {
			return false
		}
		address = strings.TrimSpace(addr)
	default:
		return false
	}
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
