//go:build windows

package enginesim

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

func TestWindowsOverlappedNamedPipeIPC(t *testing.T) {
	sc, err := LoadScenarioFile("scenarios/happy-path.yaml")
	if err != nil {
		t.Fatalf("LoadScenarioFile: %v", err)
	}
	sim, err := NewSimulator(sc, WithTimeScale(0))
	if err != nil {
		t.Fatalf("NewSimulator: %v", err)
	}

	pipeEndpoint := fmt.Sprintf(`pipe://\\.\pipe\gungnir-vpn-sim-test-%d-%d`, os.Getpid(), time.Now().UnixNano())
	ln, err := Listen(pipeEndpoint)
	if err != nil {
		t.Fatalf("Listen(%s): %v", pipeEndpoint, err)
	}

	srvCtx, srvCancel := context.WithCancel(context.Background())
	defer srvCancel()
	srvDone := make(chan error, 1)
	go func() {
		srvDone <- ServeListener(srvCtx, sim, ln)
	}()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	client, err := Dial(ctx, pipeEndpoint)
	if err != nil {
		t.Fatalf("Dial(%s): %v", pipeEndpoint, err)
	}
	defer client.Close()

	hello, err := client.Hello(ctx, rpc.HelloRequest{ClientVersion: "win-pipe-test", Platform: "windows", Protocol: 1})
	if err != nil {
		t.Fatalf("Hello over pipe: %v", err)
	}
	if hello.SessionToken == "" {
		t.Fatal("expected non-empty sessionToken")
	}

	snap0, err := client.StateSnapshot(ctx)
	if err != nil {
		t.Fatalf("StateSnapshot over pipe: %v", err)
	}
	if snap0.State != rpc.ConnectionStateIdle || snap0.Seq != 0 {
		t.Fatalf("unexpected initial snapshot over pipe: %+v", snap0)
	}

	if _, err := client.Connect(ctx, rpc.ConnectRequest{}); err != nil {
		t.Fatalf("Connect over pipe: %v", err)
	}

	var lastSeq int64
	for i := 0; i < len(sc.Steps); i++ {
		select {
		case env := <-client.Events():
			if env.Seq != lastSeq+1 {
				t.Fatalf("pipe event seq=%d, want %d", env.Seq, lastSeq+1)
			}
			lastSeq = env.Seq
		case <-ctx.Done():
			t.Fatalf("timed out waiting for pipe event %d/%d", i+1, len(sc.Steps))
		}
	}

	if _, err := client.Disconnect(ctx); err != nil {
		t.Fatalf("Disconnect over pipe: %v", err)
	}
	snapEnd, err := client.StateSnapshot(ctx)
	if err != nil {
		t.Fatalf("final StateSnapshot over pipe: %v", err)
	}
	if snapEnd.State != rpc.ConnectionStateIdle {
		t.Fatalf("expected Idle after disconnect over pipe, got %q", snapEnd.State)
	}

	srvCancel()
	if err := <-srvDone; err != nil {
		t.Fatalf("ServeListener: %v", err)
	}
}
