package patcher

import (
	"context"
	"encoding/json"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
)

func TestManualVLESSPatchAndTrimmedProbe(t *testing.T) {
	entry, err := subscription.ParseVLESSLink("vless://11111111-2222-4333-8444-555555555555@example.com:443?security=reality&pbk=public&sid=abcd&sni=site.example&type=ws&path=%2Fws", "Manual")
	if err != nil {
		t.Fatal(err)
	}
	fake := libxray.NewFakeAdapter()
	res, err := New(fake).Patch(entry.RawJSON, PatchOptions{Mode: enginev1.ConnectionMode_CONNECTION_MODE_VPN})
	if err != nil {
		t.Fatal(err)
	}
	if err := fake.TestXray(context.Background(), string(res.TrimmedTestJSON)); err != nil {
		t.Fatal(err)
	}
	var trimmed map[string]any
	if err := json.Unmarshal(res.TrimmedTestJSON, &trimmed); err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{"api", "metrics"} {
		if _, ok := trimmed[key]; ok {
			t.Fatalf("trimmed config retains %s", key)
		}
	}
	if _, err := BuildProbeConfig(entry.RawJSON, "proxy"); err != nil {
		t.Fatal(err)
	}
}
