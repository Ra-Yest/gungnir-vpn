package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
)

// LastGoodEntry persists a verified connection record keyed by (entry_id, net_fingerprint).
type LastGoodEntry struct {
	EntryID        string `json:"entry_id"`
	NetFingerprint string `json:"net_fingerprint"`
	LatencyMs      int32  `json:"latency_ms"`
	VerifiedAtUnix int64  `json:"verified_at_unix"`
}

// GeoCacheEntry persists Phase 2 exit geolocation for a server entry.
type GeoCacheEntry struct {
	EntryID       string `json:"entry_id"`
	ExitIP        string `json:"exit_ip"`
	CountryCode   string `json:"country_code"`
	UpdatedAtUnix int64  `json:"updated_at_unix"`
}

// StoredSubscription represents the persisted subscription row in SQLite.
type StoredSubscription struct {
	ID                    string
	Title                 string
	URLSecretRef          string
	XHWID                 string
	UploadBytes           uint64
	DownloadBytes         uint64
	TotalBytes            uint64
	ExpireUnix            int64
	ServerNowUnix         int64
	IsExpired             bool
	RemainingSeconds      int64
	DaysRemaining         int32
	HoursRemaining        int32
	IsUnlimited           bool
	IsQuotaExceeded       bool
	UsagePercent          uint32
	ShowRenewButton       bool
	ExpireButtonLink      string
	ProfileWebPageURL     string
	SupportURL            string
	UpdateIntervalHours   uint32
	AnnounceText          string
	AnnounceSHA256        string
	AnnounceURL           string
	AlwaysHwidEnabled     bool
	ProviderAppMode       enginev1.AppRoutingPolicy
	ProviderAppList       []string
	AutoconnectEnabled    bool
	AutoconnectType       string
	NoLimitXhttp          bool
	HwidActive            bool
	HwidLimit             uint32
	HwidMaxDevicesReached bool
	HwidNotSupported      bool
	LastHTTPStatus        uint32
	LastUpdatedUnix       int64
	IsStub                bool
}

// ToProto converts StoredSubscription into a secret-free Protobuf SubscriptionInfo.
func (s StoredSubscription) ToProto() *enginev1.SubscriptionInfo {
	return &enginev1.SubscriptionInfo{
		Id: s.ID, Title: s.Title,
		UploadBytes: s.UploadBytes, DownloadBytes: s.DownloadBytes, TotalBytes: s.TotalBytes,
		ExpireUnix: s.ExpireUnix, ServerNowUnix: s.ServerNowUnix,
		IsExpired: s.IsExpired, RemainingSeconds: s.RemainingSeconds,
		DaysRemaining: s.DaysRemaining, HoursRemaining: s.HoursRemaining,
		IsUnlimited: s.IsUnlimited, IsQuotaExceeded: s.IsQuotaExceeded,
		UsagePercent: s.UsagePercent, ShowRenewButton: s.ShowRenewButton,
		ExpireButtonLink: s.ExpireButtonLink, ProfileWebPageUrl: s.ProfileWebPageURL,
		SupportUrl: s.SupportURL, UpdateIntervalHours: s.UpdateIntervalHours,
		AnnounceText: s.AnnounceText, AnnounceSha256: s.AnnounceSHA256, AnnounceUrl: s.AnnounceURL,
		AlwaysHwidEnabled: s.AlwaysHwidEnabled, ProviderAppMode: s.ProviderAppMode,
		ProviderAppList:    append([]string(nil), s.ProviderAppList...),
		AutoconnectEnabled: s.AutoconnectEnabled, AutoconnectType: s.AutoconnectType,
		NoLimitXhttp: s.NoLimitXhttp,
		Hwid: &enginev1.HwidInfo{
			MaskedHwid: subscription.MaskHWID(s.XHWID),
			HwidActive: s.HwidActive, HwidLimit: s.HwidLimit,
			HwidMaxDevicesReached: s.HwidMaxDevicesReached, HwidNotSupported: s.HwidNotSupported,
			LastHttpStatus: s.LastHTTPStatus,
		},
		LastUpdatedUnix: s.LastUpdatedUnix, IsStub: s.IsStub,
	}
}

