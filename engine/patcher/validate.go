package patcher

import (
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"
)

const stubZeroUUID = "00000000-0000-0000-0000-000000000000"

var stubRemarksPhrases = []string{
	"приложение не поддерживается",
	"обновите клиент",
	"app not supported",
	"unsupported app",
	"unsupported client",
	"update client",
	"update your client",
}

func validateStubRemarks(cfg map[string]any) error {
	remarks := strings.ToLower(strings.TrimSpace(asString(cfg["remarks"])))
	if remarks == "" {
		return nil
	}
	for _, phrase := range stubRemarksPhrases {
		if strings.Contains(remarks, phrase) {
			return NewConfigInvalidError("config remarks match provider stub: "+phrase, nil)
		}
	}
	return nil
}

// ValidatePatched verifies Rules 11 and 15 on a patched Xray configuration,
// returning a ConfigInvalidError (rpc.ReasonConfigInvalid) on any violation:
//   - routing.rules[0] is API Guard and precedes all process rules
//   - definedOutbounds is built strictly from actual outbounds[] entries (never apiTag)
//   - apiTag is permitted ONLY for routing.rules[].outboundTag when api.tag == apiTag
//   - balancerTag, fallbackTag, selector, subjectSelector, and dialerProxy resolve cleanly
//   - outbounds[0] is neither blackhole nor a provider stub (0.0.0.0, port 1, zero UUID)
//   - every downloadSettings object has a non-empty address (Xray #5997)
//   - no 10808/10809 ports remain and all local listeners bind strictly to 127.0.0.1
func ValidatePatched(cfg map[string]any) error {
	if cfg == nil {
		return NewConfigInvalidError("config cannot be nil", nil)
	}
	if err := validateStubRemarks(cfg); err != nil {
		return err
	}

	apiMap := asMap(cfg["api"])
	if apiMap == nil {
		return NewConfigInvalidError("api section is required", nil)
	}
	apiTag := strings.TrimSpace(asString(apiMap["tag"]))
	if apiTag == "" {
		return NewConfigInvalidError("api.tag cannot be empty", nil)
	}
	if err := validateLoopbackListenAddr("api.listen", asString(apiMap["listen"])); err != nil {
		return err
	}

	if rawMetrics, hasMetrics := cfg["metrics"]; hasMetrics && rawMetrics != nil {
		metricsMap := asMap(rawMetrics)
		if metricsMap == nil {
			return NewConfigInvalidError("metrics must be an object", nil)
		}
		if err := validateLoopbackListenAddr("metrics.listen", asString(metricsMap["listen"])); err != nil {
			return err
		}
	}

	if err := validatePatchedInbounds(cfg["inbounds"]); err != nil {
		return err
	}

	definedOutbounds, err := validatePatchedOutbounds(cfg["outbounds"], apiTag)
	if err != nil {
		return err
	}

	if err := validateObservatories(cfg, definedOutbounds, apiTag); err != nil {
		return err
	}

	if err := validatePatchedRouting(cfg["routing"], definedOutbounds, apiTag); err != nil {
		return err
	}

	return nil
}

