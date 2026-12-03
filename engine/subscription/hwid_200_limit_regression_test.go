package subscription_test

import (
	"context"
	"encoding/base64"
	"net/http"
	"strings"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
)

func TestAssessHTTPResponse_HTTP200HwidMaxDevicesReached(t *testing.T) {
	t.Run("200_with_max_devices_reached_returns_hwid_limit", func(t *testing.T) {
		hdrs := http.Header{
			"X-Hwid-Active":              []string{"true"},
			"X-Hwid-Max-Devices-Reached": []string{"true"},
		}
		got := subscription.AssessHTTPResponse(http.StatusOK, hdrs, nil)
		if !got.IsAttention || got.TargetState != enginev1.ConnectionState_CONNECTION_STATE_ATTENTION {
			t.Fatalf("expected Attention state, got %+v", got)
		}
		if got.ReasonCode != enginev1.ReasonCode_REASON_CODE_HWID_LIMIT {
			t.Fatalf("ReasonCode = %v, want REASON_CODE_HWID_LIMIT", got.ReasonCode)
		}
	})

	t.Run("200_with_only_hwid_active_is_not_attention", func(t *testing.T) {
		hdrs := http.Header{
			"X-Hwid-Active": []string{"true"},
		}
		got := subscription.AssessHTTPResponse(http.StatusOK, hdrs, nil)
		if got.IsAttention || got.ReasonCode != enginev1.ReasonCode_REASON_CODE_UNSPECIFIED {
			t.Fatalf("expected normal non-attention assessment, got %+v", got)
		}
	})
}

func TestParserParse_HTTP200HwidMaxDevicesWithStubBodyReturnsHwidLimit(t *testing.T) {
	stubLines := strings.Join([]string{
		"vless://00000000-0000-0000-0000-000000000000@0.0.0.0:1?encryption=none#%D0%9F%D1%80%D0%B5%D0%B2%D1%8B%D1%88%D0%B5%D0%BD%20%D0%BB%D0%B8%D0%BC%D0%B8%D1%82%20%D1%83%D1%81%D1%82%D1%80%D0%BE%D0%B9%D1%81%D1%82%D0%B2",
		"vless://00000000-0000-0000-0000-000000000000@0.0.0.0:1?encryption=none#%D0%9E%D1%82%D0%B2%D1%8F%D0%B6%D0%B8%D1%82%D0%B5%20%D0%BB%D0%B8%D1%88%D0%BD%D0%B5%D0%B5%20%D0%B2%20%D0%BB%D0%B8%D1%87%D0%BD%D0%BE%D0%BC%20%D0%BA%D0%B0%D0%B1%D0%B8%D0%BD%D0%B5%D1%82%D0%B5",
	}, "\n")
	encodedBody := base64.StdEncoding.EncodeToString([]byte(stubLines))

	p := subscription.NewParser(libxray.NewNativeAdapter())
	parsed, err := p.Parse(context.Background(), subscription.ParseInput{
		SubscriptionID: "sub-hwid-200",
		StatusCode:     http.StatusOK,
		Headers: http.Header{
			"Profile-Title":              []string{"NightVPN"},
			"X-Hwid-Active":              []string{"true"},
			"X-Hwid-Max-Devices-Reached": []string{"true"},
		},
		Body: []byte(encodedBody),
	})
	if err != nil {
		t.Fatalf("Parser.Parse returned unexpected error: %v", err)
	}
	if !parsed.HTTPAssessment.IsAttention {
		t.Fatalf("expected IsAttention=true, got %+v", parsed.HTTPAssessment)
	}
	if parsed.HTTPAssessment.ReasonCode != enginev1.ReasonCode_REASON_CODE_HWID_LIMIT {
		t.Fatalf("ReasonCode = %v, want REASON_CODE_HWID_LIMIT", parsed.HTTPAssessment.ReasonCode)
	}
	protoSub := parsed.ToProto("sub-hwid-200", "WIN-****1234", 1796318117)
	if protoSub.GetIsStub() {
		t.Fatalf("expected proto IsStub=false when HwidMaxDevicesReached=true")
	}
	if !protoSub.GetHwid().GetHwidMaxDevicesReached() {
		t.Fatalf("expected proto HwidMaxDevicesReached=true")
	}
}

func TestParserParse_HTTP200HwidMaxDevicesEmptyBody(t *testing.T) {
	p := subscription.NewParser(libxray.NewNativeAdapter())
	parsed, err := p.Parse(context.Background(), subscription.ParseInput{
		SubscriptionID: "sub-hwid-200-empty",
		StatusCode:     http.StatusOK,
		Headers: http.Header{
			"X-Hwid-Active":              []string{"true"},
			"X-Hwid-Max-Devices-Reached": []string{"true"},
		},
		Body: nil,
	})
	if err != nil {
		t.Fatalf("Parser.Parse returned unexpected error for empty 200 with HWID limit: %v", err)
	}
	if !parsed.HTTPAssessment.IsAttention || parsed.HTTPAssessment.ReasonCode != enginev1.ReasonCode_REASON_CODE_HWID_LIMIT {
		t.Fatalf("expected Attention/HWID_LIMIT, got %+v", parsed.HTTPAssessment)
	}
}

func TestParserParse_HTTP200StubWithoutHwidLimitRemainsSubStub(t *testing.T) {
	stubLines := "vless://00000000-0000-0000-0000-000000000000@0.0.0.0:1?encryption=none#Unsupported"
	encodedBody := base64.StdEncoding.EncodeToString([]byte(stubLines))

	p := subscription.NewParser(libxray.NewNativeAdapter())
	parsed, err := p.Parse(context.Background(), subscription.ParseInput{
		SubscriptionID: "sub-stub-200",
		StatusCode:     http.StatusOK,
		Headers:        http.Header{"X-Hwid-Active": []string{"true"}},
		Body:           []byte(encodedBody),
	})
	if err != nil {
		t.Fatalf("Parser.Parse returned unexpected error: %v", err)
	}
	if parsed.HTTPAssessment.ReasonCode != enginev1.ReasonCode_REASON_CODE_SUB_STUB {
		t.Fatalf("ReasonCode = %v, want REASON_CODE_SUB_STUB", parsed.HTTPAssessment.ReasonCode)
	}
	if !parsed.ToProto("sub-stub-200", "WIN-****1234", 1796318117).GetIsStub() {
		t.Fatalf("expected proto IsStub=true for genuine stub subscription")
	}
}
