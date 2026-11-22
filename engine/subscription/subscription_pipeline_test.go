package subscription

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Ra-Yest/gungnir-vpn/engine/libxray"
	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

func readFixture(t *testing.T, name string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", name))
	if err != nil {
		t.Fatalf("read fixture %s: %v", name, err)
	}
	return b
}

func TestGoldenFixturesAllEight(t *testing.T) {
	ctx := context.Background()
	adapter := libxray.NewFakeAdapter()
	device := DeviceHeaders{
		HWID:        "0123456789abcdef",
		DeviceOS:    "Windows",
		VerOS:       "11",
		DeviceModel: "Workstation",
	}

	t.Run("01-pool-balancer", func(t *testing.T) {
		body := readFixture(t, "01-pool-balancer.json")
		parsed, err := ParseSubscription(ctx, ParseOptions{
			SubscriptionID: "sub-01",
			SourceURL:      "https://panel.example.invalid/sub/01",
			StatusCode:     http.StatusOK,
			Body:           body,
			Adapter:        adapter,
			NowUnix:        1795255200,
		})
		if err != nil {
			t.Fatalf("ParseSubscription error = %v", err)
		}
		if len(parsed.Entries) != 1 {
			t.Fatalf("len(Entries) = %d, want 1", len(parsed.Entries))
		}
		e := parsed.Entries[0]
		if e.Entry.Kind != rpc.ServerEntryKindPool {
			t.Errorf("Kind = %q, want pool", e.Entry.Kind)
		}
		if e.Entry.CountryCode != "FI" || e.Entry.CountryFlag != "🇫🇮" {
			t.Errorf("Country = (%q, %q), want (FI, 🇫🇮)", e.Entry.CountryCode, e.Entry.CountryFlag)
		}
		if e.Entry.Protocol != "vless" || e.Entry.Transport != "tcp" {
			t.Errorf("Protocol/Transport = (%q, %q), want (vless, tcp)", e.Entry.Protocol, e.Entry.Transport)
		}
		if e.Entry.ActiveNodeTag != "wifi-fi-01" {
			t.Errorf("ActiveNodeTag = %q, want wifi-fi-01", e.Entry.ActiveNodeTag)
		}
		if len(e.Entry.NetworkTags) != 2 || e.Entry.NetworkTags[0] != "wifi-fi-01" || e.Entry.NetworkTags[1] != "lte-fi-02" {
			t.Errorf("NetworkTags = %v, want [wifi-fi-01 lte-fi-02]", e.Entry.NetworkTags)
		}
		if len(parsed.RoutingRules) != 2 || len(e.RuleHashes) != 2 {
			t.Errorf("RoutingRules=%d RuleHashes=%d, want 2/2", len(parsed.RoutingRules), len(e.RuleHashes))
		}
		if _, hasBurst := e.RawConfig["burstObservatory"]; !hasBurst {
			t.Errorf("RawConfig missing burstObservatory")
		}
		if _, hasPolicy := e.RawConfig["policy"]; !hasPolicy {
			t.Errorf("RawConfig missing policy")
		}
	})

	t.Run("02-single-xhttp-finalmask", func(t *testing.T) {
		body := readFixture(t, "02-single-xhttp-finalmask.json")
		parsed, err := ParseSubscription(ctx, ParseOptions{
			SubscriptionID: "sub-02",
			StatusCode:     http.StatusOK,
			Body:           body,
			Adapter:        adapter,
		})
		if err != nil {
			t.Fatalf("ParseSubscription error = %v", err)
		}
		if len(parsed.Entries) != 1 {
			t.Fatalf("len(Entries) = %d, want 1", len(parsed.Entries))
		}
		e := parsed.Entries[0]
		if e.Entry.Kind != rpc.ServerEntryKindSingle {
			t.Errorf("Kind = %q, want single", e.Entry.Kind)
		}
		if e.Entry.CountryCode != "DE" || e.Entry.Transport != "xhttp" {
			t.Errorf("CountryCode=%q Transport=%q, want DE/xhttp", e.Entry.CountryCode, e.Entry.Transport)
		}
		ob0 := asMap(asSlice(e.RawConfig["outbounds"])[0])
		stream := asMap(ob0["streamSettings"])
		if asMap(stream["finalmask"]) == nil || asMap(stream["xhttpSettings"]) == nil || asMap(ob0["mux"]) == nil {
			t.Errorf("expected non-destructive preservation of finalmask, xhttpSettings, mux")
		}
	})

	t.Run("03-single-grpc-dialerproxy", func(t *testing.T) {
		body := readFixture(t, "03-single-grpc-dialerproxy.json")
		parsed, err := ParseSubscription(ctx, ParseOptions{
			SubscriptionID: "sub-03",
			StatusCode:     http.StatusOK,
			Body:           body,
			Adapter:        adapter,
		})
		if err != nil {
			t.Fatalf("ParseSubscription error = %v", err)
		}
		if len(parsed.Entries) != 1 {
			t.Fatalf("len(Entries) = %d, want 1", len(parsed.Entries))
		}
		e := parsed.Entries[0]
		if e.Entry.Kind != rpc.ServerEntryKindSingle || e.Entry.CountryCode != "NL" || e.Entry.Transport != "grpc" {
			t.Errorf("unexpected entry metadata: %+v", e.Entry)
		}
		obs := asSlice(e.RawConfig["outbounds"])
		if len(obs) != 2 || asString(asMap(obs[0])["tag"]) != "exit-nl-grpc" || asString(asMap(obs[1])["tag"]) != "relay-se-01" {
			t.Errorf("outbounds order not preserved: %v", obs)
		}
		if len(e.RuleHashes) != 0 {
			t.Errorf("expected 0 rule hashes when routing section is absent, got %d", len(e.RuleHashes))
		}
	})

	t.Run("04-stub-provider", func(t *testing.T) {
		body := readFixture(t, "04-stub-provider.json")
		parsed, err := ParseSubscription(ctx, ParseOptions{
			SubscriptionID: "sub-04",
			StatusCode:     http.StatusOK,
			Body:           body,
			Adapter:        adapter,
		})
		if err != nil {
			t.Fatalf("ParseSubscription error = %v", err)
		}
		if len(parsed.Entries) != 3 {
			t.Fatalf("len(Entries) = %d, want 3", len(parsed.Entries))
		}
		for i, pe := range parsed.Entries {
			if pe.Entry.Kind != rpc.ServerEntryKindStub {
				t.Errorf("entry[%d].Kind = %q, want stub", i, pe.Entry.Kind)
			}
			if pe.Entry.StubReason == "" {
				t.Errorf("entry[%d].StubReason is empty", i)
			}
		}
	})

	t.Run("05-happ-hash-headers", func(t *testing.T) {
		body := readFixture(t, "05-happ-hash-headers.txt")
		headers := make(http.Header)
		headers.Set("Date", "Sat, 21 Nov 2026 10:00:00 GMT")
		parsed, err := ParseSubscription(ctx, ParseOptions{
			SubscriptionID: "sub-05",
			StatusCode:     http.StatusOK,
			Headers:        headers,
			Body:           body,
			Adapter:        adapter,
			NowUnix:        1795255200,
		})
		if err != nil {
			t.Fatalf("ParseSubscription error = %v", err)
		}
		if parsed.Subscription.Title != "Gungnir Provider Demo" {
			t.Errorf("Title = %q", parsed.Subscription.Title)
		}
		if len(parsed.Entries) != 2 {
			t.Fatalf("len(Entries) = %d, want 2", len(parsed.Entries))
		}
		if parsed.Entries[0].Entry.CountryCode != "SE" || parsed.Entries[1].Entry.CountryCode != "PL" {
			t.Errorf("countries = (%q, %q), want (SE, PL)", parsed.Entries[0].Entry.CountryCode, parsed.Entries[1].Entry.CountryCode)
		}
		// Both entries share identical routing.rules -> 2 unique rules, 2 links each.
		if len(parsed.RoutingRules) != 2 {
			t.Errorf("len(RoutingRules) = %d, want 2 deduplicated rules", len(parsed.RoutingRules))
		}
		if parsed.Entries[0].RuleHashes[0] != parsed.Entries[1].RuleHashes[0] ||
			parsed.Entries[0].RuleHashes[1] != parsed.Entries[1].RuleHashes[1] {
			t.Errorf("expected identical rule hashes across entries")
		}
	})

	for _, tc := range []struct {
		name        string
		fixture     string
		wantCountry string
		wantKind    rpc.ServerEntryKind
		wantRules   int
	}{
		{
			name:        "06-age-x25519-envelope",
			fixture:     "06-age-x25519-envelope.json",
			wantCountry: "FI",
			wantKind:    rpc.ServerEntryKindSingle,
			wantRules:   1,
		},
		{
			name:        "07-age-mlkem768-envelope",
			fixture:     "07-age-mlkem768-envelope.json",
			wantCountry: "CH",
			wantKind:    rpc.ServerEntryKindSingle,
			wantRules:   0,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw := readFixture(t, tc.fixture)
			var env struct {
				SecretKey             string          `json:"secret_key"`
				ArmoredCiphertext     string          `json:"armored_ciphertext"`
				ExpectedPlaintextJSON json.RawMessage `json:"expected_plaintext_json"`
			}
			if err := json.Unmarshal(raw, &env); err != nil {
				t.Fatalf("unmarshal age fixture: %v", err)
			}
			adapter.RegisterAgeFixture(env.ArmoredCiphertext, env.SecretKey, string(env.ExpectedPlaintextJSON))

			parsed, err := ParseSubscription(ctx, ParseOptions{
				SubscriptionID: "sub-" + tc.name,
				StatusCode:     http.StatusOK,
				Body:           []byte(env.ArmoredCiphertext),
				AgeSecretKey:   env.SecretKey,
				Adapter:        adapter,
			})
			if err != nil {
				t.Fatalf("ParseSubscription error = %v", err)
			}
			if !parsed.IsAgeEncrypted {
				t.Errorf("IsAgeEncrypted = false, want true")
			}
			if len(parsed.Entries) != 1 {
				t.Fatalf("len(Entries) = %d, want 1", len(parsed.Entries))
			}
			if parsed.Entries[0].Entry.CountryCode != tc.wantCountry || parsed.Entries[0].Entry.Kind != tc.wantKind {
				t.Errorf("unexpected entry: %+v", parsed.Entries[0].Entry)
			}
			if len(parsed.RoutingRules) != tc.wantRules {
				t.Errorf("len(RoutingRules) = %d, want %d", len(parsed.RoutingRules), tc.wantRules)
			}

			// Wrong or missing Age key must return an error.
			if _, err := ParseSubscription(ctx, ParseOptions{
				StatusCode: http.StatusOK,
				Body:       []byte(env.ArmoredCiphertext),
				Adapter:    adapter,
			}); err == nil {
				t.Errorf("expected error when AgeSecretKey is empty")
			}
		})
	}

	t.Run("08-http-404-hwid-limit", func(t *testing.T) {
		raw := readFixture(t, "08-http-404-hwid-limit.json")
		var fix struct {
			HTTPStatus int               `json:"http_status"`
			Headers    map[string]string `json:"headers"`
			Body       string            `json:"body"`
		}
		if err := json.Unmarshal(raw, &fix); err != nil {
			t.Fatalf("unmarshal 404 fixture: %v", err)
		}
		hdrs := make(http.Header)
		for k, v := range fix.Headers {
			hdrs.Set(k, v)
		}
		_, err := ParseSubscription(ctx, ParseOptions{
			StatusCode: fix.HTTPStatus,
			Headers:    hdrs,
			Body:       []byte(fix.Body),
			Device:     device,
			Adapter:    adapter,
		})
		var h404 *HTTP404Error
		if !errors.As(err, &h404) {
			t.Fatalf("expected *HTTP404Error, got %v", err)
		}
		if h404.Inspection.ReasonCode != rpc.ReasonHwidLimit || h404.Inspection.State != rpc.ConnectionStateAttention {
			t.Errorf("unexpected 404 inspection: %+v", h404.Inspection)
		}
		if h404.Inspection.HWIDInfo == nil || h404.Inspection.HWIDInfo.HWIDLimit == nil || *h404.Inspection.HWIDInfo.HWIDLimit != 3 {
			t.Errorf("unexpected HWIDInfo: %+v", h404.Inspection.HWIDInfo)
		}
	})
}

