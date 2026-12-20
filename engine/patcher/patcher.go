package patcher

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/netip"
	"os"
	"path/filepath"
	"strings"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
)

const (
	DefaultTunName               = "utun10"
	DefaultTunMTU                = 1500
	DefaultTunGateway            = "172.19.0.1/30"
	DefaultTunDNS                = "172.19.0.2"
	DefaultTunGatewayV6          = "fd00:172:19::1/126"
	DefaultTunDNSV6              = "fd00:172:19::2"
	DefaultAutoOutboundsIface    = "auto"
	DefaultDirectTag             = "direct"
	DefaultBlockTag              = "block"
	DefaultDNSInTag              = "dns-in"
	DefaultDNSOutTag             = "dns-out"
	DefaultAPITag                = "api"
	DefaultMetricsTag            = "metrics"
	DefaultTunTag                = "tun"
	DefaultProbeTag              = "probe"
	DefaultSockoptDomainStrategy = "UseIP"
	DefaultIPv4DomainStrategy    = "UseIPv4"
)

// AllocatedPorts holds the ephemeral loopback ports assigned to a patched config.
type AllocatedPorts struct {
	SystemProxyPort int `json:"system_proxy_port,omitempty"`
	ProbePort       int `json:"probe_port"`
	MetricsPort     int `json:"metrics_port"`
	APIPort         int `json:"api_port"`
}

// ProbeAuth holds per-session loopback credentials for the local probe SOCKS inbound.
type ProbeAuth struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// PatchOptions configures how Patcher transforms a provider Xray config.
type PatchOptions struct {
	TransportMode          enginev1.TransportMode
	Mode                   enginev1.ConnectionMode
	Rules                  *enginev1.RulesConfig
	MTU                    uint32
	BootstrapDNS           string
	Ipv6Policy             enginev1.Ipv6Policy
	TunGateway             string
	TunDNS                 string
	AutoOutboundsInterface string
	ZapretDir              string
	GeoDir                 string
	HybridDomains          []string
	HybridIPs              []string
	ExcludePorts           []int
	FixedPorts             *AllocatedPorts
	ProbeAuth              *ProbeAuth
	TargetProbeTag         string
}

// PatchResult contains the full patched config, trimmed testXray copy,
// cacheable probeConfig, allocated ports, and DNS fallback signal.
type PatchResult struct {
	Config                   map[string]any `json:"config"`
	ConfigJSON               []byte         `json:"config_json"`
	TrimmedTestConfig        map[string]any `json:"trimmed_test_config"`
	TrimmedTestJSON          []byte         `json:"trimmed_test_json"`
	ProbeConfig              *ProbeConfig   `json:"probe_config"`
	Ports                    AllocatedPorts `json:"ports"`
	ProbeAuth                ProbeAuth      `json:"probe_auth"`
	RequireSystemDNSFallback bool           `json:"require_system_dns_fallback"`
	ConfigHash               string         `json:"config_hash"`
}

// Patcher performs non-destructive patching of arbitrary Xray JSON configs
// following TDD v3.5 ADR-003 (Rule 0 + Rules 1-16).
type Patcher struct {
	adapter libxray.Adapter
}

// New constructs a Patcher backed by the provided libxray.Adapter for
// ephemeral port allocation.
func New(adapter libxray.Adapter) *Patcher {
	if adapter == nil {
		adapter = libxray.NewNativeAdapter()
	}
	return &Patcher{adapter: adapter}
}

// Patch non-destructively clones rawConfig and applies ADR-003 Rule 0 and Rules 1-16,
// then validates the full config (Rule 15) and produces both the trimmed testXray
// copy (Rule 12) and lightweight cacheable probeConfig (ADR-004).
func (p *Patcher) Patch(rawConfig []byte, opts PatchOptions) (*PatchResult, error) {
	var src map[string]any
	if err := json.Unmarshal(rawConfig, &src); err != nil || src == nil {
		return nil, newConfigInvalid("malformed xray json: %v", err)
	}
	return p.PatchMap(src, opts)
}

