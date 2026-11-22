package subscription

import (
	"strings"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

func classifyEntry(cfg map[string]any, remarks string) (rpc.ServerEntryKind, string) {
	if reason := detectStubReason(cfg, remarks); reason != "" {
		return rpc.ServerEntryKindStub, reason
	}
	if hasBalancers(cfg) {
		return rpc.ServerEntryKindPool, ""
	}
	return rpc.ServerEntryKindSingle, ""
}

func hasBalancers(cfg map[string]any) bool {
	routing := asMap(cfg["routing"])
	if routing == nil {
		return false
	}
	return len(asSlice(routing["balancers"])) > 0
}

func detectStubReason(cfg map[string]any, remarks string) string {
	for _, rawOb := range asSlice(cfg["outbounds"]) {
		ob := asMap(rawOb)
		if ob == nil {
			continue
		}
		proto := strings.ToLower(strings.TrimSpace(asString(ob["protocol"])))
		if proto == "" || isUtilityProtocol(proto) {
			continue
		}
		settings := asMap(ob["settings"])
		if settings == nil {
			continue
		}

		if reason := inspectEndpointList(asSlice(settings["vnext"])); reason != "" {
			return reason
		}
		if reason := inspectEndpointList(asSlice(settings["servers"])); reason != "" {
			return reason
		}
		if reason := inspectDirectEndpoint(settings); reason != "" {
			return reason
		}
	}

	lowerRemarks := strings.ToLower(strings.TrimSpace(remarks))
	for _, phrase := range stubRemarksPhrases {
		if strings.Contains(lowerRemarks, phrase) {
			return "remarks heuristic: " + phrase
		}
	}
	return ""
}

func inspectEndpointList(list []any) string {
	for _, rawItem := range list {
		item := asMap(rawItem)
		if item == nil {
			continue
		}
		if reason := inspectDirectEndpoint(item); reason != "" {
			return reason
		}
		for _, rawUser := range asSlice(item["users"]) {
			user := asMap(rawUser)
			if user == nil {
				continue
			}
			if strings.EqualFold(strings.TrimSpace(asString(user["id"])), zeroUUID) {
				return "zero uuid"
			}
			if strings.EqualFold(strings.TrimSpace(asString(user["password"])), zeroUUID) {
				return "zero uuid"
			}
		}
	}
	return ""
}

func inspectDirectEndpoint(obj map[string]any) string {
	addr := strings.TrimSpace(asString(obj["address"]))
	port, hasPort := asInt64(obj["port"])
	if addr == "0.0.0.0" {
		if hasPort && port == 1 {
			return "address 0.0.0.0:1"
		}
		return "address 0.0.0.0"
	}
	if hasPort && port == 1 && addr != "" {
		return "port 1 stub"
	}
	if strings.EqualFold(strings.TrimSpace(asString(obj["id"])), zeroUUID) {
		return "zero uuid"
	}
	if strings.EqualFold(strings.TrimSpace(asString(obj["password"])), zeroUUID) {
		return "zero uuid"
	}
	return ""
}
