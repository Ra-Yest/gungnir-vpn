package rpc

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func TestSchemaAndGeneratedParity(t *testing.T) {
	root := repoRoot(t)
	schemaBytes, err := os.ReadFile(filepath.Join(root, "api", "engine.schema.json"))
	if err != nil {
		t.Fatalf("read engine.schema.json: %v", err)
	}

	var doc struct {
		ProtocolVersion int               `json:"x-protocol-version"`
		MaxMessageBytes int               `json:"x-max-message-bytes"`
		Methods         []string          `json:"x-methods"`
		Events          []string          `json:"x-events"`
		RPCMethods      map[string]any    `json:"x-rpc-methods"`
		RPCEvents       map[string]string `json:"x-rpc-events"`
	}
	if err := json.Unmarshal(schemaBytes, &doc); err != nil {
		t.Fatalf("unmarshal engine.schema.json: %v", err)
	}

	if doc.ProtocolVersion != ProtocolVersion {
		t.Fatalf("protocol version mismatch: schema=%d gen=%d", doc.ProtocolVersion, ProtocolVersion)
	}
	if doc.MaxMessageBytes != MaxMessageBytes || MaxMessageBytes != 262144 {
		t.Fatalf("max message bytes mismatch: schema=%d gen=%d", doc.MaxMessageBytes, MaxMessageBytes)
	}
	if len(doc.Methods) != 16 || len(AllMethods) != 16 {
		t.Fatalf("expected 16 methods, got schema=%d gen=%d", len(doc.Methods), len(AllMethods))
	}
	for i, m := range doc.Methods {
		if AllMethods[i] != m || !IsValidMethod(m) {
			t.Fatalf("method mismatch at %d: schema=%q gen=%q", i, m, AllMethods[i])
		}
		if _, ok := doc.RPCMethods[m]; !ok {
			t.Fatalf("x-rpc-methods missing %q", m)
		}
	}
	if len(doc.Events) != 6 {
		t.Fatalf("expected 6 events, got %d", len(doc.Events))
	}
	for _, ev := range doc.Events {
		if !EventType(ev).IsValid() {
			t.Fatalf("event %q not valid in generated EventType", ev)
		}
		if _, ok := doc.RPCEvents[ev]; !ok {
			t.Fatalf("x-rpc-events missing %q", ev)
		}
	}

	// Verify api/gen/go matches engine/rpc generated sources (modulo package name).
	for _, name := range []string{"types_gen.go", "reasons_gen.go"} {
		apiGo, err := os.ReadFile(filepath.Join(root, "api", "gen", "go", name))
		if err != nil {
			t.Fatalf("read api/gen/go/%s: %v", name, err)
		}
		rpcGo, err := os.ReadFile(filepath.Join(root, "engine", "rpc", name))
		if err != nil {
			t.Fatalf("read engine/rpc/%s: %v", name, err)
		}
		normalized := strings.Replace(string(apiGo), "package apigen", "package rpc", 1)
		if normalized != string(rpcGo) {
			t.Fatalf("drift between api/gen/go/%s and engine/rpc/%s", name, name)
		}
	}
}

