package subscription

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

const (
	// MaxSubscriptionBytes is the 16 MiB envelope limit from libXray v26.11.9 / ADR-002.
	MaxSubscriptionBytes = 16 * 1024 * 1024
	// MaxTitleRunes is the UI/schema limit for Subscription.Title (api/engine.schema.json).
	MaxTitleRunes = 25
	zeroUUID      = "00000000-0000-0000-0000-000000000000"
)

var (
	ErrSubscriptionTooLarge      = errors.New("subscription payload exceeds 16 MiB limit")
	ErrEmptySubscription         = errors.New("subscription payload is empty")
	ErrInvalidSubscriptionFormat = errors.New("subscription payload is not valid Xray JSON or share links")
	ErrAdapterRequired           = errors.New("libxray adapter is required for encrypted or share-link subscriptions")
)

var stubRemarksPhrases = []string{
	"приложение не поддерживается",
	"обновите клиент",
	"app not supported",
	"unsupported app",
	"unsupported client",
	"update client",
	"update your client",
}

// DedupedRoutingRule holds a unique provider routing rule keyed by its canonical SHA-256 hash.
type DedupedRoutingRule struct {
	Hash    string
	RawJSON json.RawMessage
}

// ParsedEntry holds the UI ServerEntry view model alongside the generic non-destructive
// Xray config tree and ordered references to deduplicated routing rules.
type ParsedEntry struct {
	Entry      rpc.ServerEntry
	RawConfig  map[string]any
	RawJSON    json.RawMessage
	RuleHashes []string
}

func parseConfigArrayJSON(rawJSON string, subscriptionID string) ([]ParsedEntry, []DedupedRoutingRule, map[string]json.RawMessage, error) {
	trimmed := strings.TrimSpace(strings.TrimPrefix(rawJSON, "\xef\xbb\xbf"))
	if trimmed == "" {
		return nil, nil, nil, ErrEmptySubscription
	}

	var elements []json.RawMessage
	switch trimmed[0] {
	case '[':
		if err := json.Unmarshal([]byte(trimmed), &elements); err != nil {
			return nil, nil, nil, fmt.Errorf("%w: %v", ErrInvalidSubscriptionFormat, err)
		}
	case '{':
		var obj map[string]any
		if err := json.Unmarshal([]byte(trimmed), &obj); err != nil {
			return nil, nil, nil, fmt.Errorf("%w: %v", ErrInvalidSubscriptionFormat, err)
		}
		if _, hasOutbounds := obj["outbounds"]; !hasOutbounds {
			return nil, nil, nil, ErrInvalidSubscriptionFormat
		}
		expanded := splitMultiOutboundShareObject(obj, json.RawMessage(trimmed))
		elements = expanded
	default:
		return nil, nil, nil, ErrInvalidSubscriptionFormat
	}

	if len(elements) == 0 {
		return nil, nil, nil, ErrEmptySubscription
	}

	entries := make([]ParsedEntry, 0, len(elements))
	ruleIndex := make(map[string]json.RawMessage)
	dedupedRules := make([]DedupedRoutingRule, 0)

	for idx, elem := range elements {
		var cfg map[string]any
		if err := json.Unmarshal(elem, &cfg); err != nil || cfg == nil {
			return nil, nil, nil, fmt.Errorf("%w: entry %d is not a JSON object", ErrInvalidSubscriptionFormat, idx)
		}
		if _, hasOutbounds := cfg["outbounds"]; !hasOutbounds {
			return nil, nil, nil, fmt.Errorf("%w: entry %d missing outbounds", ErrInvalidSubscriptionFormat, idx)
		}

		parsed, rules, err := buildParsedEntry(idx, subscriptionID, elem, cfg)
		if err != nil {
			return nil, nil, nil, err
		}

		for _, r := range rules {
			if _, exists := ruleIndex[r.Hash]; !exists {
				ruleIndex[r.Hash] = r.RawJSON
				dedupedRules = append(dedupedRules, r)
			}
		}
		entries = append(entries, parsed)
	}

	return entries, dedupedRules, ruleIndex, nil
}

