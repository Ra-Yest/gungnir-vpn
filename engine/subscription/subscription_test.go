package subscription_test

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
	"github.com/Ra-Yest/gungnir-vpn/engine/subscription"
)

var hwidSpecRegex = regexp.MustCompile(`^[a-zA-Z0-9=-]{10,64}$`)

func TestHWIDValidationAndDerivation(t *testing.T) {
	for _, c := range []string{"a1b2c3d4e5", "WIN-DESKTOP-9988=ABcd1234", strings.Repeat("X", 64)} {
		if !subscription.ValidateHWID(c) {
			t.Fatalf("expected %q to be valid HWID", c)
		}
	}
	for _, c := range []string{"", "short9", strings.Repeat("a", 65), "has_underscore_123", "has+plus/slash=", "has space 1234"} {
		if subscription.ValidateHWID(c) {
			t.Fatalf("expected %q to be invalid HWID", c)
		}
	}
	for i := 0; i < 20; i++ {
		if id := subscription.DeriveHWID(); !hwidSpecRegex.MatchString(id) || !subscription.ValidateHWID(id) {
			t.Fatalf("derived random HWID %q invalid", id)
		}
	}
	d1, d2 := subscription.DeriveHWID("machine-guid-123", "gungnir-salt"), subscription.DeriveHWID("machine-guid-123", "gungnir-salt")
	if d1 != d2 || !hwidSpecRegex.MatchString(d1) {
		t.Fatalf("expected deterministic valid HWID, got %q vs %q", d1, d2)
	}
	h := make(http.Header)
	subscription.DeviceHeaders{HWID: "bad_hwid!", DeviceOS: "Windows", VerOS: "10.0.22631", DeviceModel: "Workstation"}.ApplyTo(h)
	if h.Get("X-HWID") != "" || h.Get("X-Device-OS") != "Windows" {
		t.Fatalf("unexpected headers: %v", h)
	}
	h2 := make(http.Header)
	subscription.DeviceHeaders{HWID: d1}.ApplyTo(h2)
	if h2.Get("X-HWID") != d1 {
		t.Fatalf("expected X-HWID=%q, got %q", d1, h2.Get("X-HWID"))
	}
}

func TestInspectHTTPError404FixtureAndVariants(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", "08-http-404-hwid-limit.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var fixture struct {
		HTTPStatus int               `json:"http_status"`
		Headers    map[string]string `json:"headers"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}
	hdrs := make(http.Header)
	for k, v := range fixture.Headers {
		hdrs.Set(k, v)
	}
	outcome := subscription.InspectHTTPError(fixture.HTTPStatus, hdrs)
	if outcome.ReasonCode != rpc.ReasonHwidLimit || outcome.HWIDInfo == nil ||
		outcome.HWIDInfo.HWIDLimit == nil || *outcome.HWIDInfo.HWIDLimit != 3 || !outcome.HWIDInfo.MaxDevicesReached ||
		outcome.Metadata.ProfileWebPageURL != "https://panel.example.invalid/devices" ||
		outcome.Metadata.UserInfo == nil || outcome.Metadata.UserInfo.DaysRemaining == nil || *outcome.Metadata.UserInfo.DaysRemaining != 30 {
		t.Fatalf("unexpected 404 HWID outcome: %+v", outcome)
	}
	if got := subscription.InspectHTTPError(http.StatusNotFound, http.Header{"X-Hwid-Active": {"true"}, "X-Hwid-Not-Supported": {"true"}}).ReasonCode; got != rpc.ReasonSubStub {
		t.Fatalf("expected %s, got %s", rpc.ReasonSubStub, got)
	}
	if got := subscription.InspectHTTPError(http.StatusNotFound, make(http.Header)).ReasonCode; got != rpc.ReasonSubFetchFail {
		t.Fatalf("expected %s, got %s", rpc.ReasonSubFetchFail, got)
	}
}

func TestParseHappHashHeadersFixture(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", "05-happ-hash-headers.txt"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	meta, remaining := subscription.ParseHappMetadata(http.Header{"Date": {"Tue, 09 Mar 2027 00:00:00 GMT"}}, string(raw))
	if meta.Title != "Gungnir Provider Demo" || meta.UpdateIntervalHours != 12 ||
		meta.UserInfo == nil || meta.UserInfo.DaysRemaining == nil || *meta.UserInfo.DaysRemaining != 3 {
		t.Fatalf("unexpected title/interval/userinfo: %+v", meta)
	}
	if meta.Announce != "Плановые работы всегда в штатном режиме" || meta.AnnounceHash == "" ||
		!meta.SubExpireEnabled || meta.ExpireButtonLink != "https://panel.example.invalid/renew" ||
		meta.SupportURL != "https://panel.example.invalid/support" || meta.ProfileWebPageURL != "https://panel.example.invalid/cabinet" ||
		!meta.AlwaysHWIDEnabled || !meta.AutoconnectEnabled || !meta.NoLimitXHTTP ||
		meta.ProviderAppMode != rpc.PerAppProxyModeBypass || len(meta.ProviderAppList) != 2 ||
		meta.AutoconnectType != rpc.AutoconnectTypeLowestdelay || !strings.HasPrefix(strings.TrimSpace(remaining), "[") {
		t.Fatalf("unexpected happ parse result: %+v", meta)
	}
}

func TestHappRejectsNonHTTPSURLsAndRequiresDateForDaysRemaining(t *testing.T) {
	meta := subscription.ParseHappHeaders(http.Header{
		"Subscription-Userinfo":  {"upload=0; download=0; total=0; expire=1900000000"},
		"Sub-Expire-Button-Link": {"http://insecure.example.com/renew"},
		"Support-Url":            {"javascript:alert(1)"},
		"Profile-Web-Page-Url":   {`file:///C:/Windows/System32/calc.exe`},
	})
	if meta.UserInfo == nil || meta.UserInfo.DaysRemaining != nil || meta.UserInfo.ServerDateUnix != nil ||
		meta.ExpireButtonLink != "" || meta.SupportURL != "" || meta.ProfileWebPageURL != "" {
		t.Fatalf("expected nil DaysRemaining/ServerDateUnix and rejected non-https URLs, got %+v", meta)
	}
	for _, u := range []string{"", "http://example.com", "javascript:alert(1)", "file:///etc/passwd", "cmd://calc", `\\server\share\file`, "/relative"} {
		if _, ok := subscription.ValidateHTTPSURL(u); ok {
			t.Fatalf("expected ValidateHTTPSURL(%q) to fail", u)
		}
	}
}
