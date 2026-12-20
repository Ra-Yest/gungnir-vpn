package patcher

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"strings"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
)

const nilUUID = "00000000-0000-0000-0000-000000000000"

// ErrConfigInvalid is returned when a full patched config fails ADR-003 Rule 15
// or Rule 11 referential integrity / safety validation.
var ErrConfigInvalid = errors.New("patcher: CONFIG_INVALID")

// ValidationError carries a structured CONFIG_INVALID failure with ReasonCode.
type ValidationError struct {
	Detail string
}

func (e *ValidationError) Error() string {
	return fmt.Sprintf("%s: %s", ErrConfigInvalid.Error(), e.Detail)
}

func (e *ValidationError) Unwrap() error {
	return ErrConfigInvalid
}

// ReasonCode returns the canonical Protobuf ReasonCode for validation failures.
func (e *ValidationError) ReasonCode() enginev1.ReasonCode {
	return enginev1.ReasonCode_REASON_CODE_CONFIG_INVALID
}

func newConfigInvalid(format string, args ...any) error {
	return &ValidationError{Detail: fmt.Sprintf(format, args...)}
}

// ProbeConfig is a lightweight, cacheable Xray config containing strictly
// outbounds (including dialerProxy chains) with zero routing, dns, or policy
// sections (TDD v3.5 ADR-004).
type ProbeConfig struct {
	Hash   string         `json:"hash"`
	Config map[string]any `json:"config"`
	JSON   []byte         `json:"json"`
}

// ValidateFullConfig checks the FULL (untrimmed) patched config per ADR-003 Rule 15
// and Rule 11:
//   - Non-empty outbounds; first outbound is neither blackhole nor stub
//   - Rule 0 (API Guard) is at routing.rules[0]
//   - Every outboundTag, balancerTag, fallbackTag, balancer selector, and dialerProxy resolves
//   - tun inbound has sibling gateway & dns with every dns IP inside gateway subnet, name="utun10"
//   - No inbound binds reserved ports 10808 or 10809
//   - No xhttp/splithttp downloadSettings object is missing an address (Issue #5997 guard)
func ValidateFullConfig(cfg map[string]any) error {
	if cfg == nil {
		return newConfigInvalid("config is nil")
	}

	outboundsRaw, ok := cfg["outbounds"].([]any)
	if !ok || len(outboundsRaw) == 0 {
		return newConfigInvalid("outbounds must be a non-empty array")
	}

	outboundTags := make(map[string]struct{}, len(outboundsRaw)+1)
	if apiMap, ok := cfg["api"].(map[string]any); ok {
		if apiTag, _ := apiMap["tag"].(string); strings.TrimSpace(apiTag) != "" {
			outboundTags[apiTag] = struct{}{}
		}
	}

	outbounds := make([]map[string]any, 0, len(outboundsRaw))
	for i, item := range outboundsRaw {
		ob, ok := item.(map[string]any)
		if !ok {
			return newConfigInvalid("outbounds[%d] is not an object", i)
		}
		outbounds = append(outbounds, ob)
		if tag, _ := ob["tag"].(string); strings.TrimSpace(tag) != "" {
			outboundTags[tag] = struct{}{}
		}
	}

	// First outbound must not be blackhole or provider stub, and at least one proxy outbound must exist.
	first := outbounds[0]
	if strings.EqualFold(strVal(first, "protocol"), "blackhole") {
		return newConfigInvalid("first outbound cannot be blackhole")
	}
	if isStubOutbound(first) {
		return newConfigInvalid("first outbound is a provider stub")
	}
	hasProxy := false
	for _, ob := range outbounds {
		if isProxyOutbound(ob) {
			hasProxy = true
			break
		}
	}
	if !hasProxy {
		return newConfigInvalid("outbounds must include at least one proxy outbound")
	}

	// Validate dialerProxy / proxySettings.tag references and downloadSettings guard (Rule 11).
	for i, ob := range outbounds {
		tag := strVal(ob, "tag")
		if err := validateDownloadSettings(ob, i); err != nil {
			return err
		}
		if ps, ok := ob["proxySettings"].(map[string]any); ok {
			if pTag := strings.TrimSpace(strVal(ps, "tag")); pTag != "" {
				if pTag == tag {
					return newConfigInvalid("outbounds[%d] proxySettings.tag self-references %q", i, pTag)
				}
				if _, exists := outboundTags[pTag]; !exists {
					return newConfigInvalid("outbounds[%d] proxySettings.tag %q not found", i, pTag)
				}
			}
		}
		if ss, ok := ob["streamSettings"].(map[string]any); ok {
			if so, ok := ss["sockopt"].(map[string]any); ok {
				if dp := strings.TrimSpace(strVal(so, "dialerProxy")); dp != "" {
					if dp == tag {
						return newConfigInvalid("outbounds[%d] dialerProxy self-references %q", i, dp)
					}
					if _, exists := outboundTags[dp]; !exists {
						return newConfigInvalid("outbounds[%d] dialerProxy %q not found", i, dp)
					}
				}
			}
		}
	}

	// Validate inbounds: no 10808/10809, TUN sibling gateway/dns + subnet membership.
	if err := validateInbounds(cfg); err != nil {
		return err
	}

	// Validate routing: Rule 0 at rules[0] + all outboundTag/balancerTag/fallbackTag references.
	if err := validateRouting(cfg, outboundTags); err != nil {
		return err
	}

	return nil
}