// splitMultiOutboundShareObject splits a single non-balancer object returned by
// convertShareLinksToXrayJson into one Xray config object per proxy outbound so
// base64/URI lists surface individual servers in the UI list.
func splitMultiOutboundShareObject(obj map[string]any, original json.RawMessage) []json.RawMessage {
	if hasBalancers(obj) {
		return []json.RawMessage{original}
	}
	outbounds := asSlice(obj["outbounds"])
	var proxyOutbounds []map[string]any
	var utilityOutbounds []any
	for _, rawOb := range outbounds {
		ob := asMap(rawOb)
		if ob == nil {
			continue
		}
		proto := strings.ToLower(asString(ob["protocol"]))
		if isUtilityProtocol(proto) {
			utilityOutbounds = append(utilityOutbounds, ob)
		} else {
			proxyOutbounds = append(proxyOutbounds, ob)
		}
	}
	if len(proxyOutbounds) <= 1 {
		return []json.RawMessage{original}
	}

	out := make([]json.RawMessage, 0, len(proxyOutbounds))
	for _, proxyOb := range proxyOutbounds {
		clone := make(map[string]any, len(obj)+1)
		for k, v := range obj {
			if k == "outbounds" {
				continue
			}
			clone[k] = v
		}
		if _, hasRemarks := clone["remarks"]; !hasRemarks {
			if tag := asString(proxyOb["tag"]); tag != "" {
				clone["remarks"] = tag
			}
		}
		obs := make([]any, 0, 1+len(utilityOutbounds))
		obs = append(obs, proxyOb)
		obs = append(obs, utilityOutbounds...)
		clone["outbounds"] = obs
		b, err := json.Marshal(clone)
		if err != nil {
			continue
		}
		out = append(out, json.RawMessage(b))
	}
	if len(out) == 0 {
		return []json.RawMessage{original}
	}
	return out
}

func buildParsedEntry(idx int, subscriptionID string, rawElem json.RawMessage, cfg map[string]any) (ParsedEntry, []DedupedRoutingRule, error) {
	remarks := strings.TrimSpace(asString(cfg["remarks"]))
	description := ""
	if meta := asMap(cfg["meta"]); meta != nil {
		description = strings.TrimSpace(asString(meta["serverDescription"]))
	}

	primaryOb := findPrimaryProxyOutbound(cfg)
	protocol := ""
	transport := ""
	activeNodeTag := ""
	if primaryOb != nil {
		protocol = strings.ToLower(strings.TrimSpace(asString(primaryOb["protocol"])))
		activeNodeTag = strings.TrimSpace(asString(primaryOb["tag"]))
		if stream := asMap(primaryOb["streamSettings"]); stream != nil {
			transport = strings.ToLower(strings.TrimSpace(asString(stream["network"])))
		}
	}

	if remarks == "" {
		if activeNodeTag != "" {
			remarks = activeNodeTag
		} else {
			remarks = fmt.Sprintf("Server %d", idx+1)
		}
	}

	kind, stubReason := classifyEntry(cfg, remarks)
	if kind == rpc.ServerEntryKindPool {
		if fallback := firstBalancerFallbackTag(cfg); fallback != "" {
			activeNodeTag = fallback
		}
	}

	flag, code := extractLeadingFlag(remarks)
	networkTags := extractNetworkTags(cfg)
	ruleHashes, rules, err := extractAndHashRoutingRules(cfg)
	if err != nil {
		return ParsedEntry{}, nil, err
	}

	entryID := computeEntryID(subscriptionID, idx, remarks, rawElem)
	entry := rpc.ServerEntry{
		ID:             entryID,
		SubscriptionID: subscriptionID,
		Kind:           kind,
		Remarks:        remarks,
		Description:    description,
		CountryFlag:    flag,
		CountryCode:    code,
		Protocol:       protocol,
		Transport:      transport,
		NetworkTags:    networkTags,
		ActiveNodeTag:  activeNodeTag,
		StubReason:     stubReason,
	}

	return ParsedEntry{
		Entry:      entry,
		RawConfig:  cfg,
		RawJSON:    append(json.RawMessage(nil), rawElem...),
		RuleHashes: ruleHashes,
	}, rules, nil
}

