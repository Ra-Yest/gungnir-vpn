package orchestrator

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/netip"
	"path"
	"regexp"
	"strings"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

const defaultTimelineRingCapacity = 256

// DefaultSettings returns canonical v1.0 settings aligned with TDD v3.5 Section 6.5.7.
func DefaultSettings() *enginev1.Settings {
	return &enginev1.Settings{
		DefaultMode:             enginev1.ConnectionMode_CONNECTION_MODE_VPN,
		TransportMode:           enginev1.TransportMode_TRANSPORT_MODE_TUN,
		MinimizeToTray:          true,
		GlobalHotkey:            "Ctrl+Alt+V",
		WatchdogProfile:         enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_AUTO,
		Ipv6Policy:              enginev1.Ipv6Policy_IPV6_POLICY_BLOCK,
		AutoUpdateIntervalHours: 12,
		Mtu:                     patcher.DefaultTunMTU,
		Rules: &enginev1.RulesConfig{
			Mode:                  enginev1.RulesMode_RULES_MODE_USE_PROVIDER,
			AppPolicy:             enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_ALL_VIA_VPN,
			DirectRuPresetEnabled: true,
		},
	}
}

func normalizeEnum[E ~int32](v E, names map[int32]string, fallback E) E {
	if _, ok := names[int32(v)]; !ok {
		return fallback
	}
	return v
}

func normalizeRulesEnums(rules *enginev1.RulesConfig) {
	if rules == nil {
		return
	}
	rules.Mode = normalizeEnum(rules.Mode, enginev1.RulesMode_name, enginev1.RulesMode_RULES_MODE_UNSPECIFIED)
	rules.AppPolicy = normalizeEnum(rules.AppPolicy, enginev1.AppRoutingPolicy_name, enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_UNSPECIFIED)
	for _, dr := range rules.DomainRules {
		if dr != nil {
			dr.Action = normalizeEnum(dr.Action, enginev1.DomainRuleAction_name, enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_UNSPECIFIED)
		}
	}
}

func cloneSettings(s *enginev1.Settings) *enginev1.Settings {
	if s == nil {
		return DefaultSettings()
	}
	cp, _ := proto.Clone(s).(*enginev1.Settings)
	if cp == nil {
		return DefaultSettings()
	}
	if cp.TransportMode != enginev1.TransportMode_TRANSPORT_MODE_SYSTEM_PROXY {
		cp.TransportMode = enginev1.TransportMode_TRANSPORT_MODE_TUN
	}
	cp.DefaultMode = normalizeEnum(cp.DefaultMode, enginev1.ConnectionMode_name, enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED)
	if cp.DefaultMode == enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED {
		cp.DefaultMode = enginev1.ConnectionMode_CONNECTION_MODE_VPN
	}
	cp.WatchdogProfile = normalizeEnum(cp.WatchdogProfile, enginev1.WatchdogPowerProfile_name, enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_UNSPECIFIED)
	cp.Ipv6Policy = normalizeEnum(cp.Ipv6Policy, enginev1.Ipv6Policy_name, enginev1.Ipv6Policy_IPV6_POLICY_UNSPECIFIED)
	if cp.Mtu == 0 {
		cp.Mtu = patcher.DefaultTunMTU
	}
	if cp.Rules == nil {
		cp.Rules = &enginev1.RulesConfig{
			Mode:      enginev1.RulesMode_RULES_MODE_USE_PROVIDER,
			AppPolicy: enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_ALL_VIA_VPN,
		}
	} else {
		normalizeRulesEnums(cp.Rules)
	}
	return cp
}

type persistedSession struct {
	ActiveSubscriptionID string
	ActiveEntryID        string
	ActiveMode           enginev1.ConnectionMode
	Settings             *enginev1.Settings
}

