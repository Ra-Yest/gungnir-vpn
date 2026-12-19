package api_test

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
)

type fsmFixture struct {
	States []string `json:"states"`
}

type rpcNegativeFixture struct {
	NegativeCases []struct {
		ID                    string   `json:"id"`
		ForbiddenFieldNames   []string `json:"forbidden_field_names"`
		Input                 struct {
			RequestID                string `json:"request_id"`
			WireConnectionStateEnum  int32  `json:"wire_connection_state_enum"`
			WireReasonCodeEnum       int32  `json:"wire_reason_code_enum"`
		} `json:"input"`
		Expected struct {
			ResponseRequestID   string   `json:"response_request_id"`
			ForbiddenRequestIDs []string `json:"forbidden_request_ids"`
		} `json:"expected"`
	} `json:"negative_cases"`
}

type reasonsCatalog struct {
	SchemaVersion int `json:"schemaVersion"`
	Locale        string `json:"locale"`
	Reasons       map[string]struct {
		Code     string `json:"code"`
		Title    string `json:"title"`
		Hint     string `json:"hint"`
		Action   string `json:"action"`
		Severity string `json:"severity"`
	} `json:"reasons"`
}

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	return filepath.Clean(filepath.Join(wd, ".."))
}

func pascalToUpperSnake(name string) string {
	var b strings.Builder
	for i, r := range name {
		if i > 0 && r >= 'A' && r <= 'Z' {
			b.WriteByte('_')
		}
		b.WriteRune(r)
	}
	return strings.ToUpper(b.String())
}

func TestFSMStatesMatchContractFixture(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "testdata", "contracts", "fsm_transitions_v3_5.json"))
	if err != nil {
		t.Fatalf("read fsm fixture: %v", err)
	}
	var fixture fsmFixture
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("unmarshal fsm fixture: %v", err)
	}
	if len(fixture.States) != 17 {
		t.Fatalf("expected 17 canonical states, got %d", len(fixture.States))
	}

	enumDesc := enginev1.ConnectionState(0).Descriptor()
	for _, state := range fixture.States {
		enumName := protoreflect.Name("CONNECTION_STATE_" + pascalToUpperSnake(state))
		if enumDesc.Values().ByName(enumName) == nil {
			t.Errorf("missing ConnectionState enum value %q for FSM state %q", enumName, state)
		}
	}
	// 17 canonical states + UNSPECIFIED = 18
	if enumDesc.Values().Len() != 18 {
		t.Errorf("expected 18 ConnectionState values (UNSPECIFIED + 17 states), got %d", enumDesc.Values().Len())
	}
}

func TestReasonsCatalogSyncedAndMatchesProto(t *testing.T) {
	root := repoRoot(t)
	l10nBytes, err := os.ReadFile(filepath.Join(root, "api", "gen", "l10n", "reasons.ru.json"))
	if err != nil {
		t.Fatalf("read l10n reasons: %v", err)
	}
	dartBytes, err := os.ReadFile(filepath.Join(root, "api", "gen", "dart", "assets", "reasons.ru.json"))
	if err != nil {
		t.Fatalf("read dart asset reasons: %v", err)
	}
	if !bytes.Equal(l10nBytes, dartBytes) {
		t.Fatal("api/gen/l10n/reasons.ru.json and api/gen/dart/assets/reasons.ru.json are out of sync")
	}

	var catalog reasonsCatalog
	if err := json.Unmarshal(l10nBytes, &catalog); err != nil {
		t.Fatalf("unmarshal reasons.ru.json: %v", err)
	}
	if len(catalog.Reasons) != 18 {
		t.Fatalf("expected 18 reasons, got %d", len(catalog.Reasons))
	}

	enumDesc := enginev1.ReasonCode(0).Descriptor()
	for code, entry := range catalog.Reasons {
		if entry.Title == "" || entry.Hint == "" {
			t.Errorf("reason %s has empty title or hint", code)
		}
		if entry.Severity != "InlineNotice" && entry.Severity != "ReasonCard" {
			t.Errorf("reason %s has invalid severity %q", code, entry.Severity)
		}
		enumName := protoreflect.Name("REASON_CODE_" + code)
		if enumDesc.Values().ByName(enumName) == nil {
			t.Errorf("missing ReasonCode enum value %q", enumName)
		}
	}
	// 18 reason codes + UNSPECIFIED = 19
	if enumDesc.Values().Len() != 19 {
		t.Errorf("expected 19 ReasonCode values (UNSPECIFIED + 18 codes), got %d", enumDesc.Values().Len())
	}
}

