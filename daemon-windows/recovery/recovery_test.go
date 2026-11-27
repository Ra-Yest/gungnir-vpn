//go:build windows

package recovery

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
)

type fakeRunner struct {
	mu      sync.Mutex
	calls   []string
	handler func(name string, args ...string) (CommandResult, error)
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) (CommandResult, error) {
	f.mu.Lock()
	f.calls = append(f.calls, name+" "+strings.Join(args, " "))
	h := f.handler
	f.mu.Unlock()
	if h != nil {
		return h(name, args...)
	}
	return CommandResult{ExitCode: 0}, nil
}

func (f *fakeRunner) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.calls...)
}

func TestStartupCleanupAfterCrashAndCleanRestartIdempotency(t *testing.T) {
	stateDir := t.TempDir()
	runner := &fakeRunner{
		handler: func(name string, args ...string) (CommandResult, error) {
			// Simulate absent route entries returning Windows "Element not found."
			if name == "route" && len(args) > 1 && args[1] == "128.0.0.0" {
				return CommandResult{Stderr: "Element not found.", ExitCode: 1}, errors.New("exit status 1")
			}
			return CommandResult{ExitCode: 0}, nil
		},
	}

	mgr := NewManager(Config{
		StateDir: stateDir,
		Runner:   runner,
		InterfaceExists: func(_ context.Context, _ string) (bool, error) {
			return false, nil
		},
	})

	// 1. Clean initial startup: no dirty marker, no stale adapter -> zero cleanup commands.
	rep1, err := mgr.RunStartupCleanup(context.Background())
	if err != nil {
		t.Fatalf("initial RunStartupCleanup: %v", err)
	}
	if rep1.DirtyMarkerFound || rep1.Cleaned || len(rep1.CommandsRun) != 0 {
		t.Fatalf("expected clean startup without cleanup commands, got %+v", rep1)
	}
	if !mgr.IsDirty() {
		t.Fatal("expected active dirty marker after startup")
	}

	// 2. Simulate unexpected daemon crash (no MarkCleanShutdown) with leftover utun10 adapter.
	runner2 := &fakeRunner{handler: runner.handler}
	stalePresent := true
	mgrAfterCrash := NewManager(Config{
		StateDir: stateDir,
		Runner:   runner2,
		InterfaceExists: func(_ context.Context, name string) (bool, error) {
			if name != "utun10" {
				return false, nil
			}
			return stalePresent, nil
		},
	})

	rep2, err := mgrAfterCrash.RunStartupCleanup(context.Background())
	if err != nil {
		t.Fatalf("crash recovery RunStartupCleanup: %v", err)
	}
	if !rep2.DirtyMarkerFound || !rep2.StaleAdapterFound || !rep2.Cleaned {
		t.Fatalf("expected crash recovery to detect dirty marker and stale adapter, got %+v", rep2)
	}
	if len(rep2.CommandsRun) < 5 {
		t.Fatalf("expected route + netsh cleanup commands, got %v", rep2.CommandsRun)
	}

	// 3. Repeat recovery call is idempotent even when routes/adapter already gone.
	stalePresent = false
	rep3, err := mgrAfterCrash.RunStartupCleanup(context.Background())
	if err != nil {
		t.Fatalf("idempotent repeat RunStartupCleanup: %v", err)
	}
	if !rep3.Cleaned {
		t.Fatalf("expected repeat cleanup while dirty marker active to remain idempotent, got %+v", rep3)
	}

	// 4. Graceful shutdown clears marker -> subsequent startup is clean.
	if err := mgrAfterCrash.MarkCleanShutdown(); err != nil {
		t.Fatalf("MarkCleanShutdown: %v", err)
	}
	if mgrAfterCrash.IsDirty() {
		t.Fatal("expected dirty marker removed on clean shutdown")
	}
	rep4, err := mgrAfterCrash.RunStartupCleanup(context.Background())
	if err != nil {
		t.Fatalf("post-clean-shutdown RunStartupCleanup: %v", err)
	}
	if rep4.Cleaned {
		t.Fatalf("expected no cleanup needed after clean shutdown, got %+v", rep4)
	}
}

