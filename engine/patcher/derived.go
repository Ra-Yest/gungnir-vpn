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

	clearTunFDEnv(clone)

	if rawInbounds, exists := clone["inbounds"]; exists && rawInbounds != nil {
		filtered, err := filterObjectSlice(rawInbounds, "inbounds", isTunInbound)
		if err != nil {
			return nil, err
		}
		clone["inbounds"] = filtered
	}

	if rawRouting, exists := clone["routing"]; exists && rawRouting != nil {
		routing := asMap(rawRouting)
		if routing == nil {
			return nil, NewConfigInvalidError("routing must be an object", nil)
		}
		if rawRules, hasRules := routing["rules"]; hasRules && rawRules != nil {
			filtered, err := filterObjectSlice(rawRules, "routing.rules", isAPIRoutingRule)
			if err != nil {
				return nil, err
			}
			routing["rules"] = filtered
		}
	}

	return clone, nil
}

func filterObjectSlice(raw any, fieldName string, exclude func(map[string]any) bool) ([]any, error) {
	items := asSlice(raw)
	if items == nil {
		return nil, NewConfigInvalidError(fieldName+" must be an array", nil)
	}
	filtered := make([]any, 0, len(items))
	for i, item := range items {
		obj := asMap(item)
		if obj == nil {
			return nil, NewConfigInvalidError(fmt.Sprintf("%s[%d] must be an object", fieldName, i), nil)
		}
		if exclude(obj) {
			continue
		}
		filtered = append(filtered, obj)
	}
	return filtered, nil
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
