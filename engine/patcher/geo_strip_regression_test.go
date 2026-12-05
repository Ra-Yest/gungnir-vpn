package patcher

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
)

func TestPatchStripsGeositeAndGeoipWhenDataFilesMissing(t *testing.T) {
	rawCfg := `{
		"dns": {
			"hosts": {
				"geosite:category-ads-all": "127.0.0.1",
				"dns.google": "8.8.8.8"
			},
			"servers": [
				"1.1.1.1",
				{"address": "77.88.8.8", "domains": ["geosite:ru"], "expectIPs": ["geoip:ru"]},
				{"address": "8.8.4.4", "domains": ["geosite:google", "domain:example.org"], "expectIPs": ["geoip:us", "1.0.0.0/8"]}
			]
		},
		"outbounds": [
			{
				"tag": "proxy-1",
				"protocol": "vless",
				"settings": {
					"vnext": [{"address": "198.51.100.1", "port": 443, "users": [{"id": "11111111-1111-4111-8111-111111111111"}]}]
				}
			},
			{"tag": "direct", "protocol": "freedom"}
		],
		"routing": {
			"rules": [
				{"type": "field", "domain": ["geosite:ru"], "outboundTag": "direct"},
				{"type": "field", "ip": ["geoip:private"], "outboundTag": "direct"},
				{"type": "field", "domain": ["geosite:cn", "domain:yandex.ru"], "outboundTag": "direct"}
			]
		}
	}`

	p := New(libxray.NewFakeAdapter())
	res, err := p.Patch([]byte(rawCfg), PatchOptions{
		Mode: enginev1.ConnectionMode_CONNECTION_MODE_VPN,
		Rules: &enginev1.RulesConfig{
			DirectRuPresetEnabled: true,
		},
	})
	if err != nil {
		t.Fatalf("Patch failed: %v", err)
	}

	outStr := string(res.ConfigJSON)
	if strings.Contains(outStr, "geosite:") {
		t.Fatalf("expected all geosite: references to be stripped when geosite.dat is absent, got:\n%s", outStr)
	}
	if strings.Contains(outStr, "geoip:") {
		t.Fatalf("expected all geoip: references to be stripped when geoip.dat is absent, got:\n%s", outStr)
	}
	if !strings.Contains(outStr, `"domain:ru"`) || !strings.Contains(outStr, `"domain:yandex.ru"`) {
		t.Fatalf("expected non-geosite domain rules to be preserved, got:\n%s", outStr)
	}

	// Idempotency check.
	res2, err := p.Patch(res.ConfigJSON, PatchOptions{
		Mode:       enginev1.ConnectionMode_CONNECTION_MODE_VPN,
		FixedPorts: &res.Ports,
		ProbeAuth:  &res.ProbeAuth,
		Rules: &enginev1.RulesConfig{
			DirectRuPresetEnabled: true,
		},
	})
	if err != nil {
		t.Fatalf("re-Patch failed: %v", err)
	}
	if string(res.ConfigJSON) != string(res2.ConfigJSON) {
		t.Fatalf("Patch is not idempotent after geo stripping")
	}

	// When GeoDir actually contains geosite.dat and geoip.dat, keep them.
	geoDir := t.TempDir()
	if err := os.WriteFile(filepath.Join(geoDir, "geosite.dat"), []byte("stub"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(geoDir, "geoip.dat"), []byte("stub"), 0o600); err != nil {
		t.Fatal(err)
	}
	resWithGeo, err := p.Patch([]byte(rawCfg), PatchOptions{
		Mode:   enginev1.ConnectionMode_CONNECTION_MODE_VPN,
		GeoDir: geoDir,
	})
	if err != nil {
		t.Fatalf("Patch with GeoDir failed: %v", err)
	}
	if !strings.Contains(string(resWithGeo.ConfigJSON), "geosite:ru") || !strings.Contains(string(resWithGeo.ConfigJSON), "geoip:private") {
		t.Fatalf("expected geosite:/geoip: to be preserved when .dat files exist in GeoDir")
	}
}
