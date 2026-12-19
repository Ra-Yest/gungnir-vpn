package orchestrator_test

import (
	"context"
	"errors"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
)

type failingZapretHooks struct {
	err error
}

func (z *failingZapretHooks) StartForMode(context.Context, enginev1.ConnectionMode, *patcher.PatchResult) error {
	return z.err
}

func (z *failingZapretHooks) Stop(context.Context) error { return nil }

func (z *failingZapretHooks) Status(context.Context) *enginev1.ZapretStatus {
	return &enginev1.ZapretStatus{Installed: true}
}

type healthRecordingHooks struct {
	recordingZapretHooks
	checks int
}

func (z *healthRecordingHooks) CheckStrategy() {
	z.mu.Lock()
	defer z.mu.Unlock()
	z.checks++
}

func TestActorLiveModeSwitchingBetweenZapretHybridAndVPN(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	_, _ = seedTwoServers(t, ss, fake)
	runner := orchestrator.NewInProcRunner(fake)
	zapretHooks := &healthRecordingHooks{}

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithCoreRunner(runner),
		orchestrator.WithZapretHooks(zapretHooks),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	// 1. Connect in Zapret mode (no Xray core started, activeEntryID empty).
	if _, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
		Mode: enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET,
	}); err != nil {
		t.Fatalf("Connect(ZAPRET): %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)

	// 2. Live switch Zapret -> Hybrid MUST resolve a server, start Xray, and invoke StartForMode(HYBRID).
	hybridSettings := orchestrator.DefaultSettings()
	hybridSettings.DefaultMode = enginev1.ConnectionMode_CONNECTION_MODE_HYBRID
	if _, hot, err := actor.SetSettings(context.Background(), hybridSettings); err != nil || !hot {
		t.Fatalf("SetSettings(HYBRID): hot=%v err=%v", hot, err)
	}
	verifiedHybrid := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	if verifiedHybrid.GetMode() != enginev1.ConnectionMode_CONNECTION_MODE_HYBRID {
		t.Fatalf("expected HYBRID mode after live switch, got %v", verifiedHybrid.GetMode())
	}
	if !runner.IsRunning() {
		t.Fatal("expected Xray runner to start when switching Zapret -> Hybrid")
	}

	// 3. Live switch Hybrid -> Zapret MUST stop Xray and keep Zapret running in ZAPRET mode.
	zapretSettings := orchestrator.DefaultSettings()
	zapretSettings.DefaultMode = enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET
	if _, hot, err := actor.SetSettings(context.Background(), zapretSettings); err != nil || !hot {
		t.Fatalf("SetSettings(ZAPRET): hot=%v err=%v", hot, err)
	}
	verifiedZapret := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	if verifiedZapret.GetMode() != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
		t.Fatalf("expected ZAPRET mode after live switch, got %v", verifiedZapret.GetMode())
	}
	if runner.IsRunning() {
		t.Fatal("expected Xray runner to be stopped after Hybrid -> Zapret")
	}

	// 4. Live switch Zapret -> VPN MUST stop Zapret and start Xray in VPN mode.
	vpnSettings := orchestrator.DefaultSettings()
	vpnSettings.DefaultMode = enginev1.ConnectionMode_CONNECTION_MODE_VPN
	if _, hot, err := actor.SetSettings(context.Background(), vpnSettings); err != nil || !hot {
		t.Fatalf("SetSettings(VPN): hot=%v err=%v", hot, err)
	}
	verifiedVPN := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	if verifiedVPN.GetMode() != enginev1.ConnectionMode_CONNECTION_MODE_VPN {
		t.Fatalf("expected VPN mode after live switch, got %v", verifiedVPN.GetMode())
	}
	if !runner.IsRunning() {
		t.Fatal("expected Xray runner to start after Zapret -> VPN")
	}

	zapretHooks.mu.Lock()
	modes := append([]enginev1.ConnectionMode(nil), zapretHooks.startModes...)
	stops := zapretHooks.stopCount
	checks := zapretHooks.checks
	zapretHooks.mu.Unlock()
	if checks != 3 {
		t.Fatalf("expected checks for Zapret -> Hybrid -> Zapret, not VPN; got %d", checks)
	}

	if len(modes) < 3 ||
		modes[0] != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET ||
		modes[1] != enginev1.ConnectionMode_CONNECTION_MODE_HYBRID ||
		modes[2] != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
		t.Fatalf("unexpected ZapretHooks.StartForMode sequence: %v", modes)
	}
	if stops < 1 {
		t.Fatalf("expected ZapretHooks.Stop to be called when switching to VPN, got stops=%d", stops)
	}
}

func TestActorZapretModeStartFailureTransitionsToFaultNotStuckStarting(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	zapretHooks := &failingZapretHooks{err: errors.New("winws crashed on startup")}

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithZapretHooks(zapretHooks),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	status, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
		Mode: enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET,
	})
	if err == nil {
		t.Fatal("expected Connect(ZAPRET) to return error when Zapret start fails")
	}
	if status.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
		t.Fatalf("expected FAULT state (never stuck in Starting) on Zapret start failure, got %v", status.GetState())
	}

	if _, err := actor.ResetError(context.Background()); err != nil {
		t.Fatalf("ResetError from Fault: %v", err)
	}
	if snap, err := actor.Status(context.Background()); err != nil || snap.GetState() != enginev1.ConnectionState_CONNECTION_STATE_IDLE {
		t.Fatalf("expected IDLE after ResetError, got %+v err=%v", snap, err)
	}
}
