package store_test

import (
	"context"
	"encoding/json"
	"net/http"
	"path/filepath"
	"strings"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
)

func TestSaveSubscription_Non2xxAttentionPreservesExistingData(t *testing.T) {
	ctx := context.Background()
	st, err := store.Open(ctx, filepath.Join(t.TempDir(), "sub-ent3.db"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	defer func() { _ = st.Close() }()

	subStore, err := store.NewSubscriptionStore(st)
	if err != nil {
		t.Fatalf("NewSubscriptionStore: %v", err)
	}

	parser := subscription.NewParser(libxray.NewNativeAdapter())
	initialBody := `[
		{"remarks":"🇩🇪 DE-1","outbounds":[{"tag":"proxy","protocol":"vless","settings":{"vnext":[{"address":"198.51.100.1","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000001"}]}]}}]},
		{"remarks":"🇫🇮 FI-1","outbounds":[{"tag":"proxy","protocol":"vless","settings":{"vnext":[{"address":"198.51.100.2","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000001"}]}]}}]}
	]`
	initHeaders := http.Header{
		"Date":                            []string{"Wed, 25 Nov 2026 12:00:00 GMT"},
		"Profile-Title":                   []string{"Gungnir Pro"},
		"Subscription-Userinfo":           []string{"upload=1024; download=2048; total=1048576; expire=1800000000"},
		"Profile-Update-Interval":         []string{"12"},
		"Support-Url":                     []string{"https://t.me/support_example"},
		"Profile-Web-Page-Url":            []string{"https://panel.example.invalid/profile"},
		"Announce":                        []string{"Maintenance notice"},
		"Announce-Url":                    []string{"https://panel.example.invalid/news"},
		"Sub-Expire-Button-Link":          []string{"https://panel.example.invalid/renew"},
		"Subscription-Always-Hwid-Enable": []string{"1"},
		"Per-App-Proxy-Mode":              []string{"bypass"},
		"Per-App-Proxy-List":              []string{"discord.exe,steam.exe"},
		"Subscription-Autoconnect":        []string{"1"},
		"Subscription-Autoconnect-Type":   []string{"lowestdelay"},
		"No-Limit-Xhttp-Enabled":          []string{"1"},
	}
	initParsed, err := parser.Parse(ctx, subscription.ParseInput{
		SubscriptionID: "sub-ent3",
		StatusCode:     http.StatusOK,
		Headers:        initHeaders,
		Body:           []byte(initialBody),
	})
	if err != nil {
		t.Fatalf("initial Parse: %v", err)
	}

	if err := subStore.SaveSubscription(ctx, store.StoredSubscription{
		ID:              "sub-ent3",
		URLSecretRef:    "dpapi:sub-ent3-url",
		XHWID:           "WIN-1234567890",
		LastUpdatedUnix: 1795608000,
	}, initParsed); err != nil {
		t.Fatalf("initial SaveSubscription: %v", err)
	}

	entry1 := initParsed.Entries[0].EntryID
	entry2 := initParsed.Entries[1].EntryID
	if err := subStore.SetFavorite(ctx, entry1, true); err != nil {
		t.Fatalf("SetFavorite: %v", err)
	}
	if err := subStore.UpsertLastGoodCache(ctx, store.LastGoodEntry{
		EntryID:        entry1,
		NetFingerprint: "wifi:home",
		LatencyMs:      42,
		VerifiedAtUnix: 1795608000,
	}); err != nil {
		t.Fatalf("UpsertLastGoodCache: %v", err)
	}
	if err := subStore.UpsertGeoCache(ctx, store.GeoCacheEntry{
		EntryID:       entry1,
		ExitIP:        "203.0.113.55",
		CountryCode:   "DE",
		UpdatedAtUnix: 1795608000,
	}); err != nil {
		t.Fatalf("UpsertGeoCache: %v", err)
	}

	// Simulate Remnawave HTTP 404 Attention response with x-hwid-* headers and 0 entries.
	err404Headers := http.Header{
		"Date":                       []string{"Thu, 26 Nov 2026 12:00:00 GMT"},
		"x-hwid-active":              []string{"true"},
		"x-hwid-limit":               []string{"3"},
		"x-hwid-max-devices-reached": []string{"true"},
	}
	parsed404, err := parser.Parse(ctx, subscription.ParseInput{
		SubscriptionID: "sub-ent3",
		StatusCode:     http.StatusNotFound,
		Headers:        err404Headers,
		Body:           []byte(`{"message":"Max devices reached"}`),
	})
	if err != nil {
		t.Fatalf("404 attention Parse: %v", err)
	}
	if len(parsed404.Entries) != 0 {
		t.Fatalf("expected 0 entries on HTTP 404, got %d", len(parsed404.Entries))
	}

	if err := subStore.SaveSubscription(ctx, store.StoredSubscription{ID: "sub-ent3"}, parsed404); err != nil {
		t.Fatalf("SaveSubscription on HTTP 404: %v", err)
	}

	gotSub, err := subStore.GetSubscription(ctx, "sub-ent3")
	if err != nil {
		t.Fatalf("GetSubscription: %v", err)
	}

	// HTTPAssessment fields MUST be updated.
	if !gotSub.HwidActive || gotSub.HwidLimit != 3 || !gotSub.HwidMaxDevicesReached || gotSub.HwidNotSupported || gotSub.LastHTTPStatus != 404 {
		t.Fatalf("HTTPAssessment fields not updated: active=%v limit=%d max=%v notSup=%v status=%d",
			gotSub.HwidActive, gotSub.HwidLimit, gotSub.HwidMaxDevicesReached, gotSub.HwidNotSupported, gotSub.LastHTTPStatus)
	}

	// Existing Userinfo, Happ metadata, secret ref, HWID, and timestamps MUST be preserved.
	if gotSub.Title != "Gungnir Pro" || gotSub.URLSecretRef != "dpapi:sub-ent3-url" || gotSub.XHWID != "WIN-1234567890" {
		t.Errorf("subscription identity/title overwritten: %+v", gotSub)
	}
	if gotSub.UploadBytes != 1024 || gotSub.DownloadBytes != 2048 || gotSub.TotalBytes != 1048576 || gotSub.ExpireUnix != 1800000000 {
		t.Errorf("userinfo overwritten: up=%d down=%d total=%d expire=%d",
			gotSub.UploadBytes, gotSub.DownloadBytes, gotSub.TotalBytes, gotSub.ExpireUnix)
	}
	if gotSub.SupportURL != "https://t.me/support_example" || gotSub.ProfileWebPageURL != "https://panel.example.invalid/profile" ||
		gotSub.AnnounceText != "Maintenance notice" || gotSub.UpdateIntervalHours != 12 ||
		!gotSub.AlwaysHwidEnabled || gotSub.ProviderAppMode != enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_ALL_EXCEPT_SELECTED ||
		len(gotSub.ProviderAppList) != 2 || !gotSub.AutoconnectEnabled || gotSub.AutoconnectType != "lowestdelay" ||
		!gotSub.NoLimitXhttp || gotSub.LastUpdatedUnix != 1795608000 || gotSub.IsStub {
		t.Errorf("happ metadata or stub/timestamp overwritten: %+v", gotSub)
	}

	// Existing servers and their favorite / last_good_cache / geo_cache MUST be preserved.
	servers, err := subStore.ListServers(ctx, "sub-ent3", false, "")
	if err != nil {
		t.Fatalf("ListServers: %v", err)
	}
	if len(servers) != 2 {
		t.Fatalf("servers deleted on 404! got %d, want 2", len(servers))
	}
	s1, err := subStore.GetServer(ctx, entry1)
	if err != nil {
		t.Fatalf("GetServer(%s): %v", entry1, err)
	}
	if !s1.IsFavorite {
		t.Errorf("is_favorite was lost")
	}
	if lg, ok := s1.LastGoodCache["wifi:home"]; !ok || lg.LatencyMs != 42 {
		t.Errorf("last_good_cache was lost: %+v", s1.LastGoodCache)
	}
	if s1.GeoCache == nil || s1.GeoCache.ExitIP != "203.0.113.55" || s1.GeoCache.CountryCode != "DE" {
		t.Errorf("geo_cache was lost: %+v", s1.GeoCache)
	}
	if _, err := subStore.GetServer(ctx, entry2); err != nil {
		t.Errorf("second server %s was deleted: %v", entry2, err)
	}

	// Verify HTTP 500 non-2xx with 0 entries also preserves everything and updates last_http_status.
	parsed500 := &subscription.ParsedSubscription{
		HTTPAssessment: subscription.HwidHeaderAssessment{
			StatusCode: http.StatusInternalServerError,
			ReasonCode: enginev1.ReasonCode_REASON_CODE_SUB_FETCH_FAIL,
		},
		Entries: nil,
	}
	if err := subStore.SaveSubscription(ctx, store.StoredSubscription{ID: "sub-ent3"}, parsed500); err != nil {
		t.Fatalf("SaveSubscription on HTTP 500: %v", err)
	}
	gotAfter500, err := subStore.GetSubscription(ctx, "sub-ent3")
	if err != nil {
		t.Fatalf("GetSubscription after 500: %v", err)
	}
	if gotAfter500.LastHTTPStatus != 500 || gotAfter500.Title != "Gungnir Pro" || gotAfter500.TotalBytes != 1048576 {
		t.Errorf("unexpected state after 500: status=%d title=%q total=%d", gotAfter500.LastHTTPStatus, gotAfter500.Title, gotAfter500.TotalBytes)
	}

	// Verify 200 OK with stub entries STILL performs normal save (does NOT skip entries).
	stubBody := json.RawMessage(`[{"remarks":"Приложение не поддерживается","outbounds":[{"tag":"proxy","protocol":"vless","settings":{"vnext":[{"address":"0.0.0.0","port":1,"users":[{"id":"00000000-0000-0000-0000-000000000000"}]}]}}]}]`)
	parsedStub, err := parser.Parse(ctx, subscription.ParseInput{
		SubscriptionID: "sub-stub-only",
		StatusCode:     http.StatusOK,
		Headers:        http.Header{"Profile-Title": []string{"StubSub"}},
		Body:           stubBody,
	})
	if err != nil {
		t.Fatalf("stub Parse: %v", err)
	}
	if err := subStore.SaveSubscription(ctx, store.StoredSubscription{ID: "sub-stub-only"}, parsedStub); err != nil {
		t.Fatalf("SaveSubscription stub 200: %v", err)
	}
	gotStub, err := subStore.GetSubscription(ctx, "sub-stub-only")
	if err != nil {
		t.Fatalf("GetSubscription stub: %v", err)
	}
	if !gotStub.IsStub || gotStub.Title != "StubSub" {
		t.Errorf("200 OK stub subscription not saved properly: %+v", gotStub)
	}
}

func TestStoredServerToProto_RedactsSensitiveTagsAndPreservesSafeNames(t *testing.T) {
	tests := []struct {
		name              string
		activeOutboundTag string
		balancerTags      []string
		nodes             []subscription.NodeInfo
		wantTag           string
		forbidden         []string
	}{
		{
			name:              "safe_active_outbound_tag_preserved",
			activeOutboundTag: "node-DE.01",
			nodes:             []subscription.NodeInfo{{Tag: "node-DE.01"}},
			wantTag:           "node-DE.01",
		},
		{
			name:              "sensitive_active_outbound_tag_redacted",
			activeOutboundTag: "node-vless://secret-token@proxy.example.invalid:443",
			balancerTags:      []string{"obs-pool"},
			nodes:             []subscription.NodeInfo{{Tag: "node-1"}, {Tag: "node-vless://secret-token@proxy.example.invalid:443"}},
			wantTag:           subscription.FormatIPCNodeTag("node-vless://secret-token@proxy.example.invalid:443"),
			forbidden:         []string{"vless://", "secret-token", "proxy.example.invalid", ":443"},
		},
		{
			name:              "fallback_to_sensitive_node_tag_redacted",
			activeOutboundTag: "",
			nodes:             []subscription.NodeInfo{{Tag: "node-198.51.100.10:443"}},
			wantTag:           subscription.FormatIPCNodeTag("node-198.51.100.10:443"),
			forbidden:         []string{"198.51.100.10", ":443"},
		},
		{
			name:              "fallback_to_safe_balancer_tag_preserved",
			activeOutboundTag: "",
			balancerTags:      []string{"auto-pool"},
			nodes:             []subscription.NodeInfo{{Tag: "node-vless://secret-token@proxy.example.invalid:443"}},
			wantTag:           "auto-pool",
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			srv := store.StoredServer{
				EntryID:           "entry-1",
				SubscriptionID:    "sub-1",
				Remarks:           "Server 1",
				Class:             subscription.ClassPool,
				ActiveOutboundTag: tc.activeOutboundTag,
				BalancerTags:      tc.balancerTags,
				Nodes:             tc.nodes,
			}
			got := srv.ToProto().GetActiveOutboundTag()
			if got != tc.wantTag {
				t.Fatalf("ToProto().ActiveOutboundTag=%q, want %q", got, tc.wantTag)
			}
			// Real internal tag on StoredServer must remain untouched.
			if srv.ActiveOutboundTag != tc.activeOutboundTag {
				t.Fatalf("StoredServer.ActiveOutboundTag mutated to %q, want %q", srv.ActiveOutboundTag, tc.activeOutboundTag)
			}
			for _, bad := range tc.forbidden {
				if strings.Contains(got, bad) {
					t.Fatalf("ToProto().ActiveOutboundTag=%q leaked %q", got, bad)
				}
			}
		})
	}
}
