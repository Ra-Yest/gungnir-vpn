package enginesim_test

import (
	"bytes"
	"context"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	enginesim "github.com/gungnir-vpn/gungnir-vpn/engine-sim"
)

func TestNewSimulatorRPCs(t *testing.T) {
	sc, err := enginesim.LoadScenario("happy-path")
	if err != nil {
		t.Fatal(err)
	}
	sim, err := enginesim.NewSimulator(sc)
	if err != nil {
		t.Fatal(err)
	}
	defer sim.Close()
	request := func(r *enginev1.EngineRequest) *enginev1.EngineResponse {
		return sim.HandleEnvelope(context.Background(), &enginev1.EngineEnvelope{RequestId: "test", Body: &enginev1.EngineEnvelope_Request{Request: r}}).GetResponse()
	}
	const uri = "vless://11111111-2222-4333-8444-555555555555@example.com:443?security=reality&pbk=SimulatorKey"
	added := request(&enginev1.EngineRequest{Method: &enginev1.EngineRequest_AddManualServer{AddManualServer: &enginev1.AddManualServerRequest{Uri: uri}}})
	if added.GetError() != nil || added.GetAddManualServer().GetServer() == nil {
		t.Fatalf("add: %+v", added)
	}
	id := added.GetAddManualServer().GetServer().GetEntryId()
	redacted := request(&enginev1.EngineRequest{Method: &enginev1.EngineRequest_ExportSettingsBackup{ExportSettingsBackup: &enginev1.ExportSettingsBackupRequest{}}}).GetExportSettingsBackup().GetPayload()
	if bytes.Contains(redacted, []byte("SimulatorKey")) {
		t.Fatal("redacted simulator backup leaked URI")
	}
	full := request(&enginev1.EngineRequest{Method: &enginev1.EngineRequest_ExportSettingsBackup{ExportSettingsBackup: &enginev1.ExportSettingsBackupRequest{IncludeSecrets: true}}}).GetExportSettingsBackup().GetPayload()
	if !bytes.Contains(full, []byte("SimulatorKey")) {
		t.Fatal("secret backup missing URI")
	}
	deleted := request(&enginev1.EngineRequest{Method: &enginev1.EngineRequest_DeleteManualServer{DeleteManualServer: &enginev1.DeleteManualServerRequest{ServerId: id}}})
	if !deleted.GetDeleteManualServer().GetDeleted() {
		t.Fatal("delete failed")
	}
	imported := request(&enginev1.EngineRequest{Method: &enginev1.EngineRequest_ImportSettingsBackup{ImportSettingsBackup: &enginev1.ImportSettingsBackupRequest{Payload: full}}})
	if imported.GetError() != nil || imported.GetImportSettingsBackup().GetManualServersImported() != 1 {
		t.Fatalf("import: %+v", imported)
	}
	snap := request(&enginev1.EngineRequest{Method: &enginev1.EngineRequest_GetSnapshot{GetSnapshot: &enginev1.GetSnapshotRequest{IncludeServers: true}}}).GetGetSnapshot()
	found := false
	for _, srv := range snap.GetServers() {
		if srv.GetEntryId() == id && srv.GetIsManual() {
			found = true
		}
	}
	if !found {
		t.Fatal("manual server missing after import")
	}
	active := request(&enginev1.EngineRequest{Method: &enginev1.EngineRequest_SetActiveSubscription{SetActiveSubscription: &enginev1.SetActiveSubscriptionRequest{SubscriptionId: snap.GetSubscriptions()[0].GetId()}}})
	if active.GetError() != nil {
		t.Fatalf("set active: %+v", active)
	}
	if bad := request(&enginev1.EngineRequest{Method: &enginev1.EngineRequest_ImportSettingsBackup{ImportSettingsBackup: &enginev1.ImportSettingsBackupRequest{Payload: []byte("{bad")}}}); bad.GetError() == nil {
		t.Fatal("invalid JSON accepted")
	}
}