// PatchMap non-destructively clones src and applies ADR-003 Rule 0 and Rules 1-16.
func (p *Patcher) PatchMap(src map[string]any, opts PatchOptions) (*PatchResult, error) {
	if src == nil {
		return nil, newConfigInvalid("source config map is nil")
	}

	cfg := cloneMap(src)

	// Allocate ephemeral loopback ports in a single getFreePorts call (Rule 1).
	ports, err := p.resolvePorts(opts)
	if err != nil {
		return nil, err
	}
	auth, err := resolveProbeAuth(opts.ProbeAuth)
	if err != nil {
		return nil, err
	}

	// Rule 2: Strip non-Xray root metadata fields.
	delete(cfg, "meta")
	delete(cfg, "remarks")

	// Rule 3: Force loglevel="warning" and dnsLog=false.
	patchLog(cfg)

	// Rule 4: Deep-merge policy stats while preserving provider levels.
	patchPolicy(cfg)

	// Rule 5: Configure loopback metrics listener and stats.
	patchMetricsAndStats(cfg, ports.MetricsPort)

	// Rule 13: Configure loopback gRPC API.
	patchAPI(cfg, ports.APIPort)

	ipv6Policy := resolveIpv6Policy(opts.Ipv6Policy)

	// Rule 6, 7, 8: Preserve outbounds order/tags/transport/finalmask, enforce
	// policy-appropriate domainStrategy on proxy and freedom outbounds, and ensure
	// required auxiliary outbounds exist at the END (never inserted first).
	outbounds, directTag, blockTag, dnsOutTag, primaryTarget, isBalancerTarget, err := patchOutbounds(cfg, opts)
	if err != nil {
		return nil, err
	}
	cfg["outbounds"] = outbounds

	// Rule 8 (DNS): Sanitize dns section for Windows -set-dns=false and enforce Ipv6Policy.
	dnsMap, _ := cfg["dns"].(map[string]any)
	sanitizedDNS, requireFallback := SanitizeDNSWithPolicy(dnsMap, opts.BootstrapDNS, ipv6Policy)
	cfg["dns"] = sanitizedDNS

	// Never expose the authenticated probe as the user-facing proxy.
	inbound, err := transportInbound(opts, ports, ipv6Policy)
	if err != nil {
		return nil, err
	}
	cfg["inbounds"] = []any{inbound, buildProbeInbound(ports.ProbePort, auth)}

	// Rule 0 + IPv6 block + TUN port 53 DNS + Rule 14 (user domains/IPs) + Rule 9 (Hybrid/direct_ru) + process rules + provider rules.
	if err := patchRouting(cfg, opts, directTag, blockTag, dnsOutTag, primaryTarget, isBalancerTarget); err != nil {
		return nil, err
	}

	// Strip geosite:/geoip: references when geosite.dat/geoip.dat are absent so
	// xray.exe does not crash at startup with exit status 23.
	hasGeosite, hasGeoip := resolveGeoAssetAvailability(opts.GeoDir)
	if !hasGeosite || !hasGeoip {
		sanitizeMissingGeoReferences(cfg, opts.BootstrapDNS, ipv6Policy, hasGeosite, hasGeoip)
	}

	// Rule 15 & Rule 11: Validate the FULL (untrimmed) patched config.
	if err := ValidateFullConfig(cfg); err != nil {
		return nil, err
	}

	// Rule 12: Build trimmed copy for libxray.TestXray.
	trimmed, err := BuildTrimmedTestConfig(cfg)
	if err != nil {
		return nil, err
	}

	// ADR-004: Build cacheable lightweight probeConfig (outbounds + dialerProxy only).
	probeCfg, err := buildProbeConfigFromMap(cfg, opts.TargetProbeTag)
	if err != nil {
		return nil, err
	}

	cfgJSON, err := json.Marshal(cfg)
	if err != nil {
		return nil, fmt.Errorf("patcher: marshal full config: %w", err)
	}
	trimmedJSON, err := json.Marshal(trimmed)
	if err != nil {
		return nil, fmt.Errorf("patcher: marshal trimmed config: %w", err)
	}

	sum := sha256.Sum256(cfgJSON)
	return &PatchResult{
		Config:                   cfg,
		ConfigJSON:               cfgJSON,
		TrimmedTestConfig:        trimmed,
		TrimmedTestJSON:          trimmedJSON,
		ProbeConfig:              probeCfg,
		Ports:                    ports,
		ProbeAuth:                auth,
		RequireSystemDNSFallback: requireFallback && !opts.systemProxy(),
		ConfigHash:               hex.EncodeToString(sum[:]),
	}, nil
}

func (opts PatchOptions) systemProxy() bool {
	return opts.TransportMode == enginev1.TransportMode_TRANSPORT_MODE_SYSTEM_PROXY
}

func transportInbound(opts PatchOptions, ports AllocatedPorts, policy enginev1.Ipv6Policy) (map[string]any, error) {
	if opts.systemProxy() {
		return map[string]any{
			"tag": "system-proxy", "protocol": "http", "settings": map[string]any{},
			"listen": "127.0.0.1", "port": ports.SystemProxyPort,
		}, nil
	}
	gateway := strings.TrimSpace(opts.TunGateway)
	if gateway == "" {
		gateway = DefaultTunGateway
	}
	dns := strings.TrimSpace(opts.TunDNS)
	if dns == "" {
		dns = DefaultTunDNS
	}
	if err := validateGatewayAndDNS(gateway, dns); err != nil {
		return nil, err
	}
	if policy == enginev1.Ipv6Policy_IPV6_POLICY_ROUTE_VIA_TUN {
		if err := validateGatewayAndDNS(DefaultTunGatewayV6, DefaultTunDNSV6); err != nil {
			return nil, err
		}
	}
	mtu := int(opts.MTU)
	if mtu <= 0 {
		mtu = DefaultTunMTU
	}
	autoIface := strings.TrimSpace(opts.AutoOutboundsInterface)
	if autoIface == "" {
		autoIface = DefaultAutoOutboundsIface
	}
	return buildTunInbound(gateway, dns, mtu, autoIface, policy), nil
}

func (p *Patcher) resolvePorts(opts PatchOptions) (AllocatedPorts, error) {
	count := 3
	if opts.systemProxy() {
		count++
	}
	if opts.FixedPorts != nil {
		fp := *opts.FixedPorts
		if !opts.systemProxy() {
			fp.SystemProxyPort = 0
		}
		seen := make(map[int]bool)
		for _, port := range []int{fp.ProbePort, fp.MetricsPort, fp.APIPort, fp.SystemProxyPort}[:count] {
			if port <= 0 || port > 65535 || port == libxray.ReservedPortSOCKS || port == libxray.ReservedPortHTTP {
				return AllocatedPorts{}, newConfigInvalid("invalid fixed port %d", port)
			}
			if seen[port] {
				return AllocatedPorts{}, newConfigInvalid("fixed ports must be distinct")
			}
			seen[port] = true
		}
		return fp, nil
	}

	ports, err := p.adapter.GetFreePorts(count, opts.ExcludePorts)
	if err != nil {
		return AllocatedPorts{}, fmt.Errorf("patcher: allocate ephemeral ports: %w", err)
	}
	if len(ports) != count {
		return AllocatedPorts{}, fmt.Errorf("patcher: expected %d free ports, got %d", count, len(ports))
	}
	result := AllocatedPorts{ProbePort: ports[0], MetricsPort: ports[1], APIPort: ports[2]}
	if opts.systemProxy() {
		result.SystemProxyPort = ports[3]
	}
	return result, nil
}

