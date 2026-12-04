package subscription

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
)

var (
	ErrEmptySubscription   = errors.New("subscription: empty response body")
	ErrInvalidSubscription = errors.New("subscription: malformed subscription payload")
	ErrNoEntries           = errors.New("subscription: no server entries found")
)

// ParseInput bundles the HTTP status, headers, and raw body of a subscription fetch.
type ParseInput struct {
	SubscriptionID        string
	StatusCode            int
	Headers               http.Header
	Body                  []byte
	FallbackServerNowUnix int64
}

// Parser parses JSON-array and base64/share-link subscriptions using libxray.Adapter.
type Parser struct {
	adapter libxray.Adapter
}

// NewParser constructs a subscription Parser backed by the given libxray.Adapter.
func NewParser(adapter libxray.Adapter) *Parser {
	if adapter == nil {
		adapter = libxray.NewNativeAdapter()
	}
	return &Parser{adapter: adapter}
}

// Parse evaluates HTTP status/x-hwid-* headers, Happ metadata, Date-based expiry,
// and decodes either a JSON-array Xray profile list or base64/vless:// share links.
func (p *Parser) Parse(_ context.Context, input ParseInput) (*ParsedSubscription, error) {
	statusCode := input.StatusCode
	if statusCode == 0 {
		statusCode = http.StatusOK
	}

	assessment := AssessHTTPResponse(statusCode, input.Headers, input.Body)
	meta, cleanedBody, metaErr := ParseHappMetadata(input.Headers, string(input.Body))
	if metaErr != nil && statusCode >= 200 && statusCode < 300 {
		return nil, fmt.Errorf("%w: %v", ErrInvalidSubscription, metaErr)
	}

	serverNow := meta.HTTPDateUnix
	if serverNow == 0 {
		serverNow = input.FallbackServerNowUnix
	}
	parsed := &ParsedSubscription{
		Metadata:          meta,
		Expiry:            ComputeExpiry(meta.Userinfo, serverNow, meta.SubExpire, meta.SubExpireButtonLink),
		DeduplicatedRules: make(map[string]RoutingRuleSet),
		HTTPAssessment:    assessment,
	}

	if statusCode == http.StatusNotFound && assessment.IsAttention {
		return parsed, nil
	}
	if statusCode < 200 || statusCode >= 300 {
		return parsed, fmt.Errorf("subscription: HTTP %d (%s)", statusCode, assessment.ReasonCode.String())
	}

	trimmed := strings.TrimSpace(cleanedBody)
	if trimmed == "" {
		if assessment.IsAttention {
			return parsed, nil
		}
		return nil, ErrEmptySubscription
	}

	var err error
	if strings.HasPrefix(trimmed, "[") || strings.HasPrefix(trimmed, "{") {
		err = p.parseJSONEntries(trimmed, input.SubscriptionID, parsed)
	} else {
		err = p.parseShareLinks(trimmed, input.Headers, input.SubscriptionID, serverNow, parsed)
	}
	if err != nil {
		if assessment.IsAttention {
			return parsed, nil
		}
		return nil, err
	}
	if len(parsed.Entries) == 0 {
		if assessment.IsAttention {
			return parsed, nil
		}
		return nil, ErrNoEntries
	}

	allStub := true
	for _, entry := range parsed.Entries {
		if entry.Class != ClassStub {
			allStub = false
			break
		}
	}
	if allStub {
		parsed.HasOnlyStubs = true
		if !parsed.HTTPAssessment.IsAttention {
			parsed.HTTPAssessment.TargetState = enginev1.ConnectionState_CONNECTION_STATE_ATTENTION
			parsed.HTTPAssessment.ReasonCode = enginev1.ReasonCode_REASON_CODE_SUB_STUB
			parsed.HTTPAssessment.IsAttention = true
		}
	}
	return parsed, nil
}