// StoredServer represents a persisted server row plus its preserved local caches.
type StoredServer struct {
	EntryID             string
	SubscriptionID      string
	SortOrder           int
	Remarks             string
	Description         string
	CountryCode         string
	Class               subscription.ServerClass
	NodeCount           uint32
	Nodes               []subscription.NodeInfo
	BalancerTags        []string
	RoutingRuleHash     string
	DNSRaw              json.RawMessage
	RawJSON             json.RawMessage
	IsManual            bool
	SecretRef           string
	Host                string
	Port                int
	Transport           string
	SNI                 string
	IsFavorite          bool
	IsLastUsed          bool
	LatencyMs           int32
	PingCachedAtUnix    int64
	ExitIP              string
	GeoCountryCode      string
	QuarantineUntilUnix int64
	ActiveOutboundTag   string
	LastGoodCache       map[string]LastGoodEntry
	GeoCache            *GeoCacheEntry
}

// ToProto converts StoredServer into a secret-free Protobuf ServerSummary.
func (s StoredServer) ToProto() *enginev1.ServerSummary {
	activeTag := s.ActiveOutboundTag
	if activeTag == "" {
		if len(s.BalancerTags) > 0 {
			activeTag = s.BalancerTags[0]
		} else if len(s.Nodes) > 0 {
			activeTag = s.Nodes[0].Tag
		}
	}
	return &enginev1.ServerSummary{
		EntryId: s.EntryID, SubscriptionId: s.SubscriptionID,
		Remarks: s.Remarks, Description: s.Description, CountryCode: s.CountryCode,
		ServerClass: s.Class.ToProto(),
		IsFavorite:  s.IsFavorite, IsLastUsed: s.IsLastUsed,
		LatencyMs: s.LatencyMs, PingCachedAtUnix: s.PingCachedAtUnix,
		ExitIp: s.ExitIP, GeoCountryCode: s.GeoCountryCode,
		QuarantineUntilUnix: s.QuarantineUntilUnix, NodeCount: s.NodeCount,
		ActiveOutboundTag: subscription.FormatIPCNodeTag(activeTag),
		IsManual:          s.IsManual,
	}
}

// SubscriptionStore implements transactional SQLite UPSERT persistence for
// subscriptions, deduplicated routing rule sets, and server entries.
type SubscriptionStore struct {
	store *Store
}

// NewSubscriptionStore wraps a Store for subscription and server operations.
func NewSubscriptionStore(store *Store) (*SubscriptionStore, error) {
	if store == nil {
		return nil, fmt.Errorf("%w: nil store", ErrInvalidStoreArgument)
	}
	return &SubscriptionStore{store: store}, nil
}