func resolveProbeAuth(provided *ProbeAuth) (ProbeAuth, error) {
	if provided != nil && provided.Username != "" && provided.Password != "" {
		return *provided, nil
	}
	buf := make([]byte, 24)
	if _, err := rand.Read(buf); err != nil {
		return ProbeAuth{}, fmt.Errorf("patcher: generate probe credentials: %w", err)
	}
	return ProbeAuth{
		Username: "p-" + hex.EncodeToString(buf[:8]),
		Password: hex.EncodeToString(buf[8:]),
	}, nil
}

func patchLog(cfg map[string]any) {
	logMap, ok := cfg["log"].(map[string]any)
	if !ok || logMap == nil {
		logMap = make(map[string]any)
	}
	logMap["loglevel"] = "warning"
	logMap["dnsLog"] = false
	cfg["log"] = logMap
}

func patchPolicy(cfg map[string]any) {
	policyMap, ok := cfg["policy"].(map[string]any)
	if !ok || policyMap == nil {
		policyMap = make(map[string]any)
	}
	systemMap, ok := policyMap["system"].(map[string]any)
	if !ok || systemMap == nil {
		systemMap = make(map[string]any)
	}
	systemMap["statsInboundUplink"] = true
	systemMap["statsInboundDownlink"] = true
	systemMap["statsOutboundUplink"] = true
	systemMap["statsOutboundDownlink"] = true
	policyMap["system"] = systemMap
	cfg["policy"] = policyMap
}

func patchMetricsAndStats(cfg map[string]any, metricsPort int) {
	if _, ok := cfg["stats"].(map[string]any); !ok {
		cfg["stats"] = map[string]any{}
	}
	cfg["metrics"] = map[string]any{
		"tag":    DefaultMetricsTag,
		"listen": fmt.Sprintf("127.0.0.1:%d", metricsPort),
	}
}

func patchAPI(cfg map[string]any, apiPort int) {
	cfg["api"] = map[string]any{
		"tag":      DefaultAPITag,
		"listen":   fmt.Sprintf("127.0.0.1:%d", apiPort),
		"services": []any{"RoutingService", "StatsService", "HandlerService"},
	}
}

func validateGatewayAndDNS(gatewayCIDR, dnsIP string) error {
	pfx, err := netip.ParsePrefix(gatewayCIDR)
	if err != nil {
		return newConfigInvalid("invalid tun gateway CIDR %q: %v", gatewayCIDR, err)
	}
	addr, err := netip.ParseAddr(dnsIP)
	if err != nil {
		return newConfigInvalid("invalid tun dns IP %q: %v", dnsIP, err)
	}
	if !pfx.Contains(addr) {
		return newConfigInvalid("tun dns IP %q is outside gateway subnet %q", dnsIP, gatewayCIDR)
	}
	return nil
}

func resolveIpv6Policy(policy enginev1.Ipv6Policy) enginev1.Ipv6Policy {
	switch policy {
	case enginev1.Ipv6Policy_IPV6_POLICY_BLOCK,
		enginev1.Ipv6Policy_IPV6_POLICY_ROUTE_VIA_TUN,
		enginev1.Ipv6Policy_IPV6_POLICY_DIRECT:
		return policy
	default:
		return enginev1.Ipv6Policy_IPV6_POLICY_BLOCK
	}
}

func domainStrategyForPolicy(policy enginev1.Ipv6Policy) string {
	if resolveIpv6Policy(policy) == enginev1.Ipv6Policy_IPV6_POLICY_BLOCK {
		return DefaultIPv4DomainStrategy
	}
	return DefaultSockoptDomainStrategy
}

func buildTunInbound(gatewayCIDR, dnsIP string, mtu int, autoOutboundsIface string, ipv6Policy enginev1.Ipv6Policy) map[string]any {
	policy := resolveIpv6Policy(ipv6Policy)
	gateways := []any{gatewayCIDR}
	dnsServers := []any{dnsIP}
	routingTable := []any{"0.0.0.0/0"}
	wfpBlockLeak := []any{"dns", "misconfigtun"}

	switch policy {
	case enginev1.Ipv6Policy_IPV6_POLICY_ROUTE_VIA_TUN:
		gateways = append(gateways, DefaultTunGatewayV6)
		dnsServers = append(dnsServers, DefaultTunDNSV6)
		routingTable = append(routingTable, "::/0")
	case enginev1.Ipv6Policy_IPV6_POLICY_DIRECT:
		wfpBlockLeak = []any{"dns"}
	}

	return map[string]any{
		"tag":      DefaultTunTag,
		"protocol": "tun",
		"settings": map[string]any{
			"name":                   DefaultTunName,
			"mtu":                    mtu,
			"gateway":                gateways,
			"dns":                    dnsServers,
			"autoSystemRoutingTable": routingTable,
			"autoOutboundsInterface": autoOutboundsIface,
			"autoSystemWfpBlockLeak": wfpBlockLeak,
		},
		"sniffing": map[string]any{
			"enabled":      true,
			"destOverride": []any{"http", "tls", "quic"},
		},
	}
}

