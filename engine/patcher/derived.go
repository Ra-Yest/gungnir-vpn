package patcher

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/Ra-Yest/gungnir-vpn/engine/libxray"
)

// BuildTestXrayCopy returns a deep-cloned trimmed copy of a patched config suitable
// for libXray.TestXray: strips tun inbound, api, metrics, env["xray.tun.fd"],
// and any routing rules referencing api (Rule 12).
func BuildTestXrayCopy(patched map[string]any) (map[string]any, error) {
	if patched == nil {
		return nil, NewConfigInvalidError("patched config cannot be nil", nil)
	}

	clone := DeepCloneMap(patched)
	delete(clone, "api")
	delete(clone, "metrics")

	if envMap := asMap(clone["env"]); envMap != nil {
		delete(envMap, "xray.tun.fd")
		if len(envMap) == 0 {
			delete(clone, "env")
		}
	}

	if rawInbounds, exists := clone["inbounds"]; exists && rawInbounds != nil {
		inbounds := asSlice(rawInbounds)
		if inbounds == nil {
			return nil, NewConfigInvalidError("inbounds must be an array", nil)
		}
		filtered := make([]any, 0, len(inbounds))
		for i, item := range inbounds {
			inb := asMap(item)
			if inb == nil {
				return nil, NewConfigInvalidError(fmt.Sprintf("inbounds[%d] must be an object", i), nil)
			}
			if isTunInbound(inb) {
				continue
			}
			filtered = append(filtered, inb)
		}
		clone["inbounds"] = filtered
	}

	if rawRouting, exists := clone["routing"]; exists && rawRouting != nil {
		routing := asMap(rawRouting)
		if routing == nil {
			return nil, NewConfigInvalidError("routing must be an object", nil)
		}
		if rawRules, hasRules := routing["rules"]; hasRules && rawRules != nil {
			rules := asSlice(rawRules)
			if rules == nil {
				return nil, NewConfigInvalidError("routing.rules must be an array", nil)
			}
			filtered := make([]any, 0, len(rules))
			for i, item := range rules {
				rule := asMap(item)
				if rule == nil {
					return nil, NewConfigInvalidError(fmt.Sprintf("routing.rules[%d] must be an object", i), nil)
				}
				if isAPIRoutingRule(rule) {
					continue
				}
				filtered = append(filtered, rule)
			}
			routing["rules"] = filtered
		}
	}

	return clone, nil
}

// RunTestXray enforces the libXray lifecycle-lock (GetXrayState must be false)
// and validates the trimmed copy via adapter.TestXray.
func RunTestXray(adapter libxray.Adapter, patched map[string]any) error {
	if adapter == nil {
		return NewConfigInvalidError("libxray adapter is required for testXray", nil)
	}

	running, err := adapter.GetXrayState()
	if err != nil {
		return fmt.Errorf("check xray state: %w", err)
	}
	if running {
		return ErrLifecycleLocked
	}

	trimmed, err := BuildTestXrayCopy(patched)
	if err != nil {
		return err
	}

	raw, err := json.Marshal(trimmed)
	if err != nil {
		return NewConfigInvalidError("marshal trimmed testXray config", err)
	}
	if err := adapter.TestXray(string(raw)); err != nil {
		return NewConfigInvalidError("testXray validation failed", err)
	}
	return nil
}

// BuildProbeConfig constructs a lightweight config clone for pingBatch containing
// only the target outbound and its full transitive dialerProxy chain, while
// stripping log, routing, dns, policy, inbounds, api, metrics, and metadata sections.
func BuildProbeConfig(raw map[string]any, targetTag string) (map[string]any, error) {
	if raw == nil {
		return nil, NewConfigInvalidError("raw config cannot be nil", nil)
	}
	targetTag = strings.TrimSpace(targetTag)
	if targetTag == "" {
		return nil, NewConfigInvalidError("target outbound tag cannot be empty", nil)
	}

	rawOutbounds := asSlice(raw["outbounds"])
	if rawOutbounds == nil {
		return nil, NewConfigInvalidError("config missing outbounds array", nil)
	}

	byTag := make(map[string]map[string]any, len(rawOutbounds))
	for i, item := range rawOutbounds {
		ob := asMap(item)
		if ob == nil {
			return nil, NewConfigInvalidError(fmt.Sprintf("outbounds[%d] must be an object", i), nil)
		}
		if tag := strings.TrimSpace(asString(ob["tag"])); tag != "" {
			if _, exists := byTag[tag]; !exists {
				byTag[tag] = ob
			}
		}
	}

	var chain []any
	visited := make(map[string]bool)
	currTag := targetTag
	for currTag != "" {
		if visited[currTag] {
			return nil, NewConfigInvalidError(fmt.Sprintf("circular dialerProxy reference at %q", currTag), nil)
		}
		ob, ok := byTag[currTag]
		if !ok {
			if len(chain) == 0 {
				return nil, NewConfigInvalidError(fmt.Sprintf("target outbound %q not found", currTag), nil)
			}
			return nil, NewConfigInvalidError(fmt.Sprintf("dialerProxy target %q not found", currTag), nil)
		}
		visited[currTag] = true
		chain = append(chain, DeepCloneMap(ob))
		currTag = extractDialerProxyTag(ob)
	}

	return map[string]any{
		"outbounds": chain,
	}, nil
}

func isTunInbound(inb map[string]any) bool {
	if strings.EqualFold(asString(inb["protocol"]), "tun") {
		return true
	}
	return strings.EqualFold(asString(inb["tag"]), TunInboundTag)
}

func isAPIRoutingRule(rule map[string]any) bool {
	if strings.EqualFold(asString(rule["outboundTag"]), APITag) {
		return true
	}
	for _, rawTag := range asSlice(rule["inboundTag"]) {
		if strings.EqualFold(asString(rawTag), APITag) {
			return true
		}
	}
	return false
}

func extractDialerProxyTag(ob map[string]any) string {
	stream := asMap(ob["streamSettings"])
	if stream == nil {
		return ""
	}
	sockopt := asMap(stream["sockopt"])
	if sockopt == nil {
		return ""
	}
	return strings.TrimSpace(asString(sockopt["dialerProxy"]))
}
