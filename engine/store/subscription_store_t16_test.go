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

func TestSaveSubscription_First404SavesAndPreservesActionURLs(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "sub-first-404.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	subStore, err := store.NewSubscriptionStore(st)
	if err != nil {
		t.Fatalf("NewSubscriptionStore: %v", err)
	}

	parser := subscription.NewParser(libxray.NewNativeAdapter())

	// First ever save for this subscription is HTTP 404 HWID_LIMIT with cabinet/support/renew links.
	first404Headers := http.Header{
		"Date":                       []string{"Wed, 25 Nov 2026 12:00:00 GMT"},
		"x-hwid-active":              []string{"true"},
		"x-hwid-limit":               []string{"3"},
		"x-hwid-max-devices-reached": []string{"true"},
		"Profile-Web-Page-Url":       []string{"https://panel.example.invalid/cabinet"},
		"Support-Url":                []string{"https://t.me/support_first_404"},
		"Sub-Expire-Button-Link":     []string{"https://panel.example.invalid/renew"},
	}
	parsedFirst404, err := parser.Parse(ctx, subscription.ParseInput{
		SubscriptionID: "sub-first-404",
		StatusCode:     http.StatusNotFound,
		Headers:        first404Headers,
		Body:           []byte(`{"message":"Max devices reached"}`),
	})
	if err != nil {
		t.Fatalf("first 404 Parse: %v", err)
	}

	if err := subStore.SaveSubscription(ctx, store.StoredSubscription{
		ID:           "sub-first-404",
		Title:        "Blocked Profile",
		URLSecretRef: "sub:sub-first-404",
		XHWID:        "WIN-1234567890",
	}, parsedFirst404); err != nil {
		t.Fatalf("SaveSubscription first 404: %v", err)
	}

	got1, err := subStore.GetSubscription(ctx, "sub-first-404")
	if err != nil {
		t.Fatalf("GetSubscription after first 404: %v", err)
	}
	if got1.ProfileWebPageURL != "https://panel.example.invalid/cabinet" {
		t.Fatalf("expected ProfileWebPageURL saved on first 404, got %q", got1.ProfileWebPageURL)
	}
	if got1.SupportURL != "https://t.me/support_first_404" {
		t.Fatalf("expected SupportURL saved on first 404, got %q", got1.SupportURL)
	}
	if got1.ExpireButtonLink != "https://panel.example.invalid/renew" {
		t.Fatalf("expected ExpireButtonLink saved on first 404, got %q", got1.ExpireButtonLink)
	}

	// Subsequent 404 without URL headers must NOT overwrite saved URLs with empty strings.
	second404Headers := http.Header{
		"Date":                       []string{"Wed, 25 Nov 2026 12:05:00 GMT"},
		"x-hwid-active":              []string{"true"},
		"x-hwid-limit":               []string{"4"},
		"x-hwid-max-devices-reached": []string{"true"},
	}
	parsedSecond404, err := parser.Parse(ctx, subscription.ParseInput{
		SubscriptionID: "sub-first-404",
		StatusCode:     http.StatusNotFound,
		Headers:        second404Headers,
		Body:           []byte(`{"message":"Max devices reached"}`),
	})
	if err != nil {
		t.Fatalf("second 404 Parse: %v", err)
	}
	if err := subStore.SaveSubscription(ctx, store.StoredSubscription{ID: "sub-first-404"}, parsedSecond404); err != nil {
		t.Fatalf("SaveSubscription second 404: %v", err)
	}

	got2, err := subStore.GetSubscription(ctx, "sub-first-404")
	if err != nil {
		t.Fatalf("GetSubscription after second 404: %v", err)
	}
	if got2.HwidLimit != 4 {
		t.Fatalf("expected HwidLimit updated to 4, got %d", got2.HwidLimit)
	}
	if got2.ProfileWebPageURL != "https://panel.example.invalid/cabinet" ||
		got2.SupportURL != "https://t.me/support_first_404" ||
		got2.ExpireButtonLink != "https://panel.example.invalid/renew" {
		t.Fatalf("existing URLs overwritten by empty 404 headers: %+v", got2)
	}

	// Third 404 with a non-empty Support-Url updates it while preserving other non-empty URLs.
	third404Headers := http.Header{
		"Date":                       []string{"Wed, 25 Nov 2026 12:10:00 GMT"},
		"x-hwid-active":              []string{"true"},
		"x-hwid-limit":               []string{"4"},
		"x-hwid-max-devices-reached": []string{"true"},
		"Support-Url":                []string{"https://t.me/support_updated"},
	}
	parsedThird404, err := parser.Parse(ctx, subscription.ParseInput{
		SubscriptionID: "sub-first-404",
		StatusCode:     http.StatusNotFound,
		Headers:        third404Headers,
		Body:           []byte(`{"message":"Max devices reached"}`),
	})
	if err != nil {
		t.Fatalf("third 404 Parse: %v", err)
	}
	if err := subStore.SaveSubscription(ctx, store.StoredSubscription{ID: "sub-first-404"}, parsedThird404); err != nil {
		t.Fatalf("SaveSubscription third 404: %v", err)
	}

	got3, err := subStore.GetSubscription(ctx, "sub-first-404")
	if err != nil {
		t.Fatalf("GetSubscription after third 404: %v", err)
	}
	if got3.SupportURL != "https://t.me/support_updated" ||
		got3.ProfileWebPageURL != "https://panel.example.invalid/cabinet" ||
		got3.ExpireButtonLink != "https://panel.example.invalid/renew" {
		t.Fatalf("unexpected URL merge on third 404: %+v", got3)
	}
}
