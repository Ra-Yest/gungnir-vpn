package patcher

import (
	"fmt"
	"strings"
	"unicode"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

// DefaultRUServicesDomains mirrors testdata/presets/ru-domains.txt for direct routing
// when RUServicesDirect is enabled without an explicit domain override list.
var DefaultRUServicesDomains = []string{
	"gosuslugi.ru",
	"nalog.gov.ru",
	"sberbank.ru",
	"tbank.ru",
	"vtb.ru",
	"alfabank.ru",
	"mos.ru",
	"rzd.ru",
	"pochta.ru",
	"wildberries.ru",
	"ozon.ru",
	"yandex.ru",
	"kinopoisk.ru",
	"vk.com",
	"mail.ru",
}

var allowLANPrivateCIDRs = []string{
	"127.0.0.0/8",
	"10.0.0.0/8",
	"172.16.0.0/12",
	"192.168.0.0/16",
	"169.254.0.0/16",
	"::1/128",
	"fc00::/7",
	"fe80::/10",
}

var hybridZapretDomains = []string{
	"youtube.com",
	"youtu.be",
	"ytimg.com",
	"googlevideo.com",
	"yt3.ggpht.com",
	"discord.com",
	"discord.gg",
	"discordapp.com",
	"discordapp.net",
	"discord.media",
}

type modeSpecKey struct {
	Platform Platform
	Mode     rpc.OperationMode
}

type modeRuleTarget string

const (
	modeTargetDirect modeRuleTarget = "direct"
	modeTargetProxy  modeRuleTarget = "proxy"
)

type modeRuleTemplate struct {
	Domains              []string
	IncludeZapretDomains bool
	Target               modeRuleTarget
}

type modeMatrixSpec struct {
	SupportsXray          bool
	RouteDirectViaAntiDPI bool
	Rules                 []modeRuleTemplate
}

// modeRuleMatrix defines Rule 9 routing behavior declaratively by (platform, mode).
var modeRuleMatrix = map[modeSpecKey]modeMatrixSpec{
	{Platform: PlatformWindows, Mode: rpc.OperationModeVPN}: {
		SupportsXray: true,
	},
	{Platform: PlatformAndroid, Mode: rpc.OperationModeVPN}: {
		SupportsXray:          true,
		RouteDirectViaAntiDPI: true,
	},
	{Platform: PlatformWindows, Mode: rpc.OperationModeHybrid}: {
		SupportsXray: true,
		Rules: []modeRuleTemplate{
			{
				Domains:              hybridZapretDomains,
				IncludeZapretDomains: true,
				Target:               modeTargetDirect,
			},
		},
	},
	{Platform: PlatformAndroid, Mode: rpc.OperationModeHybrid}: {
		SupportsXray:          true,
		RouteDirectViaAntiDPI: true,
	},
	{Platform: PlatformWindows, Mode: rpc.OperationModeZapret}: {
		SupportsXray: false,
	},
	{Platform: PlatformAndroid, Mode: rpc.OperationModeZapret}: {
		SupportsXray: false,
	},
}

type resolvedTags struct {
	apiTag           string
	tunInbound       string
	sysProxyInbound  string
	directTag        string
	blockTag         string
	dnsTag           string
	directAntiDPITag string
}

type proxyTarget struct {
	field string // "outboundTag" or "balancerTag"
	tag   string
}

func resolveRoutingTags(tags UtilityTags) resolvedTags {
	apiTag := strings.TrimSpace(tags.APITag)
	if apiTag == "" {
		apiTag = APITag
	}
	tunIn := strings.TrimSpace(tags.TunInbound)
	if tunIn == "" {
		tunIn = TunInboundTag
	}
	sysIn := strings.TrimSpace(tags.SystemProxyInbound)
	if sysIn == "" {
		sysIn = SystemProxyInboundTag
	}
	direct := strings.TrimSpace(tags.Direct)
	if direct == "" {
		direct = DefaultDirectTag
	}
	block := strings.TrimSpace(tags.Block)
	if block == "" {
		block = DefaultBlockTag
	}
	dns := strings.TrimSpace(tags.DNS)
	if dns == "" {
		dns = DefaultDNSTag
	}
	return resolvedTags{
		apiTag:           apiTag,
		tunInbound:       tunIn,
		sysProxyInbound:  sysIn,
		directTag:        direct,
		blockTag:         block,
		dnsTag:           dns,
		directAntiDPITag: strings.TrimSpace(tags.DirectAntiDPI),
	}
}

func effectiveMode(opts Options) (rpc.OperationMode, error) {
	mode := opts.Mode
	if mode == "" {
		mode = opts.Settings.Mode
	}
	if mode == "" {
		return rpc.OperationModeVPN, nil
	}
	if !mode.IsValid() {
		return "", NewConfigInvalidError(fmt.Sprintf("unsupported operation mode %q", mode), nil)
	}
	return mode, nil
}

func validateXrayMode(platform Platform, mode rpc.OperationMode) (modeMatrixSpec, error) {
	spec, ok := modeRuleMatrix[modeSpecKey{Platform: platform, Mode: mode}]
	if !ok || !spec.SupportsXray {
		return modeMatrixSpec{}, NewConfigInvalidError(fmt.Sprintf("mode %q on platform %q does not support Xray routing", mode, platform), nil)
	}
	return spec, nil
}

// ApplyRouting builds routing.rules in-place according to Rules 0, 9, 10, 14, and 16:
//   - Rule 0 API Guard at routing.rules[0] (initializing routing if absent/nil)
//   - Rule 10 TUN port-53 DNS redirect (when !SystemProxyOnly)
//   - Rule 14 user rules (DomainRules, RUServicesDirect, AllowLAN, IPv6Policy, Windows PerApp)
//   - Rule 9 declarative mode rules (including Android DirectAntiDPI)
//   - Provider rules (when UseProviderRules is true; omitted when false)
//   - Canonical idempotent deduplication without non-Xray JSON keys
func ApplyRouting(cfg map[string]any, opts Options, tags UtilityTags) error {
	if cfg == nil {
		return NewConfigInvalidError("config object cannot be nil", nil)
	}

	platform, err := opts.effectivePlatform()
	if err != nil {
		return err
	}
	mode, err := effectiveMode(opts)
	if err != nil {
		return err
	}

	spec, err := validateXrayMode(platform, mode)
	if err != nil {
		return err
	}

	rt := resolveRoutingTags(tags)
	routing, rawExistingRules, err := initRoutingSection(cfg)
	if err != nil {
		return err
	}

	effectiveDirect := rt.directTag
	if spec.RouteDirectViaAntiDPI && opts.Settings.DirectAntiDPI {
		if rt.directAntiDPITag == "" {
			rt.directAntiDPITag = DefaultDirectAntiDPITag
		}
		effectiveDirect = rt.directAntiDPITag
	}

	// Validate PerAppList regardless of platform/mode so unsafe entries are always rejected.
	cleanPerApp, err := validatePerAppList(opts.Settings.PerAppList)
	if err != nil {
		return err
	}
	if opts.Settings.PerAppMode != "" && !opts.Settings.PerAppMode.IsValid() {
		return NewConfigInvalidError(fmt.Sprintf("invalid perAppMode %q", opts.Settings.PerAppMode), nil)
	}
	if opts.Settings.IPv6Policy != "" && !opts.Settings.IPv6Policy.IsValid() {
		return NewConfigInvalidError(fmt.Sprintf("invalid ipv6Policy %q", opts.Settings.IPv6Policy), nil)
	}

	managedRules := make([]map[string]any, 0, 12)

	// Rule 0: API Guard (Xray #5573) strictly at index 0.
	managedRules = append(managedRules, map[string]any{
		"type":        "field",
		"inboundTag":  []any{rt.apiTag},
		"outboundTag": rt.apiTag,
	})

	// Rule 10: TUN port-53 DNS redirect.
	if !opts.Settings.SystemProxyOnly {
		managedRules = append(managedRules, map[string]any{
			"type":        "field",
			"inboundTag":  []any{rt.tunInbound},
			"port":        "53",
			"outboundTag": rt.dnsTag,
		})
	}

	// Rule 14: User domain rules.
	userDomainRules, err := buildUserDomainRules(cfg, opts.Settings.DomainRules, effectiveDirect, rt.blockTag)
	if err != nil {
		return err
	}
	managedRules = append(managedRules, userDomainRules...)

	// Rule 14: RUServicesDirect preset domains.
	if opts.Settings.RUServicesDirect {
		ruDomains := opts.RUServicesDomains
		if len(ruDomains) == 0 {
			ruDomains = DefaultRUServicesDomains
		}
		normalizedRU, err := normalizeDomainList(ruDomains)
		if err != nil {
			return err
		}
		if len(normalizedRU) > 0 {
			managedRules = append(managedRules, map[string]any{
				"type":        "field",
				"domain":      normalizedRU,
				"outboundTag": effectiveDirect,
			})
		}
	}

	// Rule 14: AllowLAN private CIDRs.
	if opts.Settings.AllowLAN {
		managedRules = append(managedRules, map[string]any{
			"type":        "field",
			"ip":          stringsToAnySlice(allowLANPrivateCIDRs),
			"outboundTag": rt.directTag,
		})
	}

	// Rule 14: IPv6Policy block rule (default "block" when unset).
	ipv6Policy := opts.Settings.IPv6Policy
	if ipv6Policy == "" {
		ipv6Policy = rpc.Ipv6PolicyBlock
	}
	if ipv6Policy == rpc.Ipv6PolicyBlock {
		managedRules = append(managedRules, map[string]any{
			"type":        "field",
			"ip":          []any{"::/0"},
			"outboundTag": rt.blockTag,
		})
	}

	// Rule 14: Windows process rules strictly scoped to user-traffic inboundTag(s).
	if platform == PlatformWindows {
		perAppRules, err := buildWindowsPerAppRules(cfg, opts, rt, cleanPerApp)
		if err != nil {
			return err
		}
		managedRules = append(managedRules, perAppRules...)
	}

	// Rule 9: Declarative mode rules from modeRuleMatrix.
	modeRules, err := buildMatrixModeRules(cfg, opts, spec, effectiveDirect)
	if err != nil {
		return err
	}
	managedRules = append(managedRules, modeRules...)

	// Build final rule list with canonical idempotent deduplication.
	finalRules := make([]any, 0, len(managedRules)+len(rawExistingRules))
	seenManaged := make(map[string]struct{}, len(managedRules))

	for _, r := range managedRules {
		key, err := canonicalRuleKey(r)
		if err != nil {
			return err
		}
		if _, dup := seenManaged[key]; dup {
			continue
		}
		seenManaged[key] = struct{}{}
		finalRules = append(finalRules, r)
	}

	if opts.Settings.UseProviderRules {
		for _, item := range rawExistingRules {
			rule := asMap(item)
			if isManagedRoutingRule(rule, rt, seenManaged) {
				continue
			}
			cloned := DeepCloneMap(rule)
			if spec.RouteDirectViaAntiDPI && opts.Settings.DirectAntiDPI && shouldRewriteProviderRuleDirect(cloned, rt.directTag) {
				cloned["outboundTag"] = effectiveDirect
			}
			key, err := canonicalRuleKey(cloned)
			if err != nil {
				return err
			}
			if _, dup := seenManaged[key]; dup {
				continue
			}
			seenManaged[key] = struct{}{}
			finalRules = append(finalRules, cloned)
		}
	}

	routing["rules"] = finalRules
	return nil
}

func initRoutingSection(cfg map[string]any) (map[string]any, []any, error) {
	rawRouting, exists := cfg["routing"]
	var routing map[string]any
	if !exists || rawRouting == nil {
		routing = map[string]any{
			"domainStrategy": "AsIs",
			"rules":          []any{},
		}
		cfg["routing"] = routing
		return routing, nil, nil
	}

	routing = asMap(rawRouting)
	if routing == nil {
		return nil, nil, NewConfigInvalidError("routing must be an object", nil)
	}
	if strings.TrimSpace(asString(routing["domainStrategy"])) == "" {
		routing["domainStrategy"] = "AsIs"
	}

	rawRules, hasRules := routing["rules"]
	if !hasRules || rawRules == nil {
		routing["rules"] = []any{}
		return routing, nil, nil
	}
	rules := asSlice(rawRules)
	if rules == nil {
		return nil, nil, NewConfigInvalidError("routing.rules must be an array", nil)
	}
	for i, item := range rules {
		if asMap(item) == nil {
			return nil, nil, NewConfigInvalidError(fmt.Sprintf("routing.rules[%d] must be an object", i), nil)
		}
	}
	return routing, rules, nil
}

func resolveActiveProxyTarget(cfg map[string]any) (proxyTarget, error) {
	if routing := asMap(cfg["routing"]); routing != nil {
		for _, rawBal := range asSlice(routing["balancers"]) {
			bal := asMap(rawBal)
			if bal == nil {
				continue
			}
			if tag := strings.TrimSpace(asString(bal["tag"])); tag != "" {
				return proxyTarget{field: "balancerTag", tag: tag}, nil
			}
		}
	}
	for _, rawOb := range asSlice(cfg["outbounds"]) {
		ob := asMap(rawOb)
		if ob == nil || !isProxyOutbound(ob) {
			continue
		}
		if tag := strings.TrimSpace(asString(ob["tag"])); tag != "" {
			return proxyTarget{field: "outboundTag", tag: tag}, nil
		}
	}
	return proxyTarget{}, NewConfigInvalidError("no active proxy outbound or balancer available for routing rule", nil)
}

func buildUserDomainRules(cfg map[string]any, rules []rpc.DomainRule, directTag, blockTag string) ([]map[string]any, error) {
	if len(rules) == 0 {
		return nil, nil
	}
	out := make([]map[string]any, 0, len(rules))
	var cachedProxy *proxyTarget

	for i, dr := range rules {
		normPattern, err := normalizeXrayDomainPattern(dr.Pattern)
		if err != nil {
			return nil, NewConfigInvalidError(fmt.Sprintf("domainRules[%d]: %v", i, err), err)
		}
		if !dr.Action.IsValid() {
			return nil, NewConfigInvalidError(fmt.Sprintf("domainRules[%d]: invalid action %q", i, dr.Action), nil)
		}

		rule := map[string]any{
			"type":   "field",
			"domain": []any{normPattern},
		}
		switch dr.Action {
		case rpc.DomainRuleActionDirect:
			rule["outboundTag"] = directTag
		case rpc.DomainRuleActionBlock:
			rule["outboundTag"] = blockTag
		case rpc.DomainRuleActionProxy:
			if cachedProxy == nil {
				target, err := resolveActiveProxyTarget(cfg)
				if err != nil {
					return nil, err
				}
				cachedProxy = &target
			}
			rule[cachedProxy.field] = cachedProxy.tag
		}
		out = append(out, rule)
	}
	return out, nil
}

func buildWindowsPerAppRules(cfg map[string]any, opts Options, rt resolvedTags, cleanProcesses []string) ([]map[string]any, error) {
	mode := opts.Settings.PerAppMode
	if mode == "" || mode == rpc.PerAppProxyModeOff {
		return nil, nil
	}

	userInbound := rt.tunInbound
	if opts.Settings.SystemProxyOnly {
		userInbound = rt.sysProxyInbound
	}

	out := make([]map[string]any, 0, 2)
	switch mode {
	case rpc.PerAppProxyModeBypass:
		if len(cleanProcesses) > 0 {
			out = append(out, map[string]any{
				"type":        "field",
				"inboundTag":  []any{userInbound},
				"process":     stringsToAnySlice(cleanProcesses),
				"outboundTag": rt.directTag,
			})
		}
	case rpc.PerAppProxyModeOn:
		if len(cleanProcesses) > 0 {
			target, err := resolveActiveProxyTarget(cfg)
			if err != nil {
				return nil, err
			}
			rule := map[string]any{
				"type":       "field",
				"inboundTag": []any{userInbound},
				"process":    stringsToAnySlice(cleanProcesses),
			}
			rule[target.field] = target.tag
			out = append(out, rule)
		}
		// perAppCatchAll strictly scoped to user-traffic inbound so probe-in is never routed direct.
		out = append(out, map[string]any{
			"type":        "field",
			"inboundTag":  []any{userInbound},
			"outboundTag": rt.directTag,
		})
	}
	return out, nil
}

func buildMatrixModeRules(cfg map[string]any, opts Options, spec modeMatrixSpec, directTag string) ([]map[string]any, error) {
	if len(spec.Rules) == 0 {
		return nil, nil
	}
	out := make([]map[string]any, 0, len(spec.Rules))
	for _, tmpl := range spec.Rules {
		combined := make([]string, 0, len(tmpl.Domains)+len(opts.Settings.ZapretUserDomains))
		combined = append(combined, tmpl.Domains...)
		if tmpl.IncludeZapretDomains {
			combined = append(combined, opts.Settings.ZapretUserDomains...)
		}
		normalized, err := normalizeDomainList(combined)
		if err != nil {
			return nil, err
		}
		if len(normalized) == 0 {
			continue
		}
		rule := map[string]any{
			"type":   "field",
			"domain": normalized,
		}
		switch tmpl.Target {
		case modeTargetDirect:
			rule["outboundTag"] = directTag
		case modeTargetProxy:
			target, err := resolveActiveProxyTarget(cfg)
			if err != nil {
				return nil, err
			}
			rule[target.field] = target.tag
		}
		out = append(out, rule)
	}
	return out, nil
}

func validatePerAppList(entries []string) ([]string, error) {
	if len(entries) == 0 {
		return nil, nil
	}
	cleaned := make([]string, 0, len(entries))
	seen := make(map[string]struct{}, len(entries))
	for i, raw := range entries {
		norm, err := validatePerAppEntry(raw)
		if err != nil {
			return nil, NewConfigInvalidError(fmt.Sprintf("perAppList[%d]: %v", i, err), err)
		}
		if _, dup := seen[norm]; dup {
			continue
		}
		seen[norm] = struct{}{}
		cleaned = append(cleaned, norm)
	}
	return cleaned, nil
}

func validatePerAppEntry(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("entry cannot be empty")
	}
	if strings.Contains(trimmed, "..") {
		return "", fmt.Errorf("path traversal '..' is not allowed")
	}
	if strings.HasPrefix(trimmed, `\\`) || strings.HasPrefix(trimmed, "//") {
		return "", fmt.Errorf("UNC network paths are not allowed")
	}
	if strings.HasPrefix(trimmed, "-") {
		return "", fmt.Errorf("leading '-' is not allowed")
	}

	for idx, r := range trimmed {
		if r < 0x20 || r == 0x7f {
			return "", fmt.Errorf("control character not allowed")
		}
		if r == ':' {
			// Permit ':' only as a Windows drive-letter prefix (e.g. C:\ or C:/).
			if idx != 1 || len(trimmed) < 3 || !isASCIILetter(trimmed[0]) || (trimmed[2] != '\\' && trimmed[2] != '/') {
				return "", fmt.Errorf("unsafe ':' character in process path")
			}
			continue
		}
		if !isSafePerAppRune(r) {
			return "", fmt.Errorf("unsafe character %q in perAppList entry", r)
		}
	}
	return trimmed, nil
}

