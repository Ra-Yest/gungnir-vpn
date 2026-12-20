//go:build windows

package zapret

import (
	"context"
	"strings"
	"errors"
	"slices"
	"sort"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
)

const (
	maxZapretReserves              = 3
	maxZapretHistory               = 16
	defaultZapretReserveTTL        = 2 * time.Hour
	defaultZapretConfirmations     = 2
	defaultZapretConfirmRetryDelay = 1 * time.Second
)

type persistedReserve struct {
	StrategyID       string `json:"strategy_id"`
	Score            int32  `json:"score"`
	LatencyMs        int64  `json:"latency_ms"`
	VerifiedAtUnixMs int64  `json:"verified_at_unix_ms"`
	ExpiresAtUnixMs  int64  `json:"expires_at_unix_ms"`
}

type persistedQuarantine struct {
	StrategyID  string `json:"strategy_id"`
	Failures    int    `json:"failures"`
	UntilUnixMs int64  `json:"until_unix_ms"`
	Active      bool   `json:"active"`
	Reason      string `json:"reason,omitempty"`
}

type persistedHistoryRecord struct {
	TimestampUnixMs int64  `json:"timestamp_unix_ms"`
	Kind            int32  `json:"kind"`
	FromStrategyID  string `json:"from_strategy_id,omitempty"`
	ToStrategyID    string `json:"to_strategy_id,omitempty"`
	Reason          string `json:"reason,omitempty"`
	LatencyMs       int64  `json:"latency_ms,omitempty"`
}

func (m *Manager) effectiveReserveTTL() time.Duration {
	if m.cfg.ReserveTTL > 0 {
		return m.cfg.ReserveTTL
	}
	return defaultZapretReserveTTL
}

func (m *Manager) effectiveConfirmations() int {
	if m.cfg.HealthConfirmations > 0 {
		return m.cfg.HealthConfirmations
	}
	return defaultZapretHealthConfirmations()
}

func defaultZapretHealthConfirmations() int {
	return defaultZapretConfirmations
}

func (m *Manager) effectiveConfirmRetryDelay() time.Duration {
	if m.cfg.ConfirmRetryDelay < 0 {
		return 0
	}
	if m.cfg.ConfirmRetryDelay > 0 {
		return m.cfg.ConfirmRetryDelay
	}
	if m.cfg.StrategyProber != nil {
		return 0
	}
	return defaultZapretConfirmRetryDelay
}

func (m *Manager) effectiveQuarantineLadder() []time.Duration {
	if len(m.cfg.QuarantineBackoff) > 0 {
		return m.cfg.QuarantineBackoff
	}
	return orchestrator.DefaultTimers().QuarantineBackoff
}

// SetOnWatchdogUpdate registers a callback notified whenever Zapret watchdog
// telemetry (active strategy, reserves, check times, quarantine, history) changes.
func (m *Manager) SetOnWatchdogUpdate(fn func()) {
	m.mu.Lock()
	m.onWatchdogUpdate = fn
	m.mu.Unlock()
}

func (m *Manager) notifyWatchdogUpdate() {
	m.mu.Lock()
	fn := m.onWatchdogUpdate
	m.mu.Unlock()
	if fn != nil {
		fn()
	}
}

// WatchdogStatus returns a point-in-time snapshot of Zapret strategy watchdog
// telemetry suitable for additive inclusion in EngineStatus.Watchdog.
func (m *Manager) WatchdogStatus(now time.Time) *enginev1.ZapretWatchdogStatus {
	if now.IsZero() {
		now = m.cfg.Now()
	}
	m.syncCatalogIfNeeded()

	m.probeMu.Lock()
	monitoring := m.monitoring && !m.closed
	probing := m.activeDone != nil
	m.probeMu.Unlock()

	m.mu.Lock()
	defer m.mu.Unlock()
	return m.buildWatchdogStatusLocked(now, monitoring, probing)
}