func TestReasonsCatalogParity(t *testing.T) {
	root := repoRoot(t)
	if len(AllReasonCodes) != 18 {
		t.Fatalf("expected 18 reason codes, got %d", len(AllReasonCodes))
	}

	for _, lang := range []string{"ru", "en"} {
		raw, err := os.ReadFile(filepath.Join(root, "api", "gen", "l10n", "reasons."+lang+".json"))
		if err != nil {
			t.Fatalf("read reasons.%s.json: %v", lang, err)
		}
		var entries map[string]struct {
			Severity    string `json:"severity"`
			ActionID    string `json:"actionId"`
			Title       string `json:"title"`
			Hint        string `json:"hint"`
			ActionLabel string `json:"actionLabel"`
		}
		if err := json.Unmarshal(raw, &entries); err != nil {
			t.Fatalf("unmarshal reasons.%s.json: %v", lang, err)
		}
		if len(entries) != 18 {
			t.Fatalf("reasons.%s.json: expected 18 entries, got %d", lang, len(entries))
		}
		for _, code := range AllReasonCodes {
			if !IsValidReasonCode(code) {
				t.Fatalf("reason code %q reported invalid", code)
			}
			item, ok := entries[string(code)]
			if !ok {
				t.Fatalf("reasons.%s.json missing code %q", lang, code)
			}
			meta := ReasonCatalog[code]
			if item.Severity != string(meta.Severity) || item.ActionID != meta.ActionID {
				t.Fatalf("reasons.%s.json metadata mismatch for %q", lang, code)
			}
			if item.Title == "" || item.Hint == "" {
				t.Fatalf("reasons.%s.json empty copy for %q", lang, code)
			}
		}
	}
}

func TestMessageSizeAndForbiddenRawJSONGuards(t *testing.T) {
	// Exactly at limit passes CheckMessageSize, +1 byte fails.
	atLimit := bytes.Repeat([]byte("a"), MaxMessageBytes)
	if err := CheckMessageSize(atLimit); err != nil {
		t.Fatalf("expected exact 256 KiB payload to pass size check, got %v", err)
	}
	overLimit := bytes.Repeat([]byte("a"), MaxMessageBytes+1)
	if err := CheckMessageSize(overLimit); !errors.Is(err, ErrMessageTooLarge) {
		t.Fatalf("expected ErrMessageTooLarge, got %v", err)
	}

	// MarshalMessage rejects oversized messages.
	big := DiagnosticsExportResponse{
		FileName:      "diag.log",
		CreatedAtUnix: 1700000000,
		SizeBytes:     MaxMessageBytes + 10,
		Masked:        true,
		Content:       strings.Repeat("x", MaxMessageBytes),
	}
	if _, err := MarshalMessage(big); !errors.Is(err, ErrMessageTooLarge) {
		t.Fatalf("expected ErrMessageTooLarge from MarshalMessage, got %v", err)
	}

	// Nested rawJson is strictly forbidden.
	nestedRaw := []byte(`{"jsonrpc":"2.0","id":"1","method":"subscription.add","params":{"nested":{"rawJson":"{}"}}}`)
	if _, err := ParseRequest(nestedRaw); !errors.Is(err, ErrForbiddenField) {
		t.Fatalf("expected ErrForbiddenField, got %v", err)
	}
}

