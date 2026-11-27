//go:build windows

package ipc

import (
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
	"golang.org/x/sys/windows"
	"google.golang.org/protobuf/proto"
)

func uniqueTestPipeName(t *testing.T, suffix string) string {
	t.Helper()
	return fmt.Sprintf(`\\.\pipe\gungnir-vpn-test-%d-%s-%d`, os.Getpid(), suffix, time.Now().UnixNano())
}

func TestBuildPipeSecurityAttributes(t *testing.T) {
	sa, err := BuildPipeSecurityAttributes(DefaultPipeSDDL)
	if err != nil {
		t.Fatalf("BuildPipeSecurityAttributes(DefaultPipeSDDL): %v", err)
	}
	if sa == nil || sa.SecurityDescriptor == nil {
		t.Fatal("expected non-nil SecurityAttributes and SecurityDescriptor")
	}
	sddlOut := sa.SecurityDescriptor.String()
	if !strings.Contains(sddlOut, "IU") && !strings.Contains(sddlOut, "S-1-5-4") {
		t.Fatalf("expected INTERACTIVE (IU / S-1-5-4) ACE in pipe SDDL, got %q", sddlOut)
	}
	if !strings.Contains(sddlOut, "BU") && !strings.Contains(sddlOut, "S-1-5-32-545") {
		t.Fatalf("expected Users (BU) ACE in pipe SDDL, got %q", sddlOut)
	}

	// Negative: empty or malformed SDDL must fail.
	if _, err := BuildPipeSecurityAttributes(""); err == nil {
		t.Fatal("expected error for empty SDDL")
	}
	if _, err := BuildPipeSecurityAttributes("INVALID_SDDL_STRING"); err == nil {
		t.Fatal("expected error for malformed SDDL")
	}
}

func TestPipeServerPeerVerificationAndExtensibleHandlers(t *testing.T) {
	pipeName := uniqueTestPipeName(t, "peer-ext")
	acceptedCh := make(chan PeerIdentity, 2)

	srv, err := NewPipeServer(PipeServerConfig{
		PipeName: pipeName,
		PeerPolicy: PeerPolicy{
			RequireInteractiveSession: true,
			AllowSameOwnerSessionZero: true,
		},
		OnPeerAccept: func(id PeerIdentity) {
			acceptedCh <- id
		},
	})
	if err != nil {
		t.Fatalf("NewPipeServer: %v", err)
	}

	// Register a downstream handler dynamically (simulating T-11 / T-18a / T-20).
	srv.RegisterHandler(rpc.MethodCheckUpdate, func(_ context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
		return &enginev1.EngineResponse{
			Result: &enginev1.EngineResponse_CheckUpdate{
				CheckUpdate: &enginev1.CheckUpdateResponse{
					UpdateAvailable: false,
					CurrentVersion:  "1.0.0",
				},
			},
		}
	})

	ctx, cancel := context.WithCancel(context.Background())
	serveDone := make(chan error, 1)
	go func() {
		serveDone <- srv.Serve(ctx)
	}()
	defer func() {
		cancel()
		_ = srv.Close()
		// Idempotent second Close.
		_ = srv.Close()
		<-serveDone
	}()

	dialCtx, dialCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer dialCancel()
	conn, err := DialPipe(dialCtx, pipeName)
	if err != nil {
		t.Fatalf("DialPipe: %v", err)
	}
	defer func() { _ = conn.Close() }()

	// Verify Hello RPC.
	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-hello-1",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_Hello{
					Hello: &enginev1.HelloRequest{ProtocolVersion: rpc.ProtocolVersion, ClientName: "test"},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(Hello): %v", err)
	}
	resp, err := rpc.ReadEnvelope(conn)
	if err != nil {
		t.Fatalf("ReadEnvelope(Hello): %v", err)
	}
	if resp.GetRequestId() != "req-hello-1" || !resp.GetResponse().GetHello().GetCompatible() {
		t.Fatalf("unexpected Hello response: %+v", resp)
	}

	// Verify peer identity was verified with our PID and non-empty owner SID.
	select {
	case peer := <-acceptedCh:
		if peer.PID != uint32(os.Getpid()) {
			t.Fatalf("expected peer PID %d, got %d", os.Getpid(), peer.PID)
		}
		if peer.OwnerSID == "" {
			t.Fatal("expected non-empty peer OwnerSID")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for peer verification callback")
	}

	// Verify dynamically registered CheckUpdate handler works over the real Named Pipe.
	if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-upd-99",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_CheckUpdate{
					CheckUpdate: &enginev1.CheckUpdateRequest{},
				},
			},
		},
	}); err != nil {
		t.Fatalf("WriteEnvelope(CheckUpdate): %v", err)
	}
	updResp, err := rpc.ReadEnvelope(conn)
	if err != nil {
		t.Fatalf("ReadEnvelope(CheckUpdate): %v", err)
	}
	if updResp.GetRequestId() != "req-upd-99" || updResp.GetResponse().GetCheckUpdate().GetCurrentVersion() != "1.0.0" {
		t.Fatalf("unexpected CheckUpdate response: %+v", updResp)
	}
}

