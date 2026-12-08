//go:build windows

package ipc

import (
	"strings"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
)

func TestNewRPCValidation(t *testing.T) {
	v := NewValidator(nil)
	good := []enginev1.EngineRequest{
		{Method: &enginev1.EngineRequest_SetActiveSubscription{SetActiveSubscription: &enginev1.SetActiveSubscriptionRequest{SubscriptionId: "sub-123"}}},
		{Method: &enginev1.EngineRequest_AddManualServer{AddManualServer: &enginev1.AddManualServerRequest{Uri: "vless://11111111-2222-4333-8444-555555555555@example.com:443"}}},
		{Method: &enginev1.EngineRequest_DeleteManualServer{DeleteManualServer: &enginev1.DeleteManualServerRequest{ServerId: "manual-123"}}},
		{Method: &enginev1.EngineRequest_ExportSettingsBackup{ExportSettingsBackup: &enginev1.ExportSettingsBackupRequest{}}},
		{Method: &enginev1.EngineRequest_ImportSettingsBackup{ImportSettingsBackup: &enginev1.ImportSettingsBackupRequest{Payload: []byte(`{"schema_version":1,"settings":{},"favorites":[],"zapret":{}}`)}}},
	}
	for i := range good {
		if err := v.ValidateRequest(&good[i]); err != nil {
			t.Fatalf("valid request %d: %v", i, err)
		}
	}
	bad := []enginev1.EngineRequest{
		{Method: &enginev1.EngineRequest_SetActiveSubscription{SetActiveSubscription: &enginev1.SetActiveSubscriptionRequest{SubscriptionId: "../bad"}}},
		{Method: &enginev1.EngineRequest_AddManualServer{AddManualServer: &enginev1.AddManualServerRequest{Uri: "--bad"}}},
		{Method: &enginev1.EngineRequest_DeleteManualServer{DeleteManualServer: &enginev1.DeleteManualServerRequest{ServerId: ""}}},
		{Method: &enginev1.EngineRequest_ImportSettingsBackup{ImportSettingsBackup: &enginev1.ImportSettingsBackupRequest{Payload: []byte("{bad")}}},
		{Method: &enginev1.EngineRequest_ImportSettingsBackup{ImportSettingsBackup: &enginev1.ImportSettingsBackupRequest{Payload: []byte(strings.Repeat("x", 256*1024))}}},
	}
	for i := range bad {
		if err := v.ValidateRequest(&bad[i]); err == nil {
			t.Fatalf("accepted invalid request %d", i)
		}
	}
}