func (m *Manager) buildWatchdogStatusLocked(now time.Time, monitoring, probing bool) *enginev1.ZapretWatchdogStatus {
	nowMs := now.UnixMilli()
	eligible, hadExpired, hadQuarantined := m.eligibleReservesLocked(now)

	reserves := make([]*enginev1.ZapretReserveStrategy, 0, len(eligible))
	for _, r := range eligible {
		reserves = append(reserves, &enginev1.ZapretReserveStrategy{
			StrategyId:       r.StrategyID,
			Score:            r.Score,
			LatencyMs:        r.LatencyMs,
			VerifiedAtUnixMs: r.VerifiedAtUnixMs,
			ExpiresAtUnixMs:  r.ExpiresAtUnixMs,
		})
	}

	var expiresAtMs int64
	if len(reserves) > 0 {
		expiresAtMs = reserves[0].GetExpiresAtUnixMs()
	} else if m.state.ReserveUpdatedMs > 0 && m.state.ReserveTTLMs > 0 {
		expiresAtMs = m.state.ReserveUpdatedMs + m.state.ReserveTTLMs
	}

	ttlMs := m.state.ReserveTTLMs
	if ttlMs <= 0 {
		ttlMs = m.effectiveReserveTTL().Milliseconds()
	}

	var unavailReason enginev1.ZapretReserveUnavailableReason
	switch {
	case len(reserves) > 0:
		unavailReason = enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_UNSPECIFIED
	case !monitoring:
		unavailReason = enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_INACTIVE
	case probing:
		unavailReason = enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_PROBING
	case m.state.ManualMode:
		unavailReason = enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_MANUAL_MODE
	case hadExpired:
		unavailReason = enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_EXPIRED
	case hadQuarantined:
		unavailReason = enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_QUARANTINED
	case m.state.LastAutoProbeMs == 0 && m.state.ReserveUpdatedMs == 0:
		unavailReason = enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_NOT_READY
	case m.state.ReserveReason != 0:
		unavailReason = enginev1.ZapretReserveUnavailableReason(m.state.ReserveReason)
	default:
		unavailReason = enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_EMPTY
	}

	quarantined := make([]*enginev1.ZapretQuarantinedStrategy, 0, len(m.state.Quarantine))
	for _, q := range m.state.Quarantine {
		if !q.Active || q.UntilUnixMs <= nowMs {
			continue
		}
		if m.catalog != nil {
			if _, ok := m.catalog.Lookup(q.StrategyID); !ok {
				continue
			}
		}
		quarantined = append(quarantined, &enginev1.ZapretQuarantinedStrategy{
			StrategyId:  q.StrategyID,
			UntilUnixMs: q.UntilUnixMs,
			Strikes:     uint32(max(1, q.Failures)),
			Reason:      q.Reason,
		})
	}
	sort.Slice(quarantined, func(i, j int) bool {
		return quarantined[i].GetStrategyId() < quarantined[j].GetStrategyId()
	})

	history := make([]*enginev1.ZapretSwitchRecord, 0, len(m.state.History))
	for _, h := range m.state.History {
		history = append(history, h.toProto())
	}

	var lastSwitch *enginev1.ZapretSwitchRecord
	if m.state.LastSwitch != nil {
		lastSwitch = m.state.LastSwitch.toProto()
	}

	return &enginev1.ZapretWatchdogStatus{
		Active:                   monitoring,
		ActiveStrategyId:         m.state.ActiveStrategyID,
		ManualMode:               m.state.ManualMode,
		Reserves:                 reserves,
		ReserveTtlMs:             ttlMs,
		ReserveUpdatedAtUnixMs:   m.state.ReserveUpdatedMs,
		ReserveExpiresAtUnixMs:   expiresAtMs,
		ReserveUnavailableReason: unavailReason,
		LastHealthCheckUnixMs:    m.state.LastHealthCheckMs,
		LastHealthCheckPassed:    m.state.LastHealthPassed != nil && *m.state.LastHealthPassed,
		LastAutoProbeAtUnixMs:    m.state.LastAutoProbeMs,
		QuarantinedCount:         uint32(len(quarantined)),
		Quarantined:              quarantined,
		LastSwitch:               lastSwitch,
		History:                  history,
		LastReason:               m.state.LastReason,
	}
}

