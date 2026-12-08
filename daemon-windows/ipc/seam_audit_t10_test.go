//go:build windows

package ipc

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
)

func TestValidatorWindowsAppRulesAndProviderTargetTag(t *testing.T) {
	v := NewValidator(nil)

	// Valid Windows paths in settings.rules.app_rules MUST be accepted.
	validApps := []string{
		`C:\Games\Launcher\launcher.exe`,
		`C:\Program Files\My App - Client\app.exe`,
		`discord.exe`,
	}
	if errEnv := v.ValidateEnvelope(&enginev1.EngineEnvelope{
		RequestId: "req-win-app-rules-ok",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_SetSettings{
					SetSettings: &enginev1.SetSettingsRequest{
						Settings: &enginev1.Settings{
							Rules: &enginev1.RulesConfig{
								AppRules: validApps,
							},
						},
					},
				},
			},
		},
	}); errEnv != nil {
		t.Fatalf("expected valid Windows paths in app_rules to pass, got %+v", errEnv)
	}

	// Invalid app_rules MUST be rejected.
	badApps := []string{
		"",
		"   ",
		`..\..\Windows\System32\cmd.exe`,
		`-flag`,
		"--dpi-desync=fake",
		"launcher.exe\n--evil",
	}
	for i, bad := range badApps {
		reqID := fmt.Sprintf("req-bad-app-%d", i)
		errEnv := v.ValidateEnvelope(&enginev1.EngineEnvelope{
			RequestId: reqID,
			Body: &enginev1.EngineEnvelope_Request{
				Request: &enginev1.EngineRequest{
					Method: &enginev1.EngineRequest_SetSettings{
						SetSettings: &enginev1.SetSettingsRequest{
							Settings: &enginev1.Settings{
								Rules: &enginev1.RulesConfig{
									AppRules: []string{bad},
								},
							},
						},
					},
				},
			},
		})
		if errEnv == nil || errEnv.GetRequestId() != reqID ||
			errEnv.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
			t.Fatalf("expected app_rules %q to be rejected with INVALID_ARGUMENT, got %+v", bad, errEnv)
		}
	}

	// Valid provider outbound tags containing '/' and ' - ' MUST be accepted in ConnectRequest.target_tag.
	validTags := []string{
		"",
		"NL/AMS - Reality",
		"🇩🇪 Germany / Frankfurt - VLESS",
		"proxy-de",
	}
	for i, tag := range validTags {
		if errEnv := v.ValidateEnvelope(&enginev1.EngineEnvelope{
			RequestId: fmt.Sprintf("req-tag-ok-%d", i),
			Body: &enginev1.EngineEnvelope_Request{
				Request: &enginev1.EngineRequest{
					Method: &enginev1.EngineRequest_Connect{
						Connect: &enginev1.ConnectRequest{
							TargetTag: tag,
						},
					},
				},
			},
		}); errEnv != nil {
			t.Fatalf("expected valid target_tag %q to pass, got %+v", tag, errEnv)
		}
	}

	// Invalid target_tag values MUST be rejected.
	badTags := []string{
		"   ",
		"-leading-dash",
		"--raw-flag",
		"../traversal",
		"tag\ninjected",
	}
	for i, tag := range badTags {
		reqID := fmt.Sprintf("req-tag-bad-%d", i)
		errEnv := v.ValidateEnvelope(&enginev1.EngineEnvelope{
			RequestId: reqID,
			Body: &enginev1.EngineEnvelope_Request{
				Request: &enginev1.EngineRequest{
					Method: &enginev1.EngineRequest_Connect{
						Connect: &enginev1.ConnectRequest{
							TargetTag: tag,
						},
					},
				},
			},
		})
		if errEnv == nil || errEnv.GetRequestId() != reqID ||
			errEnv.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
			t.Fatalf("expected invalid target_tag %q to be rejected with INVALID_ARGUMENT, got %+v", tag, errEnv)
		}
	}
}

