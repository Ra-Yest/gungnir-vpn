package subscription

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

const (
	maxProfileTitleRunes = 25
	maxAnnounceRunes     = 200
)

// HappMetadata holds parsed Happ subscription metadata from HTTP headers and
// leading `#`-prefixed lines in the subscription body.
type HappMetadata struct {
	Title, Announce, AnnounceHash, ExpireButtonLink, SupportURL, ProfileWebPageURL, ColorProfile, ProviderID string
	UpdateIntervalHours                                                                                     int64
	UserInfo                                                                                                *rpc.UserInfo
	SubExpireEnabled, AlwaysHWIDEnabled, AutoconnectEnabled, NoLimitXHTTP, RoutingEnabled                   bool
	ProviderAppMode                                                                                         rpc.PerAppProxyMode
	ProviderAppList                                                                                         []string
	AutoconnectType                                                                                         rpc.AutoconnectType
	ServerDate                                                                                              *time.Time
}

// ParseHappHeaders parses Happ metadata from HTTP response headers only.
func ParseHappHeaders(headers http.Header) HappMetadata {
	meta, _ := ParseHappMetadata(headers, "")
	return meta
}

// ParseHappMetadata parses Happ metadata from HTTP headers and leading `#`-lines
// in body, returning the parsed metadata and the remaining body.
func ParseHappMetadata(headers http.Header, body string) (HappMetadata, string) {
	meta := HappMetadata{RoutingEnabled: true}
	if headers != nil {
		if dateRaw := strings.TrimSpace(headers.Get("Date")); dateRaw != "" {
			if parsed, err := http.ParseTime(dateRaw); err == nil {
				utc := parsed.UTC()
				meta.ServerDate = &utc
			}
		}
		for key, values := range headers {
			if len(values) > 0 {
				applyHappKV(&meta, key, values[0])
			}
		}
	}

	remaining := body
	if body != "" {
		lines, consumed := strings.Split(body, "\n"), 0
		for i, rawLine := range lines {
			trimmed := strings.TrimSpace(strings.TrimRight(rawLine, "\r"))
			if trimmed == "" {
				consumed = i + 1
				continue
			}
			if !strings.HasPrefix(trimmed, "#") {
				break
			}
			consumed = i + 1
			if k, v, ok := strings.Cut(strings.TrimSpace(trimmed[1:]), ":"); ok {
				applyHappKV(&meta, k, v)
			}
		}
		remaining = strings.Join(lines[consumed:], "\n")
	}

	if meta.UserInfo != nil {
		if meta.ServerDate != nil {
			unix := meta.ServerDate.Unix()
			meta.UserInfo.ServerDateUnix = &unix
			if meta.UserInfo.ExpireUnix > 0 {
				days := max(int64(0), (meta.UserInfo.ExpireUnix-unix)/86400)
				meta.UserInfo.DaysRemaining = &days
			}
		} else {
			meta.UserInfo.ServerDateUnix, meta.UserInfo.DaysRemaining = nil, nil
		}
	}
	return meta, remaining
}

// ValidateHTTPSURL validates that raw is an absolute https:// URL with a non-empty host.
func ValidateHTTPSURL(raw string) (string, bool) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.HasPrefix(trimmed, `\\`) {
		return "", false
	}
	u, err := url.Parse(trimmed)
	if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" || u.Hostname() == "" {
		return "", false
	}
	u.Scheme = "https"
	return u.String(), true
}