func (h persistedHistoryRecord) toProto() *enginev1.ZapretSwitchRecord {
	return &enginev1.ZapretSwitchRecord{
		TimestampUnixMs: h.TimestampUnixMs,
		Kind:            enginev1.ZapretWatchdogEventKind(h.Kind),
		FromStrategyId:  h.FromStrategyID,
		ToStrategyId:    h.ToStrategyID,
		Reason:          h.Reason,
		LatencyMs:       h.LatencyMs,
	}
}

func (m *Manager) appendHistoryLocked(
	kind enginev1.ZapretWatchdogEventKind,
	fromID, toID, reason string,
	latencyMs int64,
	now time.Time,
) {
	if now.IsZero() {
		now = m.cfg.Now()
	}
	rec := persistedHistoryRecord{
		TimestampUnixMs: now.UnixMilli(),
		Kind:            int32(kind),
		FromStrategyID:  fromID,
		ToStrategyID:    toID,
		Reason:          reason,
		LatencyMs:       latencyMs,
	}
	m.state.History = append(m.state.History, rec)
	if len(m.state.History) > maxZapretHistory {
		m.state.History = append([]persistedHistoryRecord(nil), m.state.History[len(m.state.History)-maxZapretHistory:]...)
	}
	if reason != "" {
		m.state.LastReason = reason
	}
	switch kind {
	case enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_AUTO_PROBE_SELECTED,
		enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_ACTIVATED,
		enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_MANUAL_SELECTED:
		cp := rec
		m.state.LastSwitch = &cp
	}
}

func (m *Manager) isQuarantinedLocked(id string, now time.Time) bool {
	if id == "" {
		return false
	}
	nowMs := now.UnixMilli()
	for _, q := range m.state.Quarantine {
		if q.StrategyID == id && q.Active && nowMs < q.UntilUnixMs {
			return true
		}
	}
	return false
}

func (m *Manager) quarantineStrategyLocked(id, reason string, now time.Time) {
	if id == "" {
		return
	}
	ladder := m.effectiveQuarantineLadder()
	idx := -1
	for i := range m.state.Quarantine {
		if m.state.Quarantine[i].StrategyID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		m.state.Quarantine = append(m.state.Quarantine, persistedQuarantine{StrategyID: id})
		idx = len(m.state.Quarantine) - 1
	}
	rec := &m.state.Quarantine[idx]
	rec.Failures++
	step := min(rec.Failures-1, len(ladder)-1)
	dur := ladder[step]
	rec.UntilUnixMs = now.Add(dur).UnixMilli()
	rec.Active = true
	rec.Reason = reason
	m.appendHistoryLocked(enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_QUARANTINED, id, "", reason, 0, now)
}

func (m *Manager) clearQuarantineLocked(id string) {
	if id == "" || len(m.state.Quarantine) == 0 {
		return
	}
	out := m.state.Quarantine[:0]
	for _, q := range m.state.Quarantine {
		if q.StrategyID != id {
			out = append(out, q)
		}
	}
	m.state.Quarantine = out
}

func (m *Manager) removeReserveLocked(id string) {
	if id == "" || len(m.state.Reserves) == 0 {
		return
	}
	out := m.state.Reserves[:0]
	for _, r := range m.state.Reserves {
		if r.StrategyID != id {
			out = append(out, r)
		}
	}
	m.state.Reserves = out
}

func (m *Manager) invalidateReservesLocked(reason enginev1.ZapretReserveUnavailableReason) {
	m.state.Reserves = nil
	m.state.ReserveUpdatedMs = 0
	m.state.ReserveReason = int32(reason)
}

