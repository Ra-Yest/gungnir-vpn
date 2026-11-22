package patcher

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

// ApplyEnvironment applies non-destructive environment patching (Rules 1-8, 10, 13)
// in place onto cfg: strips meta/remarks/provider inbounds, injects tun/system-proxy
// and authenticated probe-in on 127.0.0.1, enforces log/policy/metrics/stats/api,
// preserves outbound order and transport settings, injects Windows TUN UseIP DNS
// strategy, and allocates collision-safe utility outbounds after provider entries.
func ApplyEnvironment(cfg map[string]any, opts Options, ports AllocatedPorts, creds ProbeCredentials) (UtilityTags, error) {
	if cfg == nil {
		return UtilityTags{}, NewConfigInvalidError("config object cannot be nil", nil)
	}

	platform, err := opts.effectivePlatform()
	if err != nil {
		return UtilityTags{}, err
	}

	_, excludedSet := mergeExcludedPorts(opts.ExcludePorts)
	if err := validateAllocatedPorts(ports, opts.Settings.SystemProxyOnly, excludedSet); err != nil {
		return UtilityTags{}, err
	}

	resolvedCreds, err := resolveProbeCredentials(creds, opts.ProbeAuth)
	if err != nil {
		return UtilityTags{}, err
	}

	// Rule 2: Remove non-Xray root metadata fields.
	delete(cfg, "meta")
	delete(cfg, "remarks")

	// Rule 3: Force warning loglevel, disable dnsLog, and strip untrusted provider log paths.
	cfg["log"] = map[string]any{
		"loglevel": "warning",
		"dnsLog":   false,
	}

	// Rule 4: Deep-merge policy.system.stats* while preserving provider policy.levels.
	policyCfg := ensureMap(cfg, "policy")
	sysPolicy := ensureMap(policyCfg, "system")
	sysPolicy["statsInboundUplink"] = true
	sysPolicy["statsInboundDownlink"] = true
	sysPolicy["statsOutboundUplink"] = true
	sysPolicy["statsOutboundDownlink"] = true

	// Rule 5: Configure loopback metrics listener and stats root section.
	cfg["metrics"] = map[string]any{
		"tag":    MetricsTag,
		"listen": fmt.Sprintf("127.0.0.1:%d", ports.Metrics),
	}
	cfg["stats"] = map[string]any{}

	// Rule 13: Configure local loopback gRPC API.
	cfg["api"] = map[string]any{
		"tag":      APITag,
		"listen":   fmt.Sprintf("127.0.0.1:%d", ports.API),
		"services": []any{"RoutingService", "StatsService", "HandlerService"},
	}

	// Rule 1 & Rule 10: Replace provider inbounds with tun-in (or system-proxy-in) + probe-in.
	cfg["inbounds"] = buildEnvironmentInbounds(opts, platform, ports, resolvedCreds)
	applyTunFDEnv(cfg, opts, platform)

	// Rules 6, 7, 8: Preserve outbounds order/tags/transports, inject Windows UseIP,
	// and append collision-safe utility outbounds after provider entries.
	tags, err := applyOutboundsEnvironment(cfg, opts, platform)
	if err != nil {
		return UtilityTags{}, err
	}

	return tags, nil
}

func resolveProbeCredentials(creds ProbeCredentials, fallback *ProbeCredentials) (ProbeCredentials, error) {
	if strings.TrimSpace(creds.Username) != "" && strings.TrimSpace(creds.Password) != "" {
		return creds, nil
	}
	if fallback != nil && strings.TrimSpace(fallback.Username) != "" && strings.TrimSpace(fallback.Password) != "" {
		return *fallback, nil
	}
	return GenerateProbeCredentials()
}

