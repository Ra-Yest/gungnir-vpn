package orchestrator_test

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
)

func TestSettingsBackupSecretsAndImport(t *testing.T) {
	ctx := context.Background()
	st, ss, vault := openTestActorStore(t)
	a, err := orchestrator.NewActor(orchestrator.WithStore(st), orchestrator.WithSubscriptionStore(ss), orchestrator.WithVault(vault), orchestrator.WithLibXray(libxray.NewFakeAdapter()))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	const subURL = "https://example.invalid/sub?token=backup-secret"
	const uuid = "11111111-2222-4333-8444-555555555555"
	const pbk = "BackupRealityKey"
	uri := "vless://" + uuid + "@example.com:443?security=reality&pbk=" + pbk
	if err := vault.PutSecret(ctx, "sub:sub-import", []byte(subURL)); err != nil {
		t.Fatal(err)
	}
	if err := ss.SaveImportedSubscription(ctx, "sub-import", "Imported", "sub:sub-import"); err != nil {
		t.Fatal(err)
	}
	srv, err := a.AddManualServer(ctx, uri, "Manual")
	if err != nil {
		t.Fatal(err)
	}
	if err := ss.SetFavorite(ctx, srv.GetEntryId(), true); err != nil {
		t.Fatal(err)
	}
	plain, err := a.ExportSettingsBackup(ctx, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{subURL, uri, uuid, pbk} {
		if bytes.Contains(plain, []byte(secret)) {
			t.Fatal("secret in redacted backup")
		}
	}
	full, err := a.ExportSettingsBackup(ctx, true)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(full, []byte(subURL)) || !bytes.Contains(full, []byte(uuid)) {
		t.Fatal("secret backup incomplete")
	}
	withoutVault, err := orchestrator.NewActor(orchestrator.WithStore(st), orchestrator.WithSubscriptionStore(ss), orchestrator.WithLibXray(libxray.NewFakeAdapter()))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := withoutVault.ExportSettingsBackup(ctx, false); err != nil {
		t.Fatalf("redacted export read Vault: %v", err)
	}
	_ = withoutVault.Close()
	st2, err := store.Open(ctx, ":memory:")
	if err != nil {
		t.Fatal(err)
	}
	defer st2.Close()
	ss2, _ := store.NewSubscriptionStore(st2)
	v2, _ := store.NewVault(st2)
	a2, err := orchestrator.NewActor(orchestrator.WithStore(st2), orchestrator.WithSubscriptionStore(ss2), orchestrator.WithVault(v2), orchestrator.WithLibXray(libxray.NewFakeAdapter()))
	if err != nil {
		t.Fatal(err)
	}
	defer a2.Close()
	subs, manuals, err := a2.ImportSettingsBackup(ctx, full)
	if err != nil || subs != 1 || manuals != 1 {
		t.Fatalf("import counts %d %d: %v", subs, manuals, err)
	}
	list, err := ss2.ListSubscriptions(ctx)
	if err != nil || len(list) != 1 {
		t.Fatalf("subscriptions: %+v %v", list, err)
	}
	restored, err := v2.GetSecret(ctx, list[0].URLSecretRef)
	if err != nil || string(restored) != subURL {
		t.Fatal("subscription URL not restored")
	}
	rows, err := ss2.ListServers(ctx, "manual", false, "")
	if err != nil || len(rows) != 1 || !rows[0].IsFavorite {
		t.Fatalf("manual favorite not restored: %+v %v", rows, err)
	}
	restored, err = v2.GetSecret(ctx, rows[0].SecretRef)
	if err != nil || string(restored) != uri {
		t.Fatal("manual URI not restored")
	}
	if _, _, err := a2.ImportSettingsBackup(ctx, []byte("{bad")); err == nil {
		t.Fatal("accepted invalid JSON")
	}
	if _, _, err := a2.ImportSettingsBackup(ctx, []byte(strings.Repeat("x", 256*1024))); err == nil {
		t.Fatal("accepted oversized backup")
	}
}
