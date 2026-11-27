//go:build windows

// Package diag implements the cancellable 6-step Windows diagnostics runner,
// daemon-side secret-masked ExportDiagnostics bundle writer, and binary/Wintun/port self-test.
package diag

import (
	"net/url"
	"regexp"
	"sort"
	"strings"
)

const (
	nilUUID = "00000000-0000-0000-0000-000000000000"

	maskedUUIDPlaceholder   = "MASKED_UUID"
	maskedPBKPlaceholder    = "MASKED_PBK"
	maskedSIDPlaceholder    = "MASKED_SID"
	maskedTokenPlaceholder  = "<MASKED>"
	maskedSecretPlaceholder = "MASKED_SECRET"
	maskedSubURLPlaceholder = "https://MASKED_HOST/MASKED_SUB_URL"
)

var (
	uuidPattern          = regexp.MustCompile(`\b[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}\b`)
	realityQueryPattern  = regexp.MustCompile(`(?i)(^|[^A-Za-z0-9_])(pbk|sid)=([A-Za-z0-9_-]{4,})`)
	realityJSONPattern   = regexp.MustCompile(`(?i)"(publicKey|shortId|pbk|sid)"\s*:\s*"([^"]+)"`)
	proxyURICredPattern  = regexp.MustCompile(`(?i)((?:vless|vmess|trojan|ss)://)([^\s"'` + "`" + `<>]+)@([^\s"'` + "`" + `<>]+)`)
	vmessRawURIPattern   = regexp.MustCompile(`(?i)(vmess://)([A-Za-z0-9+/=_-]{16,})`)
	deepLinkPattern      = regexp.MustCompile(`(?i)(?:happ|v2raytun)://[^\s"'` + "`" + `<>]+`)
	bearerPattern        = regexp.MustCompile(`(?i)(authorization\s*[:=]\s*bearer\s+)([A-Za-z0-9._-]{12,})`)
	providerTokenPattern = regexp.MustCompile(`\b(?:gh[pousr]_[A-Za-z0-9]{20,}|github_pat_[A-Za-z0-9_]{20,})\b`)
	secretAssignPattern  = regexp.MustCompile(`(?i)(\b(?:access_token|auth_token|api_token|secret_key|private_key|x-api-key|x-hwid)\b\s*[:=]\s*["']?)([A-Za-z0-9+/=_-]{8,})(["']?)`)
	subURLPattern        = regexp.MustCompile(`(?i)https?://[^\s"'` + "`" + `<>]+`)
	privateKeyPEMPattern = regexp.MustCompile(`-----BEGIN (?:RSA |EC |OPENSSH |AGE )?PRIVATE KEY-----[\s\S]*?(?:-----END (?:RSA |EC |OPENSSH |AGE )?PRIVATE KEY-----|$)`)
	fixtureSecretPattern = regexp.MustCompile(`MASKED_PARAM_0[12]_[A-Za-z0-9_-]*`)
)

// MaskSecrets redacts all UUIDs, Reality pbk/sid parameters, proxy URIs,
// subscription URLs/tokens, private keys, bearer/provider tokens, HWIDs, and any
// caller-supplied extraSecrets so the output complies with build/scripts/check_secrets.py.
func MaskSecrets(input string, extraSecrets ...string) string {
	if input == "" {
		return ""
	}
	out := input

	// 1. Redact explicit caller-provided secrets (longest first to avoid partial leftovers).
	if len(extraSecrets) > 0 {
		unique := make([]string, 0, len(extraSecrets)*2)
		seen := make(map[string]struct{})
		for _, raw := range extraSecrets {
			s := strings.TrimSpace(raw)
			if len(s) < 4 {
				continue
			}
			for _, variant := range []string{s, url.QueryEscape(s)} {
				if _, ok := seen[variant]; !ok && len(variant) >= 4 {
					seen[variant] = struct{}{}
					unique = append(unique, variant)
				}
			}
		}
		sort.Slice(unique, func(i, j int) bool {
			return len(unique[i]) > len(unique[j])
		})
		for _, sec := range unique {
			if strings.HasPrefix(strings.ToLower(sec), "http://") || strings.HasPrefix(strings.ToLower(sec), "https://") {
				out = strings.ReplaceAll(out, sec, maskedSubURLPlaceholder)
			} else {
				out = strings.ReplaceAll(out, sec, maskedSecretPlaceholder)
			}
		}
	}

	// 2. Redact private key blocks.
	out = privateKeyPEMPattern.ReplaceAllString(out, "MASKED_PRIVATE_KEY_BLOCK")

	// 3. Redact proxy share URIs (vless/vmess/trojan/ss) and deep links.
	out = proxyURICredPattern.ReplaceAllString(out, "${1}MASKED_CREDENTIAL@MASKED_HOST")
	out = vmessRawURIPattern.ReplaceAllString(out, "${1}MASKED_CREDENTIAL")
	out = deepLinkPattern.ReplaceAllString(out, maskedSubURLPlaceholder)

	// 4. Redact subscription-like URLs (preserving neutral probe URLs like gstatic/1.1.1.1).
	out = subURLPattern.ReplaceAllStringFunc(out, maskURLIfSensitive)

	// 5. Redact Bearer tokens and provider PATs.
	out = bearerPattern.ReplaceAllString(out, "${1}"+maskedTokenPlaceholder)
	out = providerTokenPattern.ReplaceAllString(out, maskedTokenPlaceholder)

	// 6. Redact Reality pbk/sid parameters in URLs, logs, and JSON configs.
	out = realityQueryPattern.ReplaceAllStringFunc(out, func(m string) string {
		sub := realityQueryPattern.FindStringSubmatch(m)
		if len(sub) != 4 {
			return m
		}
		prefix, key, val := sub[1], sub[2], sub[3]
		if isAlreadyMasked(val) {
			return m
		}
		if strings.EqualFold(key, "pbk") {
			return prefix + key + "=" + maskedPBKPlaceholder
		}
		return prefix + key + "=" + maskedSIDPlaceholder
	})
	out = realityJSONPattern.ReplaceAllStringFunc(out, func(m string) string {
		sub := realityJSONPattern.FindStringSubmatch(m)
		if len(sub) != 3 {
			return m
		}
		key, val := sub[1], sub[2]
		if isAlreadyMasked(val) {
			return m
		}
		if strings.EqualFold(key, "publicKey") || strings.EqualFold(key, "pbk") {
			return `"` + key + `":"` + maskedPBKPlaceholder + `"`
		}
		return `"` + key + `":"` + maskedSIDPlaceholder + `"`
	})

	// 7. Redact explicit secret assignments (access_token, private_key, x-hwid, etc.).
	out = secretAssignPattern.ReplaceAllStringFunc(out, func(m string) string {
		sub := secretAssignPattern.FindStringSubmatch(m)
		if len(sub) != 4 {
			return m
		}
		prefix, val, suffix := sub[1], sub[2], sub[3]
		if isAlreadyMasked(val) {
			return m
		}
		return prefix + maskedSecretPlaceholder + suffix
	})

	// 8. Redact all non-nil UUIDs.
	out = uuidPattern.ReplaceAllStringFunc(out, func(u string) string {
		if strings.EqualFold(u, nilUUID) {
			return u
		}
		return maskedUUIDPlaceholder
	})

	// 9. Redact any standalone fixture-style secret tokens (e.g. MASKED_PARAM_01_*, MASKED_PARAM_02_*).
	out = fixtureSecretPattern.ReplaceAllString(out, maskedSecretPlaceholder)

	return out
}