func isStubOutbound(ob map[string]any) bool {
	settings, _ := ob["settings"].(map[string]any)
	for _, key := range []string{"vnext", "servers"} {
		list, _ := settings[key].([]any)
		for _, item := range list {
			srv, _ := item.(map[string]any)
			addr := strings.TrimSpace(strVal(srv, "address"))
			port := intVal(srv, "port")
			if addr == "0.0.0.0" || port == 1 {
				return true
			}
			users, _ := srv["users"].([]any)
			for _, u := range users {
				um, _ := u.(map[string]any)
				if strings.EqualFold(strings.TrimSpace(strVal(um, "id")), nilUUID) {
					return true
				}
			}
		}
	}
	return false
}

// validateDownloadSettings enforces ADR-003 Rule 11 (Xray Issue #5997 guard):
// any xhttpSettings/splithttpSettings downloadSettings object MUST specify a non-empty address.
func validateDownloadSettings(ob map[string]any, idx int) error {
	ss, ok := ob["streamSettings"].(map[string]any)
	if !ok {
		return nil
	}
	for _, transportKey := range []string{"xhttpSettings", "splithttpSettings"} {
		ts, ok := ss[transportKey].(map[string]any)
		if !ok {
			continue
		}
		dsRaw, exists := ts["downloadSettings"]
		if !exists || dsRaw == nil {
			continue
		}
		ds, ok := dsRaw.(map[string]any)
		if !ok {
			return newConfigInvalid("outbounds[%d].streamSettings.%s.downloadSettings must be an object", idx, transportKey)
		}
		if strings.TrimSpace(strVal(ds, "address")) == "" {
			return newConfigInvalid("outbounds[%d].streamSettings.%s.downloadSettings missing required address (Xray #5997)", idx, transportKey)
		}
	}
	return nil
}

func validateInbounds(cfg map[string]any) error {
	inbounds, ok := cfg["inbounds"].([]any)
	if !ok || len(inbounds) == 0 {
		return newConfigInvalid("inbounds must be a non-empty array")
	}

	var foundTun, foundProxy bool
	ports := make(map[int]bool)
	for i, item := range inbounds {
		inb, ok := item.(map[string]any)
		if !ok {
			return newConfigInvalid("inbounds[%d] is not an object", i)
		}
		port := intVal(inb, "port")
		if port == libxray.ReservedPortSOCKS || port == libxray.ReservedPortHTTP {
			return newConfigInvalid("inbounds[%d] uses forbidden port %d", i, port)
		}
		if port > 0 && ports[port] {
			return newConfigInvalid("duplicate inbound port %d", port)
		}
		ports[port] = true
		if inb["tag"] == "system-proxy" {
			settings, ok := inb["settings"].(map[string]any)
			if foundProxy || inb["protocol"] != "http" || inb["listen"] != "127.0.0.1" ||
				port < 1 || port > 65535 || !ok || len(settings) != 0 {
				return newConfigInvalid("invalid system proxy inbound")
			}
			foundProxy = true
		}
		if strings.EqualFold(strVal(inb, "protocol"), "tun") {
			foundTun = true
			if err := validateTunInbound(inb); err != nil {
				return err
			}
		}
	}
	if foundTun == foundProxy {
		return newConfigInvalid("expected either tun or system proxy inbound")
	}
	return nil
}