func TestNoForbiddenRawJSONFieldsInProto(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "testdata", "contracts", "rpc_wire_negative.json"))
	if err != nil {
		t.Fatalf("read rpc_wire_negative.json: %v", err)
	}
	var fixture rpcNegativeFixture
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("unmarshal rpc_wire_negative.json: %v", err)
	}

	forbidden := map[string]bool{}
	for _, nc := range fixture.NegativeCases {
		for _, name := range nc.ForbiddenFieldNames {
			forbidden[strings.ToLower(name)] = true
		}
	}
	if len(forbidden) == 0 {
		t.Fatal("expected forbidden_field_names in fixture")
	}

	msgs := enginev1.File_engine_proto.Messages()
	for i := 0; i < msgs.Len(); i++ {
		msg := msgs.Get(i)
		fields := msg.Fields()
		for j := 0; j < fields.Len(); j++ {
			f := fields.Get(j)
			if forbidden[strings.ToLower(string(f.Name()))] || forbidden[strings.ToLower(f.JSONName())] {
				t.Errorf("message %s contains forbidden field %s (%s)", msg.Name(), f.Name(), f.JSONName())
			}
		}
	}
}

func TestEnvelopeRoundTripAndRequestIDPreservation(t *testing.T) {
	reqID := "req-42-abc"
	errEnv := &enginev1.EngineEnvelope{
		RequestId: reqID,
		Body: &enginev1.EngineEnvelope_Response{
			Response: &enginev1.EngineResponse{
				Result: &enginev1.EngineResponse_Error{
					Error: &enginev1.RpcError{
						Code:       enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
						Message:    "invalid zapret strategy_id",
						ReasonCode: enginev1.ReasonCode_REASON_CODE_CONFIG_INVALID,
					},
				},
			},
		},
	}

	opts := proto.MarshalOptions{Deterministic: true}
	wire1, err := opts.Marshal(errEnv)
	if err != nil {
		t.Fatalf("marshal 1: %v", err)
	}
	wire2, err := opts.Marshal(errEnv)
	if err != nil {
		t.Fatalf("marshal 2 (idempotency): %v", err)
	}
	if !bytes.Equal(wire1, wire2) {
		t.Fatal("deterministic proto marshal was not idempotent")
	}

	var decoded enginev1.EngineEnvelope
	if err := proto.Unmarshal(wire1, &decoded); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if decoded.GetRequestId() != reqID {
		t.Fatalf("expected request_id %q, got %q", reqID, decoded.GetRequestId())
	}
	if decoded.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("unexpected error code: %v", decoded.GetResponse().GetError().GetCode())
	}

	jsonBytes, err := protojson.Marshal(&decoded)
	if err != nil {
		t.Fatalf("protojson marshal: %v", err)
	}
	var decodedJSON enginev1.EngineEnvelope
	if err := protojson.Unmarshal(jsonBytes, &decodedJSON); err != nil {
		t.Fatalf("protojson unmarshal: %v", err)
	}
	if decodedJSON.GetRequestId() != reqID {
		t.Fatalf("protojson lost request_id: got %q", decodedJSON.GetRequestId())
	}
}

func TestUnknownFutureEnumValuesDoNotPanic(t *testing.T) {
	env := &enginev1.EngineEnvelope{
		RequestId: "req-future-enum",
		Body: &enginev1.EngineEnvelope_Event{
			Event: &enginev1.EngineEvent{
				Seq: 13,
				Payload: &enginev1.EngineEvent_StateChanged{
					StateChanged: &enginev1.StateChangedEvent{
						PreviousState: enginev1.ConnectionState(99),
						CurrentState:  enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED,
						ReasonCode:    enginev1.ReasonCode(999),
					},
				},
			},
		},
	}

	wire, err := proto.Marshal(env)
	if err != nil {
		t.Fatalf("marshal unknown enum: %v", err)
	}
	var decoded enginev1.EngineEnvelope
	if err := proto.Unmarshal(wire, &decoded); err != nil {
		t.Fatalf("unmarshal unknown enum: %v", err)
	}
	sc := decoded.GetEvent().GetStateChanged()
	if sc == nil {
		t.Fatal("expected StateChangedEvent")
	}
	if enginev1.ConnectionState_name[int32(sc.GetPreviousState())] != "" {
		t.Fatalf("expected unknown enum 99 not to match known name")
	}
	if _, err := protojson.Marshal(&decoded); err != nil {
		t.Fatalf("protojson marshal with unknown enum failed: %v", err)
	}
}

