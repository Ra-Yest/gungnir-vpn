// Package netwatch implements platform-agnostic network monitoring with a
// Windows NotifyIpInterfaceChange/NotifyRouteChange2 observer, deterministic
// NetworkFingerprint calculation, PowerBroadcast suspend/resume hooks, and a
// Happy Eyeballs subscription fetcher per TDD v3.5 ADR-008.
package netwatch

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/netip"
	"sort"
	"strings"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
)

// NetworkSnapshot captures the current active physical network state reported
// by a platform NetworkProbe (or platform bridge callback).
type NetworkSnapshot struct {
	IfName          string
	IfIndex         uint32
	Transport       enginev1.NetworkTransportType
	GatewayIPs      []string
	DNSServers      []string
	SSIDHint        string
	HasConnectivity bool
}

// FingerprintInput carries the attributes used to derive a stable NetworkFingerprint.
// SSIDHint and InterfaceName are retained for UI/logging only and never affect FingerprintID.
type FingerprintInput struct {
	Transport     enginev1.NetworkTransportType
	InterfaceName string
	GatewayIPs    []string
	DNSServers    []string
	SSIDHint      string
	CountryCode   string
	ASN           string
}

// Fingerprint is the canonical network identifier used to key last_good_cache
// and ping caches across reconnects without relying on raw SSIDs.
type Fingerprint struct {
	FingerprintID  string
	Transport      enginev1.NetworkTransportType
	InterfaceName  string
	GatewayIPs     []string
	DNSServers     []string
	SSIDHint       string
	CountryCode    string
	ASN            string
	GatewayDNSHash string
}

// ComputeFingerprint deterministically computes a NetworkFingerprint from
// transport + hash(gatewayIP + dnsServers) + cached geo ASN/country, ignoring
// raw SSIDHint and interface name for keying.
func ComputeFingerprint(in FingerprintInput) Fingerprint {
	transport := in.Transport
	if transport == enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_UNSPECIFIED {
		transport = enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_OTHER
	}

	gateways := canonicalizeAddrList(in.GatewayIPs)
	dns := canonicalizeAddrList(in.DNSServers)
	country := strings.ToUpper(strings.TrimSpace(in.CountryCode))
	asn := strings.ToUpper(strings.TrimSpace(in.ASN))

	payload := "gw:" + strings.Join(gateways, ",") + "|dns:" + strings.Join(dns, ",")
	sum := sha256.Sum256([]byte(payload))
	gwDNSHash := hex.EncodeToString(sum[:12])

	transportSlug := transportKey(transport)
	fpID := transportSlug + ":" + gwDNSHash
	if country != "" || asn != "" {
		fpID = fmt.Sprintf("%s:%s:%s:%s", transportSlug, gwDNSHash, country, asn)
	}

	return Fingerprint{
		FingerprintID:  fpID,
		Transport:      transport,
		InterfaceName:  strings.TrimSpace(in.InterfaceName),
		GatewayIPs:     gateways,
		DNSServers:     dns,
		SSIDHint:       strings.TrimSpace(in.SSIDHint),
		CountryCode:    country,
		ASN:            asn,
		GatewayDNSHash: gwDNSHash,
	}
}

// ToProto converts Fingerprint into the secret-free Protobuf NetworkFingerprint.
func (f Fingerprint) ToProto() *enginev1.NetworkFingerprint {
	return &enginev1.NetworkFingerprint{
		FingerprintId: f.FingerprintID,
		Transport:     f.Transport,
		InterfaceName: f.InterfaceName,
		SsidHint:      f.SSIDHint,
		CountryCode:   f.CountryCode,
		Asn:           f.ASN,
	}
}

func transportKey(t enginev1.NetworkTransportType) string {
	switch t {
	case enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI:
		return "wifi"
	case enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR:
		return "cellular"
	case enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_ETHERNET:
		return "ethernet"
	default:
		return "other"
	}
}

func canonicalizeAddrList(items []string) []string {
	if len(items) == 0 {
		return nil
	}
	seen := make(map[string]struct{}, len(items))
	out := make([]string, 0, len(items))
	for _, raw := range items {
		norm := normalizeIPOrHost(raw)
		if norm == "" {
			continue
		}
		if _, dup := seen[norm]; dup {
			continue
		}
		seen[norm] = struct{}{}
		out = append(out, norm)
	}
	sort.Strings(out)
	return out
}

func normalizeIPOrHost(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return ""
	}
	if addr, err := netip.ParseAddr(trimmed); err == nil {
		return addr.Unmap().String()
	}
	return strings.ToLower(trimmed)
}
