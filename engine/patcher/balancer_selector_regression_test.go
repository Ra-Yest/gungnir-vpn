package patcher

import (
	"context"
	"encoding/json"
	"errors"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
)

func TestBalancerSelectorPartialMatchAccepted(t *testing.T) {
	cfg := map[string]any{
		"remarks": "🇪🇺Авто-выбор 🛜📶",
		"outbounds": []any{
			map[string]any{
				"tag":      "wifi-datalix",
				"protocol": "vless",
				"settings": map[string]any{
					"vnext": []any{
						map[string]any{
							"address": "198.51.100.10",
							"port":    443,
							"users": []any{
								map[string]any{"id": "11111111-1111-4111-8111-111111111111", "encryption": "none"},
							},
						},
					},
				},
			},
			map[string]any{
				"tag":      "wifi-poland",
				"protocol": "vless",
				"settings": map[string]any{
					"vnext": []any{
						map[string]any{
							"address": "198.51.100.11",
							"port":    443,
							"users": []any{
								map[string]any{"id": "11111111-1111-4111-8111-111111111111", "encryption": "none"},
							},
						},
					},
				},
			},
			map[string]any{
				"tag":      "lte-proxy",
				"protocol": "vless",
				"settings": map[string]any{
					"vnext": []any{
						map[string]any{
							"address": "198.51.100.12",
							"port":    443,
							"users": []any{
								map[string]any{"id": "11111111-1111-4111-8111-111111111111", "encryption": "none"},
							},
						},
					},
				},
			},
			map[string]any{
				"tag":      "start-proxy",
				"protocol": "vless",
				"settings": map[string]any{
					"vnext": []any{
						map[string]any{
							"address": "198.51.100.13",
							"port":    443,
							"users": []any{
								map[string]any{"id": "11111111-1111-4111-8111-111111111111", "encryption": "none"},
							},
						},
					},
				},
			},
			map[string]any{"tag": "direct", "protocol": "freedom"},
			map[string]any{"tag": "block", "protocol": "blackhole"},
		},
		"burstObservatory": map[string]any{
			"subjectSelector": []any{"wifi-datalix", "wifi-poland", "wifi-proxy", "lte-proxy"},
			"pingConfig": map[string]any{
				"destination": "https://connectivitycheck.gstatic.com/generate_204",
				"interval":    "15m",
				"sampling":    5,
				"timeout":     "5s",
			},
		},
		"routing": map[string]any{
			"balancers": []any{
				map[string]any{
					"tag":         "Super_Balancer",
					"selector":    []any{"wifi-datalix", "wifi-poland", "wifi-proxy", "lte-proxy"},
					"fallbackTag": "start-proxy",
					"strategy": map[string]any{
						"type": "leastLoad",
						"settings": map[string]any{
							"maxRTT":    "7s",
							"expected":  1,
							"tolerance": 0.6,
							"costs": []any{
								map[string]any{"match": "^wifi-datalix(-[0-9]+)?$", "value": 0.25, "regexp": true},
								map[string]any{"match": "^wifi-proxy(-[0-9]+)?$", "value": 4, "regexp": true},
								map[string]any{"match": "^wifi-poland(-[0-9]+)?$", "value": 0.3, "regexp": true},
								map[string]any{"match": "^lte-proxy", "value": 1e18, "regexp": true},
							},
						},
					},
				},
			},
			"rules": []any{
				map[string]any{"type": "field", "network": "tcp,udp", "balancerTag": "Super_Balancer"},
			},
		},
	}

	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal cfg: %v", err)
	}

	adapter := libxray.NewNativeAdapter()
	p := New(adapter)
	res, err := p.Patch(raw, PatchOptions{
		Mode: enginev1.ConnectionMode_CONNECTION_MODE_VPN,
	})
	if err != nil {
		t.Fatalf("expected partial balancer selector match to succeed, got: %v", err)
	}
	if err := adapter.TestXray(context.Background(), string(res.TrimmedTestJSON)); err != nil {
		t.Fatalf("expected TestXray to accept trimmed config with partial balancer selector match, got: %v", err)
	}
}