func validateLoopbackListenAddr(field, listen string) error {
	trimmed := strings.TrimSpace(listen)
	if trimmed == "" {
		return NewConfigInvalidError(field+" cannot be empty", nil)
	}
	host, portStr, err := net.SplitHostPort(trimmed)
	if err != nil {
		return NewConfigInvalidError(fmt.Sprintf("%s must be host:port (%q)", field, listen), err)
	}
	if host != "127.0.0.1" {
		return NewConfigInvalidError(fmt.Sprintf("%s must bind strictly to 127.0.0.1, got %q", field, host), nil)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port <= 0 || port > 65535 {
		return NewConfigInvalidError(fmt.Sprintf("%s has invalid port %q", field, portStr), err)
	}
	if port == ReservedPortSocks || port == ReservedPortHTTP {
		return NewConfigInvalidError(fmt.Sprintf("%s uses forbidden port %d", field, port), nil)
	}
	return nil
}

func validatePatchedInbounds(raw any) error {
	inbounds := asSlice(raw)
	if len(inbounds) == 0 {
		return NewConfigInvalidError("inbounds cannot be empty", nil)
	}
	for i, item := range inbounds {
		inb := asMap(item)
		if inb == nil {
			return NewConfigInvalidError(fmt.Sprintf("inbounds[%d] must be an object", i), nil)
		}
		if port, ok := extractPortValue(inb["port"]); ok {
			if port == ReservedPortSocks || port == ReservedPortHTTP {
				return NewConfigInvalidError(fmt.Sprintf("inbounds[%d] uses forbidden port %d", i, port), nil)
			}
		}
		if strings.EqualFold(strings.TrimSpace(asString(inb["protocol"])), "tun") {
			if rawListen, hasListen := inb["listen"]; hasListen && rawListen != nil {
				if s, ok := rawListen.(string); !ok || strings.TrimSpace(s) != "" {
					return NewConfigInvalidError(fmt.Sprintf("inbounds[%d] tun inbound cannot set listen", i), nil)
				}
			}
			if rawPort, hasPort := inb["port"]; hasPort && rawPort != nil {
				switch v := rawPort.(type) {
				case string:
					if strings.TrimSpace(v) != "" {
						return NewConfigInvalidError(fmt.Sprintf("inbounds[%d] tun inbound cannot set port", i), nil)
					}
				default:
					if port, ok := extractPortValue(rawPort); !ok || port != 0 {
						return NewConfigInvalidError(fmt.Sprintf("inbounds[%d] tun inbound cannot set port", i), nil)
					}
				}
			}
			continue
		}

		listen := strings.TrimSpace(asString(inb["listen"]))
		if listen != "127.0.0.1" {
			return NewConfigInvalidError(fmt.Sprintf("inbounds[%d].listen must be 127.0.0.1, got %q", i, listen), nil)
		}
		port, ok := extractPortValue(inb["port"])
		if !ok || port <= 0 || port > 65535 {
			return NewConfigInvalidError(fmt.Sprintf("inbounds[%d].port must be a valid port", i), nil)
		}
		if port == ReservedPortSocks || port == ReservedPortHTTP {
			return NewConfigInvalidError(fmt.Sprintf("inbounds[%d] uses forbidden port %d", i, port), nil)
		}
	}
	return nil
}

func validatePatchedOutbounds(raw any, apiTag string) (map[string]struct{}, error) {
	outbounds := asSlice(raw)
	if len(outbounds) == 0 {
		return nil, NewConfigInvalidError("outbounds cannot be empty", nil)
	}

	definedOutbounds := make(map[string]struct{}, len(outbounds))
	dialerEdges := make(map[string]string, len(outbounds))
	parsedOutbounds := make([]map[string]any, len(outbounds))

	for i, item := range outbounds {
		ob := asMap(item)
		if ob == nil {
			return nil, NewConfigInvalidError(fmt.Sprintf("outbounds[%d] must be an object", i), nil)
		}
		parsedOutbounds[i] = ob
		if i == 0 {
			if err := validatePrimaryOutbound(ob); err != nil {
				return nil, err
			}
		}
		tag := strings.TrimSpace(asString(ob["tag"]))
		if tag != "" {
			if strings.EqualFold(tag, apiTag) {
				return nil, NewConfigInvalidError(fmt.Sprintf("outbounds[%d].tag cannot collide with api tag %q", i, apiTag), nil)
			}
			definedOutbounds[tag] = struct{}{}
		}
	}

	for i, ob := range parsedOutbounds {
		if err := validateOutboundDownloadSettings(ob, fmt.Sprintf("outbounds[%d]", i), definedOutbounds, apiTag); err != nil {
			return nil, err
		}
		dialer := extractDialerProxyTag(ob)
		if dialer != "" {
			if err := validateDefinedOutboundRef(
				fmt.Sprintf("outbounds[%d].streamSettings.sockopt.dialerProxy", i),
				dialer,
				definedOutbounds,
				apiTag,
			); err != nil {
				return nil, err
			}
			if tag := strings.TrimSpace(asString(ob["tag"])); tag != "" {
				dialerEdges[tag] = dialer
			}
		}
	}

	if err := detectDialerProxyCycles(dialerEdges); err != nil {
		return nil, err
	}
	return definedOutbounds, nil
}

func validatePrimaryOutbound(ob map[string]any) error {
	proto := strings.ToLower(strings.TrimSpace(asString(ob["protocol"])))
	if proto == "blackhole" {
		return NewConfigInvalidError("outbounds[0] cannot have protocol blackhole", nil)
	}
	settings := asMap(ob["settings"])
	if settings == nil {
		return nil
	}
	if reason := inspectStubEndpoints(asSlice(settings["vnext"])); reason != "" {
		return NewConfigInvalidError("outbounds[0] matches provider stub: "+reason, nil)
	}
	if reason := inspectStubEndpoints(asSlice(settings["servers"])); reason != "" {
		return NewConfigInvalidError("outbounds[0] matches provider stub: "+reason, nil)
	}
	if reason := inspectStubEndpointObj(settings); reason != "" {
		return NewConfigInvalidError("outbounds[0] matches provider stub: "+reason, nil)
	}
	return nil
}

func inspectStubEndpoints(list []any) string {
	for _, rawItem := range list {
		item := asMap(rawItem)
		if item == nil {
			continue
		}
		if reason := inspectStubEndpointObj(item); reason != "" {
			return reason
		}
		for _, rawUser := range asSlice(item["users"]) {
			user := asMap(rawUser)
			if user != nil && hasStubZeroUUID(user) {
				return "zero uuid"
			}
		}
	}
	return ""
}

func inspectStubEndpointObj(obj map[string]any) string {
	addr := strings.TrimSpace(asString(obj["address"]))
	port, hasPort := extractPortValue(obj["port"])
	if addr == "0.0.0.0" {
		return "address 0.0.0.0"
	}
	if hasPort && port == 1 && addr != "" {
		return "port 1"
	}
	if hasStubZeroUUID(obj) {
		return "zero uuid"
	}
	return ""
}

func hasStubZeroUUID(obj map[string]any) bool {
	return strings.EqualFold(strings.TrimSpace(asString(obj["id"])), stubZeroUUID) ||
		strings.EqualFold(strings.TrimSpace(asString(obj["password"])), stubZeroUUID)
}

func validateOutboundDownloadSettings(v any, path string, definedOutbounds map[string]struct{}, apiTag string) error {
	switch node := v.(type) {
	case map[string]any:
		for k, child := range node {
			childPath := path + "." + k
			if k == "downloadSettings" && child != nil {
				ds := asMap(child)
				if ds == nil {
					return NewConfigInvalidError(childPath+" must be an object", nil)
				}
				if strings.TrimSpace(asString(ds["address"])) == "" {
					return NewConfigInvalidError(childPath+" missing non-empty address (Xray #5997)", nil)
				}
				if sockopt := asMap(ds["sockopt"]); sockopt != nil {
					if dp := strings.TrimSpace(asString(sockopt["dialerProxy"])); dp != "" {
						if err := validateDefinedOutboundRef(childPath+".sockopt.dialerProxy", dp, definedOutbounds, apiTag); err != nil {
							return err
						}
					}
				}
			}
			if err := validateOutboundDownloadSettings(child, childPath, definedOutbounds, apiTag); err != nil {
				return err
			}
		}
	case []any:
		for idx, item := range node {
			if err := validateOutboundDownloadSettings(item, fmt.Sprintf("%s[%d]", path, idx), definedOutbounds, apiTag); err != nil {
				return err
			}
		}
	}
	return nil
}

func detectDialerProxyCycles(edges map[string]string) error {
	for start := range edges {
		visited := make(map[string]bool)
		curr := start
		for curr != "" {
			if visited[curr] {
				return NewConfigInvalidError(fmt.Sprintf("circular dialerProxy reference at %q", curr), nil)
			}
			visited[curr] = true
			curr = edges[curr]
		}
	}
	return nil
}

func validateObservatories(cfg map[string]any, definedOutbounds map[string]struct{}, apiTag string) error {
	for _, key := range []string{"burstObservatory", "observatory"} {
		rawObs, exists := cfg[key]
		if !exists || rawObs == nil {
			continue
		}
		obs := asMap(rawObs)
		if obs == nil {
			return NewConfigInvalidError(key+" must be an object", nil)
		}
		rawSel, hasSel := obs["subjectSelector"]
		if !hasSel || rawSel == nil {
			continue
		}
		selectors := asSlice(rawSel)
		if selectors == nil {
			return NewConfigInvalidError(key+".subjectSelector must be an array", nil)
		}
		for i, rawTag := range selectors {
			tag := strings.TrimSpace(asString(rawTag))
			if err := validateDefinedOutboundRef(fmt.Sprintf("%s.subjectSelector[%d]", key, i), tag, definedOutbounds, apiTag); err != nil {
				return err
			}
		}
	}
	return nil
}

func validatePatchedRouting(raw any, definedOutbounds map[string]struct{}, apiTag string) error {
	routing := asMap(raw)
	if routing == nil {
		return NewConfigInvalidError("routing section is required", nil)
	}

	definedBalancers := make(map[string]struct{})
	if rawBalancers, exists := routing["balancers"]; exists && rawBalancers != nil {
		balancers := asSlice(rawBalancers)
		if balancers == nil {
			return NewConfigInvalidError("routing.balancers must be an array", nil)
		}
		for i, item := range balancers {
			bal := asMap(item)
			if bal == nil {
				return NewConfigInvalidError(fmt.Sprintf("routing.balancers[%d] must be an object", i), nil)
			}
			balTag := strings.TrimSpace(asString(bal["tag"]))
			if balTag == "" {
				return NewConfigInvalidError(fmt.Sprintf("routing.balancers[%d].tag cannot be empty", i), nil)
			}
			if strings.EqualFold(balTag, apiTag) {
				return NewConfigInvalidError(fmt.Sprintf("routing.balancers[%d].tag cannot collide with api tag %q", i, apiTag), nil)
			}
			definedBalancers[balTag] = struct{}{}

			if fb := strings.TrimSpace(asString(bal["fallbackTag"])); fb != "" {
				if err := validateDefinedOutboundRef(fmt.Sprintf("routing.balancers[%d].fallbackTag", i), fb, definedOutbounds, apiTag); err != nil {
					return err
				}
			}

			rawSel, hasSel := bal["selector"]
			if !hasSel || rawSel == nil {
				return NewConfigInvalidError(fmt.Sprintf("routing.balancers[%d].selector is required", i), nil)
			}
			selectors := asSlice(rawSel)
			if len(selectors) == 0 {
				return NewConfigInvalidError(fmt.Sprintf("routing.balancers[%d].selector cannot be empty", i), nil)
			}
			for j, rawTag := range selectors {
				tag := strings.TrimSpace(asString(rawTag))
				if err := validateDefinedOutboundRef(fmt.Sprintf("routing.balancers[%d].selector[%d]", i, j), tag, definedOutbounds, apiTag); err != nil {
					return err
				}
			}
		}
	}

	rules := asSlice(routing["rules"])
	if len(rules) == 0 {
		return NewConfigInvalidError("routing.rules cannot be empty", nil)
	}

	rule0 := asMap(rules[0])
	if !isStrictAPIGuardRule(rule0, apiTag) {
		return NewConfigInvalidError("routing.rules[0] must be Rule 0 API Guard (inboundTag:[api] -> outboundTag:api)", nil)
	}

	for i, item := range rules {
		rule := asMap(item)
		if rule == nil {
			return NewConfigInvalidError(fmt.Sprintf("routing.rules[%d] must be an object", i), nil)
		}

		outTag := strings.TrimSpace(asString(rule["outboundTag"]))
		balTag := strings.TrimSpace(asString(rule["balancerTag"]))
		if outTag == "" && balTag == "" {
			return NewConfigInvalidError(fmt.Sprintf("routing.rules[%d] must specify outboundTag or balancerTag", i), nil)
		}
		if outTag != "" && balTag != "" {
			return NewConfigInvalidError(fmt.Sprintf("routing.rules[%d] cannot specify both outboundTag and balancerTag", i), nil)
		}

		if outTag != "" {
			// apiTag is permitted ONLY here when api.tag == apiTag.
			if outTag != apiTag {
				if _, ok := definedOutbounds[outTag]; !ok {
					return NewConfigInvalidError(fmt.Sprintf("routing.rules[%d].outboundTag references unknown outbound %q", i, outTag), nil)
				}
			}
		}
		if balTag != "" {
			if strings.EqualFold(balTag, apiTag) {
				return NewConfigInvalidError(fmt.Sprintf("routing.rules[%d].balancerTag cannot reference api tag %q", i, apiTag), nil)
			}
			if _, ok := definedBalancers[balTag]; !ok {
				return NewConfigInvalidError(fmt.Sprintf("routing.rules[%d].balancerTag references unknown balancer %q", i, balTag), nil)
			}
		}
	}

	return nil
}

func isStrictAPIGuardRule(rule map[string]any, apiTag string) bool {
	if rule == nil {
		return false
	}
	if !hasExactKeys(rule, "type", "inboundTag", "outboundTag") {
		return false
	}
	if !strings.EqualFold(strings.TrimSpace(asString(rule["type"])), "field") {
		return false
	}
	if strings.TrimSpace(asString(rule["outboundTag"])) != apiTag {
		return false
	}
	inTags := asSlice(rule["inboundTag"])
	if len(inTags) != 1 || strings.TrimSpace(asString(inTags[0])) != apiTag {
		return false
	}
	return true
}

func validateDefinedOutboundRef(field, tag string, definedOutbounds map[string]struct{}, apiTag string) error {
	if tag == "" {
		return NewConfigInvalidError(field+" cannot be empty", nil)
	}
	if strings.EqualFold(tag, apiTag) {
		return NewConfigInvalidError(fmt.Sprintf("%s cannot reference api tag %q", field, apiTag), nil)
	}
	if _, ok := definedOutbounds[tag]; !ok {
		return NewConfigInvalidError(fmt.Sprintf("%s references unknown outbound %q", field, tag), nil)
	}
	return nil
}

func extractPortValue(v any) (int64, bool) {
	switch n := v.(type) {
	case int:
		return int64(n), true
	case int64:
		return n, true
	case float64:
		if float64(int64(n)) != n {
			return 0, false
		}
		return int64(n), true
	case json.Number:
		parsed, err := n.Int64()
		return parsed, err == nil
	default:
		return 0, false
	}
}