func loadSessionState(ctx context.Context, st *store.Store) (*persistedSession, error) {
	if st == nil {
		return &persistedSession{
			ActiveMode: enginev1.ConnectionMode_CONNECTION_MODE_VPN,
			Settings:   DefaultSettings(),
		}, nil
	}
	var (
		subID, entryID, settingsJSON string
		modeInt                      int32
	)
	err := st.DB().QueryRowContext(ctx, `
		SELECT active_subscription_id, active_entry_id, active_mode, settings_json
		FROM session_state WHERE id = 1
	`).Scan(&subID, &entryID, &modeInt, &settingsJSON)
	if errors.Is(err, sql.ErrNoRows) {
		return &persistedSession{
			ActiveMode: enginev1.ConnectionMode_CONNECTION_MODE_VPN,
			Settings:   DefaultSettings(),
		}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("orchestrator: load session_state: %w", err)
	}

	settings := DefaultSettings()
	if trimmed := strings.TrimSpace(settingsJSON); trimmed != "" && trimmed != "{}" {
		var parsed enginev1.Settings
		if err := (protojson.UnmarshalOptions{DiscardUnknown: true}).Unmarshal([]byte(trimmed), &parsed); err == nil {
			settings = cloneSettings(&parsed)
		}
	}
	mode := normalizeEnum(enginev1.ConnectionMode(modeInt), enginev1.ConnectionMode_name, enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED)
	if mode == enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED {
		mode = settings.GetDefaultMode()
	}
	return &persistedSession{
		ActiveSubscriptionID: subID,
		ActiveEntryID:        entryID,
		ActiveMode:           mode,
		Settings:             settings,
	}, nil
}

func saveSessionState(ctx context.Context, st *store.Store, sess *persistedSession, now time.Time) error {
	if st == nil || sess == nil {
		return nil
	}
	activeMode := normalizeEnum(sess.ActiveMode, enginev1.ConnectionMode_name, enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED)
	settingsBytes, err := (protojson.MarshalOptions{UseProtoNames: true}).Marshal(cloneSettings(sess.Settings))
	if err != nil {
		return fmt.Errorf("orchestrator: marshal settings: %w", err)
	}
	_, err = st.DB().ExecContext(ctx, `
		INSERT INTO session_state (id, active_subscription_id, active_entry_id, active_mode, settings_json, updated_at_unix)
		VALUES (1, ?, ?, ?, ?, ?)
		ON CONFLICT(id) DO UPDATE SET
			active_subscription_id = excluded.active_subscription_id,
			active_entry_id = excluded.active_entry_id,
			active_mode = excluded.active_mode,
			settings_json = excluded.settings_json,
			updated_at_unix = excluded.updated_at_unix
	`, sess.ActiveSubscriptionID, sess.ActiveEntryID, int32(activeMode), string(settingsBytes), now.Unix())
	if err != nil {
		return fmt.Errorf("orchestrator: save session_state: %w", err)
	}
	return nil
}

func appendTimelineDB(ctx context.Context, st *store.Store, entry *enginev1.TimelineEntry) (uint64, error) {
	if st == nil || entry == nil {
		return 0, nil
	}
	res, err := st.DB().ExecContext(ctx, `
		INSERT INTO timeline (timestamp_unix_ms, from_state, to_state, reason_code, transition_id, summary)
		VALUES (?, ?, ?, ?, ?, ?)
	`, entry.TimestampUnixMs, int32(entry.FromState), int32(entry.ToState), int32(entry.ReasonCode), entry.TransitionId, entry.Summary)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	return uint64(id), nil
}