func isASCIILetter(b byte) bool {
	return (b >= 'A' && b <= 'Z') || (b >= 'a' && b <= 'z')
}

func isSafePerAppRune(r rune) bool {
	if unicode.IsLetter(r) || unicode.IsDigit(r) {
		return true
	}
	switch r {
	case '.', '_', '-', '/', '\\', ' ', '(', ')', '+':
		return true
	default:
		return false
	}
}

func normalizeDomainList(domains []string) ([]any, error) {
	if len(domains) == 0 {
		return nil, nil
	}
	out := make([]any, 0, len(domains))
	seen := make(map[string]struct{}, len(domains))
	for i, d := range domains {
		norm, err := normalizeXrayDomainPattern(d)
		if err != nil {
			return nil, NewConfigInvalidError(fmt.Sprintf("domain[%d]: %v", i, err), err)
		}
		if _, dup := seen[norm]; dup {
			continue
		}
		seen[norm] = struct{}{}
		out = append(out, norm)
	}
	return out, nil
}

func normalizeXrayDomainPattern(raw string) (string, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return "", fmt.Errorf("domain pattern cannot be empty")
	}
	for _, r := range trimmed {
		if r < 0x20 || r == 0x7f {
			return "", fmt.Errorf("domain pattern contains control characters")
		}
	}

	for _, prefix := range []string{"domain:", "full:", "regexp:", "geosite:", "ext:"} {
		if len(trimmed) >= len(prefix) && strings.EqualFold(trimmed[:len(prefix)], prefix) {
			rest := trimmed[len(prefix):]
			if strings.TrimSpace(rest) == "" {
				return "", fmt.Errorf("domain pattern after %q cannot be empty", prefix)
			}
			if prefix != "regexp:" && strings.IndexFunc(rest, unicode.IsSpace) >= 0 {
				return "", fmt.Errorf("domain pattern cannot contain whitespace")
			}
			return prefix + rest, nil
		}
	}
	if strings.IndexFunc(trimmed, unicode.IsSpace) >= 0 {
		return "", fmt.Errorf("domain pattern cannot contain whitespace")
	}
	return "domain:" + trimmed, nil
}

