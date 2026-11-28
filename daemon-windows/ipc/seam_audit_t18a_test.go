//go:build windows

package ipc

import (
	"fmt"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
)

func TestValidatorSeamAuditT18aUserListLimitsPunycodeAndXrayPrefixes(t *testing.T) {
	v := NewValidator(nil)

	// 1. WIRE-1: Reject WriteZapretUserList exceeding MaxUserListBytes while preserving request_id.
	var oversized []string
	for sum := 0; sum <= MaxUserListBytes; {
		line := fmt.Sprintf("overflow-%05d.example.com", len(oversized))
		oversized = append(oversized, line)
		sum += len(line) + 1
	}
	errEnv := v.ValidateEnvelope(&enginev1.EngineEnvelope{
		RequestId: "req-wire1-oversized",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_WriteZapretUserList{
					WriteZapretUserList: &enginev1.WriteZapretUserListRequest{
						Lines: oversized,
					},
				},
			},
		},
	})
	if errEnv == nil || errEnv.GetRequestId() != "req-wire1-oversized" ||
		errEnv.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
		t.Fatalf("expected oversized WriteZapretUserList to fail with INVALID_ARGUMENT, got %+v", errEnv)
	}

	// 2. HYB-2: Allow valid punycode domains (xn--*) in user list, domain_rules, and test_route.
	if okEnv := v.ValidateEnvelope(&enginev1.EngineEnvelope{
		RequestId: "req-hyb2-punycode-list",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_WriteZapretUserList{
					WriteZapretUserList: &enginev1.WriteZapretUserListRequest{
						Lines: []string{
							"xn--p1ai",
							"sub.xn--d1acpjx3f.xn--p1ai",
							"192.0.2.0/24",
						},
					},
				},
			},
		},
	}); okEnv != nil {
		t.Fatalf("expected punycode entries in WriteZapretUserList to pass, got %+v", okEnv)
	}

	if okEnv := v.ValidateEnvelope(&enginev1.EngineEnvelope{
		RequestId: "req-hyb2-punycode-rules",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_SetSettings{
					SetSettings: &enginev1.SetSettingsRequest{
						Settings: &enginev1.Settings{
							BootstrapDns: "https://xn--p1ai/dns-query",
							Rules: &enginev1.RulesConfig{
								DomainRules: []*enginev1.DomainRule{
									{Pattern: "domain:xn--p1ai", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT},
									{Pattern: "sub.xn--d1acpjx3f.xn--p1ai", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_PROXY},
								},
							},
						},
					},
				},
			},
		},
	}); okEnv != nil {
		t.Fatalf("expected punycode entries + Xray prefixes in SetSettings to pass, got %+v", okEnv)
	}

	if okEnv := v.ValidateEnvelope(&enginev1.EngineEnvelope{
		RequestId: "req-hyb2-punycode-route",
		Body: &enginev1.EngineEnvelope_Request{
			Request: &enginev1.EngineRequest{
				Method: &enginev1.EngineRequest_TestRoute{
					TestRoute: &enginev1.TestRouteRequest{
						Domain: "sub.xn--d1acpjx3f.xn--p1ai",
					},
				},
			},
		},
	}); okEnv != nil {
		t.Fatalf("expected punycode in TestRoute.domain to pass, got %+v", okEnv)
	}

	// 3. Reject real CLI flags and Xray-only prefixes in WriteZapretUserList.
	badUserLines := []string{
		"--dpi-desync=fake",
		"example.com --flag",
		"example.com -f",
		"domain:youtube.com",
		"full:discord.com",
		"regexp:.*\\.ru",
		"geosite:cn",
	}
	for i, bad := range badUserLines {
		reqID := fmt.Sprintf("req-hyb2-bad-line-%d", i)
		badEnv := v.ValidateEnvelope(&enginev1.EngineEnvelope{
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
		if badEnv == nil || badEnv.GetRequestId() != reqID ||
			badEnv.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
			t.Fatalf("expected WriteZapretUserList(%q) rejected with INVALID_ARGUMENT, got %+v", bad, badEnv)
		}
	}
}
