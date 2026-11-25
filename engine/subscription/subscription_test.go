package subscription_test

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
)

func repoRoot(t *testing.T) string {
	t.Helper()
	wd, err := os.Getwd()
	if err != nil {
		t.Fatalf("getwd: %v", err)
	}
	return filepath.Clean(filepath.Join(wd, "..", ".."))
}

type subRealExpectedFixture struct {
	RealFixtureExpectations struct {
		TotalEntries              int            `json:"total_entries"`
		ClassificationCounts      map[string]int `json:"classification_counts"`
		ProtocolCounts            map[string]int `json:"protocol_counts"`
		TransportCounts           map[string]int `json:"transport_counts"`
		SecurityCounts            map[string]int `json:"security_counts"`
		FinalmaskTCPFragmentCount int            `json:"finalmask_tcp_fragment_count"`
		NetworkHintCounts         map[string]int `json:"network_hint_counts"`
		RepresentativeEntries     []struct {
			LineNumber               int      `json:"line_number"`
			Classification           string   `json:"classification"`
			RemarksTrimmed           string   `json:"remarks_trimmed"`
			CountryCode              string   `json:"country_code"`
			NetworkTags              []string `json:"network_tags"`
			MustHaveDistinctFromLine int      `json:"must_have_distinct_entry_id_from_line"`
			Node                     struct {
				Protocol              string   `json:"protocol"`
				Address               string   `json:"address"`
				Port                  int      `json:"port"`
				Transport             string   `json:"transport"`
				Security              string   `json:"security"`
				SNI                   string   `json:"sni"`
				Flow                  string   `json:"flow"`
				Fingerprint           string   `json:"fingerprint"`
				ALPN                  []string `json:"alpn"`
				WSPath                string   `json:"ws_path"`
				XHTTPPath             string   `json:"xhttp_path"`
				XHTTPMode             string   `json:"xhttp_mode"`
				GRPCServiceName       string   `json:"grpc_service_name"`
				HasFinalmaskFragment  bool     `json:"has_finalmask_fragment"`
			} `json:"node"`
		} `json:"representative_entries"`
	} `json:"real_fixture_expectations"`
	JSONArrayClassificationCases []struct {
		Name                   string          `json:"name"`
		Input                  json.RawMessage `json:"input"`
		ExpectedClassification string          `json:"expected_classification"`
		ExpectedCountryCode    string          `json:"expected_country_code"`
		ExpectedNodeTags       []string        `json:"expected_node_tags"`
	} `json:"json_array_classification_cases"`
}

type subHwid404Fixture struct {
	HwidValidationCases []struct {
		Value string `json:"value"`
		Valid bool   `json:"valid"`
		Note  string `json:"note"`
	} `json:"hwid_validation_cases"`
	HTTPCases []struct {
		Name       string            `json:"name"`
		HTTPStatus int               `json:"http_status"`
		Headers    map[string]string `json:"headers"`
		Body       string            `json:"body"`
		Expected   struct {
			TargetFSMState        string `json:"target_fsm_state"`
			ReasonCode            string `json:"reason_code"`
			MustNotBeReason       string `json:"must_not_be_reason"`
			HwidActive            bool   `json:"hwid_active"`
			HwidLimit             uint32 `json:"hwid_limit"`
			HwidMaxDevicesReached bool   `json:"hwid_max_devices_reached"`
			HwidNotSupported      bool   `json:"hwid_not_supported"`
		} `json:"expected"`
	} `json:"http_cases"`
}