func buildProbeInbound(probePort int, auth ProbeAuth) map[string]any {
	return map[string]any{
		"tag":      DefaultProbeTag,
		"listen":   "127.0.0.1",
		"port":     probePort,
		"protocol": "socks",
		"settings": map[string]any{
			"auth": "password",
			"accounts": []any{
				map[string]any{
					"user": auth.Username,
					"pass": auth.Password,
				},
			},
			"udp": false,
		},
	}
}

func patchOutbounds(cfg map[string]any, opts PatchOptions) (
	outbounds []any,
	directTag string,
	blockTag string,
	dnsOutTag string,
	primaryTarget string,
	isBalancerTarget bool,
	err error,
) {
	rawOutbounds, ok := cfg["outbounds"].([]any)
	if !ok || len(rawOutbounds) == 0 {
		return nil, "", "", "", "", false, newConfigInvalid("outbounds must be a non-empty array")
	}

	ipv6Policy := resolveIpv6Policy(opts.Ipv6Policy)
	domainStrategy := domainStrategyForPolicy(ipv6Policy)

	tags := make(map[string]bool, len(rawOutbounds))
	outbounds = make([]any, 0, len(rawOutbounds)+3)

	for i, item := range rawOutbounds {
		ob, ok := item.(map[string]any)
		if !ok {
			return nil, "", "", "", "", false, newConfigInvalid("outbounds[%d] is not an object", i)
		}
		proto := strings.ToLower(strings.TrimSpace(strVal(ob, "protocol")))
		tag := strings.TrimSpace(strVal(ob, "tag"))
		if tag != "" {
			tags[tag] = true
		}

		switch proto {
		case "freedom":
			if directTag == "" && tag != "" {
				directTag = tag
			}
			enforceFreedomDomainStrategy(ob, domainStrategy)
		case "blackhole":
			if blockTag == "" && tag != "" {
				blockTag = tag
			}
		case "dns":
			if dnsOutTag == "" && tag != "" {
				dnsOutTag = tag
			}
		default:
			if primaryTarget == "" && tag != "" {
				primaryTarget = tag
			}
			// Rule 8: enforce policy-appropriate sockopt.domainStrategy on every proxy
			// outbound without destroying mux, finalmask, xhttpSettings, grpcSettings, etc.
			enforceOutboundSockoptDomainStrategy(ob, domainStrategy)
		}
		outbounds = append(outbounds, ob)
	}

	// If routing.balancers has a balancer, use it as primary target for proxy user rules.
	if routing, ok := cfg["routing"].(map[string]any); ok {
		if balancers, ok := routing["balancers"].([]any); ok && len(balancers) > 0 {
			if firstBal, ok := balancers[0].(map[string]any); ok {
				if bTag := strings.TrimSpace(strVal(firstBal, "tag")); bTag != "" {
					primaryTarget = bTag
					isBalancerTarget = true
				}
			}
		}
	}

	// Ensure direct, dns-out, and (if needed) block outbounds exist at the END
	// so Rule 7 (preserve outbounds order; never insert direct first) holds.
	// If a default tag is already occupied by an outbound of a different protocol,
	// allocate a non-colliding tag so direct/dns/block rules never route into a proxy.
	if directTag == "" {
		directTag = allocateUniqueOutboundTag(DefaultDirectTag, tags)
		directOb := map[string]any{
			"tag":      directTag,
			"protocol": "freedom",
		}
		enforceFreedomDomainStrategy(directOb, domainStrategy)
		outbounds = append(outbounds, directOb)
		tags[directTag] = true
	}
	if dnsOutTag == "" {
		dnsOutTag = allocateUniqueOutboundTag(DefaultDNSOutTag, tags)
		outbounds = append(outbounds, map[string]any{
			"tag":      dnsOutTag,
			"protocol": "dns",
		})
		tags[dnsOutTag] = true
	}
	if blockTag == "" && (ipv6Policy == enginev1.Ipv6Policy_IPV6_POLICY_BLOCK || hasUserBlockRule(opts.Rules)) {
		blockTag = allocateUniqueOutboundTag(DefaultBlockTag, tags)
		outbounds = append(outbounds, map[string]any{
			"tag":      blockTag,
			"protocol": "blackhole",
		})
		tags[blockTag] = true
	}

	return outbounds, directTag, blockTag, dnsOutTag, primaryTarget, isBalancerTarget, nil
}

func allocateUniqueOutboundTag(base string, used map[string]bool) string {
	if !used[base] {
		return base
	}
	candidate := base + "-gungnir"
	if !used[candidate] {
		return candidate
	}
	for i := 2; ; i++ {
		numbered := fmt.Sprintf("%s-gungnir-%d", base, i)
		if !used[numbered] {
			return numbered
		}
	}
}

func enforceFreedomDomainStrategy(ob map[string]any, strategy string) {
	settings, ok := ob["settings"].(map[string]any)
	if !ok || settings == nil {
		settings = make(map[string]any)
		ob["settings"] = settings
	}
	settings["domainStrategy"] = strategy
	enforceOutboundSockoptDomainStrategy(ob, strategy)
}

func enforceOutboundSockoptDomainStrategy(ob map[string]any, strategy string) {
	ss, ok := ob["streamSettings"].(map[string]any)
	if !ok || ss == nil {
		ss = make(map[string]any)
		ob["streamSettings"] = ss
	}
	so, ok := ss["sockopt"].(map[string]any)
	if !ok || so == nil {
		so = make(map[string]any)
		ss["sockopt"] = so
	}
	so["domainStrategy"] = strategy
}