func stringsToAnySlice(items []string) []any {
	if items == nil {
		return nil
	}
	out := make([]any, len(items))
	for i, s := range items {
		out[i] = s
	}
	return out
}

func canonicalRuleKey(rule map[string]any) (string, error) {
	b, err := CanonicalJSON(rule)
	if err != nil {
		return "", NewConfigInvalidError("canonicalize routing rule", err)
	}
	return string(b), nil
}

func isManagedRoutingRule(rule map[string]any, rt resolvedTags, seenManaged map[string]struct{}) bool {
	if rule == nil {
		return false
	}
	if isAPIRoutingRule(rule) || matchesTagInRule(rule, rt.apiTag) {
		return true
	}
	if key, err := canonicalRuleKey(rule); err == nil {
		if _, exists := seenManaged[key]; exists {
			return true
		}
	}
	if isManagedTunDNSRule(rule, rt) {
		return true
	}
	if isManagedUserInboundRule(rule, rt) {
		return true
	}
	if isManagedAllowLANRule(rule, rt) {
		return true
	}
	if isManagedIPv6BlockRule(rule, rt) {
		return true
	}
	return false
}

func matchesTagInRule(rule map[string]any, apiTag string) bool {
	if strings.EqualFold(strings.TrimSpace(asString(rule["outboundTag"])), apiTag) {
		return true
	}
	for _, rawTag := range asSlice(rule["inboundTag"]) {
		if strings.EqualFold(strings.TrimSpace(asString(rawTag)), apiTag) {
			return true
		}
	}
	return false
}