// SaveSubscription persists or refreshes a subscription and its parsed entries
// inside a single SQLite transaction using ON CONFLICT DO UPDATE plus targeted
// stale-row cleanup (NEVER DELETE+INSERT CASCADE).
//
// Retained server rows preserve is_favorite, is_last_used, latency_ms,
// ping_cached_at_unix, exit_ip, geo_country_code, quarantine_until_unix,
// active_outbound_tag, last_good_cache, and geo_cache.
// Retained subscription rows preserve url_secret_ref and x_hwid when empty on update.
func (ss *SubscriptionStore) SaveSubscription(ctx context.Context, sub StoredSubscription, parsed *subscription.ParsedSubscription) error {
	if strings.TrimSpace(sub.ID) == "" {
		return fmt.Errorf("%w: empty subscription id", ErrInvalidStoreArgument)
	}
	if sub.XHWID != "" && !subscription.ValidateHWID(sub.XHWID) {
		return subscription.ErrInvalidHWID
	}
	if parsed == nil {
		return fmt.Errorf("%w: nil parsed subscription", ErrInvalidStoreArgument)
	}

	tx, err := ss.store.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: begin SaveSubscription tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	preserveExistingServers := isAssessmentOnlyResponse(parsed)
	if !preserveExistingServers && parsed.HTTPAssessment.IsAttention && (parsed.HasOnlyStubs || len(parsed.Entries) == 0) {
		preserveExistingServers, err = subscriptionHasNonStubServers(ctx, tx, sub.ID)
		if err != nil {
			return err
		}
	}
	if preserveExistingServers {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO subscriptions (
				id, title, url_secret_ref, x_hwid, expire_button_link, profile_web_page_url, support_url,
				hwid_active, hwid_limit, hwid_max_devices_reached, hwid_not_supported, last_http_status
			) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(id) DO UPDATE SET
				expire_button_link = COALESCE(NULLIF(excluded.expire_button_link, ''), subscriptions.expire_button_link),
				profile_web_page_url = COALESCE(NULLIF(excluded.profile_web_page_url, ''), subscriptions.profile_web_page_url),
				support_url = COALESCE(NULLIF(excluded.support_url, ''), subscriptions.support_url),
				hwid_active = excluded.hwid_active,
				hwid_limit = excluded.hwid_limit,
				hwid_max_devices_reached = excluded.hwid_max_devices_reached,
				hwid_not_supported = excluded.hwid_not_supported,
				last_http_status = excluded.last_http_status
		`,
			sub.ID, sub.Title, sub.URLSecretRef, sub.XHWID,
			parsed.Metadata.SubExpireButtonLink,
			parsed.Metadata.ProfileWebPageURL,
			parsed.Metadata.SupportURL,
			boolToInt(parsed.HTTPAssessment.HwidActive),
			parsed.HTTPAssessment.HwidLimit,
			boolToInt(parsed.HTTPAssessment.HwidMaxDevicesReached),
			boolToInt(parsed.HTTPAssessment.HwidNotSupported),
			parsed.HTTPAssessment.StatusCode,
		); err != nil {
			return fmt.Errorf("store: update HTTPAssessment for %q: %w", sub.ID, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("store: commit SaveSubscription assessment tx: %w", err)
		}
		return nil
	}

	m := mergeStoredFromParsed(sub, parsed)
	appListBytes, err := json.Marshal(nonNilSlice(m.ProviderAppList))
	if err != nil {
		return fmt.Errorf("store: marshal provider_app_list: %w", err)
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO subscriptions (
			id, title, url_secret_ref, x_hwid, upload_bytes, download_bytes, total_bytes,
			expire_unix, server_now_unix, is_expired, remaining_seconds, days_remaining, hours_remaining,
			is_unlimited, is_quota_exceeded, usage_percent, show_renew_button, expire_button_link,
			profile_web_page_url, support_url, update_interval_hours, announce_text, announce_sha256, announce_url,
			always_hwid_enabled, provider_app_mode, provider_app_list_json, autoconnect_enabled, autoconnect_type,
			no_limit_xhttp, hwid_active, hwid_limit, hwid_max_devices_reached, hwid_not_supported,
			last_http_status, last_updated_unix, is_stub
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			title = COALESCE(NULLIF(excluded.title, ''), subscriptions.title),
			url_secret_ref = COALESCE(NULLIF(excluded.url_secret_ref, ''), subscriptions.url_secret_ref),
			x_hwid = COALESCE(NULLIF(excluded.x_hwid, ''), subscriptions.x_hwid),
			upload_bytes = excluded.upload_bytes, download_bytes = excluded.download_bytes, total_bytes = excluded.total_bytes,
			expire_unix = excluded.expire_unix, server_now_unix = excluded.server_now_unix,
			is_expired = excluded.is_expired, remaining_seconds = excluded.remaining_seconds,
			days_remaining = excluded.days_remaining, hours_remaining = excluded.hours_remaining,
			is_unlimited = excluded.is_unlimited, is_quota_exceeded = excluded.is_quota_exceeded,
			usage_percent = excluded.usage_percent, show_renew_button = excluded.show_renew_button,
			expire_button_link = excluded.expire_button_link, profile_web_page_url = excluded.profile_web_page_url,
			support_url = excluded.support_url, update_interval_hours = excluded.update_interval_hours,
			announce_text = excluded.announce_text, announce_sha256 = excluded.announce_sha256, announce_url = excluded.announce_url,
			always_hwid_enabled = excluded.always_hwid_enabled, provider_app_mode = excluded.provider_app_mode,
			provider_app_list_json = excluded.provider_app_list_json, autoconnect_enabled = excluded.autoconnect_enabled,
			autoconnect_type = excluded.autoconnect_type, no_limit_xhttp = excluded.no_limit_xhttp,
			hwid_active = excluded.hwid_active, hwid_limit = excluded.hwid_limit,
			hwid_max_devices_reached = excluded.hwid_max_devices_reached, hwid_not_supported = excluded.hwid_not_supported,
			last_http_status = excluded.last_http_status, last_updated_unix = excluded.last_updated_unix, is_stub = excluded.is_stub
	`,
		m.ID, m.Title, m.URLSecretRef, m.XHWID, int64(m.UploadBytes), int64(m.DownloadBytes), int64(m.TotalBytes),
		m.ExpireUnix, m.ServerNowUnix, boolToInt(m.IsExpired), m.RemainingSeconds, m.DaysRemaining, m.HoursRemaining,
		boolToInt(m.IsUnlimited), boolToInt(m.IsQuotaExceeded), m.UsagePercent, boolToInt(m.ShowRenewButton), m.ExpireButtonLink,
		m.ProfileWebPageURL, m.SupportURL, m.UpdateIntervalHours, m.AnnounceText, m.AnnounceSHA256, m.AnnounceURL,
		boolToInt(m.AlwaysHwidEnabled), int32(m.ProviderAppMode), string(appListBytes), boolToInt(m.AutoconnectEnabled), m.AutoconnectType,
		boolToInt(m.NoLimitXhttp), boolToInt(m.HwidActive), m.HwidLimit, boolToInt(m.HwidMaxDevicesReached), boolToInt(m.HwidNotSupported),
		m.LastHTTPStatus, m.LastUpdatedUnix, boolToInt(m.IsStub),
	)
	if err != nil {
		return fmt.Errorf("store: upsert subscription %q: %w", m.ID, err)
	}

	nowUnix := time.Now().Unix()
	for _, rs := range parsed.DeduplicatedRules {
		if _, err := tx.ExecContext(ctx, `
			INSERT INTO routing_rule_sets (rule_hash, rules_json, rule_count, created_at_unix) VALUES (?, ?, ?, ?)
			ON CONFLICT(rule_hash) DO UPDATE SET rules_json = excluded.rules_json, rule_count = excluded.rule_count
		`, rs.Hash, string(rs.RawJSON), rs.RuleCount, nowUnix); err != nil {
			return fmt.Errorf("store: upsert routing rule set %q: %w", rs.Hash, err)
		}
	}

	incomingIDs := make(map[string]struct{}, len(parsed.Entries))
	for idx, entry := range parsed.Entries {
		if strings.TrimSpace(entry.EntryID) == "" {
			return fmt.Errorf("%w: entry %d has empty entry_id", ErrInvalidStoreArgument, idx)
		}
		incomingIDs[entry.EntryID] = struct{}{}
		if err := upsertServerRow(ctx, tx, m.ID, idx, entry); err != nil {
			return err
		}
	}

	if err := deleteStaleServers(ctx, tx, m.ID, incomingIDs); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: commit SaveSubscription tx: %w", err)
	}
	return nil
}