func hasUserBlockRule(rules *enginev1.RulesConfig) bool {
	if rules == nil {
		return false
	}
	for _, dr := range rules.GetDomainRules() {
		if dr.GetAction() == enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_BLOCK {
			return true
		}
	}
	return false
}

func patchRouting(
	cfg map[string]any,
	opts PatchOptions,
	directTag string,
	blockTag string,
	dnsOutTag string,
	primaryTarget string,
	isBalancerTarget bool,
) error {
	routing, ok := cfg["routing"].(map[string]any)
	if !ok || routing == nil {
		routing = make(map[string]any)
		cfg["routing"] = routing
	}
	if strings.TrimSpace(strVal(routing, "domainStrategy")) == "" {
		routing["domainStrategy"] = "AsIs"
	}

	ipv6Policy := resolveIpv6Policy(opts.Ipv6Policy)

	// 1. Rule 0: API Guard strictly at routing.rules[0].
	rule0 := map[string]any{
		"type":        "field",
		"inboundTag":  []any{DefaultAPITag},
		"outboundTag": DefaultAPITag,
	}

	// 2. Rule 10: Redirect TUN port 53 traffic to dns outbound above user/mode rules
	// so DNS queries from selected and excluded apps always reach dns-out.
	tunDNSRule := map[string]any{
		"type":        "field",
		"inboundTag":  []any{DefaultTunTag},
		"port":        "53",
		"outboundTag": dnsOutTag,
	}

	// 3. Rule 14 (domains/IPs): User domain & IP/CIDR rules.
	userRules := buildUserRules(opts.Rules, directTag, blockTag, primaryTarget, isBalancerTarget)

	// 4. Rule 9 + process rules: Hybrid/direct_ru above process rules, then ONLY_SELECTED catch-all.
	modeRules, err := buildModeRules(opts, directTag, primaryTarget, isBalancerTarget)
	if err != nil {
		return err
	}

	// Build managed prefix and track canonical keys for idempotent deduplication (Rule 16).
	finalRules := make([]any, 0, 3+len(userRules)+len(modeRules)+8)
	managedKeys := make(map[string]struct{})

	addManaged := func(r map[string]any) {
		key := canonicalJSONKey(r)
		if _, dup := managedKeys[key]; dup {
			return
		}
		managedKeys[key] = struct{}{}
		finalRules = append(finalRules, r)
	}

	addManaged(rule0)
	if ipv6Policy == enginev1.Ipv6Policy_IPV6_POLICY_BLOCK && blockTag != "" {
		addManaged(map[string]any{
			"type":        "field",
			"ip":          []any{"::/0"},
			"outboundTag": blockTag,
		})
	}
	if !opts.systemProxy() {
		addManaged(tunDNSRule)
	}
	if primaryTarget != "" {
		addManaged(appendRoutingRuleTarget(map[string]any{
			"type":       "field",
			"inboundTag": []any{DefaultDNSInTag},
		}, primaryTarget, isBalancerTarget))
	}
	for _, r := range userRules {
		addManaged(r)
	}
	for _, r := range modeRules {
		addManaged(r)
	}

	outboundTags := collectOutboundTagSet(cfg)
	balancerTags := sanitizeProviderBalancers(routing, outboundTags)

	// 4. Provider rules (skipped when RulesMode == RULES_MODE_ONLY_USER).
	onlyUser := opts.Rules != nil && opts.Rules.GetMode() == enginev1.RulesMode_RULES_MODE_ONLY_USER
	if !onlyUser {
		if existingRules, ok := routing["rules"].([]any); ok {
			for _, item := range existingRules {
				r, ok := item.(map[string]any)
				if !ok {
					continue
				}
				if isAPIGuardRule(r) || isTunDNSRule(r, dnsOutTag) || isDNSInRule(r) || isIPv6BlockRule(r, blockTag) {
					continue
				}
				if obTag := strings.TrimSpace(strVal(r, "outboundTag")); obTag != "" {
					if _, exists := outboundTags[obTag]; !exists {
						log.Printf("patcher: dropping provider routing rule with missing outboundTag %q", obTag)
						continue
					}
				}
				if bTag := strings.TrimSpace(strVal(r, "balancerTag")); bTag != "" {
					if _, exists := balancerTags[bTag]; !exists {
						log.Printf("patcher: dropping provider routing rule with missing balancerTag %q", bTag)
						continue
					}
				}
				key := canonicalJSONKey(r)
				if _, dup := managedKeys[key]; dup {
					continue
				}
				finalRules = append(finalRules, r)
			}
		}
	}

	routing["rules"] = finalRules
	return nil
}

func collectOutboundTagSet(cfg map[string]any) map[string]struct{} {
	tags := map[string]struct{}{
		DefaultAPITag: {},
	}
	if apiMap, ok := cfg["api"].(map[string]any); ok {
		if apiTag := strings.TrimSpace(strVal(apiMap, "tag")); apiTag != "" {
			tags[apiTag] = struct{}{}
		}
	}
	if rawObs, ok := cfg["outbounds"].([]any); ok {
		for _, item := range rawObs {
			ob, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if tag := strings.TrimSpace(strVal(ob, "tag")); tag != "" {
				tags[tag] = struct{}{}
			}
		}
	}
	return tags
}

