package subscription_test

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
)

func TestParserParse_MixedVlessAndHysteria2Subscription(t *testing.T) {
	var lines []string
	for i := 0; i < 35; i++ {
		if i == 13 {
			lines = append(lines, "hysteria2://00000000-0000-4000-8000-000000000099@ru-ns.example.invalid:443/?sni=ru-ns.example.invalid#%F0%9F%87%B7%F0%9F%87%BARussia%20%7C%20Game")
		}
		lines = append(lines, fmt.Sprintf(
			"vless://00000000-0000-4000-8000-0000000000%02d@node-%02d.example.invalid:443?encryption=none&type=tcp&security=tls#DE-%02d",
			i, i, i,
		))
	}
	encoded := base64.StdEncoding.EncodeToString([]byte(strings.Join(lines, "\n")))

	parser := subscription.NewParser(libxray.NewNativeAdapter())
	parsed, err := parser.Parse(context.Background(), subscription.ParseInput{
		SubscriptionID: "sub-mixed-01",
		StatusCode:     http.StatusOK,
		Headers:        http.Header{"Date": []string{"Thu, 03 Dec 2026 17:15:17 GMT"}},
		Body:           []byte(encoded),
	})
	if err != nil {
		t.Fatalf("Parser.Parse returned unexpected error for mixed vless+hysteria2: %v", err)
	}
	if parsed.HasOnlyStubs {
		t.Fatalf("expected HasOnlyStubs = false, got true")
	}
	if len(parsed.Entries) != 35 {
		t.Fatalf("parsed entries = %d, want 35", len(parsed.Entries))
	}
	for i, e := range parsed.Entries {
		if len(e.Nodes) != 1 || e.Nodes[0].Protocol != "vless" {
			t.Errorf("entry[%d] unexpected nodes: %+v", i, e.Nodes)
		}
	}
}

func TestParserParse_OnlyUnsupportedSchemesRejected(t *testing.T) {
	lines := []string{
		"hysteria2://00000000-0000-4000-8000-000000000099@ru-ns.example.invalid:443/?sni=ru-ns.example.invalid#H2",
		"vmess://eyJhZGQiOiJleGFtcGxlLmludmFsaWQifQ==",
	}
	encoded := base64.StdEncoding.EncodeToString([]byte(strings.Join(lines, "\n")))

	parser := subscription.NewParser(libxray.NewNativeAdapter())
	_, err := parser.Parse(context.Background(), subscription.ParseInput{
		SubscriptionID: "sub-only-unsupported",
		StatusCode:     http.StatusOK,
		Body:           []byte(encoded),
	})
	if !errors.Is(err, subscription.ErrInvalidSubscription) {
		t.Fatalf("expected ErrInvalidSubscription when all schemes unsupported, got %v", err)
	}
}