func TestResetNetworkIdempotentAndNegativeCases(t *testing.T) {
	runner := &fakeRunner{
		handler: func(name string, args ...string) (CommandResult, error) {
			if name == "route" {
				return CommandResult{Stderr: "The route deletion failed: Element not found.", ExitCode: 1}, errors.New("exit status 1")
			}
			return CommandResult{ExitCode: 0}, nil
		},
	}

	mgr := NewManager(Config{
		StateDir: t.TempDir(),
		Runner:   runner,
		InterfaceExists: func(_ context.Context, _ string) (bool, error) {
			return true, nil
		},
	})

	// Negative: unconfirmed ResetNetwork RPC MUST fail with INVALID_ARGUMENT.
	unconfirmed := mgr.HandleResetNetwork(context.Background(), &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_ResetNetwork{
			ResetNetwork: &enginev1.ResetNetworkRequest{Confirmed: false},
		},
	}, nil)
	if unconfirmed.GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("expected INVALID_ARGUMENT for unconfirmed ResetNetwork, got %+v", unconfirmed)
	}

	// Confirmed ResetNetwork executes idempotently even across repeat calls.
	for i := 0; i < 2; i++ {
		resp := mgr.HandleResetNetwork(context.Background(), &enginev1.EngineRequest{
			Method: &enginev1.EngineRequest_ResetNetwork{
				ResetNetwork: &enginev1.ResetNetworkRequest{Confirmed: true},
			},
		}, nil)
		rn := resp.GetResetNetwork()
		if rn == nil || !rn.GetSucceeded() {
			t.Fatalf("iter %d: expected ResetNetwork succeeded=true, got %+v", i, resp)
		}
	}

	// Negative: genuine command failure (not "element not found") propagates error.
	failingMgr := NewManager(Config{
		Runner: &fakeRunner{
			handler: func(name string, _ ...string) (CommandResult, error) {
				if name == "ipconfig" {
					return CommandResult{Stderr: "access is denied", ExitCode: 5}, errors.New("access denied")
				}
				return CommandResult{ExitCode: 0}, nil
			},
		},
		InterfaceExists: func(_ context.Context, _ string) (bool, error) { return false, nil },
	})
	failResp := failingMgr.HandleResetNetwork(context.Background(), &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_ResetNetwork{
			ResetNetwork: &enginev1.ResetNetworkRequest{Confirmed: true},
		},
	}, nil)
	if failResp.GetError() == nil || failResp.GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_INTERNAL {
		t.Fatalf("expected INTERNAL error on ipconfig failure, got %+v", failResp)
	}
}

func TestResetNetworkPreservesDirtyMarkerForCrashRecovery(t *testing.T) {
	stateDir := t.TempDir()
	runner := &fakeRunner{
		handler: func(name string, _ ...string) (CommandResult, error) {
			if name == "route" {
				return CommandResult{Stderr: "Element not found.", ExitCode: 1}, errors.New("exit status 1")
			}
			return CommandResult{ExitCode: 0}, nil
		},
	}

	mgr := NewManager(Config{
		StateDir: stateDir,
		Runner:   runner,
		InterfaceExists: func(_ context.Context, _ string) (bool, error) {
			return false, nil
		},
	})

	if _, err := mgr.RunStartupCleanup(context.Background()); err != nil {
		t.Fatalf("RunStartupCleanup: %v", err)
	}
	if !mgr.IsDirty() {
		t.Fatal("expected dirty marker active after startup")
	}

	res, err := mgr.ResetNetwork(context.Background())
	if err != nil || !res.Succeeded {
		t.Fatalf("ResetNetwork: res=%+v err=%v", res, err)
	}
	if !mgr.IsDirty() {
		t.Fatal("expected ResetNetwork to preserve daemon.active dirty marker while daemon is still running")
	}

	// Simulate subsequent crash where Windows destroys transient Wintun adapter (InterfaceExists=false):
	// new Manager must still detect DirtyMarkerFound=true and run stale route cleanup.
	mgrRestart := NewManager(Config{
		StateDir: stateDir,
		Runner:   &fakeRunner{handler: runner.handler},
		InterfaceExists: func(_ context.Context, _ string) (bool, error) {
			return false, nil
		},
	})
	rep, err := mgrRestart.RunStartupCleanup(context.Background())
	if err != nil {
		t.Fatalf("post-crash RunStartupCleanup: %v", err)
	}
	if !rep.DirtyMarkerFound || !rep.Cleaned {
		t.Fatalf("expected crash recovery cleanup after ResetNetwork + crash, got %+v", rep)
	}
}