func sanitizeProviderBalancers(routing map[string]any, outboundTags map[string]struct{}) map[string]struct{} {
	balancerTags := make(map[string]struct{})
	balancers, ok := routing["balancers"].([]any)
	if !ok {
		return balancerTags
	}
	for _, item := range balancers {
		b, ok := item.(map[string]any)
		if !ok {
			continue
		}
		bTag := strings.TrimSpace(strVal(b, "tag"))
		if bTag != "" {
			balancerTags[bTag] = struct{}{}
		}
		selectors := extractStringOrSlice(b["selector"])
		alive := false
		for _, sel := range selectors {
			for obTag := range outboundTags {
				if strings.HasPrefix(obTag, sel) {
					alive = true
					break
				}
			}
			if alive {
				break
			}
		}
		if fb := strings.TrimSpace(strVal(b, "fallbackTag")); fb != "" {
			if _, exists := outboundTags[fb]; !exists && alive {
				log.Printf("patcher: clearing dangling fallbackTag %q on live balancer %q", fb, bTag)
				delete(b, "fallbackTag")
			}
		}
	}
	return balancerTags
}

func isIPOrCIDRPattern(pattern string) bool {
	if _, err := netip.ParseAddr(pattern); err == nil {
		return true
	}
	if _, err := netip.ParsePrefix(pattern); err == nil {
		return true
	}
	return false
}

func appendRoutingRuleTarget(r map[string]any, target string, isBalancerTarget bool) map[string]any {
	if isBalancerTarget {
		r["balancerTag"] = target
	} else {
		r["outboundTag"] = target
	}
	return r
}

func buildUserRules(
	rules *enginev1.RulesConfig,
	directTag string,
	blockTag string,
	primaryTarget string,
	isBalancerTarget bool,
) []map[string]any {
	if rules == nil {
		return nil
	}
	var out []map[string]any

	// Group user domain/IP rules by action in deterministic order: direct, proxy, block.
	// Domains and IP/CIDR entries are emitted as separate rules because Xray ANDs fields within one rule.
	var (
		directDomains, directIPs []any
		proxyDomains, proxyIPs   []any
		blockDomains, blockIPs   []any
	)
	for _, dr := range rules.GetDomainRules() {
		pat := strings.TrimSpace(dr.GetPattern())
		if pat == "" {
			continue
		}
		isIP := isIPOrCIDRPattern(pat)
		switch dr.GetAction() {
		case enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT:
			if isIP {
				directIPs = append(directIPs, pat)
			} else {
				directDomains = append(directDomains, pat)
			}
		case enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_PROXY:
			if isIP {
				proxyIPs = append(proxyIPs, pat)
			} else {
				proxyDomains = append(proxyDomains, pat)
			}
		case enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_BLOCK:
			if isIP {
				blockIPs = append(blockIPs, pat)
			} else {
				blockDomains = append(blockDomains, pat)
			}
		}
	}
	if len(directDomains) > 0 {
		out = append(out, map[string]any{
			"type":        "field",
			"domain":      directDomains,
			"outboundTag": directTag,
		})
	}
	if len(directIPs) > 0 {
		out = append(out, map[string]any{
			"type":        "field",
			"ip":          directIPs,
			"outboundTag": directTag,
		})
	}
	if len(proxyDomains) > 0 && primaryTarget != "" {
		out = append(out, appendRoutingRuleTarget(map[string]any{
			"type":   "field",
			"domain": proxyDomains,
		}, primaryTarget, isBalancerTarget))
	}
	if len(proxyIPs) > 0 && primaryTarget != "" {
		out = append(out, appendRoutingRuleTarget(map[string]any{
			"type": "field",
			"ip":   proxyIPs,
		}, primaryTarget, isBalancerTarget))
	}
	if len(blockDomains) > 0 && blockTag != "" {
		out = append(out, map[string]any{
			"type":        "field",
			"domain":      blockDomains,
			"outboundTag": blockTag,
		})
	}
	if len(blockIPs) > 0 && blockTag != "" {
		out = append(out, map[string]any{
			"type":        "field",
			"ip":          blockIPs,
			"outboundTag": blockTag,
		})
	}

	return out
}

