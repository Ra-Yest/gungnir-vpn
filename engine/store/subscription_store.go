package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
	"github.com/Ra-Yest/gungnir-vpn/engine/subscription"
)

// SaveSubscription persists a ParsedSubscription into SQLite while storing all raw
// secrets (subscription URL/token, Age secret key, and entry Xray configs with UUID/pbk)
// exclusively in the SecretVault and deduplicating routing rules by SHA-256 hash.
func (s *Store) SaveSubscription(ctx context.Context, parsed *subscription.ParsedSubscription, sourceURL, ageSecretKey string) error {
	if parsed == nil {
		return errors.New("store: parsed subscription is nil")
	}
	sub := parsed.Subscription
	if sub.ID == "" {
		return errors.New("store: subscription id is empty")
	}

	urlRef := ""
	if sourceURL != "" {
		ref, err := s.vault.Put(ctx, "sub:"+sub.ID+":url", []byte(sourceURL))
		if err != nil {
			return fmt.Errorf("vault put source url: %w", err)
		}
		urlRef = ref
	}

	ageKeyRef := ""
	if ageSecretKey != "" {
		ref, err := s.vault.Put(ctx, "sub:"+sub.ID+":age_key", []byte(ageSecretKey))
		if err != nil {
			return fmt.Errorf("vault put age key: %w", err)
		}
		ageKeyRef = ref
	}

	entryConfigRefs := make(map[string]string, len(parsed.Entries))
	for _, pe := range parsed.Entries {
		sanitizedBlob, err := stripRoutingRulesForVault(pe)
		if err != nil {
			return fmt.Errorf("prepare entry %s config: %w", pe.Entry.ID, err)
		}
		ref, err := s.vault.Put(ctx, "entry:"+pe.Entry.ID+":config", sanitizedBlob)
		if err != nil {
			return fmt.Errorf("vault put entry %s config: %w", pe.Entry.ID, err)
		}
		entryConfigRefs[pe.Entry.ID] = ref
	}

	userInfoJSON := ""
	if sub.UserInfo != nil {
		b, err := json.Marshal(sub.UserInfo)
		if err != nil {
			return fmt.Errorf("marshal userInfo: %w", err)
		}
		userInfoJSON = string(b)
	}

	appListBytes, err := json.Marshal(nonNilStrings(sub.ProviderAppList))
	if err != nil {
		return fmt.Errorf("marshal providerAppList: %w", err)
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("begin save subscription tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var lastUpdated any
	if sub.LastUpdatedAtUnix != nil {
		lastUpdated = *sub.LastUpdatedAtUnix
	}

	_, err = tx.ExecContext(ctx, `
INSERT INTO subscriptions (
	id, title, url_secret_ref, age_key_secret_ref,
	update_interval_hours, last_updated_at_unix, user_info_json,
	announce, announce_hash, sub_expire_enabled, expire_button_link,
	support_url, profile_web_page_url, always_hwid_enabled,
	provider_app_mode, provider_app_list_json,
	autoconnect_enabled, autoconnect_type, no_limit_xhttp,
	routing_enabled, color_profile, provider_id, body_sha256
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)
ON CONFLICT(id) DO UPDATE SET
	title = excluded.title,
	url_secret_ref = excluded.url_secret_ref,
	age_key_secret_ref = CASE WHEN excluded.age_key_secret_ref <> '' THEN excluded.age_key_secret_ref ELSE subscriptions.age_key_secret_ref END,
	update_interval_hours = excluded.update_interval_hours,
	last_updated_at_unix = excluded.last_updated_at_unix,
	user_info_json = excluded.user_info_json,
	announce = excluded.announce,
	announce_hash = excluded.announce_hash,
	sub_expire_enabled = excluded.sub_expire_enabled,
	expire_button_link = excluded.expire_button_link,
	support_url = excluded.support_url,
	profile_web_page_url = excluded.profile_web_page_url,
	always_hwid_enabled = excluded.always_hwid_enabled,
	provider_app_mode = excluded.provider_app_mode,
	provider_app_list_json = excluded.provider_app_list_json,
	autoconnect_enabled = excluded.autoconnect_enabled,
	autoconnect_type = excluded.autoconnect_type,
	no_limit_xhttp = excluded.no_limit_xhttp,
	routing_enabled = excluded.routing_enabled,
	color_profile = excluded.color_profile,
	provider_id = excluded.provider_id,
	body_sha256 = excluded.body_sha256
`,
		sub.ID, sub.Title, urlRef, ageKeyRef,
		sub.UpdateIntervalHours, lastUpdated, userInfoJSON,
		sub.Announce, sub.AnnounceHash, boolToInt(sub.SubExpireEnabled), sub.ExpireButtonLink,
		sub.SupportURL, sub.ProfileWebPageURL, boolToInt(sub.AlwaysHWIDEnabled),
		string(sub.ProviderAppMode), string(appListBytes),
		boolToInt(sub.AutoconnectEnabled), string(sub.AutoconnectType), boolToInt(sub.NoLimitXHTTP),
		boolToInt(sub.RoutingEnabled), sub.ColorProfile, sub.ProviderID, parsed.BodySHA256,
	)
	if err != nil {
		return fmt.Errorf("upsert subscription: %w", err)
	}

	nowUnix := time.Now().Unix()
	for _, rule := range parsed.RoutingRules {
		if _, err := tx.ExecContext(ctx, `
INSERT INTO routing_rules (rule_hash, rule_json, created_at_unix)
VALUES (?, ?, ?)
ON CONFLICT(rule_hash) DO NOTHING`,
			rule.Hash, string(rule.RawJSON), nowUnix,
		); err != nil {
			return fmt.Errorf("insert routing rule %s: %w", rule.Hash, err)
		}
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM server_entries WHERE subscription_id = ?`, sub.ID); err != nil {
		return fmt.Errorf("clear previous server entries: %w", err)
	}

	for idx, pe := range parsed.Entries {
		e := pe.Entry
		tagsJSON, err := json.Marshal(nonNilStrings(e.NetworkTags))
		if err != nil {
			return fmt.Errorf("marshal networkTags: %w", err)
		}
		exitGeoJSON := ""
		if e.ExitGeo != nil {
			b, err := json.Marshal(e.ExitGeo)
			if err != nil {
				return fmt.Errorf("marshal exitGeo: %w", err)
			}
			exitGeoJSON = string(b)
		}

		if _, err := tx.ExecContext(ctx, `
INSERT INTO server_entries (
	id, subscription_id, kind, remarks, description,
	country_flag, country_code, protocol, transport,
	latency_ms, latency_updated_at_unix, network_tags_json,
	favorite, last_used_at_unix, active_node_tag,
	exit_geo_json, stub_reason, config_secret_ref, sort_order
) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			e.ID, sub.ID, string(e.Kind), e.Remarks, e.Description,
			e.CountryFlag, e.CountryCode, e.Protocol, e.Transport,
			nullInt64Ptr(e.LatencyMs), nullInt64Ptr(e.LatencyUpdatedAtUnix), string(tagsJSON),
			boolToInt(e.Favorite), nullInt64Ptr(e.LastUsedAtUnix), e.ActiveNodeTag,
			exitGeoJSON, e.StubReason, entryConfigRefs[e.ID], idx,
		); err != nil {
			return fmt.Errorf("insert server entry %s: %w", e.ID, err)
		}

		for seq, ruleHash := range pe.RuleHashes {
			if _, err := tx.ExecContext(ctx, `
INSERT INTO entry_routing_rules (entry_id, seq, rule_hash)
VALUES (?, ?, ?)`,
				e.ID, seq, ruleHash,
			); err != nil {
				return fmt.Errorf("link routing rule %s for entry %s: %w", ruleHash, e.ID, err)
			}
		}
	}

	if err := tx.Commit(); err != nil {
		return fmt.Errorf("commit save subscription: %w", err)
	}
	return nil
}

// ListSubscriptions loads all persisted subscriptions and their ServerEntry lists.
func (s *Store) ListSubscriptions(ctx context.Context) ([]rpc.Subscription, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT
	id, title, update_interval_hours, last_updated_at_unix, user_info_json,
	announce, announce_hash, sub_expire_enabled, expire_button_link,
	support_url, profile_web_page_url, always_hwid_enabled,
	provider_app_mode, provider_app_list_json,
	autoconnect_enabled, autoconnect_type, no_limit_xhttp,
	routing_enabled, color_profile, provider_id
FROM subscriptions
ORDER BY sort_order ASC, rowid ASC`)
	if err != nil {
		return nil, fmt.Errorf("query subscriptions: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var subs []rpc.Subscription
	for rows.Next() {
		var (
			sub          rpc.Subscription
			lastUpdated  sql.NullInt64
			userInfoJSON string
			subExpire    int
			alwaysHWID   int
			appMode      string
			appListJSON  string
			autoconnect  int
			acType       string
			noLimitXHTTP int
			routingEn    int
		)
		if err := rows.Scan(
			&sub.ID, &sub.Title, &sub.UpdateIntervalHours, &lastUpdated, &userInfoJSON,
			&sub.Announce, &sub.AnnounceHash, &subExpire, &sub.ExpireButtonLink,
			&sub.SupportURL, &sub.ProfileWebPageURL, &alwaysHWID,
			&appMode, &appListJSON,
			&autoconnect, &acType, &noLimitXHTTP,
			&routingEn, &sub.ColorProfile, &sub.ProviderID,
		); err != nil {
			return nil, fmt.Errorf("scan subscription: %w", err)
		}
		if lastUpdated.Valid {
			v := lastUpdated.Int64
			sub.LastUpdatedAtUnix = &v
		}
		if userInfoJSON != "" {
			var ui rpc.UserInfo
			if err := json.Unmarshal([]byte(userInfoJSON), &ui); err != nil {
				return nil, fmt.Errorf("unmarshal userInfo for %s: %w", sub.ID, err)
			}
			sub.UserInfo = &ui
		}
		sub.SubExpireEnabled = subExpire != 0
		sub.AlwaysHWIDEnabled = alwaysHWID != 0
		sub.ProviderAppMode = rpc.PerAppProxyMode(appMode)
		if appListJSON != "" && appListJSON != "[]" {
			_ = json.Unmarshal([]byte(appListJSON), &sub.ProviderAppList)
		}
		sub.AutoconnectEnabled = autoconnect != 0
		sub.AutoconnectType = rpc.AutoconnectType(acType)
		sub.NoLimitXHTTP = noLimitXHTTP != 0
		sub.RoutingEnabled = routingEn != 0
		sub.Entries = []rpc.ServerEntry{}
		subs = append(subs, sub)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate subscriptions: %w", err)
	}
	_ = rows.Close()

	for i := range subs {
		entries, err := s.listEntriesForSubscription(ctx, subs[i].ID)
		if err != nil {
			return nil, err
		}
		subs[i].Entries = entries
	}
	return subs, nil
}

func (s *Store) listEntriesForSubscription(ctx context.Context, subID string) ([]rpc.ServerEntry, error) {
	rows, err := s.db.QueryContext(ctx, `
SELECT
	id, subscription_id, kind, remarks, description,
	country_flag, country_code, protocol, transport,
	latency_ms, latency_updated_at_unix, network_tags_json,
	favorite, last_used_at_unix, active_node_tag,
	exit_geo_json, stub_reason
FROM server_entries
WHERE subscription_id = ?
ORDER BY sort_order ASC, rowid ASC`, subID)
	if err != nil {
		return nil, fmt.Errorf("query entries for %s: %w", subID, err)
	}
	defer func() { _ = rows.Close() }()

	entries := make([]rpc.ServerEntry, 0)
	for rows.Next() {
		var (
			e               rpc.ServerEntry
			kind            string
			latencyMs       sql.NullInt64
			latencyUpdated  sql.NullInt64
			networkTagsJSON string
			favorite        int
			lastUsed        sql.NullInt64
			exitGeoJSON     string
		)
		if err := rows.Scan(
			&e.ID, &e.SubscriptionID, &kind, &e.Remarks, &e.Description,
			&e.CountryFlag, &e.CountryCode, &e.Protocol, &e.Transport,
			&latencyMs, &latencyUpdated, &networkTagsJSON,
			&favorite, &lastUsed, &e.ActiveNodeTag,
			&exitGeoJSON, &e.StubReason,
		); err != nil {
			return nil, fmt.Errorf("scan server entry: %w", err)
		}
		e.Kind = rpc.ServerEntryKind(kind)
		e.LatencyMs = nullInt64ToPtr(latencyMs)
		e.LatencyUpdatedAtUnix = nullInt64ToPtr(latencyUpdated)
		if networkTagsJSON != "" && networkTagsJSON != "[]" {
			_ = json.Unmarshal([]byte(networkTagsJSON), &e.NetworkTags)
		}
		e.Favorite = favorite != 0
		e.LastUsedAtUnix = nullInt64ToPtr(lastUsed)
		if exitGeoJSON != "" {
			var eg rpc.ExitGeo
			if err := json.Unmarshal([]byte(exitGeoJSON), &eg); err == nil {
				e.ExitGeo = &eg
			}
		}
		entries = append(entries, e)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterate server entries: %w", err)
	}
	return entries, nil
}

// GetSubscriptionSecrets resolves the subscription URL and Age secret key from SecretVault
// using the references stored in SQLite.
func (s *Store) GetSubscriptionSecrets(ctx context.Context, subscriptionID string) (sourceURL string, ageSecretKey string, err error) {
	var urlRef, ageRef string
	err = s.db.QueryRowContext(ctx,
		`SELECT url_secret_ref, age_key_secret_ref FROM subscriptions WHERE id = ?`,
		subscriptionID,
	).Scan(&urlRef, &ageRef)
	if err != nil {
		return "", "", err
	}
	if urlRef != "" {
		rawURL, err := s.vault.Get(ctx, urlRef)
		if err != nil {
			return "", "", fmt.Errorf("resolve url secret ref: %w", err)
		}
		sourceURL = string(rawURL)
	}
	if ageRef != "" {
		rawAge, err := s.vault.Get(ctx, ageRef)
		if err != nil {
			return "", "", fmt.Errorf("resolve age key secret ref: %w", err)
		}
		ageSecretKey = string(rawAge)
	}
	return sourceURL, ageSecretKey, nil
}

// LoadEntryConfig reconstructs the generic Xray JSON config tree for entryID by resolving
// its SecretVault config reference and re-attaching deduplicated routing rules from SQLite.
func (s *Store) LoadEntryConfig(ctx context.Context, entryID string) (map[string]any, error) {
	var configRef string
	if err := s.db.QueryRowContext(ctx,
		`SELECT config_secret_ref FROM server_entries WHERE id = ?`,
		entryID,
	).Scan(&configRef); err != nil {
		return nil, err
	}

	rawCfg, err := s.vault.Get(ctx, configRef)
	if err != nil {
		return nil, fmt.Errorf("resolve entry config ref: %w", err)
	}
	var cfg map[string]any
	if err := json.Unmarshal(rawCfg, &cfg); err != nil {
		return nil, fmt.Errorf("unmarshal entry config: %w", err)
	}

	rows, err := s.db.QueryContext(ctx, `
SELECT r.rule_json
FROM entry_routing_rules er
JOIN routing_rules r ON r.rule_hash = er.rule_hash
WHERE er.entry_id = ?
ORDER BY er.seq ASC`, entryID)
	if err != nil {
		return nil, fmt.Errorf("query entry routing rules: %w", err)
	}
	defer func() { _ = rows.Close() }()

	var rules []any
	for rows.Next() {
		var ruleJSON string
		if err := rows.Scan(&ruleJSON); err != nil {
			return nil, err
		}
		var rule any
		if err := json.Unmarshal([]byte(ruleJSON), &rule); err != nil {
			return nil, fmt.Errorf("unmarshal routing rule: %w", err)
		}
		rules = append(rules, rule)
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}

	if len(rules) > 0 {
		routing, ok := cfg["routing"].(map[string]any)
		if !ok || routing == nil {
			routing = make(map[string]any)
			cfg["routing"] = routing
		}
		routing["rules"] = rules
	}
	return cfg, nil
}

// CountUniqueRoutingRules returns the number of deduplicated routing rules in SQLite.
func (s *Store) CountUniqueRoutingRules(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM routing_rules`).Scan(&n)
	return n, err
}

