// Package patcher implements the non-destructive arbitrary JSON-tree Xray
// config patcher (TDD v3.5 ADR-003: Rule 0 + Rules 1-16), Flowseal Hybrid
// list contract (C-HYBRID-LISTS), DNS sanitization, full-config referential
// integrity validation, trimmed testXray builder, and cacheable probeConfig.
package patcher

import (
	"bufio"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/netip"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// Shared Flowseal Zapret v1.10.4 relative path constants (Contract C-HYBRID-LISTS).
//
// [HYB-1] Base Flowseal list files are strictly read-only and MUST NEVER be modified.
// Dynamic Hybrid exclusions and user domains are written strictly to the three
// `*-user.txt` files below.
//
// [HYB-2] Both engine/patcher and daemon-windows/zapret import these exact constants
// and line-filtering helpers so Hybrid direct-routing and Zapret exclusions remain
// synchronized.
const (
	// Base Flowseal lists (READ-ONLY — never modify).
	FlowsealListGeneralRelPath  = "lists/list-general.txt"
	FlowsealListGoogleRelPath   = "lists/list-google.txt"
	FlowsealListExcludeRelPath  = "lists/list-exclude.txt"
	FlowsealIPSetAllRelPath     = "lists/ipset-all.txt"
	FlowsealIPSetExcludeRelPath = "lists/ipset-exclude.txt"

	// Dynamic user lists (WRITABLE by daemon-windows/zapret).
	FlowsealListGeneralUserRelPath  = "lists/list-general-user.txt"
	FlowsealListExcludeUserRelPath  = "lists/list-exclude-user.txt"
	FlowsealIPSetExcludeUserRelPath = "lists/ipset-exclude-user.txt"
)

// FlowsealHybridDirectSourceRelPaths lists the Flowseal domain lists read by
// engine/patcher in Hybrid mode to route YouTube/Discord traffic to direct
// so winws.exe can process it.
var FlowsealHybridDirectSourceRelPaths = []string{
	FlowsealListGeneralRelPath,
	FlowsealListGoogleRelPath,
	FlowsealListGeneralUserRelPath,
}

// FlowsealWritableUserListRelPaths enumerates the exact set of Flowseal list
// files that may be written by the daemon ([HYB-1]).
var FlowsealWritableUserListRelPaths = []string{
	FlowsealListGeneralUserRelPath,
	FlowsealListExcludeUserRelPath,
	FlowsealIPSetExcludeUserRelPath,
}

// FlowsealReadOnlyBaseListRelPaths enumerates base Flowseal list files that
// MUST NEVER be modified ([HYB-1]).
var FlowsealReadOnlyBaseListRelPaths = []string{
	FlowsealListGeneralRelPath,
	FlowsealListGoogleRelPath,
	FlowsealListExcludeRelPath,
	FlowsealIPSetAllRelPath,
	FlowsealIPSetExcludeRelPath,
}

// NormalizeFlowsealRelPath normalizes separators and cleans a relative Flowseal path.
func NormalizeFlowsealRelPath(relPath string) string {
	cleaned := strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/")
	cleaned = path.Clean(cleaned)
	return strings.TrimPrefix(cleaned, "./")
}

// IsWritableFlowsealList returns true strictly for the three permitted user list paths ([HYB-1]).
func IsWritableFlowsealList(relPath string) bool {
	norm := NormalizeFlowsealRelPath(relPath)
	for _, allowed := range FlowsealWritableUserListRelPaths {
		if norm == allowed {
			return true
		}
	}
	return false
}

// IsBaseFlowsealList returns true if relPath points to a read-only base Flowseal list ([HYB-1]).
func IsBaseFlowsealList(relPath string) bool {
	norm := NormalizeFlowsealRelPath(relPath)
	for _, base := range FlowsealReadOnlyBaseListRelPaths {
		if norm == base {
			return true
		}
	}
	return false
}

// NormalizeFlowsealDomainLine cleans a single line from a Flowseal domain list.
// Returns ("", false) for blank lines, comments, IP literals, or malformed entries.
func NormalizeFlowsealDomainLine(line string) (string, bool) {
	s := strings.TrimPrefix(line, "\uFEFF")
	s = strings.TrimSpace(s)
	if s == "" || strings.HasPrefix(s, "#") || strings.HasPrefix(s, ";") {
		return "", false
	}
	// Strip inline comments separated by whitespace.
	if idx := strings.IndexAny(s, "#;"); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	s = strings.ToLower(strings.TrimSpace(s))
	if s == "" {
		return "", false
	}

	// Preserve explicit Xray domain prefixes if already present.
	for _, pfx := range []string{"domain:", "full:", "regexp:", "geosite:"} {
		if strings.HasPrefix(s, pfx) {
			rest := strings.TrimSpace(strings.TrimPrefix(s, pfx))
			if rest == "" || strings.ContainsAny(rest, " \t\r\n/\\") {
				return "", false
			}
			return pfx + rest, true
		}
	}

	s = strings.TrimPrefix(s, "*.")
	s = strings.TrimPrefix(s, ".")
	s = strings.TrimSuffix(s, ".")
	if s == "" || strings.ContainsAny(s, " \t\r\n/\\:@?=&") {
		return "", false
	}
	// Reject bare IP literals in domain lists.
	if _, err := netip.ParseAddr(s); err == nil {
		return "", false
	}
	isPunycodeLabel := strings.HasPrefix(s, "xn--") && len(s) > 4
	if !strings.Contains(s, ".") && !isPunycodeLabel {
		return "", false
	}
	if strings.HasPrefix(s, "-") || strings.HasSuffix(s, "-") {
		return "", false
	}
	for _, r := range s {
		if !((r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') || r == '-' || r == '.' || r == '_') {
			return "", false
		}
	}
	return s, true
}

// FilterFlowsealDomainLines normalizes and deduplicates Flowseal domain list lines
// while preserving first-seen deterministic order ([HYB-2]).
func FilterFlowsealDomainLines(lines []string) []string {
	seen := make(map[string]struct{}, len(lines))
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		norm, ok := NormalizeFlowsealDomainLine(line)
		if !ok {
			continue
		}
		if _, dup := seen[norm]; dup {
			continue
		}
		seen[norm] = struct{}{}
		out = append(out, norm)
	}
	return out
}

// ParseFlowsealDomainLines reads and filters domain lines from r.
func ParseFlowsealDomainLines(r io.Reader) ([]string, error) {
	raw, err := readFlowsealLines(r)
	if err != nil {
		return nil, err
	}
	return FilterFlowsealDomainLines(raw), nil
}

func readFlowsealLines(r io.Reader) ([]string, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 256*1024)
	var raw []string
	for scanner.Scan() {
		raw = append(raw, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	return raw, nil
}

// LoadHybridDirectDomains reads Flowseal lists/list-general.txt and
// lists/list-general-user.txt (when present) without modifying any files,
// returning normalized deduplicated domains for Hybrid direct-routing.
func LoadHybridDirectDomains(zapretDir string) ([]string, error) {
	domains, _, err := LoadHybridDirectEntries(zapretDir)
	return domains, err
}

// LoadHybridDirectEntries reads Flowseal lists/list-general.txt and
// lists/list-general-user.txt (when present) without modifying any files,
// returning normalized deduplicated domains and IP/CIDR entries for Hybrid direct-routing.
func LoadHybridDirectEntries(zapretDir string) (domains []string, ips []string, err error) {
	if strings.TrimSpace(zapretDir) == "" {
		return nil, nil, nil
	}
	var combined []string
	for _, rel := range FlowsealHybridDirectSourceRelPaths {
		full := filepath.Join(zapretDir, filepath.FromSlash(rel))
		f, openErr := os.Open(full)
		if openErr != nil {
			if errors.Is(openErr, os.ErrNotExist) {
				continue
			}
			return nil, nil, openErr
		}
		lines, scanErr := readFlowsealLines(f)
		_ = f.Close()
		if scanErr != nil {
			return nil, nil, scanErr
		}
		combined = append(combined, lines...)
	}
	return FilterFlowsealDomainLines(combined), FilterFlowsealIPSetLines(combined), nil
}

// FormatXrayDomainRuleEntries converts normalized Flowseal domains into Xray
// routing rule domain matchers (prefixing bare domains with "domain:").
func FormatXrayDomainRuleEntries(domains []string) []string {
	filtered := FilterFlowsealDomainLines(domains)
	out := make([]string, 0, len(filtered))
	for _, d := range filtered {
		if strings.HasPrefix(d, "domain:") ||
			strings.HasPrefix(d, "full:") ||
			strings.HasPrefix(d, "regexp:") ||
			strings.HasPrefix(d, "geosite:") {
			out = append(out, d)
		} else {
			out = append(out, "domain:"+d)
		}
	}
	return out
}

// NormalizeFlowsealIPSetLine validates and normalizes an IP or CIDR entry for
// lists/ipset-exclude-user.txt.
func NormalizeFlowsealIPSetLine(line string) (string, bool) {
	s := strings.TrimPrefix(line, "\uFEFF")
	s = strings.TrimSpace(s)
	if s == "" || strings.HasPrefix(s, "#") || strings.HasPrefix(s, ";") {
		return "", false
	}
	if idx := strings.IndexAny(s, "#;"); idx >= 0 {
		s = strings.TrimSpace(s[:idx])
	}
	if pfx, err := netip.ParsePrefix(s); err == nil {
		return pfx.Masked().String(), true
	}
	if addr, err := netip.ParseAddr(s); err == nil {
		return addr.Unmap().String(), true
	}
	return "", false
}

// FilterFlowsealIPSetLines normalizes and deduplicates IP/CIDR entries in order.
func FilterFlowsealIPSetLines(lines []string) []string {
	seen := make(map[string]struct{}, len(lines))
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		norm, ok := NormalizeFlowsealIPSetLine(line)
		if !ok {
			continue
		}
		if _, dup := seen[norm]; dup {
			continue
		}
		seen[norm] = struct{}{}
		out = append(out, norm)
	}
	return out
}

// ExtractHybridExclusions inspects a raw or patched Xray config and extracts:
//   - ipExclusions: proxy server IP addresses + TUN gateway CIDR (for lists/ipset-exclude-user.txt)
//   - domainExclusions: proxy server hostnames and TLS/Reality SNIs (for lists/list-exclude-user.txt)
func ExtractHybridExclusions(rawConfig []byte, tunGatewayCIDR string) (ipExclusions []string, domainExclusions []string, err error) {
	var cfg map[string]any
	if err := json.Unmarshal(rawConfig, &cfg); err != nil {
		return nil, nil, err
	}
	var rawIPs []string
	var rawDomains []string

	if strings.TrimSpace(tunGatewayCIDR) != "" {
		rawIPs = append(rawIPs, tunGatewayCIDR)
	}

	outbounds, _ := cfg["outbounds"].([]any)
	for _, item := range outbounds {
		ob, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if !isProxyOutbound(ob) {
			continue
		}
		for _, addr := range extractOutboundAddresses(ob) {
			if ip := net.ParseIP(addr); ip != nil {
				rawIPs = append(rawIPs, addr)
			} else if addr != "" {
				rawDomains = append(rawDomains, addr)
			}
		}
		for _, sni := range extractOutboundSNIs(ob) {
			rawDomains = append(rawDomains, sni)
		}
	}

	return FilterFlowsealIPSetLines(rawIPs), FilterFlowsealDomainLines(rawDomains), nil
}

func extractOutboundAddresses(ob map[string]any) []string {
	var addrs []string
	settings, _ := ob["settings"].(map[string]any)
	for _, listKey := range []string{"vnext", "servers"} {
		items, _ := settings[listKey].([]any)
		for _, it := range items {
			m, _ := it.(map[string]any)
			if addr, _ := m["address"].(string); strings.TrimSpace(addr) != "" {
				addrs = append(addrs, strings.TrimSpace(addr))
			}
		}
	}
	if addr, _ := settings["address"].(string); strings.TrimSpace(addr) != "" {
		addrs = append(addrs, strings.TrimSpace(addr))
	}
	return addrs
}

func extractOutboundSNIs(ob map[string]any) []string {
	var snis []string
	ss, _ := ob["streamSettings"].(map[string]any)
	for _, secKey := range []string{"realitySettings", "tlsSettings"} {
		sec, _ := ss[secKey].(map[string]any)
		if sni, _ := sec["serverName"].(string); strings.TrimSpace(sni) != "" {
			snis = append(snis, strings.TrimSpace(sni))
		}
	}
	return snis
}