func (p *Parser) parseJSONEntries(raw string, subID string, parsed *ParsedSubscription) error {
	trimmed := strings.TrimSpace(raw)
	var rawObjects []json.RawMessage
	if strings.HasPrefix(trimmed, "[") {
		if err := json.Unmarshal([]byte(trimmed), &rawObjects); err != nil {
			return fmt.Errorf("%w: invalid json array: %v", ErrInvalidSubscription, err)
		}
	} else {
		var obj map[string]any
		if err := json.Unmarshal([]byte(trimmed), &obj); err != nil {
			return fmt.Errorf("%w: invalid json object: %v", ErrInvalidSubscription, err)
		}
		if hint := detectUnsupportedJSONObject(obj); hint != "" {
			return fmt.Errorf("%w: %s", ErrInvalidSubscription, hint)
		}
		rawObjects = []json.RawMessage{json.RawMessage(trimmed)}
	}

	seen := make(map[string]int, len(rawObjects))
	skipped := 0
	var lastErr error
	for i, item := range rawObjects {
		var cfg map[string]any
		if err := json.Unmarshal(item, &cfg); err != nil || cfg == nil {
			skipped++
			if err != nil {
				lastErr = fmt.Errorf("element %d is not a JSON object: %v", i, err)
			} else {
				lastErr = fmt.Errorf("element %d is not a JSON object", i)
			}
			log.Printf("subscription: skipping malformed json entry[%d]: %v", i, lastErr)
			continue
		}
		if hint := detectUnsupportedJSONObject(cfg); hint != "" {
			if len(rawObjects) == 1 {
				return fmt.Errorf("%w: %s", ErrInvalidSubscription, hint)
			}
			skipped++
			lastErr = fmt.Errorf("element %d: %s", i, hint)
			log.Printf("subscription: skipping unsupported json entry[%d]: %s", i, hint)
			continue
		}
		entry, ruleSet, err := buildEntryFromConfig(cfg, item, "xray_json", subID, seen)
		if err != nil {
			skipped++
			lastErr = fmt.Errorf("element %d: %v", i, err)
			log.Printf("subscription: skipping invalid json entry[%d]: %v", i, err)
			continue
		}
		if ruleSet != nil {
			parsed.DeduplicatedRules[ruleSet.Hash] = *ruleSet
		}
		parsed.Entries = append(parsed.Entries, entry)
	}
	parsed.SkippedEntries += skipped
	if len(parsed.Entries) == 0 {
		if lastErr != nil {
			return fmt.Errorf("%w: all %d json entries failed (%v)", ErrInvalidSubscription, skipped, lastErr)
		}
		return ErrNoEntries
	}
	return nil
}

func (p *Parser) parseShareLinks(raw string, headers http.Header, subID string, fallbackServerNow int64, parsed *ParsedSubscription) error {
	if hint := detectUnsupportedTextFormat(raw); hint != "" {
		return fmt.Errorf("%w: %s", ErrInvalidSubscription, hint)
	}
	decoded, err := p.adapter.DecodeSubscriptionText(raw, "")
	if err != nil {
		return fmt.Errorf("%w: decode subscription: %v", ErrInvalidSubscription, err)
	}
	innerMeta, cleanedDecoded, err := StripAndParseHashLines(decoded, headers)
	if err != nil {
		return fmt.Errorf("%w: metadata in decoded body: %v", ErrInvalidSubscription, err)
	}
	mergeDecodedHappMetadata(&parsed.Metadata, innerMeta)
	serverNow := parsed.Metadata.HTTPDateUnix
	if serverNow == 0 {
		serverNow = fallbackServerNow
	}
	parsed.Expiry = ComputeExpiry(parsed.Metadata.Userinfo, serverNow, parsed.Metadata.SubExpire, parsed.Metadata.SubExpireButtonLink)

	trimmedDecoded := strings.TrimSpace(cleanedDecoded)
	if trimmedDecoded == "" {
		return ErrNoEntries
	}
	if hint := detectUnsupportedTextFormat(trimmedDecoded); hint != "" {
		return fmt.Errorf("%w: %s", ErrInvalidSubscription, hint)
	}
	if strings.HasPrefix(trimmedDecoded, "[") || strings.HasPrefix(trimmedDecoded, "{") {
		return p.parseJSONEntries(trimmedDecoded, subID, parsed)
	}

	outbounds, skippedLines, convErr := p.convertShareLinksResilient(trimmedDecoded)
	if convErr != nil && len(outbounds) == 0 {
		return fmt.Errorf("%w: convert share links: %v", ErrInvalidSubscription, convErr)
	}

	seen := make(map[string]int, len(outbounds))
	skippedEntries := skippedLines
	var lastErr error
	for i, ob := range outbounds {
		remarks := strings.TrimSpace(strField(ob, "remarks"))
		cleanOb := make(map[string]any, len(ob))
		for k, v := range ob {
			if k != "remarks" {
				cleanOb[k] = v
			}
		}
		singleCfg := map[string]any{"outbounds": []any{cleanOb}}
		if remarks != "" {
			singleCfg["remarks"] = remarks
		}
		rawBytes, err := json.Marshal(singleCfg)
		if err != nil {
			skippedEntries++
			lastErr = fmt.Errorf("marshal single entry json[%d]: %v", i, err)
			log.Printf("subscription: skipping invalid share link entry[%d]: %v", i, lastErr)
			continue
		}
		entry, _, err := buildEntryFromConfig(singleCfg, rawBytes, "vless_uri", subID, seen)
		if err != nil {
			skippedEntries++
			lastErr = err
			log.Printf("subscription: skipping invalid share link entry[%d]: %v", i, err)
			continue
		}
		parsed.Entries = append(parsed.Entries, entry)
	}
	parsed.SkippedEntries += skippedEntries
	if len(parsed.Entries) == 0 {
		if lastErr != nil {
			return fmt.Errorf("%w: %v", ErrInvalidSubscription, lastErr)
		}
		return ErrNoEntries
	}
	return nil
}

