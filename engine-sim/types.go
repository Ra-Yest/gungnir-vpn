package enginesim

import "github.com/Ra-Yest/gungnir-vpn/engine/rpc"

// RequiredScenarioNames lists the 9 deterministic scenarios mandated by TDD §9.3.
var RequiredScenarioNames = []string{
	"core-crash", "expired", "happy-path",
	"hwid-limit", "offline-flap", "quota-90",
	"rollback-applying", "stall-16kb", "stub-subscription",
}

// Scenario describes a deterministic timeline of IPC events for engine-sim.
type Scenario struct {
	SchemaVersion int             `yaml:"schema_version"`
	Name          string          `yaml:"name"`
	Description   string          `yaml:"description"`
	Initial       ScenarioInitial `yaml:"initial"`
	Steps         []ScenarioStep  `yaml:"steps"`
}

// ScenarioInitial defines the starting snapshot, subscriptions, and settings of a scenario.
type ScenarioInitial struct {
	State                rpc.ConnectionState `yaml:"state" json:"state"`
	Mode                 rpc.OperationMode   `yaml:"mode" json:"mode"`
	ReasonCode           *string             `yaml:"reason_code" json:"reasonCode,omitempty"`
	ReasonDetail         *string             `yaml:"reason_detail" json:"reasonDetail,omitempty"`
	ActiveSubscriptionID *string             `yaml:"active_subscription_id" json:"activeSubscriptionId,omitempty"`
	ActiveEntryID        *string             `yaml:"active_entry_id" json:"activeEntryId,omitempty"`
	ActiveNodeTag        *string             `yaml:"active_node_tag" json:"activeNodeTag,omitempty"`
	NetworkFingerprint   *string             `yaml:"network_fingerprint" json:"networkFingerprint,omitempty"`
	ExitGeo              *YAMLExitGeo        `yaml:"exit_geo" json:"exitGeo,omitempty"`
	Speed                *YAMLSpeed          `yaml:"speed" json:"speed,omitempty"`
	HWIDInfo             *YAMLHwidDeviceInfo `yaml:"hwid_info" json:"hwidInfo,omitempty"`
	AlwaysOn             bool                `yaml:"always_on" json:"alwaysOn,omitempty"`
	Lockdown             bool                `yaml:"lockdown" json:"lockdown,omitempty"`
	Subscriptions        []YAMLSubscription  `yaml:"subscriptions" json:"-"`
	Settings             *YAMLSettings       `yaml:"settings" json:"-"`
}

// ScenarioStep defines a single timestamped IPC event in a scenario.
type ScenarioStep struct {
	TMs           int64              `yaml:"t_ms"`
	Event         rpc.EventType      `yaml:"event"`
	StateChanged  *YAMLStateChanged  `yaml:"state_changed"`
	Speed         *YAMLSpeed         `yaml:"speed"`
	Announce      *YAMLAnnounceEvent `yaml:"announce"`
	UserInfo      *YAMLUserInfoEvent `yaml:"user_info"`
	NetChanged    *YAMLNetChanged    `yaml:"net_changed"`
	TimelineEvent *YAMLTimelineEvent `yaml:"timeline_event"`
}

type YAMLExitGeo struct {
	ExitIP         string `yaml:"exit_ip" json:"exitIp,omitempty"`
	CountryCode    string `yaml:"country_code" json:"countryCode,omitempty"`
	DNSResolver    string `yaml:"dns_resolver" json:"dnsResolver,omitempty"`
	PreviousExitIP string `yaml:"previous_exit_ip" json:"previousExitIp,omitempty"`
	UpdatedAtUnix  int64  `yaml:"updated_at_unix" json:"updatedAtUnix,omitempty"`
}

type YAMLHwidDeviceInfo struct {
	DeviceModel       string `yaml:"device_model" json:"deviceModel"`
	DeviceOS          string `yaml:"device_os" json:"deviceOs"`
	MaskedHWID        string `yaml:"masked_hwid" json:"maskedHwid"`
	HWIDLimit         *int64 `yaml:"hwid_limit" json:"hwidLimit,omitempty"`
	MaxDevicesReached bool   `yaml:"max_devices_reached" json:"maxDevicesReached,omitempty"`
}

type YAMLSpeed struct {
	VPNDownBps    int64 `yaml:"vpn_down_bps" json:"vpnDownBps"`
	VPNUpBps      int64 `yaml:"vpn_up_bps" json:"vpnUpBps"`
	DirectDownBps int64 `yaml:"direct_down_bps" json:"directDownBps"`
	DirectUpBps   int64 `yaml:"direct_up_bps" json:"directUpBps"`
	TimestampUnix int64 `yaml:"timestamp_unix" json:"timestampUnix"`
}