func TestValidatorZapretUserListControlCharsBeforeComment(t *testing.T) {
	v := NewValidator(nil)

	errEnv := v.ValidateEnvelope(&enginev1.EngineEnvelope{
		RequestId: "req-comment-newline-inject",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_WriteZapretUserList{
					WriteZapretUserList: &enginev1.WriteZapretUserListRequest{
						Lines: []string{"# comment\n--dpi-desync=fake"},
					},
				},
			},
		},
	})
	if errEnv == nil || errEnv.GetRequestId() != "req-comment-newline-inject" ||
		errEnv.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("expected comment with embedded newline to be rejected with INVALID_ARGUMENT, got %+v", errEnv)
	}
}

func TestValidatorDeleteSubscriptionOptionalID(t *testing.T) {
	v := NewValidator(nil)

	// Empty subscription_id MUST be allowed (resolves active subscription).
	if errEnv := v.ValidateEnvelope(&enginev1.EngineEnvelope{
		RequestId: "req-del-empty",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_DeleteSubscription{
					DeleteSubscription: &enginev1.DeleteSubscriptionRequest{
						SubscriptionId: "",
					},
				},
			},
		},
	}); errEnv != nil {
		t.Fatalf("expected empty DeleteSubscription.subscription_id to pass, got %+v", errEnv)
	}

	// Valid non-empty subscription_id MUST pass.
	if errEnv := v.ValidateEnvelope(&enginev1.EngineEnvelope{
		RequestId: "req-del-valid",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_DeleteSubscription{
					DeleteSubscription: &enginev1.DeleteSubscriptionRequest{
						SubscriptionId: "sub-1234abcd",
					},
				},
			},
		},
	}); errEnv != nil {
		t.Fatalf("expected valid DeleteSubscription.subscription_id to pass, got %+v", errEnv)
	}

	// Malformed non-empty subscription_id MUST be rejected.
	for i, bad := range []string{"../evil", "--flag"} {
		reqID := fmt.Sprintf("req-del-bad-%d", i)
		errEnv := v.ValidateEnvelope(&enginev1.EngineEnvelope{
			RequestId: reqID,
			Body: &enginev1.EngineEnvelope_Request{
				Request: &enginev1.EngineRequest{
					Method: &enginev1.EngineRequest_DeleteSubscription{
						DeleteSubscription: &enginev1.DeleteSubscriptionRequest{
							SubscriptionId: bad,
						},
					},
				},
			},
		})
		if errEnv == nil || errEnv.GetRequestId() != reqID ||
			errEnv.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
			t.Fatalf("expected malformed DeleteSubscription.subscription_id %q to be rejected, got %+v", bad, errEnv)
		}
	}
}

func TestPipeServerSubscribeEventsResponseStrictlyBeforeEvents(t *testing.T) {
	pipeName := uniqueTestPipeName(t, "sub-order")
	srv, err := NewPipeServer(PipeServerConfig{
		PipeName: pipeName,
	})
	if err != nil {
		t.Fatalf("NewPipeServer: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	serveDone := make(chan error, 1)
	go func() {
		serveDone <- srv.Serve(ctx)
	}()
	defer func() {
		cancel()
		_ = srv.Close()
		<-serveDone
	}()

	// Continuously publish events while clients subscribe to verify response-before-event ordering.
	pubDone := make(chan struct{})
	go func() {
		defer close(pubDone)
		ticker := time.NewTicker(time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				srv.RPCServer().Bus().Publish(&enginev1.EngineEvent{
					Payload: &enginev1.EngineEvent_TimelineEvent{
						TimelineEvent: &enginev1.TimelineEvent{
							Entry: &enginev1.TimelineEntry{Summary: "tick"},
						},
					},
				})
			}
		}
	}()
	defer func() {
		cancel()
		<-pubDone
	}()

	for i := 0; i < 15; i++ {
		dCtx, dCancel := context.WithTimeout(context.Background(), 3*time.Second)
		conn, err := DialPipe(dCtx, pipeName)
		dCancel()
		if err != nil {
			t.Fatalf("iter %d: DialPipe: %v", i, err)
		}

		reqID := fmt.Sprintf("req-sub-order-%d", i)
		if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
			RequestId: reqID,
			Body: &enginev1.EngineEnvelope_Request{
				Request: &enginev1.EngineRequest{
					Method: &enginev1.EngineRequest_SubscribeEvents{
						SubscribeEvents: &enginev1.SubscribeEventsRequest{LastSeenSeq: 0},
					},
				},
			},
		}); err != nil {
			_ = conn.Close()
			t.Fatalf("iter %d: WriteEnvelope: %v", i, err)
		}

		first, err := rpc.ReadEnvelope(conn)
		if err != nil {
			_ = conn.Close()
			t.Fatalf("iter %d: ReadEnvelope(first): %v", i, err)
		}
		if first.GetResponse().GetSubscribeEvents() == nil || first.GetRequestId() != reqID {
			_ = conn.Close()
			t.Fatalf("iter %d: expected SubscribeEventsResponse first with request_id=%q, got %+v", i, reqID, first)
		}

		second, err := rpc.ReadEnvelope(conn)
		if err != nil {
			_ = conn.Close()
			t.Fatalf("iter %d: ReadEnvelope(second): %v", i, err)
		}
		if second.GetEvent() == nil {
			_ = conn.Close()
			t.Fatalf("iter %d: expected EngineEvent after SubscribeEventsResponse, got %+v", i, second)
		}
		_ = conn.Close()
	}
}

