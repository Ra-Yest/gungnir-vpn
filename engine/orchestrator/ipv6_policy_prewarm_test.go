package orchestrator_test

import (
	"context"
	"encoding/json"
	"slices"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
)

func TestPrewarmKeyAndPatchedConfigChangeWithIpv6Policy(t *testing.T) {
	raw := []byte(testVlessConfigA)
	mode := enginev1.ConnectionMode_CONNECTION_MODE_VPN

	sUnspecified := orchestrator.DefaultSettings()
	sUnspecified.Ipv6Policy = enginev1.Ipv6Policy_IPV6_POLICY_UNSPECIFIED

	sBlock := orchestrator.DefaultSettings()
	sBlock.Ipv6Policy = enginev1.Ipv6Policy_IPV6_POLICY_BLOCK

	sDirect := orchestrator.DefaultSettings()
	sDirect.Ipv6Policy = enginev1.Ipv6Policy_IPV6_POLICY_DIRECT

	sTunnel := orchestrator.DefaultSettings()
	sTunnel.Ipv6Policy = enginev1.Ipv6Policy_IPV6_POLICY_ROUTE_VIA_TUN

	kUnspecified := orchestrator.ComputePrewarmKey(raw, sUnspecified, mode, "proxy-de")
	kBlock := orchestrator.ComputePrewarmKey(raw, sBlock, mode, "proxy-de")
	kDirect := orchestrator.ComputePrewarmKey(raw, sDirect, mode, "proxy-de")
	kTunnel := orchestrator.ComputePrewarmKey(raw, sTunnel, mode, "proxy-de")

	if kUnspecified == kDirect || kUnspecified == kTunnel {
		t.Fatalf("expected UNSPECIFIED prewarm key to differ from DIRECT/ROUTE_VIA_TUN, got %q", kUnspecified)
	}
	if kBlock == kDirect || kBlock == kTunnel || kDirect == kTunnel {
		t.Fatalf("expected distinct prewarm keys for BLOCK/DIRECT/ROUTE_VIA_TUN, got block=%s direct=%s tunnel=%s", kBlock, kDirect, kTunnel)
	}

	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	entryA, _ := seedTwoServers(t, ss, fake)
	runner := orchestrator.NewInProcRunner(fake)

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithCoreRunner(runner),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(context.Context, orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 12}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	// 1. Connect under default IPV6_POLICY_BLOCK.
	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{EntryId: entryA}); err != nil {
		t.Fatalf("Connect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	artBlock, ok := actor.PrewarmCache().Get(kBlock)
	if !ok || artBlock.PatchResult == nil {
		t.Fatalf("expected prewarm artifact for BLOCK key %s", kBlock)
	}
	if got := artBlock.PatchResult.Config["dns"].(map[string]any)["queryStrategy"]; got != "UseIPv4" {
		t.Fatalf("BLOCK config dns.queryStrategy = %v, want UseIPv4", got)
	}

	trBlock, err := actor.TestRoute(context.Background(), &enginev1.TestRouteRequest{Ip: "2001:db8::1"})
	if err != nil || trBlock.GetViaVpn() || trBlock.GetOutboundTag() != patcher.DefaultBlockTag {
		t.Fatalf("expected IPv6 TestRoute to hit %q under BLOCK, got %+v err=%v", patcher.DefaultBlockTag, trBlock, err)
	}

	// 2. Switch to IPV6_POLICY_DIRECT -> new prewarm entry + new patched config.
	if _, hot, err := actor.SetSettings(context.Background(), sDirect); err != nil || !hot {
		t.Fatalf("SetSettings(DIRECT): hot=%v err=%v", hot, err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	artDirect, ok := actor.PrewarmCache().Get(kDirect)
	if !ok || artDirect.PatchResult == nil {
		t.Fatalf("expected prewarm artifact for DIRECT key %s", kDirect)
	}
	if got := artDirect.PatchResult.Config["dns"].(map[string]any)["queryStrategy"]; got != "UseIP" {
		t.Fatalf("DIRECT config dns.queryStrategy = %v, want UseIP", got)
	}
	if string(artDirect.PatchResult.ConfigJSON) == string(artBlock.PatchResult.ConfigJSON) {
		t.Fatalf("expected DIRECT patched config to differ from BLOCK patched config")
	}

	trDirect, err := actor.TestRoute(context.Background(), &enginev1.TestRouteRequest{Ip: "2001:db8::1"})
	if err != nil || !trDirect.GetViaVpn() {
		t.Fatalf("expected IPv6 TestRoute via VPN under DIRECT, got %+v err=%v", trDirect, err)
	}

	// 3. Switch to IPV6_POLICY_ROUTE_VIA_TUN -> new prewarm entry + IPv6 TUN route.
	if _, hot, err := actor.SetSettings(context.Background(), sTunnel); err != nil || !hot {
		t.Fatalf("SetSettings(ROUTE_VIA_TUN): hot=%v err=%v", hot, err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	artTunnel, ok := actor.PrewarmCache().Get(kTunnel)
	if !ok || artTunnel.PatchResult == nil {
		t.Fatalf("expected prewarm artifact for ROUTE_VIA_TUN key %s", kTunnel)
	}
	tunSettings := artTunnel.PatchResult.Config["inbounds"].([]any)[0].(map[string]any)["settings"].(map[string]any)
	var routes []string
	for _, r := range tunSettings["autoSystemRoutingTable"].([]any) {
		routes = append(routes, r.(string))
	}
	if !slices.Contains(routes, "::/0") {
		t.Fatalf("expected ::/0 in autoSystemRoutingTable under ROUTE_VIA_TUN, got %v", routes)
	}
	var loadedCfg map[string]any
	if err := json.Unmarshal(artTunnel.PatchResult.ConfigJSON, &loadedCfg); err != nil {
		t.Fatalf("unmarshal tunnel config: %v", err)
	}
}