func upsertServerRow(ctx context.Context, tx *sql.Tx, subID string, sortOrder int, entry subscription.ServerEntry) error {
	nodesJSON, err := json.Marshal(nonNilSlice(entry.Nodes))
	if err != nil {
		return fmt.Errorf("store: marshal nodes: %w", err)
	}
	balancerTagsJSON, err := json.Marshal(nonNilSlice(entry.BalancerTags))
	if err != nil {
		return fmt.Errorf("store: marshal balancer_tags: %w", err)
	}
	nodeCount := len(entry.Nodes)
	if nodeCount == 0 && entry.Class != subscription.ClassStub {
		nodeCount = 1
	}

	_, err = tx.ExecContext(ctx, `
		INSERT INTO servers (
			entry_id, subscription_id, sort_order, remarks, description, country_code, server_class,
			node_count, nodes_json, balancer_tags_json, routing_rule_hash, dns_raw, raw_json
		) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT(entry_id) DO UPDATE SET
			subscription_id = excluded.subscription_id, sort_order = excluded.sort_order, remarks = excluded.remarks,
			description = excluded.description, country_code = excluded.country_code, server_class = excluded.server_class,
			node_count = excluded.node_count, nodes_json = excluded.nodes_json,
			balancer_tags_json = excluded.balancer_tags_json, routing_rule_hash = excluded.routing_rule_hash,
			dns_raw = excluded.dns_raw, raw_json = excluded.raw_json
	`,
		entry.EntryID, subID, sortOrder, entry.Remarks, entry.Description, entry.CountryCode, int32(entry.Class.ToProto()),
		nodeCount, string(nodesJSON), string(balancerTagsJSON), entry.RoutingRuleHash, string(entry.DNSRaw), string(entry.RawJSON),
	)
	if err != nil {
		return fmt.Errorf("store: upsert server %q: %w", entry.EntryID, err)
	}
	return nil
}

func deleteStaleServers(ctx context.Context, tx *sql.Tx, subID string, incomingIDs map[string]struct{}) error {
	rows, err := tx.QueryContext(ctx, `SELECT entry_id FROM servers WHERE subscription_id = ?`, subID)
	if err != nil {
		return fmt.Errorf("store: query existing servers: %w", err)
	}
	var staleIDs []string
	for rows.Next() {
		var existingID string
		if err := rows.Scan(&existingID); err != nil {
			_ = rows.Close()
			return fmt.Errorf("store: scan existing entry_id: %w", err)
		}
		if _, keep := incomingIDs[existingID]; !keep {
			staleIDs = append(staleIDs, existingID)
		}
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return fmt.Errorf("store: iterate existing entry_ids: %w", err)
	}
	_ = rows.Close()

	for _, staleID := range staleIDs {
		if _, err := tx.ExecContext(ctx, `DELETE FROM servers WHERE subscription_id = ? AND entry_id = ?`, subID, staleID); err != nil {
			return fmt.Errorf("store: delete stale server %q: %w", staleID, err)
		}
	}
	return nil
}

