package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine-sim/vpnctl"
)

func TestEngineSimCLIPrintsReadyAndServesPipe(t *testing.T) {
	binPath := filepath.Join(t.TempDir(), "engine-sim.exe")
	buildCmd := exec.Command("go", "build", "-o", binPath, ".")
	if out, err := buildCmd.CombinedOutput(); err != nil {
		t.Fatalf("go build engine-sim failed: %v\n%s", err, string(out))
	}

	pipeName := fmt.Sprintf(`\\.\pipe\gungnir-sim-cli-test-%d`, os.Getpid())
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, binPath, "--pipe", pipeName, "--scenario", "quota-90", "--step-scale", "0")
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatalf("StdoutPipe: %v", err)
	}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start engine-sim binary: %v", err)
	}
	defer func() {
		cancel()
		_ = cmd.Wait()
	}()

	lineCh := make(chan string, 1)
	go func() {
		sc := bufio.NewScanner(stdout)
		if sc.Scan() {
			lineCh <- sc.Text()
		}
	}()

	var readyLine string
	select {
	case readyLine = <-lineCh:
	case <-ctx.Done():
		t.Fatalf("timed out waiting for READY line: %v", ctx.Err())
	}
	wantReady := "READY " + pipeName
	if strings.TrimSpace(readyLine) != wantReady {
		t.Fatalf("ready line = %q, want %q", readyLine, wantReady)
	}

	cli, err := vpnctl.Dial(ctx, pipeName)
	if err != nil {
		t.Fatalf("vpnctl.Dial after READY failed: %v", err)
	}
	defer func() { _ = cli.Close() }()

	snap, err := cli.Snapshot(ctx, true, false)
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if snap.GetStatus().GetState() != enginev1.ConnectionState_CONNECTION_STATE_IDLE {
		t.Fatalf("expected Idle initial state, got %v", snap.GetStatus().GetState())
	}
	if snap.GetSubscription().GetUsagePercent() != 90 {
		t.Fatalf("expected quota-90 usage_percent=90, got %d", snap.GetSubscription().GetUsagePercent())
	}
}
