package subscription

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/Ra-Yest/gungnir-vpn/engine/libxray"
)

func FuzzParseSubscription(f *testing.F) {
	fixtures := []string{
		"01-pool-balancer.json",
		"02-single-xhttp-finalmask.json",
		"03-single-grpc-dialerproxy.json",
		"04-stub-provider.json",
		"05-happ-hash-headers.txt",
		"06-age-x25519-envelope.json",
		"07-age-mlkem768-envelope.json",
		"08-http-404-hwid-limit.json",
		"real-sub-01-b64.txt",
	}
	for _, name := range fixtures {
		if b, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", name)); err == nil {
			f.Add(http.StatusOK, b, "AGE-SECRET-KEY-1MASKED0000000000000000000000000000000000", "true", "3")
		}
	}

	f.Add(http.StatusOK, []byte(`[{"outbounds":null,"routing":123}]`), "", "", "")
	f.Add(http.StatusOK, []byte("-----BEGIN AGE ENCRYPTED FILE-----\ntruncated"), "", "", "")
	f.Add(http.StatusOK, []byte("#profile-title: Fuzz\n#announce: base64:!!!invalid!!!\n["), "", "", "")
	f.Add(http.StatusNotFound, []byte(`{"error":"not found"}`), "", "true", "5")
	f.Add(http.StatusNotFound, []byte{}, "", "", "")
	f.Add(http.StatusOK, []byte{0xff, 0xfe, 0x00, 0x01, '{'}, "", "", "")

	adapter := libxray.NewFakeAdapter()
	device := DeviceHeaders{
		HWID:        "0123456789abcdef",
		DeviceOS:    "Windows",
		VerOS:       "11",
		DeviceModel: "Fuzzer",
	}

	f.Fuzz(func(t *testing.T, status int, body []byte, ageKey string, hwidActive string, hwidLimit string) {
		if len(body) > 256*1024 {
			return
		}
		if status < 0 || status > 599 {
			status = http.StatusOK
		}
		hdrs := make(http.Header)
		if hwidActive != "" {
			hdrs.Set("x-hwid-active", hwidActive)
		}
		if hwidLimit != "" {
			hdrs.Set("x-hwid-limit", hwidLimit)
		}
		_, _ = ParseSubscription(context.Background(), ParseOptions{
			StatusCode:   status,
			Headers:      hdrs,
			Body:         body,
			AgeSecretKey: ageKey,
			Device:       device,
			Adapter:      adapter,
			NowUnix:      1795255200,
		})
	})
}