func (m *Manager) pruneStateAgainstCatalogLocked() {
	if m.catalog == nil {
		return
	}
	res := make([]persistedReserve, 0, len(m.state.Reserves))
	seen := make(map[string]bool, len(m.state.Reserves))
	for _, r := range m.state.Reserves {
		if r.StrategyID == "" || r.StrategyID == m.state.ActiveStrategyID || seen[r.StrategyID] {
			continue
		}
		if _, ok := m.catalog.Lookup(r.StrategyID); !ok {
			continue
		}
		seen[r.StrategyID] = true
		res = append(res, r)
		if len(res) >= maxZapretReserves {
			break
		}
	}
	m.state.Reserves = res

	quars := make([]persistedQuarantine, 0, len(m.state.Quarantine))
	for _, q := range m.state.Quarantine {
		if q.StrategyID == "" {
			continue
		}
		if _, ok := m.catalog.Lookup(q.StrategyID); !ok {
			continue
		}
		quars = append(quars, q)
	}
	m.state.Quarantine = quars
}

func (m *Manager) eligibleReservesLocked(now time.Time) (eligible []persistedReserve, hadExpired bool, hadQuarantined bool) {
	if len(m.state.Reserves) == 0 {
		return nil, false, false
	}
	nowMs := now.UnixMilli()
	ttlMs := m.state.ReserveTTLMs
	if ttlMs <= 0 {
		ttlMs = m.effectiveReserveTTL().Milliseconds()
	}
	seen := make(map[string]bool, len(m.state.Reserves))
	for _, r := range m.state.Reserves {
		if r.StrategyID == "" || r.StrategyID == m.state.ActiveStrategyID || seen[r.StrategyID] {
			continue
		}
		if m.catalog != nil {
			if _, ok := m.catalog.Lookup(r.StrategyID); !ok {
				continue
			}
		}
		seen[r.StrategyID] = true
		exp := r.ExpiresAtUnixMs
		if exp <= 0 && r.VerifiedAtUnixMs > 0 {
			exp = r.VerifiedAtUnixMs + ttlMs
		} else if exp <= 0 && m.state.ReserveUpdatedMs > 0 {
			exp = m.state.ReserveUpdatedMs + ttlMs
		}
		if exp <= 0 || nowMs >= exp {
			hadExpired = true
			continue
		}
		if m.isQuarantinedLocked(r.StrategyID, now) {
			hadQuarantined = true
			continue
		}
		eligible = append(eligible, r)
		if len(eligible) >= maxZapretReserves {
			break
		}
	}
	return eligible, hadExpired, hadQuarantined
}

// NotifyNetChanged cancels any in-flight Zapret probe from the previous network
// and resets strategy quarantine and reserve caches so the new network is probed cleanly.
func (m *Manager) NotifyNetChanged() {
	m.probeMu.Lock()
	epoch := m.netEpoch.Add(1)
	m.resettingNetwork = true
	for m.activeDone != nil {
		stop, done := m.activeStop, m.activeDone
		m.probeMu.Unlock()
		if stop != nil {
			stop()
		}
		<-done
		m.probeMu.Lock()
		if m.netEpoch.Load() != epoch {
			m.probeMu.Unlock()
			return
		}
	}
	m.resettingNetwork = false

	now := m.cfg.Now()
	m.mu.Lock()
	m.state.Quarantine = nil
	m.invalidateReservesLocked(enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_NOT_READY)
	m.state.LastHealthPassed = nil
	m.state.LastHealthCheckMs = 0
	m.appendHistoryLocked(enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_NET_CHANGED_RESET, m.state.ActiveStrategyID, "", "network_changed", 0, now)
	_ = m.saveStateLocked()
	m.mu.Unlock()
	m.reservePending = m.monitoring || m.pausedMonitoring
	m.prepareReservesLocked(context.Background())
	m.probeMu.Unlock()
	m.notifyWatchdogUpdate()
}

func (m *Manager) isMonitoring() bool {
	m.probeMu.Lock()
	defer m.probeMu.Unlock()
	return m.monitoring && !m.closed
}

// PauseWatchdog cancels any in-flight Zapret probe and suspends periodic monitoring
// (e.g. while Offline or Suspended) without terminating a running winws process.
func (m *Manager) PauseWatchdog() {
	m.probeMu.Lock()
	if m.monitoring {
		m.monitoring = false
		m.pausedMonitoring = true
		if m.activeOpID != "" && (!m.IsRunning() || strings.HasPrefix(m.activeOpID, "zapret-probe-")) {
			m.reservePending = true
		}
	}
	stop, done := m.activeStop, m.activeDone
	if stop != nil {
		stop()
	}
	m.probeMu.Unlock()
	if done != nil {
		<-done
	}
	m.notifyWatchdogUpdate()
}

