//go:build windows

package runner

import (
	"bytes"
	"context"
	"errors"
	"log"
	"os"
	"os/signal"
	"strings"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
)

func TestRingBufferRetainsLast4KB(t *testing.T) {
	rb := &ringBuffer{max: maxOutputTailBytes}

	// Write 6 KB in chunks so wrap-around occurs.
	chunkA := strings.Repeat("A", 3000)
	chunkB := strings.Repeat("B", 3000)
	if _, err := rb.Write([]byte(chunkA)); err != nil {
		t.Fatalf("Write chunkA: %v", err)
	}
	if _, err := rb.Write([]byte(chunkB)); err != nil {
		t.Fatalf("Write chunkB: %v", err)
	}

	got := rb.String()
	want := strings.Repeat("A", maxOutputTailBytes-3000) + chunkB
	if len(got) != maxOutputTailBytes {
		t.Fatalf("len(rb.String()) = %d, want %d", len(got), maxOutputTailBytes)
	}
	if got != want {
		t.Fatalf("ringBuffer wrap-around mismatch: prefix=%q suffix=%q", got[:16], got[len(got)-16:])
	}

	// Single write larger than maxOutputTailBytes.
	big := strings.Repeat("C", 5000) + "TAIL_MARKER"
	if _, err := rb.Write([]byte(big)); err != nil {
		t.Fatalf("Write big: %v", err)
	}
	gotBig := rb.String()
	if len(gotBig) != maxOutputTailBytes || !strings.HasSuffix(gotBig, "TAIL_MARKER") {
		t.Fatalf("large write did not retain tail: len=%d suffix=%q", len(gotBig), gotBig[len(gotBig)-16:])
	}
}

func TestHelperStdoutCrashProcess(t *testing.T) {
	if os.Getenv("GO_WANT_STDOUT_CRASH_HELPER") != "1" {
		return
	}
	// Write > 4KB of noise to stdout, then a realistic xray exit-23 error with a secret UUID/pbk.
	noise := strings.Repeat("XRAY_INFO_LINE_", 350) + "\n"
	_, _ = os.Stdout.WriteString(noise)
	_, _ = os.Stdout.WriteString("Failed to start: main: failed to load config files: vless://123e4567-e89b-12d3-a456-426614174099@example.com:443?pbk=SuperSecretPublicKey987654\n")
	_, _ = os.Stderr.WriteString("stderr-line: failed to open geosite.dat\n")
	os.Exit(23)
}

func TestProcRunnerCapturesStdoutAndStderrTailWithSecretMaskingAndLogs(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}

	var logBuf bytes.Buffer
	origOut := log.Writer()
	log.SetOutput(&logBuf)
	defer log.SetOutput(origOut)

	pr := NewProcRunner(ProcRunnerConfig{
		ExecutablePath:     exe,
		WorkDir:            t.TempDir(),
		StartupGracePeriod: time.Second,
		ArgsBuilder: func(_ orchestrator.CoreStartConfig, _, _ string) []string {
			return []string{"-test.run=^TestHelperStdoutCrashProcess$"}
		},
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err = pr.Start(ctx, orchestrator.CoreStartConfig{
		ConfigJSON: `{"outbounds":[{"tag":"direct","protocol":"freedom"}]}`,
		Env:        map[string]string{"GO_WANT_STDOUT_CRASH_HELPER": "1"},
	})
	if err == nil {
		_ = pr.Stop(ctx)
		t.Fatal("expected Start to fail on exit status 23")
	}

	var startErr *orchestrator.CoreStartError
	if !errors.As(err, &startErr) {
		t.Fatalf("expected *orchestrator.CoreStartError, got %T: %v", err, err)
	}
	if startErr.ExitCode != 23 {
		t.Fatalf("ExitCode = %d, want 23", startErr.ExitCode)
	}
	if startErr.ReasonCode != enginev1.ReasonCode_REASON_CODE_CONFIG_INVALID {
		t.Fatalf("ReasonCode = %v, want REASON_CODE_CONFIG_INVALID", startErr.ReasonCode)
	}
	if !strings.Contains(startErr.Detail, "failed to open geosite.dat") || !strings.Contains(startErr.Detail, "Failed to start:") {
		t.Fatalf("Detail missing captured stdout/stderr tail: %q", startErr.Detail)
	}
	if strings.Contains(startErr.Detail, "123e4567-e89b-12d3-a456-426614174099") || strings.Contains(startErr.Detail, "SuperSecretPublicKey987654") {
		t.Fatalf("Detail leaked unmasked secrets: %q", startErr.Detail)
	}

	logged := logBuf.String()
	if !strings.Contains(logged, "xray exited (code 23) with empty error-file") {
		t.Fatalf("expected daemon log to record empty error-file output tail, got: %q", logged)
	}
	if strings.Contains(logged, "123e4567-e89b-12d3-a456-426614174099") || strings.Contains(logged, "SuperSecretPublicKey987654") {
		t.Fatalf("daemon log leaked unmasked secrets: %q", logged)
	}
}

func TestHelperGracefulBreakProcess(t *testing.T) {
	if os.Getenv("GO_WANT_GRACEFUL_HELPER") != "1" {
		return
	}
	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, os.Interrupt)
	select {
	case <-sigCh:
		os.Exit(0)
	case <-time.After(30 * time.Second):
		os.Exit(1)
	}
}

func TestProcRunnerStopGracefulShutdown(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}

	pr := NewProcRunner(ProcRunnerConfig{
		ExecutablePath: exe,
		WorkDir:        t.TempDir(),
		StopTimeout:    2 * time.Second,
		ArgsBuilder: func(_ orchestrator.CoreStartConfig, _, _ string) []string {
			return []string{"-test.run=^TestHelperGracefulBreakProcess$"}
		},
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := pr.Start(ctx, orchestrator.CoreStartConfig{
		ConfigJSON: `{"outbounds":[{"tag":"direct","protocol":"freedom"}]}`,
		Env:        map[string]string{"GO_WANT_GRACEFUL_HELPER": "1"},
	}); err != nil {
		t.Fatalf("Start: %v", err)
	}

	if err := pr.Stop(ctx); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	if pr.IsRunning() {
		t.Fatal("expected IsRunning() == false after Stop")
	}
}
