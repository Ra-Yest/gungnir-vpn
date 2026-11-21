package subscription

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

var hwidPattern = regexp.MustCompile(`^[a-zA-Z0-9=-]{10,64}$`)

func TestHWIDGenerationAndValidation(t *testing.T) {
	for i := 0; i < 64; i++ {
		hwid, err := GenerateHWID()
		if err != nil {
			t.Fatalf("GenerateHWID() error = %v", err)
		}
		if !hwidPattern.MatchString(hwid) {
			t.Fatalf("generated HWID %q does not match spec regex", hwid)
		}
		if !IsValidHWID(hwid) {
			t.Fatalf("IsValidHWID(%q) = false, want true", hwid)
		}
	}

	derived, err := DeriveHWID("win-machine-guid-12345")
	if err != nil {
		t.Fatalf("DeriveHWID() error = %v", err)
	}
	if !hwidPattern.MatchString(derived) {
		t.Fatalf("derived HWID %q does not match spec regex", derived)
	}
	if _, err := DeriveHWID("   "); err == nil {
		t.Fatal("DeriveHWID(empty) = nil, want error")
	}

	cases := []struct {
		hwid string
		want bool
	}{
		{"aB09=-aB09", true},
		{strings.Repeat("x", 10), true},
		{strings.Repeat("Z", 64), true},
		{strings.Repeat("x", 9), false},
		{strings.Repeat("x", 65), false},
		{"abc_def12345", false},
		{"abc+def12345", false},
		{"", false},
	}
	for _, tc := range cases {
		if got := IsValidHWID(tc.hwid); got != tc.want {
			t.Errorf("IsValidHWID(%q) = %v, want %v", tc.hwid, got, tc.want)
		}
	}

	dh := DeviceHeaders{
		HWID:        "aB09=-aB09",
		DeviceOS:    "Windows",
		VerOS:       "11",
		DeviceModel: "Workstation",
	}
	if err := dh.Validate(); err != nil {
		t.Fatalf("DeviceHeaders.Validate() error = %v", err)
	}
	hdrs := dh.HTTPHeaders()
	if hdrs.Get("X-HWID") != dh.HWID || hdrs.Get("X-Device-OS") != "Windows" {
		t.Fatalf("unexpected HTTPHeaders: %+v", hdrs)
	}
}

func TestMaskHWID(t *testing.T) {
	if got := MaskHWID(""); got != "" {
		t.Errorf("MaskHWID(\"\") = %q, want empty", got)
	}
	if got := MaskHWID("abcd"); got != "****" {
		t.Errorf("MaskHWID(\"abcd\") = %q, want \"****\"", got)
	}
	short := MaskHWID("1234567890")
	if short != "12****90" {
		t.Errorf("MaskHWID(10-char) = %q, want \"12****90\"", short)
	}
	long := MaskHWID("abcdefghijklmnop")
	if long != "abcd****mnop" {
		t.Errorf("MaskHWID(16-char) = %q, want \"abcd****mnop\"", long)
	}
}

func TestInspectHTTP404FixtureAndVariants(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", "08-http-404-hwid-limit.json"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	var fixture struct {
		Headers map[string]string `json:"headers"`
	}
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("unmarshal fixture: %v", err)
	}
	headers := make(http.Header)
	for k, v := range fixture.Headers {
		headers.Set(k, v)
	}

	device := DeviceHeaders{
		HWID:        "0123456789abcdef",
		DeviceOS:    "Windows",
		VerOS:       "11",
		DeviceModel: "Desktop",
	}
	res := InspectHTTP404(headers, device)
	if res.ReasonCode != rpc.ReasonHwidLimit {
		t.Fatalf("ReasonCode = %q, want %q", res.ReasonCode, rpc.ReasonHwidLimit)
	}
	if res.State != rpc.ConnectionStateAttention {
		t.Fatalf("State = %q, want %q", res.State, rpc.ConnectionStateAttention)
	}
	if res.HWIDInfo == nil || res.HWIDInfo.HWIDLimit == nil || *res.HWIDInfo.HWIDLimit != 3 {
		t.Fatalf("unexpected HWIDInfo: %+v", res.HWIDInfo)
	}
	if res.HWIDInfo.DeviceModel != "Desktop" || res.HWIDInfo.DeviceOS != "Windows" || res.HWIDInfo.MaskedHWID != "0123****cdef" {
		t.Fatalf("HWIDInfo missing device details: %+v", res.HWIDInfo)
	}
	if res.Metadata.UserInfo == nil || res.Metadata.UserInfo.DaysRemaining == nil || *res.Metadata.UserInfo.DaysRemaining != 30 {
		t.Fatalf("expected DaysRemaining=30 from Date header, got %+v", res.Metadata.UserInfo)
	}

	stubHeaders := make(http.Header)
	stubHeaders.Set("x-hwid-not-supported", "true")
	stubRes := InspectHTTP404(stubHeaders, device)
	if stubRes.ReasonCode != rpc.ReasonSubStub || stubRes.State != rpc.ConnectionStateAttention {
		t.Fatalf("not-supported 404 = (%q, %q), want (SUB_STUB, Attention)", stubRes.ReasonCode, stubRes.State)
	}

	plain404 := InspectHTTP404(make(http.Header), device)
	if plain404.ReasonCode != rpc.ReasonSubFetchFail {
		t.Fatalf("plain 404 ReasonCode = %q, want SUB_FETCH_FAIL", plain404.ReasonCode)
	}
}