// HasPotentialSecretLeak checks whether text triggers any of the secret rules
// enforced by build/scripts/check_secrets.py or contains forbidden fixture secrets.
func HasPotentialSecretLeak(text string) (string, bool) {
	for _, m := range uuidPattern.FindAllString(text, -1) {
		if !strings.EqualFold(m, nilUUID) {
			return "uuid", true
		}
	}
	for _, sub := range realityQueryPattern.FindAllStringSubmatch(text, -1) {
		if len(sub) == 4 && !isAlreadyMasked(sub[3]) {
			return "reality_param", true
		}
	}
	for _, sub := range realityJSONPattern.FindAllStringSubmatch(text, -1) {
		if len(sub) == 3 && !isAlreadyMasked(sub[2]) {
			return "reality_param", true
		}
	}
	for _, m := range proxyURICredPattern.FindAllStringSubmatch(text, -1) {
		if len(m) >= 3 && !isAlreadyMasked(m[2]) {
			return "proxy_uri_credentials", true
		}
	}
	if bearerPattern.MatchString(text) {
		return "bearer_token", true
	}
	if providerTokenPattern.MatchString(text) {
		return "provider_token", true
	}
	for _, sub := range secretAssignPattern.FindAllStringSubmatch(text, -1) {
		if len(sub) == 4 && !isAlreadyMasked(sub[2]) {
			return "secret_assignment", true
		}
	}
	if privateKeyPEMPattern.MatchString(text) {
		return "private_key_block", true
	}
	if fixtureSecretPattern.MatchString(text) {
		return "forbidden_fixture_secret", true
	}
	return "", false
}

func isForbiddenFixtureSecret(val string) bool {
	return strings.Contains(val, "MASKED_PARAM_01_") || strings.Contains(val, "MASKED_PARAM_02_")
}

func isAlreadyMasked(val string) bool {
	if isForbiddenFixtureSecret(val) {
		return false
	}
	return strings.HasPrefix(val, "MASKED") ||
		strings.HasPrefix(val, "REDACTED") ||
		strings.HasPrefix(val, "***") ||
		strings.HasPrefix(val, "<")
}

func maskURLIfSensitive(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return raw
	}
	lowerPath := strings.ToLower(u.Path)
	lowerQuery := strings.ToLower(u.RawQuery)
	sensitive := u.User != nil ||
		strings.Contains(lowerPath, "/sub/") ||
		strings.HasSuffix(lowerPath, "/sub") ||
		strings.Contains(lowerPath, "/token/") ||
		strings.Contains(lowerQuery, "token=") ||
		strings.Contains(lowerQuery, "key=") ||
		strings.Contains(lowerQuery, "secret=") ||
		strings.Contains(lowerQuery, "auth=") ||
		strings.Contains(lowerQuery, "hwid=") ||
		strings.Contains(lowerQuery, "uuid=") ||
		strings.Contains(lowerQuery, "pbk=") ||
		strings.Contains(lowerQuery, "sid=") ||
		hasLongOpaqueSegment(u.Path)

	if !sensitive {
		return raw
	}
	return maskedSubURLPlaceholder
}

func hasLongOpaqueSegment(p string) bool {
	for _, seg := range strings.Split(p, "/") {
		if len(seg) >= 16 && !strings.Contains(seg, ".") && !strings.EqualFold(seg, "MASKED_SUB_URL") {
			return true
		}
	}
	return false
}