func (p *Parser) convertShareLinksResilient(trimmedDecoded string) ([]map[string]any, int, error) {
	xrayJSON, err := p.adapter.ConvertShareLinksToXrayJson(trimmedDecoded)
	if err == nil {
		var doc struct {
			Outbounds []map[string]any `json:"outbounds"`
		}
		if uErr := json.Unmarshal([]byte(xrayJSON), &doc); uErr != nil {
			return nil, 0, fmt.Errorf("parse converted xray json: %w", uErr)
		}
		return doc.Outbounds, 0, nil
	}

	lines := strings.Split(strings.ReplaceAll(trimmedDecoded, "\r\n", "\n"), "\n")
	var outbounds []map[string]any
	skipped := 0
	var lastErr error = err
	for idx, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		singleJSON, lineErr := p.adapter.ConvertShareLinksToXrayJson(line)
		if lineErr != nil {
			skipped++
			lastErr = lineErr
			log.Printf("subscription: skipping invalid share link line %d: %v", idx+1, lineErr)
			continue
		}
		var doc struct {
			Outbounds []map[string]any `json:"outbounds"`
		}
		if uErr := json.Unmarshal([]byte(singleJSON), &doc); uErr != nil || len(doc.Outbounds) == 0 {
			skipped++
			if uErr != nil {
				lastErr = uErr
			}
			log.Printf("subscription: skipping empty/malformed share link line %d", idx+1)
			continue
		}
		outbounds = append(outbounds, doc.Outbounds...)
	}
	if len(outbounds) == 0 {
		return nil, skipped, lastErr
	}
	return outbounds, skipped, nil
}

func detectUnsupportedTextFormat(raw string) string {
	normalized := strings.ReplaceAll(strings.TrimSpace(raw), "\r\n", "\n")
	if normalized == "" {
		return ""
	}
	lower := strings.ToLower(normalized)
	if strings.HasPrefix(lower, "proxies:") ||
		strings.Contains(lower, "\nproxies:") ||
		strings.Contains(lower, "\nproxy-groups:") ||
		(strings.Contains(lower, "mixed-port:") && strings.Contains(lower, "rules:")) {
		return "unsupported Clash YAML format (expected Xray JSON or share links)"
	}
	return ""
}

func detectUnsupportedJSONObject(obj map[string]any) string {
	if obj == nil {
		return ""
	}
	if _, hasRoute := obj["route"]; hasRoute {
		if _, hasRouting := obj["routing"]; !hasRouting {
			return "unsupported Sing-box JSON format (expected Xray JSON)"
		}
	}
	if obs, ok := obj["outbounds"].([]any); ok {
		for _, item := range obs {
			ob, ok := item.(map[string]any)
			if !ok {
				continue
			}
			_, hasProto := ob["protocol"]
			_, hasType := ob["type"]
			_, hasServer := ob["server"]
			if !hasProto && hasType && hasServer {
				return "unsupported Sing-box JSON format (expected Xray JSON)"
			}
		}
	}
	return ""
}

