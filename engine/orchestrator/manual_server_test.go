package orchestrator_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
)

func TestManualServerVaultSnapshotDelete(t *testing.T) {
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "manual.db")
	st, err := store.Open(ctx, path)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	ss, err := store.NewSubscriptionStore(st)
	if err != nil {
		t.Fatal(err)
	}
	vault, err := store.NewVault(st)
	if err != nil {
		t.Fatal(err)
	}
	a, err := orchestrator.NewActor(orchestrator.WithStore(st), orchestrator.WithSubscriptionStore(ss), orchestrator.WithVault(vault), orchestrator.WithLibXray(libxray.NewFakeAdapter()))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	const uuid = "11111111-2222-4333-8444-555555555555"
	const pbk = "RealityPublicKeySecret"
	uri := "vless://" + uuid + "@example.com:443?security=reality&pbk=" + pbk + "&sni=example.com#Manual"
	server := rpc.NewServer(a)
	add := server.HandleEnvelope(ctx, &enginev1.EngineEnvelope{RequestId: "add", Body: &enginev1.EngineEnvelope_Request{Request: &enginev1.EngineRequest{Method: &enginev1.EngineRequest_AddManualServer{AddManualServer: &enginev1.AddManualServerRequest{Uri: uri}}}}})
	if add.GetResponse().GetError() != nil {
		t.Fatal(add.GetResponse().GetError())
	}
	summary := add.GetResponse().GetAddManualServer().GetServer()
	if summary == nil {
		t.Fatal("missing add response")
	}
	if !summary.GetIsManual() {
		t.Fatal("manual flag missing")
	}
	snap, err := a.Snapshot(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.GetServers()) != 1 || snap.GetServers()[0].GetEntryId() != summary.GetEntryId() {
		t.Fatalf("manual server missing from empty-subscription snapshot: %+v", snap.GetServers())
	}
	srv, err := ss.GetServer(ctx, summary.GetEntryId())
	if err != nil {
		t.Fatal(err)
	}
	if len(srv.RawJSON) != 0 {
		t.Fatal("raw JSON persisted")
	}
	var raw string
	if err := st.DB().QueryRowContext(ctx, `SELECT raw_json FROM servers WHERE entry_id = ?`, summary.GetEntryId()).Scan(&raw); err != nil || raw != "" {
		t.Fatalf("raw_json = %q, err=%v", raw, err)
	}
	file, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if bytes.Contains(file, []byte(uuid)) || bytes.Contains(file, []byte(pbk)) {
		t.Fatal("secret leaked into SQLite file")
	}
	if _, err := a.SelectServer(ctx, &enginev1.SelectServerRequest{EntryId: summary.GetEntryId()}); err != nil {
		t.Fatal(err)
	}
	if _, err := a.TestRoute(ctx, &enginev1.TestRouteRequest{Domain: "example.com"}); err != nil {
		t.Fatalf("Vault config did not patch: %v", err)
	}
	del := server.HandleEnvelope(ctx, &enginev1.EngineEnvelope{RequestId: "delete", Body: &enginev1.EngineEnvelope_Request{Request: &enginev1.EngineRequest{Method: &enginev1.EngineRequest_DeleteManualServer{DeleteManualServer: &enginev1.DeleteManualServerRequest{ServerId: summary.GetEntryId()}}}}})
	if !del.GetResponse().GetDeleteManualServer().GetDeleted() {
		t.Fatalf("delete: %+v", del.GetResponse())
	}
	if _, err := ss.GetServer(ctx, summary.GetEntryId()); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("server remains: %v", err)
	}
	if _, err := vault.GetSecret(ctx, "manual_server:"+summary.GetEntryId()); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("secret remains: %v", err)
	}
	snap, err = a.Snapshot(ctx, nil)
	if err != nil {
		t.Fatal(err)
	}
	if len(snap.GetServers()) != 0 || snap.GetStatus().GetActiveEntryId() != "" {
		t.Fatalf("manual server remains active after deletion: %+v", snap)
	}
}
