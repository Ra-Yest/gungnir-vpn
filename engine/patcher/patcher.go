package patcher

import (
	"bytes"
	"encoding/json"

	"github.com/Ra-Yest/gungnir-vpn/engine/libxray"
)

// PatchResult contains the patched Xray configuration, the trimmed testXray copy,
// and the resolved runtime metadata (ports, probe credentials, and utility tags).
type PatchResult struct {
	Config         map[string]any   `json:"config"`
	TestXrayConfig map[string]any   `json:"testXrayConfig"`
	Ports          AllocatedPorts   `json:"ports"`
	ProbeAuth      ProbeCredentials `json:"probeAuth"`
	UtilityTags    UtilityTags      `json:"utilityTags"`
}

// Patch orchestrates non-destructive Xray config patching without mutating raw:
// deep clone -> single port allocation -> ApplyEnvironment -> ApplyRouting ->
// ValidatePatched -> BuildTestXrayCopy.
func Patch(raw map[string]any, adapter libxray.Adapter, opts Options) (*PatchResult, error) {
	if raw == nil {
		return nil, NewConfigInvalidError("raw config cannot be nil", nil)
	}
	platform, err := opts.effectivePlatform()
	if err != nil {
		return nil, err
	}
	mode, err := effectiveMode(opts)
	if err != nil {
		return nil, err
	}
	if _, err := validateXrayMode(platform, mode); err != nil {
		return nil, err
	}
	if err := validateStubRemarks(raw); err != nil {
		return nil, err
	}

	cloned := DeepCloneMap(raw)

	var ports AllocatedPorts
	if opts.Ports != nil {
		_, excludedSet := mergeExcludedPorts(opts.ExcludePorts)
		if err := validateAllocatedPorts(*opts.Ports, opts.Settings.SystemProxyOnly, excludedSet); err != nil {
			return nil, err
		}
		ports = *opts.Ports
	} else {
		var err error
		ports, err = AllocatePorts(adapter, opts.ExcludePorts, opts.Settings.SystemProxyOnly)
		if err != nil {
			return nil, err
		}
	}

	creds, err := resolveProbeCredentials(ProbeCredentials{}, opts.ProbeAuth)
	if err != nil {
		return nil, err
	}

	tags, err := ApplyEnvironment(cloned, opts, ports, creds)
	if err != nil {
		return nil, err
	}
	if err := ApplyRouting(cloned, opts, tags); err != nil {
		return nil, err
	}
	if err := ValidatePatched(cloned); err != nil {
		return nil, err
	}
	testCopy, err := BuildTestXrayCopy(cloned)
	if err != nil {
		return nil, err
	}

	return &PatchResult{
		Config:         cloned,
		TestXrayConfig: testCopy,
		Ports:          ports,
		ProbeAuth:      creds,
		UtilityTags:    tags,
	}, nil
}

// PatchJSON decodes rawJSON into a generic map and runs Patch.
func PatchJSON(rawJSON []byte, adapter libxray.Adapter, opts Options) (*PatchResult, error) {
	trimmed := bytes.TrimSpace(bytes.TrimPrefix(rawJSON, []byte{0xEF, 0xBB, 0xBF}))
	if len(trimmed) == 0 {
		return nil, NewConfigInvalidError("raw config JSON cannot be empty", nil)
	}
	if trimmed[0] != '{' {
		return nil, NewConfigInvalidError("raw config JSON must be a JSON object", nil)
	}
	var raw map[string]any
	if err := json.Unmarshal(trimmed, &raw); err != nil || raw == nil {
		return nil, NewConfigInvalidError("invalid raw config JSON", err)
	}
	return Patch(raw, adapter, opts)
}
