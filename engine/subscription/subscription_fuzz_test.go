package subscription_test

import (
	"context"
	"net/http"
	"testing"

	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
)

func FuzzParseSubscription(f *testing.F) {
	f.Add(http.StatusOK, "", "", "", "", []byte(`[{"remarks":"DE","outbounds":[{"tag":"proxy","protocol":"vless","settings":{"vnext":[{"address":"198.51.100.1","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000001"}]}]}}]}]`))
	f.Add(http.StatusOK, "Wed, 25 Nov 2026 12:00:00 GMT", "upload=1; download=2; total=100; expire=1795647600", "", "", []byte("dmxlc3M6Ly8="))
	f.Add(http.StatusNotFound, "Wed, 25 Nov 2026 12:00:00 GMT", "", "true", "true", []byte(`{"message":"Max devices reached"}`))
	f.Add(http.StatusNotFound, "", "", "", "", []byte("Not Found"))
	f.Add(http.StatusOK, "", "", "", "", []byte("[{truncated"))

	parser := subscription.NewParser(libxray.NewNativeAdapter())
	f.Fuzz(func(t *testing.T, status int, dateHdr, userinfoHdr, hwidActive, hwidMax string, body []byte) {
		hdrs := make(http.Header)
		if dateHdr != "" {
			hdrs.Set("Date", dateHdr)
		}
		if userinfoHdr != "" {
			hdrs.Set("Subscription-Userinfo", userinfoHdr)
		}
		if hwidActive != "" {
			hdrs.Set("x-hwid-active", hwidActive)
		}
		if hwidMax != "" {
			hdrs.Set("x-hwid-max-devices-reached", hwidMax)
		}
		_, _ = parser.Parse(context.Background(), subscription.ParseInput{
			SubscriptionID: "fuzz-sub",
			StatusCode:     status,
			Headers:        hdrs,
			Body:           body,
		})
	})
}
