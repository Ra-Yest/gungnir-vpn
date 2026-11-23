package main

import (
	"bytes"
	"io"
	"path/filepath"
	"strings"
	"testing"

	enginesim "github.com/Ra-Yest/gungnir-vpn/engine-sim"
	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

func TestEngineSimCLIListAndStdio(t *testing.T) {
	scenariosDir := filepath.Join("..", "..", "scenarios")

	var stdout, stderr bytes.Buffer
	code := run([]string{"-scenarios-dir", scenariosDir, "-list"}, strings.NewReader(""), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("engine-sim -list exit=%d stderr=%s", code, stderr.String())
	}
	for _, name := range enginesim.RequiredScenarioNames {
		if !strings.Contains(stdout.String(), name) {
			t.Fatalf("-list output missing %q:\n%s", name, stdout.String())
		}
	}

	// Verify stdio transport handles hello and state.snapshot cleanly without polluting stdout with logs.
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":"1","method":"hello","params":{"protocol":1}}`,
		`{"jsonrpc":"2.0","id":"2","method":"state.snapshot"}`,
	}, "\n") + "\n"
	stdout.Reset()
	stderr.Reset()
	code = run([]string{"-scenarios-dir", scenariosDir, "-scenario", "happy-path", "-listen", "stdio"}, strings.NewReader(input), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("engine-sim stdio exit=%d stderr=%s", code, stderr.String())
	}

	lines := strings.Split(strings.TrimSpace(stdout.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("expected 2 JSON-RPC response lines on stdout, got %d (%q)", len(lines), stdout.String())
	}
	var resp1, resp2 rpc.RpcResponse
	if err := rpc.DecodeStrict([]byte(lines[0]), &resp1); err != nil || resp1.Error != nil {
		t.Fatalf("line 0 invalid hello response: %v %+v", err, resp1)
	}
	if err := rpc.DecodeStrict([]byte(lines[1]), &resp2); err != nil || resp2.Error != nil {
		t.Fatalf("line 1 invalid snapshot response: %v %+v", err, resp2)
	}
	var snap rpc.StateSnapshot
	if err := rpc.DecodeStrict(resp2.Result, &snap); err != nil {
		t.Fatalf("DecodeStrict snapshot: %v", err)
	}
	if snap.State != rpc.ConnectionStateIdle || snap.Seq != 0 {
		t.Fatalf("unexpected snapshot: %+v", snap)
	}

	_ = io.Discard
}
