package store

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/Ra-Yest/gungnir-vpn/engine/libxray"
	"github.com/Ra-Yest/gungnir-vpn/engine/subscription"
)

func TestStoreWALMigrationsDeduplicationAndSecretRefs(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "gungnir.db")
	vault := NewMemorySecretVault()

	st, err := Open(ctx, dbPath, vault)
	if err != nil {
		t.Fatalf("Open() error = %v", err)
	}
	defer func() { _ = st.Close() }()

	mode, err := st.JournalMode(ctx)
	if err != nil {
		t.Fatalf("JournalMode() error = %v", err)
	}
	if mode != "wal" {
		t.Fatalf("JournalMode = %q, want \"wal\"", mode)
	}

	ver, err := st.SchemaVersion(ctx)
	if err != nil {
		t.Fatalf("SchemaVersion() error = %v", err)
	}
	if ver != 1 {
		t.Fatalf("SchemaVersion = %d, want 1", ver)
	}

	// Re-opening existing DB must keep migrations idempotent.
	if err := st.Close(); err != nil {
		t.Fatalf("Close() error = %v", err)
	}
	st, err = Open(ctx, dbPath, vault)
	if err != nil {
		t.Fatalf("re-Open() error = %v", err)
	}

	adapter := libxray.NewFakeAdapter()
	fixture05, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", "05-happ-hash-headers.txt"))
	if err != nil {
		t.Fatalf("read fixture 05: %v", err)
	}
	hdrs := make(http.Header)
	hdrs.Set("Date", "Sat, 21 Nov 2026 10:00:00 GMT")

	secretSubURL := "https://panel.example.invalid/sub/token-secret-xyz-12345"
	secretAgeKey := "AGE-SECRET-KEY-1MASKED0000000000000000000000000000000000"

	parsed, err := subscription.ParseSubscription(ctx, subscription.ParseOptions{
		SubscriptionID: "sub-dedup-test",
		SourceURL:      secretSubURL,
		StatusCode:     http.StatusOK,
		Headers:        hdrs,
		Body:           fixture05,
		AgeSecretKey:   secretAgeKey,
		Adapter:        adapter,
		NowUnix:        1795255200,
	})
	if err != nil {
		t.Fatalf("ParseSubscription() error = %v", err)
	}

	if err := st.SaveSubscription(ctx, parsed, secretSubURL, secretAgeKey); err != nil {
		t.Fatalf("SaveSubscription() error = %v", err)
	}

	// Verify routing rules are deduplicated by hash in SQLite:
	// 2 entries each referencing 2 identical rules => 2 unique rows, 4 links.
	uniqueRules, err := st.CountUniqueRoutingRules(ctx)
	if err != nil {
		t.Fatalf("CountUniqueRoutingRules() error = %v", err)
	}
	linkCount, err := st.CountEntryRuleLinks(ctx)
	if err != nil {
		t.Fatalf("CountEntryRuleLinks() error = %v", err)
	}
	if uniqueRules != 2 || linkCount != 4 {
		t.Fatalf("dedup counts = (unique=%d, links=%d), want (2, 4)", uniqueRules, linkCount)
	}

	// Saving a second subscription with the same rules reuses the existing rule hashes.
	parsed2, err := subscription.ParseSubscription(ctx, subscription.ParseOptions{
		SubscriptionID: "sub-dedup-test-2",
		SourceURL:      "https://panel.example.invalid/sub/second-token-999",
		StatusCode:     http.StatusOK,
		Headers:        hdrs,
		Body:           fixture05,
		Adapter:        adapter,
		NowUnix:        1795255201,
	})
	if err != nil {
		t.Fatalf("ParseSubscription(2) error = %v", err)
	}
	if err := st.SaveSubscription(ctx, parsed2, "https://panel.example.invalid/sub/second-token-999", ""); err != nil {
		t.Fatalf("SaveSubscription(2) error = %v", err)
	}
	uniqueAfter, err := st.CountUniqueRoutingRules(ctx)
	if err != nil {
		t.Fatalf("CountUniqueRoutingRules(after) error = %v", err)
	}
	linksAfter, err := st.CountEntryRuleLinks(ctx)
	if err != nil {
		t.Fatalf("CountEntryRuleLinks(after) error = %v", err)
	}
	if uniqueAfter != 2 || linksAfter != 8 {
		t.Fatalf("cross-sub dedup counts = (unique=%d, links=%d), want (2, 8)", uniqueAfter, linksAfter)
	}

	// ListSubscriptions round-trip check.
	subs, err := st.ListSubscriptions(ctx)
	if err != nil {
		t.Fatalf("ListSubscriptions() error = %v", err)
	}
	if len(subs) != 2 || len(subs[0].Entries) != 2 {
		t.Fatalf("unexpected ListSubscriptions result: %+v", subs)
	}

	// SecretVault resolution check.
	gotURL, gotAge, err := st.GetSubscriptionSecrets(ctx, "sub-dedup-test")
	if err != nil {
		t.Fatalf("GetSubscriptionSecrets() error = %v", err)
	}
	if gotURL != secretSubURL || gotAge != secretAgeKey {
		t.Fatalf("secrets mismatch: got (%q, %q)", gotURL, gotAge)
	}

	// Entry config reconstruction check (vault config + deduplicated SQLite routing rules).
	reconstructed, err := st.LoadEntryConfig(ctx, parsed.Entries[0].Entry.ID)
	if err != nil {
		t.Fatalf("LoadEntryConfig() error = %v", err)
	}
	routingMap, ok := reconstructed["routing"].(map[string]any)
	if !ok {
		t.Fatalf("reconstructed config missing routing map")
	}
	rulesSlice, ok := routingMap["rules"].([]any)
	if !ok || len(rulesSlice) != 2 {
		t.Fatalf("reconstructed routing.rules len = %d, want 2", len(rulesSlice))
	}

	// Verify SQLite file on disk stores ONLY secret references, never raw secrets.
	if _, err := st.db.ExecContext(ctx, "PRAGMA wal_checkpoint(TRUNCATE)"); err != nil {
		t.Fatalf("wal_checkpoint error = %v", err)
	}
	dbBytes, err := os.ReadFile(dbPath)
	if err != nil {
		t.Fatalf("read raw db file: %v", err)
	}
	forbidden := [][]byte{
		[]byte(secretSubURL),
		[]byte(secretAgeKey),
		[]byte("00000000-0000-4000-8000-000000000007"),
		[]byte("00000000-0000-4000-8000-000000000008"),
	}
	for _, needle := range forbidden {
		if bytes.Contains(dbBytes, needle) {
			t.Fatalf("raw SQLite database leaked secret %q on disk", string(needle))
		}
	}
}
