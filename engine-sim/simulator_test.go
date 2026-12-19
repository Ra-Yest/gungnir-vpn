package enginesim_test

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
	enginesim "github.com/gungnir-vpn/gungnir-vpn/engine-sim"
	"google.golang.org/protobuf/proto"
)

var pipeSeq atomic.Uint64

func uniqueTestPipeName(prefix string) string {
	return fmt.Sprintf(`\\.\pipe\gungnir-sim-test-%s-%d-%d`, prefix, os.Getpid(), pipeSeq.Add(1))
}

func TestSimulatorReplaysAllNineScenariosOverNamedPipe(t *testing.T) {
	expectations := map[string]struct {
		finalState   orchestrator.State
		reason       enginev1.ReasonCode
		checkSnap    func(t *testing.T, snap *enginev1.GetSnapshotResponse)
		canReset     bool
		triggerApply bool
	}{
		"happy-path": {
			finalState: orchestrator.StateConnectedVerified,
			checkSnap: func(t *testing.T, snap *enginev1.GetSnapshotResponse) {
				if snap.GetStatus().GetExitIp() != "198.51.100.10" {
					t.Fatalf("happy-path exit_ip=%q, want 198.51.100.10", snap.GetStatus().GetExitIp())
				}
			},
		},
		"stall-16kb": {
			finalState: orchestrator.StateConnectedVerified,
			checkSnap: func(t *testing.T, snap *enginev1.GetSnapshotResponse) {
				if snap.GetStatus().GetActiveOutboundTag() != "proxy-de-2" {
					t.Fatalf("stall-16kb active_outbound_tag=%q, want proxy-de-2", snap.GetStatus().GetActiveOutboundTag())
				}
				if snap.GetStatus().GetPreviousExitIp() != "198.51.100.10" {
					t.Fatalf("stall-16kb previous_exit_ip=%q, want 198.51.100.10", snap.GetStatus().GetPreviousExitIp())
				}
				wd := snap.GetStatus().GetWatchdog()
				if !wd.GetActive() || wd.GetCurrentNodeTag() != "proxy-de-2" {
					t.Fatalf("stall-16kb unexpected watchdog status: %+v", wd)
				}
				if sw := wd.GetLastAutoSwitch(); sw == nil || sw.GetFromNodeTag() != "proxy-de-1" || sw.GetToNodeTag() != "proxy-de-2" || sw.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB {
					t.Fatalf("stall-16kb unexpected last_auto_switch: %+v", sw)
				}
			},
		},
		"stub-subscription": {
			finalState: orchestrator.StateAttention,
			reason:     enginev1.ReasonCode_REASON_CODE_SUB_STUB,
			canReset:   true,
			checkSnap: func(t *testing.T, snap *enginev1.GetSnapshotResponse) {
				if !snap.GetSubscription().GetIsStub() {
					t.Fatal("expected subscription.is_stub=true")
				}
			},
		},
		"hwid-limit": {
			finalState: orchestrator.StateAttention,
			reason:     enginev1.ReasonCode_REASON_CODE_HWID_LIMIT,
			canReset:   true,
			checkSnap: func(t *testing.T, snap *enginev1.GetSnapshotResponse) {
				hw := snap.GetSubscription().GetHwid()
				if !hw.GetHwidMaxDevicesReached() || hw.GetHwidLimit() != 3 || hw.GetLastHttpStatus() != 404 {
					t.Fatalf("unexpected hwid metadata: %+v", hw)
				}
			},
		},
		"quota-90": {
			finalState: orchestrator.StateConnectedVerified,
			checkSnap: func(t *testing.T, snap *enginev1.GetSnapshotResponse) {
				sub := snap.GetSubscription()
				if sub.GetUsagePercent() != 90 || sub.GetIsQuotaExceeded() {
					t.Fatalf("unexpected quota-90 subscription: usage=%d exceeded=%v", sub.GetUsagePercent(), sub.GetIsQuotaExceeded())
				}
			},
		},
		"offline-flap": {
			finalState: orchestrator.StateConnectedVerified,
			checkSnap: func(t *testing.T, snap *enginev1.GetSnapshotResponse) {
				var sawOffline bool
				for _, entry := range snap.GetRecentTimeline() {
					if entry.GetToState() == enginev1.ConnectionState_CONNECTION_STATE_OFFLINE {
						sawOffline = true
						break
					}
				}
				if !sawOffline {
					t.Fatal("expected offline-flap timeline to include Offline transition")
				}
			},
		},
		"core-crash": {
			finalState: orchestrator.StateFault,
			reason:     enginev1.ReasonCode_REASON_CODE_CORE_CRASH,
			canReset:   true,
		},
		"expired": {
			finalState: orchestrator.StateAttention,
			reason:     enginev1.ReasonCode_REASON_CODE_SUB_EXPIRED,
			canReset:   true,
			checkSnap: func(t *testing.T, snap *enginev1.GetSnapshotResponse) {
				if !snap.GetSubscription().GetIsExpired() || !snap.GetSubscription().GetShowRenewButton() {
					t.Fatalf("expected expired subscription with renew button: %+v", snap.GetSubscription())
				}
			},
		},
		"rollback-applying": {
			finalState:   orchestrator.StateConnectedVerified,
			reason:       enginev1.ReasonCode_REASON_CODE_ROLLBACK_APPLIED,
			triggerApply: true,
			checkSnap: func(t *testing.T, snap *enginev1.GetSnapshotResponse) {
				var sawRollback bool
				for _, entry := range snap.GetRecentTimeline() {
					if entry.GetToState() == enginev1.ConnectionState_CONNECTION_STATE_ROLLBACK {
						sawRollback = true
						break
					}
				}
				if !sawRollback {
					t.Fatal("expected rollback-applying timeline to include Rollback transition")
				}
			},
		},
	}

	for _, name := range enginesim.CanonicalScenarioNames {
		exp := expectations[name]
		t.Run(name, func(t *testing.T) {
			sc, err := enginesim.LoadScenario(name)
			if err != nil {
				t.Fatalf("LoadScenario(%s): %v", name, err)
			}
			sim, err := enginesim.NewSimulator(sc, enginesim.WithStepScale(0))
			if err != nil {
				t.Fatalf("NewSimulator: %v", err)
			}
			defer sim.Close()

			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()

			pipeName := uniqueTestPipeName(name)
			ready := make(chan struct{})
			srvErr := make(chan error, 1)
			go func() {
				srvErr <- sim.ListenAndServe(ctx, pipeName, func(_ string) { close(ready) })
			}()
			<-ready

			conn, err := enginesim.DialPipe(ctx, pipeName)
			if err != nil {
				t.Fatalf("DialPipe: %v", err)
			}
			defer func() { _ = conn.Close() }()

			if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
				RequestId: "conn-" + name,
				Body: &enginev1.EngineEnvelope_Request{
					Request: &enginev1.EngineRequest{
						Method: &enginev1.EngineRequest_Connect{Connect: &enginev1.ConnectRequest{}},
					},
				},
			}); err != nil {
				t.Fatalf("WriteEnvelope Connect: %v", err)
			}
			respEnv, err := rpc.ReadEnvelope(conn)
			if err != nil {
				t.Fatalf("ReadEnvelope Connect: %v", err)
			}
			if respEnv.GetRequestId() != "conn-"+name || respEnv.GetResponse().GetError() != nil {
				t.Fatalf("unexpected Connect response: %+v", respEnv)
			}

			if err := sim.WaitForState(ctx, exp.finalState); err != nil {
				t.Fatalf("WaitForState(%s): %v (cur=%v)", exp.finalState, err, sim.Status().GetState())
			}

			if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
				RequestId: "snap-" + name,
				Body: &enginev1.EngineEnvelope_Request{
					Request: &enginev1.EngineRequest{
						Method: &enginev1.EngineRequest_GetSnapshot{
							GetSnapshot: &enginev1.GetSnapshotRequest{IncludeServers: true, IncludeTimeline: true},
						},
					},
				},
			}); err != nil {
				t.Fatalf("WriteEnvelope GetSnapshot: %v", err)
			}
			snapEnv, err := rpc.ReadEnvelope(conn)
			if err != nil {
				t.Fatalf("ReadEnvelope GetSnapshot: %v", err)
			}
			snap := snapEnv.GetResponse().GetGetSnapshot()
			if snap == nil {
				t.Fatalf("expected GetSnapshotResponse, got %+v", snapEnv)
			}
			if exp.reason != enginev1.ReasonCode_REASON_CODE_UNSPECIFIED && snap.GetStatus().GetReasonCode() != exp.reason {
				t.Fatalf("reason_code=%v, want %v", snap.GetStatus().GetReasonCode(), exp.reason)
			}
			if exp.checkSnap != nil {
				exp.checkSnap(t, snap)
			}

			if exp.canReset {
				if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
					RequestId: "reset-" + name,
					Body: &enginev1.EngineEnvelope_Request{
						Request: &enginev1.EngineRequest{
							Method: &enginev1.EngineRequest_ResetError{ResetError: &enginev1.ResetErrorRequest{}},
						},
					},
				}); err != nil {
					t.Fatalf("WriteEnvelope ResetError: %v", err)
				}
				resetEnv, err := rpc.ReadEnvelope(conn)
				if err != nil {
					t.Fatalf("ReadEnvelope ResetError: %v", err)
				}
				if resetEnv.GetResponse().GetResetError().GetStatus().GetState() != enginev1.ConnectionState_CONNECTION_STATE_IDLE {
					t.Fatalf("expected Idle after ResetError, got %+v", resetEnv)
				}
			}

			if exp.triggerApply {
				if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
					RequestId: "apply-" + name,
					Body: &enginev1.EngineEnvelope_Request{
						Request: &enginev1.EngineRequest{
							Method: &enginev1.EngineRequest_SetSettings{
								SetSettings: &enginev1.SetSettingsRequest{
									Settings: &enginev1.Settings{Mtu: 1380},
								},
							},
						},
					},
				}); err != nil {
					t.Fatalf("WriteEnvelope SetSettings: %v", err)
				}
				applyEnv, err := rpc.ReadEnvelope(conn)
				if err != nil {
					t.Fatalf("ReadEnvelope SetSettings: %v", err)
				}
				if !applyEnv.GetResponse().GetSetSettings().GetHotApplied() {
					t.Fatal("expected hot_applied=true during connected SetSettings")
				}
				if err := sim.WaitForState(ctx, orchestrator.StateConnectedVerified); err != nil {
					t.Fatalf("WaitForState after SetSettings rollback: %v", err)
				}
			}

			cancel()
			_ = conn.Close()
			if err := <-srvErr; err != nil {
				t.Fatalf("ListenAndServe: %v", err)
			}
		})
	}
}

