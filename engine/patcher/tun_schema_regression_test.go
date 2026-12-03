package patcher

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
)

func TestPatchedTunSettingsUseXray26119ArraySchema(t *testing.T) {
	raw := []byte(`{
		"outbounds": [
			{
				"tag": "proxy",
				"protocol": "vless",
				"settings": {
					"vnext": [
						{
							"address": "1.2.3.4",
							"port": 443,
							"users": [
								{
									"id": "11111111-1111-1111-1111-111111111111",
									"encryption": "none"
								}
							]
						}
					]
				},
				"streamSettings": {
					"network": "tcp",
					"security": "tls"
				}
			}
		]
	}`)

	p := New(nil)
	res, err := p.Patch(raw, PatchOptions{
		Mode: enginev1.ConnectionMode_CONNECTION_MODE_VPN,
		FixedPorts: &AllocatedPorts{
			ProbePort:   41011,
			MetricsPort: 41012,
			APIPort:     41013,
		},
	})
	if err != nil {
		t.Fatalf("Patch failed: %v", err)
	}

	var decoded map[string]any
	if err := json.Unmarshal(res.ConfigJSON, &decoded); err != nil {
		t.Fatalf("unmarshal patched config: %v", err)
	}
	inbounds := decoded["inbounds"].([]any)
	tun := inbounds[0].(map[string]any)
	settings := tun["settings"].(map[string]any)

	if _, ok := settings["gateway"].([]any); !ok {
		t.Fatalf("expected tun.settings.gateway to be JSON array for Xray 26.11.9, got %T (%v)", settings["gateway"], settings["gateway"])
	}
	if _, ok := settings["dns"].([]any); !ok {
		t.Fatalf("expected tun.settings.dns to be JSON array for Xray 26.11.9, got %T (%v)", settings["dns"], settings["dns"])
	}
	rt, ok := settings["autoSystemRoutingTable"].([]any)
	if !ok {
		t.Fatalf("expected tun.settings.autoSystemRoutingTable to be JSON array for Xray 26.11.9, got %T (%v)", settings["autoSystemRoutingTable"], settings["autoSystemRoutingTable"])
	}
	if !reflect.DeepEqual(extractStringOrSlice(rt), []string{"0.0.0.0/0"}) {
		t.Fatalf("unexpected autoSystemRoutingTable: %v", rt)
	}

	if runtime.GOOS == "windows" {
		xrayPath := filepath.Clean(filepath.Join("..", "..", "build", "installer", "dist", "staging", "bin", "xray.exe"))
		if _, statErr := os.Stat(xrayPath); statErr == nil {
			cfgPath := filepath.Join(t.TempDir(), "patched-config.json")
			if writeErr := os.WriteFile(cfgPath, res.ConfigJSON, 0o600); writeErr != nil {
				t.Fatalf("write patched config: %v", writeErr)
			}
			cmd := exec.Command(xrayPath, "run", "-test", "-config", cfgPath)
			out, runErr := cmd.CombinedOutput()
			if runErr != nil {
				t.Fatalf("xray.exe run -test rejected patched config: %v\noutput:\n%s", runErr, string(out))
			}
		}
	}
}