func buildEnvironmentInbounds(opts Options, platform Platform, ports AllocatedPorts, creds ProbeCredentials) []any {
	inbounds := make([]any, 0, 2)

	if opts.Settings.SystemProxyOnly {
		inbounds = append(inbounds, map[string]any{
			"tag":      SystemProxyInboundTag,
			"listen":   "127.0.0.1",
			"port":     ports.SystemProxy,
			"protocol": "http",
			"settings": map[string]any{},
		})
	} else {
		mtu := DefaultTUNMTU
		if opts.Settings.MTU != nil && *opts.Settings.MTU > 0 {
			mtu = *opts.Settings.MTU
		}
		autoIface := "auto"
		if platform == PlatformAndroid && strings.TrimSpace(opts.AndroidInterface) != "" {
			autoIface = strings.TrimSpace(opts.AndroidInterface)
		}

		tunSettings := map[string]any{
			"name":                   DefaultTUNName,
			"mtu":                    mtu,
			"gateway":                buildTunGateway(opts.Settings.IPv6Policy),
			"autoSystemRoutingTable": true,
			"autoOutboundsInterface": autoIface,
		}
		if platform == PlatformWindows {
			tunSettings["autoSystemWfpBlockLeak"] = []any{"dns", "misconfigtun"}
		}

		inbounds = append(inbounds, map[string]any{
			"tag":      TunInboundTag,
			"protocol": "tun",
			"settings": tunSettings,
		})
	}

	inbounds = append(inbounds, map[string]any{
		"tag":      ProbeInboundTag,
		"listen":   "127.0.0.1",
		"port":     ports.Probe,
		"protocol": "socks",
		"settings": map[string]any{
			"auth": "password",
			"accounts": []any{
				map[string]any{
					"user": creds.Username,
					"pass": creds.Password,
				},
			},
			"udp": true,
		},
	})

	return inbounds
}

func buildTunGateway(ipv6Policy rpc.Ipv6Policy) map[string]any {
	gw := map[string]any{
		"ipv4": "172.19.0.1/30",
		"dns":  []any{"172.19.0.2"},
	}
	if ipv6Policy == rpc.Ipv6PolicyTun {
		gw["ipv6"] = "fd00::1/64"
	}
	return gw
}

func applyTunFDEnv(cfg map[string]any, opts Options, platform Platform) {
	if !opts.Settings.SystemProxyOnly && platform == PlatformAndroid && opts.TunFD > 0 {
		envMap := ensureMap(cfg, "env")
		envMap["xray.tun.fd"] = strconv.Itoa(opts.TunFD)
		return
	}
	clearTunFDEnv(cfg)
}

func clearTunFDEnv(cfg map[string]any) {
	if envMap := asMap(cfg["env"]); envMap != nil {
		delete(envMap, "xray.tun.fd")
		if len(envMap) == 0 {
			delete(cfg, "env")
		}
	}
}

func applyOutboundsEnvironment(cfg map[string]any, opts Options, platform Platform) (UtilityTags, error) {
	rawOutbounds, exists := cfg["outbounds"]
	var outbounds []any
	if exists && rawOutbounds != nil {
		outbounds = asSlice(rawOutbounds)
		if outbounds == nil {
			return UtilityTags{}, NewConfigInvalidError("outbounds must be an array", nil)
		}
	}

	normalized := make([]any, 0, len(outbounds)+4)
	byTag := make(map[string]map[string]any, len(outbounds)+4)
	collidedTags := make(map[string]bool)

	injectWindowsUseIP := platform == PlatformWindows && !opts.Settings.SystemProxyOnly

	for i, item := range outbounds {
		ob := asMap(item)
		if ob == nil {
			return UtilityTags{}, NewConfigInvalidError(fmt.Sprintf("outbounds[%d] must be an object", i), nil)
		}
		if injectWindowsUseIP && isProxyOutbound(ob) {
			stream := ensureMap(ob, "streamSettings")
			sockopt := ensureMap(stream, "sockopt")
			sockopt["domainStrategy"] = "UseIP"
		}
		if tag := strings.TrimSpace(asString(ob["tag"])); tag != "" {
			if _, dup := byTag[tag]; dup {
				collidedTags[tag] = true
			} else {
				byTag[tag] = ob
			}
		}
		normalized = append(normalized, ob)
	}

	directTag := allocateUtilityTag(
		DefaultDirectTag,
		isPlainFreedomOutbound,
		simpleUtilityOutbound("freedom"),
		&normalized,
		byTag,
		collidedTags,
	)

	blockTag := allocateUtilityTag(
		DefaultBlockTag,
		protocolMatcher("blackhole"),
		simpleUtilityOutbound("blackhole"),
		&normalized,
		byTag,
		collidedTags,
	)

	dnsTag := allocateUtilityTag(
		DefaultDNSTag,
		protocolMatcher("dns"),
		simpleUtilityOutbound("dns"),
		&normalized,
		byTag,
		collidedTags,
	)

	var directAntiDPITag string
	if opts.Settings.DirectAntiDPI {
		directAntiDPITag = allocateUtilityTag(
			DefaultDirectAntiDPITag,
			isAntiDPIFreedomOutbound,
			buildDirectAntiDPIOutbound,
			&normalized,
			byTag,
			collidedTags,
		)
	}

	var tunInbound, sysProxyInbound string
	if opts.Settings.SystemProxyOnly {
		sysProxyInbound = SystemProxyInboundTag
	} else {
		tunInbound = TunInboundTag
	}

	cfg["outbounds"] = normalized
	return UtilityTags{
		Direct:             directTag,
		Block:              blockTag,
		DNS:                dnsTag,
		DirectAntiDPI:      directAntiDPITag,
		APITag:             APITag,
		TunInbound:         tunInbound,
		SystemProxyInbound: sysProxyInbound,
	}, nil
}

