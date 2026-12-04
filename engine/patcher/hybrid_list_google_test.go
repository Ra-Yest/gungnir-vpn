package patcher_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
)

func TestHybridModeIncludesListGoogleAndKeepsItReadOnly(t *testing.T) {
	if !patcher.IsBaseFlowsealList(patcher.FlowsealListGoogleRelPath) {
		t.Fatalf("expected %s to be marked read-only base list", patcher.FlowsealListGoogleRelPath)
	}
	if patcher.IsWritableFlowsealList(patcher.FlowsealListGoogleRelPath) {
		t.Fatalf("expected %s not to be writable", patcher.FlowsealListGoogleRelPath)
	}

	zapDir := t.TempDir()
	listsDir := filepath.Join(zapDir, "lists")
	if err := os.MkdirAll(listsDir, 0o755); err != nil {
		t.Fatalf("mkdir lists: %v", err)
	}
	if err := os.WriteFile(filepath.Join(zapDir, filepath.FromSlash(patcher.FlowsealListGeneralRelPath)), []byte("discord.com\n"), 0o644); err != nil {
		t.Fatalf("write list-general.txt: %v", err)
	}
	if err := os.WriteFile(filepath.Join(zapDir, filepath.FromSlash(patcher.FlowsealListGoogleRelPath)), []byte("youtube.com\nyoutu.be\n"), 0o644); err != nil {
		t.Fatalf("write list-google.txt: %v", err)
	}

	const rawCfg = `{
		"outbounds": [
			{
				"tag": "proxy-de",
				"protocol": "vless",
				"settings": {
					"vnext": [{"address": "203.0.113.55", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000009"}]}]
				}
			}
		]
	}`

	p := patcher.New(libxray.NewFakeAdapter())
	res, err := p.Patch([]byte(rawCfg), patcher.PatchOptions{
		Mode:      enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
		ZapretDir: zapDir,
	})
	if err != nil {
		t.Fatalf("Patch(HYBRID): %v", err)
	}

	var doc map[string]any
	if err := json.Unmarshal(res.ConfigJSON, &doc); err != nil {
		t.Fatalf("unmarshal patched config: %v", err)
	}
	routing, _ := doc["routing"].(map[string]any)
	rules, _ := routing["rules"].([]any)

	var directDomains []string
	for _, r := range rules {
		rm, ok := r.(map[string]any)
		if !ok {
			continue
		}
		if rm["outboundTag"] == patcher.DefaultDirectTag {
			if ds, ok := rm["domain"].([]any); ok {
				for _, d := range ds {
					if s, ok := d.(string); ok {
						directDomains = append(directDomains, s)
					}
				}
			}
		}
	}

	for _, want := range []string{"domain:discord.com", "domain:youtube.com", "domain:youtu.be"} {
		if !slices.Contains(directDomains, want) {
			t.Fatalf("expected %q in Hybrid direct routing domains, got %v", want, directDomains)
		}
	}
}