func TestParseHappBodyFixtureAndHeaders(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", "05-happ-hash-headers.txt"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	headers := make(http.Header)
	headers.Set("Date", "Sat, 21 Nov 2026 10:00:00 GMT")
	headers.Set("routing", "happ://routing/default")

	meta, rest := ParseHappResponse(headers, "\xef\xbb\xbf"+string(raw))
	if meta.Title != "Gungnir Provider Demo" {
		t.Errorf("Title = %q", meta.Title)
	}
	if meta.UpdateIntervalHours != 12 {
		t.Errorf("UpdateIntervalHours = %d, want 12", meta.UpdateIntervalHours)
	}
	if !meta.RoutingEnabled {
		t.Errorf("RoutingEnabled = false, want true when only routing: happ://... is sent")
	}
	if !meta.SubExpireEnabled || meta.ExpireButtonLink != "https://panel.example.invalid/renew" {
		t.Errorf("unexpected sub-expire fields: %v %q", meta.SubExpireEnabled, meta.ExpireButtonLink)
	}
	if meta.SupportURL != "https://panel.example.invalid/support" || meta.ProfileWebPageURL != "https://panel.example.invalid/cabinet" {
		t.Errorf("unexpected URLs: support=%q cabinet=%q", meta.SupportURL, meta.ProfileWebPageURL)
	}
	if !meta.AlwaysHWIDEnabled || !meta.AutoconnectEnabled || meta.AutoconnectType != rpc.AutoconnectTypeLowestdelay {
		t.Errorf("unexpected HWID/autoconnect fields: %+v", meta)
	}
	if meta.ProviderAppMode != rpc.PerAppProxyModeBypass || len(meta.ProviderAppList) != 2 {
		t.Errorf("unexpected per-app fields: mode=%q list=%v", meta.ProviderAppMode, meta.ProviderAppList)
	}
	if !meta.NoLimitXHTTP {
		t.Errorf("NoLimitXHTTP = false, want true")
	}
	if meta.Announce == "" || meta.AnnounceHash == "" || strings.HasPrefix(meta.Announce, "base64:") {
		t.Errorf("expected decoded Announce, got %q (hash=%q)", meta.Announce, meta.AnnounceHash)
	}
	if meta.UserInfo == nil || meta.UserInfo.DaysRemaining == nil {
		t.Fatalf("expected UserInfo with DaysRemaining from Date header, got %+v", meta.UserInfo)
	}
	if !strings.HasPrefix(strings.TrimSpace(rest), "[") {
		t.Errorf("expected remaining body to start with '[', got %.24q", rest)
	}
}

func TestHappSecurityAndEdgeCases(t *testing.T) {
	// DaysRemaining must be nil without HTTP Date header (never uses local wall clock).
	h := make(http.Header)
	h.Set("Subscription-Userinfo", "upload=0; download=0; total=0; expire=1804809600")
	meta := ParseHappHeaders(h)
	if meta.UserInfo == nil || meta.UserInfo.DaysRemaining != nil {
		t.Fatalf("DaysRemaining = %v, want nil without Date header", meta.UserInfo)
	}

	// Reject non-https and userinfo URLs.
	badURLs := []string{
		"http://panel.example.invalid/renew",
		"javascript:alert(1)",
		"happ://routing/123",
		"https://panel.example.com@evil.example/phish",
		"https://user:pass@panel.example.com/ok",
		"https:///missing-host",
	}
	for _, u := range badURLs {
		if _, err := ValidateHTTPSURL(u); err == nil {
			t.Errorf("ValidateHTTPSURL(%q) = nil, want error", u)
		}
	}

	// routing-enable: false disables routing, while routing: happ://... does not.
	h2 := make(http.Header)
	h2.Set("routing", "happ://routing/custom")
	h2.Set("routing-enable", "false")
	if m2 := ParseHappHeaders(h2); m2.RoutingEnabled {
		t.Errorf("RoutingEnabled = true, want false when routing-enable=false")
	}

	// Announce is truncated to 200 runes.
	longAnnounce := strings.Repeat("Я", 250)
	h3 := make(http.Header)
	h3.Set("Announce", longAnnounce)
	m3 := ParseHappHeaders(h3)
	if got := utf8.RuneCountInString(m3.Announce); got != MaxAnnounceRunes {
		t.Errorf("Announce rune count = %d, want %d", got, MaxAnnounceRunes)
	}
}
