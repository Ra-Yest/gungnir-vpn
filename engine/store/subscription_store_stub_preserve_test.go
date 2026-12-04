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

func TestSaveSubscription_HTTP200StubPreservesExistingRealServersAndCaches(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "sub-stub-preserve.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	subStore, err := store.NewSubscriptionStore(st)
	if err != nil {
		t.Fatalf("NewSubscriptionStore: %v", err)
	}

	parser := subscription.NewParser(libxray.NewNativeAdapter())
	realBody := `[
		{"remarks":"DE-1","outbounds":[{"tag":"proxy","protocol":"vless","settings":{"vnext":[{"address":"198.51.100.1","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000001"}]}]}}]},
		{"remarks":"FI-1","outbounds":[{"tag":"proxy","protocol":"vless","settings":{"vnext":[{"address":"198.51.100.2","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000001"}]}]}}]}
	]`
	initParsed, err := parser.Parse(ctx, subscription.ParseInput{
		SubscriptionID: "sub-preserve",
		StatusCode:     http.StatusOK,
		Headers: http.Header{
			"Date":          []string{"Fri, 04 Dec 2026 12:00:00 GMT"},
			"Profile-Title": []string{"NightVPN"},
		},
		Body: []byte(realBody),
	})
	if err != nil {
		t.Fatalf("initial Parse: %v", err)
	}
	if err := subStore.SaveSubscription(ctx, store.StoredSubscription{
		ID:           "sub-preserve",
		URLSecretRef: "sub:sub-preserve",
		XHWID:        "WIN-1234567890",
	}, initParsed); err != nil {
		t.Fatalf("initial SaveSubscription: %v", err)
	}

	entry1 := initParsed.Entries[0].EntryID
	if err := subStore.SetFavorite(ctx, entry1, true); err != nil {
		t.Fatalf("SetFavorite: %v", err)
	}
	if err := subStore.UpsertLastGoodCache(ctx, store.LastGoodEntry{
		EntryID:        entry1,
		NetFingerprint: "wifi:home",
		LatencyMs:      37,
		VerifiedAtUnix: 1796385600,
	}); err != nil {
		t.Fatalf("UpsertLastGoodCache: %v", err)
	}

	stubLinks := base64.StdEncoding.EncodeToString([]byte(
		"vless://00000000-0000-0000-0000-000000000000@0.0.0.0:1?encryption=none#Скачайте рекомендуемое приложение NightVPN\n",
	))
	stubParsed, err := parser.Parse(ctx, subscription.ParseInput{
		SubscriptionID: "sub-preserve",
		StatusCode:     http.StatusOK,
		Headers: http.Header{
			"Date":        []string{"Fri, 04 Dec 2026 18:30:59 GMT"},
			"Support-Url": []string{"https://t.me/nightvpn_supports_bot"},
		},
		Body: []byte(stubLinks),
	})
	if err != nil {
		t.Fatalf("stub Parse: %v", err)
	}
	if stubParsed.HTTPAssessment.ReasonCode != enginev1.ReasonCode_REASON_CODE_SUB_STUB {
		t.Fatalf("expected REASON_CODE_SUB_STUB, got %v", stubParsed.HTTPAssessment.ReasonCode)
	}

	if err := subStore.SaveSubscription(ctx, store.StoredSubscription{
		ID:           "sub-preserve",
		URLSecretRef: "sub:sub-preserve",
		XHWID:        "WIN-1234567890",
	}, stubParsed); err != nil {
		t.Fatalf("stub SaveSubscription: %v", err)
	}

	gotSub, err := subStore.GetSubscription(ctx, "sub-preserve")
	if err != nil {
		t.Fatalf("GetSubscription: %v", err)
	}
	if gotSub.IsStub {
		t.Fatalf("expected IsStub=false when real servers are preserved, got true")
	}
	if gotSub.LastHTTPStatus != http.StatusOK {
		t.Fatalf("expected LastHTTPStatus=200, got %d", gotSub.LastHTTPStatus)
	}
	if gotSub.SupportURL != "https://t.me/nightvpn_supports_bot" {
		t.Fatalf("expected SupportURL updated, got %q", gotSub.SupportURL)
	}

	servers, err := subStore.ListServers(ctx, "sub-preserve", false, "")
	if err != nil {
		t.Fatalf("ListServers: %v", err)
	}
	if len(servers) != 2 {
		t.Fatalf("expected 2 preserved real servers, got %d", len(servers))
	}
	for _, s := range servers {
		if s.Class == subscription.ClassStub {
			t.Fatalf("unexpected stub server in preserved list: %+v", s)
		}
	}
	if !servers[0].IsFavorite {
		t.Fatalf("expected favorite flag preserved on %s", servers[0].EntryID)
	}
	if lg, ok := servers[0].LastGoodCache["wifi:home"]; !ok || lg.LatencyMs != 37 {
		t.Fatalf("expected last_good_cache preserved on %s, got %+v", servers[0].EntryID, servers[0].LastGoodCache)
	}
}
