package main

import (
	"bytes"
	"context"
	"path/filepath"
	"strings"
	"testing"
	"time"

	enginesim "github.com/Ra-Yest/gungnir-vpn/engine-sim"
	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

func TestVPNCTLCommandsEndToEnd(t *testing.T) {
	scPath := filepath.Join("..", "..", "scenarios", "happy-path.yaml")
	sc, err := enginesim.LoadScenarioFile(scPath)
	if err != nil {
		t.Fatalf("LoadScenarioFile: %v", err)
	}
	sim, err := enginesim.NewSimulator(sc, enginesim.WithTimeScale(0))
	if err != nil {
		t.Fatalf("NewSimulator: %v", err)
	}

	ln, err := enginesim.Listen("tcp://127.0.0.1:0")
	if err != nil {
		t.Fatalf("Listen: %v", err)
	}
	srvCtx, srvCancel := context.WithCancel(context.Background())
	defer srvCancel()
	go func() { _ = enginesim.ServeListener(srvCtx, sim, ln) }()

	addr := "tcp://" + ln.Addr().String()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 1. status --json must return valid StateSnapshot matching api/engine.schema.json
	var stdout, stderr bytes.Buffer
	code := Run(ctx, []string{"--addr", addr, "status", "--json"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("vpnctl status --json exit=%d stderr=%s", code, stderr.String())
	}
	var snap0 rpc.StateSnapshot
	if err := rpc.DecodeStrict(bytes.TrimSpace(stdout.Bytes()), &snap0); err != nil {
		t.Fatalf("DecodeStrict(status --json): %v (raw=%s)", err, stdout.String())
	}
	if snap0.State != rpc.ConnectionStateIdle || snap0.Mode != rpc.OperationModeVPN || snap0.Seq != 0 {
		t.Fatalf("unexpected initial snapshot: %+v", snap0)
	}

	// 2. servers --json
	stdout.Reset()
	stderr.Reset()
	code = Run(ctx, []string{"servers", "--json", "--addr=" + addr}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("vpnctl servers --json exit=%d stderr=%s", code, stderr.String())
	}
	var subs rpc.SubscriptionListResponse
	if err := rpc.DecodeStrict(bytes.TrimSpace(stdout.Bytes()), &subs); err != nil {
		t.Fatalf("DecodeStrict(servers --json): %v (raw=%s)", err, stdout.String())
	}
	if len(subs.Subscriptions) != 1 || len(subs.Subscriptions[0].Entries) != 2 {
		t.Fatalf("unexpected servers list: %+v", subs)
	}

	// 3. connect --mode hybrid --json
	stdout.Reset()
	stderr.Reset()
	code = Run(ctx, []string{"--addr", addr, "connect", "--mode", "hybrid", "--json"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("vpnctl connect exit=%d stderr=%s", code, stderr.String())
	}
	var connResp rpc.ConnectResponse
	if err := rpc.DecodeStrict(bytes.TrimSpace(stdout.Bytes()), &connResp); err != nil {
		t.Fatalf("DecodeStrict(connect --json): %v (raw=%s)", err, stdout.String())
	}
	if connResp.Mode != rpc.OperationModeHybrid {
		t.Fatalf("expected mode=hybrid, got %q", connResp.Mode)
	}

	// Wait for instant scenario replay to reach ConnectedVerified.
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if sim.Snapshot().State == rpc.ConnectionStateConnectedVerified {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}

	// 4. status --json after connect
	stdout.Reset()
	stderr.Reset()
	code = Run(ctx, []string{"--addr", addr, "status", "--json"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("vpnctl status --json after connect exit=%d stderr=%s", code, stderr.String())
	}
	var snap1 rpc.StateSnapshot
	if err := rpc.DecodeStrict(bytes.TrimSpace(stdout.Bytes()), &snap1); err != nil {
		t.Fatalf("DecodeStrict(status --json after connect): %v", err)
	}
	if snap1.State != rpc.ConnectionStateConnectedVerified || snap1.Seq != int64(len(sc.Steps)) {
		t.Fatalf("unexpected connected snapshot: %+v", snap1)
	}

	// 5. disconnect --json
	stdout.Reset()
	stderr.Reset()
	code = Run(ctx, []string{"--addr", addr, "disconnect", "--json"}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("vpnctl disconnect exit=%d stderr=%s", code, stderr.String())
	}
	var discResp rpc.DisconnectResponse
	if err := rpc.DecodeStrict(bytes.TrimSpace(stdout.Bytes()), &discResp); err != nil {
		t.Fatalf("DecodeStrict(disconnect --json): %v", err)
	}
	if discResp.State != rpc.ConnectionStateIdle {
		t.Fatalf("expected Idle after disconnect, got %q", discResp.State)
	}

	// 6. human-readable servers & status
	stdout.Reset()
	stderr.Reset()
	code = Run(ctx, []string{"--addr", addr, "servers"}, &stdout, &stderr)
	if code != 0 || !strings.Contains(stdout.String(), "entry-auto") {
		t.Fatalf("vpnctl servers human output failed: code=%d out=%q err=%q", code, stdout.String(), stderr.String())
	}
}
