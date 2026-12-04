package subscription_test

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
)

func TestParserIsolatesBrokenJSONEntries(t *testing.T) {
	body := `[
		"not-an-object",
		{"remarks":"Broken no outbounds"},
		{"route":{"rules":[]},"outbounds":[{"type":"vless","server":"198.51.100.1","server_port":443}]},
		{"remarks":"🇩🇪 DE Valid","outbounds":[{"tag":"proxy","protocol":"vless","settings":{"vnext":[{"address":"198.51.100.2","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000001"}]}]}}]}
	]`

	parser := subscription.NewParser(libxray.NewFakeAdapter())
	parsed, err := parser.Parse(context.Background(), subscription.ParseInput{
		SubscriptionID: "sub-json-partial",
		StatusCode:     http.StatusOK,
		Body:           []byte(body),
	})
	if err != nil {
		t.Fatalf("expected valid entry to survive malformed siblings, got err=%v", err)
	}
	if len(parsed.Entries) != 1 {
		t.Fatalf("entries = %d, want 1", len(parsed.Entries))
	}
	if parsed.SkippedEntries != 3 {
		t.Fatalf("SkippedEntries = %d, want 3", parsed.SkippedEntries)
	}
	if parsed.Entries[0].Remarks != "🇩🇪 DE Valid" {
		t.Fatalf("unexpected entry remarks: %q", parsed.Entries[0].Remarks)
	}

	// All broken -> ErrInvalidSubscription.
	allBroken := `["not-an-object", {"remarks":"missing outbounds"}]`
	if _, err := parser.Parse(context.Background(), subscription.ParseInput{
		SubscriptionID: "sub-json-all-broken",
		StatusCode:     http.StatusOK,
		Body:           []byte(allBroken),
	}); !errors.Is(err, subscription.ErrInvalidSubscription) {
		t.Fatalf("expected ErrInvalidSubscription when all entries broken, got %v", err)
	}
}

func TestParserIsolatesBrokenShareLinkLines(t *testing.T) {
	lines := strings.Join([]string{
		"vless://00000000-0000-4000-8000-000000000001@198.51.100.10:443?encryption=none&type=tcp#DE-1",
		"not-a-valid-share-link://broken",
		"vless://00000000-0000-4000-8000-000000000002@198.51.100.11:443?encryption=none&type=tcp#FI-1",
	}, "\n")
	encoded := base64.StdEncoding.EncodeToString([]byte(lines))

	parser := subscription.NewParser(libxray.NewNativeAdapter())
	parsed, err := parser.Parse(context.Background(), subscription.ParseInput{
		SubscriptionID: "sub-links-partial",
		StatusCode:     http.StatusOK,
		Body:           []byte(encoded),
	})
	if err != nil {
		t.Fatalf("expected valid share links to survive broken line, got %v", err)
	}
	if len(parsed.Entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(parsed.Entries))
	}
}

func TestParserDetectsClashYAMLAndSingBoxFormats(t *testing.T) {
	parser := subscription.NewParser(libxray.NewFakeAdapter())

	clashYAML := "mixed-port: 7890\nproxies:\n  - name: DE\n    type: vless\nrules:\n  - MATCH,DIRECT\n"
	_, err := parser.Parse(context.Background(), subscription.ParseInput{
		SubscriptionID: "sub-clash",
		StatusCode:     http.StatusOK,
		Body:           []byte(clashYAML),
	})
	if !errors.Is(err, subscription.ErrInvalidSubscription) || !strings.Contains(strings.ToLower(err.Error()), "clash") {
		t.Fatalf("expected Clash YAML hint in ErrInvalidSubscription, got %v", err)
	}

	singBox := `{"route":{"rules":[]},"outbounds":[{"type":"vless","server":"198.51.100.5","server_port":443}]}`
	_, err = parser.Parse(context.Background(), subscription.ParseInput{
		SubscriptionID: "sub-singbox",
		StatusCode:     http.StatusOK,
		Body:           []byte(singBox),
	})
	if !errors.Is(err, subscription.ErrInvalidSubscription) || !strings.Contains(strings.ToLower(err.Error()), "sing-box") {
		t.Fatalf("expected Sing-box hint in ErrInvalidSubscription, got %v", err)
	}
}