func mergeDecodedHappMetadata(dst *HappMetadata, src HappMetadata) {
	pickStr := func(d *string, s string) {
		if *d == "" {
			*d = s
		}
	}
	pickStr(&dst.ProfileTitle, src.ProfileTitle)
	if dst.UpdateIntervalHours == 0 {
		dst.UpdateIntervalHours = src.UpdateIntervalHours
	}
	if !dst.Userinfo.Present && src.Userinfo.Present {
		dst.UserinfoRaw, dst.Userinfo = src.UserinfoRaw, src.Userinfo
	}
	if dst.AnnounceText == "" {
		dst.AnnounceText, dst.AnnounceSHA256 = src.AnnounceText, src.AnnounceSHA256
	}
	pickStr(&dst.AnnounceURL, src.AnnounceURL)
	dst.SubExpire = dst.SubExpire || src.SubExpire
	pickStr(&dst.SubExpireButtonLink, src.SubExpireButtonLink)
	dst.AlwaysHwidEnabled = dst.AlwaysHwidEnabled || src.AlwaysHwidEnabled
	if dst.ProviderAppMode == enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_ALL_VIA_VPN &&
		src.ProviderAppMode != enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_ALL_VIA_VPN {
		dst.ProviderAppMode = src.ProviderAppMode
	}
	if len(dst.ProviderAppList) == 0 && len(src.ProviderAppList) > 0 {
		dst.ProviderAppList = src.ProviderAppList
	}
	dst.AutoconnectEnabled = dst.AutoconnectEnabled || src.AutoconnectEnabled
	pickStr(&dst.AutoconnectType, src.AutoconnectType)
	dst.NoLimitXhttp = dst.NoLimitXhttp || src.NoLimitXhttp
	if dst.RoutingEnable == nil {
		dst.RoutingEnable = src.RoutingEnable
	}
	pickStr(&dst.SupportURL, src.SupportURL)
	pickStr(&dst.ProfileWebPageURL, src.ProfileWebPageURL)
	pickStr(&dst.SubscriptionUpdateURL, src.SubscriptionUpdateURL)
}

func buildEntryFromConfig(cfg map[string]any, rawItem json.RawMessage, sourceKind string, subID string, seen map[string]int) (ServerEntry, *RoutingRuleSet, error) {
	trimmedRemarks := strings.TrimSpace(strField(cfg, "remarks"))
	description := strings.TrimSpace(strField(mapField(cfg, "meta"), "serverDescription"))

	rawOutboundsAny, ok := cfg["outbounds"].([]any)
	if !ok || len(rawOutboundsAny) == 0 {
		return ServerEntry{}, nil, errors.New("missing outbounds")
	}

	rawOutbounds := make([]map[string]any, 0, len(rawOutboundsAny))
	nodes := make([]NodeInfo, 0, len(rawOutboundsAny))
	for _, item := range rawOutboundsAny {
		ob, ok := item.(map[string]any)
		if !ok {
			continue
		}
		rawOutbounds = append(rawOutbounds, ob)
		lowerProto := strings.ToLower(strings.TrimSpace(strField(ob, "protocol")))
		if lowerProto == "" || lowerProto == "freedom" || lowerProto == "blackhole" || lowerProto == "dns" {
			continue
		}
		nodes = append(nodes, extractNodeInfo(ob))
	}

	var balancerTags []string
	var ruleSet *RoutingRuleSet
	var routingRuleHash string
	if routingObj := mapField(cfg, "routing"); routingObj != nil {
		if balancers, ok := routingObj["balancers"].([]any); ok {
			for _, b := range balancers {
				if bm, ok := b.(map[string]any); ok {
					if tag := strField(bm, "tag"); tag != "" {
						balancerTags = append(balancerTags, tag)
					}
				}
			}
		}
		if rulesSlice, ok := routingObj["rules"].([]any); ok && len(rulesSlice) > 0 {
			if canonicalRules, err := json.Marshal(rulesSlice); err == nil {
				sum := sha256.Sum256(canonicalRules)
				routingRuleHash = hex.EncodeToString(sum[:])
				ruleSet = &RoutingRuleSet{Hash: routingRuleHash, RawJSON: canonicalRules, RuleCount: len(rulesSlice)}
			}
		}
	}

	var dnsRaw json.RawMessage
	if dnsObj, exists := cfg["dns"]; exists && dnsObj != nil {
		dnsRaw, _ = json.Marshal(dnsObj)
	}

	class := ClassifyEntry(trimmedRemarks, nodes, len(balancerTags) > 0, rawOutbounds)

	return ServerEntry{
		EntryID:         ComputeEntryID(sourceKind, class, nodes, trimmedRemarks, seen),
		SubscriptionID:  subID,
		Remarks:         trimmedRemarks,
		Description:     description,
		CountryCode:     ExtractCountryCode(trimmedRemarks),
		Class:           class,
		Nodes:           nodes,
		BalancerTags:    balancerTags,
		RoutingRuleHash: routingRuleHash,
		DNSRaw:          dnsRaw,
		RawJSON:         append(json.RawMessage(nil), rawItem...),
	}, ruleSet, nil
}

