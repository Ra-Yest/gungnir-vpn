package enginesim_test

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	enginesim "github.com/gungnir-vpn/gungnir-vpn/engine-sim"
)

var regPipeSeq atomic.Uint64

func nextRegressionPipeName(prefix string) string {
	return fmt.Sprintf(`\\.\pipe\gungnir-sim-reg-%s-%d-%d`, prefix, os.Getpid(), regPipeSeq.Add(1))
}

// TestRepeatedDisconnectWhileStoppingDoesNotWedge verifies that calling
// Disconnect twice in succession before Stopping transitions to Idle returns
// idempotently without cancelling the in-flight Stopping -> Idle replay.
func TestRepeatedDisconnectWhileStoppingDoesNotWedge(t *testing.T) {
	sc, err := enginesim.LoadScenario("happy-path")
	if err != nil {
		t.Fatalf("LoadScenario(happy-path): %v", err)
	}

	// Clone and stretch the Stopping -> Idle delay so the second Disconnect is
	// guaranteed to execute while the simulator is still in StateStopping.
	scCopy := *sc
	scCopy.DisconnectSteps = []enginesim.ScenarioStep{
		{
			TransitionID: "TR-22",
			From:         "*",
			Event:        string(orchestrator.EventDisconnect),
			To:           string(orchestrator.StateStopping),
			DelayMs:      0,
			Detail:       "Stopping tunnel",
		},
		{
			TransitionID: "TR-23",
			From:         string(orchestrator.StateStopping),
			Event:        string(orchestrator.EventCoreStopped),
			To:           string(orchestrator.StateIdle),
			DelayMs:      60,
			Detail:       "Stopped cleanly",
		},
	}

	sim, err := enginesim.NewSimulator(&scCopy, enginesim.WithStepScale(1.0))
	if err != nil {
		t.Fatalf("NewSimulator: %v", err)
	}
	defer sim.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	// Connect and wait until ConnectedVerified.
	connectEnv := sim.HandleEnvelope(ctx, &enginev1.EngineEnvelope{
		RequestId: "reg-conn-1",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_Connect{
					Connect: &enginev1.ConnectRequest{Mode: enginev1.ConnectionMode_CONNECTION_MODE_VPN},
				},
			},
		},
	})
	if connectEnv.GetResponse().GetError() != nil {
		t.Fatalf("Connect error: %+v", connectEnv.GetResponse().GetError())
	}
	if err := sim.WaitForState(ctx, orchestrator.StateConnectedVerified); err != nil {
		t.Fatalf("WaitForState(ConnectedVerified): %v", err)
	}

	// First Disconnect moves synchronously to StateStopping and schedules TR-23 -> Idle.
	disc1 := sim.HandleEnvelope(ctx, &enginev1.EngineEnvelope{
		RequestId: "reg-disc-1",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_Disconnect{Disconnect: &enginev1.DisconnectRequest{}},
			},
		},
	})
	if errResp := disc1.GetResponse().GetError(); errResp != nil {
		t.Fatalf("first Disconnect error: %+v", errResp)
	}
	if got := disc1.GetResponse().GetDisconnect().GetStatus().GetState(); got != enginev1.ConnectionState_CONNECTION_STATE_STOPPING {
		t.Fatalf("first Disconnect state=%v, want CONNECTION_STATE_STOPPING", got)
	}

	// Second Disconnect immediately while in StateStopping must be idempotent and
	// must NOT cancel the pending TR-23 replay.
	disc2 := sim.HandleEnvelope(ctx, &enginev1.EngineEnvelope{
		RequestId: "reg-disc-2",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_Disconnect{Disconnect: &enginev1.DisconnectRequest{}},
			},
		},
	})
	if disc2.GetRequestId() != "reg-disc-2" {
		t.Fatalf("second Disconnect request_id=%q, want reg-disc-2", disc2.GetRequestId())
	}
	if errResp := disc2.GetResponse().GetError(); errResp != nil {
		t.Fatalf("second Disconnect returned error (wedged StateStopping): %+v", errResp)
	}
	if got := disc2.GetResponse().GetDisconnect().GetStatus().GetState(); got != enginev1.ConnectionState_CONNECTION_STATE_STOPPING && got != enginev1.ConnectionState_CONNECTION_STATE_IDLE {
		t.Fatalf("second Disconnect state=%v, want STOPPING or IDLE", got)
	}

	// Simulator must complete transition to Idle without wedging in Stopping.
	if err := sim.WaitForState(ctx, orchestrator.StateIdle); err != nil {
		t.Fatalf("WaitForState(Idle) after repeated Disconnect: %v (current state=%v)", err, sim.Status().GetState())
	}

	// Third Disconnect while already Idle must also succeed idempotently.
	disc3 := sim.HandleEnvelope(ctx, &enginev1.EngineEnvelope{
		RequestId: "reg-disc-3",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_Disconnect{Disconnect: &enginev1.DisconnectRequest{}},
			},
		},
	})
	if errResp := disc3.GetResponse().GetError(); errResp != nil {
		t.Fatalf("third Disconnect (Idle) error: %+v", errResp)
	}
	if got := disc3.GetResponse().GetDisconnect().GetStatus().GetState(); got != enginev1.ConnectionState_CONNECTION_STATE_IDLE {
		t.Fatalf("third Disconnect state=%v, want CONNECTION_STATE_IDLE", got)
	}

	// Subsequent Connect must recover cleanly from Idle.
	reconnectEnv := sim.HandleEnvelope(ctx, &enginev1.EngineEnvelope{
		RequestId: "reg-conn-2",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_Connect{
					Connect: &enginev1.ConnectRequest{Mode: enginev1.ConnectionMode_CONNECTION_MODE_VPN},
				},
			},
		},
	})
	if errResp := reconnectEnv.GetResponse().GetError(); errResp != nil {
		t.Fatalf("reconnect after repeated Disconnect failed: %+v", errResp)
	}
	if err := sim.WaitForState(ctx, orchestrator.StateConnectedVerified); err != nil {
		t.Fatalf("WaitForState(ConnectedVerified) on reconnect: %v", err)
	}
}