func TestPipeServerNegativeContractEventBufferOverflowSeqGap(t *testing.T) {
	fixturePath := filepath.Join("..", "..", "testdata", "contracts", "rpc_wire_negative.json")
	raw, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("read contract fixture: %v", err)
	}
	var doc negativeFixture
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal contract fixture: %v", err)
	}
	var foundCase bool
	for _, rawCase := range doc.NegativeCases {
		var hdr struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(rawCase, &hdr); err == nil && hdr.ID == "NEG-EVENT-BUFFER-OVERFLOW-SEQ-GAP" {
			foundCase = true
			break
		}
	}
	if !foundCase {
		t.Fatal("NEG-EVENT-BUFFER-OVERFLOW-SEQ-GAP not found in rpc_wire_negative.json")
	}

	pipeName := uniqueTestPipeName(t, "neg-overflow")
	rpcSrv := rpc.NewServer(nil)
	rpcSrv.RegisterHandler(rpc.MethodGetSnapshot, func(_ context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
		return &enginev1.EngineResponse{
			Result: &enginev1.EngineResponse_GetSnapshot{
				GetSnapshot: &enginev1.GetSnapshotResponse{
					Status: &enginev1.EngineStatus{
						State: enginev1.ConnectionState_CONNECTION_STATE_IDLE,
					},
				},
			},
		}
	})

	srv, err := NewPipeServer(PipeServerConfig{
		PipeName:  pipeName,
		RPCServer: rpcSrv,
	})
	if err != nil {
		t.Fatalf("NewPipeServer: %v", err)
	}

	ctx, cancel := context.WithCancel(context.Background())
	serveDone := make(chan error, 1)
	go func() {
		serveDone <- srv.Serve(ctx)
	}()
	defer func() {
		cancel()
		_ = srv.Close()
		<-serveDone
	}()

	dCtx, dCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer dCancel()
	conn, err := DialPipe(dCtx, pipeName)
	if err != nil {
		t.Fatalf("DialPipe: %v", err)
	}
	defer func() { _ = conn.Close() }()

	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-sub-overflow",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_SubscribeEvents{
					SubscribeEvents: &enginev1.SubscribeEventsRequest{LastSeenSeq: 0},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(SubscribeEvents): %v", err)
	}

	subResp, err := rpc.ReadEnvelope(conn)
	if err != nil {
		t.Fatalf("ReadEnvelope(SubscribeEvents): %v", err)
	}
	if subResp.GetResponse().GetSubscribeEvents() == nil {
		t.Fatalf("expected SubscribeEventsResponse, got %+v", subResp)
	}

	// Flood enough 2 KiB events to saturate the 64 KiB kernel pipe buffer + writeCh (64)
	// + Subscriber queue (64) without reading on the client, forcing an EventGap / seq gap.
	const burstCount = 300
	padding := strings.Repeat("x", 2048)
	for i := 0; i < burstCount; i++ {
		rpcSrv.Bus().Publish(&enginev1.EngineEvent{
			Payload: &enginev1.EngineEvent_TimelineEvent{
				TimelineEvent: &enginev1.TimelineEvent{
					Entry: &enginev1.TimelineEntry{Summary: fmt.Sprintf("burst-%d-%s", i, padding)},
				},
			},
		})
	}

	var (
		lastSeq  uint64
		gapFound bool
	)
	for i := 0; i < burstCount; i++ {
		env, err := rpc.ReadEnvelope(conn)
		if err != nil {
			t.Fatalf("ReadEnvelope(event %d): %v", i, err)
		}
		ev := env.GetEvent()
		if ev == nil {
			t.Fatalf("expected EngineEvent, got %+v", env)
		}
		if ev.GetGap() != nil {
			if ev.GetGap().GetDroppedCount() == 0 {
				t.Fatalf("expected EventGap.DroppedCount > 0, got %+v", ev.GetGap())
			}
			gapFound = true
			break
		}
		if lastSeq > 0 && ev.GetSeq() > lastSeq+1 {
			gapFound = true
			break
		}
		lastSeq = ev.GetSeq()
		if lastSeq >= burstCount {
			break
		}
	}
	if !gapFound {
		t.Fatalf("expected EventGap or seq gap after %d-event burst without client reads", burstCount)
	}

	// Client immediately calls GetSnapshot upon gap detection.
	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-snap-after-gap",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_GetSnapshot{
					GetSnapshot: &enginev1.GetSnapshotRequest{},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(GetSnapshot): %v", err)
	}

	var gotSnap bool
	for i := 0; i < burstCount+5; i++ {
		env, err := rpc.ReadEnvelope(conn)
		if err != nil {
			t.Fatalf("ReadEnvelope(after GetSnapshot): %v", err)
		}
		if env.GetRequestId() == "req-snap-after-gap" && env.GetResponse().GetGetSnapshot() != nil {
			gotSnap = true
			break
		}
	}
	if !gotSnap {
		t.Fatal("did not receive GetSnapshotResponse after gap detection")
	}
}

