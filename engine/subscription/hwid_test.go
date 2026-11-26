package subscription_test

import (
	"context"
	"net/http"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
)

func TestAssessHTTPResponse_CaseInsensitiveAndNotSupportedPrecedence(t *testing.T) {
	t.Run("non_canonical_header_casing", func(t *testing.T) {
		// Bypass http.Header.Set canonicalization by using literal map keys.
		hdrs := http.Header{
			"x-hwid-active":              []string{"TRUE"},
			"X-HWID-LIMIT":               []string{" 5 "},
			"X-Hwid-Max-Devices-Reached": []string{"1"},
			"x-HWID-not-supported":       []string{"false"},
		}
		got := subscription.AssessHTTPResponse(http.StatusNotFound, hdrs, nil)
		if !got.HwidActive || got.HwidLimit != 5 || !got.HwidMaxDevicesReached || got.HwidNotSupported {
			t.Fatalf("unexpected case-insensitive parse result: %+v", got)
		}
		if !got.IsAttention || got.TargetState != enginev1.ConnectionState_CONNECTION_STATE_ATTENTION ||
			got.ReasonCode != enginev1.ReasonCode_REASON_CODE_HWID_LIMIT {
			t.Fatalf("unexpected assessment: %+v", got)
		}
	})

	t.Run("not_supported_takes_precedence_over_active_when_not_max_devices", func(t *testing.T) {
		hdrs := http.Header{
			"x-hwid-active":              []string{"true"},
			"x-hwid-not-supported":       []string{"true"},
			"x-hwid-max-devices-reached": []string{"false"},
			"x-hwid-limit":               []string{"3"},
		}
		got := subscription.AssessHTTPResponse(http.StatusNotFound, hdrs, nil)
		if !got.IsAttention || got.TargetState != enginev1.ConnectionState_CONNECTION_STATE_ATTENTION {
			t.Fatalf("expected Attention state, got %+v", got)
		}
		if got.ReasonCode != enginev1.ReasonCode_REASON_CODE_SUB_STUB {
			t.Fatalf("expected REASON_CODE_SUB_STUB when HwidNotSupported=true and HwidMaxDevicesReached=false, got %v", got.ReasonCode)
		}

		// Verify end-to-end through Parser.Parse as well.
		p := subscription.NewParser(libxray.NewFakeAdapter())
		parsed, err := p.Parse(context.Background(), subscription.ParseInput{
			SubscriptionID: "sub-hwid-case",
			StatusCode:     http.StatusNotFound,
			Headers:        hdrs,
		})
		if err != nil {
			t.Fatalf("Parser.Parse returned unexpected error: %v", err)
		}
		if parsed.HTTPAssessment.ReasonCode != enginev1.ReasonCode_REASON_CODE_SUB_STUB {
			t.Fatalf("Parser.Parse reason = %v, want REASON_CODE_SUB_STUB", parsed.HTTPAssessment.ReasonCode)
		}
	})

	t.Run("max_devices_reached_takes_precedence_over_not_supported", func(t *testing.T) {
		hdrs := http.Header{
			"X-HWID-MAX-DEVICES-REACHED": []string{"true"},
			"X-HWID-NOT-SUPPORTED":       []string{"true"},
			"X-HWID-ACTIVE":              []string{"true"},
		}
		got := subscription.AssessHTTPResponse(http.StatusNotFound, hdrs, nil)
		if got.ReasonCode != enginev1.ReasonCode_REASON_CODE_HWID_LIMIT {
			t.Fatalf("expected REASON_CODE_HWID_LIMIT when HwidMaxDevicesReached=true, got %v", got.ReasonCode)
		}
	})

	t.Run("active_only_without_not_supported_returns_hwid_limit", func(t *testing.T) {
		hdrs := http.Header{
			"x-hwid-active": []string{"1"},
			"x-hwid-limit":  []string{"2"},
		}
		got := subscription.AssessHTTPResponse(http.StatusNotFound, hdrs, nil)
		if got.ReasonCode != enginev1.ReasonCode_REASON_CODE_HWID_LIMIT || !got.IsAttention {
			t.Fatalf("expected Attention + HWID_LIMIT, got %+v", got)
		}
	})
}
