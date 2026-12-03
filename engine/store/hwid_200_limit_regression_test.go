package store_test

import (
	"context"
	"encoding/base64"
	"net/http"
	"path/filepath"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
)

func TestSaveSubscription_HTTP200HwidMaxDevicesWithStubsNotMarkedIsStub(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "gungnir.db"))
	if err != nil {
		t.Fatalf("store.Open: %v", err)
	}
	defer st.Close()

	subStore, err := store.NewSubscriptionStore(st)
	if err != nil {
		t.Fatalf("NewSubscriptionStore: %v", err)
	}

	body := base64.StdEncoding.EncodeToString([]byte("vless://00000000-0000-0000-0000-000000000000@0.0.0.0:1?encryption=none#DeviceLimit"))
	parser := subscription.NewParser(libxray.NewNativeAdapter())
	parsed, err := parser.Parse(ctx, subscription.ParseInput{
		SubscriptionID: "sub-hwid-200",
		StatusCode:     http.StatusOK,
		Headers: http.Header{
			"Profile-Title":              []string{"NightVPN"},
			"X-Hwid-Active":              []string{"true"},
			"X-Hwid-Max-Devices-Reached": []string{"true"},
		},
		Body: []byte(body),
	})
	if err != nil {
		t.Fatalf("Parser.Parse: %v", err)
	}
	if parsed.HTTPAssessment.ReasonCode != enginev1.ReasonCode_REASON_CODE_HWID_LIMIT {
		t.Fatalf("ReasonCode = %v, want REASON_CODE_HWID_LIMIT", parsed.HTTPAssessment.ReasonCode)
	}

	if err := subStore.SaveSubscription(ctx, store.StoredSubscription{ID: "sub-hwid-200"}, parsed); err != nil {
		t.Fatalf("SaveSubscription: %v", err)
	}
	got, err := subStore.GetSubscription(ctx, "sub-hwid-200")
	if err != nil {
		t.Fatalf("GetSubscription: %v", err)
	}
	if !got.HwidMaxDevicesReached {
		t.Fatalf("expected HwidMaxDevicesReached=true, got %+v", got)
	}
	if got.IsStub {
		t.Fatalf("expected IsStub=false when HwidMaxDevicesReached=true, got %+v", got)
	}
}
