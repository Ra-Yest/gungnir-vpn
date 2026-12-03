// Package subscription implements subscription parsing, Happ header/comment
// extraction, HWID validation, Remnawave HTTP 404 detection, HTTP Date-based
// expiry calculation, and routing rule deduplication per TDD v3.5 ADR-002.
package subscription

import (
	"encoding/json"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
)

// ServerClass classifies a parsed subscription entry.
type ServerClass string

const (
	ClassSingle ServerClass = "single"
	ClassPool   ServerClass = "pool"
	ClassStub   ServerClass = "stub"
)

// ToProto converts ServerClass to the canonical Protobuf ServerClass enum.
func (c ServerClass) ToProto() enginev1.ServerClass {
	switch c {
	case ClassSingle:
		return enginev1.ServerClass_SERVER_CLASS_SINGLE
	case ClassPool:
		return enginev1.ServerClass_SERVER_CLASS_POOL
	case ClassStub:
		return enginev1.ServerClass_SERVER_CLASS_STUB
	default:
		return enginev1.ServerClass_SERVER_CLASS_UNSPECIFIED
	}
}

// NodeInfo captures normalized metadata for an individual proxy outbound node.
type NodeInfo struct {
	Tag                  string   `json:"tag"`
	Protocol             string   `json:"protocol"`
	Address              string   `json:"address"`
	Port                 int      `json:"port"`
	Transport            string   `json:"transport"`
	Security             string   `json:"security"`
	SNI                  string   `json:"sni,omitempty"`
	Flow                 string   `json:"flow,omitempty"`
	Fingerprint          string   `json:"fingerprint,omitempty"`
	ALPN                 []string `json:"alpn,omitempty"`
	WSPath               string   `json:"ws_path,omitempty"`
	WSHost               string   `json:"ws_host,omitempty"`
	XHTTPPath            string   `json:"xhttp_path,omitempty"`
	XHTTPMode            string   `json:"xhttp_mode,omitempty"`
	GRPCServiceName      string   `json:"grpc_service_name,omitempty"`
	GRPCMode             string   `json:"grpc_mode,omitempty"`
	HasFinalmaskFragment bool     `json:"has_finalmask_fragment,omitempty"`
}

// RoutingRuleSet stores a deduplicated provider routing.rules slice keyed by SHA-256 hash.
type RoutingRuleSet struct {
	Hash      string          `json:"hash"`
	RawJSON   json.RawMessage `json:"raw_json"`
	RuleCount int             `json:"rule_count"`
}

// ServerEntry represents a single parsed subscription entry (single server,
// balancer pool, or provider stub) with a deterministic EntryID.
type ServerEntry struct {
	EntryID         string          `json:"entry_id"`
	SubscriptionID  string          `json:"subscription_id,omitempty"`
	Remarks         string          `json:"remarks"`
	Description     string          `json:"description,omitempty"`
	CountryCode     string          `json:"country_code,omitempty"`
	Class           ServerClass     `json:"class"`
	NetworkTags     []string        `json:"network_tags,omitempty"`
	Nodes           []NodeInfo      `json:"nodes,omitempty"`
	BalancerTags    []string        `json:"balancer_tags,omitempty"`
	RoutingRuleHash string          `json:"routing_rule_hash,omitempty"`
	DNSRaw          json.RawMessage `json:"dns_raw,omitempty"`
	RawJSON         json.RawMessage `json:"raw_json"`
}

// ToProto converts a ServerEntry into a compact, secret-free Protobuf ServerSummary.
// RawJSON is intentionally omitted from IPC per TDD v3.5 ADR-006.
func (e ServerEntry) ToProto() *enginev1.ServerSummary {
	var activeTag string
	if len(e.BalancerTags) > 0 {
		activeTag = e.BalancerTags[0]
	} else if len(e.Nodes) > 0 {
		activeTag = e.Nodes[0].Tag
	}
	nodeCount := uint32(len(e.Nodes))
	if nodeCount == 0 && e.Class != ClassStub {
		nodeCount = 1
	}
	return &enginev1.ServerSummary{
		EntryId: e.EntryID, SubscriptionId: e.SubscriptionID,
		Remarks: e.Remarks, Description: e.Description, CountryCode: e.CountryCode,
		ServerClass: e.Class.ToProto(), NetworkTags: append([]string(nil), e.NetworkTags...),
		LatencyMs: -1, NodeCount: nodeCount, ActiveOutboundTag: activeTag,
	}
}

// Userinfo holds parsed Subscription-Userinfo traffic and expiry counters.
type Userinfo struct {
	UploadBytes   uint64 `json:"upload_bytes"`
	DownloadBytes uint64 `json:"download_bytes"`
	TotalBytes    uint64 `json:"total_bytes"`
	ExpireUnix    int64  `json:"expire_unix"`
	Present       bool   `json:"present"`
}

// HappMetadata holds provider metadata parsed from HTTP headers and `#` comment lines.
type HappMetadata struct {
	ProfileTitle          string                    `json:"profile_title"`
	UpdateIntervalHours   uint32                    `json:"update_interval_hours"`
	UserinfoRaw           string                    `json:"userinfo_raw"`
	Userinfo              Userinfo                  `json:"userinfo"`
	AnnounceText          string                    `json:"announce_text"`
	AnnounceSHA256        string                    `json:"announce_sha256"`
	AnnounceURL           string                    `json:"announce_url"`
	SubExpire             bool                      `json:"sub_expire"`
	SubExpireButtonLink   string                    `json:"sub_expire_button_link"`
	AlwaysHwidEnabled     bool                      `json:"always_hwid_enabled"`
	ProviderAppMode       enginev1.AppRoutingPolicy `json:"provider_app_mode"`
	ProviderAppList       []string                  `json:"provider_app_list"`
	AutoconnectEnabled    bool                      `json:"autoconnect_enabled"`
	AutoconnectType       string                    `json:"autoconnect_type"`
	NoLimitXhttp          bool                      `json:"no_limit_xhttp"`
	RoutingEnable         *bool                     `json:"routing_enable,omitempty"`
	SupportURL            string                    `json:"support_url"`
	ProfileWebPageURL     string                    `json:"profile_web_page_url"`
	SubscriptionUpdateURL string                    `json:"subscription_update_url"`
	HTTPDateUnix          int64                     `json:"http_date_unix"`
}