func extractNodeInfo(ob map[string]any) NodeInfo {
	node := NodeInfo{
		Tag:      strField(ob, "tag"),
		Protocol: strings.ToLower(strings.TrimSpace(strField(ob, "protocol"))),
	}
	if settings := mapField(ob, "settings"); settings != nil {
		if srv := firstMapItem(settings, "vnext"); srv != nil {
			node.Address, node.Port = strField(srv, "address"), intField(srv, "port")
			if u := firstMapItem(srv, "users"); u != nil {
				node.Flow = strField(u, "flow")
			}
		} else if srv := firstMapItem(settings, "servers"); srv != nil {
			node.Address, node.Port = strField(srv, "address"), intField(srv, "port")
		}
	}
	if ss := mapField(ob, "streamSettings"); ss != nil {
		node.Transport, node.Security = strField(ss, "network"), strField(ss, "security")
		if rs := mapField(ss, "realitySettings"); rs != nil {
			node.SNI, node.Fingerprint = strField(rs, "serverName"), strField(rs, "fingerprint")
		}
		if ts := mapField(ss, "tlsSettings"); ts != nil {
			if node.SNI == "" {
				node.SNI = strField(ts, "serverName")
			}
			if node.Fingerprint == "" {
				node.Fingerprint = strField(ts, "fingerprint")
			}
			if alpnAny, ok := ts["alpn"].([]any); ok {
				for _, item := range alpnAny {
					if s, ok := item.(string); ok && s != "" {
						node.ALPN = append(node.ALPN, s)
					}
				}
			}
		}
		if ws := mapField(ss, "wsSettings"); ws != nil {
			node.WSPath, node.WSHost = strField(ws, "path"), strField(ws, "host")
			if node.WSHost == "" {
				node.WSHost = strField(mapField(ws, "headers"), "Host")
			}
		}
		if xh := mapField(ss, "xhttpSettings"); xh != nil {
			node.XHTTPPath, node.XHTTPMode = strField(xh, "path"), strField(xh, "mode")
		}
		if gr := mapField(ss, "grpcSettings"); gr != nil {
			node.GRPCServiceName, node.GRPCMode = strField(gr, "serviceName"), strField(gr, "mode")
		}
		if fm := mapField(ss, "finalmask"); fm != nil {
			if tcp, ok := fm["tcp"].([]any); ok && len(tcp) > 0 {
				node.HasFinalmaskFragment = true
			}
		}
	}
	if node.Transport == "" {
		node.Transport = "tcp"
	}
	if node.Security == "" {
		node.Security = "none"
	}
	return node
}

func mapField(m map[string]any, key string) map[string]any {
	if m == nil {
		return nil
	}
	v, _ := m[key].(map[string]any)
	return v
}

func firstMapItem(m map[string]any, key string) map[string]any {
	arr, _ := m[key].([]any)
	if len(arr) == 0 {
		return nil
	}
	item, _ := arr[0].(map[string]any)
	return item
}

func strField(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	s, _ := m[key].(string)
	return s
}

func intField(m map[string]any, key string) int {
	switch p := m[key].(type) {
	case float64:
		return int(p)
	case int:
		return p
	default:
		return 0
	}
}