func TestSimulatorEnforcesRPCWireNegativeFixture(t *testing.T) {
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	fixPath := filepath.Clean(filepath.Join(wd, "..", "testdata", "contracts", "rpc_wire_negative.json"))
	rawFix, err := os.ReadFile(fixPath)
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var fix struct {
		Transport struct {
			MaxMessageBytes uint32 `json:"max_message_bytes"`
		} `json:"transport"`
		NegativeCases []struct {
			ID    string `json:"id"`
			Cases []struct {
				RequestID         string `json:"request_id"`
				Value             string `json:"value"`
				ExpectedErrorCode string `json:"expected_error_code"`
			} `json:"cases"`
		} `json:"negative_cases"`
		ForbiddenSubstrings []string `json:"-"`
	}
	if err := json.Unmarshal(rawFix, &fix); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}
	if rpc.MaxFrameBytes != fix.Transport.MaxMessageBytes {
		t.Fatalf("MaxFrameBytes=%d, want %d", rpc.MaxFrameBytes, fix.Transport.MaxMessageBytes)
	}

	sc, err := enginesim.LoadScenario("happy-path")
	if err != nil {
		t.Fatalf("LoadScenario: %v", err)
	}
	bus := rpc.NewEventBus(4, time.Now)
	sim, err := enginesim.NewSimulator(sc, enginesim.WithEventBus(bus), enginesim.WithStepScale(0))
	if err != nil {
		t.Fatalf("NewSimulator: %v", err)
	}
	defer sim.Close()

	// 1. NEG-REQ-ID-PRESERVED
	respEnv := sim.HandleEnvelope(context.Background(), &enginev1.EngineEnvelope{
		RequestId: "req-42-abc",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{},
		},
	})
	if respEnv.GetRequestId() != "req-42-abc" {
		t.Fatalf("request_id=%q, want req-42-abc", respEnv.GetRequestId())
	}
	if respEnv.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("expected INVALID_ARGUMENT, got %v", respEnv.GetResponse().GetError().GetCode())
	}

	// 2. NEG-FRAME-TOO-LARGE over ServeConn
	cConn, sConn := net.Pipe()
	srvDone := make(chan error, 1)
	go func() {
		srvDone <- sim.ServeConn(context.Background(), sConn)
	}()
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], rpc.MaxFrameBytes+1)
	if _, err := cConn.Write(hdr[:]); err != nil {
		t.Fatalf("write oversized header: %v", err)
	}
	errEnv, err := rpc.ReadEnvelope(cConn)
	if err != nil {
		t.Fatalf("ReadEnvelope oversized error: %v", err)
	}
	if errEnv.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_FRAME_TOO_LARGE {
		t.Fatalf("expected FRAME_TOO_LARGE, got %+v", errEnv)
	}
	_ = cConn.Close()
	if err := <-srvDone; !errors.Is(err, rpc.ErrFrameTooLarge) {
		t.Fatalf("expected ErrFrameTooLarge, got %v", err)
	}

	// 3. NEG-FRAME-ZERO-LENGTH over ServeConn
	cConn2, sConn2 := net.Pipe()
	srvDone2 := make(chan error, 1)
	go func() {
		srvDone2 <- sim.ServeConn(context.Background(), sConn2)
	}()
	if _, err := cConn2.Write([]byte{0, 0, 0, 0}); err != nil {
		t.Fatalf("write zero header: %v", err)
	}
	errEnv2, err := rpc.ReadEnvelope(cConn2)
	if err != nil {
		t.Fatalf("ReadEnvelope zero error: %v", err)
	}
	if errEnv2.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_EMPTY_FRAME {
		t.Fatalf("expected EMPTY_FRAME, got %+v", errEnv2)
	}
	_ = cConn2.Close()
	if err := <-srvDone2; !errors.Is(err, rpc.ErrEmptyFrame) {
		t.Fatalf("expected ErrEmptyFrame, got %v", err)
	}

	// 4. NEG-EVENT-BUFFER-OVERFLOW-SEQ-GAP
	sub, _, _ := sim.Bus().Subscribe(0, 4)
	defer sim.Bus().Unsubscribe(sub)
	for i := 1; i <= 12; i++ {
		sim.Bus().Publish(&enginev1.EngineEvent{
			Payload: &enginev1.EngineEvent_TimelineEvent{
				TimelineEvent: &enginev1.TimelineEvent{Entry: &enginev1.TimelineEntry{Summary: "burst"}},
			},
		})
	}
	for i := 1; i <= 4; i++ {
		ev, ok := sub.TryNext()
		if !ok || ev.GetSeq() != uint64(i) {
			t.Fatalf("expected seq %d, got ok=%v seq=%d", i, ok, ev.GetSeq())
		}
	}
	gapEv, ok := sub.TryNext()
	if !ok || gapEv.GetGap() == nil || gapEv.GetGap().GetDroppedCount() != 8 {
		t.Fatalf("expected EventGap with dropped=8, got ok=%v ev=%+v", ok, gapEv)
	}

	// 5. NEG-UNKNOWN-ENUM-FALLBACK
	unknownEnv := &enginev1.EngineEnvelope{
		RequestId: "req-enum",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_Connect{
					Connect: &enginev1.ConnectRequest{Mode: enginev1.ConnectionMode(99)},
				},
			},
		},
	}
	rawUnknown, _ := proto.Marshal(unknownEnv)
	if _, err := sim.HandleBytes(context.Background(), rawUnknown); err != nil {
		t.Fatalf("unknown enum HandleBytes failed: %v", err)
	}

	// 6. NEG-FORBID-RAW-JSON-AND-SECRETS
	snapEnv := sim.HandleEnvelope(context.Background(), &enginev1.EngineEnvelope{
		RequestId: "req-snap-clean",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_GetSnapshot{
					GetSnapshot: &enginev1.GetSnapshotRequest{IncludeServers: true, IncludeTimeline: true},
				},
			},
		},
	})
	js, err := rpc.FormatProtoJSON(snapEnv)
	if err != nil {
		t.Fatalf("FormatProtoJSON: %v", err)
	}
	for _, forbidden := range []string{"raw_json", "rawJson", "xray_config_json", "raw_outbound_json", "MASKED_PARAM_01_", "MASKED_PARAM_02_"} {
		if strings.Contains(js, forbidden) {
			t.Fatalf("IPC payload contains forbidden field/secret %q: %s", forbidden, js)
		}
	}

	// 7. NEG-ZERO-TRUST-RAW-CLI-AND-PATH-TRAVERSAL
	for _, nc := range fix.NegativeCases {
		if nc.ID != "NEG-ZERO-TRUST-RAW-CLI-AND-PATH-TRAVERSAL" {
			continue
		}
		for _, zc := range nc.Cases {
			env := sim.HandleEnvelope(context.Background(), &enginev1.EngineEnvelope{
				RequestId: zc.RequestID,
				Body: &enginev1.EngineEnvelope_Request{
					Request: &enginev1.EngineRequest{
						Method: &enginev1.EngineRequest_SetZapretConfig{
							SetZapretConfig: &enginev1.SetZapretConfigRequest{
								StrategyId: zc.Value,
							},
						},
					},
				},
			})
			if env.GetRequestId() != zc.RequestID {
				t.Fatalf("request_id=%q, want %q", env.GetRequestId(), zc.RequestID)
			}
			if env.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
				t.Fatalf("expected INVALID_ARGUMENT for %q, got %+v", zc.Value, env.GetResponse())
			}
		}
	}
}