func buildModeRules(opts PatchOptions, directTag, primaryTarget string, isBalancerTarget bool) ([]map[string]any, error) {
	var out []map[string]any

	// Rule 9: Hybrid mode — send Flowseal list-general + list-general-user domains and IPs/CIDRs to direct.
	// Placed above process rules so selected apps under ONLY_SELECTED still honor Zapret bypass.
	if opts.Mode == enginev1.ConnectionMode_CONNECTION_MODE_HYBRID {
		domains := opts.HybridDomains
		ips := opts.HybridIPs
		if len(domains) == 0 && len(ips) == 0 && strings.TrimSpace(opts.ZapretDir) != "" {
			var err error
			domains, ips, err = LoadHybridDirectEntries(opts.ZapretDir)
			if err != nil {
				return nil, fmt.Errorf("patcher: load hybrid direct entries: %w", err)
			}
		}
		xrayDomains := FormatXrayDomainRuleEntries(domains)
		if len(xrayDomains) > 0 {
			anyDomains := make([]any, len(xrayDomains))
			for i, d := range xrayDomains {
				anyDomains[i] = d
			}
			out = append(out, map[string]any{
				"type":        "field",
				"domain":      anyDomains,
				"outboundTag": directTag,
			})
		}
		xrayIPs := FilterFlowsealIPSetLines(ips)
		if len(xrayIPs) > 0 {
			anyIPs := make([]any, len(xrayIPs))
			for i, ip := range xrayIPs {
				anyIPs[i] = ip
			}
			out = append(out, map[string]any{
				"type":        "field",
				"ip":          anyIPs,
				"outboundTag": directTag,
			})
		}
	}

	// Direct RU preset (optional user toggle), also placed above process rules.
	// Route known Russian DoH/DoT browser resolvers via primaryTarget above direct_ru
	// so browser Secure DNS cannot bypass the VPN via domain:ru -> direct.
	if opts.Rules != nil && opts.Rules.GetDirectRuPresetEnabled() {
		if primaryTarget != "" {
			out = append(out, appendRoutingRuleTarget(map[string]any{
				"type": "field",
				"domain": []any{
					"domain:dns.yandex.ru",
					"domain:common.dot.dns.yandex.ru",
					"domain:dns.yandex.net",
					"domain:safe.dns.yandex.ru",
					"domain:family.dns.yandex.ru",
					"domain:dns.comss.one",
				},
			}, primaryTarget, isBalancerTarget))
		}
		out = append(out, map[string]any{
			"type":        "field",
			"domain":      []any{"domain:ru", "domain:su", "domain:xn--p1ai"},
			"outboundTag": directTag,
		})
	}

	// Windows native process rules (ADR-010) and ONLY_SELECTED catch-all.
	procs := sanitizeAppRules(opts.Rules)
	if len(procs) > 0 {
		switch opts.Rules.GetAppPolicy() {
		case enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_ALL_EXCEPT_SELECTED:
			out = append(out, map[string]any{
				"type":        "field",
				"process":     procs,
				"outboundTag": directTag,
			})
		case enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_ONLY_SELECTED:
			if primaryTarget != "" {
				out = append(out, appendRoutingRuleTarget(map[string]any{
					"type":    "field",
					"process": procs,
				}, primaryTarget, isBalancerTarget))
				inboundTag := DefaultTunTag
				if opts.systemProxy() {
					inboundTag = "system-proxy"
				}
				out = append(out, map[string]any{
					"type":        "field",
					"inboundTag":  []any{inboundTag},
					"outboundTag": directTag,
				})
			}
		}
	}

	return out, nil
}

func resolveGeoAssetAvailability(geoDir string) (hasGeosite, hasGeoip bool) {
	dir := strings.TrimSpace(geoDir)
	if dir == "" {
		return false, false
	}
	if info, err := os.Stat(filepath.Join(dir, "geosite.dat")); err == nil && !info.IsDir() {
		hasGeosite = true
	}
	if info, err := os.Stat(filepath.Join(dir, "geoip.dat")); err == nil && !info.IsDir() {
		hasGeoip = true
	}
	return hasGeosite, hasGeoip
}

func sanitizeMissingGeoReferences(cfg map[string]any, bootstrapDNS string, policy enginev1.Ipv6Policy, hasGeosite, hasGeoip bool) {
	if routing, ok := cfg["routing"].(map[string]any); ok && routing != nil {
		if rawRules, ok := routing["rules"].([]any); ok {
			kept := make([]any, 0, len(rawRules))
			for _, item := range rawRules {
				r, ok := item.(map[string]any)
				if !ok {
					kept = append(kept, item)
					continue
				}
				if !hasGeosite {
					if rawDom, hasDom := r["domain"].([]any); hasDom {
						filtered := filterOutGeoPrefix(rawDom, "geosite:")
						if len(filtered) == 0 {
							log.Printf("patcher: dropping routing rule whose domain list relied solely on geosite: without geosite.dat")
							continue
						}
						r["domain"] = filtered
					}
				}
				if !hasGeoip {
					if rawIP, hasIP := r["ip"].([]any); hasIP {
						filtered := filterOutGeoPrefix(rawIP, "geoip:")
						if len(filtered) == 0 {
							log.Printf("patcher: dropping routing rule whose ip list relied solely on geoip: without geoip.dat")
							continue
						}
						r["ip"] = filtered
					}
				}
				kept = append(kept, r)
			}
			routing["rules"] = kept
		}
	}

	if dnsMap, ok := cfg["dns"].(map[string]any); ok && dnsMap != nil {
		if !hasGeosite {
			if hosts, ok := dnsMap["hosts"].(map[string]any); ok {
				for k := range hosts {
					if strings.HasPrefix(strings.ToLower(strings.TrimSpace(k)), "geosite:") {
						delete(hosts, k)
					}
				}
			}
		}
		if rawServers, ok := dnsMap["servers"].([]any); ok {
			kept := make([]any, 0, len(rawServers))
			for _, item := range rawServers {
				srv, ok := item.(map[string]any)
				if !ok {
					kept = append(kept, item)
					continue
				}
				if !hasGeosite {
					if rawDom, hasDom := srv["domains"].([]any); hasDom {
						filtered := filterOutGeoPrefix(rawDom, "geosite:")
						if len(filtered) == 0 {
							log.Printf("patcher: dropping conditional dns server whose domains relied solely on geosite: without geosite.dat")
							continue
						}
						srv["domains"] = filtered
					}
				}
				if !hasGeoip {
					if rawExp, hasExp := srv["expectIPs"].([]any); hasExp {
						filtered := filterOutGeoPrefix(rawExp, "geoip:")
						if len(filtered) == 0 {
							delete(srv, "expectIPs")
						} else {
							srv["expectIPs"] = filtered
						}
					}
				}
				kept = append(kept, srv)
			}
			if len(kept) == 0 {
				hosts := extractValidDNSHostsForPolicy(dnsMap["hosts"], policy)
				kept = buildFallbackDNSServers(bootstrapDNS, policy, hosts)
			}
			dnsMap["servers"] = kept
		}
	}
}