func allocateUtilityTag(
	base string,
	matches func(map[string]any) bool,
	build func(tag string) map[string]any,
	outbounds *[]any,
	byTag map[string]map[string]any,
	collidedTags map[string]bool,
) string {
	candidates := func(idx int) string {
		switch idx {
		case 0:
			return base
		case 1:
			return "gungnir-" + base
		default:
			return fmt.Sprintf("gungnir-%s-%d", base, idx-1)
		}
	}

	for idx := 0; ; idx++ {
		tag := candidates(idx)
		if collidedTags[tag] {
			continue
		}
		existing, occupied := byTag[tag]
		if !occupied {
			created := build(tag)
			*outbounds = append(*outbounds, created)
			byTag[tag] = created
			return tag
		}
		if matches(existing) {
			return tag
		}
	}
}

func protocolMatcher(proto string) func(map[string]any) bool {
	return func(ob map[string]any) bool {
		return strings.EqualFold(asString(ob["protocol"]), proto)
	}
}

func simpleUtilityOutbound(proto string) func(string) map[string]any {
	return func(tag string) map[string]any {
		return map[string]any{"tag": tag, "protocol": proto}
	}
}

func buildDirectAntiDPIOutbound(tag string) map[string]any {
	return map[string]any{
		"tag":      tag,
		"protocol": "freedom",
		"streamSettings": map[string]any{
			"finalmask": map[string]any{
				"tcp": []any{
					map[string]any{
						"type": "fragment",
						"settings": map[string]any{
							"packets":  "tlshello",
							"lengths":  []any{"10-20"},
							"delays":   []any{"10-15"},
							"maxSplit": "2-4",
						},
					},
				},
			},
		},
	}
}

func isUtilityProtocol(proto string) bool {
	switch strings.ToLower(strings.TrimSpace(proto)) {
	case "freedom", "blackhole", "dns", "loopback":
		return true
	default:
		return false
	}
}

func isProxyOutbound(ob map[string]any) bool {
	proto := strings.ToLower(strings.TrimSpace(asString(ob["protocol"])))
	return proto != "" && !isUtilityProtocol(proto)
}

func isPlainFreedomOutbound(ob map[string]any) bool {
	if !strings.EqualFold(asString(ob["protocol"]), "freedom") {
		return false
	}
	return !hasFinalmask(ob)
}

func isAntiDPIFreedomOutbound(ob map[string]any) bool {
	if !strings.EqualFold(asString(ob["protocol"]), "freedom") {
		return false
	}
	return hasFinalmask(ob)
}

func hasFinalmask(ob map[string]any) bool {
	stream := asMap(ob["streamSettings"])
	if stream == nil {
		return false
	}
	fm, ok := stream["finalmask"]
	if !ok || fm == nil {
		return false
	}
	if fmMap := asMap(fm); fmMap != nil {
		return len(fmMap) > 0
	}
	return true
}