type subExpiryFixture struct {
	ExpiryValueContract struct {
		Cases []struct {
			Name                 string `json:"name"`
			HTTPDate             string `json:"http_date"`
			ServerNowUnix        int64  `json:"server_now_unix"`
			LocalDeviceClockUnix int64  `json:"local_device_clock_unix"`
			SubscriptionUserinfo string `json:"subscription_userinfo"`
			SubExpireHeader      string `json:"sub_expire_header"`
			SubExpireButtonLink  string `json:"sub_expire_button_link"`
			Expected             struct {
				IsExpired            bool   `json:"is_expired"`
				RemainingSeconds     int64  `json:"remaining_seconds"`
				DaysRemaining        int32  `json:"days_remaining"`
				HoursRemaining       int32  `json:"hours_remaining"`
				IsUnlimited          bool   `json:"is_unlimited"`
				IsQuotaExceeded      bool   `json:"is_quota_exceeded"`
				UsagePercent         uint32 `json:"usage_percent"`
				ShowRenewButton      bool   `json:"show_renew_button"`
				TargetReason         string `json:"target_reason"`
				MustNotTriggerReason string `json:"must_not_trigger_reason"`
			} `json:"expected"`
		} `json:"cases"`
	} `json:"expiry_value_contract"`
}

func TestParseRealSubFixtureAndReorderingIdempotency(t *testing.T) {
	root := repoRoot(t)
	rawB64, err := os.ReadFile(filepath.Join(root, "testdata", "fixtures", "real-sub-01-b64.txt"))
	if err != nil {
		t.Fatalf("read real-sub-01-b64.txt: %v", err)
	}
	expectedBytes, err := os.ReadFile(filepath.Join(root, ".contracts", "fixtures", "sub_real_expected.json"))
	if err != nil {
		t.Fatalf("read sub_real_expected.json: %v", err)
	}
	var expected subRealExpectedFixture
	if err := json.Unmarshal(expectedBytes, &expected); err != nil {
		t.Fatalf("unmarshal sub_real_expected.json: %v", err)
	}

	parser := subscription.NewParser(libxray.NewNativeAdapter())
	parsed, err := parser.Parse(context.Background(), subscription.ParseInput{
		SubscriptionID: "sub-real-01",
		StatusCode:     http.StatusOK,
		Headers:        http.Header{"Date": []string{"Wed, 25 Nov 2026 12:00:00 GMT"}},
		Body:           rawB64,
	})
	if err != nil {
		t.Fatalf("Parse real fixture: %v", err)
	}

	exp := expected.RealFixtureExpectations
	if len(parsed.Entries) != exp.TotalEntries {
		t.Fatalf("total entries = %d, want %d", len(parsed.Entries), exp.TotalEntries)
	}

	classCounts := map[string]int{}
	protoCounts := map[string]int{}
	transportCounts := map[string]int{}
	securityCounts := map[string]int{}
	finalmaskCount := 0
	netHintCounts := map[string]int{}

	for _, e := range parsed.Entries {
		classCounts[string(e.Class)]++
		if len(e.Nodes) == 0 {
			t.Fatalf("entry %s (%q) has 0 nodes", e.EntryID, e.Remarks)
		}
		n := e.Nodes[0]
		protoCounts[n.Protocol]++
		transportCounts[n.Transport]++
		securityCounts[n.Security]++
		if n.HasFinalmaskFragment {
			finalmaskCount++
		}
		hasWiFi, hasLTE := false, false
		for _, tag := range e.NetworkTags {
			if tag == "wifi" {
				hasWiFi = true
			}
			if tag == "lte" {
				hasLTE = true
			}
		}
		switch {
		case hasWiFi && hasLTE:
			netHintCounts["wifi_and_lte"]++
		case hasWiFi:
			netHintCounts["wifi_only"]++
		case hasLTE:
			netHintCounts["lte_only"]++
		default:
			netHintCounts["unspecified"]++
		}
	}

	for k, want := range exp.ClassificationCounts {
		if classCounts[k] != want {
			t.Errorf("classification %q = %d, want %d", k, classCounts[k], want)
		}
	}
	for k, want := range exp.ProtocolCounts {
		if protoCounts[k] != want {
			t.Errorf("protocol %q = %d, want %d", k, protoCounts[k], want)
		}
	}
	for k, want := range exp.TransportCounts {
		if transportCounts[k] != want {
			t.Errorf("transport %q = %d, want %d", k, transportCounts[k], want)
		}
	}
	for k, want := range exp.SecurityCounts {
		if securityCounts[k] != want {
			t.Errorf("security %q = %d, want %d", k, securityCounts[k], want)
		}
	}
	if finalmaskCount != exp.FinalmaskTCPFragmentCount {
		t.Errorf("finalmaskCount = %d, want %d", finalmaskCount, exp.FinalmaskTCPFragmentCount)
	}
	for k, want := range exp.NetworkHintCounts {
		if netHintCounts[k] != want {
			t.Errorf("network hint %q = %d, want %d", k, netHintCounts[k], want)
		}
	}

	for _, rep := range exp.RepresentativeEntries {
		entry := parsed.Entries[rep.LineNumber-1]
		if string(entry.Class) != rep.Classification {
			t.Errorf("line %d class = %q, want %q", rep.LineNumber, entry.Class, rep.Classification)
		}
		if entry.Remarks != rep.RemarksTrimmed {
			t.Errorf("line %d remarks = %q, want %q", rep.LineNumber, entry.Remarks, rep.RemarksTrimmed)
		}
		if entry.CountryCode != rep.CountryCode {
			t.Errorf("line %d country_code = %q, want %q", rep.LineNumber, entry.CountryCode, rep.CountryCode)
		}
		if len(entry.NetworkTags) != len(rep.NetworkTags) {
			t.Errorf("line %d network_tags = %v, want %v", rep.LineNumber, entry.NetworkTags, rep.NetworkTags)
		}
		n := entry.Nodes[0]
		if n.Protocol != rep.Node.Protocol || n.Address != rep.Node.Address || n.Port != rep.Node.Port ||
			n.Transport != rep.Node.Transport || n.Security != rep.Node.Security || n.SNI != rep.Node.SNI {
			t.Errorf("line %d node mismatch: got %+v, want %+v", rep.LineNumber, n, rep.Node)
		}
		if rep.Node.Flow != "" && n.Flow != rep.Node.Flow {
			t.Errorf("line %d flow = %q, want %q", rep.LineNumber, n.Flow, rep.Node.Flow)
		}
		if rep.Node.Fingerprint != "" && n.Fingerprint != rep.Node.Fingerprint {
			t.Errorf("line %d fp = %q, want %q", rep.LineNumber, n.Fingerprint, rep.Node.Fingerprint)
		}
		if rep.Node.WSPath != "" && n.WSPath != rep.Node.WSPath {
			t.Errorf("line %d ws_path = %q, want %q", rep.LineNumber, n.WSPath, rep.Node.WSPath)
		}
		if rep.Node.XHTTPPath != "" && (n.XHTTPPath != rep.Node.XHTTPPath || n.XHTTPMode != rep.Node.XHTTPMode) {
			t.Errorf("line %d xhttp = (%q, %q), want (%q, %q)", rep.LineNumber, n.XHTTPPath, n.XHTTPMode, rep.Node.XHTTPPath, rep.Node.XHTTPMode)
		}
		if rep.Node.GRPCServiceName != "" && n.GRPCServiceName != rep.Node.GRPCServiceName {
			t.Errorf("line %d grpc_service_name = %q, want %q", rep.LineNumber, n.GRPCServiceName, rep.Node.GRPCServiceName)
		}
		if len(rep.Node.ALPN) > 0 && strings.Join(n.ALPN, ",") != strings.Join(rep.Node.ALPN, ",") {
			t.Errorf("line %d alpn = %v, want %v", rep.LineNumber, n.ALPN, rep.Node.ALPN)
		}
		if n.HasFinalmaskFragment != rep.Node.HasFinalmaskFragment {
			t.Errorf("line %d has_finalmask_fragment = %v, want %v", rep.LineNumber, n.HasFinalmaskFragment, rep.Node.HasFinalmaskFragment)
		}
		if rep.MustHaveDistinctFromLine > 0 {
			other := parsed.Entries[rep.MustHaveDistinctFromLine-1]
			if entry.EntryID == other.EntryID {
				t.Errorf("line %d and line %d share identical entry_id %q", rep.LineNumber, rep.MustHaveDistinctFromLine, entry.EntryID)
			}
		}
	}

	// Repeat-call & reordering stability: reverse the share link lines and re-parse.
	decodedBytes, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(rawB64)))
	if err != nil {
		t.Fatalf("decode raw b64: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(string(decodedBytes)), "\n")
	reversed := make([]string, len(lines))
	for i := range lines {
		reversed[i] = lines[len(lines)-1-i]
	}
	reorderedParsed, err := parser.Parse(context.Background(), subscription.ParseInput{
		SubscriptionID: "sub-real-01",
		StatusCode:     http.StatusOK,
		Body:           []byte(base64.StdEncoding.EncodeToString([]byte(strings.Join(reversed, "\n")))),
	})
	if err != nil {
		t.Fatalf("Parse reordered: %v", err)
	}
	for i := range parsed.Entries {
		orig := parsed.Entries[i]
		reord := reorderedParsed.Entries[len(lines)-1-i]
		if orig.EntryID != reord.EntryID {
			t.Fatalf("entryId changed under reordering at line %d: %q != %q", i+1, orig.EntryID, reord.EntryID)
		}
	}
}

func TestJSONArrayClassificationAndRuleDeduplication(t *testing.T) {
	root := repoRoot(t)
	expectedBytes, err := os.ReadFile(filepath.Join(root, ".contracts", "fixtures", "sub_real_expected.json"))
	if err != nil {
		t.Fatalf("read sub_real_expected.json: %v", err)
	}
	var expected subRealExpectedFixture
	if err := json.Unmarshal(expectedBytes, &expected); err != nil {
		t.Fatalf("unmarshal sub_real_expected.json: %v", err)
	}

	parser := subscription.NewParser(libxray.NewNativeAdapter())
	for _, tc := range expected.JSONArrayClassificationCases {
		t.Run(tc.Name, func(t *testing.T) {
			arr := "[" + string(tc.Input) + "]"
			parsed, err := parser.Parse(context.Background(), subscription.ParseInput{
				SubscriptionID: "sub-json",
				StatusCode:     http.StatusOK,
				Body:           []byte(arr),
			})
			if err != nil {
				t.Fatalf("Parse %s: %v", tc.Name, err)
			}
			if len(parsed.Entries) != 1 {
				t.Fatalf("expected 1 entry, got %d", len(parsed.Entries))
			}
			got := parsed.Entries[0]
			if string(got.Class) != tc.ExpectedClassification {
				t.Errorf("class = %q, want %q", got.Class, tc.ExpectedClassification)
			}
			if tc.ExpectedCountryCode != "" && got.CountryCode != tc.ExpectedCountryCode {
				t.Errorf("country_code = %q, want %q", got.CountryCode, tc.ExpectedCountryCode)
			}
			if len(tc.ExpectedNodeTags) > 0 {
				if len(got.Nodes) != len(tc.ExpectedNodeTags) {
					t.Fatalf("node count = %d, want %d", len(got.Nodes), len(tc.ExpectedNodeTags))
				}
				for i, wantTag := range tc.ExpectedNodeTags {
					if got.Nodes[i].Tag != wantTag {
						t.Errorf("node[%d].Tag = %q, want %q", i, got.Nodes[i].Tag, wantTag)
					}
				}
			}
		})
	}

	// Verify routing rules deduplication by SHA-256 hash across multiple configs.
	sharedRules := `[{"type":"field","domain":["geosite:ru"],"outboundTag":"direct"},{"type":"field","ip":["geoip:private"],"outboundTag":"direct"}]`
	payload := `[
		{"remarks":"🇩🇪 DE-1","routing":{"rules":` + sharedRules + `},"outbounds":[{"tag":"proxy","protocol":"vless","settings":{"vnext":[{"address":"198.51.100.1","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000001"}]}]}}]},
		{"remarks":"🇫🇮 FI-1","routing":{"rules":` + sharedRules + `},"outbounds":[{"tag":"proxy","protocol":"vless","settings":{"vnext":[{"address":"198.51.100.2","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000001"}]}]}}]}
	]`
	parsed, err := parser.Parse(context.Background(), subscription.ParseInput{
		SubscriptionID: "sub-dedup",
		StatusCode:     http.StatusOK,
		Body:           []byte(payload),
	})
	if err != nil {
		t.Fatalf("Parse dedup: %v", err)
	}
	if len(parsed.Entries) != 2 {
		t.Fatalf("expected 2 entries, got %d", len(parsed.Entries))
	}
	if len(parsed.DeduplicatedRules) != 1 {
		t.Fatalf("expected 1 deduplicated routing rule set, got %d", len(parsed.DeduplicatedRules))
	}
	if parsed.Entries[0].RoutingRuleHash == "" || parsed.Entries[0].RoutingRuleHash != parsed.Entries[1].RoutingRuleHash {
		t.Fatalf("expected matching non-empty RoutingRuleHash, got %q and %q", parsed.Entries[0].RoutingRuleHash, parsed.Entries[1].RoutingRuleHash)
	}
}

func TestHWIDValidationAndHTTP404Cases(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, ".contracts", "fixtures", "sub_hwid_404.json"))
	if err != nil {
		t.Fatalf("read sub_hwid_404.json: %v", err)
	}
	var fixture subHwid404Fixture
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("unmarshal sub_hwid_404.json: %v", err)
	}

	for _, c := range fixture.HwidValidationCases {
		if got := subscription.ValidateHWID(c.Value); got != c.Valid {
			t.Errorf("ValidateHWID(%q) [%s] = %v, want %v", c.Value, c.Note, got, c.Valid)
		}
	}

	gen, err := subscription.GenerateHWID()
	if err != nil || !subscription.ValidateHWID(gen) {
		t.Fatalf("GenerateHWID() = %q, err=%v (must pass ValidateHWID)", gen, err)
	}

	if _, err := subscription.BuildHWIDHeaders("invalid_underscore", "Windows", "11", "PC"); err == nil {
		t.Fatal("BuildHWIDHeaders must reject invalid HWID")
	}

	parser := subscription.NewParser(libxray.NewNativeAdapter())
	for _, tc := range fixture.HTTPCases {
		t.Run(tc.Name, func(t *testing.T) {
			hdrs := make(http.Header)
			for k, v := range tc.Headers {
				hdrs.Set(k, v)
			}
			parsed, err := parser.Parse(context.Background(), subscription.ParseInput{
				SubscriptionID: "sub-hwid",
				StatusCode:     tc.HTTPStatus,
				Headers:        hdrs,
				Body:           []byte(tc.Body),
			})
			if tc.Expected.TargetFSMState == "Attention" && err != nil {
				t.Fatalf("expected non-error Attention assessment for %s, got err=%v", tc.Name, err)
			}
			if tc.Name == "plain_http_404_without_hwid_headers" && err == nil {
				t.Fatalf("expected error on plain HTTP 404 without x-hwid-* headers")
			}

			gotReason := strings.TrimPrefix(parsed.HTTPAssessment.ReasonCode.String(), "REASON_CODE_")
			if gotReason != tc.Expected.ReasonCode {
				t.Errorf("reason = %q, want %q", gotReason, tc.Expected.ReasonCode)
			}
			if tc.Expected.MustNotBeReason != "" && gotReason == tc.Expected.MustNotBeReason {
				t.Errorf("reason MUST NOT be %q", tc.Expected.MustNotBeReason)
			}
			if tc.Expected.TargetFSMState == "Attention" {
				if parsed.HTTPAssessment.TargetState != enginev1.ConnectionState_CONNECTION_STATE_ATTENTION {
					t.Errorf("target_state = %v, want ATTENTION", parsed.HTTPAssessment.TargetState)
				}
			}
			if parsed.HTTPAssessment.HwidActive != tc.Expected.HwidActive {
				t.Errorf("hwid_active = %v, want %v", parsed.HTTPAssessment.HwidActive, tc.Expected.HwidActive)
			}
			if parsed.HTTPAssessment.HwidLimit != tc.Expected.HwidLimit {
				t.Errorf("hwid_limit = %d, want %d", parsed.HTTPAssessment.HwidLimit, tc.Expected.HwidLimit)
			}
			if parsed.HTTPAssessment.HwidMaxDevicesReached != tc.Expected.HwidMaxDevicesReached {
				t.Errorf("hwid_max_devices_reached = %v, want %v", parsed.HTTPAssessment.HwidMaxDevicesReached, tc.Expected.HwidMaxDevicesReached)
			}
			if parsed.HTTPAssessment.HwidNotSupported != tc.Expected.HwidNotSupported {
				t.Errorf("hwid_not_supported = %v, want %v", parsed.HTTPAssessment.HwidNotSupported, tc.Expected.HwidNotSupported)
			}
		})
	}
}