func queryTimelineDB(ctx context.Context, st *store.Store, limit uint32, beforeID uint64) ([]*enginev1.TimelineEntry, error) {
	if st == nil {
		return nil, nil
	}
	if limit == 0 || limit > 500 {
		limit = 50
	}
	var (
		rows *sql.Rows
		err  error
	)
	if beforeID > 0 {
		rows, err = st.DB().QueryContext(ctx, `
			SELECT id, timestamp_unix_ms, from_state, to_state, reason_code, transition_id, summary
			FROM timeline WHERE id < ? ORDER BY id DESC LIMIT ?
		`, beforeID, limit)
	} else {
		rows, err = st.DB().QueryContext(ctx, `
			SELECT id, timestamp_unix_ms, from_state, to_state, reason_code, transition_id, summary
			FROM timeline ORDER BY id DESC LIMIT ?
		`, limit)
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = rows.Close() }()

	var out []*enginev1.TimelineEntry
	for rows.Next() {
		var (
			id              uint64
			ts              int64
			fromS, toS, rsn int32
			trID, summary   string
		)
		if err := rows.Scan(&id, &ts, &fromS, &toS, &rsn, &trID, &summary); err != nil {
			return nil, err
		}
		out = append(out, &enginev1.TimelineEntry{
			Id:              id,
			TimestampUnixMs: ts,
			FromState:       enginev1.ConnectionState(fromS),
			ToState:         enginev1.ConnectionState(toS),
			ReasonCode:      enginev1.ReasonCode(rsn),
			TransitionId:    trID,
			Summary:         summary,
		})
	}
	return out, rows.Err()
}

func findLastGoodForFingerprint(ctx context.Context, st *store.Store, entryID, fingerprint string) (string, int32, bool) {
	if st == nil || strings.TrimSpace(fingerprint) == "" {
		return "", -1, false
	}
	if strings.TrimSpace(entryID) != "" {
		var lat int32
		err := st.DB().QueryRowContext(ctx, `
			SELECT latency_ms FROM last_good_cache
			WHERE entry_id = ? AND net_fingerprint = ?
		`, entryID, fingerprint).Scan(&lat)
		if err == nil {
			return entryID, lat, true
		}
		return "", -1, false
	}
	var (
		foundID string
		lat     int32
	)
	err := st.DB().QueryRowContext(ctx, `
		SELECT lg.entry_id, lg.latency_ms
		FROM last_good_cache lg
		JOIN servers s ON s.entry_id = lg.entry_id
		WHERE lg.net_fingerprint = ? AND s.server_class != ?
		ORDER BY s.is_last_used DESC, lg.verified_at_unix DESC
		LIMIT 1
	`, fingerprint, int32(enginev1.ServerClass_SERVER_CLASS_STUB)).Scan(&foundID, &lat)
	if err != nil {
		return "", -1, false
	}
	return foundID, lat, true
}

func findDefaultSubscriptionID(ctx context.Context, st *store.Store) (string, error) {
	if st == nil {
		return "", store.ErrNotFound
	}
	var id string
	err := st.DB().QueryRowContext(ctx, `SELECT id FROM subscriptions WHERE id != 'manual' ORDER BY last_updated_unix DESC, id ASC LIMIT 1`).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", store.ErrNotFound
	}
	return id, err
}

func markLastUsedServer(ctx context.Context, st *store.Store, subID, entryID string) error {
	if st == nil || entryID == "" {
		return nil
	}
	tx, err := st.DB().BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if subID != "" {
		if _, err := tx.ExecContext(ctx, `UPDATE servers SET is_last_used = 0 WHERE subscription_id = ?`, subID); err != nil {
			return err
		}
	}
	if _, err := tx.ExecContext(ctx, `UPDATE servers SET is_last_used = 1 WHERE entry_id = ?`, entryID); err != nil {
		return err
	}
	return tx.Commit()
}

func updateServerLatency(ctx context.Context, st *store.Store, entryID string, latencyMs int32, nowUnix int64) error {
	if st == nil || entryID == "" {
		return nil
	}
	_, err := st.DB().ExecContext(ctx, `
		UPDATE servers SET latency_ms = ?, ping_cached_at_unix = ? WHERE entry_id = ?
	`, latencyMs, nowUnix, entryID)
	return err
}

func updateServerQuarantine(ctx context.Context, st *store.Store, entryID string, untilUnix int64) error {
	if st == nil || entryID == "" {
		return nil
	}
	_, err := st.DB().ExecContext(ctx, `
		UPDATE servers SET quarantine_until_unix = ? WHERE entry_id = ?
	`, untilUnix, entryID)
	return err
}