func TestWatchdogStatusAdditiveProtoRoundTrip(t *testing.T) {
	zapretStatus := &enginev1.ZapretWatchdogStatus{
		Active:                 true,
		ActiveStrategyId:       "general-alt",
		ManualMode:             false,
		ReserveTtlMs:           7200000,
		ReserveUpdatedAtUnixMs: 1700000000000,
		ReserveExpiresAtUnixMs: 1700007200000,
		LastHealthCheckUnixMs:  1700000010000,
		LastHealthCheckPassed:  true,
		LastAutoProbeAtUnixMs:  1700000000000,
		NextHealthCheckUnixMs:  1700000055000,
		QuarantinedCount:       1,
		LastReason:             "reserve_reprobe_passed",
		Reserves: []*enginev1.ZapretReserveStrategy{
			{
				StrategyId:       "general-alt2",
				Score:            100,
				LatencyMs:        24,
				VerifiedAtUnixMs: 1700000000000,
				ExpiresAtUnixMs:  1700007200000,
			},
			{
				StrategyId:       "general-alt13",
				Score:            90,
				LatencyMs:        31,
				VerifiedAtUnixMs: 1700000000000,
				ExpiresAtUnixMs:  1700007200000,
			},
		},
		Quarantined: []*enginev1.ZapretQuarantinedStrategy{
			{
				StrategyId:  "general",
				UntilUnixMs: 1700000120000,
				Strikes:     1,
				Reason:      "health_check_failed",
			},
		},
		LastSwitch: &enginev1.ZapretSwitchRecord{
			TimestampUnixMs: 1699999999000,
			Kind:            enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_ACTIVATED,
			FromStrategyId:  "general",
			ToStrategyId:    "general-alt",
			Reason:          "reserve_reprobe_passed",
			LatencyMs:       18,
		},
		History: []*enginev1.ZapretSwitchRecord{
			{
				TimestampUnixMs: 1699999999000,
				Kind:            enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_ACTIVATED,
				FromStrategyId:  "general",
				ToStrategyId:    "general-alt",
				Reason:          "reserve_reprobe_passed",
				LatencyMs:       18,
			},
		},
	}

	vpnWatchdog := &enginev1.WatchdogStatus{
		Active:                   true,
		CurrentNodeTag:           "node-2",
		EffectiveProfile:         enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL,
		ThresholdsSource:         enginev1.WatchdogThresholdsSource_WATCHDOG_THRESHOLDS_SOURCE_THRESHOLDS_FILE,
		StandbyNodeTag:           "node-3",
		StandbyTtlMs:             30000,
		StandbyUpdatedAtUnixMs:   1700000000000,
		StandbyExpiresAtUnixMs:   1700000030000,
		StandbyUnavailableReason: enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSPECIFIED,
		QuarantinedNodesCount:    1,
		LastAutoSwitch: &enginev1.WatchdogAutoSwitch{
			SwitchedAtUnixMs: 1699999995000,
			Kind:             enginev1.WatchdogAutoSwitchKind_WATCHDOG_AUTO_SWITCH_KIND_NODE,
			FromEntryId:      "entry-1",
			ToEntryId:        "entry-1",
			FromNodeTag:      "node-1",
			ToNodeTag:        "node-2",
			ReasonCode:       enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB,
		},
	}

	hybridWatchdog := proto.Clone(vpnWatchdog).(*enginev1.WatchdogStatus)
	hybridWatchdog.Zapret = proto.Clone(zapretStatus).(*enginev1.ZapretWatchdogStatus)

	cases := []struct {
		name   string
		status *enginev1.EngineStatus
	}{
		{
			name: "vpn",
			status: &enginev1.EngineStatus{
				State:             enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED,
				Mode:              enginev1.ConnectionMode_CONNECTION_MODE_VPN,
				ActiveEntryId:     "entry-1",
				ActiveOutboundTag: "node-2",
				Watchdog:          vpnWatchdog,
			},
		},
		{
			name: "zapret",
			status: &enginev1.EngineStatus{
				State: enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED,
				Mode:  enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET,
				Watchdog: &enginev1.WatchdogStatus{
					StandbyUnavailableReason: enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_ZAPRET_MODE,
					Zapret:                   zapretStatus,
				},
			},
		},
		{
			name: "hybrid",
			status: &enginev1.EngineStatus{
				State:             enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED,
				Mode:              enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
				ActiveEntryId:     "entry-1",
				ActiveOutboundTag: "node-2",
				Watchdog:          hybridWatchdog,
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			wire, err := proto.Marshal(tc.status)
			if err != nil {
				t.Fatalf("marshal EngineStatus: %v", err)
			}
			var decoded enginev1.EngineStatus
			if err := proto.Unmarshal(wire, &decoded); err != nil {
				t.Fatalf("unmarshal EngineStatus: %v", err)
			}
			if !proto.Equal(tc.status, &decoded) {
				t.Fatalf("WatchdogStatus roundtrip mismatch:\ngot:  %+v\nwant: %+v", decoded.GetWatchdog(), tc.status.GetWatchdog())
			}
			if _, err := protojson.Marshal(&decoded); err != nil {
				t.Fatalf("protojson marshal EngineStatus: %v", err)
			}
		})
	}
}
