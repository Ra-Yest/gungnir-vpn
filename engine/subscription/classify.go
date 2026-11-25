package subscription

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strconv"
	"strings"
)

const nilUUID = "00000000-0000-0000-0000-000000000000"

var stubPhrases = []string{
	"приложение не поддерживается",
	"не поддерживается",
	"обновите клиент",
	"обновите приложение",
	"app not supported",
	"unsupported client",
}

// ExtractCountryCode extracts a 2-letter uppercase country code from Unicode
// Regional Indicator symbols (U+1F1E6..U+1F1FF) in trimmed remarks.
func ExtractCountryCode(remarks string) string {
	runes := []rune(strings.TrimSpace(remarks))
	for i := 0; i+1 < len(runes); i++ {
		if isRegionalIndicator(runes[i]) && isRegionalIndicator(runes[i+1]) {
			return string([]rune{'A' + (runes[i] - 0x1F1E6), 'A' + (runes[i+1] - 0x1F1E6)})
		}
	}
	return ""
}

func isRegionalIndicator(r rune) bool {
	return r >= 0x1F1E6 && r <= 0x1F1FF
}

// ExtractNetworkTags extracts normalized network hints ("wifi", "lte") from
// trimmed remarks and outbound tags in deterministic order.
func ExtractNetworkTags(remarks string, outboundTags []string) []string {
	var hasWiFi, hasLTE bool
	tokens := strings.FieldsFunc(strings.TrimSpace(remarks), func(r rune) bool {
		return !((r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '-')
	})
	for _, tok := range tokens {
		switch strings.ToLower(tok) {
		case "wi-fi", "wifi":
			hasWiFi = true
		case "lte":
			hasLTE = true
		}
	}
	for _, tag := range outboundTags {
		lower := strings.ToLower(strings.TrimSpace(tag))
		if strings.HasPrefix(lower, "wifi-") || strings.HasPrefix(lower, "wi-fi-") {
			hasWiFi = true
		}
		if strings.HasPrefix(lower, "lte-") {
			hasLTE = true
		}
	}

	var tags []string
	if hasWiFi {
		tags = append(tags, "wifi")
	}
	if hasLTE {
		tags = append(tags, "lte")
	}
	return tags
}

// ClassifyEntry classifies a subscription config entry as stub, pool, or single.
func ClassifyEntry(remarks string, nodes []NodeInfo, hasBalancers bool, rawOutbounds []map[string]any) ServerClass {
	lower := strings.ToLower(strings.TrimSpace(remarks))
	for _, phrase := range stubPhrases {
		if strings.Contains(lower, phrase) {
			return ClassStub
		}
	}
	for _, n := range nodes {
		if strings.TrimSpace(n.Address) == "0.0.0.0" || n.Port == 1 {
			return ClassStub
		}
	}
	for _, ob := range rawOutbounds {
		if hasNilUUIDInOutbound(ob) {
			return ClassStub
		}
	}
	if hasBalancers {
		return ClassPool
	}
	return ClassSingle
}

func hasNilUUIDInOutbound(ob map[string]any) bool {
	settings, _ := ob["settings"].(map[string]any)
	vnext, _ := settings["vnext"].([]any)
	for _, item := range vnext {
		srv, _ := item.(map[string]any)
		users, _ := srv["users"].([]any)
		for _, u := range users {
			um, _ := u.(map[string]any)
			if id, _ := um["id"].(string); strings.EqualFold(strings.TrimSpace(id), nilUUID) {
				return true
			}
		}
	}
	return false
}

// ComputeEntryID derives a deterministic, reordering-stable entryId from
// canonical node attributes, trimmed remarks, and duplicate occurrence index.
// Never uses random UUIDs, SQLite rowids, or raw list indices.
func ComputeEntryID(sourceKind string, class ServerClass, nodes []NodeInfo, trimmedRemarks string, seen map[string]int) string {
	var b strings.Builder
	b.WriteString(sourceKind)
	b.WriteByte('|')
	b.WriteString(string(class))
	b.WriteByte('|')
	for i, n := range nodes {
		if i > 0 {
			b.WriteByte(',')
		}
		fmt.Fprintf(&b, "%s|%s|%s|%s|%s|%s",
			strings.ToLower(n.Protocol), strings.ToLower(n.Address), strconv.Itoa(n.Port),
			strings.ToLower(n.Transport), strings.ToLower(n.Security), strings.ToLower(n.SNI),
		)
		if class == ClassPool {
			b.WriteByte('|')
			b.WriteString(n.Tag)
		}
	}
	b.WriteByte('|')
	b.WriteString(trimmedRemarks)

	baseKey := b.String()
	dupIdx := seen[baseKey]
	seen[baseKey] = dupIdx + 1

	sum := sha256.Sum256([]byte(fmt.Sprintf("%s|#%d", baseKey, dupIdx)))
	return "ent-" + hex.EncodeToString(sum[:12])
}
