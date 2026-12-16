package subscription

import (
	"crypto/sha256"
	"encoding/hex"
	"net/netip"
	"regexp"
	"strconv"
	"strings"
)

var (
	reNodeTagSchemeNoSlashes = regexp.MustCompile(`(?i)(?:^|[^a-z0-9])(vless|vmess|trojan|ss|ssr|tuic|hysteria2?|hy2|wireguard|socks5?|https?):`)
	reNodeTagUUID            = regexp.MustCompile(`(?i)[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}`)
	reNodeTagIPv4            = regexp.MustCompile(`(?:^|[^0-9.])(\d{1,3}(?:\.\d{1,3}){3})(?:$|[^0-9.])`)
	reNodeTagIPv6Full        = regexp.MustCompile(`(?i)(?:^|[^0-9a-f:])([0-9a-f]{1,4}(?::[0-9a-f]{1,4}){7})(?:$|[^0-9a-f:])`)
	reNodeTagDomain          = regexp.MustCompile(`(?:^|[^a-zA-Z0-9-])(?:[a-zA-Z0-9](?:[a-zA-Z0-9-]*[a-zA-Z0-9])?\.)+[a-zA-Z]{2,}(?:$|[^a-zA-Z0-9-])`)
	reNodeTagLocalhost       = regexp.MustCompile(`(?i)(?:^|[^a-z0-9-])localhost(?:$|[^a-z0-9-])`)
	reNodeTagHostPort        = regexp.MustCompile(`(?:^|[^a-zA-Z0-9:-])[a-zA-Z0-9.\[\]-]+:([0-9]{1,5})(?:$|[/\?#\s\r\n\]])`)
)

func isOpaqueTimelineNodeID(tag string) bool {
	if !strings.HasPrefix(tag, "node:") || len(tag) != len("node:")+12 {
		return false
	}
	for i := len("node:"); i < len(tag); i++ {
		c := tag[i]
		if !((c >= '0' && c <= '9') || (c >= 'a' && c <= 'f')) {
			return false
		}
	}
	return true
}

func isSensitiveNodeTag(tag string) bool {
	tag = strings.TrimSpace(tag)
	if tag == "" || isOpaqueTimelineNodeID(tag) {
		return false
	}
	for _, r := range tag {
		if r < 0x20 || r == 0x7f {
			return true
		}
	}
	if strings.Contains(tag, "://") ||
		strings.ContainsAny(tag, "@?&=\\") ||
		strings.Contains(tag, "::") {
		return true
	}
	if reNodeTagSchemeNoSlashes.MatchString(tag) ||
		reNodeTagUUID.MatchString(tag) ||
		reNodeTagDomain.MatchString(tag) ||
		reNodeTagLocalhost.MatchString(tag) ||
		reNodeTagIPv6Full.MatchString(tag) {
		return true
	}
	for _, m := range reNodeTagIPv4.FindAllStringSubmatch(tag, -1) {
		if addr, err := netip.ParseAddr(m[1]); err == nil && addr.Is4() {
			return true
		}
	}
	for _, m := range reNodeTagHostPort.FindAllStringSubmatch(tag, -1) {
		if port, err := strconv.Atoi(m[1]); err == nil && port >= 1 && port <= 65535 {
			return true
		}
	}
	return false
}

// FormatTimelineNodeID returns a deterministic opaque node:<12hex> identifier
// for non-empty tags so timeline summaries never leak raw endpoints or URIs.
func FormatTimelineNodeID(tag string) string {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return "unknown"
	}
	if isOpaqueTimelineNodeID(tag) {
		return tag
	}
	sum := sha256.Sum256([]byte("watchdog-timeline-node:" + tag))
	return "node:" + hex.EncodeToString(sum[:6])
}

// FormatIPCNodeTag redacts sensitive node tags (URIs, credentials, hosts, IPs,
// UUIDs) into a deterministic opaque node:<12hex> ID while preserving safe names.
func FormatIPCNodeTag(tag string) string {
	tag = strings.TrimSpace(tag)
	if tag == "" {
		return ""
	}
	if isSensitiveNodeTag(tag) {
		return FormatTimelineNodeID(tag)
	}
	return tag
}