// ResumeWatchdog re-enables monitoring after a network pause, restoring winws if
// an aborted fallback probe had stopped it before entering Offline/Suspended.
func (m *Manager) ResumeWatchdog() {
	m.probeMu.Lock()
	if m.closed || !m.pausedMonitoring {
		m.probeMu.Unlock()
		return
	}
	m.pausedMonitoring = false
	m.monitoring = true
	m.mu.Lock()
	eligible, expired, _ := m.eligibleReservesLocked(m.cfg.Now())
	m.reservePending = m.reservePending || (expired && len(eligible) == 0)
	m.mu.Unlock()
	m.probeMu.Unlock()
	m.restoreAfterResume(false)
}

// Only the background waiter may block on a slot owner. Recheck monitoring
// under probeMu after every wakeup so Stop or Pause wins over restoration.
func (m *Manager) restoreAfterResume(background bool) {
	for {
		m.probeMu.Lock()
		if m.closed || !m.monitoring || (m.IsRunning() && !m.reservePending) {
			m.probeMu.Unlock()
			break
		}
		if prevDone := m.activeDone; prevDone != nil {
			m.probeMu.Unlock()
			if !background {
				go m.restoreAfterResume(true)
				return
			}
			<-prevDone
			continue
		}
		if m.IsRunning() {
			m.prepareReservesLocked(context.Background())
			m.probeMu.Unlock()
			break
		}
		done := make(chan struct{})
		m.activeDone = done
		m.probeMu.Unlock()

		if !m.IsRunning() && m.isMonitoring() {
			_ = m.startWinwsForStrategy(context.Background(), "", m.isMonitoring)
		}
		m.probeMu.Lock()
		if m.activeDone == done {
			m.activeDone = nil
			if m.reservePending {
				m.prepareReservesLocked(context.Background())
			}
		}
		m.probeMu.Unlock()
		close(done)
		break
	}
	m.notifyWatchdogUpdate()
}

// cancelAndClaimProbeSlot cancels any in-flight probe/watchdog operation, waits for it
// to exit, and holds m.activeDone until release is called so CheckStrategy, StartAutoProbe,
// ResumeWatchdog, SetConfig, and WriteUserList cannot race during state/process updates.
func (m *Manager) cancelAndClaimProbeSlot(ctx context.Context, bumpConfigGen bool) (func(), error) {
	for {
		if ctx != nil && ctx.Err() != nil {
			return nil, ctx.Err()
		}
		m.probeMu.Lock()
		if m.closed {
			m.probeMu.Unlock()
			return nil, errors.New("zapret: manager closed")
		}
		prevStop := m.activeStop
		prevDone := m.activeDone
		if prevStop == nil && prevDone == nil {
			done := make(chan struct{})
			m.activeDone = done
			m.probeMu.Unlock()
			return func() {
				m.probeMu.Lock()
				if m.activeDone == done {
					m.activeDone = nil
				}
				m.probeMu.Unlock()
				close(done)
			}, nil
		}
		m.probeMu.Unlock()

		if bumpConfigGen {
			m.configGen.Add(1)
		}
		if prevStop != nil {
			prevStop()
		}
		if prevDone != nil {
			if ctx != nil {
				select {
				case <-prevDone:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			} else {
				<-prevDone
			}
		}
	}
}

func sanitizeZapretProbeReason(err error, res StrategyProbeResult, defaultReason string) string {
	switch {
	case errors.Is(err, context.Canceled):
		return "probe_cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		return "probe_timeout"
	case err != nil:
		return defaultReason
	case !res.Passed:
		return defaultReason
	default:
		return ""
	}
}

func hasNonQuarantinedCandidate(specs []StrategySpec, isQuarantined func(string) bool) bool {
	return slices.ContainsFunc(specs, func(s StrategySpec) bool {
		return !isQuarantined(s.ID)
	})
}