func applyHappKV(meta *HappMetadata, rawKey, rawVal string) {
	key, val := strings.ToLower(strings.TrimSpace(rawKey)), strings.TrimSpace(rawVal)
	if key == "" || val == "" {
		return
	}
	boolTargets := map[string]*bool{
		"sub-expire": &meta.SubExpireEnabled, "subscription-always-hwid-enable": &meta.AlwaysHWIDEnabled,
		"subscription-autoconnect": &meta.AutoconnectEnabled, "no-limit-xhttp-enabled": &meta.NoLimitXHTTP,
		"no-limit-enabled": &meta.NoLimitXHTTP, "routing-enable": &meta.RoutingEnabled, "routing": &meta.RoutingEnabled,
	}
	if target, ok := boolTargets[key]; ok {
		*target = parseHeaderBool(val)
		return
	}
	switch key {
	case "profile-title":
		meta.Title = truncateRunes(val, maxProfileTitleRunes)
	case "profile-update-interval":
		if hours, err := strconv.ParseInt(val, 10, 64); err == nil && hours > 0 {
			meta.UpdateIntervalHours = hours
		}
	case "subscription-userinfo":
		if ui := parseUserInfo(val); ui != nil {
			meta.UserInfo = ui
		}
	case "announce":
		if decoded := decodeAnnounce(val); decoded != "" {
			meta.Announce = truncateRunes(decoded, maxAnnounceRunes)
			sum := sha256.Sum256([]byte(meta.Announce))
			meta.AnnounceHash = hex.EncodeToString(sum[:])
		}
	case "sub-expire-button-link", "support-url", "profile-web-page-url":
		if u, ok := ValidateHTTPSURL(val); ok {
			targets := map[string]*string{"sub-expire-button-link": &meta.ExpireButtonLink, "support-url": &meta.SupportURL, "profile-web-page-url": &meta.ProfileWebPageURL}
			*targets[key] = u
		}
	case "per-app-proxy-mode":
		if mode := rpc.PerAppProxyMode(strings.ToLower(val)); mode.IsValid() {
			meta.ProviderAppMode = mode
		}
	case "per-app-proxy-list":
		meta.ProviderAppList = parseAppList(val)
	case "subscription-autoconnect-type":
		if acType := rpc.AutoconnectType(strings.ToLower(val)); acType.IsValid() {
			meta.AutoconnectType = acType
		}
	case "color-profile":
		meta.ColorProfile = val
	case "provider-id":
		meta.ProviderID = val
	}
}

func parseUserInfo(raw string) *rpc.UserInfo {
	ui, hasField := &rpc.UserInfo{}, false
	targets := map[string]*int64{"upload": &ui.UploadBytes, "download": &ui.DownloadBytes, "total": &ui.TotalBytes, "expire": &ui.ExpireUnix}
	for _, part := range strings.Split(raw, ";") {
		k, v, ok := strings.Cut(strings.TrimSpace(part), "=")
		if !ok {
			continue
		}
		if num, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil && num >= 0 {
			if dst, known := targets[strings.ToLower(strings.TrimSpace(k))]; known {
				*dst, hasField = num, true
			}
		}
	}
	if !hasField {
		return nil
	}
	return ui
}

func decodeAnnounce(raw string) string {
	if len(raw) >= 7 && strings.EqualFold(raw[:7], "base64:") {
		enc := strings.TrimSpace(raw[7:])
		for _, dec := range []*base64.Encoding{base64.StdEncoding, base64.RawStdEncoding} {
			if b, err := dec.DecodeString(enc); err == nil {
				return strings.TrimSpace(string(b))
			}
		}
		return ""
	}
	return raw
}

func parseAppList(raw string) []string {
	var out []string
	for _, p := range strings.Split(raw, ",") {
		if item := strings.TrimSpace(p); item != "" && !strings.Contains(item, "..") && !strings.ContainsAny(item, "\r\n\t") {
			out = append(out, item)
		}
	}
	return out
}

func parseHeaderBool(raw string) bool {
	return slices.Contains([]string{"1", "true", "yes", "on"}, strings.ToLower(strings.TrimSpace(raw)))
}

func truncateRunes(s string, maxLen int) string {
	if maxLen <= 0 || utf8.RuneCountInString(s) <= maxLen {
		return s
	}
	runes := []rune(s)
	return string(runes[:maxLen])
}