func isManagedTunDNSRule(rule map[string]any, rt resolvedTags) bool {
	if !hasExactKeys(rule, "type", "inboundTag", "port", "outboundTag") {
		return false
	}
	if !isSingleStringSlice(asSlice(rule["inboundTag"]), rt.tunInbound, TunInboundTag) {
		return false
	}
	portStr := strings.TrimSpace(asString(rule["port"]))
	if portStr != "53" && rule["port"] != 53 && rule["port"] != float64(53) && rule["port"] != int64(53) {
		return false
	}
	outTag := strings.TrimSpace(asString(rule["outboundTag"]))
	return outTag == rt.dnsTag || outTag == DefaultDNSTag
}

func isManagedUserInboundRule(rule map[string]any, rt resolvedTags) bool {
	inTags := asSlice(rule["inboundTag"])
	if !isSingleStringSlice(inTags, rt.tunInbound, rt.sysProxyInbound, TunInboundTag, SystemProxyInboundTag) {
		return false
	}
	// Either a Gungnir-managed Windows process rule or perAppCatchAll scoped to user inbound.
	if len(asSlice(rule["process"])) > 0 {
		return true
	}
	if hasExactKeys(rule, "type", "inboundTag", "outboundTag") && isDirectOutboundCandidate(asString(rule["outboundTag"]), rt) {
		return true
	}
	return false
}

