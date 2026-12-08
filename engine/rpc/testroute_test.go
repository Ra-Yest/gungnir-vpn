package rpc_test

import (
	"context"
	"net"
	"strings"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
)

func TestRpcTestRouteDiagnosticsAndValidation(t *testing.T) {
	srv, _, _ := newTestServer(t, nil)

	cConn, sConn := net.Pipe()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	defer func() { _ = cConn.Close() }()

	serveDone := make(chan error, 1)
	go func() {
		serveDone <- srv.ServeConn(ctx, sConn)
	}()

	call := func(reqID string, req *enginev1.EngineRequest) *enginev1.EngineEnvelope {
		t.Helper()
		if err := rpc.WriteEnvelope(cConn, &enginev1.EngineEnvelope{
			RequestId: reqID,
			Body:      &enginev1.EngineEnvelope_Request{Request: req},
		}); err != nil {
			t.Fatalf("WriteEnvelope(%s): %v", reqID, err)
		}
		for {
			env, err := rpc.ReadEnvelope(cConn)
			if err != nil {
				t.Fatalf("ReadEnvelope(%s): %v", reqID, err)
			}
			if env.GetEvent() != nil {
				continue
			}
			if env.GetRequestId() != reqID {
				t.Fatalf("request_id mismatch: got %q, want %q", env.GetRequestId(), reqID)
			}
			return env
		}
	}

	settings := orchestrator.DefaultSettings()
	settings.Rules.DirectRuPresetEnabled = true
	settings.Rules.AppPolicy = enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_ALL_EXCEPT_SELECTED
	settings.Rules.AppRules = []string{"steam.exe"}
	settings.Rules.DomainRules = []*enginev1.DomainRule{
		{Pattern: "domain:ads.invalid", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_BLOCK},
		{Pattern: "full:direct.example.org", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT},
		{Pattern: "domain:force-vpn.ru", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_PROXY},
	}
	setEnv := call("tr-settings", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_SetSettings{
			SetSettings: &enginev1.SetSettingsRequest{Settings: settings},
		},
	})
	if setEnv.GetResponse().GetError() != nil {
		t.Fatalf("SetSettings failed: %+v", setEnv.GetResponse().GetError())
	}

	// 1. User proxy domain overrides RU preset (Rule 14 > Rule 9).
	resProxy := call("tr-proxy", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_TestRoute{
			TestRoute: &enginev1.TestRouteRequest{Domain: "force-vpn.ru"},
		},
	}).GetResponse().GetTestRoute()
	if resProxy == nil || !resProxy.GetViaVpn() || resProxy.GetMatchedRule() == "" || resProxy.GetExplanation() == "" {
		t.Fatalf("expected VPN route with rule & explanation for force-vpn.ru, got %+v", resProxy)
	}

	// 2. Idempotent repeat call produces identical result.
	resProxyRepeat := call("tr-proxy-repeat", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_TestRoute{
			TestRoute: &enginev1.TestRouteRequest{Domain: "force-vpn.ru"},
		},
	}).GetResponse().GetTestRoute()
	if resProxyRepeat.GetOutboundTag() != resProxy.GetOutboundTag() ||
		resProxyRepeat.GetMatchedRule() != resProxy.GetMatchedRule() ||
		resProxyRepeat.GetExplanation() != resProxy.GetExplanation() {
		t.Fatalf("non-idempotent TestRoute: %+v vs %+v", resProxy, resProxyRepeat)
	}

	// 3. Block domain rule routes to blackhole (ViaVpn == false).
	resBlock := call("tr-block", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_TestRoute{
			TestRoute: &enginev1.TestRouteRequest{Domain: "sub.ads.invalid"},
		},
	}).GetResponse().GetTestRoute()
	if resBlock == nil || resBlock.GetViaVpn() || !strings.Contains(resBlock.GetOutboundTag(), "block") {
		t.Fatalf("expected block outbound for sub.ads.invalid, got %+v", resBlock)
	}

	// 4. Process rule routes steam.exe direct.
	resProc := call("tr-proc", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_TestRoute{
			TestRoute: &enginev1.TestRouteRequest{ProcessName: `C:\Program Files (x86)\Steam\steam.exe`, Domain: "store.steampowered.com"},
		},
	}).GetResponse().GetTestRoute()
	if resProc == nil || resProc.GetViaVpn() || resProc.GetOutboundTag() != "direct" || !strings.Contains(resProc.GetMatchedRule(), "process=") {
		t.Fatalf("expected direct process match for steam.exe, got %+v", resProc)
	}

	// 5. DNS port 53 routes to dns-out.
	resDNS := call("tr-dns", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_TestRoute{
			TestRoute: &enginev1.TestRouteRequest{Port: 53, Domain: "example.com"},
		},
	}).GetResponse().GetTestRoute()
	if resDNS == nil || resDNS.GetViaVpn() || resDNS.GetOutboundTag() != "dns-out" {
		t.Fatalf("expected dns-out for port 53, got %+v", resDNS)
	}

	// 6. Default traffic routes via VPN.
	resDefault := call("tr-default", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_TestRoute{
			TestRoute: &enginev1.TestRouteRequest{Domain: "example.com", Port: 443},
		},
	}).GetResponse().GetTestRoute()
	if resDefault == nil || !resDefault.GetViaVpn() || resDefault.GetMatchedRule() != "default" {
		t.Fatalf("expected default VPN route, got %+v", resDefault)
	}

	// 7. IP/CIDR user rules match both Ip and Domain literal IP queries, and full process paths match.
	settingsIP := orchestrator.DefaultSettings()
	settingsIP.Rules.DirectRuPresetEnabled = true
	settingsIP.Rules.AppPolicy = enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_ONLY_SELECTED
	settingsIP.Rules.AppRules = []string{
		`C:\Program Files\My App - Client\app.exe`,
		`C:\Games\Launcher`,
	}
	settingsIP.Rules.DomainRules = []*enginev1.DomainRule{
		{Pattern: "10.20.0.0/16", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT},
		{Pattern: "198.51.100.42", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_BLOCK},
		{Pattern: "203.0.113.0/24", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_PROXY},
	}
	setIPEnv := call("tr-settings-ip", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_SetSettings{
			SetSettings: &enginev1.SetSettingsRequest{Settings: settingsIP},
		},
	})
	if setIPEnv.GetResponse().GetError() != nil {
		t.Fatalf("SetSettings (IP/ONLY_SELECTED) failed: %+v", setIPEnv.GetResponse().GetError())
	}

	resCIDR := call("tr-cidr-direct", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_TestRoute{
			TestRoute: &enginev1.TestRouteRequest{Ip: "10.20.1.5"},
		},
	}).GetResponse().GetTestRoute()
	if resCIDR == nil || resCIDR.GetViaVpn() || resCIDR.GetOutboundTag() != "direct" || !strings.Contains(resCIDR.GetMatchedRule(), "ip=10.20.0.0/16") {
		t.Fatalf("expected direct CIDR match for 10.20.1.5, got %+v", resCIDR)
	}

	resSingleIPBlock := call("tr-ip-block", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_TestRoute{
			TestRoute: &enginev1.TestRouteRequest{Domain: "198.51.100.42"},
		},
	}).GetResponse().GetTestRoute()
	if resSingleIPBlock == nil || resSingleIPBlock.GetViaVpn() || !strings.Contains(resSingleIPBlock.GetOutboundTag(), "block") {
		t.Fatalf("expected block match for literal IP 198.51.100.42, got %+v", resSingleIPBlock)
	}

	resFullProcVPN := call("tr-full-proc-vpn", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_TestRoute{
			TestRoute: &enginev1.TestRouteRequest{
				ProcessName: `C:\Program Files\My App - Client\app.exe`,
				Domain:      "example.com",
			},
		},
	}).GetResponse().GetTestRoute()
	if resFullProcVPN == nil || !resFullProcVPN.GetViaVpn() || !strings.Contains(resFullProcVPN.GetMatchedRule(), "process=") {
		t.Fatalf("expected selected full-path process to route via VPN, got %+v", resFullProcVPN)
	}

	resDirProcRu := call("tr-dir-proc-ru", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_TestRoute{
			TestRoute: &enginev1.TestRouteRequest{
				ProcessName: `C:\Games\Launcher\updater.exe`,
				Domain:      "yandex.ru",
			},
		},
	}).GetResponse().GetTestRoute()
	if resDirProcRu == nil || resDirProcRu.GetViaVpn() || resDirProcRu.GetOutboundTag() != "direct" {
		t.Fatalf("expected direct_ru to override ONLY_SELECTED process rule, got %+v", resDirProcRu)
	}

	resSelectedDNS := call("tr-selected-dns", &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_TestRoute{
			TestRoute: &enginev1.TestRouteRequest{
				ProcessName: `C:\Program Files\My App - Client\app.exe`,
				Port:        53,
				Domain:      "example.com",
			},
		},
	}).GetResponse().GetTestRoute()
	if resSelectedDNS == nil || resSelectedDNS.GetViaVpn() || resSelectedDNS.GetOutboundTag() != "dns-out" {
		t.Fatalf("expected port 53 for selected app to hit dns-out, got %+v", resSelectedDNS)
	}

	// 8. Negative tests preserve exact request_id and return INVALID_ARGUMENT.
	negCases := []struct {
		reqID string
		tr    *enginev1.TestRouteRequest
	}{
		{reqID: "tr-neg-nil", tr: nil},
		{reqID: "tr-neg-empty", tr: &enginev1.TestRouteRequest{}},
		{reqID: "tr-neg-bad-ip", tr: &enginev1.TestRouteRequest{Ip: "not-an-ip"}},
		{reqID: "tr-neg-bad-port", tr: &enginev1.TestRouteRequest{Domain: "example.com", Port: 70000}},
	}
	for _, tc := range negCases {
		env := call(tc.reqID, &enginev1.EngineRequest{
			Method: &enginev1.EngineRequest_TestRoute{TestRoute: tc.tr},
		})
		rpcErr := env.GetResponse().GetError()
		if rpcErr == nil || rpcErr.GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
			t.Fatalf("case %s: expected INVALID_ARGUMENT, got %+v", tc.reqID, env.GetResponse())
		}
	}

	cancel()
	_ = cConn.Close()
	<-serveDone
}