func clearAllServerQuarantines(ctx context.Context, st *store.Store, subID string) error {
	if st == nil {
		return nil
	}
	if strings.TrimSpace(subID) != "" {
		_, err := st.DB().ExecContext(ctx, `UPDATE servers SET quarantine_until_unix = 0 WHERE subscription_id = ?`, subID)
		return err
	}
	_, err := st.DB().ExecContext(ctx, `UPDATE servers SET quarantine_until_unix = 0`)
	return err
}

func updateServerActiveTag(ctx context.Context, st *store.Store, entryID, tag string) error {
	if st == nil || entryID == "" {
		return nil
	}
	_, err := st.DB().ExecContext(ctx, `UPDATE servers SET active_outbound_tag = ? WHERE entry_id = ?`, tag, entryID)
	return err
}

type timelineRing struct {
	cap   int
	items []*enginev1.TimelineEntry
	seq   uint64
}

func newTimelineRing(capacity int) *timelineRing {
	if capacity <= 0 {
		capacity = defaultTimelineRingCapacity
	}
	return &timelineRing{cap: capacity}
}

func (r *timelineRing) push(entry *enginev1.TimelineEntry) *enginev1.TimelineEntry {
	if entry.Id == 0 {
		r.seq++
		entry.Id = r.seq
	} else if entry.Id > r.seq {
		r.seq = entry.Id
	}
	cp, _ := proto.Clone(entry).(*enginev1.TimelineEntry)
	if len(r.items) >= r.cap {
		copy(r.items, r.items[1:])
		r.items[len(r.items)-1] = cp
	} else {
		r.items = append(r.items, cp)
	}
	return cp
}

func (r *timelineRing) list(limit uint32, beforeID uint64) []*enginev1.TimelineEntry {
	if limit == 0 {
		limit = 50
	}
	var out []*enginev1.TimelineEntry
	for i := len(r.items) - 1; i >= 0; i-- {
		it := r.items[i]
		if beforeID > 0 && it.Id >= beforeID {
			continue
		}
		cp, _ := proto.Clone(it).(*enginev1.TimelineEntry)
		out = append(out, cp)
		if uint32(len(out)) >= limit {
			break
		}
	}
	return out
}

