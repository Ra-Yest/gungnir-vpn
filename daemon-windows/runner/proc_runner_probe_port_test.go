//go:build windows

package runner

import (
	"context"
	"errors"
	"net"
	"os"
	"strconv"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
)

func TestDelayedProbePortHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_DELAYED_PROBE_PORT") != "1" {
		return
	}
	port := os.Getenv("GUNGNIR_TEST_PROBE_PORT")
	delayMs, _ := strconv.Atoi(os.Getenv("GUNGNIR_TEST_PROBE_DELAY_MS"))
	crashMode := os.Getenv("GUNGNIR_TEST_PROBE_CRASH") == "1"
	if delayMs > 0 {
		time.Sleep(time.Duration(delayMs) * time.Millisecond)
	}
	if crashMode {
		_, _ = os.Stderr.WriteString("utun create failed during delayed init")
		os.Exit(1)
	}
	ln, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", port))
	if err != nil {
		os.Exit(2)
	}
	defer func() { _ = ln.Close() }()
	go func() {
		for {
			c, aErr := ln.Accept()
			if aErr != nil {
				return
			}
			_ = c.Close()
		}
	}()
	time.Sleep(60 * time.Second)
	os.Exit(0)
}

func reserveLoopbackPort(t *testing.T) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()
	return port
}

func TestProcRunnerStartWaitsForProbePortReadinessAndDetectsCrash(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}

	probePort := reserveLoopbackPort(t)
	pr := NewProcRunner(ProcRunnerConfig{
		ExecutablePath:     exe,
		WorkDir:            t.TempDir(),
		StartupGracePeriod: 50 * time.Millisecond,
		StopTimeout:        3 * time.Second,
		ArgsBuilder: func(_ orchestrator.CoreStartConfig, _, _ string) []string {
			return []string{"-test.run=^TestDelayedProbePortHelperProcess$"}
		},
	})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err = pr.Start(ctx, orchestrator.CoreStartConfig{
		ConfigJSON: `{"inbounds":[],"outbounds":[{"tag":"direct","protocol":"freedom"}]}`,
		ProbePort:  probePort,
		Env: map[string]string{
			"GO_WANT_DELAYED_PROBE_PORT":  "1",
			"GUNGNIR_TEST_PROBE_PORT":     strconv.Itoa(probePort),
			"GUNGNIR_TEST_PROBE_DELAY_MS": "300",
		},
	})
	if err != nil {
		t.Fatalf("ProcRunner.Start with delayed ProbePort: %v", err)
	}
	defer func() { _ = pr.Stop(context.Background()) }()

	// Immediately after Start returns, ProbePort must already accept TCP connections.
	conn, dialErr := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(probePort)), 100*time.Millisecond)
	if dialErr != nil {
		t.Fatalf("expected ProbePort %d to be listening immediately after Start returned: %v", probePort, dialErr)
	}
	_ = conn.Close()

	if stopErr := pr.Stop(context.Background()); stopErr != nil {
		t.Fatalf("Stop: %v", stopErr)
	}

	// If child exits during ProbePort wait (after StartupGracePeriod), Start must return CoreStartError.
	crashPort := reserveLoopbackPort(t)
	err = pr.Start(ctx, orchestrator.CoreStartConfig{
		ConfigJSON: `{"inbounds":[],"outbounds":[{"tag":"direct","protocol":"freedom"}]}`,
		ProbePort:  crashPort,
		Env: map[string]string{
			"GO_WANT_DELAYED_PROBE_PORT":  "1",
			"GUNGNIR_TEST_PROBE_PORT":     strconv.Itoa(crashPort),
			"GUNGNIR_TEST_PROBE_DELAY_MS": "150",
			"GUNGNIR_TEST_PROBE_CRASH":    "1",
		},
	})
	var startErr *orchestrator.CoreStartError
	if !errors.As(err, &startErr) {
		t.Fatalf("expected *orchestrator.CoreStartError when child crashes during ProbePort wait, got %T (%v)", err, err)
	}
	if startErr.ReasonCode != enginev1.ReasonCode_REASON_CODE_TUN_FAIL {
		t.Fatalf("expected REASON_CODE_TUN_FAIL from stderr classification, got %v", startErr.ReasonCode)
	}
}