func isManagedAllowLANRule(rule map[string]any, rt resolvedTags) bool {
	if !hasExactKeys(rule, "type", "ip", "outboundTag") {
		return false
	}
	if !isDirectOutboundCandidate(asString(rule["outboundTag"]), rt) {
		return false
	}
	ips := asSlice(rule["ip"])
	if len(ips) != len(allowLANPrivateCIDRs) {
		return false
	}
	for i, want := range allowLANPrivateCIDRs {
		if asString(ips[i]) != want {
			return false
		}
	}
	return true
}

func isManagedIPv6BlockRule(rule map[string]any, rt resolvedTags) bool {
	if !hasExactKeys(rule, "type", "ip", "outboundTag") {
		return false
	}
	outTag := strings.TrimSpace(asString(rule["outboundTag"]))
	if outTag != rt.blockTag && outTag != DefaultBlockTag {
		return false
	}
	return isSingleStringSlice(asSlice(rule["ip"]), "::/0")
}

func isDirectOutboundCandidate(tag string, rt resolvedTags) bool {
	t := strings.TrimSpace(tag)
	return t == rt.directTag || t == DefaultDirectTag
}

func shouldRewriteProviderRuleDirect(rule map[string]any, directTag string) bool {
	if strings.TrimSpace(asString(rule["outboundTag"])) != directTag {
		return false
	}
	// Keep purely LAN/private IP rules on plain direct without fragment finalmask.
	if ips := asSlice(rule["ip"]); len(ips) > 0 && len(asSlice(rule["domain"])) == 0 {
		return false
	}
	return true
}

func hasExactKeys(m map[string]any, allowed ...string) bool {
	if len(m) != len(allowed) {
		return false
	}
	for _, k := range allowed {
		if _, ok := m[k]; !ok {
			return false
		}
	}
	return true
}

func isSingleStringSlice(s []any, candidates ...string) bool {
	if len(s) != 1 {
		return false
	}
	val := strings.TrimSpace(asString(s[0]))
	for _, c := range candidates {
		if c != "" && val == c {
			return true
		}
	}
	return false
}
