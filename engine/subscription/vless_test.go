package subscription

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestParseVLESSLink(t *testing.T) {
	const base = "vless://11111111-2222-4333-8444-555555555555@example.com:443?encryption=none&"
	for _, tc := range []struct{ name, params, transport, security string }{
		{"reality", "security=reality&type=tcp&pbk=public&sid=abcd&sni=site.example", "tcp", "reality"},
		{"tls", "security=tls&type=raw&alpn=h2%2Chttp%2F1.1", "tcp", "tls"},
		{"ws", "security=tls&type=ws&path=%2Fws&host=front.example", "ws", "tls"},
		{"grpc", "security=tls&type=grpc&serviceName=tunnel", "grpc", "tls"},
		{"xhttp", "security=none&type=xhttp&path=%2Fx", "xhttp", "none"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e, err := ParseVLESSLink(base+tc.params+"#Remark", "")
			if err != nil {
				t.Fatal(err)
			}
			if e.Class != ClassSingle || e.Remarks != "Remark" || len(e.Nodes) != 1 || e.Nodes[0].Transport != tc.transport || e.Nodes[0].Security != tc.security {
				t.Fatalf("unexpected entry: %+v", e)
			}
			var config map[string]any
			if err := json.Unmarshal(e.RawJSON, &config); err != nil {
				t.Fatal(err)
			}
			if len(config["outbounds"].([]any)) != 1 {
				t.Fatal("missing outbound")
			}
		})
	}
}

func TestParseVLESSLinkInvalid(t *testing.T) {
	for _, link := range []string{"", "http://example.com", "vless://bad@example.com:443", "vless://11111111-2222-4333-8444-555555555555@example.com:0", "vless://11111111-2222-4333-8444-555555555555@example.com:443?security=reality"} {
		_, err := ParseVLESSLink(link, "")
		if err == nil {
			t.Fatalf("accepted invalid link")
		}
		if link != "" && strings.Contains(err.Error(), link) {
			t.Fatal("error exposed link")
		}
	}
}