func TestExpiryContractCasesIgnoreSkewedLocalClock(t *testing.T) {
	root := repoRoot(t)
	raw, err := os.ReadFile(filepath.Join(root, ".contracts", "fixtures", "sub_expiry_and_persistence.json"))
	if err != nil {
		t.Fatalf("read sub_expiry_and_persistence.json: %v", err)
	}
	var fixture subExpiryFixture
	if err := json.Unmarshal(raw, &fixture); err != nil {
		t.Fatalf("unmarshal sub_expiry_and_persistence.json: %v", err)
	}

	for _, tc := range fixture.ExpiryValueContract.Cases {
		t.Run(tc.Name, func(t *testing.T) {
			serverNow, err := subscription.ParseHTTPDate(tc.HTTPDate)
			if err != nil {
				t.Fatalf("ParseHTTPDate(%q): %v", tc.HTTPDate, err)
			}
			if serverNow != tc.ServerNowUnix {
				t.Fatalf("ParseHTTPDate = %d, want %d", serverNow, tc.ServerNowUnix)
			}
			ui, err := subscription.ParseUserinfo(tc.SubscriptionUserinfo)
			if err != nil {
				t.Fatalf("ParseUserinfo: %v", err)
			}
			subExpire := tc.SubExpireHeader == "1" || strings.EqualFold(tc.SubExpireHeader, "true")
			got := subscription.ComputeExpiry(ui, serverNow, subExpire, tc.SubExpireButtonLink)

			if got.IsExpired != tc.Expected.IsExpired {
				t.Errorf("is_expired = %v, want %v", got.IsExpired, tc.Expected.IsExpired)
			}
			if tc.Expected.RemainingSeconds > 0 && got.RemainingSeconds != tc.Expected.RemainingSeconds {
				t.Errorf("remaining_seconds = %d, want %d", got.RemainingSeconds, tc.Expected.RemainingSeconds)
			}
			if got.DaysRemaining != tc.Expected.DaysRemaining {
				t.Errorf("days_remaining = %d, want %d", got.DaysRemaining, tc.Expected.DaysRemaining)
			}
			if tc.Expected.HoursRemaining > 0 && got.HoursRemaining != tc.Expected.HoursRemaining {
				t.Errorf("hours_remaining = %d, want %d", got.HoursRemaining, tc.Expected.HoursRemaining)
			}
			if got.IsUnlimited != tc.Expected.IsUnlimited {
				t.Errorf("is_unlimited = %v, want %v", got.IsUnlimited, tc.Expected.IsUnlimited)
			}
			if got.IsQuotaExceeded != tc.Expected.IsQuotaExceeded {
				t.Errorf("is_quota_exceeded = %v, want %v", got.IsQuotaExceeded, tc.Expected.IsQuotaExceeded)
			}
			if tc.Expected.UsagePercent > 0 && got.UsagePercent != tc.Expected.UsagePercent {
				t.Errorf("usage_percent = %d, want %d", got.UsagePercent, tc.Expected.UsagePercent)
			}
			if got.ShowRenewButton != tc.Expected.ShowRenewButton {
				t.Errorf("show_renew_button = %v, want %v", got.ShowRenewButton, tc.Expected.ShowRenewButton)
			}
			gotReason := strings.TrimPrefix(got.TargetReason.String(), "REASON_CODE_")
			if tc.Expected.TargetReason != "" && gotReason != tc.Expected.TargetReason {
				t.Errorf("target_reason = %q, want %q", gotReason, tc.Expected.TargetReason)
			}
			if tc.Expected.MustNotTriggerReason != "" && gotReason == tc.Expected.MustNotTriggerReason {
				t.Errorf("must_not_trigger_reason violated: %q", gotReason)
			}
		})
	}
}