func TestRPCRequestResponseAndEventRoundTrip(t *testing.T) {
	reqPayload := []byte(`{"jsonrpc":"2.0","id":"req-1","method":"route.test","params":{"target":"example.com"}}`)
	req, err := ParseRequest(reqPayload)
	if err != nil {
		t.Fatalf("ParseRequest: %v", err)
	}
	params, err := DecodeParams[RouteTestRequest](req)
	if err != nil {
		t.Fatalf("DecodeParams: %v", err)
	}
	if params.Target != "example.com" {
		t.Fatalf("unexpected target: %q", params.Target)
	}

	// Unknown fields in params must be rejected (zero-trust daemon validation).
	badReq := RpcRequest{
		JSONRPC: JSONRPCVersion,
		ID:      "req-2",
		Method:  MethodRouteTest,
		Params:  json.RawMessage(`{"target":"example.com","execPath":"C:\\evil.exe"}`),
	}
	if _, err := DecodeParams[RouteTestRequest](badReq); !errors.Is(err, ErrInvalidPayload) {
		t.Fatalf("expected ErrInvalidPayload on unknown field, got %v", err)
	}

	// RouteTestResult response round-trip.
	ruleIdx := int64(7)
	respBytes, err := EncodeResponse(req.ID, RouteTestResult{
		Target:            "example.com",
		OutboundTag:       "direct",
		MatchedRuleSource: "provider",
		RuleIndex:         &ruleIdx,
	})
	if err != nil {
		t.Fatalf("EncodeResponse: %v", err)
	}
	var resp RpcResponse
	if err := DecodeStrict(respBytes, &resp); err != nil {
		t.Fatalf("DecodeStrict response: %v", err)
	}
	var routeRes RouteTestResult
	if err := DecodeStrict(resp.Result, &routeRes); err != nil {
		t.Fatalf("DecodeStrict RouteTestResult: %v", err)
	}
	if routeRes.OutboundTag != "direct" || routeRes.RuleIndex == nil || *routeRes.RuleIndex != 7 {
		t.Fatalf("unexpected RouteTestResult: %+v", routeRes)
	}

	// Subscription with all Happ fields + ServerEntry round-trip.
	lat := int64(42)
	days := int64(112)
	sub := Subscription{
		ID:                  "sub-1",
		Title:               "My Provider",
		UpdateIntervalHours: 12,
		UserInfo: &UserInfo{
			UploadBytes:   1024,
			DownloadBytes: 2048,
			TotalBytes:    0,
			ExpireUnix:    1800000000,
			DaysRemaining: &days,
		},
		Announce:           "Maintenance tonight",
		AnnounceHash:       "abc123",
		SubExpireEnabled:   true,
		ExpireButtonLink:   "https://panel.example.invalid/renew",
		SupportURL:         "https://panel.example.invalid/support",
		ProfileWebPageURL:  "https://panel.example.invalid/cabinet",
		AlwaysHWIDEnabled:  true,
		ProviderAppMode:    PerAppProxyModeBypass,
		ProviderAppList:    []string{"com.example.bank"},
		AutoconnectEnabled: true,
		AutoconnectType:    AutoconnectTypeLowestdelay,
		NoLimitXHTTP:       true,
		RoutingEnabled:     true,
		ColorProfile:       "#22C79A",
		ProviderID:         "prov-01",
		Entries: []ServerEntry{
			{
				ID:             "entry-auto",
				SubscriptionID: "sub-1",
				Kind:           ServerEntryKindPool,
				Remarks:        "Finland Auto",
				LatencyMs:      &lat,
				NetworkTags:    []string{"wifi-fast", "lte-backup"},
				Favorite:       true,
			},
		},
	}
	subBytes, err := MarshalMessage(sub)
	if err != nil {
		t.Fatalf("MarshalMessage(Subscription): %v", err)
	}
	var subOut Subscription
	if err := DecodeStrict(subBytes, &subOut); err != nil {
		t.Fatalf("DecodeStrict(Subscription): %v", err)
	}
	if !subOut.AlwaysHWIDEnabled || !subOut.NoLimitXHTTP || subOut.AutoconnectType != AutoconnectTypeLowestdelay {
		t.Fatalf("Happ fields lost during round-trip: %+v", subOut)
	}
	if len(subOut.Entries) != 1 || subOut.Entries[0].Kind != ServerEntryKindPool {
		t.Fatalf("ServerEntry lost during round-trip: %+v", subOut.Entries)
	}

	// EventEnvelope with seq >= 1.
	evBytes, err := EncodeEvent(1, EventTypeStateChanged, StateChangedEvent{
		State:         ConnectionStateConnectedVerified,
		PreviousState: ConnectionStateConnectedUnverified,
		Mode:          OperationModeHybrid,
	})
	if err != nil {
		t.Fatalf("EncodeEvent: %v", err)
	}
	env, err := ParseEvent(evBytes)
	if err != nil {
		t.Fatalf("ParseEvent: %v", err)
	}
	if env.Seq != 1 || env.Type != EventTypeStateChanged {
		t.Fatalf("unexpected EventEnvelope: %+v", env)
	}

	// seq == 0 must fail.
	if _, err := EncodeEvent(0, EventTypeSpeed, SpeedEvent{}); !errors.Is(err, ErrInvalidPayload) {
		t.Fatalf("expected ErrInvalidPayload for seq=0, got %v", err)
	}
}

