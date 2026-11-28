package store_test

import (
	"context"
	"net/http"
	"path/filepath"
	"testing"

	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
)

func TestSaveSubscription_PreservesTitleOverrideWhenProfileTitleEmpty(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "title-override.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	subStore, err := store.NewSubscriptionStore(st)
	if err != nil {
		t.Fatalf("NewSubscriptionStore: %v", err)
	}

	parser := subscription.NewParser(libxray.NewNativeAdapter())
	body := `[{"remarks":"🇩🇪 DE-1","outbounds":[{"tag":"proxy","protocol":"vless","settings":{"vnext":[{"address":"198.51.100.1","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000001"}]}]}}]}]`

	// Initial save with user-supplied titleOverride and no Profile-Title header.
	parsed1, err := parser.Parse(ctx, subscription.ParseInput{
		SubscriptionID: "sub-title",
		StatusCode:     http.StatusOK,
		Headers:        http.Header{"Date": []string{"Wed, 25 Nov 2026 12:00:00 GMT"}},
		Body:           []byte(body),
	})
	if err != nil {
		t.Fatalf("Parse 1: %v", err)
	}
	if err := subStore.SaveSubscription(ctx, store.StoredSubscription{
		ID:           "sub-title",
		Title:        "My Custom Profile",
		URLSecretRef: "sub:sub-title",
		XHWID:        "WIN-1234567890",
	}, parsed1); err != nil {
		t.Fatalf("SaveSubscription 1: %v", err)
	}

	// Refresh without Profile-Title and empty titleOverride must preserve "My Custom Profile".
	parsed2, err := parser.Parse(ctx, subscription.ParseInput{
		SubscriptionID: "sub-title",
		StatusCode:     http.StatusOK,
		Headers:        http.Header{"Date": []string{"Wed, 25 Nov 2026 12:05:00 GMT"}},
		Body:           []byte(body),
	})
	if err != nil {
		t.Fatalf("Parse 2: %v", err)
	}
	if err := subStore.SaveSubscription(ctx, store.StoredSubscription{
		ID:           "sub-title",
		Title:        "",
		URLSecretRef: "sub:sub-title",
		XHWID:        "WIN-1234567890",
	}, parsed2); err != nil {
		t.Fatalf("SaveSubscription 2: %v", err)
	}

	got, err := subStore.GetSubscription(ctx, "sub-title")
	if err != nil {
		t.Fatalf("GetSubscription after refresh: %v", err)
	}
	if got.Title != "My Custom Profile" {
		t.Fatalf("expected preserved title %q, got %q", "My Custom Profile", got.Title)
	}

	// Subsequent refresh WITH Profile-Title header updates the title cleanly.
	parsed3, err := parser.Parse(ctx, subscription.ParseInput{
		SubscriptionID: "sub-title",
		StatusCode:     http.StatusOK,
		Headers: http.Header{
			"Date":          []string{"Wed, 25 Nov 2026 12:10:00 GMT"},
			"Profile-Title": []string{"Official Provider"},
		},
		Body: []byte(body),
	})
	if err != nil {
		t.Fatalf("Parse 3: %v", err)
	}
	if err := subStore.SaveSubscription(ctx, store.StoredSubscription{
		ID: "sub-title",
	}, parsed3); err != nil {
		t.Fatalf("SaveSubscription 3: %v", err)
	}
	got3, err := subStore.GetSubscription(ctx, "sub-title")
	if err != nil {
		t.Fatalf("GetSubscription 3: %v", err)
	}
	if got3.Title != "Official Provider" {
		t.Fatalf("expected updated title %q, got %q", "Official Provider", got3.Title)
	}
}
