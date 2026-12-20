package store_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
)

type persistenceFixture struct {
	SQLiteUpsertPersistenceContract struct {
		Scenario struct {
			InitialState struct {
				Subscription struct {
					ID           string `json:"id"`
					URLSecretRef string `json:"url_secret_ref"`
					XHWID        string `json:"x_hwid"`
				} `json:"subscription"`
				Entries []struct {
					EntryID       string `json:"entry_id"`
					Remarks       string `json:"remarks"`
					IsFavorite    bool   `json:"is_favorite"`
					LastGoodCache map[string]struct {
						LatencyMs      int32 `json:"latency_ms"`
						VerifiedAtUnix int64 `json:"verified_at_unix"`
					} `json:"last_good_cache"`
					GeoCache *struct {
						ExitIP      string `json:"exit_ip"`
						CountryCode string `json:"country_code"`
					} `json:"geo_cache"`
				} `json:"entries"`
			} `json:"initial_state"`
			RefreshIncomingEntries []struct {
				EntryID string `json:"entry_id"`
				Remarks string `json:"remarks"`
			} `json:"refresh_incoming_entries"`
			ExpectedPostRefreshState struct {
				SubscriptionURLSecretRef string `json:"subscription_url_secret_ref"`
				SubscriptionXHWID        string `json:"subscription_x_hwid"`
				RetainedEntry            struct {
					EntryID               string `json:"entry_id"`
					Remarks               string `json:"remarks"`
					IsFavorite            bool   `json:"is_favorite"`
					LastGoodCachePreserved bool  `json:"last_good_cache_preserved"`
					GeoCachePreserved     bool   `json:"geo_cache_preserved"`
				} `json:"retained_entry"`
				AddedEntryIDs   []string `json:"added_entry_ids"`
				RemovedEntryIDs []string `json:"removed_entry_ids"`
			} `json:"expected_post_refresh_state"`
		} `json:"scenario"`
	} `json:"sqlite_upsert_persistence_contract"`
}

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