// GetSubscription retrieves a stored subscription by ID.
func (ss *SubscriptionStore) GetSubscription(ctx context.Context, id string) (*StoredSubscription, error) {
	if strings.TrimSpace(id) == "" {
		return nil, fmt.Errorf("%w: empty subscription id", ErrInvalidStoreArgument)
	}
	var (
		sub                                                                 StoredSubscription
		upload, download, total                                             int64
		isExp, isUnlim, isQuota, showRenew                                  int
		alwaysHwid, autoconn, noLimit, hwidAct, hwidMax, hwidNotSup, isStub int
		appMode                                                             int32
		appListJSON                                                         string
	)
	err := ss.store.db.QueryRowContext(ctx, `
		SELECT id, title, url_secret_ref, x_hwid, upload_bytes, download_bytes, total_bytes,
			expire_unix, server_now_unix, is_expired, remaining_seconds, days_remaining, hours_remaining,
			is_unlimited, is_quota_exceeded, usage_percent, show_renew_button, expire_button_link,
			profile_web_page_url, support_url, update_interval_hours, announce_text, announce_sha256, announce_url,
			always_hwid_enabled, provider_app_mode, provider_app_list_json, autoconnect_enabled, autoconnect_type,
			no_limit_xhttp, hwid_active, hwid_limit, hwid_max_devices_reached, hwid_not_supported,
			last_http_status, last_updated_unix, is_stub
		FROM subscriptions WHERE id = ?
	`, id).Scan(
		&sub.ID, &sub.Title, &sub.URLSecretRef, &sub.XHWID, &upload, &download, &total,
		&sub.ExpireUnix, &sub.ServerNowUnix, &isExp, &sub.RemainingSeconds, &sub.DaysRemaining, &sub.HoursRemaining,
		&isUnlim, &isQuota, &sub.UsagePercent, &showRenew, &sub.ExpireButtonLink,
		&sub.ProfileWebPageURL, &sub.SupportURL, &sub.UpdateIntervalHours, &sub.AnnounceText, &sub.AnnounceSHA256, &sub.AnnounceURL,
		&alwaysHwid, &appMode, &appListJSON, &autoconn, &sub.AutoconnectType,
		&noLimit, &hwidAct, &sub.HwidLimit, &hwidMax, &hwidNotSup,
		&sub.LastHTTPStatus, &sub.LastUpdatedUnix, &isStub,
	)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("store: query subscription %q: %w", id, err)
	}

	sub.UploadBytes, sub.DownloadBytes, sub.TotalBytes = uint64(upload), uint64(download), uint64(total)
	sub.IsExpired, sub.IsUnlimited, sub.IsQuotaExceeded, sub.ShowRenewButton = isExp != 0, isUnlim != 0, isQuota != 0, showRenew != 0
	sub.AlwaysHwidEnabled, sub.ProviderAppMode = alwaysHwid != 0, enginev1.AppRoutingPolicy(appMode)
	sub.AutoconnectEnabled, sub.NoLimitXhttp = autoconn != 0, noLimit != 0
	sub.HwidActive, sub.HwidMaxDevicesReached, sub.HwidNotSupported, sub.IsStub = hwidAct != 0, hwidMax != 0, hwidNotSup != 0, isStub != 0
	_ = json.Unmarshal([]byte(appListJSON), &sub.ProviderAppList)
	return &sub, nil
}

// ListSubscriptions returns provider subscriptions in stable order. The local
// manual group is an implementation detail and is excluded.
func (ss *SubscriptionStore) ListSubscriptions(ctx context.Context) ([]StoredSubscription, error) {
	rows, err := ss.store.db.QueryContext(ctx, `SELECT id FROM subscriptions WHERE id != 'manual' ORDER BY last_updated_unix DESC, id`)
	if err != nil {
		return nil, err
	}
	var ids []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return nil, err
	}
	rows.Close()
	out := make([]StoredSubscription, 0, len(ids))
	for _, id := range ids {
		sub, err := ss.GetSubscription(ctx, id)
		if err != nil {
			return nil, err
		}
		out = append(out, *sub)
	}
	return out, nil
}

// SaveImportedSubscription preserves an offline subscription URL reference for
// a later explicit refresh without requiring network access during import.
func (ss *SubscriptionStore) SaveImportedSubscription(ctx context.Context, id, title, ref string) error {
	if id == "" || id == "manual" || ref != "sub:"+id {
		return ErrInvalidStoreArgument
	}
	_, err := ss.store.db.ExecContext(ctx, `INSERT INTO subscriptions(id,title,url_secret_ref) VALUES(?,?,?) ON CONFLICT(id) DO UPDATE SET title=excluded.title,url_secret_ref=excluded.url_secret_ref`, id, title, ref)
	return err
}