func TestBase64ShareLinksFallbackAndEnvelopeGuards(t *testing.T) {
	ctx := context.Background()
	adapter := libxray.NewFakeAdapter()

	rawB64 := readFixture(t, "real-sub-01-b64.txt")
	parsed, err := ParseSubscription(ctx, ParseOptions{
		SubscriptionID: "sub-b64",
		SourceURL:      "https://panel.example.invalid/sub/demo",
		StatusCode:     http.StatusOK,
		Body:           rawB64,
		Adapter:        adapter,
	})
	if err != nil {
		t.Fatalf("ParseSubscription(real-sub-01-b64.txt) error = %v", err)
	}
	if len(parsed.Entries) < 10 {
		t.Fatalf("expected multiple parsed entries from base64 share links, got %d", len(parsed.Entries))
	}
	for _, pe := range parsed.Entries {
		if pe.Entry.Kind != rpc.ServerEntryKindSingle {
			t.Errorf("entry %q Kind = %q, want single", pe.Entry.Remarks, pe.Entry.Kind)
		}
		if pe.Entry.Protocol != "vless" {
			t.Errorf("entry %q Protocol = %q, want vless", pe.Entry.Remarks, pe.Entry.Protocol)
		}
	}

	// Title truncation to schema maxLength (25 runes).
	h := make(http.Header)
	h.Set("Profile-Title", strings.Repeat("А", 40))
	p2, err := ParseSubscription(ctx, ParseOptions{
		StatusCode: http.StatusOK,
		Headers:    h,
		Body:       readFixture(t, "03-single-grpc-dialerproxy.json"),
		Adapter:    adapter,
	})
	if err != nil {
		t.Fatalf("ParseSubscription(long title) error = %v", err)
	}
	if len([]rune(p2.Subscription.Title)) != MaxTitleRunes {
		t.Errorf("Title rune len = %d, want %d", len([]rune(p2.Subscription.Title)), MaxTitleRunes)
	}

	// Oversized payload > 16 MiB must be rejected before decoding.
	oversized := make([]byte, MaxSubscriptionBytes+1)
	if _, err := ParseSubscription(ctx, ParseOptions{
		StatusCode: http.StatusOK,
		Body:       oversized,
		Adapter:    adapter,
	}); !errors.Is(err, ErrSubscriptionTooLarge) {
		t.Fatalf("oversized error = %v, want ErrSubscriptionTooLarge", err)
	}
}