func TestValidatorTestRouteProcessPaths(t *testing.T) {
	v := NewValidator(nil)

	validProcs := []string{
		`steam.exe`,
		`C:\Program Files\My App - Client\app.exe`,
		`C:\Program Files (x86)\Steam\steam.exe`,
		`C:\Games\Launcher\`,
		`C:/Games/Launcher`,
	}
	for i, proc := range validProcs {
		if errEnv := v.ValidateEnvelope(&enginev1.EngineEnvelope{
			RequestId: fmt.Sprintf("req-tr-proc-ok-%d", i),
			Body: &enginev1.EngineEnvelope_Request{
				Request: &enginev1.EngineRequest{
					Method: &enginev1.EngineRequest_TestRoute{
						TestRoute: &enginev1.TestRouteRequest{
							ProcessName: proc,
							Domain:      "example.com",
						},
					},
				},
			},
		}); errEnv != nil {
			t.Fatalf("expected valid test_route.process_name %q to pass, got %+v", proc, errEnv)
		}
	}

	badProcs := []string{
		`..\..\Windows\System32\cmd.exe`,
		`C:\Games\..\secret\app.exe`,
		`-flag`,
		`--dpi-desync=fake`,
		`app.exe|whoami`,
		"app.exe\n--evil",
	}
	for i, proc := range badProcs {
		reqID := fmt.Sprintf("req-tr-proc-bad-%d", i)
		errEnv := v.ValidateEnvelope(&enginev1.EngineEnvelope{
			RequestId: reqID,
			Body: &enginev1.EngineEnvelope_Request{
				Request: &enginev1.EngineRequest{
					Method: &enginev1.EngineRequest_TestRoute{
						TestRoute: &enginev1.TestRouteRequest{
							ProcessName: proc,
						},
					},
				},
			},
		})
		if errEnv == nil || errEnv.GetRequestId() != reqID ||
			errEnv.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
			t.Fatalf("expected test_route.process_name %q to be rejected with INVALID_ARGUMENT, got %+v", proc, errEnv)
		}
	}
}
