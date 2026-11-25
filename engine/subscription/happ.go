package subscription

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"strconv"
	"strings"
	"unicode/utf8"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
)

const (
	maxProfileTitleRunes = 25
	maxAnnounceRunes     = 200
)

var knownHappKeys = map[string]bool{
	"profile-title": true, "profile-update-interval": true, "subscription-userinfo": true,
	"announce": true, "announce-url": true, "sub-expire": true, "sub-expire-button-link": true,
	"subscription-always-hwid-enable": true, "per-app-proxy-mode": true, "per-app-proxy-list": true,
	"subscription-autoconnect": true, "subscription-autoconnect-type": true,
	"no-limit-xhttp-enabled": true, "no-limit-enabled": true, "routing-enable": true,
	"routing": true, "support-url": true, "profile-web-page-url": true,
	"profile-update-url": true, "subscription-url": true, "date": true,
}

// ParseHappMetadata extracts Happ-compatible metadata from HTTP response headers
// and `#`-prefixed lines in the subscription body. HTTP headers take precedence
// over `#`-prefixed body lines when both are present.
//
// Returns the parsed metadata and the body with `#`-comment metadata lines stripped
// (JSON payloads are returned unmodified).
func ParseHappMetadata(headers http.Header, body string) (HappMetadata, string, error) {
	cleanedBody := body
	rawFields := make(map[string]string)
	trimmedBody := strings.TrimSpace(body)
	if !strings.HasPrefix(trimmedBody, "[") && !strings.HasPrefix(trimmedBody, "{") {
		cleanedBody = extractHashHeaders(body, rawFields)
	}
	overlayHTTPHeaders(headers, rawFields)

	meta := HappMetadata{ProviderAppMode: enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_ALL_VIA_VPN}
	if err := applyHappFields(&meta, rawFields); err != nil {
		return HappMetadata{}, cleanedBody, err
	}
	return meta, cleanedBody, nil
}

// StripAndParseHashLines extracts `#key: value` lines from decoded text
// (for example, base64-decoded share link lists that include Happ `#` lines)
// and merges them into meta without overwriting fields already set by HTTP headers.
func StripAndParseHashLines(decodedBody string, headers http.Header) (HappMetadata, string, error) {
	rawFields := make(map[string]string)
	cleaned := extractHashHeaders(decodedBody, rawFields)
	overlayHTTPHeaders(headers, rawFields)

	meta := HappMetadata{ProviderAppMode: enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_ALL_VIA_VPN}
	if err := applyHappFields(&meta, rawFields); err != nil {
		return HappMetadata{}, cleaned, err
	}
	return meta, cleaned, nil
}

func overlayHTTPHeaders(headers http.Header, dst map[string]string) {
	for key, vals := range headers {
		if len(vals) == 0 {
			continue
		}
		if val := strings.TrimSpace(vals[len(vals)-1]); val != "" {
			dst[strings.ToLower(strings.TrimSpace(key))] = val
		}
	}
}

func extractHashHeaders(body string, dst map[string]string) string {
	lines := strings.Split(strings.ReplaceAll(body, "\r\n", "\n"), "\n")
	kept := make([]string, 0, len(lines))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "#") {
			comment := strings.TrimSpace(strings.TrimPrefix(trimmed, "#"))
			if colon := strings.IndexByte(comment, ':'); colon > 0 {
				k := strings.ToLower(strings.TrimSpace(comment[:colon]))
				if knownHappKeys[k] {
					dst[k] = strings.TrimSpace(comment[colon+1:])
				}
			}
			continue
		}
		kept = append(kept, line)
	}
	return strings.Join(kept, "\n")
}