func extractAndHashRoutingRules(cfg map[string]any) ([]string, []DedupedRoutingRule, error) {
	routing := asMap(cfg["routing"])
	if routing == nil {
		return nil, nil, nil
	}
	rawRules := asSlice(routing["rules"])
	if len(rawRules) == 0 {
		return nil, nil, nil
	}

	hashes := make([]string, 0, len(rawRules))
	rules := make([]DedupedRoutingRule, 0, len(rawRules))
	for _, item := range rawRules {
		canonical, err := json.Marshal(item)
		if err != nil {
			return nil, nil, fmt.Errorf("marshal routing rule: %w", err)
		}
		sum := sha256.Sum256(canonical)
		h := hex.EncodeToString(sum[:])
		hashes = append(hashes, h)
		rules = append(rules, DedupedRoutingRule{
			Hash:    h,
			RawJSON: json.RawMessage(canonical),
		})
	}
	return hashes, rules, nil
}

func computeEntryID(subscriptionID string, idx int, remarks string, rawElem json.RawMessage) string {
	h := sha256.New()
	_, _ = fmt.Fprintf(h, "%s:%d:%s:", subscriptionID, idx, remarks)
	h.Write(rawElem)
	sum := h.Sum(nil)
	return "entry-" + hex.EncodeToString(sum[:8])
}

func extractLeadingFlag(remarks string) (flag string, countryCode string) {
	trimmed := strings.TrimLeftFunc(remarks, unicode.IsSpace)
	if trimmed == "" {
		return "", ""
	}
	r1, size1 := utf8.DecodeRuneInString(trimmed)
	if !isRegionalIndicator(r1) {
		return "", ""
	}
	r2, size2 := utf8.DecodeRuneInString(trimmed[size1:])
	if !isRegionalIndicator(r2) {
		return "", ""
	}
	c1 := byte('A' + (r1 - 0x1F1E6))
	c2 := byte('A' + (r2 - 0x1F1E6))
	return trimmed[:size1+size2], string([]byte{c1, c2})
}

func isRegionalIndicator(r rune) bool {
	return r >= 0x1F1E6 && r <= 0x1F1FF
}

func extractNetworkTags(cfg map[string]any) []string {
	seen := make(map[string]struct{})
	var tags []string
	addIfNetworkTag := func(tag string) {
		tag = strings.TrimSpace(tag)
		if tag == "" {
			return
		}
		lower := strings.ToLower(tag)
		if !strings.HasPrefix(lower, "wifi-") && !strings.HasPrefix(lower, "lte-") {
			return
		}
		if _, ok := seen[tag]; ok {
			return
		}
		seen[tag] = struct{}{}
		tags = append(tags, tag)
	}

	for _, rawOb := range asSlice(cfg["outbounds"]) {
		if ob := asMap(rawOb); ob != nil {
			addIfNetworkTag(asString(ob["tag"]))
		}
	}
	if routing := asMap(cfg["routing"]); routing != nil {
		for _, rawBal := range asSlice(routing["balancers"]) {
			if bal := asMap(rawBal); bal != nil {
				for _, sel := range asSlice(bal["selector"]) {
					addIfNetworkTag(asString(sel))
				}
			}
		}
	}
	return tags
}

func firstBalancerFallbackTag(cfg map[string]any) string {
	routing := asMap(cfg["routing"])
	if routing == nil {
		return ""
	}
	for _, rawBal := range asSlice(routing["balancers"]) {
		bal := asMap(rawBal)
		if bal == nil {
			continue
		}
		if fb := strings.TrimSpace(asString(bal["fallbackTag"])); fb != "" {
			return fb
		}
		for _, sel := range asSlice(bal["selector"]) {
			if s := strings.TrimSpace(asString(sel)); s != "" {
				return s
			}
		}
	}
	return ""
}

func findPrimaryProxyOutbound(cfg map[string]any) map[string]any {
	for _, rawOb := range asSlice(cfg["outbounds"]) {
		ob := asMap(rawOb)
		if ob == nil {
			continue
		}
		proto := strings.ToLower(strings.TrimSpace(asString(ob["protocol"])))
		if proto == "" || isUtilityProtocol(proto) {
			continue
		}
		return ob
	}
	return nil
}

func isUtilityProtocol(proto string) bool {
	switch proto {
	case "freedom", "blackhole", "dns", "loopback":
		return true
	default:
		return false
	}
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func asSlice(v any) []any {
	s, _ := v.([]any)
	return s
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

func asInt64(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		return int64(n), true
	case int64:
		return n, true
	case int:
		return int64(n), true
	case json.Number:
		parsed, err := n.Int64()
		return parsed, err == nil
	default:
		return 0, false
	}
}