// TestDisconnectFromTerminalStateClearsToIdleViaTR24 verifies that calling
// Disconnect from Attention accepts the command and clears the terminal state
// to Idle via TR-24, matching engine/orchestrator/actor_ops.go.
func TestDisconnectFromTerminalStateClearsToIdleViaTR24(t *testing.T) {
	sc, err := enginesim.LoadScenario("hwid-limit")
	if err != nil {
		t.Fatalf("LoadScenario(hwid-limit): %v", err)
	}
	sim, err := enginesim.NewSimulator(sc, enginesim.WithStepScale(0))
	if err != nil {
		t.Fatalf("NewSimulator: %v", err)
	}
	defer sim.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	_ = sim.HandleEnvelope(ctx, &enginev1.EngineEnvelope{
		RequestId: "term-conn",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_Connect{Connect: &enginev1.ConnectRequest{}},
			},
		},
	})
	if err := sim.WaitForState(ctx, orchestrator.StateAttention); err != nil {
		t.Fatalf("WaitForState(Attention): %v", err)
	}

	resp := sim.HandleEnvelope(ctx, &enginev1.EngineEnvelope{
		RequestId: "term-disc-1",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_Disconnect{Disconnect: &enginev1.DisconnectRequest{}},
			},
		},
	})
	if resp.GetRequestId() != "term-disc-1" {
		t.Fatalf("request_id=%q, want term-disc-1", resp.GetRequestId())
	}
	if rpcErr := resp.GetResponse().GetError(); rpcErr != nil {
		t.Fatalf("unexpected error disconnecting from Attention: %+v", rpcErr)
	}
	disc := resp.GetResponse().GetDisconnect()
	if disc == nil || disc.GetStatus().GetState() != enginev1.ConnectionState_CONNECTION_STATE_IDLE {
		t.Fatalf("expected Idle status after Disconnect from Attention, got %+v", resp.GetResponse())
	}
	if disc.GetStatus().GetReasonCode() != enginev1.ReasonCode_REASON_CODE_UNSPECIFIED {
		t.Fatalf("expected REASON_CODE_UNSPECIFIED after TR-24, got %v", disc.GetStatus().GetReasonCode())
	}
}

// TestPipeListenerConcurrentAcceptAndClose stresses concurrent Accept and Close
// calls so WaitForMultipleObjects never races with CloseHandle(closeEvt).
func TestPipeListenerConcurrentAcceptAndClose(t *testing.T) {
	for iter := range 25 {
		ln, err := enginesim.ListenPipe(nextRegressionPipeName("accept-close"))
		if err != nil {
			t.Fatalf("iter %d ListenPipe: %v", iter, err)
		}

		ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
		acceptErrCh := make(chan error, 1)
		go func() {
			conn, aErr := ln.Accept(ctx)
			if conn != nil {
				_ = conn.Close()
			}
			acceptErrCh <- aErr
		}()

		// Alternate immediate vs slightly delayed Close to hit both pre-wait and
		// inside-WaitForMultipleObjects interleavings.
		if iter%2 == 1 {
			time.Sleep(time.Millisecond)
		}

		var closeWG sync.WaitGroup
		for range 3 {
			closeWG.Add(1)
			go func() {
				defer closeWG.Done()
				_ = ln.Close()
			}()
		}
		closeWG.Wait()

		select {
		case aErr := <-acceptErrCh:
			if aErr == nil || !errors.Is(aErr, enginesim.ErrListenerClosed) {
				cancel()
				t.Fatalf("iter %d Accept error=%v, want ErrListenerClosed", iter, aErr)
			}
		case <-ctx.Done():
			cancel()
			t.Fatalf("iter %d Accept hung after Close", iter)
		}
		cancel()
	}
}