// UpdateHWID updates X-HWID on an existing subscription after validating it.
func (ss *SubscriptionStore) UpdateHWID(ctx context.Context, subID string, newHWID string) error {
	if !subscription.ValidateHWID(newHWID) {
		return subscription.ErrInvalidHWID
	}
	return execOneRow(ctx, ss.store.db, `UPDATE subscriptions SET x_hwid = ? WHERE id = ?`, newHWID, subID)
}

// DeleteSubscription deletes a subscription and cascades to its servers and caches.
func (ss *SubscriptionStore) DeleteSubscription(ctx context.Context, id string) error {
	return execOneRow(ctx, ss.store.db, `DELETE FROM subscriptions WHERE id = ?`, id)
}

// SetFavorite updates the is_favorite flag for a server entry.
func (ss *SubscriptionStore) SetFavorite(ctx context.Context, entryID string, favorite bool) error {
	return execOneRow(ctx, ss.store.db, `UPDATE servers SET is_favorite = ? WHERE entry_id = ?`, boolToInt(favorite), entryID)
}

// UpsertLastGoodCache records a verified connection entry for (entry_id, net_fingerprint).
func (ss *SubscriptionStore) UpsertLastGoodCache(ctx context.Context, entry LastGoodEntry) error {
	if strings.TrimSpace(entry.EntryID) == "" || strings.TrimSpace(entry.NetFingerprint) == "" {
		return fmt.Errorf("%w: entry_id and net_fingerprint required", ErrInvalidStoreArgument)
	}
	_, err := ss.store.db.ExecContext(ctx, `
		INSERT INTO last_good_cache (entry_id, net_fingerprint, latency_ms, verified_at_unix) VALUES (?, ?, ?, ?)
		ON CONFLICT(entry_id, net_fingerprint) DO UPDATE SET latency_ms = excluded.latency_ms, verified_at_unix = excluded.verified_at_unix
	`, entry.EntryID, entry.NetFingerprint, entry.LatencyMs, entry.VerifiedAtUnix)
	return err
}