func TestBalancerSelectorAllUnmatchedRejected(t *testing.T) {
	cfg := map[string]any{
		"outbounds": []any{
			map[string]any{
				"tag":      "wifi-datalix",
				"protocol": "vless",
				"settings": map[string]any{
					"vnext": []any{
						map[string]any{
							"address": "198.51.100.10",
							"port":    443,
							"users": []any{
								map[string]any{"id": "11111111-1111-4111-8111-111111111111", "encryption": "none"},
							},
						},
					},
				},
			},
		},
		"routing": map[string]any{
			"balancers": []any{
				map[string]any{
					"tag":      "Broken_Balancer",
					"selector": []any{"wifi-proxy", "ghost-node"},
				},
			},
			"rules": []any{
				map[string]any{"type": "field", "network": "tcp,udp", "balancerTag": "Broken_Balancer"},
			},
		},
	}

	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal cfg: %v", err)
	}

	p := New(libxray.NewNativeAdapter())
	_, err = p.Patch(raw, PatchOptions{
		Mode: enginev1.ConnectionMode_CONNECTION_MODE_VPN,
	})
	if err == nil {
		t.Fatalf("expected CONFIG_INVALID when no balancer selector matches any outbound, got nil")
	}
	if !errors.Is(err, ErrConfigInvalid) {
		t.Fatalf("expected ErrConfigInvalid, got: %v", err)
	}
	var ve *ValidationError
	if !errors.As(err, &ve) || ve.ReasonCode() != enginev1.ReasonCode_REASON_CODE_CONFIG_INVALID {
		t.Fatalf("expected ValidationError with REASON_CODE_CONFIG_INVALID, got %T (%v)", err, err)
	}
}

func TestProviderRoutingAndFallbackSanitization(t *testing.T) {
	cfg := map[string]any{
		"outbounds": []any{
			map[string]any{
				"tag":      "proxy-1",
				"protocol": "vless",
				"settings": map[string]any{
					"vnext": []any{
						map[string]any{
							"address": "198.51.100.10",
							"port":    443,
							"users": []any{
								map[string]any{"id": "11111111-1111-4111-8111-111111111111", "encryption": "none"},
							},
						},
					},
				},
			},
			map[string]any{"tag": "direct", "protocol": "freedom"},
		},
		"routing": map[string]any{
			"balancers": []any{
				map[string]any{
					"tag":         "Live_Balancer",
					"selector":    []any{"proxy-"},
					"fallbackTag": "removed-fallback",
				},
			},
			"rules": []any{
				map[string]any{"type": "field", "domain": []any{"domain:broken-out.example"}, "outboundTag": "removed-outbound"},
				map[string]any{"type": "field", "domain": []any{"domain:broken-bal.example"}, "balancerTag": "removed-balancer"},
				map[string]any{"type": "field", "network": "tcp,udp", "balancerTag": "Live_Balancer"},
			},
		},
	}

	raw, err := json.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal cfg: %v", err)
	}

	p := New(libxray.NewFakeAdapter())
	res, err := p.Patch(raw, PatchOptions{
		Mode: enginev1.ConnectionMode_CONNECTION_MODE_VPN,
		Rules: &enginev1.RulesConfig{
			DomainRules: []*enginev1.DomainRule{
				{Pattern: "domain:user.example", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_PROXY},
			},
		},
	})
	if err != nil {
		t.Fatalf("expected dangling provider rules and fallbackTag to be sanitized, got: %v", err)
	}

	routing := res.Config["routing"].(map[string]any)
	bal := routing["balancers"].([]any)[0].(map[string]any)
	if _, hasFB := bal["fallbackTag"]; hasFB {
		t.Fatalf("expected dangling fallbackTag to be cleared on live balancer, got %v", bal["fallbackTag"])
	}

	rules := routing["rules"].([]any)
	for _, item := range rules {
		r := item.(map[string]any)
		if ot, _ := r["outboundTag"].(string); ot == "removed-outbound" {
			t.Fatalf("expected dangling provider rule with removed-outbound to be dropped")
		}
		if bt, _ := r["balancerTag"].(string); bt == "removed-balancer" {
			t.Fatalf("expected dangling provider rule with removed-balancer to be dropped")
		}
	}
}
