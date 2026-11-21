package subscription

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

const (
	// MaxAnnounceRunes is the UI/spec character limit for Happ Announce text.
	MaxAnnounceRunes = 200
)

// HappMetadata holds parsed Happ subscription metadata from HTTP headers and
// leading `#`-prefixed body lines.
type HappMetadata struct {
	Title               string
	UpdateIntervalHours int64
	UserInfo            *rpc.UserInfo
	Announce            string
	AnnounceHash        string
	SubExpireEnabled    bool
	ExpireButtonLink    string
	SupportURL          string
	ProfileWebPageURL   string
	AlwaysHWIDEnabled   bool
	ProviderAppMode     rpc.PerAppProxyMode
	ProviderAppList     []string
	AutoconnectEnabled  bool
	AutoconnectType     rpc.AutoconnectType
	NoLimitXHTTP        bool
	RoutingEnabled      bool
	ColorProfile        string
	ProviderID          string
	ServerDateUnix      *int64
}

// DefaultHappMetadata returns HappMetadata with spec-compliant defaults.
func DefaultHappMetadata() HappMetadata {
	return HappMetadata{
		RoutingEnabled: true,
	}
}

// ParseHappHeaders parses Happ metadata from HTTP response headers, including
// the HTTP Date header used to compute UserInfo.DaysRemaining.
func ParseHappHeaders(headers http.Header) HappMetadata {
	meta := DefaultHappMetadata()
	if headers == nil {
		return meta
	}

	if dateStr, ok := headerLookup(headers, "Date"); ok {
		if t, err := http.ParseTime(strings.TrimSpace(dateStr)); err == nil {
			unix := t.Unix()
			meta.ServerDateUnix = &unix
		}
	}

	for key, vals := range headers {
		if len(vals) == 0 {
			continue
		}
		meta.applyKeyValue(key, vals[0])
	}
	meta.recomputeDaysRemaining()
	return meta
}

// ParseHappBody scans leading `#key: value` lines from a subscription body
// without splitting or copying the entire payload, returning the parsed metadata
// and the remaining body starting at the first non-`#` line.
func ParseHappBody(body string, base HappMetadata) (HappMetadata, string) {
	meta := base
	rest := strings.TrimPrefix(body, "\xef\xbb\xbf")

	for len(rest) > 0 {
		lineEnd := strings.IndexByte(rest, '\n')
		var line string
		var next string
		if lineEnd >= 0 {
			line = rest[:lineEnd]
			next = rest[lineEnd+1:]
		} else {
			line = rest
			next = ""
		}

		trimmed := strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if trimmed == "" {
			rest = next
			continue
		}
		if !strings.HasPrefix(trimmed, "#") {
			break
		}

		content := strings.TrimSpace(trimmed[1:])
		if colon := strings.IndexByte(content, ':'); colon > 0 {
			key := strings.TrimSpace(content[:colon])
			val := strings.TrimSpace(content[colon+1:])
			meta.applyKeyValue(key, val)
		}
		rest = next
	}

	meta.recomputeDaysRemaining()
	return meta, rest
}

// ParseHappResponse parses both HTTP headers and leading `#` body lines,
// returning the merged HappMetadata and the remaining subscription payload.
func ParseHappResponse(headers http.Header, body string) (HappMetadata, string) {
	meta := ParseHappHeaders(headers)
	return ParseHappBody(body, meta)
}

// ValidateHTTPSURL validates that raw is an absolute https:// URL with a host
// and no embedded userinfo (rejecting phishing URLs like https://a@evil.example).
func ValidateHTTPSURL(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", errors.New("empty url")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return "", err
	}
	if !strings.EqualFold(u.Scheme, "https") {
		return "", errors.New("url scheme must be https")
	}
	if u.User != nil {
		return "", errors.New("url must not contain userinfo")
	}
	if u.Host == "" || u.Hostname() == "" {
		return "", errors.New("url must contain host")
	}
	return u.String(), nil
}