// ExpiryStatus captures the deterministic HTTP Date-based expiry and quota evaluation.
type ExpiryStatus struct {
	ServerNowUnix    int64               `json:"server_now_unix"`
	ExpireUnix       int64               `json:"expire_unix"`
	IsExpired        bool                `json:"is_expired"`
	RemainingSeconds int64               `json:"remaining_seconds"`
	DaysRemaining    int32               `json:"days_remaining"`
	HoursRemaining   int32               `json:"hours_remaining"`
	IsUnlimited      bool                `json:"is_unlimited"`
	IsQuotaExceeded  bool                `json:"is_quota_exceeded"`
	UsagePercent     uint32              `json:"usage_percent"`
	ShowRenewButton  bool                `json:"show_renew_button"`
	TargetReason     enginev1.ReasonCode `json:"target_reason"`
}

// HwidHeaderAssessment captures Remnawave v3.0+ HTTP 404 / x-hwid-* evaluation.
type HwidHeaderAssessment struct {
	StatusCode            int                      `json:"status_code"`
	HwidActive            bool                     `json:"hwid_active"`
	HwidLimit             uint32                   `json:"hwid_limit"`
	HwidMaxDevicesReached bool                     `json:"hwid_max_devices_reached"`
	HwidNotSupported      bool                     `json:"hwid_not_supported"`
	TargetState           enginev1.ConnectionState `json:"target_state"`
	ReasonCode            enginev1.ReasonCode      `json:"reason_code"`
	IsAttention           bool                     `json:"is_attention"`
}

// ParsedSubscription is the complete result of parsing a subscription HTTP response.
type ParsedSubscription struct {
	Metadata          HappMetadata              `json:"metadata"`
	Expiry            ExpiryStatus              `json:"expiry"`
	Entries           []ServerEntry             `json:"entries"`
	DeduplicatedRules map[string]RoutingRuleSet `json:"deduplicated_rules"`
	HasOnlyStubs      bool                      `json:"has_only_stubs"`
	HTTPAssessment    HwidHeaderAssessment      `json:"http_assessment"`
}

// ToProto converts ParsedSubscription into a compact Protobuf SubscriptionInfo.
func (p *ParsedSubscription) ToProto(id string, maskedHwid string, lastUpdatedUnix int64) *enginev1.SubscriptionInfo {
	return &enginev1.SubscriptionInfo{
		Id: id, Title: p.Metadata.ProfileTitle,
		UploadBytes: p.Metadata.Userinfo.UploadBytes, DownloadBytes: p.Metadata.Userinfo.DownloadBytes,
		TotalBytes: p.Metadata.Userinfo.TotalBytes, ExpireUnix: p.Metadata.Userinfo.ExpireUnix,
		ServerNowUnix: p.Expiry.ServerNowUnix, IsExpired: p.Expiry.IsExpired,
		RemainingSeconds: p.Expiry.RemainingSeconds, DaysRemaining: p.Expiry.DaysRemaining,
		HoursRemaining: p.Expiry.HoursRemaining, IsUnlimited: p.Expiry.IsUnlimited,
		IsQuotaExceeded: p.Expiry.IsQuotaExceeded, UsagePercent: p.Expiry.UsagePercent,
		ShowRenewButton: p.Expiry.ShowRenewButton, ExpireButtonLink: p.Metadata.SubExpireButtonLink,
		ProfileWebPageUrl: p.Metadata.ProfileWebPageURL, SupportUrl: p.Metadata.SupportURL,
		UpdateIntervalHours: p.Metadata.UpdateIntervalHours, AnnounceText: p.Metadata.AnnounceText,
		AnnounceSha256: p.Metadata.AnnounceSHA256, AnnounceUrl: p.Metadata.AnnounceURL,
		AlwaysHwidEnabled: p.Metadata.AlwaysHwidEnabled, ProviderAppMode: p.Metadata.ProviderAppMode,
		ProviderAppList: append([]string(nil), p.Metadata.ProviderAppList...),
		AutoconnectEnabled: p.Metadata.AutoconnectEnabled, AutoconnectType: p.Metadata.AutoconnectType,
		NoLimitXhttp: p.Metadata.NoLimitXhttp,
		Hwid: &enginev1.HwidInfo{
			MaskedHwid: maskedHwid, HwidActive: p.HTTPAssessment.HwidActive, HwidLimit: p.HTTPAssessment.HwidLimit,
			HwidMaxDevicesReached: p.HTTPAssessment.HwidMaxDevicesReached,
			HwidNotSupported: p.HTTPAssessment.HwidNotSupported, LastHttpStatus: uint32(p.HTTPAssessment.StatusCode),
		},
		LastUpdatedUnix: lastUpdatedUnix,
		IsStub:          !p.HTTPAssessment.HwidMaxDevicesReached && (p.HasOnlyStubs || p.HTTPAssessment.ReasonCode == enginev1.ReasonCode_REASON_CODE_SUB_STUB),
	}
}
