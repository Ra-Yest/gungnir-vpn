package vpnctl_test

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	enginesim "github.com/gungnir-vpn/gungnir-vpn/engine-sim"
	"github.com/gungnir-vpn/gungnir-vpn/engine-sim/vpnctl"
	"google.golang.org/protobuf/encoding/protojson"
)

var vpnctlPipeSeq atomic.Uint64

func nextPipeName() string {
	return fmt.Sprintf(`\\.\pipe\gungnir-vpnctl-test-%d-%d`, os.Getpid(), vpnctlPipeSeq.Add(1))
}

func startInProcessSim(t *testing.T, scenarioName string) (*enginesim.Simulator, string) {
	t.Helper()
	sc, err := enginesim.LoadScenario(scenarioName)
	if err != nil {
		t.Fatalf("LoadScenario(%s): %v", scenarioName, err)
	}
	sim, err := enginesim.NewSimulator(sc, enginesim.WithStepScale(0))
	if err != nil {
		t.Fatalf("NewSimulator: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	pipeName := nextPipeName()
	ready := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- sim.ListenAndServe(ctx, pipeName, func(_ string) { close(ready) })
	}()
	<-ready
	t.Cleanup(func() {
		cancel()
		sim.Close()
		<-done
	})
	return sim, pipeName
}

func TestVpnctlIntegrationWithInProcessEngineSim(t *testing.T) {
	sim, pipeName := startInProcessSim(t, "happy-path")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// 1. status --json while Idle -> valid protojson unmarshaling into EngineStatus
	var outBuf, errBuf bytes.Buffer
	code := vpnctl.RunCLI(ctx, []string{"--pipe", pipeName, "status", "--json"}, &outBuf, &errBuf, nil)
	if code != 0 {
		t.Fatalf("status --json exit=%d stderr=%s", code, errBuf.String())
	}
	var idleStatus enginev1.EngineStatus
	if err := protojson.Unmarshal(outBuf.Bytes(), &idleStatus); err != nil {
		t.Fatalf("protojson.Unmarshal idle status: %v (raw=%s)", err, outBuf.String())
	}
	if idleStatus.GetState() != enginev1.ConnectionState_CONNECTION_STATE_IDLE {
		t.Fatalf("expected IDLE state, got %v", idleStatus.GetState())
	}

	// 2. servers --json -> returns 3 scenario servers
	outBuf.Reset()
	errBuf.Reset()
	code = vpnctl.RunCLI(ctx, []string{"--pipe", pipeName, "servers", "--json"}, &outBuf, &errBuf, nil)
	if code != 0 {
		t.Fatalf("servers --json exit=%d stderr=%s", code, errBuf.String())
	}
	var srvResp enginev1.ListServersResponse
	if err := protojson.Unmarshal(outBuf.Bytes(), &srvResp); err != nil {
		t.Fatalf("protojson.Unmarshal servers: %v (raw=%s)", err, outBuf.String())
	}
	if len(srvResp.GetServers()) != 3 {
		t.Fatalf("expected 3 servers, got %d", len(srvResp.GetServers()))
	}

	// 3. connect -> wait for ConnectedVerified -> status --json
	outBuf.Reset()
	errBuf.Reset()
	code = vpnctl.RunCLI(ctx, []string{"--pipe", pipeName, "connect", "--mode", "vpn"}, &outBuf, &errBuf, nil)
	if code != 0 {
		t.Fatalf("connect exit=%d stderr=%s", code, errBuf.String())
	}
	if err := sim.WaitForState(ctx, orchestrator.StateConnectedVerified); err != nil {
		t.Fatalf("WaitForState(ConnectedVerified): %v", err)
	}

	outBuf.Reset()
	errBuf.Reset()
	code = vpnctl.RunCLI(ctx, []string{"--pipe", pipeName, "status", "--json"}, &outBuf, &errBuf, nil)
	if code != 0 {
		t.Fatalf("status --json connected exit=%d stderr=%s", code, errBuf.String())
	}
	var connStatus enginev1.EngineStatus
	if err := protojson.Unmarshal(outBuf.Bytes(), &connStatus); err != nil {
		t.Fatalf("protojson.Unmarshal connected status: %v (raw=%s)", err, outBuf.String())
	}
	if connStatus.GetState() != enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED || connStatus.GetExitIp() != "198.51.100.10" {
		t.Fatalf("unexpected connected status: %+v", &connStatus)
	}

	// 4. disconnect -> wait for Idle -> repeated disconnect is idempotent
	outBuf.Reset()
	errBuf.Reset()
	code = vpnctl.RunCLI(ctx, []string{"--pipe", pipeName, "disconnect"}, &outBuf, &errBuf, nil)
	if code != 0 {
		t.Fatalf("disconnect exit=%d stderr=%s", code, errBuf.String())
	}
	if err := sim.WaitForState(ctx, orchestrator.StateIdle); err != nil {
		t.Fatalf("WaitForState(Idle): %v", err)
	}
	outBuf.Reset()
	code = vpnctl.RunCLI(ctx, []string{"--pipe", pipeName, "disconnect"}, &outBuf, &errBuf, nil)
	if code != 0 {
		t.Fatalf("idempotent disconnect exit=%d stderr=%s", code, errBuf.String())
	}
}

func TestVpnctlNegativeCases(t *testing.T) {
	_, pipeName := startInProcessSim(t, "happy-path")
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	var outBuf, errBuf bytes.Buffer
	if code := vpnctl.RunCLI(ctx, []string{"--pipe", pipeName, "unknown-cmd"}, &outBuf, &errBuf, nil); code != 2 {
		t.Fatalf("expected exit 2 for unknown subcommand, got %d", code)
	}
	if code := vpnctl.RunCLI(ctx, []string{"--pipe", pipeName, "connect", "--mode", "invalid-mode"}, &outBuf, &errBuf, nil); code != 2 {
		t.Fatalf("expected exit 2 for invalid mode, got %d", code)
	}
	errBuf.Reset()
	missingPipe := nextPipeName()
	if code := vpnctl.RunCLI(ctx, []string{"--pipe", missingPipe, "--timeout", "200ms", "status"}, &outBuf, &errBuf, nil); code == 0 {
		t.Fatal("expected non-zero exit when dialing non-existent pipe")
	}
	if !strings.Contains(errBuf.String(), "vpnctl:") {
		t.Fatalf("expected descriptive stderr error, got %q", errBuf.String())
	}
}