type YAMLServerEntry struct {
	ID                   string              `yaml:"id" json:"id"`
	SubscriptionID       string              `yaml:"subscription_id" json:"subscriptionId"`
	Kind                 rpc.ServerEntryKind `yaml:"kind" json:"kind"`
	Remarks              string              `yaml:"remarks" json:"remarks"`
	Description          string              `yaml:"description" json:"description,omitempty"`
	CountryFlag          string              `yaml:"country_flag" json:"countryFlag,omitempty"`
	CountryCode          string              `yaml:"country_code" json:"countryCode,omitempty"`
	Protocol             string              `yaml:"protocol" json:"protocol,omitempty"`
	Transport            string              `yaml:"transport" json:"transport,omitempty"`
	LatencyMs            *int64              `yaml:"latency_ms" json:"latencyMs,omitempty"`
	LatencyUpdatedAtUnix *int64              `yaml:"latency_updated_at_unix" json:"latencyUpdatedAtUnix,omitempty"`
	NetworkTags          []string            `yaml:"network_tags" json:"networkTags,omitempty"`
	Favorite             bool                `yaml:"favorite" json:"favorite,omitempty"`
	LastUsedAtUnix       *int64              `yaml:"last_used_at_unix" json:"lastUsedAtUnix,omitempty"`
	ActiveNodeTag        string              `yaml:"active_node_tag" json:"activeNodeTag,omitempty"`
	ExitGeo              *YAMLExitGeo        `yaml:"exit_geo" json:"exitGeo,omitempty"`
	StubReason           string              `yaml:"stub_reason" json:"stubReason,omitempty"`
}

type YAMLUserInfo struct {
	UploadBytes    int64  `yaml:"upload_bytes" json:"uploadBytes,omitempty"`
	DownloadBytes  int64  `yaml:"download_bytes" json:"downloadBytes,omitempty"`
	TotalBytes     int64  `yaml:"total_bytes" json:"totalBytes,omitempty"`
	ExpireUnix     int64  `yaml:"expire_unix" json:"expireUnix,omitempty"`
	DaysRemaining  *int64 `yaml:"days_remaining" json:"daysRemaining,omitempty"`
	ServerDateUnix *int64 `yaml:"server_date_unix" json:"serverDateUnix,omitempty"`
}

type YAMLSubscription struct {
	ID                  string              `yaml:"id" json:"id"`
	Title               string              `yaml:"title" json:"title"`
	UpdateIntervalHours int64               `yaml:"update_interval_hours" json:"updateIntervalHours,omitempty"`
	LastUpdatedAtUnix   *int64              `yaml:"last_updated_at_unix" json:"lastUpdatedAtUnix,omitempty"`
	UserInfo            *YAMLUserInfo       `yaml:"user_info" json:"userInfo,omitempty"`
	Announce            string              `yaml:"announce" json:"announce,omitempty"`
	AnnounceHash        string              `yaml:"announce_hash" json:"announceHash,omitempty"`
	SubExpireEnabled    bool                `yaml:"sub_expire_enabled" json:"subExpireEnabled,omitempty"`
	ExpireButtonLink    string              `yaml:"expire_button_link" json:"expireButtonLink,omitempty"`
	SupportURL          string              `yaml:"support_url" json:"supportUrl,omitempty"`
	ProfileWebPageURL   string              `yaml:"profile_web_page_url" json:"profileWebPageUrl,omitempty"`
	AlwaysHWIDEnabled   bool                `yaml:"always_hwid_enabled" json:"alwaysHwidEnabled,omitempty"`
	ProviderAppMode     rpc.PerAppProxyMode `yaml:"provider_app_mode" json:"providerAppMode,omitempty"`
	ProviderAppList     []string            `yaml:"provider_app_list" json:"providerAppList,omitempty"`
	AutoconnectEnabled  bool                `yaml:"autoconnect_enabled" json:"autoconnectEnabled,omitempty"`
	AutoconnectType     rpc.AutoconnectType `yaml:"autoconnect_type" json:"autoconnectType,omitempty"`
	NoLimitXHTTP        bool                `yaml:"no_limit_xhttp" json:"noLimitXhttp,omitempty"`
	RoutingEnabled      *bool               `yaml:"routing_enabled" json:"routingEnabled"`
	ColorProfile        string              `yaml:"color_profile" json:"colorProfile,omitempty"`
	ProviderID          string              `yaml:"provider_id" json:"providerId,omitempty"`
	Entries             []YAMLServerEntry   `yaml:"entries" json:"entries"`
}

type YAMLDomainRule struct {
	Pattern string               `yaml:"pattern" json:"pattern"`
	Action  rpc.DomainRuleAction `yaml:"action" json:"action"`
}