func validateTunInbound(inb map[string]any) error {
	settings, ok := inb["settings"].(map[string]any)
	if !ok {
		return newConfigInvalid("tun inbound missing settings object")
	}
	if strVal(settings, "name") != DefaultTunName {
		return newConfigInvalid("tun.settings.name must be %q, got %q", DefaultTunName, strVal(settings, "name"))
	}

	gateways := extractStringOrSlice(settings["gateway"])
	if len(gateways) == 0 {
		return newConfigInvalid("tun.settings missing sibling gateway field")
	}
	dnsList := extractStringOrSlice(settings["dns"])
	if len(dnsList) == 0 {
		return newConfigInvalid("tun.settings missing sibling dns field")
	}

	prefixes := make([]netip.Prefix, 0, len(gateways))
	for _, gw := range gateways {
		pfx, err := netip.ParsePrefix(gw)
		if err != nil {
			return newConfigInvalid("tun.settings.gateway %q is not a valid CIDR: %v", gw, err)
		}
		prefixes = append(prefixes, pfx)
	}

	for _, d := range dnsList {
		addr, err := netip.ParseAddr(d)
		if err != nil {
			return newConfigInvalid("tun.settings.dns %q is not a valid IP address: %v", d, err)
		}
		inSubnet := false
		for _, pfx := range prefixes {
			if pfx.Contains(addr) {
				inSubnet = true
				break
			}
		}
		if !inSubnet {
			return newConfigInvalid("tun.settings.dns IP %q is outside gateway subnet(s) %v", d, gateways)
		}
	}
	return nil
}

func validateRouting(cfg map[string]any, outboundTags map[string]struct{}) error {
	routing, ok := cfg["routing"].(map[string]any)
	if !ok {
		return newConfigInvalid("missing routing section")
	}

	balancerTags := make(map[string]struct{})
	if balancers, ok := routing["balancers"].([]any); ok {
		for i, item := range balancers {
			b, ok := item.(map[string]any)
			if !ok {
				return newConfigInvalid("routing.balancers[%d] is not an object", i)
			}
			bTag := strings.TrimSpace(strVal(b, "tag"))
			if bTag == "" {
				return newConfigInvalid("routing.balancers[%d] missing tag", i)
			}
			balancerTags[bTag] = struct{}{}

			if fb := strings.TrimSpace(strVal(b, "fallbackTag")); fb != "" {
				if _, exists := outboundTags[fb]; !exists {
					return newConfigInvalid("routing.balancers[%d] fallbackTag %q not found", i, fb)
				}
			}
			if selectors := extractStringOrSlice(b["selector"]); len(selectors) > 0 {
				matchedAny := false
				for _, sel := range selectors {
					for obTag := range outboundTags {
						if strings.HasPrefix(obTag, sel) {
							matchedAny = true
							break
						}
					}
					if matchedAny {
						break
					}
				}
				if !matchedAny {
					return newConfigInvalid("routing.balancers[%d] selectors %q match no outbound", i, selectors)
				}
			}
		}
	}

	rules, ok := routing["rules"].([]any)
	if !ok || len(rules) == 0 {
		return newConfigInvalid("routing.rules must be non-empty and start with Rule 0 API Guard")
	}

	// Verify Rule 0 (API Guard) sits strictly at routing.rules[0].
	firstRule, ok := rules[0].(map[string]any)
	if !ok || !isAPIGuardRule(firstRule) {
		return newConfigInvalid("routing.rules[0] must be Rule 0 API Guard (inboundTag: [\"api\"], outboundTag: \"api\")")
	}

	for i, item := range rules {
		r, ok := item.(map[string]any)
		if !ok {
			return newConfigInvalid("routing.rules[%d] is not an object", i)
		}
		if obTag := strings.TrimSpace(strVal(r, "outboundTag")); obTag != "" {
			if _, exists := outboundTags[obTag]; !exists {
				return newConfigInvalid("routing.rules[%d] outboundTag %q not found", i, obTag)
			}
		}
		if bTag := strings.TrimSpace(strVal(r, "balancerTag")); bTag != "" {
			if _, exists := balancerTags[bTag]; !exists {
				return newConfigInvalid("routing.rules[%d] balancerTag %q not found", i, bTag)
			}
		}
	}

	return nil
}