func filterOutGeoPrefix(items []any, prefix string) []any {
	out := make([]any, 0, len(items))
	for _, item := range items {
		if s, ok := item.(string); ok {
			if strings.HasPrefix(strings.ToLower(strings.TrimSpace(s)), prefix) {
				continue
			}
		}
		out = append(out, item)
	}
	return out
}

func sanitizeAppRules(rules *enginev1.RulesConfig) []any {
	if rules == nil {
		return nil
	}
	raw := rules.GetAppRules()
	procs := make([]any, 0, len(raw))
	for _, p := range raw {
		tp := strings.TrimSpace(p)
		if tp == "" {
			continue
		}
		tp = strings.ReplaceAll(tp, `\`, `/`)
		if strings.Contains(tp, "/") &&
			!strings.HasSuffix(strings.ToLower(tp), ".exe") &&
			!strings.HasSuffix(tp, "/") {
			tp += "/"
		}
		procs = append(procs, tp)
	}
	return procs
}

// StripEphemeralFields returns a deep copy of cfg with session-ephemeral
// loopback ports and probe credentials normalized so idempotency comparisons
// can ignore freshly allocated ports/credentials (ADR-003 Rule 16).
func StripEphemeralFields(cfg map[string]any) map[string]any {
	c := cloneMap(cfg)
	if apiMap, ok := c["api"].(map[string]any); ok {
		apiMap["listen"] = "127.0.0.1:0"
	}
	if metricsMap, ok := c["metrics"].(map[string]any); ok {
		metricsMap["listen"] = "127.0.0.1:0"
	}
	if inbounds, ok := c["inbounds"].([]any); ok {
		for _, item := range inbounds {
			inb, ok := item.(map[string]any)
			if !ok {
				continue
			}
			tag := strVal(inb, "tag")
			if strings.EqualFold(tag, "system-proxy") {
				inb["port"] = 0
			} else if strings.EqualFold(tag, DefaultProbeTag) {
				inb["port"] = 0
				if s, ok := inb["settings"].(map[string]any); ok {
					s["accounts"] = []any{map[string]any{"user": "ephemeral", "pass": "ephemeral"}}
				}
			}
		}
	}
	return c
}

func isAPIGuardRule(r map[string]any) bool {
	if !strings.EqualFold(strVal(r, "outboundTag"), DefaultAPITag) {
		return false
	}
	inTags := extractStringOrSlice(r["inboundTag"])
	return len(inTags) == 1 && strings.EqualFold(inTags[0], DefaultAPITag)
}

func isTunDNSRule(r map[string]any, dnsOutTag string) bool {
	if !strings.EqualFold(strVal(r, "outboundTag"), dnsOutTag) {
		return false
	}
	inTags := extractStringOrSlice(r["inboundTag"])
	if len(inTags) != 1 || !strings.EqualFold(inTags[0], DefaultTunTag) {
		return false
	}
	switch p := r["port"].(type) {
	case string:
		return strings.TrimSpace(p) == "53"
	case float64:
		return int(p) == 53
	case int:
		return p == 53
	default:
		return false
	}
}

func isDNSInRule(r map[string]any) bool {
	inTags := extractStringOrSlice(r["inboundTag"])
	if len(inTags) != 1 || !strings.EqualFold(inTags[0], DefaultDNSInTag) {
		return false
	}
	for _, k := range []string{"domain", "ip", "port", "process", "protocol", "network"} {
		if _, exists := r[k]; exists {
			return false
		}
	}
	return true
}

func isIPv6BlockRule(r map[string]any, blockTag string) bool {
	if blockTag == "" || !strings.EqualFold(strVal(r, "outboundTag"), blockTag) {
		return false
	}
	ips := extractStringOrSlice(r["ip"])
	if len(ips) != 1 || ips[0] != "::/0" {
		return false
	}
	for _, k := range []string{"domain", "port", "process", "inboundTag", "protocol", "network"} {
		if _, exists := r[k]; exists {
			return false
		}
	}
	return true
}

func isProxyOutbound(ob map[string]any) bool {
	proto := strings.ToLower(strings.TrimSpace(strVal(ob, "protocol")))
	return proto != "" && proto != "freedom" && proto != "blackhole" && proto != "dns"
}

func canonicalJSONKey(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func cloneMap(src map[string]any) map[string]any {
	if src == nil {
		return nil
	}
	dst := make(map[string]any, len(src))
	for k, v := range src {
		dst[k] = cloneValue(v)
	}
	return dst
}

func cloneValue(v any) any {
	switch tv := v.(type) {
	case map[string]any:
		return cloneMap(tv)
	case []any:
		out := make([]any, len(tv))
		for i, item := range tv {
			out[i] = cloneValue(item)
		}
		return out
	default:
		return v
	}
}

func strVal(m map[string]any, key string) string {
	v, _ := m[key].(string)
	return v
}

func intVal(m map[string]any, key string) int {
	switch v := m[key].(type) {
	case float64:
		return int(v)
	case int:
		return v
	case int64:
		return int(v)
	default:
		return 0
	}
}

func extractStringOrSlice(v any) []string {
	switch tv := v.(type) {
	case string:
		if s := strings.TrimSpace(tv); s != "" {
			return []string{s}
		}
	case []any:
		out := make([]string, 0, len(tv))
		for _, item := range tv {
			if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	case []string:
		out := make([]string, 0, len(tv))
		for _, s := range tv {
			if strings.TrimSpace(s) != "" {
				out = append(out, strings.TrimSpace(s))
			}
		}
		return out
	}
	return nil
}