func TestSimulatorIdempotencyAndRepeatedOperations(t *testing.T) {
	sc, err := enginesim.LoadScenario("happy-path")
	if err != nil {
		t.Fatalf("LoadScenario: %v", err)
	}
	sim, err := enginesim.NewSimulator(sc, enginesim.WithStepScale(0))
	if err != nil {
		t.Fatalf("NewSimulator: %v", err)
	}
	defer sim.Close()

	// Repeated ToggleFavorite preserves server count and idempotently holds favorite state.
	for i := 0; i < 3; i++ {
		env := sim.HandleEnvelope(context.Background(), &enginev1.EngineEnvelope{
			RequestId: fmt.Sprintf("fav-%d", i),
			Body: &enginev1.EngineEnvelope_Request{
				Request: &enginev1.EngineRequest{
					Method: &enginev1.EngineRequest_ToggleFavorite{
						ToggleFavorite: &enginev1.ToggleFavoriteRequest{EntryId: "entry-fi-02", IsFavorite: true},
					},
				},
			},
		})
		if !env.GetResponse().GetToggleFavorite().GetIsFavorite() {
			t.Fatalf("iteration %d: expected favorite=true", i)
		}
	}

	// Repeated SelectServer preserves existing favorite flags.
	for i := 0; i < 2; i++ {
		env := sim.HandleEnvelope(context.Background(), &enginev1.EngineEnvelope{
			RequestId: fmt.Sprintf("sel-%d", i),
			Body: &enginev1.EngineEnvelope_Request{
				Request: &enginev1.EngineRequest{
					Method: &enginev1.EngineRequest_SelectServer{
						SelectServer: &enginev1.SelectServerRequest{EntryId: "entry-fi-02"},
					},
				},
			},
		})
		if env.GetResponse().GetSelectServer().GetActiveEntryId() != "entry-fi-02" {
			t.Fatalf("unexpected active entry: %+v", env)
		}
	}

	snap := sim.HandleEnvelope(context.Background(), &enginev1.EngineEnvelope{
		RequestId: "snap-idem",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_GetSnapshot{
					GetSnapshot: &enginev1.GetSnapshotRequest{IncludeServers: true},
				},
			},
		},
	}).GetResponse().GetGetSnapshot()
	if len(snap.GetServers()) != 3 {
		t.Fatalf("expected 3 servers preserved, got %d", len(snap.GetServers()))
	}
	for _, srv := range snap.GetServers() {
		if srv.GetEntryId() == "entry-de-01" && !srv.GetIsFavorite() {
			t.Fatal("expected entry-de-01 favorite flag preserved")
		}
		if srv.GetEntryId() == "entry-fi-02" && !srv.GetIsFavorite() {
			t.Fatal("expected entry-fi-02 favorite flag preserved")
		}
	}

	// Connect -> Disconnect cycle can be repeated cleanly.
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for cycle := 0; cycle < 2; cycle++ {
		cResp := sim.HandleEnvelope(ctx, &enginev1.EngineEnvelope{
			RequestId: fmt.Sprintf("c-%d", cycle),
			Body: &enginev1.EngineEnvelope_Request{
				Request: &enginev1.EngineRequest{
					Method: &enginev1.EngineRequest_Connect{Connect: &enginev1.ConnectRequest{}},
				},
			},
		})
		if cResp.GetResponse().GetError() != nil {
			t.Fatalf("cycle %d connect err: %+v", cycle, cResp.GetResponse().GetError())
		}
		if err := sim.WaitForState(ctx, orchestrator.StateConnectedVerified); err != nil {
			t.Fatalf("cycle %d WaitForState(ConnectedVerified): %v", cycle, err)
		}
		dResp := sim.HandleEnvelope(ctx, &enginev1.EngineEnvelope{
			RequestId: fmt.Sprintf("d-%d", cycle),
			Body: &enginev1.EngineEnvelope_Request{
				Request: &enginev1.EngineRequest{
					Method: &enginev1.EngineRequest_Disconnect{Disconnect: &enginev1.DisconnectRequest{}},
				},
			},
		})
		if dResp.GetResponse().GetError() != nil {
			t.Fatalf("cycle %d disconnect err: %+v", cycle, dResp.GetResponse().GetError())
		}
		if err := sim.WaitForState(ctx, orchestrator.StateIdle); err != nil {
			t.Fatalf("cycle %d WaitForState(Idle): %v", cycle, err)
		}
	}

	// HandleBytes rejects zero-length and >256 KiB payloads cleanly.
	if _, err := sim.HandleBytes(ctx, nil); !errors.Is(err, rpc.ErrEmptyFrame) {
		t.Fatalf("expected ErrEmptyFrame, got %v", err)
	}
	if _, err := sim.HandleBytes(ctx, bytes.Repeat([]byte("a"), int(rpc.MaxFrameBytes)+1)); !errors.Is(err, rpc.ErrFrameTooLarge) {
		t.Fatalf("expected ErrFrameTooLarge, got %v", err)
	}
}