// BuildTrimmedTestConfig builds a trimmed copy of a full patched config for
// `libxray.TestXray` (ADR-003 Rule 12):
//   - Removes `tun` inbound(s)
//   - Removes `api` and `metrics` top-level sections
//   - Removes routing rules referencing `api` or `tun` (Rule 0 and TUN port-53 rule)
func BuildTrimmedTestConfig(fullCfg map[string]any) (map[string]any, error) {
	if fullCfg == nil {
		return nil, newConfigInvalid("cannot build trimmed test config from nil config")
	}
	trimmed := cloneMap(fullCfg)

	delete(trimmed, "api")
	delete(trimmed, "metrics")

	if inbounds, ok := trimmed["inbounds"].([]any); ok {
		kept := make([]any, 0, len(inbounds))
		for _, item := range inbounds {
			inb, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if strings.EqualFold(strVal(inb, "protocol"), "tun") ||
				strings.EqualFold(strVal(inb, "tag"), "tun") {
				continue
			}
			kept = append(kept, inb)
		}
		trimmed["inbounds"] = kept
	}

	if routing, ok := trimmed["routing"].(map[string]any); ok {
		if rules, ok := routing["rules"].([]any); ok {
			keptRules := make([]any, 0, len(rules))
			for _, item := range rules {
				r, ok := item.(map[string]any)
				if !ok {
					continue
				}
				if ruleReferencesAPIOrTun(r) {
					continue
				}
				keptRules = append(keptRules, r)
			}
			routing["rules"] = keptRules
		}
	}

	return trimmed, nil
}

func ruleReferencesAPIOrTun(r map[string]any) bool {
	if strings.EqualFold(strVal(r, "outboundTag"), "api") {
		return true
	}
	for _, tag := range extractStringOrSlice(r["inboundTag"]) {
		if strings.EqualFold(tag, "api") || strings.EqualFold(tag, "tun") {
			return true
		}
	}
	return false
}

// BuildProbeConfig creates a minimal, cacheable probeConfig for `libxray.PingBatch`
// (TDD v3.5 ADR-004). It contains strictly `outbounds` (including any transitive
// `dialerProxy` / `proxySettings.tag` dependencies) and ZERO `routing`, `dns`,
// `policy`, `inbounds`, `api`, `metrics`, or `stats` sections.
//
// If targetOutboundTag is non-empty, only that outbound and its dialerProxy chain
// are included (preserving original relative order). Otherwise, all proxy outbounds
// and their dialerProxy dependencies are included in original order.
func BuildProbeConfig(rawConfig []byte, targetOutboundTag string) (*ProbeConfig, error) {
	var cfg map[string]any
	if err := json.Unmarshal(rawConfig, &cfg); err != nil {
		return nil, newConfigInvalid("parse raw config for probeConfig: %v", err)
	}
	return buildProbeConfigFromMap(cfg, targetOutboundTag)
}

