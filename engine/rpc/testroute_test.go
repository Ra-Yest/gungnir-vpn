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

	// 7. Negative tests preserve exact request_id and return INVALID_ARGUMENT.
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
