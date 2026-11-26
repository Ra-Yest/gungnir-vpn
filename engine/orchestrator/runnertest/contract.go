// Package runnertest exports reusable contract tests for orchestrator.CoreRunner
// implementations (InProcRunner and Windows daemon ProcRunner).
package runnertest

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
)

// Harness provides platform-specific CoreRunner construction and crash injection
// hooks so RunCoreRunnerContractTests can verify any CoreRunner implementation.
type Harness struct {
	NewRunner    func(t *testing.T) orchestrator.CoreRunner
	ValidConfig  func(t *testing.T, errorFilePath string) orchestrator.CoreStartConfig
	TriggerCrash func(t *testing.T, runner orchestrator.CoreRunner, errorFilePath string, errorMsg string)
}

// RunCoreRunnerContractTests executes the shared CoreRunner contract suite covering
// start/stop lifecycle, invalid config rejection, crash detection, and -error-file parsing.
func RunCoreRunnerContractTests(t *testing.T, h Harness) {
	t.Helper()
	if h.NewRunner == nil || h.ValidConfig == nil {
		t.Fatal("runnertest: Harness.NewRunner and Harness.ValidConfig are required")
	}

	t.Run("StartStopIdempotency", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		runner := h.NewRunner(t)
		if runner.IsRunning() {
			t.Fatal("expected new runner to start in stopped state")
		}
		if err := runner.Stop(ctx); err != nil {
			t.Fatalf("idempotent stop on idle runner failed: %v", err)
		}

		errFile := filepath.Join(t.TempDir(), "xray-error.log")
		cfg := h.ValidConfig(t, errFile)
		if err := runner.Start(ctx, cfg); err != nil {
			t.Fatalf("Start failed: %v", err)
		}
		if !runner.IsRunning() {
			t.Fatal("expected IsRunning() == true after Start")
		}

		if err := runner.Start(ctx, cfg); err == nil {
			t.Fatal("expected second Start while running to return error")
		}

		if err := runner.Stop(ctx); err != nil {
			t.Fatalf("Stop failed: %v", err)
		}
		if runner.IsRunning() {
			t.Fatal("expected IsRunning() == false after Stop")
		}
		if err := runner.Stop(ctx); err != nil {
			t.Fatalf("second idempotent Stop failed: %v", err)
		}
	})

	t.Run("RejectInvalidStartConfig", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		runner := h.NewRunner(t)
		err := runner.Start(ctx, orchestrator.CoreStartConfig{})
		if err == nil {
			t.Fatal("expected Start with empty ConfigJSON to fail")
		}
		if runner.IsRunning() {
			t.Fatal("runner must not report running after failed Start")
		}
	})

	t.Run("CrashDetectionAndErrorFileParsing", func(t *testing.T) {
		if h.TriggerCrash == nil {
			t.Skip("TriggerCrash hook not provided")
		}
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()

		runner := h.NewRunner(t)
		errFile := filepath.Join(t.TempDir(), "xray-crash.log")
		cfg := h.ValidConfig(t, errFile)

		if err := runner.Start(ctx, cfg); err != nil {
			t.Fatalf("Start failed: %v", err)
		}
		exitCh := runner.Exited()
		if exitCh == nil {
			t.Fatal("Exited() channel must be non-nil while running")
		}

		const crashMsg = "failed to load wintun.dll: module not found"
		h.TriggerCrash(t, runner, errFile, crashMsg)

		select {
		case info := <-exitCh:
			if info.Err == nil {
				t.Fatal("expected non-nil CoreExitInfo.Err on crash")
			}
			if info.ReasonCode != enginev1.ReasonCode_REASON_CODE_WINTUN_MISSING {
				t.Fatalf("expected WINTUN_MISSING reason, got %v (detail=%q)", info.ReasonCode, info.Detail)
			}
			if !strings.Contains(info.Detail, "wintun.dll") {
				t.Fatalf("expected error-file detail to mention wintun.dll, got %q", info.Detail)
			}
		case <-time.After(3 * time.Second):
			t.Fatal("timed out waiting for CoreExitInfo on crash")
		}

		if runner.IsRunning() {
			t.Fatal("expected IsRunning() == false after crash")
		}
	})

	t.Run("ParseErrorFileClassifications", func(t *testing.T) {
		dir := t.TempDir()
		cases := []struct {
			name   string
			body   string
			reason enginev1.ReasonCode
		}{
			{"wintun", "Failed to initialize wintun driver", enginev1.ReasonCode_REASON_CODE_WINTUN_MISSING},
			{"tun", "create tun utun10: Access is denied", enginev1.ReasonCode_REASON_CODE_TUN_FAIL},
			{"config", "failed to load config: invalid json", enginev1.ReasonCode_REASON_CODE_CONFIG_INVALID},
			{"generic", "panic: runtime error", enginev1.ReasonCode_REASON_CODE_CORE_CRASH},
		}

		for _, tc := range cases {
			p := filepath.Join(dir, tc.name+".log")
			if err := os.WriteFile(p, []byte(tc.body), 0o600); err != nil {
				t.Fatalf("write %s: %v", p, err)
			}
			raw, reason, detail, err := orchestrator.ParseErrorFile(p)
			if err != nil {
				t.Fatalf("ParseErrorFile(%s): %v", tc.name, err)
			}
			if raw != tc.body || detail != tc.body {
				t.Fatalf("unexpected raw/detail for %s: raw=%q detail=%q", tc.name, raw, detail)
			}
			if reason != tc.reason {
				t.Fatalf("case %s: expected %v, got %v", tc.name, tc.reason, reason)
			}
		}

		raw, reason, detail, err := orchestrator.ParseErrorFile(filepath.Join(dir, "missing.log"))
		if err != nil {
			t.Fatalf("missing error-file should not return error: %v", err)
		}
		if raw != "" || detail != "" || reason != enginev1.ReasonCode_REASON_CODE_CORE_CRASH {
			t.Fatalf("unexpected result for missing error-file: raw=%q detail=%q reason=%v", raw, detail, reason)
		}
	})
}