func TestValidateExternalHTTPSURL(t *testing.T) {
	valid := []string{
		"https://panel.example.invalid/renew",
		"https://example.com/support?lang=ru",
	}
	for _, u := range valid {
		if err := ValidateExternalHTTPSURL(u); err != nil {
			t.Fatalf("expected %q to be valid, got %v", u, err)
		}
	}

	invalid := []string{
		"",
		"http://panel.example.invalid/renew",
		"file:///C:/Windows/System32/calc.exe",
		"javascript:alert(1)",
		"cmd:calc",
		"ms-msdt:/id",
		`\\evil-server\share\payload.exe`,
	}
	for _, u := range invalid {
		if err := ValidateExternalHTTPSURL(u); !errors.Is(err, ErrInvalidURL) {
			t.Fatalf("expected %q to fail with ErrInvalidURL, got %v", u, err)
		}
	}
}

func TestNonZeroDefaultFieldsPreservedOnWire(t *testing.T) {
	// Settings: false/"" values for fields with non-zero schema defaults must be explicitly serialized
	// so Dart's fromJson (?? default) never flips them back to the default on Go->Dart IPC round-trips.
	settings := Settings{
		Language:         "en",
		Theme:            ThemeModeDark,
		Mode:             OperationModeVPN,
		MinimizeToTray:   false,
		GlobalHotkey:     "",
		WatchdogProfile:  WatchdogProfileAuto,
		IPv6Policy:       Ipv6PolicyBlock,
		AllowLAN:         false,
		UseProviderRules: false,
		PerAppMode:       PerAppProxyModeOff,
		GameFilter:       GameFilterModeOff,
		IPSetMode:        IpSetModeList,
		UpdateChannel:    UpdateChannelStable,
	}
	settingsRaw, err := MarshalMessage(settings)
	if err != nil {
		t.Fatalf("MarshalMessage(Settings): %v", err)
	}
	var settingsMap map[string]any
	if err := json.Unmarshal(settingsRaw, &settingsMap); err != nil {
		t.Fatalf("unmarshal Settings map: %v", err)
	}
	for _, key := range []string{"minimizeToTray", "allowLan", "useProviderRules"} {
		val, ok := settingsMap[key]
		if !ok {
			t.Fatalf("Settings.%s omitted on wire when false: %s", key, string(settingsRaw))
		}
		if b, isBool := val.(bool); !isBool || b {
			t.Fatalf("Settings.%s expected false on wire, got %#v", key, val)
		}
	}
	hotkeyVal, ok := settingsMap["globalHotkey"]
	if !ok {
		t.Fatalf("Settings.globalHotkey omitted on wire when empty: %s", string(settingsRaw))
	}
	if s, isStr := hotkeyVal.(string); !isStr || s != "" {
		t.Fatalf("Settings.globalHotkey expected empty string on wire, got %#v", hotkeyVal)
	}
	var settingsOut Settings
	if err := DecodeStrict(settingsRaw, &settingsOut); err != nil {
		t.Fatalf("DecodeStrict(Settings): %v", err)
	}
	if settingsOut.MinimizeToTray || settingsOut.AllowLAN || settingsOut.UseProviderRules || settingsOut.GlobalHotkey != "" {
		t.Fatalf("Settings zero values altered after round-trip: %+v", settingsOut)
	}

	// Subscription.routingEnabled defaults to true; explicit false must be preserved on the wire.
	sub := Subscription{
		ID:             "sub-no-routing",
		Title:          "Direct Only",
		RoutingEnabled: false,
		Entries:        []ServerEntry{},
	}
	subRaw, err := MarshalMessage(sub)
	if err != nil {
		t.Fatalf("MarshalMessage(Subscription): %v", err)
	}
	var subMap map[string]any
	if err := json.Unmarshal(subRaw, &subMap); err != nil {
		t.Fatalf("unmarshal Subscription map: %v", err)
	}
	routingVal, ok := subMap["routingEnabled"]
	if !ok {
		t.Fatalf("Subscription.routingEnabled omitted on wire when false: %s", string(subRaw))
	}
	if b, isBool := routingVal.(bool); !isBool || b {
		t.Fatalf("Subscription.routingEnabled expected false on wire, got %#v", routingVal)
	}
	var subOut Subscription
	if err := DecodeStrict(subRaw, &subOut); err != nil {
		t.Fatalf("DecodeStrict(Subscription): %v", err)
	}
	if subOut.RoutingEnabled {
		t.Fatalf("Subscription.RoutingEnabled flipped to true after round-trip")
	}

	// DiagnosticsExportRequest.includeLogs defaults to true; explicit false must be preserved on the wire.
	diagReq := DiagnosticsExportRequest{IncludeLogs: false}
	diagRaw, err := MarshalMessage(diagReq)
	if err != nil {
		t.Fatalf("MarshalMessage(DiagnosticsExportRequest): %v", err)
	}
	var diagMap map[string]any
	if err := json.Unmarshal(diagRaw, &diagMap); err != nil {
		t.Fatalf("unmarshal DiagnosticsExportRequest map: %v", err)
	}
	includeLogsVal, ok := diagMap["includeLogs"]
	if !ok {
		t.Fatalf("DiagnosticsExportRequest.includeLogs omitted on wire when false: %s", string(diagRaw))
	}
	if b, isBool := includeLogsVal.(bool); !isBool || b {
		t.Fatalf("DiagnosticsExportRequest.includeLogs expected false on wire, got %#v", includeLogsVal)
	}
	var diagOut DiagnosticsExportRequest
	if err := DecodeStrict(diagRaw, &diagOut); err != nil {
		t.Fatalf("DecodeStrict(DiagnosticsExportRequest): %v", err)
	}
	if diagOut.IncludeLogs {
		t.Fatalf("DiagnosticsExportRequest.IncludeLogs flipped to true after round-trip")
	}

	// Positive-minimum integer defaults (points, limit) must still omit invalid 0 when unset.
	sparkRaw, err := MarshalMessage(SpeedSparklineRequest{})
	if err != nil {
		t.Fatalf("MarshalMessage(SpeedSparklineRequest): %v", err)
	}
	if string(sparkRaw) != "{}" {
		t.Fatalf("expected empty JSON object for unset SpeedSparklineRequest, got %s", string(sparkRaw))
	}
	tlRaw, err := MarshalMessage(TimelineListRequest{})
	if err != nil {
		t.Fatalf("MarshalMessage(TimelineListRequest): %v", err)
	}
	if string(tlRaw) != "{}" {
		t.Fatalf("expected empty JSON object for unset TimelineListRequest, got %s", string(tlRaw))
	}
}

func TestDartGeneratedMapHashCodeIsOrderIndependent(t *testing.T) {
	root := repoRoot(t)
	dartSrc, err := os.ReadFile(filepath.Join(root, "api", "gen", "dart", "models_gen.dart"))
	if err != nil {
		t.Fatalf("read models_gen.dart: %v", err)
	}
	content := string(dartSrc)
	if strings.Contains(content, "Object.hashAll(params!.entries") ||
		strings.Contains(content, "Object.hashAll(result!.entries") ||
		strings.Contains(content, "Object.hashAll(payload.entries") {
		t.Fatalf("models_gen.dart uses order-sensitive Object.hashAll on map entries")
	}
	for _, expected := range []string{
		"Object.hashAllUnordered(params!.entries.map",
		"Object.hashAllUnordered(result!.entries.map",
		"Object.hashAllUnordered(payload.entries.map",
	} {
		if !strings.Contains(content, expected) {
			t.Fatalf("models_gen.dart missing expected %q", expected)
		}
	}
}
