package libxray

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"strings"
	"testing"
)

func TestConvertShareLinksToXrayJson_SkipsUnsupportedSchemes(t *testing.T) {
	a := NewNativeAdapter()

	var lines []string
	for i := 0; i < 35; i++ {
		if i == 13 {
			lines = append(lines, "hysteria2://secret-token-should-not-log@ru-ns.example.invalid:443/?sni=ru-ns.example.invalid#Russia-Game")
		}
		lines = append(lines, fmt.Sprintf(
			"vless://11111111-1111-4111-8111-1111111111%02d@node-%02d.example.invalid:443?encryption=none&type=tcp&security=tls#Node-%02d",
			i, i, i,
		))
	}

	var logBuf bytes.Buffer
	origOut := log.Writer()
	log.SetOutput(&logBuf)
	defer log.SetOutput(origOut)

	xrayJSON, err := a.ConvertShareLinksToXrayJson(strings.Join(lines, "\n"))
	if err != nil {
		t.Fatalf("ConvertShareLinksToXrayJson returned unexpected error: %v", err)
	}

	var doc struct {
		Outbounds []map[string]any `json:"outbounds"`
	}
	if err := json.Unmarshal([]byte(xrayJSON), &doc); err != nil {
		t.Fatalf("unmarshal converted xray json: %v", err)
	}
	if len(doc.Outbounds) != 35 {
		t.Fatalf("outbounds count = %d, want 35", len(doc.Outbounds))
	}
	for i, ob := range doc.Outbounds {
		if proto, _ := ob["protocol"].(string); proto != "vless" {
			t.Errorf("outbound[%d].protocol = %q, want vless", i, proto)
		}
	}

	logged := logBuf.String()
	if !strings.Contains(logged, `unsupported scheme "hysteria2"`) {
		t.Errorf("expected warning log for unsupported scheme, got %q", logged)
	}
	if strings.Contains(logged, "secret-token-should-not-log") {
		t.Errorf("warning log leaked credentials: %q", logged)
	}
}

func TestConvertShareLinksToXrayJson_AllUnsupportedReturnsError(t *testing.T) {
	a := NewNativeAdapter()
	payload := strings.Join([]string{
		"hysteria2://token@example.invalid:443#H2",
		"vmess://eyJhZGQiOiJleGFtcGxlLmludmFsaWQifQ==",
	}, "\n")

	if _, err := a.ConvertShareLinksToXrayJson(payload); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput when no valid vless links exist, got %v", err)
	}
}

func TestConvertShareLinksToXrayJson_MalformedVlessStillErrors(t *testing.T) {
	a := NewNativeAdapter()
	payload := strings.Join([]string{
		"vless://11111111-1111-4111-8111-111111111111@node1.example.invalid:443#OK",
		"vless://bad-link-missing-host",
	}, "\n")

	if _, err := a.ConvertShareLinksToXrayJson(payload); !errors.Is(err, ErrInvalidInput) {
		t.Fatalf("expected ErrInvalidInput for malformed vless link, got %v", err)
	}
}