func TestPipeServerRejectsUnauthorizedPeer(t *testing.T) {
	pipeName := uniqueTestPipeName(t, "peer-reject")
	rejectedCh := make(chan error, 1)

	srv, err := NewPipeServer(PipeServerConfig{
		PipeName: pipeName,
		PeerPolicy: PeerPolicy{
			AllowedSIDs: []string{"S-1-5-21-0-0-0-99999"},
		},
		OnPeerReject: func(err error) {
			rejectedCh <- err
		},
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

	dialCtx, dialCancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer dialCancel()
	conn, err := DialPipe(dialCtx, pipeName)
	if err != nil {
		t.Fatalf("DialPipe: %v", err)
	}
	defer func() { _ = conn.Close() }()

	select {
	case rejErr := <-rejectedCh:
		if rejErr == nil {
			t.Fatal("expected non-nil rejection error")
		}
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for peer rejection")
	}

	// Server must have disconnected the pipe before accepting RPC frames.
	_ = rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
		RequestId: "req-rejected",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_Hello{Hello: &enginev1.HelloRequest{}},
			},
		},
	})
	if _, err := rpc.ReadEnvelope(conn); err == nil {
		t.Fatal("expected read from rejected peer connection to fail")
	}
}

type negativeFixture struct {
	NegativeCases []json.RawMessage `json:"negative_cases"`
}

type zeroTrustCase struct {
	RequestID         string `json:"request_id"`
	Field             string `json:"field"`
	Value             string `json:"value"`
	ExpectedErrorCode string `json:"expected_error_code"`
}