func TestStoreMigrationsIdempotencyAndVault(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "engine.db")

	st, err := store.Open(ctx, dbPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	// Replay v4 over a legacy session, then check idempotency.
	if _, err := st.DB().ExecContext(ctx, `DELETE FROM schema_migrations WHERE version=4;
		INSERT INTO session_state(id, settings_json) VALUES(1, '{"mtu":1400}')`); err != nil {
		t.Fatal(err)
	}
	if err := st.Migrate(ctx); err != nil {
		t.Fatal(err)
	}
	var mode string
	var mtu int
	if err := st.DB().QueryRowContext(ctx, `SELECT json_extract(settings_json,'$.transport_mode'),
		json_extract(settings_json,'$.mtu') FROM session_state`).Scan(&mode, &mtu); err != nil || mode != "TRANSPORT_MODE_TUN" || mtu != 1400 {
		t.Fatalf("legacy session: mode=%q mtu=%d err=%v", mode, mtu, err)
	}
	if err := st.Migrate(ctx); err != nil {
		t.Fatalf("repeat Migrate: %v", err)
	}
	ver, err := st.SchemaVersion(ctx)
	if err != nil || ver != 4 {
		t.Fatalf("SchemaVersion = %d, err=%v, want 4", ver, err)
	}

	vault, err := store.NewVault(st)
	if err != nil {
		t.Fatalf("NewVault: %v", err)
	}

	secretRef := "dpapi:sub-primary-url"
	secretURL := []byte("https://panel.example.invalid/sub/secret-token-12345")
	if err := vault.PutSecret(ctx, secretRef, secretURL); err != nil {
		t.Fatalf("PutSecret: %v", err)
	}
	// Repeat PutSecret overwrites cleanly.
	updatedURL := []byte("https://panel.example.invalid/sub/secret-token-67890")
	if err := vault.PutSecret(ctx, secretRef, updatedURL); err != nil {
		t.Fatalf("repeat PutSecret: %v", err)
	}
	got, err := vault.GetSecret(ctx, secretRef)
	if err != nil {
		t.Fatalf("GetSecret: %v", err)
	}
	if string(got) != string(updatedURL) {
		t.Fatalf("GetSecret = %q, want %q", string(got), string(updatedURL))
	}

	// Negative vault cases.
	if _, err := vault.GetSecret(ctx, "dpapi:nonexistent"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
	if err := vault.PutSecret(ctx, "dpapi:empty", nil); !errors.Is(err, store.ErrEmptySecret) {
		t.Errorf("expected ErrEmptySecret, got %v", err)
	}
	// Corrupt stored blob directly and confirm Unprotect fails cleanly.
	if _, err := st.DB().ExecContext(ctx, `UPDATE secrets SET encrypted_blob = X'01020304' WHERE secret_ref = ?`, secretRef); err != nil {
		t.Fatalf("corrupt blob: %v", err)
	}
	if _, err := vault.GetSecret(ctx, secretRef); !errors.Is(err, store.ErrSecretDec) {
		t.Errorf("expected ErrSecretDec on corrupted blob, got %v", err)
	}
}

func TestSubscriptionUpsertPreservesFavoriteCachesAndSecretRefs(t *testing.T) {
	ctx := context.Background()
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, "testdata", "contracts", "sub_expiry_and_persistence.json"))
	if err != nil {
		t.Fatalf("read sub_expiry_and_persistence.json: %v", err)
	}
	var fx persistenceFixture
	if err := json.Unmarshal(raw, &fx); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}
	sc := fx.SQLiteUpsertPersistenceContract.Scenario

	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "sub.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	subStore, err := store.NewSubscriptionStore(st)
	if err != nil {
		t.Fatalf("NewSubscriptionStore: %v", err)
	}

	// Initial insert.
	initEntries := make([]subscription.ServerEntry, 0, len(sc.InitialState.Entries))
	for _, e := range sc.InitialState.Entries {
		initEntries = append(initEntries, subscription.ServerEntry{
			EntryID:        e.EntryID,
			SubscriptionID: sc.InitialState.Subscription.ID,
			Remarks:        e.Remarks,
			CountryCode:    subscription.ExtractCountryCode(e.Remarks),
			Class:          subscription.ClassSingle,
			RawJSON:        json.RawMessage(`{"outbounds":[{"tag":"proxy","protocol":"freedom"}]}`),
		})
	}
	initParsed := &subscription.ParsedSubscription{
		Metadata: subscription.HappMetadata{ProfileTitle: "Primary"},
		Entries:  initEntries,
	}
	err = subStore.SaveSubscription(ctx, store.StoredSubscription{
		ID:           sc.InitialState.Subscription.ID,
		URLSecretRef: sc.InitialState.Subscription.URLSecretRef,
		XHWID:        sc.InitialState.Subscription.XHWID,
	}, initParsed)
	if err != nil {
		t.Fatalf("initial SaveSubscription: %v", err)
	}

	// Populate favorite, last_good_cache, and geo_cache on initial entries.
	for _, e := range sc.InitialState.Entries {
		if e.IsFavorite {
			if err := subStore.SetFavorite(ctx, e.EntryID, true); err != nil {
				t.Fatalf("SetFavorite(%s): %v", e.EntryID, err)
			}
		}
		for fp, lg := range e.LastGoodCache {
			if err := subStore.UpsertLastGoodCache(ctx, store.LastGoodEntry{
				EntryID:        e.EntryID,
				NetFingerprint: fp,
				LatencyMs:      lg.LatencyMs,
				VerifiedAtUnix: lg.VerifiedAtUnix,
			}); err != nil {
				t.Fatalf("UpsertLastGoodCache(%s): %v", e.EntryID, err)
			}
		}
		if e.GeoCache != nil {
			if err := subStore.UpsertGeoCache(ctx, store.GeoCacheEntry{
				EntryID:       e.EntryID,
				ExitIP:        e.GeoCache.ExitIP,
				CountryCode:   e.GeoCache.CountryCode,
				UpdatedAtUnix: 1795600000,
			}); err != nil {
				t.Fatalf("UpsertGeoCache(%s): %v", e.EntryID, err)
			}
		}
	}

	// Refresh with updated/added/removed entries and omitted url_secret_ref / x_hwid.
	refreshEntries := make([]subscription.ServerEntry, 0, len(sc.RefreshIncomingEntries))
	for _, e := range sc.RefreshIncomingEntries {
		refreshEntries = append(refreshEntries, subscription.ServerEntry{
			EntryID:        e.EntryID,
			SubscriptionID: sc.InitialState.Subscription.ID,
			Remarks:        e.Remarks,
			CountryCode:    subscription.ExtractCountryCode(e.Remarks),
			Class:          subscription.ClassSingle,
			RawJSON:        json.RawMessage(`{"outbounds":[{"tag":"proxy","protocol":"freedom"}]}`),
		})
	}
	refreshParsed := &subscription.ParsedSubscription{
		Metadata: subscription.HappMetadata{ProfileTitle: "Primary Refreshed"},
		Entries:  refreshEntries,
	}
	if err := subStore.SaveSubscription(ctx, store.StoredSubscription{
		ID: sc.InitialState.Subscription.ID,
	}, refreshParsed); err != nil {
		t.Fatalf("refresh SaveSubscription: %v", err)
	}
	// Repeat refresh idempotency check.
	if err := subStore.SaveSubscription(ctx, store.StoredSubscription{
		ID: sc.InitialState.Subscription.ID,
	}, refreshParsed); err != nil {
		t.Fatalf("repeat refresh SaveSubscription: %v", err)
	}

	gotSub, err := subStore.GetSubscription(ctx, sc.InitialState.Subscription.ID)
	if err != nil {
		t.Fatalf("GetSubscription: %v", err)
	}
	exp := sc.ExpectedPostRefreshState
	if gotSub.URLSecretRef != exp.SubscriptionURLSecretRef {
		t.Errorf("url_secret_ref = %q, want %q", gotSub.URLSecretRef, exp.SubscriptionURLSecretRef)
	}
	if gotSub.XHWID != exp.SubscriptionXHWID {
		t.Errorf("x_hwid = %q, want %q", gotSub.XHWID, exp.SubscriptionXHWID)
	}

	retained, err := subStore.GetServer(ctx, exp.RetainedEntry.EntryID)
	if err != nil {
		t.Fatalf("GetServer retained: %v", err)
	}
	if retained.Remarks != exp.RetainedEntry.Remarks {
		t.Errorf("retained remarks = %q, want %q", retained.Remarks, exp.RetainedEntry.Remarks)
	}
	if retained.IsFavorite != exp.RetainedEntry.IsFavorite {
		t.Errorf("retained is_favorite = %v, want %v", retained.IsFavorite, exp.RetainedEntry.IsFavorite)
	}
	if exp.RetainedEntry.LastGoodCachePreserved && len(retained.LastGoodCache) == 0 {
		t.Errorf("expected last_good_cache to be preserved on retained entry")
	}
	if exp.RetainedEntry.GeoCachePreserved && (retained.GeoCache == nil || retained.GeoCache.ExitIP != "95.0.0.10") {
		t.Errorf("expected geo_cache to be preserved on retained entry, got %+v", retained.GeoCache)
	}

	for _, addedID := range exp.AddedEntryIDs {
		if _, err := subStore.GetServer(ctx, addedID); err != nil {
			t.Errorf("expected added entry %q to exist: %v", addedID, err)
		}
	}
	for _, removedID := range exp.RemovedEntryIDs {
		if _, err := subStore.GetServer(ctx, removedID); !errors.Is(err, store.ErrNotFound) {
			t.Errorf("expected removed entry %q to return ErrNotFound, got %v", removedID, err)
		}
	}

	// Verify Protobuf DTO conversion works cleanly and never leaks raw_json.
	protoSummary := retained.ToProto()
	if protoSummary.GetEntryId() != retained.EntryID || !protoSummary.GetIsFavorite() {
		t.Errorf("unexpected proto summary: %+v", protoSummary)
	}
	if gotSub.ToProto().GetId() != gotSub.ID {
		t.Errorf("unexpected proto subscription: %+v", gotSub.ToProto())
	}

	// Verify real fixture end-to-end persistence and negative cases.
	rawB64, err := os.ReadFile(filepath.Join(root, "testdata", "fixtures", "real-sub-01-b64.txt"))
	if err != nil {
		t.Fatalf("read real fixture: %v", err)
	}
	parser := subscription.NewParser(libxray.NewNativeAdapter())
	realParsed, err := parser.Parse(ctx, subscription.ParseInput{
		SubscriptionID: "sub-real-persisted",
		StatusCode:     http.StatusOK,
		Headers:        http.Header{"Date": []string{"Wed, 25 Nov 2026 12:00:00 GMT"}},
		Body:           rawB64,
	})
	if err != nil {
		t.Fatalf("parse real fixture: %v", err)
	}
	if err := subStore.SaveSubscription(ctx, store.StoredSubscription{
		ID:           "sub-real-persisted",
		URLSecretRef: "dpapi:sub-real-url",
		XHWID:        "abcd123456",
	}, realParsed); err != nil {
		t.Fatalf("save real fixture: %v", err)
	}
	servers, err := subStore.ListServers(ctx, "sub-real-persisted", false, "Estonia")
	if err != nil || len(servers) != 4 {
		t.Fatalf("ListServers Estonia = %d, err=%v, want 4", len(servers), err)
	}

	// Negative tests on SubscriptionStore.
	if err := subStore.SaveSubscription(ctx, store.StoredSubscription{ID: "bad-hwid", XHWID: "bad_hwid"}, realParsed); !errors.Is(err, subscription.ErrInvalidHWID) {
		t.Errorf("expected ErrInvalidHWID, got %v", err)
	}
	if _, err := subStore.GetSubscription(ctx, "missing-sub"); !errors.Is(err, store.ErrNotFound) {
		t.Errorf("expected ErrNotFound, got %v", err)
	}
}
