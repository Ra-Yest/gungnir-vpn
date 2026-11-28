package orchestrator_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
)

type capturingCoreRunner struct {
	mu      sync.Mutex
	running bool
	lastCfg orchestrator.CoreStartConfig
	exited  chan orchestrator.CoreExitInfo
}

func (r *capturingCoreRunner) Start(_ context.Context, cfg orchestrator.CoreStartConfig) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.running = true
	r.lastCfg = cfg
	r.exited = make(chan orchestrator.CoreExitInfo, 1)
	return nil
}

func (r *capturingCoreRunner) Stop(_ context.Context) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.running = false
	return nil
}

func (r *capturingCoreRunner) IsRunning() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running
}

func (r *capturingCoreRunner) Exited() <-chan orchestrator.CoreExitInfo {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.exited
}

func (r *capturingCoreRunner) lastStartCfg() orchestrator.CoreStartConfig {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.lastCfg
}

func TestActorInvalidatePrewarmForcesHybridListReload(t *testing.T) {
	ctx := context.Background()
	tmp := t.TempDir()
	zapretDir := filepath.Join(tmp, "zapret")
	listsDir := filepath.Join(zapretDir, "lists")
	if err := os.MkdirAll(listsDir, 0o755); err != nil {
		t.Fatalf("mkdir lists: %v", err)
	}
	userListPath := filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealListGeneralUserRelPath))
	if err := os.WriteFile(userListPath, []byte("initial-hybrid.example\n"), 0o644); err != nil {
		t.Fatalf("write initial user list: %v", err)
	}

	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	parser := subscription.NewParser(fake)
	rawCfg := `{"remarks":"Node-1","outbounds":[{"tag":"proxy-1","protocol":"vless","settings":{"vnext":[{"address":"203.0.113.10","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000009"}]}]}}]}`
	parsed, err := parser.Parse(ctx, subscription.ParseInput{
		SubscriptionID:        "sub-prewarm-inv",
		StatusCode:            http.StatusOK,
		Headers:               http.Header{"Profile-Title": {"Prewarm"}},
		Body:                  []byte("[" + rawCfg + "]"),
		FallbackServerNowUnix: 1795608000,
	})
	if err != nil {
		t.Fatalf("parser.Parse: %v", err)
	}
	if err := ss.SaveSubscription(ctx, store.StoredSubscription{
		ID:           "sub-prewarm-inv",
		URLSecretRef: "sub:sub-prewarm-inv",
		XHWID:        "WIN-11223344-5566=7788-ABCDEF12",
	}, parsed); err != nil {
		t.Fatalf("SaveSubscription: %v", err)
	}
	entryID := parsed.Entries[0].EntryID

	runner := &capturingCoreRunner{}
	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
		orchestrator.WithCoreRunner(runner),
		orchestrator.WithZapretDir(zapretDir),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(context.Context, orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, LatencyMs: 10, FirstByteAt: time.Now()}
		})),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	// Connect #1 via Probing -> populates PrewarmCache with initial-hybrid.example.
	if _, err := actor.Connect(ctx, &enginev1.ConnectRequest{
		EntryId: entryID,
		Mode:    enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
	}); err != nil {
		t.Fatalf("Connect #1: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 3*time.Second)

	if actor.PrewarmCache().Len() == 0 {
		t.Fatal("expected PrewarmCache to be populated after Connect #1")
	}
	cfg1 := runner.lastStartCfg().ConfigJSON
	if !strings.Contains(cfg1, "initial-hybrid.example") {
		t.Fatalf("expected ConfigJSON #1 to include initial-hybrid.example, got: %s", cfg1)
	}

	if _, err := actor.Disconnect(ctx); err != nil {
		t.Fatalf("Disconnect: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_IDLE, 3*time.Second)

	// Update list-general-user.txt on disk and invalidate PrewarmCache.
	if err := os.WriteFile(userListPath, []byte("updated-hybrid.example\n"), 0o644); err != nil {
		t.Fatalf("update user list: %v", err)
	}
	actor.InvalidatePrewarm()
	if actor.PrewarmCache().Len() != 0 {
		t.Fatalf("expected PrewarmCache.Len() == 0 after InvalidatePrewarm, got %d", actor.PrewarmCache().Len())
	}

	// Reconnect in Hybrid mode MUST re-patch and pick up updated-hybrid.example.
	if _, err := actor.Connect(ctx, &enginev1.ConnectRequest{
		EntryId: entryID,
		Mode:    enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
	}); err != nil {
		t.Fatalf("Connect #2: %v", err)
	}
	waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 3*time.Second)

	cfg2 := runner.lastStartCfg().ConfigJSON
	if !strings.Contains(cfg2, "updated-hybrid.example") || strings.Contains(cfg2, "initial-hybrid.example") {
		t.Fatalf("expected ConfigJSON #2 to reflect updated user list after InvalidatePrewarm, got: %s", cfg2)
	}
}