func TestNegativeContractFixtureRPCWireNegative(t *testing.T) {
	fixturePath := filepath.Join("..", "..", ".contracts", "fixtures", "rpc_wire_negative.json")
	raw, err := os.ReadFile(fixturePath)
	if err != nil {
		t.Fatalf("read contract fixture %s: %v", fixturePath, err)
	}
	var doc negativeFixture
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatalf("unmarshal contract fixture: %v", err)
	}
	if len(doc.NegativeCases) == 0 {
		t.Fatal("expected non-empty negative_cases in fixture")
	}

	pipeName := uniqueTestPipeName(t, "neg-fixture")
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

	dial := func(t *testing.T) (conn interface {
		Read([]byte) (int, error)
		Write([]byte) (int, error)
		Close() error
	}) {
		t.Helper()
		dCtx, dCancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer dCancel()
		c, err := DialPipe(dCtx, pipeName)
		if err != nil {
			t.Fatalf("DialPipe: %v", err)
		}
		return c
	}

	for _, rawCase := range doc.NegativeCases {
		var hdr struct {
			ID string `json:"id"`
		}
		if err := json.Unmarshal(rawCase, &hdr); err != nil {
			t.Fatalf("unmarshal case header: %v", err)
		}

		switch hdr.ID {
		case "NEG-REQ-ID-PRESERVED":
			t.Run(hdr.ID, func(t *testing.T) {
				var c struct {
					Input struct {
						RequestID string `json:"request_id"`
					} `json:"input"`
					Expected struct {
						ResponseRequestID string `json:"response_request_id"`
					} `json:"expected"`
				}
				if err := json.Unmarshal(rawCase, &c); err != nil {
					t.Fatalf("unmarshal %s: %v", hdr.ID, err)
				}
				conn := dial(t)
				defer func() { _ = conn.Close() }()

				// Missing method oneof -> INVALID_ARGUMENT preserving exact request_id.
				if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
					RequestId: c.Input.RequestID,
					Body:      &enginev1.EngineEnvelope_Request{Request: &enginev1.EngineRequest{}},
				}); err != nil {
					t.Fatalf("WriteEnvelope: %v", err)
				}
				resp, err := rpc.ReadEnvelope(conn)
				if err != nil {
					t.Fatalf("ReadEnvelope: %v", err)
				}
				if resp.GetRequestId() != c.Expected.ResponseRequestID {
					t.Fatalf("expected request_id %q, got %q", c.Expected.ResponseRequestID, resp.GetRequestId())
				}
				if resp.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
					t.Fatalf("expected INVALID_ARGUMENT, got %v", resp.GetResponse().GetError().GetCode())
				}
			})

		case "NEG-FRAME-TOO-LARGE":
			t.Run(hdr.ID, func(t *testing.T) {
				var c struct {
					Input struct {
						Length uint32 `json:"length_prefix_be_uint32"`
					} `json:"input"`
				}
				if err := json.Unmarshal(rawCase, &c); err != nil {
					t.Fatalf("unmarshal %s: %v", hdr.ID, err)
				}
				conn := dial(t)
				defer func() { _ = conn.Close() }()

				var prefix [4]byte
				binary.BigEndian.PutUint32(prefix[:], c.Input.Length)
				if _, err := conn.Write(prefix[:]); err != nil {
					t.Fatalf("write oversized header: %v", err)
				}
				resp, err := rpc.ReadEnvelope(conn)
				if err != nil {
					t.Fatalf("ReadEnvelope: %v", err)
				}
				if resp.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_FRAME_TOO_LARGE {
					t.Fatalf("expected FRAME_TOO_LARGE, got %v", resp.GetResponse().GetError().GetCode())
				}
			})

		case "NEG-FRAME-ZERO-LENGTH":
			t.Run(hdr.ID, func(t *testing.T) {
				conn := dial(t)
				defer func() { _ = conn.Close() }()

				if _, err := conn.Write([]byte{0, 0, 0, 0}); err != nil {
					t.Fatalf("write zero-length header: %v", err)
				}
				resp, err := rpc.ReadEnvelope(conn)
				if err != nil {
					t.Fatalf("ReadEnvelope: %v", err)
				}
				if resp.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_EMPTY_FRAME {
					t.Fatalf("expected EMPTY_FRAME, got %v", resp.GetResponse().GetError().GetCode())
				}
			})

		case "NEG-UNKNOWN-ENUM-FALLBACK":
			t.Run(hdr.ID, func(t *testing.T) {
				wire, err := proto.Marshal(&enginev1.EngineStatus{
					State:      enginev1.ConnectionState(99),
					ReasonCode: enginev1.ReasonCode(999),
				})
				if err != nil {
					t.Fatalf("marshal unknown enums: %v", err)
				}
				var decoded enginev1.EngineStatus
				if err := proto.Unmarshal(wire, &decoded); err != nil {
					t.Fatalf("unmarshal unknown enums: %v", err)
				}
			})

		case "NEG-ZERO-TRUST-RAW-CLI-AND-PATH-TRAVERSAL":
			t.Run(hdr.ID, func(t *testing.T) {
				var c struct {
					Cases []zeroTrustCase `json:"cases"`
				}
				if err := json.Unmarshal(rawCase, &c); err != nil {
					t.Fatalf("unmarshal %s: %v", hdr.ID, err)
				}
				conn := dial(t)
				defer func() { _ = conn.Close() }()

				for _, tc := range c.Cases {
					if err := rpc.WriteEnvelope(conn, &enginev1.EngineEnvelope{
						RequestId: tc.RequestID,
						Body: &enginev1.EngineEnvelope_Request{
							Request: &enginev1.EngineRequest{
								Method: &enginev1.EngineRequest_SetZapretConfig{
									SetZapretConfig: &enginev1.SetZapretConfigRequest{
										StrategyId: tc.Value,
									},
								},
							},
						},
					}); err != nil {
						t.Fatalf("WriteEnvelope(%s): %v", tc.RequestID, err)
					}
					resp, err := rpc.ReadEnvelope(conn)
					if err != nil {
						t.Fatalf("ReadEnvelope(%s): %v", tc.RequestID, err)
					}
					if resp.GetRequestId() != tc.RequestID {
						t.Fatalf("expected request_id %q, got %q", tc.RequestID, resp.GetRequestId())
					}
					if resp.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
						t.Fatalf("case %s: expected INVALID_ARGUMENT, got %v", tc.RequestID, resp.GetResponse().GetError().GetCode())
					}
				}
			})
		}
	}
}