func buildProbeConfigFromMap(cfg map[string]any, targetOutboundTag string) (*ProbeConfig, error) {
	rawOutbounds, ok := cfg["outbounds"].([]any)
	if !ok || len(rawOutbounds) == 0 {
		return nil, newConfigInvalid("probeConfig requires non-empty outbounds")
	}

	byTag := make(map[string]map[string]any, len(rawOutbounds))
	ordered := make([]map[string]any, 0, len(rawOutbounds))
	for i, item := range rawOutbounds {
		ob, ok := item.(map[string]any)
		if !ok {
			return nil, newConfigInvalid("outbounds[%d] is not an object", i)
		}
		if err := validateDownloadSettings(ob, i); err != nil {
			return nil, err
		}
		clonedOb := cloneMap(ob)
		ordered = append(ordered, clonedOb)
		if tag := strings.TrimSpace(strVal(clonedOb, "tag")); tag != "" {
			byTag[tag] = clonedOb
		}
	}

	selectedTags := make(map[string]bool)
	selectedIndexes := make(map[int]bool)

	var collectChain func(ob map[string]any) error
	collectChain = func(ob map[string]any) error {
		tag := strings.TrimSpace(strVal(ob, "tag"))
		if tag != "" {
			if selectedTags[tag] {
				return nil
			}
			selectedTags[tag] = true
		}
		for _, dep := range outboundDependencies(ob) {
			depOb, exists := byTag[dep]
			if !exists {
				return newConfigInvalid("probeConfig dialerProxy/proxySettings dependency %q not found", dep)
			}
			if err := collectChain(depOb); err != nil {
				return err
			}
		}
		return nil
	}

	target := strings.TrimSpace(targetOutboundTag)
	probeOutbounds := make([]any, 0, len(ordered))
	if target != "" {
		ob, exists := byTag[target]
		if !exists {
			return nil, newConfigInvalid("probeConfig target outbound %q not found", target)
		}
		if err := collectChain(ob); err != nil {
			return nil, err
		}
		// Place the requested target outbound at outbounds[0] because probeConfig has
		// no routing rules and Xray-core routes probe traffic to outbounds[0].
		// Transitive dialerProxy/proxySettings.tag dependencies follow in original order.
		probeOutbounds = append(probeOutbounds, ob)
		for _, cand := range ordered {
			tag := strings.TrimSpace(strVal(cand, "tag"))
			if tag != "" && tag != target && selectedTags[tag] {
				probeOutbounds = append(probeOutbounds, cand)
			}
		}
	} else {
		for i, ob := range ordered {
			if isProxyOutbound(ob) {
				selectedIndexes[i] = true
				if err := collectChain(ob); err != nil {
					return nil, err
				}
			}
		}
		for i, ob := range ordered {
			tag := strings.TrimSpace(strVal(ob, "tag"))
			if selectedIndexes[i] || (tag != "" && selectedTags[tag]) {
				probeOutbounds = append(probeOutbounds, ob)
			}
		}
	}
	if len(probeOutbounds) == 0 {
		return nil, newConfigInvalid("probeConfig has no proxy outbounds")
	}

	firstOb, _ := probeOutbounds[0].(map[string]any)
	if isStubOutbound(firstOb) || strings.EqualFold(strVal(firstOb, "protocol"), "blackhole") {
		return nil, newConfigInvalid("probeConfig first outbound is stub or blackhole")
	}

	probeMap := map[string]any{
		"outbounds": probeOutbounds,
	}
	encoded, err := json.Marshal(probeMap)
	if err != nil {
		return nil, fmt.Errorf("patcher: marshal probeConfig: %w", err)
	}
	sum := sha256.Sum256(encoded)
	return &ProbeConfig{
		Hash:   hex.EncodeToString(sum[:]),
		Config: probeMap,
		JSON:   encoded,
	}, nil
}

func outboundDependencies(ob map[string]any) []string {
	var deps []string
	if ss, ok := ob["streamSettings"].(map[string]any); ok {
		if so, ok := ss["sockopt"].(map[string]any); ok {
			if dp := strings.TrimSpace(strVal(so, "dialerProxy")); dp != "" {
				deps = append(deps, dp)
			}
		}
	}
	if ps, ok := ob["proxySettings"].(map[string]any); ok {
		if pTag := strings.TrimSpace(strVal(ps, "tag")); pTag != "" {
			deps = append(deps, pTag)
		}
	}
	return deps
}
