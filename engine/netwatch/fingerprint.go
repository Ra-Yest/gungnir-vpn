// Package netwatch provides pure-Go network fingerprinting and debounce logic
// for tracking interface, transport, and connectivity transitions without
// requiring SSID or location permissions.
package netwatch

import (
	"crypto/sha256"
	"encoding/hex"
	"net/netip"
	"slices"
	"strings"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

// FingerprintInput holds the network attributes used to derive a deterministic
// network fingerprint without SSID or location permissions (ADR-008).
type FingerprintInput struct {
	Transport  rpc.NetworkTransport
	GatewayIP  string
	DNSServers []string
	Country    string
	ASN        string
}

// ComputeFingerprint returns a deterministic network fingerprint from
// transport, hash(gatewayIP + sorted unique DNS servers), and optional
// cached geo metadata (country/ASN).
func ComputeFingerprint(in FingerprintInput) string {
	transport := normalizeTransport(in.Transport)
	gateway := normalizeAddrOrToken(in.GatewayIP)
	dns := NormalizeDNSServers(in.DNSServers)

	h := sha256.New()
	h.Write([]byte(gateway))
	h.Write([]byte{0})
	for _, server := range dns {
		h.Write([]byte(server))
		h.Write([]byte{0})
	}
	sum := h.Sum(nil)
	hashHex := hex.EncodeToString(sum[:16])

	country := strings.ToUpper(strings.TrimSpace(in.Country))
	asn := strings.ToUpper(strings.TrimSpace(in.ASN))
	if country == "" && asn == "" {
		return string(transport) + ":" + hashHex
	}
	if asn == "" {
		return string(transport) + ":" + hashHex + ":" + country
	}
	return string(transport) + ":" + hashHex + ":" + country + ":" + asn
}

// NormalizeDNSServers trims, canonicalizes IP addresses, deduplicates, and
// sorts DNS server entries lexicographically.
func NormalizeDNSServers(servers []string) []string {
	if len(servers) == 0 {
		return []string{}
	}
	seen := make(map[string]struct{}, len(servers))
	out := make([]string, 0, len(servers))
	for _, raw := range servers {
		norm := normalizeAddrOrToken(raw)
		if norm == "" {
			continue
		}
		if _, ok := seen[norm]; ok {
			continue
		}
		seen[norm] = struct{}{}
		out = append(out, norm)
	}
	slices.Sort(out)
	return out
}

func normalizeTransport(t rpc.NetworkTransport) rpc.NetworkTransport {
	normalized := rpc.NetworkTransport(strings.ToLower(strings.TrimSpace(string(t))))
	if normalized.IsValid() {
		return normalized
	}
	return rpc.NetworkTransportUnknown
}

func normalizeAddrOrToken(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if addr, err := netip.ParseAddr(trimmed); err == nil {
		return addr.Unmap().String()
	}
	return strings.ToLower(trimmed)
}