// UpsertGeoCache records Phase 2 exit geolocation for entry_id.
func (ss *SubscriptionStore) UpsertGeoCache(ctx context.Context, entry GeoCacheEntry) error {
	if strings.TrimSpace(entry.EntryID) == "" {
		return fmt.Errorf("%w: entry_id required", ErrInvalidStoreArgument)
	}
	tx, err := ss.store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, `
		INSERT INTO geo_cache (entry_id, exit_ip, country_code, updated_at_unix) VALUES (?, ?, ?, ?)
		ON CONFLICT(entry_id) DO UPDATE SET exit_ip = excluded.exit_ip, country_code = excluded.country_code, updated_at_unix = excluded.updated_at_unix
	`, entry.EntryID, entry.ExitIP, entry.CountryCode, entry.UpdatedAtUnix); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE servers SET exit_ip = ?, geo_country_code = ? WHERE entry_id = ?`, entry.ExitIP, entry.CountryCode, entry.EntryID); err != nil {
		return err
	}
	return tx.Commit()
}

// GetServer retrieves a single server entry and its associated caches.
func (ss *SubscriptionStore) GetServer(ctx context.Context, entryID string) (*StoredServer, error) {
	rows, err := ss.queryServers(ctx, `WHERE entry_id = ?`, []any{entryID})
	if err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, ErrNotFound
	}
	return &rows[0], nil
}

// ListServers lists servers for a subscription with optional favorite and substring filters.
func (ss *SubscriptionStore) ListServers(ctx context.Context, subID string, favoritesOnly bool, query string) ([]StoredServer, error) {
	var clauses []string
	var args []any
	if strings.TrimSpace(subID) != "" {
		clauses = append(clauses, "subscription_id = ?")
		args = append(args, subID)
	}
	if favoritesOnly {
		clauses = append(clauses, "is_favorite = 1")
	}
	if q := strings.TrimSpace(query); q != "" {
		clauses = append(clauses, "(LOWER(remarks) LIKE ? OR LOWER(description) LIKE ? OR LOWER(country_code) LIKE ?)")
		pat := "%" + strings.ToLower(q) + "%"
		args = append(args, pat, pat, pat)
	}
	where := ""
	if len(clauses) > 0 {
		where = "WHERE " + strings.Join(clauses, " AND ")
	}
	return ss.queryServers(ctx, where+" ORDER BY sort_order ASC, entry_id ASC", args)
}

// GetRoutingRuleSet loads a deduplicated provider routing rule set by its SHA-256 hash.
func (ss *SubscriptionStore) GetRoutingRuleSet(ctx context.Context, ruleHash string) (*subscription.RoutingRuleSet, error) {
	var rs subscription.RoutingRuleSet
	var raw string
	err := ss.store.db.QueryRowContext(ctx, `SELECT rule_hash, rules_json, rule_count FROM routing_rule_sets WHERE rule_hash = ?`, ruleHash).Scan(&rs.Hash, &raw, &rs.RuleCount)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	rs.RawJSON = json.RawMessage(raw)
	return &rs, nil
}

func (ss *SubscriptionStore) queryServers(ctx context.Context, suffix string, args []any) ([]StoredServer, error) {
	rows, err := ss.store.db.QueryContext(ctx, `
		SELECT entry_id, subscription_id, sort_order, remarks, description, country_code, server_class,
			node_count, nodes_json, balancer_tags_json, routing_rule_hash, dns_raw, raw_json,
			is_favorite, is_last_used, latency_ms, ping_cached_at_unix, exit_ip, geo_country_code,
			quarantine_until_unix, active_outbound_tag, is_manual, secret_ref, host, port, transport, sni
		FROM servers `+suffix, args...)
	if err != nil {
		return nil, fmt.Errorf("store: query servers: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var out []StoredServer
	for rows.Next() {
		var (
			s                                         StoredServer
			classEnum                                 int32
			nodesJSON, balancerTagsJSON, dnsRaw, rawJ string
			isFav, isLastUsed, isManual               int
		)
		if err := rows.Scan(
			&s.EntryID, &s.SubscriptionID, &s.SortOrder, &s.Remarks, &s.Description, &s.CountryCode, &classEnum,
			&s.NodeCount, &nodesJSON, &balancerTagsJSON, &s.RoutingRuleHash, &dnsRaw, &rawJ,
			&isFav, &isLastUsed, &s.LatencyMs, &s.PingCachedAtUnix, &s.ExitIP, &s.GeoCountryCode,
			&s.QuarantineUntilUnix, &s.ActiveOutboundTag, &isManual, &s.SecretRef, &s.Host, &s.Port, &s.Transport, &s.SNI,
		); err != nil {
			return nil, fmt.Errorf("store: scan server: %w", err)
		}
		s.Class = serverClassFromProto(enginev1.ServerClass(classEnum))
		s.IsFavorite, s.IsLastUsed = isFav != 0, isLastUsed != 0
		s.IsManual = isManual != 0
		if s.IsManual {
			s.Nodes = []subscription.NodeInfo{{Tag: "proxy", Protocol: "vless", Address: s.Host, Port: s.Port, Transport: s.Transport, SNI: s.SNI}}
		}
		s.DNSRaw, s.RawJSON = json.RawMessage(dnsRaw), json.RawMessage(rawJ)
		if !s.IsManual {
			_ = json.Unmarshal([]byte(nodesJSON), &s.Nodes)
		}
		_ = json.Unmarshal([]byte(balancerTagsJSON), &s.BalancerTags)
		s.LastGoodCache = make(map[string]LastGoodEntry)
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	for i := range out {
		if out[i].LastGoodCache, err = ss.loadLastGood(ctx, out[i].EntryID); err != nil {
			return nil, err
		}
		if out[i].GeoCache, err = ss.loadGeoCache(ctx, out[i].EntryID); err != nil {
			return nil, err
		}
	}
	return out, nil
}

func (ss *SubscriptionStore) loadLastGood(ctx context.Context, entryID string) (map[string]LastGoodEntry, error) {
	rows, err := ss.store.db.QueryContext(ctx, `SELECT entry_id, net_fingerprint, latency_ms, verified_at_unix FROM last_good_cache WHERE entry_id = ?`, entryID)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	m := make(map[string]LastGoodEntry)
	for rows.Next() {
		var e LastGoodEntry
		if err := rows.Scan(&e.EntryID, &e.NetFingerprint, &e.LatencyMs, &e.VerifiedAtUnix); err != nil {
			return nil, err
		}
		m[e.NetFingerprint] = e
	}
	return m, rows.Err()
}

func (ss *SubscriptionStore) loadGeoCache(ctx context.Context, entryID string) (*GeoCacheEntry, error) {
	var g GeoCacheEntry
	err := ss.store.db.QueryRowContext(ctx, `SELECT entry_id, exit_ip, country_code, updated_at_unix FROM geo_cache WHERE entry_id = ?`, entryID).
		Scan(&g.EntryID, &g.ExitIP, &g.CountryCode, &g.UpdatedAtUnix)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &g, nil
}

func subscriptionHasNonStubServers(ctx context.Context, tx *sql.Tx, subID string) (bool, error) {
	var exists int
	err := tx.QueryRowContext(ctx,
		`SELECT EXISTS(SELECT 1 FROM servers WHERE subscription_id = ? AND server_class != ?)`,
		subID, int32(enginev1.ServerClass_SERVER_CLASS_STUB),
	).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("store: check existing non-stub servers for %q: %w", subID, err)
	}
	return exists == 1, nil
}

func isAssessmentOnlyResponse(parsed *subscription.ParsedSubscription) bool {
	a := parsed.HTTPAssessment
	if a.StatusCode != 0 && (a.StatusCode < 200 || a.StatusCode >= 300) {
		return true
	}
	return a.IsAttention && len(parsed.Entries) == 0
}

func mergeStoredFromParsed(sub StoredSubscription, parsed *subscription.ParsedSubscription) StoredSubscription {
	out := sub
	if parsed.Metadata.ProfileTitle != "" {
		out.Title = parsed.Metadata.ProfileTitle
	}
	out.UploadBytes, out.DownloadBytes, out.TotalBytes = parsed.Metadata.Userinfo.UploadBytes, parsed.Metadata.Userinfo.DownloadBytes, parsed.Metadata.Userinfo.TotalBytes
	out.ExpireUnix, out.ServerNowUnix = parsed.Metadata.Userinfo.ExpireUnix, parsed.Expiry.ServerNowUnix
	out.IsExpired, out.RemainingSeconds = parsed.Expiry.IsExpired, parsed.Expiry.RemainingSeconds
	out.DaysRemaining, out.HoursRemaining = parsed.Expiry.DaysRemaining, parsed.Expiry.HoursRemaining
	out.IsUnlimited, out.IsQuotaExceeded = parsed.Expiry.IsUnlimited, parsed.Expiry.IsQuotaExceeded
	out.UsagePercent, out.ShowRenewButton = parsed.Expiry.UsagePercent, parsed.Expiry.ShowRenewButton
	out.ExpireButtonLink, out.ProfileWebPageURL, out.SupportURL = parsed.Metadata.SubExpireButtonLink, parsed.Metadata.ProfileWebPageURL, parsed.Metadata.SupportURL
	out.UpdateIntervalHours = parsed.Metadata.UpdateIntervalHours
	out.AnnounceText, out.AnnounceSHA256, out.AnnounceURL = parsed.Metadata.AnnounceText, parsed.Metadata.AnnounceSHA256, parsed.Metadata.AnnounceURL
	out.AlwaysHwidEnabled, out.ProviderAppMode = parsed.Metadata.AlwaysHwidEnabled, parsed.Metadata.ProviderAppMode
	out.ProviderAppList = append([]string(nil), parsed.Metadata.ProviderAppList...)
	out.AutoconnectEnabled, out.AutoconnectType, out.NoLimitXhttp = parsed.Metadata.AutoconnectEnabled, parsed.Metadata.AutoconnectType, parsed.Metadata.NoLimitXhttp
	out.HwidActive, out.HwidLimit = parsed.HTTPAssessment.HwidActive, parsed.HTTPAssessment.HwidLimit
	out.HwidMaxDevicesReached, out.HwidNotSupported = parsed.HTTPAssessment.HwidMaxDevicesReached, parsed.HTTPAssessment.HwidNotSupported
	out.LastHTTPStatus = uint32(parsed.HTTPAssessment.StatusCode)
	out.IsStub = !parsed.HTTPAssessment.HwidMaxDevicesReached && (parsed.HasOnlyStubs || parsed.HTTPAssessment.ReasonCode == enginev1.ReasonCode_REASON_CODE_SUB_STUB)
	if out.LastUpdatedUnix == 0 {
		if parsed.Expiry.ServerNowUnix > 0 {
			out.LastUpdatedUnix = parsed.Expiry.ServerNowUnix
		} else {
			out.LastUpdatedUnix = time.Now().Unix()
		}
	}
	return out
}

func execOneRow(ctx context.Context, db *sql.DB, query string, args ...any) error {
	res, err := db.ExecContext(ctx, query, args...)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func serverClassFromProto(c enginev1.ServerClass) subscription.ServerClass {
	switch c {
	case enginev1.ServerClass_SERVER_CLASS_POOL:
		return subscription.ClassPool
	case enginev1.ServerClass_SERVER_CLASS_STUB:
		return subscription.ClassStub
	default:
		return subscription.ClassSingle
	}
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nonNilSlice[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}