// evaluatePatchedRoute matches req against a patched Xray config's routing.rules.
// activeTargetTag optionally resolves a matched balancerTag to its currently active node tag.
func evaluatePatchedRoute(cfg map[string]any, req *enginev1.TestRouteRequest, activeTargetTag ...string) *enginev1.TestRouteResponse {
	if req == nil {
		return &enginev1.TestRouteResponse{}
	}
	var resolvedTarget string
	if len(activeTargetTag) > 0 {
		resolvedTarget = strings.TrimSpace(activeTargetTag[0])
	}

	outboundProtos := make(map[string]string)
	var firstTag string
	if outbounds, ok := cfg["outbounds"].([]any); ok {
		for i, item := range outbounds {
			ob, ok := item.(map[string]any)
			if !ok {
				continue
			}
			tag, _ := ob["tag"].(string)
			protoName, _ := ob["protocol"].(string)
			if tag != "" {
				outboundProtos[tag] = strings.ToLower(strings.TrimSpace(protoName))
				if i == 0 {
					firstTag = tag
				}
			}
		}
	}

	isViaVPN := func(tag string) bool {
		if tag == "" || tag == patcher.DefaultAPITag {
			return false
		}
		p := outboundProtos[tag]
		return p != "freedom" && p != "blackhole" && p != "dns"
	}

	if routing, ok := cfg["routing"].(map[string]any); ok {
		if rules, ok := routing["rules"].([]any); ok {
			for i, item := range rules {
				r, ok := item.(map[string]any)
				if !ok {
					continue
				}
				// TestRoute evaluates traffic entering from the TUN inbound; skip rules
				// scoped exclusively to non-TUN inbounds (e.g. api, dns-in, probe).
				if inTags := toStringSlice(r["inboundTag"]); len(inTags) > 0 && !containsFold(inTags, patcher.DefaultTunTag) {
					continue
				}
				matchedDesc, ok := matchRule(r, req)
				if !ok {
					continue
				}
				target, _ := r["outboundTag"].(string)
				bTag, _ := r["balancerTag"].(string)
				if target != "" {
					return &enginev1.TestRouteResponse{
						OutboundTag: target,
						MatchedRule: fmt.Sprintf("rule[%d]: %s", i, matchedDesc),
						Explanation: fmt.Sprintf("Matched routing rule #%d (%s) -> outbound %q", i, matchedDesc, target),
						ViaVpn:      isViaVPN(target),
					}
				}
				effective := bTag
				expl := fmt.Sprintf("Matched routing rule #%d (%s) -> balancer %q", i, matchedDesc, bTag)
				if resolvedTarget != "" && resolvedTarget != bTag {
					effective = resolvedTarget
					expl = fmt.Sprintf("Matched routing rule #%d (%s) -> balancer %q (active outbound %q)", i, matchedDesc, bTag, resolvedTarget)
				}
				return &enginev1.TestRouteResponse{
					OutboundTag: effective,
					MatchedRule: fmt.Sprintf("rule[%d]: %s", i, matchedDesc),
					Explanation: expl,
					ViaVpn:      isViaVPN(effective),
				}
			}
		}
	}

	defaultTag := firstTag
	if resolvedTarget != "" && outboundProtos[resolvedTarget] != "" {
		defaultTag = resolvedTarget
	}
	return &enginev1.TestRouteResponse{
		OutboundTag: defaultTag,
		MatchedRule: "default",
		Explanation: fmt.Sprintf("No explicit rule matched; routed to default outbound %q", defaultTag),
		ViaVpn:      isViaVPN(defaultTag),
	}
}

func matchRule(r map[string]any, req *enginev1.TestRouteRequest) (string, bool) {
	var reasons []string

	if portVal, hasPort := r["port"]; hasPort {
		if req.GetPort() == 0 || !matchPortSpec(portVal, req.GetPort()) {
			return "", false
		}
		reasons = append(reasons, fmt.Sprintf("port=%d", req.GetPort()))
	}

	if protos := toStringSlice(r["protocol"]); len(protos) > 0 {
		reqProto := strings.ToLower(strings.TrimSpace(req.GetProtocol()))
		if reqProto == "" || !containsFold(protos, reqProto) {
			return "", false
		}
		reasons = append(reasons, "protocol="+reqProto)
	}

	if procs := toStringSlice(r["process"]); len(procs) > 0 {
		reqProc := strings.TrimSpace(req.GetProcessName())
		if reqProc == "" || !matchProcessList(procs, reqProc) {
			return "", false
		}
		reasons = append(reasons, "process="+reqProc)
	}

	if domains := toStringSlice(r["domain"]); len(domains) > 0 {
		reqDom := strings.ToLower(strings.TrimSpace(req.GetDomain()))
		pat, ok := matchDomainList(domains, reqDom)
		if !ok {
			return "", false
		}
		reasons = append(reasons, "domain="+pat)
	}

	if ips := toStringSlice(r["ip"]); len(ips) > 0 {
		reqIP := strings.TrimSpace(req.GetIp())
		if reqIP == "" {
			if domAddr, err := netip.ParseAddr(strings.TrimSpace(req.GetDomain())); err == nil {
				reqIP = domAddr.String()
			}
		}
		pat, ok := matchIPList(ips, reqIP)
		if !ok {
			return "", false
		}
		reasons = append(reasons, "ip="+pat)
	}

	if len(reasons) == 0 {
		// Catch-all inbound rule (e.g. ONLY_SELECTED fallback).
		if inTags := toStringSlice(r["inboundTag"]); len(inTags) > 0 {
			return "inbound=" + strings.Join(inTags, ","), true
		}
		return "", false
	}
	return strings.Join(reasons, ", "), true
}