func TestSimulatorZapretAndHybridWatchdogStatus(t *testing.T) {
	sc, err := enginesim.LoadScenario("happy-path")
	if err != nil {
		t.Fatalf("LoadScenario: %v", err)
	}
	sc.Zapret.Strategies = []enginesim.ScenarioZapretStrat{
		{ID: "general_alt", DisplayName: "General ALT", Recommended: true},
		{ID: "general_mgts", DisplayName: "General MGTS"},
		{ID: "general_alt2", DisplayName: "General ALT2"},
		{ID: "general_alt3", DisplayName: "General ALT3"},
		{ID: "general_fake", DisplayName: "General FAKE"},
	}

	tests := []struct {
		name            string
		mode            enginev1.ConnectionMode
		wantZapret      bool
		wantVPNActive   bool
		wantStandbyReas enginev1.WatchdogStandbyUnavailableReason
	}{
		{
			name:            "vpn",
			mode:            enginev1.ConnectionMode_CONNECTION_MODE_VPN,
			wantZapret:      false,
			wantVPNActive:   true,
			wantStandbyReas: enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSPECIFIED,
		},
		{
			name:            "zapret",
			mode:            enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET,
			wantZapret:      true,
			wantVPNActive:   false,
			wantStandbyReas: enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_ZAPRET_MODE,
		},
		{
			name:            "hybrid",
			mode:            enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
			wantZapret:      true,
			wantVPNActive:   true,
			wantStandbyReas: enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSPECIFIED,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			sim, err := enginesim.NewSimulator(sc, enginesim.WithStepScale(0))
			if err != nil {
				t.Fatalf("NewSimulator: %v", err)
			}
			defer sim.Close()

			sub, _, _ := sim.Bus().Subscribe(0, 64)
			defer sim.Bus().Unsubscribe(sub)

			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()

			probeResp := sim.HandleEnvelope(ctx, &enginev1.EngineEnvelope{
				RequestId: "probe",
				Body: &enginev1.EngineEnvelope_Request{
					Request: &enginev1.EngineRequest{
						Method: &enginev1.EngineRequest_StartZapretAutoProbe{
							StartZapretAutoProbe: &enginev1.StartZapretAutoProbeRequest{},
						},
					},
				},
			}).GetResponse().GetStartZapretAutoProbe()
			if probeResp.GetTotalSteps() != 5 {
				t.Fatalf("TotalSteps=%d, want 5", probeResp.GetTotalSteps())
			}

			deadline := time.After(3 * time.Second)
			for done := false; !done; {
				if ev, ok := sub.TryNext(); ok {
					if sp := ev.GetStepProgress(); sp != nil && sp.GetOperationId() == probeResp.GetOperationId() && sp.GetFinished() {
						done = true
					}
					continue
				}
				select {
				case <-sub.Notify():
				case <-deadline:
					t.Fatal("timed out waiting for StartZapretAutoProbe")
				}
			}

			cResp := sim.HandleEnvelope(ctx, &enginev1.EngineEnvelope{
				RequestId: "conn",
				Body: &enginev1.EngineEnvelope_Request{
					Request: &enginev1.EngineRequest{
						Method: &enginev1.EngineRequest_Connect{
							Connect: &enginev1.ConnectRequest{Mode: tc.mode},
						},
					},
				},
			})
			if cResp.GetResponse().GetError() != nil {
				t.Fatalf("Connect error: %+v", cResp.GetResponse().GetError())
			}
			if err := sim.WaitForState(ctx, orchestrator.StateConnectedVerified); err != nil {
				t.Fatalf("WaitForState: %v", err)
			}

			snap := sim.HandleEnvelope(ctx, &enginev1.EngineEnvelope{
				RequestId: "snap",
				Body: &enginev1.EngineEnvelope_Request{
					Request: &enginev1.EngineRequest{
						Method: &enginev1.EngineRequest_GetSnapshot{GetSnapshot: &enginev1.GetSnapshotRequest{}},
					},
				},
			}).GetResponse().GetGetSnapshot()
			wd := snap.GetStatus().GetWatchdog()
			if wd.GetActive() != tc.wantVPNActive || wd.GetStandbyUnavailableReason() != tc.wantStandbyReas {
				t.Fatalf("unexpected VPN Watchdog fields: %+v", wd)
			}
			zw := wd.GetZapret()
			if !tc.wantZapret {
				if zw != nil {
					t.Fatalf("expected nil Watchdog.Zapret in VPN mode, got %+v", zw)
				}
				return
			}
			if zw == nil || !zw.GetActive() || zw.GetActiveStrategyId() != "general_alt" || len(zw.GetReserves()) != 3 {
				t.Fatalf("expected active ZapretWatchdogStatus with 3 reserves, got %+v", zw)
			}

			// Manual selection via SetZapretConfig sets ManualMode and records history.
			mResp := sim.HandleEnvelope(ctx, &enginev1.EngineEnvelope{
				RequestId: "manual",
				Body: &enginev1.EngineEnvelope_Request{
					Request: &enginev1.EngineRequest{
						Method: &enginev1.EngineRequest_SetZapretConfig{
							SetZapretConfig: &enginev1.SetZapretConfigRequest{
								StrategyId: "general_mgts",
							},
						},
					},
				},
			})
			if mResp.GetResponse().GetError() != nil {
				t.Fatalf("SetZapretConfig error: %+v", mResp.GetResponse().GetError())
			}
			snapAfter := sim.HandleEnvelope(ctx, &enginev1.EngineEnvelope{
				RequestId: "snap2",
				Body: &enginev1.EngineEnvelope_Request{
					Request: &enginev1.EngineRequest{
						Method: &enginev1.EngineRequest_GetSnapshot{GetSnapshot: &enginev1.GetSnapshotRequest{}},
					},
				},
			}).GetResponse().GetGetSnapshot()
			zwAfter := snapAfter.GetStatus().GetWatchdog().GetZapret()
			if !zwAfter.GetManualMode() || zwAfter.GetActiveStrategyId() != "general_mgts" || zwAfter.GetLastSwitch().GetKind() != enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_MANUAL_SELECTED {
				t.Fatalf("expected manual mode and switch record, got %+v", zwAfter)
			}
		})
	}
}
