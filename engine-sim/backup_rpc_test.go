package enginesim_test

import (
	"bytes"
	"context"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	enginesim "github.com/gungnir-vpn/gungnir-vpn/engine-sim"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
)

func TestNewSimulatorRPCs(t *testing.T) {
	sc, err := enginesim.LoadScenario("happy-path")
	if err != nil {
		t.Fatal(err)
	}
	sim, err := enginesim.NewSimulator(sc, enginesim.WithStepScale(0.01))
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
	setMode := func(mode enginev1.TransportMode) {
		t.Helper()
		settings := &enginev1.Settings{TransportMode: mode}
		resp := request(&enginev1.EngineRequest{Method: &enginev1.EngineRequest_SetSettings{
			SetSettings: &enginev1.SetSettingsRequest{Settings: settings},
		}})
		if resp.GetError() != nil {
			t.Fatal("set transport failed")
		}
	}
	setMode(enginev1.TransportMode_TRANSPORT_MODE_SYSTEM_PROXY)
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
	setMode(enginev1.TransportMode_TRANSPORT_MODE_TUN)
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
	got := request(&enginev1.EngineRequest{Method: &enginev1.EngineRequest_GetSettings{
		GetSettings: &enginev1.GetSettingsRequest{},
	}}).GetGetSettings().GetSettings().GetTransportMode()
	if got != enginev1.TransportMode_TRANSPORT_MODE_SYSTEM_PROXY || sim.Status().GetSystemProxyAddress() != "" {
		t.Errorf("unexpected idle proxy status or restored transport %v", got)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	for _, tc := range []struct {
		mode enginev1.ConnectionMode
		want string
	}{
		{enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED, "127.0.0.1:18080"},
		{enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, ""},
	} {
		request(&enginev1.EngineRequest{Method: &enginev1.EngineRequest_Connect{Connect: &enginev1.ConnectRequest{Mode: tc.mode}}})
		if err := sim.WaitForState(ctx, orchestrator.StateConnectedVerified); err != nil {
			t.Fatal(err)
		}
		status := request(&enginev1.EngineRequest{Method: &enginev1.EngineRequest_GetSnapshot{GetSnapshot: &enginev1.GetSnapshotRequest{}}}).GetGetSnapshot().GetStatus()
		if status.GetState() != orchestrator.StateConnectedVerified.ToProto() || status.GetSystemProxyAddress() != tc.want {
			t.Fatalf("%v: state %v, proxy %q", tc.mode, status.GetState(), status.GetSystemProxyAddress())
		}
		request(&enginev1.EngineRequest{Method: &enginev1.EngineRequest_Disconnect{Disconnect: &enginev1.DisconnectRequest{}}})
		if sim.Status().GetSystemProxyAddress() != "" {
			t.Fatal("stale proxy address on disconnect")
		}
		if err := sim.WaitForState(ctx, orchestrator.StateIdle); err != nil {
			t.Fatal(err)
		}
	}
	if bad := request(&enginev1.EngineRequest{Method: &enginev1.EngineRequest_ImportSettingsBackup{ImportSettingsBackup: &enginev1.ImportSettingsBackupRequest{Payload: []byte("{bad")}}}); bad.GetError() == nil {
		t.Fatal("invalid JSON accepted")
	}
}