type YAMLSettings struct {
	Language                    *string              `yaml:"language" json:"language,omitempty"`
	Theme                       *rpc.ThemeMode       `yaml:"theme" json:"theme,omitempty"`
	Mode                        *rpc.OperationMode   `yaml:"mode" json:"mode,omitempty"`
	Autoconnect                 *bool                `yaml:"autoconnect" json:"autoconnect,omitempty"`
	MinimizeToTray              *bool                `yaml:"minimize_to_tray" json:"minimizeToTray,omitempty"`
	GlobalHotkey                *string              `yaml:"global_hotkey" json:"globalHotkey,omitempty"`
	WatchdogProfile             *rpc.WatchdogProfile `yaml:"watchdog_profile" json:"watchdogProfile,omitempty"`
	IPv6Policy                  *rpc.Ipv6Policy      `yaml:"ipv6_policy" json:"ipv6Policy,omitempty"`
	SystemProxyOnly             *bool                `yaml:"system_proxy_only" json:"systemProxyOnly,omitempty"`
	AllowLAN                    *bool                `yaml:"allow_lan" json:"allowLan,omitempty"`
	UseProviderRules            *bool                `yaml:"use_provider_rules" json:"useProviderRules,omitempty"`
	RUServicesDirect            *bool                `yaml:"ru_services_direct" json:"ruServicesDirect,omitempty"`
	DirectAntiDPI               *bool                `yaml:"direct_anti_dpi" json:"directAntiDpi,omitempty"`
	PerAppMode                  *rpc.PerAppProxyMode `yaml:"per_app_mode" json:"perAppMode,omitempty"`
	PerAppList                  []string             `yaml:"per_app_list" json:"perAppList,omitempty"`
	DomainRules                 []YAMLDomainRule     `yaml:"domain_rules" json:"domainRules,omitempty"`
	ZapretStrategyID            *string              `yaml:"zapret_strategy_id" json:"zapretStrategyId,omitempty"`
	GameFilter                  *rpc.GameFilterMode  `yaml:"game_filter" json:"gameFilter,omitempty"`
	IPSetMode                   *rpc.IpSetMode       `yaml:"ip_set_mode" json:"ipSetMode,omitempty"`
	ZapretUserDomains           []string             `yaml:"zapret_user_domains" json:"zapretUserDomains,omitempty"`
	MTU                         *int64               `yaml:"mtu" json:"mtu,omitempty"`
	BootstrapDNS                *string              `yaml:"bootstrap_dns" json:"bootstrapDns,omitempty"`
	PinNodeIP                   *bool                `yaml:"pin_node_ip" json:"pinNodeIp,omitempty"`
	UpdateIntervalOverrideHours *int64               `yaml:"update_interval_override_hours" json:"updateIntervalOverrideHours,omitempty"`
	UpdateChannel               *rpc.UpdateChannel   `yaml:"update_channel" json:"updateChannel,omitempty"`
	StreamerMode                *bool                `yaml:"streamer_mode" json:"streamerMode,omitempty"`
	CrashReportsEnabled         *bool                `yaml:"crash_reports_enabled" json:"crashReportsEnabled,omitempty"`
	KillSwitchEnabled           *bool                `yaml:"kill_switch_enabled" json:"killSwitchEnabled,omitempty"`
}

type YAMLStateChanged struct {
	State                rpc.ConnectionState `yaml:"state" json:"state"`
	PreviousState        rpc.ConnectionState `yaml:"previous_state" json:"previousState,omitempty"`
	Mode                 rpc.OperationMode   `yaml:"mode" json:"mode"`
	ReasonCode           *string             `yaml:"reason_code" json:"reasonCode,omitempty"`
	ReasonDetail         *string             `yaml:"reason_detail" json:"reasonDetail,omitempty"`
	ActiveSubscriptionID *string             `yaml:"active_subscription_id" json:"activeSubscriptionId,omitempty"`
	ActiveEntryID        *string             `yaml:"active_entry_id" json:"activeEntryId,omitempty"`
	ActiveNodeTag        *string             `yaml:"active_node_tag" json:"activeNodeTag,omitempty"`
	ExitGeo              *YAMLExitGeo        `yaml:"exit_geo" json:"exitGeo,omitempty"`
	HWIDInfo             *YAMLHwidDeviceInfo `yaml:"hwid_info" json:"hwidInfo,omitempty"`
}

type YAMLAnnounceEvent struct {
	SubscriptionID string `yaml:"subscription_id" json:"subscriptionId"`
	Announce       string `yaml:"announce" json:"announce"`
	AnnounceHash   string `yaml:"announce_hash" json:"announceHash"`
}

type YAMLUserInfoEvent struct {
	SubscriptionID string       `yaml:"subscription_id" json:"subscriptionId"`
	UserInfo       YAMLUserInfo `yaml:"user_info" json:"userInfo"`
}

type YAMLNetChanged struct {
	InterfaceName string               `yaml:"interface_name" json:"interfaceName"`
	Transport     rpc.NetworkTransport `yaml:"transport" json:"transport"`
	DNSServers    []string             `yaml:"dns_servers" json:"dnsServers"`
	Fingerprint   string               `yaml:"fingerprint" json:"fingerprint"`
	Epoch         int64                `yaml:"epoch" json:"epoch"`
	Online        bool                 `yaml:"online" json:"online"`
}

type YAMLTimelineEvent struct {
	ID            string              `yaml:"id" json:"id"`
	TimestampUnix int64               `yaml:"timestamp_unix" json:"timestampUnix"`
	FromState     rpc.ConnectionState `yaml:"from_state" json:"fromState"`
	ToState       rpc.ConnectionState `yaml:"to_state" json:"toState"`
	ReasonCode    string              `yaml:"reason_code" json:"reasonCode"`
	Details       string              `yaml:"details" json:"details,omitempty"`
}