func TestHappHeadersAndNegativeInputs(t *testing.T) {
	b64Announce := "base64:" + base64.StdEncoding.EncodeToString([]byte("Плановые работы в 03:00 MSK"))
	body := strings.Join([]string{
		"#profile-title: Gungnir Pro",
		"#profile-update-interval: 12",
		"#announce: " + b64Announce,
		"#subscription-always-hwid-enable: 1",
		"#per-app-proxy-mode: bypass",
		"#per-app-proxy-list: discord.exe, chrome.exe",
		"#subscription-autoconnect: 1",
		"#subscription-autoconnect-type: lowestdelay",
		"#no-limit-xhttp-enabled: 1",
		"#support-url: https://t.me/support_example",
		"#profile-web-page-url: https://panel.example.invalid/profile",
		"vless://00000000-0000-4000-8000-000000000002@198.51.100.10:443?type=tcp&security=tls&sni=example.com#%F0%9F%87%A9%F0%9F%87%AA%20DE-1",
	}, "\n")

	parser := subscription.NewParser(libxray.NewNativeAdapter())
	parsed, err := parser.Parse(context.Background(), subscription.ParseInput{
		SubscriptionID: "sub-happ",
		StatusCode:     http.StatusOK,
		Headers:        http.Header{"Date": []string{"Wed, 25 Nov 2026 12:00:00 GMT"}},
		Body:           []byte(body),
	})
	if err != nil {
		t.Fatalf("Parse happ: %v", err)
	}
	if parsed.Metadata.ProfileTitle != "Gungnir Pro" {
		t.Errorf("title = %q", parsed.Metadata.ProfileTitle)
	}
	if parsed.Metadata.AnnounceText != "Плановые работы в 03:00 MSK" || parsed.Metadata.AnnounceSHA256 == "" {
		t.Errorf("announce = %q / %q", parsed.Metadata.AnnounceText, parsed.Metadata.AnnounceSHA256)
	}
	if !parsed.Metadata.AlwaysHwidEnabled || !parsed.Metadata.NoLimitXhttp || !parsed.Metadata.AutoconnectEnabled {
		t.Errorf("boolean happ flags mismatch: %+v", parsed.Metadata)
	}
	if parsed.Metadata.ProviderAppMode != enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_ALL_EXCEPT_SELECTED {
		t.Errorf("provider app mode = %v", parsed.Metadata.ProviderAppMode)
	}
	if len(parsed.Metadata.ProviderAppList) != 2 {
		t.Errorf("provider app list = %v", parsed.Metadata.ProviderAppList)
	}

	protoSub := parsed.ToProto("sub-happ", subscription.MaskHWID("WIN-1234567890"), 1795608000)
	if protoSub.GetTitle() != "Gungnir Pro" || len(parsed.Entries[0].ToProto().GetEntryId()) == 0 {
		t.Fatalf("unexpected proto mapping: %+v", protoSub)
	}

	// Negative cases: empty body, malformed JSON, malformed Userinfo, bad HTTP Date.
	if _, err := parser.Parse(context.Background(), subscription.ParseInput{StatusCode: http.StatusOK, Body: []byte("   ")}); err == nil {
		t.Error("expected error on empty body")
	}
	if _, err := parser.Parse(context.Background(), subscription.ParseInput{StatusCode: http.StatusOK, Body: []byte("[{broken")}); err == nil {
		t.Error("expected error on malformed JSON")
	}
	if _, err := subscription.ParseUserinfo("upload=notanumber"); err == nil {
		t.Error("expected error on invalid userinfo")
	}
	if _, err := subscription.ParseHTTPDate("not-a-date"); err == nil {
		t.Error("expected error on invalid HTTP Date")
	}
}
