package patcher

import (
	"fmt"

	"github.com/Ra-Yest/gungnir-vpn/engine/libxray"
)

// AllocatePorts requests all ephemeral loopback ports (probe, metrics, api, and
// optionally systemProxy) in a single GetFreePorts call while always excluding
// reserved ports 10808 and 10809 alongside caller exclusions.
func AllocatePorts(adapter libxray.Adapter, exclude []int, needSysProxy bool) (AllocatedPorts, error) {
	if adapter == nil {
		return AllocatedPorts{}, NewConfigInvalidError("libxray adapter is required for port allocation", nil)
	}

	count := 3
	if needSysProxy {
		count = 4
	}

	mergedExclude, excludedSet := mergeExcludedPorts(exclude)
	ports, err := adapter.GetFreePorts(count, mergedExclude)
	if err != nil {
		return AllocatedPorts{}, NewConfigInvalidError("getFreePorts failed", err)
	}
	if len(ports) < count {
		return AllocatedPorts{}, NewConfigInvalidError(
			fmt.Sprintf("getFreePorts returned %d ports, expected %d", len(ports), count),
			nil,
		)
	}

	allocated := AllocatedPorts{
		Probe:   ports[0],
		Metrics: ports[1],
		API:     ports[2],
	}
	if needSysProxy {
		allocated.SystemProxy = ports[3]
	}

	if err := validateAllocatedPorts(allocated, needSysProxy, excludedSet); err != nil {
		return AllocatedPorts{}, err
	}
	return allocated, nil
}

func mergeExcludedPorts(exclude []int) ([]int, map[int]struct{}) {
	excludedSet := make(map[int]struct{}, len(exclude)+2)
	merged := make([]int, 0, len(exclude)+2)

	addPort := func(p int) {
		if p <= 0 || p > 65535 {
			return
		}
		if _, exists := excludedSet[p]; exists {
			return
		}
		excludedSet[p] = struct{}{}
		merged = append(merged, p)
	}

	addPort(ReservedPortSocks)
	addPort(ReservedPortHTTP)
	for _, p := range exclude {
		addPort(p)
	}
	return merged, excludedSet
}

func validateAllocatedPorts(ports AllocatedPorts, needSysProxy bool, excludedSet map[int]struct{}) error {
	named := []struct {
		name string
		port int
	}{
		{name: "probe", port: ports.Probe},
		{name: "metrics", port: ports.Metrics},
		{name: "api", port: ports.API},
	}
	if needSysProxy {
		named = append(named, struct {
			name string
			port int
		}{name: "systemProxy", port: ports.SystemProxy})
	}

	seen := make(map[int]string, len(named))
	for _, item := range named {
		if item.port <= 0 || item.port > 65535 {
			return NewConfigInvalidError(fmt.Sprintf("invalid %s port %d", item.name, item.port), nil)
		}
		if item.port == ReservedPortSocks || item.port == ReservedPortHTTP {
			return NewConfigInvalidError(fmt.Sprintf("%s port %d uses forbidden reserved port", item.name, item.port), nil)
		}
		if _, excluded := excludedSet[item.port]; excluded {
			return NewConfigInvalidError(fmt.Sprintf("%s port %d is in excludePorts", item.name, item.port), nil)
		}
		if prev, dup := seen[item.port]; dup {
			return NewConfigInvalidError(fmt.Sprintf("duplicate port %d assigned to %s and %s", item.port, prev, item.name), nil)
		}
		seen[item.port] = item.name
	}
	return nil
}