func TestValidatorZapretManifestAndCIDRVsPathTraversal(t *testing.T) {
	v := NewValidator([]string{"general", "general-alt2"})

	// Non-manifest strategy ID must be rejected with exact request_id.
	errEnv := v.ValidateEnvelope(&enginev1.EngineEnvelope{
		RequestId: "req-non-manifest",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_SetZapretConfig{
					SetZapretConfig: &enginev1.SetZapretConfigRequest{
						StrategyId: "unknown-strategy-99",
					},
				},
			},
		},
	})
	if errEnv == nil || errEnv.GetRequestId() != "req-non-manifest" ||
		errEnv.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("expected INVALID_ARGUMENT with preserved request_id for non-manifest strategy, got %+v", errEnv)
	}

	// Manifest strategy ID must pass.
	if okEnv := v.ValidateEnvelope(&enginev1.EngineEnvelope{
		RequestId: "req-manifest-ok",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_SetZapretConfig{
					SetZapretConfig: &enginev1.SetZapretConfigRequest{
						StrategyId: "general-alt2",
					},
				},
			},
		},
	}); okEnv != nil {
		t.Fatalf("expected manifest strategy to pass, got %+v", okEnv)
	}

	// WriteZapretUserList: valid IPv4/IPv6 CIDRs + domains + comments MUST be accepted.
	if errEnv := v.ValidateEnvelope(&enginev1.EngineEnvelope{
		RequestId: "req-cidr-list-ok",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_WriteZapretUserList{
					WriteZapretUserList: &enginev1.WriteZapretUserListRequest{
						Lines: []string{
							"# User exclusions",
							"192.168.0.0/16",
							"10.0.0.0/8",
							"2001:db8::/32",
							"example.com",
						},
					},
				},
			},
		},
	}); errEnv != nil {
		t.Fatalf("expected valid CIDRs in WriteZapretUserList to pass, got %+v", errEnv)
	}

	// WriteZapretUserList: path traversal and non-CIDR slashes MUST be rejected.
	badListInputs := []string{
		`..\..\Windows\System32\cmd.exe`,
		"../../etc/passwd",
		"/etc/passwd",
		"foo/bar",
		"--dpi-desync=fake",
	}
	for i, bad := range badListInputs {
		reqID := fmt.Sprintf("req-bad-list-%d", i)
		errEnv := v.ValidateEnvelope(&enginev1.EngineEnvelope{
			RequestId: reqID,
			Body: &enginev1.EngineEnvelope_Request{
				Request: &enginev1.EngineRequest{
					Method: &enginev1.EngineRequest_WriteZapretUserList{
						WriteZapretUserList: &enginev1.WriteZapretUserListRequest{
							Lines: []string{bad},
						},
					},
				},
			},
		})
		if errEnv == nil || errEnv.GetRequestId() != reqID ||
			errEnv.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
			t.Fatalf("expected WriteZapretUserList(%q) to be rejected with INVALID_ARGUMENT and request_id %q, got %+v", bad, reqID, errEnv)
		}
	}

	// SetSettings domain_rules: valid IPv4/IPv6 CIDRs + domains MUST be accepted.
	if errEnv := v.ValidateEnvelope(&enginev1.EngineEnvelope{
		RequestId: "req-settings-cidr-ok",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_SetSettings{
					SetSettings: &enginev1.SetSettingsRequest{
						Settings: &enginev1.Settings{
							Rules: &enginev1.RulesConfig{
								AppRules: []string{"discord.exe", "chrome.exe"},
								DomainRules: []*enginev1.DomainRule{
									{Pattern: "192.168.0.0/16", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT},
									{Pattern: "2001:db8::/32", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT},
									{Pattern: "example.org", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_PROXY},
								},
							},
						},
					},
				},
			},
		},
	}); errEnv != nil {
		t.Fatalf("expected valid CIDRs in settings.rules.domain_rules to pass, got %+v", errEnv)
	}

	// SetSettings domain_rules: path traversal and non-CIDR slashes MUST be rejected.
	for i, bad := range badListInputs {
		reqID := fmt.Sprintf("req-bad-dom-%d", i)
		errEnv := v.ValidateEnvelope(&enginev1.EngineEnvelope{
			RequestId: reqID,
			Body: &enginev1.EngineEnvelope_Request{
				Request: &enginev1.EngineRequest{
					Method: &enginev1.EngineRequest_SetSettings{
						SetSettings: &enginev1.SetSettingsRequest{
							Settings: &enginev1.Settings{
								Rules: &enginev1.RulesConfig{
									DomainRules: []*enginev1.DomainRule{
										{Pattern: bad, Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT},
									},
								},
							},
						},
					},
				},
			},
		})
		if errEnv == nil || errEnv.GetRequestId() != reqID ||
			errEnv.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
			t.Fatalf("expected domain_rules(%q) to be rejected with INVALID_ARGUMENT and request_id %q, got %+v", bad, reqID, errEnv)
		}
	}

	// Verify windows error helper sanity.
	if errors.Is(ErrServerClosed, windows.ERROR_PIPE_BUSY) {
		t.Fatal("unexpected error match")
	}
}