func matchPortSpec(portVal any, port uint32) bool {
	switch v := portVal.(type) {
	case float64:
		return uint32(v) == port
	case int:
		return uint32(v) == port
	case string:
		for _, part := range strings.Split(v, ",") {
			p := strings.TrimSpace(part)
			if p == fmt.Sprintf("%d", port) {
				return true
			}
			if loStr, hiStr, ok := strings.Cut(p, "-"); ok {
				var lo, hi uint32
				if _, err1 := fmt.Sscanf(loStr, "%d", &lo); err1 == nil {
					if _, err2 := fmt.Sscanf(hiStr, "%d", &hi); err2 == nil {
						if port >= lo && port <= hi {
							return true
						}
					}
				}
			}
		}
	}
	return false
}

func matchProcessList(procs []string, target string) bool {
	tLower := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(target), `\`, `/`))
	tBase := path.Base(tLower)
	for _, p := range procs {
		pLower := strings.ToLower(strings.ReplaceAll(strings.TrimSpace(p), `\`, `/`))
		if pLower == "" {
			continue
		}
		if tLower == pLower || tBase == pLower || strings.HasPrefix(tLower, strings.TrimSuffix(pLower, "/")+"/") {
			return true
		}
	}
	return false
}

func matchDomainList(patterns []string, domain string) (string, bool) {
	if domain == "" {
		return "", false
	}
	for _, raw := range patterns {
		p := strings.ToLower(strings.TrimSpace(raw))
		switch {
		case strings.HasPrefix(p, "full:"):
			if domain == strings.TrimPrefix(p, "full:") {
				return raw, true
			}
		case strings.HasPrefix(p, "domain:"):
			sfx := strings.TrimPrefix(p, "domain:")
			if domain == sfx || strings.HasSuffix(domain, "."+sfx) {
				return raw, true
			}
		case strings.HasPrefix(p, "keyword:"):
			if strings.Contains(domain, strings.TrimPrefix(p, "keyword:")) {
				return raw, true
			}
		case strings.HasPrefix(p, "regexp:"):
			if re, err := regexp.Compile(strings.TrimPrefix(p, "regexp:")); err == nil && re.MatchString(domain) {
				return raw, true
			}
		default:
			if domain == p || strings.Contains(domain, p) {
				return raw, true
			}
		}
	}
	return "", false
}

func matchIPList(patterns []string, rawIP string) (string, bool) {
	if rawIP == "" {
		return "", false
	}
	addr, err := netip.ParseAddr(rawIP)
	if err != nil {
		return "", false
	}
	addr = addr.Unmap()
	for _, raw := range patterns {
		p := strings.TrimSpace(raw)
		if strings.EqualFold(p, "geoip:private") {
			if addr.IsPrivate() || addr.IsLoopback() || addr.IsLinkLocalUnicast() || addr.IsLinkLocalMulticast() || addr.IsUnspecified() {
				return raw, true
			}
			continue
		}
		if pfx, err := netip.ParsePrefix(p); err == nil {
			if pfx.Contains(addr) {
				return raw, true
			}
			continue
		}
		if cand, err := netip.ParseAddr(p); err == nil && cand.Unmap() == addr {
			return raw, true
		}
	}
	return "", false
}

func toStringSlice(v any) []string {
	switch val := v.(type) {
	case []string:
		return val
	case []any:
		out := make([]string, 0, len(val))
		for _, item := range val {
			if s, ok := item.(string); ok {
				out = append(out, s)
			}
		}
		return out
	case string:
		if val == "" {
			return nil
		}
		return []string{val}
	default:
		return nil
	}
}

func containsFold(items []string, target string) bool {
	for _, it := range items {
		if strings.EqualFold(strings.TrimSpace(it), target) {
			return true
		}
	}
	return false
}