func applyHappFields(meta *HappMetadata, fields map[string]string) error {
	if v, ok := fields["profile-title"]; ok {
		meta.ProfileTitle = truncateRunes(decodeOptionalBase64Value(v), maxProfileTitleRunes)
	}
	if v, ok := fields["profile-update-interval"]; ok {
		if hours, err := strconv.ParseUint(strings.TrimSpace(v), 10, 32); err == nil {
			meta.UpdateIntervalHours = uint32(hours)
		}
	}
	if v, ok := fields["subscription-userinfo"]; ok {
		ui, err := ParseUserinfo(v)
		if err != nil {
			return err
		}
		meta.UserinfoRaw, meta.Userinfo = v, ui
	}
	if v, ok := fields["announce"]; ok {
		meta.AnnounceText = truncateRunes(decodeOptionalBase64Value(v), maxAnnounceRunes)
		if meta.AnnounceText != "" {
			sum := sha256.Sum256([]byte(meta.AnnounceText))
			meta.AnnounceSHA256 = hex.EncodeToString(sum[:])
		}
	}
	meta.AnnounceURL = strings.TrimSpace(fields["announce-url"])
	if v, ok := fields["sub-expire"]; ok {
		meta.SubExpire = parseHeaderBool(v)
	}
	meta.SubExpireButtonLink = strings.TrimSpace(fields["sub-expire-button-link"])
	if v, ok := fields["subscription-always-hwid-enable"]; ok {
		meta.AlwaysHwidEnabled = parseHeaderBool(v)
	}
	if v, ok := fields["per-app-proxy-mode"]; ok {
		meta.ProviderAppMode = parseProviderAppMode(v)
	}
	if v, ok := fields["per-app-proxy-list"]; ok {
		meta.ProviderAppList = parseAppList(v)
	}
	if v, ok := fields["subscription-autoconnect"]; ok {
		meta.AutoconnectEnabled = parseHeaderBool(v)
	}
	meta.AutoconnectType = strings.ToLower(strings.TrimSpace(fields["subscription-autoconnect-type"]))
	if v, ok := firstPresent(fields, "no-limit-xhttp-enabled", "no-limit-enabled"); ok {
		meta.NoLimitXhttp = parseHeaderBool(v)
	}
	if v, ok := firstPresent(fields, "routing-enable", "routing"); ok {
		b := parseHeaderBool(v)
		meta.RoutingEnable = &b
	}
	meta.SupportURL = strings.TrimSpace(fields["support-url"])
	meta.ProfileWebPageURL = strings.TrimSpace(fields["profile-web-page-url"])
	if v, ok := firstPresent(fields, "profile-update-url", "subscription-url"); ok {
		meta.SubscriptionUpdateURL = strings.TrimSpace(v)
	}
	if v, ok := fields["date"]; ok {
		if ts, err := ParseHTTPDate(v); err == nil {
			meta.HTTPDateUnix = ts
		}
	}
	return nil
}

func firstPresent(fields map[string]string, keys ...string) (string, bool) {
	for _, k := range keys {
		if v, ok := fields[k]; ok {
			return v, true
		}
	}
	return "", false
}

func decodeOptionalBase64Value(val string) string {
	trimmed := strings.TrimSpace(val)
	if len(trimmed) >= 7 && strings.EqualFold(trimmed[:7], "base64:") {
		encoded := strings.TrimSpace(trimmed[7:])
		for _, enc := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding, base64.URLEncoding, base64.RawURLEncoding} {
			if b, err := enc.DecodeString(encoded); err == nil {
				return strings.TrimSpace(string(b))
			}
		}
	}
	return trimmed
}

func truncateRunes(s string, maxRunes int) string {
	if maxRunes <= 0 || utf8.RuneCountInString(s) <= maxRunes {
		return s
	}
	var count int
	for idx := range s {
		if count == maxRunes {
			return s[:idx]
		}
		count++
	}
	return s
}

func parseProviderAppMode(raw string) enginev1.AppRoutingPolicy {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "on", "only", "allow":
		return enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_ONLY_SELECTED
	case "bypass", "except", "disallow":
		return enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_ALL_EXCEPT_SELECTED
	default:
		return enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_ALL_VIA_VPN
	}
}

func parseAppList(raw string) []string {
	parts := strings.FieldsFunc(raw, func(r rune) bool {
		return r == ',' || r == ';' || r == '\n' || r == '\r'
	})
	out := make([]string, 0, len(parts))
	seen := make(map[string]struct{}, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed == "" {
			continue
		}
		if _, dup := seen[trimmed]; !dup {
			seen[trimmed] = struct{}{}
			out = append(out, trimmed)
		}
	}
	return out
}