func (m *HappMetadata) applyKeyValue(rawKey, rawVal string) {
	key := strings.ToLower(strings.TrimSpace(rawKey))
	val := strings.TrimSpace(rawVal)

	switch key {
	case "profile-title":
		m.Title = val
	case "profile-update-interval":
		if hours, err := strconv.ParseInt(val, 10, 64); err == nil && hours > 0 {
			m.UpdateIntervalHours = hours
		}
	case "subscription-userinfo":
		if ui := parseUserInfo(val); ui != nil {
			m.UserInfo = ui
		}
	case "announce":
		decoded := decodeAnnounce(val)
		if decoded != "" {
			m.Announce = decoded
			sum := sha256.Sum256([]byte(decoded))
			m.AnnounceHash = hex.EncodeToString(sum[:])
		}
	case "sub-expire":
		m.SubExpireEnabled = parseHeaderBool(val)
	case "sub-expire-button-link":
		if valid, err := ValidateHTTPSURL(val); err == nil {
			m.ExpireButtonLink = valid
		}
	case "support-url":
		if valid, err := ValidateHTTPSURL(val); err == nil {
			m.SupportURL = valid
		}
	case "profile-web-page-url":
		if valid, err := ValidateHTTPSURL(val); err == nil {
			m.ProfileWebPageURL = valid
		}
	case "subscription-always-hwid-enable":
		m.AlwaysHWIDEnabled = parseHeaderBool(val)
	case "per-app-proxy-mode":
		mode := rpc.PerAppProxyMode(strings.ToLower(val))
		if mode.IsValid() {
			m.ProviderAppMode = mode
		}
	case "per-app-proxy-list":
		m.ProviderAppList = parseCSVList(val)
	case "subscription-autoconnect":
		m.AutoconnectEnabled = parseHeaderBool(val)
	case "subscription-autoconnect-type":
		acType := rpc.AutoconnectType(strings.ToLower(val))
		if acType.IsValid() {
			m.AutoconnectType = acType
		}
	case "no-limit-xhttp-enabled":
		m.NoLimitXHTTP = parseHeaderBool(val)
	case "routing-enable":
		m.RoutingEnabled = parseHeaderBool(val)
	case "color-profile":
		m.ColorProfile = val
	case "provider-id", "x-provider-id":
		m.ProviderID = val
	}
}

func (m *HappMetadata) recomputeDaysRemaining() {
	if m.UserInfo == nil {
		return
	}
	if m.ServerDateUnix != nil {
		m.UserInfo.ServerDateUnix = m.ServerDateUnix
		if m.UserInfo.ExpireUnix > 0 {
			diff := m.UserInfo.ExpireUnix - *m.ServerDateUnix
			var days int64
			if diff > 0 {
				days = diff / 86400
			}
			m.UserInfo.DaysRemaining = &days
			return
		}
	}
	m.UserInfo.DaysRemaining = nil
}

func parseUserInfo(raw string) *rpc.UserInfo {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	var ui rpc.UserInfo
	var hasAny bool
	parts := strings.Split(raw, ";")
	for _, part := range parts {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		eq := strings.IndexByte(part, '=')
		if eq <= 0 {
			continue
		}
		k := strings.ToLower(strings.TrimSpace(part[:eq]))
		vStr := strings.TrimSpace(part[eq+1:])
		v, err := strconv.ParseInt(vStr, 10, 64)
		if err != nil || v < 0 {
			continue
		}
		switch k {
		case "upload":
			ui.UploadBytes = v
			hasAny = true
		case "download":
			ui.DownloadBytes = v
			hasAny = true
		case "total":
			ui.TotalBytes = v
			hasAny = true
		case "expire":
			ui.ExpireUnix = v
			hasAny = true
		}
	}
	if !hasAny {
		return nil
	}
	return &ui
}

func decodeAnnounce(raw string) string {
	val := strings.TrimSpace(raw)
	if val == "" {
		return ""
	}
	if len(val) >= 7 && strings.EqualFold(val[:7], "base64:") {
		encoded := strings.TrimSpace(val[7:])
		decoded, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			decoded, err = base64.RawStdEncoding.DecodeString(encoded)
			if err != nil {
				return ""
			}
		}
		val = strings.TrimSpace(string(decoded))
	}
	return truncateRunes(val, MaxAnnounceRunes)
}

func truncateRunes(s string, max int) string {
	if utf8.RuneCountInString(s) <= max {
		return s
	}
	var b strings.Builder
	count := 0
	for _, r := range s {
		if count >= max {
			break
		}
		b.WriteRune(r)
		count++
	}
	return b.String()
}

func parseHeaderBool(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}

func parseCSVList(raw string) []string {
	if strings.TrimSpace(raw) == "" {
		return nil
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		trimmed := strings.TrimSpace(p)
		if trimmed != "" {
			out = append(out, trimmed)
		}
	}
	return out
}