// CountEntryRuleLinks returns the total number of entry-to-rule references in SQLite.
func (s *Store) CountEntryRuleLinks(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*) FROM entry_routing_rules`).Scan(&n)
	return n, err
}

func stripRoutingRulesForVault(pe subscription.ParsedEntry) ([]byte, error) {
	if len(pe.RuleHashes) == 0 {
		if len(pe.RawJSON) > 0 {
			return pe.RawJSON, nil
		}
		return json.Marshal(pe.RawConfig)
	}
	clone := make(map[string]any, len(pe.RawConfig))
	for k, v := range pe.RawConfig {
		if k == "routing" {
			if routingMap, ok := v.(map[string]any); ok && routingMap != nil {
				rClone := make(map[string]any, len(routingMap))
				for rk, rv := range routingMap {
					if rk == "rules" {
						continue
					}
					rClone[rk] = rv
				}
				clone["routing"] = rClone
				continue
			}
		}
		clone[k] = v
	}
	return json.Marshal(clone)
}

func boolToInt(b bool) int {
	if b {
		return 1
	}
	return 0
}

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

func nullInt64Ptr(p *int64) any {
	if p == nil {
		return nil
	}
	return *p
}

func nullInt64ToPtr(v sql.NullInt64) *int64 {
	if !v.Valid {
		return nil
	}
	n := v.Int64
	return &n
}
