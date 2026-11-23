package main

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func TestEngineSimExplicitScenarioPathWithoutScenariosDir(t *testing.T) {
	absScenario, err := filepath.Abs(filepath.Join("..", "..", "scenarios", "happy-path.yaml"))
	if err != nil {
		t.Fatalf("filepath.Abs: %v", err)
	}

	origWD, err := os.Getwd()
	if err != nil {
		t.Fatalf("os.Getwd: %v", err)
	}
	emptyDir := t.TempDir()
	if err := os.Chdir(emptyDir); err != nil {
		t.Fatalf("os.Chdir: %v", err)
	}
	defer func() {
		_ = os.Chdir(origWD)
	}()

	input := `{"jsonrpc":"2.0","id":"1","method":"hello","params":{"protocol":1}}` + "\n"
	var stdout, stderr bytes.Buffer
	code := run([]string{"-scenario", absScenario, "-listen", "stdio"}, strings.NewReader(input), &stdout, &stderr)
	if code != 0 {
		t.Fatalf("engine-sim with explicit scenario path failed: exit=%d stderr=%s", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), `"sessionToken"`) {
		t.Fatalf("expected hello response on stdout, got %q", stdout.String())
	}
}

func TestEngineSimAutoplayInvalidListenDoesNotLeakPlayback(t *testing.T) {
	absScenario, err := filepath.Abs(filepath.Join("..", "..", "scenarios", "happy-path.yaml"))
	if err != nil {
		t.Fatalf("filepath.Abs: %v", err)
	}

	runInvalid := func() int {
		var stdout, stderr bytes.Buffer
		return run([]string{"-scenario", absScenario, "-autoplay", "-time-scale", "1.0", "-listen", "invalid_endpoint"}, strings.NewReader(""), &stdout, &stderr)
	}

	if code := runInvalid(); code != 1 {
		t.Fatalf("expected exit code 1 for invalid listen address, got %d", code)
	}
	runtime.GC()
	time.Sleep(20 * time.Millisecond)
	base := runtime.NumGoroutine()

	for i := 0; i < 10; i++ {
		if code := runInvalid(); code != 1 {
			t.Fatalf("expected exit code 1 for invalid listen address, got %d", code)
		}
	}
	runtime.GC()
	time.Sleep(30 * time.Millisecond)
	after := runtime.NumGoroutine()

	if after-base > 2 {
		t.Fatalf("playback goroutine leaked on invalid -listen: baseline=%d after=%d", base, after)
	}
}
