package orchestrator

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"maps"
	"slices"
	"sort"
	"strings"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
	"github.com/gungnir-vpn/gungnir-vpn/engine/watchdog"
)

type quarantineRecord struct {
	failures int
	until    time.Time
	active   bool
}

// QuarantineTracker implements the TDD v3.5 adaptive quarantine ladder (2 -> 10 -> 60 min)
// for both individual outbound nodes and whole subscription entries, resetting on NetChanged.
type QuarantineTracker struct {
	ladder  []time.Duration
	records map[string]*quarantineRecord
}

// NewQuarantineTracker constructs a QuarantineTracker with the configured backoff ladder.
func NewQuarantineTracker(ladder []time.Duration) *QuarantineTracker {
	cp := append([]time.Duration(nil), ladder...)
	if len(cp) == 0 {
		cp = append([]time.Duration(nil), DefaultTimers().QuarantineBackoff...)
	}
	return &QuarantineTracker{
		ladder:  cp,
		records: make(map[string]*quarantineRecord),
	}
}

// Quarantine places key into quarantine using the next step of the adaptive ladder.
func (q *QuarantineTracker) Quarantine(key string, now time.Time) (dur time.Duration, until time.Time, strikes int) {
	if key == "" {
		return 0, time.Time{}, 0
	}
	rec, ok := q.records[key]
	if !ok {
		rec = &quarantineRecord{}
		q.records[key] = rec
	}
	rec.failures++
	idx := rec.failures - 1
	if idx >= len(q.ladder) {
		idx = len(q.ladder) - 1
	}
	dur = q.ladder[idx]
	until = now.Add(dur)
	rec.until = until
	rec.active = true
	return dur, until, rec.failures
}

// IsQuarantined reports whether key is currently under active quarantine at now.
func (q *QuarantineTracker) IsQuarantined(key string, now time.Time) bool {
	if q == nil || key == "" {
		return false
	}
	rec, ok := q.records[key]
	return ok && rec.active && now.Before(rec.until)
}

// Strikes returns the accumulated failure count for key since last ResetAll.
func (q *QuarantineTracker) Strikes(key string) int {
	if q == nil {
		return 0
	}
	if rec, ok := q.records[key]; ok {
		return rec.failures
	}
	return 0
}

// ClearExpired marks any active quarantines whose deadline <= now as expired
// (preserving strike counts for ladder escalation if they fail again) and returns their keys.
func (q *QuarantineTracker) ClearExpired(now time.Time) []string {
	if q == nil {
		return nil
	}
	var expired []string
	for k, rec := range q.records {
		if rec.active && !now.Before(rec.until) {
			rec.active = false
			expired = append(expired, k)
		}
	}
	sort.Strings(expired)
	return expired
}

// HasActivePrefix reports whether any active quarantine matches prefix at now.
func (q *QuarantineTracker) HasActivePrefix(prefix string, now time.Time) bool {
	return q.CountActivePrefix(prefix, now) > 0
}

// CountActivePrefix returns the number of active quarantines matching prefix at now.
func (q *QuarantineTracker) CountActivePrefix(prefix string, now time.Time) int {
	if q == nil {
		return 0
	}
	count := 0
	for k, rec := range q.records {
		if strings.HasPrefix(k, prefix) && rec.active && now.Before(rec.until) {
			count++
		}
	}
	return count
}

// NextExpiry returns the earliest active quarantine expiration timestamp after now.
func (q *QuarantineTracker) NextExpiry(now time.Time) (time.Time, bool) {
	if q == nil {
		return time.Time{}, false
	}
	var earliest time.Time
	for _, rec := range q.records {
		if rec.active && now.Before(rec.until) {
			if earliest.IsZero() || rec.until.Before(earliest) {
				earliest = rec.until
			}
		}
	}
	if earliest.IsZero() {
		return time.Time{}, false
	}
	return earliest, true
}

// ResetAll clears all active quarantines and resets strike ladders (called on NetChanged).
func (q *QuarantineTracker) ResetAll() {
	if q == nil {
		return
	}
	clear(q.records)
}

func nodeQuarantineKey(entryID, tag string) string {
	return "node:" + entryID + ":" + tag
}

func entryQuarantineKey(entryID string) string {
	return "entry:" + entryID
}

// FlapGuard enforces the minimum switch interval (20s) and escalates after
// 3 switches within a 2-minute sliding window.
type FlapGuard struct {
	minInterval time.Duration
	maxSwitches int
	window      time.Duration
	switches    []time.Time
	lastSwitch  time.Time
}

// NewFlapGuard builds a FlapGuard from canonical FSM timer bounds.
func NewFlapGuard(minInterval time.Duration, maxSwitches int, window time.Duration) *FlapGuard {
	return &FlapGuard{
		minInterval: minInterval,
		maxSwitches: maxSwitches,
		window:      window,
	}
}

func (f *FlapGuard) prune(now time.Time) {
	if f.window <= 0 {
		return
	}
	cutoff := now.Add(-f.window)
	keep := f.switches[:0]
	for _, ts := range f.switches {
		if !ts.Before(cutoff) {
			keep = append(keep, ts)
		}
	}
	f.switches = keep
}

// WaitUntilAllowed returns how long the caller must wait before the next node switch
// to respect MinSwitchInterval (20s).
func (f *FlapGuard) WaitUntilAllowed(now time.Time) time.Duration {
	if f == nil || f.minInterval <= 0 || f.lastSwitch.IsZero() {
		return 0
	}
	elapsed := now.Sub(f.lastSwitch)
	if elapsed < f.minInterval {
		return f.minInterval - elapsed
	}
	return 0
}

// IsTripped reports whether maxSwitches (3) switches have already occurred within window (2m).
func (f *FlapGuard) IsTripped(now time.Time) bool {
	if f == nil || f.maxSwitches <= 0 {
		return false
	}
	f.prune(now)
	return len(f.switches) >= f.maxSwitches
}

// RecordSwitch records a node switch timestamp.
func (f *FlapGuard) RecordSwitch(now time.Time) {
	if f == nil {
		return
	}
	f.prune(now)
	f.switches = append(f.switches, now)
	f.lastSwitch = now
}

// Reset clears the flap-guard history (on NetChanged or Disconnect).
func (f *FlapGuard) Reset() {
	if f == nil {
		return
	}
	f.switches = nil
	f.lastSwitch = time.Time{}
}

// ExponentialBackoff computes bounded 2x exponential retry delays for failover.
type ExponentialBackoff struct {
	initial  time.Duration
	maxDelay time.Duration
	attempts int
}

// NewExponentialBackoff constructs an ExponentialBackoff with sane defaults.
func NewExponentialBackoff(initial, maxDelay time.Duration) *ExponentialBackoff {
	if initial <= 0 {
		initial = 100 * time.Millisecond
	}
	if maxDelay < initial {
		maxDelay = 30 * time.Second
	}
	return &ExponentialBackoff{initial: initial, maxDelay: maxDelay}
}

// NextDelay returns the current backoff delay and advances the attempt counter.
func (b *ExponentialBackoff) NextDelay() time.Duration {
	if b == nil {
		return 0
	}
	shift := min(b.attempts, 20)
	d := b.initial << shift
	if d > b.maxDelay || d <= 0 {
		d = b.maxDelay
	}
	b.attempts++
	return d
}

// Reset clears the attempt counter on verified connection or NetChanged.
func (b *ExponentialBackoff) Reset() {
	if b != nil {
		b.attempts = 0
	}
}

// WatchdogAdapter bridges *watchdog.Watchdog to Orchestrator's WatchdogHooks and Phase2Verifier.
type WatchdogAdapter struct {
	wd *watchdog.Watchdog
}

// NewWatchdogAdapter wraps w as both WatchdogHooks and Phase2Verifier.
func NewWatchdogAdapter(w *watchdog.Watchdog) *WatchdogAdapter {
	return &WatchdogAdapter{wd: w}
}

type watchdogSessionProvider interface {
	ActiveSessionID() uint64
}

type watchdogNetEpochProvider interface {
	ActiveNetEpoch() uint64
}

// ActiveSessionID reports the active Watchdog session epoch, or zero when stopped.
func (w *WatchdogAdapter) ActiveSessionID() uint64 {
	if w == nil || w.wd == nil {
		return 0
	}
	return w.wd.ActiveSessionID()
}

// ActiveNetEpoch reports the active Watchdog network epoch, or zero when stopped.
func (w *WatchdogAdapter) ActiveNetEpoch() uint64 {
	if w == nil || w.wd == nil {
		return 0
	}
	return w.wd.ActiveNetEpoch()
}

func (a *Actor) watchdogSessionProvider() watchdogSessionProvider {
	if a.cfg.wd != nil {
		return a.cfg.wd
	}
	if p, ok := a.cfg.watchdog.(watchdogSessionProvider); ok {
		return p
	}
	return nil
}

func (a *Actor) watchdogNetEpochProvider() watchdogNetEpochProvider {
	if a.cfg.wd != nil {
		return a.cfg.wd
	}
	if p, ok := a.cfg.watchdog.(watchdogNetEpochProvider); ok {
		return p
	}
	return nil
}

func (a *Actor) stopWatchdogSession(st *actorState) {
	st.watchdogActive = false
	st.activeWatchdogSessionID = 0
	st.activeWatchdogNetEpoch = 0
	if a.cfg.watchdog != nil {
		a.cfg.watchdog.OnTunnelStopped()
	}
}

func (a *Actor) startWatchdogSession(st *actorState, params WatchdogStartParams) error {
	if a.cfg.watchdog == nil {
		return nil
	}
	if err := a.cfg.watchdog.OnTunnelStarted(a.ctx, params); err != nil {
		st.watchdogActive = false
		st.activeWatchdogSessionID = 0
		st.activeWatchdogNetEpoch = 0
		return err
	}
	st.watchdogActive = true
	st.watchdogEpochInvalidated = false
	if p := a.watchdogSessionProvider(); p != nil {
		st.activeWatchdogSessionID = p.ActiveSessionID()
	} else {
		st.activeWatchdogSessionID = 0
	}
	if ep := a.watchdogNetEpochProvider(); ep != nil {
		st.activeWatchdogNetEpoch = ep.ActiveNetEpoch()
	} else {
		st.activeWatchdogNetEpoch = 0
	}
	return nil
}

type watchdogProfileSoftStartResolver interface {
	ResolveNetChangedSoftStart(profile enginev1.WatchdogPowerProfile) time.Duration
}

func (a *Actor) notifyWatchdogNetChanged(st *actorState) {
	st.watchdogEpochInvalidated = false
	if a.cfg.watchdog == nil {
		return
	}
	softStart := a.cfg.timers.NetChangedSoftStart
	if !a.cfg.hasExplicitNetChangedSoftStart {
		if resolver, ok := a.cfg.watchdog.(watchdogProfileSoftStartResolver); ok {
			if resolved := resolver.ResolveNetChangedSoftStart(st.settings.GetWatchdogProfile()); resolved > 0 {
				softStart = resolved
			}
		} else if a.cfg.wd != nil {
			if resolved := a.cfg.wd.ResolveNetChangedSoftStart(st.settings.GetWatchdogProfile()); resolved > 0 {
				softStart = resolved
			}
		}
	}
	a.cfg.watchdog.OnNetChanged(softStart)
	if ep := a.watchdogNetEpochProvider(); ep != nil {
		st.activeWatchdogNetEpoch = ep.ActiveNetEpoch()
	} else if st.activeWatchdogNetEpoch != 0 {
		st.activeWatchdogNetEpoch++
	}
}

func (w *WatchdogAdapter) OnTunnelStarted(ctx context.Context, params WatchdogStartParams) error {
	if w == nil || w.wd == nil {
		return nil
	}
	return w.wd.StartSession(ctx, watchdog.SessionConfig{
		EntryID:     params.EntryID,
		OutboundTag: params.OutboundTag,
		PoolTags:    params.PoolTags,
		Ports:       params.Ports,
		ProbeAuth:   params.ProbeAuth,
		Profile:     params.Profile,
		SoftStart:   params.SoftStart,
	})
}

func (w *WatchdogAdapter) OnTunnelStopped() {
	if w != nil && w.wd != nil {
		w.wd.StopSession()
	}
}

func (w *WatchdogAdapter) OnNetChanged(softStart time.Duration) {
	if w != nil && w.wd != nil {
		w.wd.NotifyNetChanged(softStart)
	}
}

// ResolveNetChangedSoftStart returns the resolved NetChanged soft-start duration for profile.
func (w *WatchdogAdapter) ResolveNetChangedSoftStart(profile enginev1.WatchdogPowerProfile) time.Duration {
	if w == nil || w.wd == nil {
		return 0
	}
	return w.wd.ResolveNetChangedSoftStart(profile)
}

func (w *WatchdogAdapter) Verify(ctx context.Context, params Phase2Params) Phase2Outcome {
	if w == nil || w.wd == nil {
		return Phase2Outcome{Passed: true, LatencyMs: 1}
	}
	res := w.wd.VerifyPhase2(ctx, watchdog.Phase2Target{
		EntryID: params.EntryID,
		Endpoint: watchdog.ProbeEndpoint{
			Host: "127.0.0.1",
			Port: params.ProbePort,
			Auth: params.ProbeAuth,
		},
		Profile:              params.Profile,
		Timeout:              params.Timeout,
		SuppressResultSignal: true,
	})
	return Phase2Outcome{
		Passed:      res.Passed,
		ReasonCode:  res.ReasonCode,
		Detail:      res.Detail,
		ExitIP:      res.ExitIP,
		CountryCode: res.CountryCode,
		LatencyMs:   res.LatencyMs,
		FirstByteAt: res.FirstByteAt,
	}
}

func (a *Actor) bridgeWatchdog(signals <-chan watchdog.Signal) {
	if signals == nil {
		return
	}
	for {
		select {
		case <-a.ctx.Done():
			return
		case sig, ok := <-signals:
			if !ok {
				return
			}
			_ = a.HandleWatchdogSignal(a.ctx, sig)
		}
	}
}

// HandleWatchdogSignal delivers a watchdog.Signal into the single-goroutine actor loop.
func (a *Actor) HandleWatchdogSignal(ctx context.Context, sig watchdog.Signal) error {
	_, err := callActor(a, ctx, func(st *actorState) struct{} {
		a.handleWatchdogSignal(st, sig)
		return struct{}{}
	})
	return err
}

func (a *Actor) handleWatchdogSignal(st *actorState, sig watchdog.Signal) {
	if st.watchdogEpochInvalidated {
		return
	}
	if sig.SessionID != 0 {
		if st.activeWatchdogSessionID != 0 {
			if sig.SessionID != st.activeWatchdogSessionID {
				return
			}
		} else if a.watchdogSessionProvider() != nil || (!st.watchdogActive && a.cfg.watchdog != nil) {
			return
		}
	}
	if sig.NetEpoch != 0 && st.activeWatchdogNetEpoch != 0 && sig.NetEpoch != st.activeWatchdogNetEpoch {
		return
	}
	ownerID := a.sessionEntryID(st)
	switch sig.Kind {
	case watchdog.SignalSpeed:
		if IsActiveState(st.state) && sig.Speed != nil {
			a.emitEvent(&enginev1.EngineEvent{
				Payload: &enginev1.EngineEvent_Speed{Speed: sig.Speed},
			})
		}

	case watchdog.SignalGeoUpdated:
		if !IsActiveState(st.state) || (sig.EntryID != "" && ownerID != "" && sig.EntryID != ownerID) {
			return
		}
		if sig.ExitIP != "" {
			if st.exitIP != "" && st.exitIP != sig.ExitIP {
				st.previousExitIP = st.exitIP
			}
			st.exitIP = sig.ExitIP
		}
		if sig.CountryCode != "" {
			st.exitCountryCode = sig.CountryCode
		}
		statusSnap := a.buildStatus(st)
		a.recordPublishedWatchdogLocked(st, statusSnap.GetWatchdog())
		a.emitEvent(&enginev1.EngineEvent{
			Payload: &enginev1.EngineEvent_StateChanged{
				StateChanged: &enginev1.StateChangedEvent{
					PreviousState: st.state.ToProto(),
					CurrentState:  st.state.ToProto(),
					ReasonCode:    st.reason,
					Status:        statusSnap,
				},
			},
		})

	case watchdog.SignalPhase2Verified:
		// Phase 2 completion is driven solely by beginPhase2/Phase2Verifier with (gen, attemptID).
		return

	case watchdog.SignalDegraded:
		if sig.EntryID != "" && ownerID != "" && sig.EntryID != ownerID {
			return
		}
		if sig.OutboundTag != "" && st.activeTag != "" && !a.matchesActiveOutboundOrPoolNode(st, sig.OutboundTag) {
			return
		}
		if st.state == StateConnectedUnverified || st.state == StateConnectedVerified {
			a.onChannelDegradedWithTag(st, sig.OutboundTag, sig.ReasonCode, sig.Detail)
		}

	case watchdog.SignalNetDown:
		if st.state == StateIdle || st.state == StateStopping || st.state == StateOffline || st.state == StateAttention || st.state == StateFault {
			return
		}
		if sig.EntryID != "" && ownerID != "" && sig.EntryID != ownerID {
			return
		}
		detail := sig.Detail
		if detail == "" {
			detail = "watchdog confirmed network down"
		}
		if _, err := a.transition(st, EventNetworkLost3s, GuardContext{}, enginev1.ReasonCode_REASON_CODE_NET_DOWN, detail); err == nil {
			a.haltActiveSession(st)
		}
	}
}

func (a *Actor) matchesActiveOutboundOrPoolNode(st *actorState, tag string) bool {
	if tag == "" || tag == st.activeTag || tag == st.pinnedNodeTag {
		return true
	}
	if st.pinnedNodeTag != "" {
		return false
	}
	if st.activeBalancerTag == "" && a.cfg.subStore == nil {
		return false
	}
	ownerID := a.sessionEntryID(st)
	if a.cfg.subStore != nil && ownerID != "" {
		if srv, err := a.cfg.subStore.GetServer(a.ctx, ownerID); err == nil {
			if st.activeTag != "" && !isServerBalancerTag(st, srv, st.activeTag) {
				return false
			}
			for _, n := range srv.Nodes {
				if n.Tag == tag {
					return true
				}
			}
		}
	}
	return false
}

func isServerBalancerTag(st *actorState, srv *store.StoredServer, tag string) bool {
	if tag == "" {
		return false
	}
	if st != nil && (tag == st.activeBalancerTag || tag == st.pinnedBalancerTag) {
		return true
	}
	if srv != nil && slices.Contains(srv.BalancerTags, tag) {
		return true
	}
	return false
}

func resolveActivePoolNode(srv *store.StoredServer, _ *QuarantineTracker, _ time.Time) string {
	if srv == nil || len(srv.Nodes) == 0 {
		return ""
	}
	var unique string
	for _, n := range srv.Nodes {
		tag := strings.TrimSpace(n.Tag)
		if tag == "" || isServerBalancerTag(nil, srv, tag) {
			continue
		}
		if unique == "" {
			unique = tag
		} else if unique != tag {
			// Multiple candidate nodes exist: without an explicit signal tag or
			// balancer override, we have no proof which node failed.
			return ""
		}
	}
	return unique
}

func balancerProxyFallbackTag(srv *store.StoredServer, patchRes *patcher.PatchResult, balancerTag string) string {
	bTag := strings.TrimSpace(balancerTag)
	if bTag == "" && srv != nil && len(srv.BalancerTags) > 0 {
		bTag = srv.BalancerTags[0]
	}
	if bTag == "" {
		return ""
	}
	findInConfig := func(cfg map[string]any) string {
		if cfg == nil {
			return ""
		}
		routing, ok := cfg["routing"].(map[string]any)
		if !ok {
			return ""
		}
		balancers, ok := routing["balancers"].([]any)
		if !ok {
			return ""
		}
		var fb string
		for _, item := range balancers {
			b, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if strings.TrimSpace(strMapVal(b, "tag")) == bTag {
				fb = strings.TrimSpace(strMapVal(b, "fallbackTag"))
				break
			}
		}
		if fb == "" {
			return ""
		}
		outbounds := extractOutboundTags(cfg)
		if protoName, ok := outbounds[fb]; ok {
			if protoName == "" || protoName == "freedom" || protoName == "blackhole" || protoName == "dns" {
				return ""
			}
			return fb
		}
		if srv != nil {
			for _, n := range srv.Nodes {
				if strings.TrimSpace(n.Tag) == fb {
					return fb
				}
			}
		}
		return ""
	}
	if patchRes != nil && patchRes.Config != nil {
		return findInConfig(patchRes.Config)
	}
	if srv != nil && len(srv.RawJSON) > 0 {
		var cfg map[string]any
		if err := json.Unmarshal(srv.RawJSON, &cfg); err == nil {
			return findInConfig(cfg)
		}
	}
	return ""
}

func resolveUniquePrincipleTarget(
	srv *store.StoredServer,
	balancerTag string,
	balancerTags []string,
	proxyFallbackTag string,
	principleTargets []string,
) string {
	var uniquePT string
	for _, pt := range principleTargets {
		pt = strings.TrimSpace(pt)
		if pt == "" || pt == balancerTag || isServerBalancerTag(nil, srv, pt) || slices.Contains(balancerTags, pt) {
			continue
		}
		if uniquePT == "" {
			uniquePT = pt
		} else if uniquePT != pt {
			// Multiple distinct PrincipleTargets indicate the pool as a whole
			// reported targets without pinpointing a single outbound.
			return ""
		}
	}
	if uniquePT != "" && proxyFallbackTag != "" && proxyFallbackTag != uniquePT {
		// A single PrincipleTarget alongside a distinct proxy fallbackTag is
		// ambiguous because traffic may have used the fallback outbound.
		return ""
	}
	return uniquePT
}

func resolvePoolNodeFromBalancerInfo(
	srv *store.StoredServer,
	patchRes *patcher.PatchResult,
	balancerTag string,
	info *BalancerInfo,
	infoErr error,
	q *QuarantineTracker,
	now time.Time,
) string {
	if infoErr == nil && info != nil {
		if ov := strings.TrimSpace(info.OverrideTarget); ov != "" && !isServerBalancerTag(nil, srv, ov) {
			return ov
		}
		if uniquePT := resolveUniquePrincipleTarget(srv, balancerTag, nil, balancerProxyFallbackTag(srv, patchRes, balancerTag), info.PrincipleTargets); uniquePT != "" {
			return uniquePT
		}
	}
	unique := resolveActivePoolNode(srv, q, now)
	if unique != "" {
		if fb := balancerProxyFallbackTag(srv, patchRes, balancerTag); fb != "" && fb != unique {
			return ""
		}
	}
	return unique
}

func (a *Actor) onChannelDegraded(st *actorState, reason enginev1.ReasonCode, detail string) {
	a.onChannelDegradedWithTag(st, "", reason, detail)
}

func (a *Actor) onChannelDegradedWithTag(st *actorState, hintedTag string, reason enginev1.ReasonCode, detail string) {
	if st.state != StateConnectedUnverified && st.state != StateConnectedVerified {
		return
	}
	stopTimer(&st.phase2Timer, &st.phase2C)
	cancelFn(&st.phase2Cancel)

	degradeReason := reason
	if !isDegradeReasonAllowed(degradeReason) || degradeReason == enginev1.ReasonCode_REASON_CODE_UNSPECIFIED {
		degradeReason = enginev1.ReasonCode_REASON_CODE_DEAD_PIPE
	}
	if _, err := a.transition(st, EventChannelDegraded, GuardContext{DegradeReason: degradeReason}, degradeReason, detail); err != nil {
		return
	}

	now := a.cfg.now()
	ownerID := a.sessionEntryID(st)
	var srv *store.StoredServer
	if a.cfg.subStore != nil && ownerID != "" {
		srv, _ = a.cfg.subStore.GetServer(a.ctx, ownerID)
	}

	var failedTag string
	hintedTag = strings.TrimSpace(hintedTag)
	switch {
	case hintedTag != "" && !isServerBalancerTag(st, srv, hintedTag):
		failedTag = hintedTag
	case st.pinnedNodeTag != "" && !isServerBalancerTag(st, srv, st.pinnedNodeTag):
		failedTag = st.pinnedNodeTag
	case st.activeTag != "" && !isServerBalancerTag(st, srv, st.activeTag):
		failedTag = st.activeTag
	}

	isPool := st.activeBalancerTag != "" || (srv != nil && len(srv.BalancerTags) > 0)
	if failedTag == "" && isPool {
		balancerTag := st.activeBalancerTag
		if balancerTag == "" {
			balancerTag = st.pinnedBalancerTag
		}
		if balancerTag == "" && srv != nil && len(srv.BalancerTags) > 0 {
			balancerTag = srv.BalancerTags[0]
		}
		if balancerTag != "" && a.cfg.routing != nil && st.activePatch != nil && st.activePatch.Ports.APIPort > 0 && a.cfg.runner != nil && a.cfg.runner.IsRunning() {
			var balancerTags []string
			if srv != nil && len(srv.BalancerTags) > 0 {
				balancerTags = append([]string(nil), srv.BalancerTags...)
			}
			st.balancerInfoSeq++
			snap := driftSnap{
				gen:            st.generation,
				launchID:       a.activeLaunchID.Load(),
				apiPort:        st.activePatch.Ports.APIPort,
				entryID:        ownerID,
				balancerTag:    balancerTag,
				balancerTags:   balancerTags,
				activeTag:      st.activeTag,
				pinnedNodeTag:  st.pinnedNodeTag,
				overrideActive: st.overrideActive,
				clearRPCDone:   st.clearOverrideRPCDone,
				netEpoch:       st.activeWatchdogNetEpoch,
				infoSeq:        st.balancerInfoSeq,
			}
			if !st.overrideActive && !st.clearOverrideRPCDone && st.clearOverrideToken == 0 && st.driftRepairToken == 0 {
				snap.wantStandby = true
				st.standbyReqSeq++
				snap.standbySeq = st.standbyReqSeq
			}
			cancelFn(&st.opCancel)
			opCtx, cancel := context.WithCancel(a.ctx)
			st.opCancel = cancel
			srvCopy := srv

			go func() {
				qCtx, qCancel := context.WithTimeout(opCtx, 300*time.Millisecond)
				info, gErr := a.cfg.routing.GetBalancerInfo(qCtx, snap.apiPort, snap.balancerTag)
				qCancel()
				if opCtx.Err() != nil {
					return
				}
				fetchedAt := a.cfg.now()
				a.post(func(cur *actorState) {
					if cur.generation != snap.gen || cur.state != StateDegraded {
						return
					}
					curNow := a.cfg.now()
					resolved := resolvePoolNodeFromBalancerInfo(srvCopy, cur.activePatch, snap.balancerTag, info, gErr, cur.quarantine, curNow)
					if curOwnerID := a.sessionEntryID(cur); curOwnerID != "" && resolved != "" && cur.quarantine != nil {
						cur.quarantine.Quarantine(nodeQuarantineKey(curOwnerID, resolved), curNow)
						cur.lastDegradedNodeTag = resolved
					}
					if gErr == nil && info != nil && (info.Tag == "" || info.Tag == snap.balancerTag) {
						var unexpectedOverride string
						var standbyInfo *BalancerInfo
						if !snap.overrideActive {
							if ov := strings.TrimSpace(info.OverrideTarget); ov != "" && ov != snap.balancerTag {
								unexpectedOverride = ov
							}
							if snap.wantStandby {
								standbyInfo = info
							}
						}
						a.applyBalancerObservation(cur, opCtx, snap, false, !snap.overrideActive, unexpectedOverride, standbyInfo, fetchedAt)
					}
					a.scheduleDegradedRecovery(cur, curNow)
					a.syncWatchdogTelemetry(cur)
				})
			}()
			return
		}
		failedTag = resolvePoolNodeFromBalancerInfo(srv, st.activePatch, balancerTag, nil, errors.New("routing info unavailable"), st.quarantine, now)
	}

	if failedTag == "" && !isPool {
		failedTag = st.activeTag
	}
	if ownerID != "" && failedTag != "" && st.quarantine != nil {
		st.quarantine.Quarantine(nodeQuarantineKey(ownerID, failedTag), now)
		st.lastDegradedNodeTag = failedTag
	}

	a.scheduleDegradedRecovery(st, now)
	a.syncWatchdogTelemetry(st)
}

func (a *Actor) scheduleDegradedRecovery(st *actorState, now time.Time) {
	delay := st.backoff.NextDelay()
	if !st.flapGuard.IsTripped(now) && a.pickLiveNodeCandidate(st, now) != "" {
		if wait := st.flapGuard.WaitUntilAllowed(now); wait > delay {
			delay = wait
		}
	}
	if delay <= 0 {
		delay = time.Millisecond
	}
	resetTimer(&st.failoverTimer, &st.failoverC, delay)
	a.armDriftTimer(st)
}

func (a *Actor) handleFailoverTick(st *actorState) {
	now := a.cfg.now()
	switch st.state {
	case StateDegraded:
		if st.flapGuard.IsTripped(now) {
			a.escalateToEntryFailover(st, now, "flap-guard tripped after repeated switches in 2m window")
			return
		}
		nextNode := a.pickLiveNodeCandidate(st, now)
		if nextNode == "" {
			a.escalateToEntryFailover(st, now, "no live node candidates in current entry")
			return
		}
		if wait := st.flapGuard.WaitUntilAllowed(now); wait > 0 {
			resetTimer(&st.failoverTimer, &st.failoverC, wait)
			return
		}
		st.flapGuard.RecordSwitch(now)
		a.switchToNode(st, nextNode)

	case StateFailover:
		a.executeEntryFailover(st, now)
	}
}

type standbyPoolCache struct {
	entryID     string
	balancerTag string
	targets     []string
	updatedAt   time.Time
}

func clearStandbyPool(st *actorState) {
	if st != nil {
		st.standbyPool = nil
		st.standbyPublishedSeq = st.standbyReqSeq
	}
}

func isStandbyTimestampFresh(now, updatedAt time.Time, ttl time.Duration) bool {
	return ttl > 0 && !updatedAt.IsZero() && !now.Before(updatedAt) && now.Sub(updatedAt) < ttl
}

func boundedStandbyStoreRetryInterval(base time.Duration, failures int) time.Duration {
	if base <= 0 {
		base = time.Millisecond
	}
	if failures <= 0 {
		return base
	}
	shift := failures
	if shift > 3 {
		shift = 3
	}
	d := base << shift
	maxCap := 60 * time.Second
	if base > maxCap {
		maxCap = base
	}
	if d > maxCap || d <= 0 {
		d = maxCap
	}
	return d
}

func isEcoPowerProfile(profile enginev1.WatchdogPowerProfile) bool {
	return profile == enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO
}

func (a *Actor) driftCheckIntervalForState(st *actorState) time.Duration {
	base := a.cfg.timers.BalancerDriftCheckInterval
	if base <= 0 {
		base = 5 * time.Second
	}
	if st != nil && isEcoPowerProfile(st.settings.GetWatchdogProfile()) {
		return base * 3
	}
	return base
}

func (a *Actor) effectiveStandbyTTL(st *actorState) time.Duration {
	ttl := a.cfg.timers.StandbyTTL
	if ttl <= 0 {
		ttl = DefaultTimers().StandbyTTL
	}
	if minIntervalTTL := a.driftCheckIntervalForState(st) * 3; minIntervalTTL > ttl {
		ttl = minIntervalTTL
	}
	return ttl
}

func (a *Actor) pickLiveNodeCandidate(st *actorState, now time.Time) string {
	ownerID := a.sessionEntryID(st)
	if a.cfg.subStore == nil || ownerID == "" {
		return ""
	}
	srv, err := a.cfg.subStore.GetServer(a.ctx, ownerID)
	if err != nil || len(srv.Nodes) <= 1 {
		return ""
	}
	currentTag := st.pinnedNodeTag
	if currentTag == "" {
		currentTag = st.activeTag
	}

	selectors, hasBalancer := balancerSelectorForState(st, srv)
	if hasBalancer && len(selectors) == 0 {
		return ""
	}

	var candidates []string
	for _, n := range srv.Nodes {
		tag := strings.TrimSpace(n.Tag)
		if tag == "" || tag == currentTag || isServerBalancerTag(st, srv, tag) {
			continue
		}
		if hasBalancer && !matchesBalancerSelector(tag, selectors) {
			continue
		}
		if st.quarantine.IsQuarantined(nodeQuarantineKey(ownerID, tag), now) {
			continue
		}
		if st.driftedTargets[tag] {
			continue
		}
		candidates = append(candidates, tag)
	}
	if len(candidates) == 0 {
		return ""
	}
	if rec := a.pickStandbyCandidate(st, srv, ownerID, candidates); rec != "" {
		return rec
	}
	return candidates[0]
}

func (a *Actor) pickStandbyCandidate(
	st *actorState,
	srv *store.StoredServer,
	ownerID string,
	candidates []string,
) string {
	if st == nil || st.standbyPool == nil || st.clearOverrideRPCDone || st.clearOverrideToken != 0 || ownerID == "" {
		return ""
	}
	sb := st.standbyPool
	if sb.entryID != ownerID || len(sb.targets) == 0 {
		return ""
	}
	activeBal := activeBalancerTagForState(st, srv)
	if activeBal == "" || sb.balancerTag != activeBal {
		return ""
	}
	ttl := a.effectiveStandbyTTL(st)
	if !isStandbyTimestampFresh(a.cfg.now(), sb.updatedAt, ttl) {
		return ""
	}
	for _, target := range sb.targets {
		if st.driftedTargets[target] {
			continue
		}
		if slices.Contains(candidates, target) {
			return target
		}
	}
	return ""
}

func (a *Actor) switchToNode(st *actorState, nextNode string) {
	fromEntryID := a.sessionEntryID(st)
	fromNodeTag := st.lastDegradedNodeTag
	if fromNodeTag == "" {
		fromNodeTag = st.pinnedNodeTag
	}
	if fromNodeTag == "" {
		fromNodeTag = st.activeTag
	}
	switchReason := st.reason
	if _, err := a.transition(st, EventSwitchNode, GuardContext{HasLiveCandidate: true}, st.reason, "switching node to "+formatTimelineNodeID(nextNode)); err != nil {
		return
	}
	gen := a.bumpGeneration(st)
	clearStandbyPool(st)
	setPendingAutoSwitch(st, enginev1.WatchdogAutoSwitchKind_WATCHDOG_AUTO_SWITCH_KIND_NODE, fromEntryID, fromEntryID, fromNodeTag, nextNode, switchReason)
	st.clearOverrideRPCDone = false

	balancerTag := st.activeBalancerTag
	if balancerTag == "" {
		balancerTag = st.pinnedBalancerTag
	}
	ownerID := a.sessionEntryID(st)
	if balancerTag == "" && a.cfg.subStore != nil && ownerID != "" {
		if srv, err := a.cfg.subStore.GetServer(a.ctx, ownerID); err == nil && len(srv.BalancerTags) > 0 {
			balancerTag = srv.BalancerTags[0]
			st.activeBalancerTag = balancerTag
		}
	}

	if balancerTag != "" && a.cfg.routing != nil && st.activePatch != nil && st.activePatch.Ports.APIPort > 0 && a.cfg.runner.IsRunning() {
		cancelFn(&st.opCancel)
		opCtx, cancel := context.WithCancel(a.ctx)
		st.opCancel = cancel
		st.overrideInFlight = true
		apiPort := st.activePatch.Ports.APIPort
		entryID := ownerID

		go func() {
			a.routingMu.Lock()
			stillValid, checkErr := callActor(a, opCtx, func(cur *actorState) bool {
				return cur.generation == gen && cur.state == StateSwitching && cur.activePatch != nil && cur.activePatch.Ports.APIPort == apiPort
			})
			if checkErr != nil || !stillValid {
				a.routingMu.Unlock()
				return
			}
			err := a.cfg.routing.OverrideBalancerTarget(opCtx, apiPort, balancerTag, nextNode)
			a.routingMu.Unlock()
			if opCtx.Err() != nil {
				return
			}
			if err == nil {
				stale, dbErr := a.persistActiveTagForGen(gen, StateSwitching, entryID, nextNode)
				if stale || opCtx.Err() != nil {
					return
				}
				a.post(func(cur *actorState) {
					if cur.generation != gen || cur.state != StateSwitching {
						return
					}
					if dbErr != nil {
						a.failToFaultFromActive(cur, enginev1.ReasonCode_REASON_CODE_CORE_CRASH, dbErr.Error())
						return
					}
					cur.pinnedBalancerTag = balancerTag
					cur.pinnedNodeTag = nextNode
					cur.overrideActive = true
					cur.overrideInFlight = false
					cur.clearOverrideRPCDone = false
					cur.userPinnedOverride = false
					cur.activeTag = nextNode
					cur.timing.TSwitchDone = a.cfg.now()

					if a.cfg.watchdog != nil && cur.activePatch != nil {
						a.stopWatchdogSession(cur)
						if wErr := a.startWatchdogSession(cur, WatchdogStartParams{
							EntryID:     a.sessionEntryID(cur),
							OutboundTag: nextNode,
							PoolTags:    a.poolTagsForState(cur, nextNode),
							Ports:       cur.activePatch.Ports,
							ProbeAuth:   cur.activePatch.ProbeAuth,
							Profile:     cur.settings.GetWatchdogProfile(),
						}); wErr != nil {
							log.Printf("orchestrator: watchdog start failed after OverrideBalancerTarget: %v", wErr)
							a.handleWatchdogStartFailureOnSwitch(cur, wErr, "watchdog start failed after OverrideBalancerTarget")
							return
						}
					}

					if _, tErr := a.transition(cur, EventSwitchCompleted, GuardContext{}, cur.reason, "OverrideBalancerTarget pinned "+formatTimelineNodeID(nextNode)); tErr == nil {
						a.armDriftTimer(cur)
						a.beginPhase2(cur, gen, false, false)
					}
				})
				return
			}
			a.post(func(cur *actorState) {
				if cur.generation != gen || cur.state != StateSwitching {
					return
				}
				cur.overrideInFlight = false
				a.restartCoreForNodeSwitch(cur, gen, nextNode)
			})
		}()
		return
	}

	a.restartCoreForNodeSwitch(st, gen, nextNode)
}

func (a *Actor) restartCoreForNodeSwitch(st *actorState, gen uint64, nextNode string) {
	ownerID := a.sessionEntryID(st)
	if a.cfg.subStore == nil || ownerID == "" {
		a.failNodeSwitch(st, nextNode, "missing server for node switch")
		return
	}
	srv, err := a.cfg.subStore.GetServer(a.ctx, ownerID)
	if err != nil {
		a.failNodeSwitch(st, nextNode, "server lookup failed during node switch")
		return
	}
	cancelFn(&st.opCancel)
	opCtx, cancel := context.WithCancel(a.ctx)
	st.opCancel = cancel
	st.coreExited = nil
	st.activePatch = nil
	st.coreOwnerEntryID = ownerID
	st.overrideInFlight = false
	st.clearOverrideRPCDone = false
	a.stopWatchdogSession(st)
	preferredBal := st.activeBalancerTag
	if preferredBal == "" {
		preferredBal = st.pinnedBalancerTag
	}
	settings := cloneSettings(st.settings)
	mode := st.mode
	zapretDir := a.cfg.zapretDir
	prewarm := a.cfg.prewarm

	go func() {
		patchRes, err := a.preparePatchedConfig(*srv, settings, mode, nextNode, zapretDir, prewarm)
		if err != nil {
			if opCtx.Err() != nil {
				return
			}
			a.post(func(cur *actorState) {
				if cur.generation == gen && cur.state == StateSwitching {
					a.failNodeSwitch(cur, nextNode, err.Error())
				}
			})
			return
		}
		startCfg := CoreStartConfig{
			ConfigJSON:               string(patchRes.ConfigJSON),
			TrimmedTestJSON:          string(patchRes.TrimmedTestJSON),
			RequireSystemDNSFallback: patchRes.RequireSystemDNSFallback,
			ProbePort:                patchRes.Ports.ProbePort,
		}
		stale, launchID, exitCh, phase, opErr := a.stopTestAndStartForGen(opCtx, gen, string(patchRes.TrimmedTestJSON), startCfg)
		if stale {
			return
		}
		if opErr != nil {
			if opCtx.Err() != nil {
				return
			}
			a.post(func(cur *actorState) {
				if cur.generation == gen && cur.state == StateSwitching {
					if phase == "stop" {
						a.failToFaultFromActive(cur, enginev1.ReasonCode_REASON_CODE_CORE_CRASH, opErr.Error())
						return
					}
					a.failNodeSwitch(cur, nextNode, opErr.Error())
				}
			})
			return
		}

		var zapretOwnerID uint64
		cleanupUnownedLaunch := func() {
			_, _ = a.stopRunnerIfLaunchID(context.Background(), launchID)
			if launchID != 0 && a.testHooks.betweenCleanupStops != nil {
				a.testHooks.betweenCleanupStops(launchID)
			}
			if zapretOwnerID != 0 {
				_ = a.stopZapretIfOwner(context.Background(), zapretOwnerID)
			}
		}

		var pinnedBalancerTag string
		var pinnedOK bool
		if preferredBal != "" && slices.Contains(srv.BalancerTags, preferredBal) {
			pinnedBalancerTag = preferredBal
		} else if bal := resolveBalancerForNodeTag(*srv, patchRes, nextNode); bal != "" {
			pinnedBalancerTag = bal
		} else if len(srv.BalancerTags) > 0 {
			pinnedBalancerTag = srv.BalancerTags[0]
		}
		if pinnedBalancerTag != "" && a.cfg.routing != nil && patchRes.Ports.APIPort > 0 {
			if opCtx.Err() != nil {
				cleanupUnownedLaunch()
				return
			}
			if oErr := a.cfg.routing.OverrideBalancerTarget(opCtx, patchRes.Ports.APIPort, pinnedBalancerTag, nextNode); oErr == nil {
				pinnedOK = true
			}
			if opCtx.Err() != nil {
				cleanupUnownedLaunch()
				return
			}
		}

		var zapretErr error
		if (pinnedBalancerTag == "" || pinnedOK) && mode == enginev1.ConnectionMode_CONNECTION_MODE_HYBRID && a.cfg.zapret != nil {
			staleZ, zOwner, zErr := a.startZapretForGen(opCtx, gen, mode, patchRes)
			if staleZ {
				_, _ = a.stopRunnerIfLaunchID(context.Background(), launchID)
				return
			}
			if zErr != nil {
				if opCtx.Err() != nil {
					cleanupUnownedLaunch()
					return
				}
				zapretErr = zErr
			} else {
				zapretOwnerID = zOwner
			}
		}
		if opCtx.Err() != nil {
			cleanupUnownedLaunch()
			return
		}

		a.post(func(cur *actorState) {
			if cur.generation != gen || cur.state != StateSwitching {
				if cur.state == StateIdle || cur.state == StateOffline || cur.state == StateSuspended || cur.state == StateStopping || cur.state == StateAttention || cur.state == StateFault {
					cleanupUnownedLaunch()
				}
				return
			}
			if (pinnedBalancerTag != "" && !pinnedOK) || zapretErr != nil {
				stopErr := a.stopRunnerChecked(context.Background())
				if cur.mode == enginev1.ConnectionMode_CONNECTION_MODE_HYBRID {
					_ = a.stopZapretIfOwner(context.Background(), zapretOwnerID)
				}
				cur.overrideActive = false
				cur.userPinnedOverride = false
				cur.pinnedNodeTag = ""
				cur.pinnedBalancerTag = ""
				if stopErr != nil {
					a.failToFaultFromActive(cur, enginev1.ReasonCode_REASON_CODE_CORE_CRASH, stopErr.Error())
					return
				}
				detail := "OverrideBalancerTarget failed after core restart"
				if zapretErr != nil {
					detail = zapretErr.Error()
				}
				a.failNodeSwitch(cur, nextNode, detail)
				return
			}
			cur.activePatch = patchRes
			cur.coreExited = exitCh
			cur.coreOwnerEntryID = ownerID
			cur.timing.TSwitchDone = a.cfg.now()
			effectiveTag := nextNode
			if pinnedOK {
				cur.pinnedBalancerTag = pinnedBalancerTag
				cur.pinnedNodeTag = nextNode
				cur.overrideActive = true
				cur.userPinnedOverride = false
				cur.activeTag = nextNode
			} else {
				cur.pinnedBalancerTag = ""
				cur.pinnedNodeTag = ""
				cur.overrideActive = false
				cur.userPinnedOverride = false
				if pinnedBalancerTag != "" {
					effectiveTag = pinnedBalancerTag
					cur.activeBalancerTag = effectiveTag
				} else if len(srv.BalancerTags) > 0 {
					effectiveTag = srv.BalancerTags[0]
					cur.activeBalancerTag = effectiveTag
				}
				cur.activeTag = effectiveTag
			}
			finishSwitch := func(stCur *actorState) {
				if a.cfg.watchdog != nil {
					if wErr := a.startWatchdogSession(stCur, WatchdogStartParams{
						EntryID:     ownerID,
						OutboundTag: effectiveTag,
						PoolTags:    poolTagsForTarget(srv, patchRes, effectiveTag, stCur.activeBalancerTag, stCur.pinnedBalancerTag),
						Ports:       patchRes.Ports,
						ProbeAuth:   patchRes.ProbeAuth,
						Profile:     stCur.settings.GetWatchdogProfile(),
					}); wErr != nil {
						log.Printf("orchestrator: watchdog start failed after core switch: %v", wErr)
						a.handleWatchdogStartFailureOnSwitch(stCur, wErr, "watchdog start failed after core switch")
						return
					}
				}
				if _, tErr := a.transition(stCur, EventSwitchCompleted, GuardContext{}, stCur.reason, "restarted core on node "+formatTimelineNodeID(nextNode)); tErr == nil {
					a.armDriftTimer(stCur)
					a.beginPhase2(stCur, gen, false, false)
				}
			}
			if dbErr := updateServerActiveTag(a.ctx, a.cfg.store, ownerID, effectiveTag); dbErr != nil {
				go func() {
					stale, retryErr := a.persistActiveTagForGen(gen, StateSwitching, ownerID, effectiveTag)
					if stale || opCtx.Err() != nil {
						return
					}
					a.post(func(stCur *actorState) {
						if stCur.generation != gen || stCur.state != StateSwitching {
							return
						}
						if retryErr != nil {
							a.failToFaultFromActive(stCur, enginev1.ReasonCode_REASON_CODE_CORE_CRASH, retryErr.Error())
							return
						}
						finishSwitch(stCur)
					})
				}()
				return
			}
			finishSwitch(cur)
		})
	}()
}

func (a *Actor) handleWatchdogStartFailureOnSwitch(st *actorState, wErr error, contextLabel string) {
	st.consecutiveStartFailures = 0
	st.fromApplying = false
	st.fromNetSwap = false
	stopTimer(&st.phase2Timer, &st.phase2C)
	stopTimer(&st.failoverTimer, &st.failoverC)
	stopTimer(&st.driftTimer, &st.driftC)
	cancelFn(&st.phase2Cancel)
	cancelFn(&st.opCancel)

	if st.state == StateSwitching {
		if _, err := a.transition(st, EventNetSwitchReady, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, contextLabel); err != nil {
			return
		}
	} else if st.state != StateVerifying && st.state != StateStarting {
		if IsActiveState(st.state) || st.state == StateOffline || st.state == StateSuspended {
			if _, err := a.transition(st, EventNetChanged, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, contextLabel); err != nil {
				return
			}
			if _, err := a.transition(st, EventNetSwitchReady, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, contextLabel); err != nil {
				return
			}
		}
	}
	gen := a.bumpGeneration(st)
	st.phase2AttemptID++
	a.handlePhase2Result(st, gen, st.phase2AttemptID, Phase2Outcome{
		Passed:     false,
		ReasonCode: enginev1.ReasonCode_REASON_CODE_CORE_CRASH,
		Detail:     "watchdog start failed: " + wErr.Error(),
	})
}

// failNodeSwitch routes a failed node switch from StateSwitching through the canonical
// Switching -> ConnectedUnverified (TR-08) -> Degraded (TR-06) -> Quarantine (TR-09) -> Failover (TR-10) path.
func (a *Actor) failNodeSwitch(st *actorState, failedNode, detail string) {
	now := a.cfg.now()
	stopTimer(&st.phase2Timer, &st.phase2C)
	stopTimer(&st.driftTimer, &st.driftC)
	cancelFn(&st.phase2Cancel)
	clearStandbyPool(st)
	st.coreExited = nil
	st.activePatch = nil
	st.overrideInFlight = false
	st.clearOverrideRPCDone = false
	a.stopWatchdogSession(st)
	if ownerID := a.sessionEntryID(st); ownerID != "" && failedNode != "" && st.quarantine != nil {
		st.quarantine.Quarantine(nodeQuarantineKey(ownerID, failedNode), now)
	}
	if st.state == StateSwitching {
		degradeReason := st.reason
		if !isDegradeReasonAllowed(degradeReason) || degradeReason == enginev1.ReasonCode_REASON_CODE_UNSPECIFIED {
			degradeReason = enginev1.ReasonCode_REASON_CODE_DEAD_PIPE
		}
		if _, err := a.transition(st, EventSwitchCompleted, GuardContext{}, degradeReason, "node switch attempt ended with failure: "+detail); err != nil {
			return
		}
		if _, err := a.transition(st, EventChannelDegraded, GuardContext{DegradeReason: degradeReason}, degradeReason, detail); err != nil {
			return
		}
	}
	a.escalateToEntryFailover(st, now, detail)
}

func (a *Actor) escalateToEntryFailover(st *actorState, now time.Time, detail string) {
	if ownerID := a.sessionEntryID(st); ownerID != "" && st.quarantine != nil {
		_, until, _ := st.quarantine.Quarantine(entryQuarantineKey(ownerID), now)
		_ = updateServerQuarantine(a.ctx, a.cfg.store, ownerID, until.Unix())
	}
	if _, err := a.transition(st, EventNoLiveCandidates, GuardContext{}, st.reason, detail); err != nil {
		return
	}
	if _, err := a.transition(st, EventInitiateFailover, GuardContext{}, st.reason, "initiating entry failover"); err != nil {
		return
	}
	a.executeEntryFailover(st, now)
}

func (a *Actor) executeEntryFailover(st *actorState, now time.Time) {
	if st.state != StateFailover {
		return
	}
	if a.cfg.subStore != nil && st.activeSubID != "" {
		if sub, err := a.cfg.subStore.GetSubscription(a.ctx, st.activeSubID); err == nil {
			if attnReason, isAttn := subscriptionAttentionReason(sub); isAttn {
				a.stopActiveCoreAndZapret(st)
				_, _ = a.transition(st, EventAttentionRequired, GuardContext{AttentionReason: attnReason}, attnReason, "subscription requires attention during failover")
				a.resolvePendingConnect(st, nil)
				return
			}
		}
	}

	candidates, err := a.loadCandidateServers(st.activeSubID, "")
	if err != nil {
		st.detail = err.Error()
		a.escalateFailoverExhaustedToFault(st)
		return
	}
	if st.attemptedEntries == nil {
		st.attemptedEntries = make(map[string]bool)
	}
	if ownerID := a.sessionEntryID(st); ownerID != "" {
		st.attemptedEntries[ownerID] = true
	}

	var live []store.StoredServer
	for _, srv := range candidates {
		if st.attemptedEntries[srv.EntryID] {
			continue
		}
		if st.quarantine.IsQuarantined(entryQuarantineKey(srv.EntryID), now) {
			continue
		}
		live = append(live, srv)
	}

	if len(live) == 0 || len(st.attemptedEntries) >= maxFailoverEntriesPerAttempt {
		a.escalateFailoverExhaustedToFault(st)
		return
	}

	sortCandidateServers(live)

	fromEntryID := a.sessionEntryID(st)
	fromNodeTag := st.lastDegradedNodeTag
	if fromNodeTag == "" {
		fromNodeTag = st.pinnedNodeTag
	}
	if fromNodeTag == "" {
		fromNodeTag = st.activeTag
	}
	switchReason := st.reason

	chosen := live[0]
	gen := a.bumpGeneration(st)
	clearStandbyPool(st)
	st.consecutiveStartFailures = 0
	st.clearTagPersistFailures = 0
	st.clearOverrideRPCDone = false
	st.overrideInFlight = false
	st.lastCoreCrashReason = enginev1.ReasonCode_REASON_CODE_UNSPECIFIED
	st.lastCoreCrashDetail = ""
	st.overrideActive = false
	st.userPinnedOverride = false
	st.pinnedNodeTag = ""
	st.pinnedBalancerTag = ""
	st.activeBalancerTag = ""
	if len(chosen.BalancerTags) > 0 {
		st.activeBalancerTag = chosen.BalancerTags[0]
	}

	st.coreExited = nil
	st.activePatch = nil
	st.coreOwnerEntryID = ""
	a.stopWatchdogSession(st)
	if stopErr := a.stopRunnerChecked(context.Background()); stopErr != nil {
		st.detail = stopErr.Error()
		a.escalateFailoverExhaustedToFault(st)
		return
	}

	targetTag := pickServerTargetTag(chosen, "")
	st.attemptedEntries[chosen.EntryID] = true
	st.activeEntryID = chosen.EntryID
	st.coreOwnerEntryID = chosen.EntryID
	st.activeTag = targetTag
	st.activeLatencyMs = chosen.LatencyMs
	setPendingAutoSwitch(st, enginev1.WatchdogAutoSwitchKind_WATCHDOG_AUTO_SWITCH_KIND_ENTRY, fromEntryID, chosen.EntryID, fromNodeTag, targetTag, switchReason)

	if _, err := a.transition(st, EventCandidateSelected, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "failover selected "+chosen.EntryID); err != nil {
		return
	}
	a.launchStartWorker(st, gen, chosen, st.mode, targetTag, false)
}

func (a *Actor) escalateFailoverExhaustedToFault(st *actorState) {
	failReason := st.reason
	if failReason == enginev1.ReasonCode_REASON_CODE_UNSPECIFIED {
		failReason = enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT
	}
	prevDetail := strings.TrimSpace(st.detail)
	attemptedCount := len(st.attemptedEntries)
	failDetail := fmt.Sprintf("all %d candidate server(s) failed verification", attemptedCount)
	if prevDetail != "" {
		failDetail = fmt.Sprintf("%s (%s)", failDetail, prevDetail)
	}
	log.Printf("orchestrator: failover exhausted after %d server(s): reason=%s", attemptedCount, failReason)

	a.stopActiveCoreAndZapret(st)

	if _, err := a.transition(st, EventCandidateSelected, GuardContext{}, failReason, "failover candidates exhausted"); err != nil {
		return
	}
	threshold := a.cfg.timers.ConsecutiveStartFailuresForFault
	if threshold <= 0 {
		threshold = 3
	}
	st.consecutiveStartFailures = threshold
	_, _ = a.transition(st, EventCoreStartFailed, GuardContext{ConsecutiveFailures: threshold}, failReason, failDetail)
	a.resolvePendingConnect(st, errors.New(failDetail))
}

func candidatePriorityTier(srv store.StoredServer) int {
	switch {
	case srv.IsFavorite && srv.LatencyMs > 0:
		return 0
	case srv.IsFavorite:
		return 1
	case srv.LatencyMs > 0:
		return 2
	default:
		return 3
	}
}

func sortCandidateServers(candidates []store.StoredServer) {
	sort.SliceStable(candidates, func(i, j int) bool {
		ti := candidatePriorityTier(candidates[i])
		tj := candidatePriorityTier(candidates[j])
		if ti != tj {
			return ti < tj
		}
		if candidates[i].LatencyMs > 0 && candidates[j].LatencyMs > 0 && candidates[i].LatencyMs != candidates[j].LatencyMs {
			return candidates[i].LatencyMs < candidates[j].LatencyMs
		}
		return candidates[i].SortOrder < candidates[j].SortOrder
	})
}

func (a *Actor) poolStandbyEligible(st *actorState) (balancerTag string, srv *store.StoredServer, ok bool, storeErr bool) {
	if st == nil || a.cfg.routing == nil || a.cfg.subStore == nil {
		return "", nil, false, false
	}
	if st.mode == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
		return "", nil, false, false
	}
	if st.activePatch == nil || st.activePatch.Ports.APIPort <= 0 {
		return "", nil, false, false
	}
	if a.cfg.runner == nil || !a.cfg.runner.IsRunning() || a.stopUnconfirmed.Load() {
		return "", nil, false, false
	}
	ownerID := a.sessionEntryID(st)
	if ownerID == "" {
		return "", nil, false, false
	}
	srv, err := a.cfg.subStore.GetServer(a.ctx, ownerID)
	return a.poolStandbyEligibleWithServer(st, srv, err)
}

func (a *Actor) poolStandbyEligibleWithServer(
	st *actorState,
	srv *store.StoredServer,
	srvErr error,
) (balancerTag string, outSrv *store.StoredServer, ok bool, storeErr bool) {
	if st == nil || a.cfg.routing == nil || a.cfg.subStore == nil {
		return "", nil, false, false
	}
	if st.mode == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
		return "", nil, false, false
	}
	if st.activePatch == nil || st.activePatch.Ports.APIPort <= 0 {
		return "", nil, false, false
	}
	if a.cfg.runner == nil || !a.cfg.runner.IsRunning() || a.stopUnconfirmed.Load() {
		return "", nil, false, false
	}
	ownerID := a.sessionEntryID(st)
	if ownerID == "" {
		return "", nil, false, false
	}
	if srvErr != nil {
		if errors.Is(srvErr, store.ErrNotFound) {
			return "", nil, false, false
		}
		return "", nil, false, true
	}
	if srv == nil || len(srv.Nodes) <= 1 {
		return "", nil, false, false
	}
	balancerTag = activeBalancerTagForState(st, srv)
	if balancerTag == "" {
		return "", nil, false, false
	}
	selectors, hasBalancer := balancerSelectorForState(st, srv)
	if !hasBalancer || len(selectors) == 0 {
		return "", nil, false, false
	}
	matchedCount := 0
	for _, n := range srv.Nodes {
		tag := strings.TrimSpace(n.Tag)
		if tag == "" || isServerBalancerTag(st, srv, tag) {
			continue
		}
		if matchesBalancerSelector(tag, selectors) {
			matchedCount++
			if matchedCount > 1 {
				return balancerTag, srv, true, false
			}
		}
	}
	return "", nil, false, false
}

func (a *Actor) armDriftTimer(st *actorState) {
	if st.state == StateIdle || st.state == StateStopping || st.state == StateOffline || st.state == StateSuspended || st.state == StateAttention || st.state == StateFault ||
		st.state == StateProbing || st.state == StateStarting || st.state == StateSwitching || st.state == StateFailover || st.state == StateQuarantine {
		stopTimer(&st.driftTimer, &st.driftC)
		return
	}
	now := a.cfg.now()
	hasQuarantine := st.quarantine.HasActivePrefix("node:", now) || st.quarantine.HasActivePrefix("entry:", now)
	needStandby := false
	standbyStoreErr := false
	if st.state == StateConnectedVerified {
		_, _, needStandby, standbyStoreErr = a.poolStandbyEligible(st)
		if !standbyStoreErr {
			st.standbyStoreRetryCount = 0
		}
	}
	if !st.overrideActive && !hasQuarantine && !needStandby && !standbyStoreErr {
		stopTimer(&st.driftTimer, &st.driftC)
		return
	}
	if st.driftCheckToken != 0 {
		stopTimer(&st.driftTimer, &st.driftC)
		return
	}
	interval := a.driftCheckIntervalForState(st)
	if !st.overrideActive && !hasQuarantine && !needStandby && standbyStoreErr {
		interval = boundedStandbyStoreRetryInterval(interval, st.standbyStoreRetryCount)
	}
	if exp, ok := st.quarantine.NextExpiry(now); ok {
		if rem := exp.Sub(now); rem > 0 && rem < interval {
			interval = rem
		}
	}
	if interval <= 0 {
		interval = time.Millisecond
	}
	resetTimer(&st.driftTimer, &st.driftC, interval)
}

func driftedActualTargets(info *BalancerInfo, pinnedNodeTag, balancerTag, proxyFallbackTag string, balancerTags []string) map[string]bool {
	if info == nil {
		return nil
	}
	if ov := strings.TrimSpace(info.OverrideTarget); ov != "" {
		if ov != pinnedNodeTag && ov != balancerTag && !slices.Contains(balancerTags, ov) {
			return map[string]bool{ov: true}
		}
		return nil
	}
	uniquePT := resolveUniquePrincipleTarget(nil, balancerTag, balancerTags, proxyFallbackTag, info.PrincipleTargets)
	if uniquePT != "" && uniquePT != pinnedNodeTag {
		return map[string]bool{uniquePT: true}
	}
	return nil
}

type driftSnap struct {
	gen              uint64
	launchID         uint64
	apiPort          int
	entryID          string
	balancerTag      string
	proxyFallbackTag string
	balancerTags     []string
	activeTag        string
	pinnedNodeTag    string
	overrideActive   bool
	clearRPCDone     bool
	rpcInFlight      bool
	netEpoch         uint64
	expiredKeys      []string
	wantStandby      bool
	standbyStoreErr  bool
	standbySeq       uint64
	infoSeq          uint64
}

func (a *Actor) driftObservationMatches(st *actorState, snap driftSnap) bool {
	if st == nil || snap.infoSeq == 0 || snap.launchID == 0 {
		return false
	}
	if st.generation != snap.gen ||
		st.activeWatchdogNetEpoch != snap.netEpoch ||
		st.mode == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET ||
		a.activeLaunchID.Load() != snap.launchID ||
		a.stopUnconfirmed.Load() ||
		a.cfg.runner == nil ||
		!a.cfg.runner.IsRunning() ||
		st.activePatch == nil ||
		st.activePatch.Ports.APIPort != snap.apiPort ||
		a.sessionEntryID(st) != snap.entryID ||
		st.activeTag != snap.activeTag ||
		st.overrideActive != snap.overrideActive ||
		st.pinnedNodeTag != snap.pinnedNodeTag ||
		st.clearOverrideRPCDone ||
		st.clearOverrideToken != 0 ||
		st.state == StateSwitching ||
		!IsActiveState(st.state) {
		return false
	}
	if snap.overrideActive {
		return st.pinnedBalancerTag == snap.balancerTag
	}
	return st.activeBalancerTag == "" || st.activeBalancerTag == snap.balancerTag
}

func isFreshDriftObservation(st *actorState, infoSeq uint64) bool {
	return st != nil && infoSeq > st.driftObservedSeq && infoSeq > st.driftResolvedSeq
}

func isLatestDriftObservation(st *actorState, infoSeq uint64) bool {
	return st != nil && infoSeq >= st.driftObservedSeq && infoSeq >= st.driftResolvedSeq
}

func hasNonEmptyTarget(targets []string) bool {
	for _, t := range targets {
		if strings.TrimSpace(t) != "" {
			return true
		}
	}
	return false
}

func (a *Actor) finishDriftClearPersist(st *actorState, snapGen, snapLaunchID uint64, entryID, balancerTag string, apiPort int, clearToken uint64) error {
	if clearToken != 0 && st.clearOverrideToken == clearToken {
		st.clearOverrideToken = 0
	}
	now := a.cfg.now()
	ownerID := a.sessionEntryID(st)
	sameProcess := st.state != StateSwitching &&
		IsActiveState(st.state) &&
		st.mode != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET &&
		snapLaunchID != 0 &&
		a.activeLaunchID.Load() == snapLaunchID &&
		st.activePatch != nil &&
		(apiPort <= 0 || st.activePatch.Ports.APIPort == apiPort) &&
		a.cfg.runner != nil &&
		a.cfg.runner.IsRunning() &&
		!a.stopUnconfirmed.Load() &&
		st.overrideActive &&
		!st.userPinnedOverride &&
		!st.overrideInFlight &&
		(entryID == "" || ownerID == entryID) &&
		(balancerTag == "" || st.pinnedBalancerTag == balancerTag) &&
		(ownerID == "" || !st.quarantine.HasActivePrefix("node:"+ownerID+":", now))
	if !sameProcess {
		if clearToken != 0 && st.generation == snapGen && !st.userPinnedOverride && !st.overrideInFlight {
			clearStandbyPool(st)
			st.driftedTargets = nil
			st.driftResolvedSeq = st.balancerInfoSeq
			st.driftRepairToken = 0
			if st.state == StateDegraded &&
				snapLaunchID != 0 &&
				a.activeLaunchID.Load() == snapLaunchID &&
				st.overrideActive &&
				(entryID == "" || ownerID == entryID) &&
				(balancerTag == "" || st.pinnedBalancerTag == balancerTag) {
				// OverrideBalancerTarget("") already cleared the override in Xray while
				// node quarantine arrived; reflect unpinned state so drift checks don't re-pin.
				st.overrideActive = false
				st.pinnedNodeTag = ""
				st.pinnedBalancerTag = ""
			}
		}
		a.syncWatchdogTelemetry(st)
		return nil
	}
	if st.generation != snapGen &&
		st.state != StateApplying &&
		!(st.state == StateVerifying && st.fromApplying) &&
		st.state != StateConnectedVerified {
		return nil
	}
	st.clearOverrideRPCDone = true
	st.driftedTargets = nil
	st.driftResolvedSeq = st.balancerInfoSeq
	st.driftRepairToken = 0
	clearStandbyPool(st)
	targetTag := st.activeTag
	if st.activeBalancerTag != "" {
		targetTag = st.activeBalancerTag
	} else if balancerTag != "" {
		targetTag = balancerTag
	}
	if st.prevWorkingSettings != nil && (st.prevWorkingEntryID == "" || st.prevWorkingEntryID == ownerID) && st.prevWorkingMode != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
		st.prevWorkingOverrideActive = false
		st.prevWorkingUserPinned = false
		st.prevWorkingPinnedBalancer = ""
		st.prevWorkingPinnedNode = ""
		if targetTag != "" {
			st.prevWorkingTag = targetTag
		}
	}
	if ownerID != "" && targetTag != "" {
		if dbErr := updateServerActiveTag(a.ctx, a.cfg.store, ownerID, targetTag); dbErr != nil {
			log.Printf("orchestrator: failed to persist active_outbound_tag on quarantine expiry: %v", dbErr)
			st.clearTagPersistFailures++
			if st.clearTagPersistFailures >= a.tagPersistRetryLimit() {
				st.clearOverrideRPCDone = false
				a.failToFaultFromActive(st, enginev1.ReasonCode_REASON_CODE_CORE_CRASH, dbErr.Error())
				return dbErr
			}
			// Keep overrideActive and drift timer armed so subsequent drift ticks retry SQLite without repeating RPC.
			a.armDriftTimer(st)
			return dbErr
		}
	}
	st.clearTagPersistFailures = 0
	st.clearOverrideRPCDone = false
	st.overrideActive = false
	st.userPinnedOverride = false
	st.pinnedNodeTag = ""
	st.pinnedBalancerTag = ""
	st.activeTag = targetTag
	clearStandbyPool(st)
	if a.cfg.watchdog != nil && st.watchdogActive && st.activePatch != nil && a.cfg.runner != nil && a.cfg.runner.IsRunning() && IsActiveState(st.state) {
		a.stopWatchdogSession(st)
		if wErr := a.startWatchdogSession(st, WatchdogStartParams{
			EntryID:     ownerID,
			OutboundTag: st.activeTag,
			PoolTags:    a.poolTagsForState(st, st.activeTag),
			Ports:       st.activePatch.Ports,
			ProbeAuth:   st.activePatch.ProbeAuth,
			Profile:     st.settings.GetWatchdogProfile(),
		}); wErr != nil {
			log.Printf("orchestrator: watchdog restart failed on quarantine expiry: %v", wErr)
			a.handleWatchdogStartFailureOnSwitch(st, wErr, "watchdog restart failed on quarantine expiry")
			return nil
		}
	}
	a.armDriftTimer(st)
	a.syncWatchdogTelemetry(st)
	return nil
}

// CheckBalancerDrift verifies quarantine expirations, guards OverrideBalancerTarget
// against burstObservatory drift, clears the override with an empty target on expiry,
// and refreshes the pool hot-standby recommendation from GetBalancerInfo.PrincipleTargets.
func (a *Actor) CheckBalancerDrift(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	snap, err := callActor(a, ctx, func(st *actorState) driftSnap {
		now := a.cfg.now()
		expired := st.quarantine.ClearExpired(now)
		for _, k := range expired {
			if strings.HasPrefix(k, "entry:") {
				_ = updateServerQuarantine(a.ctx, a.cfg.store, strings.TrimPrefix(k, "entry:"), 0)
			}
		}

		ownerID := a.sessionEntryID(st)
		prefix := "node:" + ownerID + ":"
		qTags := make(map[string]bool)
		var srv *store.StoredServer
		var srvErr error
		if a.cfg.subStore != nil && ownerID != "" {
			srv, srvErr = a.cfg.subStore.GetServer(a.ctx, ownerID)
			if srvErr == nil {
				for _, n := range srv.Nodes {
					if st.quarantine.IsQuarantined(nodeQuarantineKey(ownerID, n.Tag), now) {
						qTags[n.Tag] = true
					}
				}
			}
		}

		hasActiveEntryNodeQuarantine := ownerID != "" && st.quarantine.HasActivePrefix(prefix, now)
		shouldClearOverride := st.overrideActive && !st.userPinnedOverride && len(qTags) == 0 && !hasActiveEntryNodeQuarantine
		balancerTag := st.pinnedBalancerTag
		if balancerTag == "" {
			balancerTag = activeBalancerTagForState(st, srv)
		}
		rpcInFlight := st.clearOverrideToken != 0 || st.driftRepairToken != 0
		var proxyFallbackTag string
		var balancerTags []string
		if balancerTag != "" {
			proxyFallbackTag = balancerProxyFallbackTag(srv, st.activePatch, balancerTag)
		}
		if srv != nil && len(srv.BalancerTags) > 0 {
			balancerTags = append([]string(nil), srv.BalancerTags...)
		}
		out := driftSnap{
			gen:              st.generation,
			entryID:          ownerID,
			balancerTag:      balancerTag,
			proxyFallbackTag: proxyFallbackTag,
			balancerTags:     balancerTags,
			activeTag:        st.activeTag,
			pinnedNodeTag:    st.pinnedNodeTag,
			overrideActive:   st.overrideActive,
			clearRPCDone:     st.clearOverrideRPCDone,
			rpcInFlight:      rpcInFlight,
			netEpoch:         st.activeWatchdogNetEpoch,
			expiredKeys:      expired,
		}
		if st.state != StateSwitching &&
			IsActiveState(st.state) &&
			st.state != StateProbing &&
			st.state != StateStarting &&
			st.state != StateFailover &&
			st.state != StateQuarantine &&
			st.mode != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET &&
			st.activePatch != nil &&
			st.activePatch.Ports.APIPort > 0 &&
			a.cfg.runner != nil &&
			a.cfg.runner.IsRunning() &&
			!a.stopUnconfirmed.Load() {
			out.apiPort = st.activePatch.Ports.APIPort
			out.launchID = a.activeLaunchID.Load()
			if shouldClearOverride && st.pinnedBalancerTag != "" && !st.clearOverrideRPCDone && !rpcInFlight && ctx.Err() == nil && a.cfg.routing != nil {
				clearStandbyPool(st)
			}
			if !st.clearOverrideRPCDone && !rpcInFlight && !(shouldClearOverride && st.pinnedBalancerTag != "") {
				_, _, eligible, storeErr := a.poolStandbyEligibleWithServer(st, srv, srvErr)
				out.standbyStoreErr = storeErr
				wantStandbyState := st.state == StateConnectedVerified ||
					st.state == StateConnectedUnverified ||
					(st.state == StateDegraded && st.overrideActive && st.pinnedNodeTag != "")
				if eligible && wantStandbyState {
					out.wantStandby = true
					st.standbyReqSeq++
					out.standbySeq = st.standbyReqSeq
					st.standbyStoreRetryCount = 0
				} else if storeErr && st.state == StateConnectedVerified {
					if st.standbyStoreRetryCount < 3 {
						st.standbyStoreRetryCount++
					}
				} else if !storeErr {
					st.standbyStoreRetryCount = 0
				}
			}
			if !rpcInFlight && balancerTag != "" && a.cfg.routing != nil &&
				((!st.clearOverrideRPCDone && st.overrideActive && !(shouldClearOverride && st.pinnedBalancerTag != "") && st.pinnedNodeTag != "") || out.wantStandby) {
				st.balancerInfoSeq++
				out.infoSeq = st.balancerInfoSeq
			}
		}
		if shouldClearOverride && st.pinnedBalancerTag != "" {
			out.pinnedNodeTag = ""
		}
		return out
	})
	if err != nil {
		if !errors.Is(err, ErrActorClosed) && a.ctx.Err() == nil {
			rearm := func(st *actorState) {
				a.armDriftTimer(st)
			}
			select {
			case <-a.ctx.Done():
			case a.cmdCh <- rearm:
			default:
				go a.post(rearm)
			}
		}
		return err
	}

	if snap.overrideActive && snap.pinnedNodeTag == "" && snap.clearRPCDone {
		persistErr, callErr := callActor(a, a.ctx, func(st *actorState) error {
			if !st.clearOverrideRPCDone || !st.overrideActive || st.userPinnedOverride || st.state == StateSwitching || !IsActiveState(st.state) {
				return nil
			}
			return a.finishDriftClearPersist(st, snap.gen, snap.launchID, snap.entryID, snap.balancerTag, snap.apiPort, 0)
		})
		if callErr != nil {
			return callErr
		}
		return persistErr
	}

	var standbyInfo *BalancerInfo
	var standbyFetchedAt time.Time
	var observedCleanDriftCheck bool
	var observedAutoPoolCheck bool
	var unexpectedOverride string
	if a.cfg.routing != nil && snap.apiPort > 0 && snap.balancerTag != "" && !snap.rpcInFlight {
		if snap.overrideActive && snap.pinnedNodeTag == "" {
			// Quarantine expired -> clear OverrideBalancerTarget with empty target so pool regains control.
			a.routingMu.Lock()
			clearToken, checkErr := callActor(a, a.ctx, func(st *actorState) uint64 {
				if ctx.Err() != nil {
					return 0
				}
				now := a.cfg.now()
				ownerID := a.sessionEntryID(st)
				prefix := "node:" + ownerID + ":"
				valid := st.generation == snap.gen &&
					st.overrideActive &&
					!st.clearOverrideRPCDone &&
					st.clearOverrideToken == 0 &&
					st.driftRepairToken == 0 &&
					!st.userPinnedOverride &&
					st.state != StateSwitching &&
					IsActiveState(st.state) &&
					st.pinnedBalancerTag == snap.balancerTag &&
					st.activePatch != nil &&
					st.activePatch.Ports.APIPort == snap.apiPort &&
					snap.launchID != 0 &&
					a.activeLaunchID.Load() == snap.launchID &&
					!a.stopUnconfirmed.Load() &&
					a.cfg.runner != nil &&
					a.cfg.runner.IsRunning() &&
					(ownerID == "" || !st.quarantine.HasActivePrefix(prefix, now))
				if !valid {
					return 0
				}
				clearStandbyPool(st)
				st.clearOverrideSeq++
				st.clearOverrideToken = st.clearOverrideSeq
				return st.clearOverrideToken
			})
			if checkErr != nil {
				a.routingMu.Unlock()
				return checkErr
			}
			if clearToken != 0 {
				cErr := a.cfg.routing.OverrideBalancerTarget(ctx, snap.apiPort, snap.balancerTag, "")
				if cErr == nil {
					persistErr, callErr := callActor(a, a.ctx, func(st *actorState) error {
						return a.finishDriftClearPersist(st, snap.gen, snap.launchID, snap.entryID, snap.balancerTag, snap.apiPort, clearToken)
					})
					a.routingMu.Unlock()
					if callErr != nil {
						return callErr
					}
					return persistErr
				}
				_, clearCallErr := callActor(a, a.ctx, func(st *actorState) struct{} {
					if st.clearOverrideToken == clearToken {
						st.clearOverrideToken = 0
					}
					if st.generation == snap.gen {
						a.armDriftTimer(st)
					}
					a.syncWatchdogTelemetry(st)
					return struct{}{}
				})
				a.routingMu.Unlock()
				if clearCallErr != nil {
					return clearCallErr
				}
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return cErr
			}
			a.routingMu.Unlock()
		} else if (!snap.clearRPCDone && snap.overrideActive && snap.pinnedNodeTag != "") || snap.wantStandby {
			info, gErr := a.cfg.routing.GetBalancerInfo(ctx, snap.apiPort, snap.balancerTag)
			if gErr == nil && info != nil && (info.Tag == "" || info.Tag == snap.balancerTag) {
				var drifted bool
				if snap.overrideActive && snap.pinnedNodeTag != "" {
					// Quarantine on the pinned node itself (e.g. while already in StateDegraded)
					// must not be treated as override drift when Xray still matches pinnedNodeTag.
					drifted = strings.TrimSpace(info.OverrideTarget) != snap.pinnedNodeTag
				} else if !snap.overrideActive {
					observedAutoPoolCheck = true
					if ov := strings.TrimSpace(info.OverrideTarget); ov != "" && ov != snap.balancerTag {
						unexpectedOverride = ov
					}
				}
				if !drifted {
					standbyInfo = info
					standbyFetchedAt = a.cfg.now()
				}
				if snap.overrideActive && snap.pinnedNodeTag != "" {
					if !drifted {
						if ctx.Err() == nil {
							observedCleanDriftCheck = true
						}
					} else {
						actualTargets := driftedActualTargets(info, snap.pinnedNodeTag, snap.balancerTag, snap.proxyFallbackTag, snap.balancerTags)
						a.routingMu.Lock()
						repairToken, checkErr := callActor(a, a.ctx, func(st *actorState) uint64 {
							if ctx.Err() != nil ||
								!a.driftObservationMatches(st, snap) ||
								!isFreshDriftObservation(st, snap.infoSeq) {
								return 0
							}
							clearStandbyPool(st)
							st.driftedTargets = actualTargets
							st.driftObservedSeq = snap.infoSeq
							now := a.cfg.now()
							ownerID := a.sessionEntryID(st)
							if st.state == StateDegraded ||
								st.driftRepairToken != 0 ||
								(ownerID != "" && st.quarantine.IsQuarantined(nodeQuarantineKey(ownerID, st.pinnedNodeTag), now)) {
								return 0
							}
							st.driftRepairSeq++
							st.driftRepairToken = st.driftRepairSeq
							return st.driftRepairToken
						})
						if checkErr != nil {
							a.routingMu.Unlock()
							return checkErr
						}
						if repairToken != 0 {
							repairErr := a.cfg.routing.OverrideBalancerTarget(ctx, snap.apiPort, snap.balancerTag, snap.pinnedNodeTag)
							_, postErr := callActor(a, a.ctx, func(st *actorState) struct{} {
								if st.driftRepairToken == repairToken {
									st.driftRepairToken = 0
								}
								if repairErr == nil &&
									st.generation == snap.gen &&
									st.overrideActive &&
									!st.clearOverrideRPCDone &&
									st.pinnedBalancerTag == snap.balancerTag &&
									st.pinnedNodeTag == snap.pinnedNodeTag &&
									st.driftObservedSeq <= snap.infoSeq {
									st.driftedTargets = nil
									if snap.infoSeq > st.driftResolvedSeq {
										st.driftResolvedSeq = snap.infoSeq
									}
								}
								if st.generation == snap.gen {
									a.armDriftTimer(st)
								}
								a.syncWatchdogTelemetry(st)
								return struct{}{}
							})
							a.routingMu.Unlock()
							if postErr != nil {
								return postErr
							}
							if repairErr != nil {
								if ctx.Err() != nil {
									return ctx.Err()
								}
								return repairErr
							}
						} else {
							a.routingMu.Unlock()
						}
					}
				}
			}
		}
	}

	_, callErr := callActor(a, a.ctx, func(st *actorState) struct{} {
		a.applyBalancerObservation(st, ctx, snap, observedCleanDriftCheck, observedAutoPoolCheck, unexpectedOverride, standbyInfo, standbyFetchedAt)
		if st.generation == snap.gen {
			a.armDriftTimer(st)
		}
		a.syncWatchdogTelemetry(st)
		return struct{}{}
	})
	if callErr != nil {
		return callErr
	}
	return ctx.Err()
}

func retainFreshOrderFromCachedStandby(
	prev *standbyPoolCache,
	entryID string,
	balancerTag string,
	rawTargets []string,
	fetchedAt time.Time,
) *standbyPoolCache {
	if prev == nil || prev.entryID != entryID || prev.balancerTag != balancerTag || len(prev.targets) == 0 || len(rawTargets) == 0 {
		return nil
	}
	allowed := make(map[string]bool, len(prev.targets))
	for _, t := range prev.targets {
		if t = strings.TrimSpace(t); t != "" {
			allowed[t] = true
		}
	}
	kept := make([]string, 0, len(prev.targets))
	seen := make(map[string]bool, len(rawTargets))
	for _, raw := range rawTargets {
		tag := strings.TrimSpace(raw)
		if tag == "" || seen[tag] || !allowed[tag] {
			continue
		}
		seen[tag] = true
		kept = append(kept, tag)
	}
	if len(kept) == 0 {
		return nil
	}
	return &standbyPoolCache{
		entryID:     entryID,
		balancerTag: balancerTag,
		targets:     kept,
		updatedAt:   fetchedAt,
	}
}

func (a *Actor) applyBalancerObservation(
	st *actorState,
	opCtx context.Context,
	snap driftSnap,
	observedCleanDriftCheck bool,
	observedAutoPoolCheck bool,
	unexpectedOverride string,
	standbyInfo *BalancerInfo,
	standbyFetchedAt time.Time,
) {
	validObservation := opCtx.Err() == nil &&
		st.driftRepairToken == 0 &&
		a.driftObservationMatches(st, snap)
	if validObservation && isFreshDriftObservation(st, snap.infoSeq) {
		if observedCleanDriftCheck && snap.overrideActive && snap.pinnedNodeTag != "" {
			st.driftedTargets = nil
			st.driftResolvedSeq = snap.infoSeq
		} else if observedAutoPoolCheck && !snap.overrideActive {
			if unexpectedOverride != "" && !isServerBalancerTag(st, nil, unexpectedOverride) && !slices.Contains(snap.balancerTags, unexpectedOverride) {
				st.driftedTargets = map[string]bool{unexpectedOverride: true}
				st.driftObservedSeq = snap.infoSeq
			} else {
				st.driftedTargets = nil
				st.driftResolvedSeq = snap.infoSeq
			}
		}
	}
	if standbyInfo == nil ||
		!validObservation ||
		!isLatestDriftObservation(st, snap.infoSeq) ||
		(st.overrideActive && len(st.driftedTargets) > 0) ||
		(snap.wantStandby && snap.standbySeq <= st.standbyPublishedSeq) ||
		(st.state != StateConnectedVerified && st.state != StateConnectedUnverified && st.state != StateDegraded) {
		return
	}

	now := a.cfg.now()
	ttl := a.effectiveStandbyTTL(st)
	if !isStandbyTimestampFresh(now, standbyFetchedAt, ttl) {
		if snap.wantStandby {
			st.standbyPublishedSeq = snap.standbySeq
		}
		st.standbyPool = nil
		return
	}

	if !snap.wantStandby {
		if !snap.standbyStoreErr || !hasNonEmptyTarget(standbyInfo.PrincipleTargets) {
			st.standbyPool = nil
			return
		}
		st.standbyPool = retainFreshOrderFromCachedStandby(st.standbyPool, snap.entryID, snap.balancerTag, standbyInfo.PrincipleTargets, standbyFetchedAt)
		return
	}

	// Exclude revoked targets before the second store read so opCtx cancellation
	// during GetServer cannot leave revoked targets paired with updated override state.
	st.standbyPublishedSeq = snap.standbySeq
	if !hasNonEmptyTarget(standbyInfo.PrincipleTargets) {
		st.standbyPool = nil
	} else {
		st.standbyPool = retainFreshOrderFromCachedStandby(st.standbyPool, snap.entryID, snap.balancerTag, standbyInfo.PrincipleTargets, standbyFetchedAt)
	}

	var srv *store.StoredServer
	var srvErr error
	if a.cfg.subStore != nil && snap.entryID != "" {
		srv, srvErr = a.cfg.subStore.GetServer(a.ctx, snap.entryID)
	}
	now = a.cfg.now()
	ttl = a.effectiveStandbyTTL(st)
	if opCtx.Err() != nil {
		return
	}
	if !isStandbyTimestampFresh(now, standbyFetchedAt, ttl) {
		st.standbyPool = nil
		return
	}
	if srvErr == nil {
		if activeBalancerTagForState(st, srv) != snap.balancerTag {
			st.standbyPool = nil
			return
		}
		if !st.overrideActive && unexpectedOverride != "" && isServerBalancerTag(st, srv, unexpectedOverride) {
			st.driftedTargets = nil
			if snap.infoSeq > st.driftResolvedSeq {
				st.driftResolvedSeq = snap.infoSeq
			}
		}
		targets := sanitizeStandbyTargets(st, srv, snap.balancerTag, standbyInfo.PrincipleTargets)
		if len(targets) == 0 {
			st.standbyPool = nil
			return
		}
		st.standbyPool = &standbyPoolCache{
			entryID:     snap.entryID,
			balancerTag: snap.balancerTag,
			targets:     targets,
			updatedAt:   standbyFetchedAt,
		}
		return
	}

	if errors.Is(srvErr, store.ErrNotFound) || !hasNonEmptyTarget(standbyInfo.PrincipleTargets) {
		st.standbyPool = nil
		return
	}
	st.standbyPool = retainFreshOrderFromCachedStandby(st.standbyPool, snap.entryID, snap.balancerTag, standbyInfo.PrincipleTargets, standbyFetchedAt)
}

func hasBlockDomainRule(rules *enginev1.RulesConfig) bool {
	if rules == nil {
		return false
	}
	for _, dr := range rules.GetDomainRules() {
		if dr.GetAction() == enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_BLOCK {
			return true
		}
	}
	return false
}

func extractOutboundTags(cfg map[string]any) map[string]string {
	out := make(map[string]string)
	if cfg == nil {
		return out
	}
	rawOutbounds, ok := cfg["outbounds"].([]any)
	if !ok {
		return out
	}
	for _, item := range rawOutbounds {
		ob, ok := item.(map[string]any)
		if !ok {
			continue
		}
		tag := strings.TrimSpace(strMapVal(ob, "tag"))
		if tag == "" {
			continue
		}
		out[tag] = strings.ToLower(strings.TrimSpace(strMapVal(ob, "protocol")))
	}
	return out
}

func outboundTagSetsEqual(prevCfg, nextCfg map[string]any) bool {
	return maps.Equal(extractOutboundTags(prevCfg), extractOutboundTags(nextCfg))
}

func settingsCanHotApplyViaAddRule(oldS, newS *enginev1.Settings) bool {
	if oldS == nil || newS == nil {
		return false
	}
	return oldS.GetDefaultMode() == newS.GetDefaultMode() &&
		systemProxyEnabled(oldS) == systemProxyEnabled(newS) &&
		oldS.GetMtu() == newS.GetMtu() &&
		oldS.GetIpv6Policy() == newS.GetIpv6Policy() &&
		oldS.GetBootstrapDns() == newS.GetBootstrapDns() &&
		hasBlockDomainRule(oldS.GetRules()) == hasBlockDomainRule(newS.GetRules())
}

func extractRoutingRulesSlice(cfg map[string]any) []map[string]any {
	if cfg == nil {
		return nil
	}
	routing, ok := cfg["routing"].(map[string]any)
	if !ok {
		return nil
	}
	rawRules, ok := routing["rules"].([]any)
	if !ok {
		return nil
	}
	out := make([]map[string]any, 0, len(rawRules))
	for _, item := range rawRules {
		if rm, ok := item.(map[string]any); ok {
			out = append(out, rm)
		}
	}
	return out
}

func (a *Actor) launchApplyRulesWorker(
	st *actorState,
	gen uint64,
	srv store.StoredServer,
	prevPatch *patcher.PatchResult,
	settings *enginev1.Settings,
	mode enginev1.ConnectionMode,
	targetTag string,
) {
	cancelFn(&st.opCancel)
	opCtx, cancel := context.WithCancel(a.ctx)
	st.opCancel = cancel
	zapretDir := a.cfg.zapretDir

	go func() {
		var patchRes *patcher.PatchResult
		var addErr error
		if systemProxyEnabled(settings) != (prevPatch.Ports.SystemProxyPort != 0) {
			// Settings may have changed during verification; AddRule cannot replace inbounds.
			addErr = fmt.Errorf("active transport changed; hot AddRule rejected")
		} else if err := a.materializeServer(opCtx, &srv); err != nil {
			addErr = err
		} else {
			var pErr error
			patchRes, pErr = a.cfg.patcher.Patch(srv.RawJSON, patcher.PatchOptions{
				Mode:           mode,
				Rules:          settings.GetRules(),
				MTU:            settings.GetMtu(),
				BootstrapDNS:   settings.GetBootstrapDns(),
				TransportMode:  settings.GetTransportMode(),
				Ipv6Policy:     settings.GetIpv6Policy(),
				ZapretDir:      zapretDir,
				TargetProbeTag: pickProbeTargetTag(srv, targetTag),
				FixedPorts:     &prevPatch.Ports,
				ProbeAuth:      &prevPatch.ProbeAuth,
			})
			if pErr == nil && !outboundTagSetsEqual(prevPatch.Config, patchRes.Config) {
				addErr = fmt.Errorf("patched outbound tag set changed; hot AddRule rejected")
			} else if pErr == nil && a.cfg.routing != nil {
				rules := extractRoutingRulesSlice(patchRes.Config)
				addErr = a.cfg.routing.AddRule(opCtx, prevPatch.Ports.APIPort, rules, false)
			} else if pErr != nil {
				addErr = pErr
			} else {
				addErr = fmt.Errorf("routing client unavailable")
			}
		}

		if opCtx.Err() != nil {
			return
		}
		a.post(func(cur *actorState) {
			if cur.generation != gen || cur.state != StateApplying {
				return
			}
			if addErr == nil {
				cur.activePatch = patchRes
				if _, tErr := a.transition(cur, EventApplySubmitted, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "hot-applied rules via RoutingService.AddRule"); tErr != nil {
					return
				}
				resetTimer(&cur.rollbackTimer, &cur.rollbackC, a.cfg.timers.ApplyingRollbackTimeout)
				a.beginPhase2(cur, gen, true, false)
				return
			}
			// Fallback to fast core restart when AddRule is unavailable or rejected.
			cur.coreExited = nil
			cur.activePatch = nil
			nextTargetTag := a.consumeClearedOverrideOnProcessReplace(cur, &srv)
			a.stopWatchdogSession(cur)
			if stopErr := a.stopRunnerChecked(context.Background()); stopErr != nil {
				a.handleApplyTimeout(cur)
				return
			}
			a.launchStartWorker(cur, gen, srv, mode, nextTargetTag, true)
		})
	}()
}

func (a *Actor) poolTagsForState(st *actorState, outboundTag string) []string {
	var srv *store.StoredServer
	if ownerID := a.sessionEntryID(st); a.cfg.subStore != nil && st != nil && ownerID != "" {
		srv, _ = a.cfg.subStore.GetServer(a.ctx, ownerID)
	}
	var patchRes *patcher.PatchResult
	var balHint, pinHint string
	if st != nil {
		patchRes = st.activePatch
		balHint = st.activeBalancerTag
		pinHint = st.pinnedBalancerTag
	}
	return poolTagsForTarget(srv, patchRes, outboundTag, balHint, pinHint)
}

func poolTagsForTarget(srv *store.StoredServer, patchRes *patcher.PatchResult, outboundTag string, balancerHints ...string) []string {
	target := strings.TrimSpace(outboundTag)
	if target == "" {
		return nil
	}
	isBalancer := srv != nil && slices.Contains(srv.BalancerTags, target)
	for _, h := range balancerHints {
		if strings.TrimSpace(h) == target {
			isBalancer = true
			break
		}
	}

	var selectors []string
	var fallbackTag string
	var proxyTags []string
	if patchRes != nil && patchRes.Config != nil {
		if routing, ok := patchRes.Config["routing"].(map[string]any); ok {
			if balancers, ok := routing["balancers"].([]any); ok {
				for _, item := range balancers {
					b, ok := item.(map[string]any)
					if !ok {
						continue
					}
					if strings.TrimSpace(strMapVal(b, "tag")) == target {
						isBalancer = true
						selectors = toStringSlice(b["selector"])
						fallbackTag = strings.TrimSpace(strMapVal(b, "fallbackTag"))
						break
					}
				}
			}
		}
		if rawOutbounds, ok := patchRes.Config["outbounds"].([]any); ok {
			for _, item := range rawOutbounds {
				ob, ok := item.(map[string]any)
				if !ok {
					continue
				}
				tag := strings.TrimSpace(strMapVal(ob, "tag"))
				protoName := strings.ToLower(strings.TrimSpace(strMapVal(ob, "protocol")))
				if tag == "" || protoName == "" || protoName == "freedom" || protoName == "blackhole" || protoName == "dns" {
					continue
				}
				proxyTags = append(proxyTags, tag)
			}
		}
	}
	if !isBalancer {
		return nil
	}
	if len(proxyTags) == 0 && srv != nil {
		for _, n := range srv.Nodes {
			if tag := strings.TrimSpace(n.Tag); tag != "" {
				proxyTags = append(proxyTags, tag)
			}
		}
	}
	var out []string
	seen := make(map[string]struct{}, len(proxyTags))
	for _, tag := range proxyTags {
		if len(selectors) > 0 {
			matched := (fallbackTag != "" && tag == fallbackTag) || matchesBalancerSelector(tag, selectors)
			if !matched {
				continue
			}
		}
		if _, dup := seen[tag]; dup {
			continue
		}
		seen[tag] = struct{}{}
		out = append(out, tag)
	}
	return out
}

func matchesBalancerSelector(tag string, selectors []string) bool {
	for _, sel := range selectors {
		if sel != "" && strings.HasPrefix(tag, sel) {
			return true
		}
	}
	return false
}

func balancerSelectorFromConfig(cfg map[string]any, balancerTag string) ([]string, bool) {
	if cfg == nil || balancerTag == "" {
		return nil, false
	}
	routing, ok := cfg["routing"].(map[string]any)
	if !ok {
		return nil, false
	}
	balancers, ok := routing["balancers"].([]any)
	if !ok {
		return nil, false
	}
	for _, item := range balancers {
		b, ok := item.(map[string]any)
		if !ok {
			continue
		}
		if strings.TrimSpace(strMapVal(b, "tag")) == balancerTag {
			return toStringSlice(b["selector"]), true
		}
	}
	return nil, false
}

func activeBalancerTagForState(st *actorState, srv *store.StoredServer) string {
	var balancerTag string
	if st != nil {
		balancerTag = st.pinnedBalancerTag
		if balancerTag == "" {
			balancerTag = st.activeBalancerTag
		}
	}
	if balancerTag == "" && srv != nil && len(srv.BalancerTags) > 0 {
		balancerTag = srv.BalancerTags[0]
	}
	return balancerTag
}

func balancerStrategyType(st *actorState, srv *store.StoredServer, balancerTag string) string {
	findInConfig := func(cfg map[string]any) string {
		if cfg == nil {
			return ""
		}
		routing, ok := cfg["routing"].(map[string]any)
		if !ok {
			return ""
		}
		balancers, ok := routing["balancers"].([]any)
		if !ok {
			return ""
		}
		for _, item := range balancers {
			b, ok := item.(map[string]any)
			if !ok {
				continue
			}
			if strings.TrimSpace(strMapVal(b, "tag")) == balancerTag {
				if strat, ok := b["strategy"].(map[string]any); ok {
					return strings.ToLower(strings.TrimSpace(strMapVal(strat, "type")))
				}
				return ""
			}
		}
		return ""
	}
	if st != nil && st.activePatch != nil && st.activePatch.Config != nil {
		if t := findInConfig(st.activePatch.Config); t != "" {
			return t
		}
	}
	if srv != nil && len(srv.RawJSON) > 0 {
		var cfg map[string]any
		if err := json.Unmarshal(srv.RawJSON, &cfg); err == nil {
			return findInConfig(cfg)
		}
	}
	return ""
}

func sanitizeStandbyTargets(
	st *actorState,
	srv *store.StoredServer,
	balancerTag string,
	rawTargets []string,
) []string {
	if srv == nil || balancerTag == "" || len(rawTargets) == 0 {
		return nil
	}
	selectors, hasBalancer := balancerSelectorForState(st, srv)
	if !hasBalancer || len(selectors) == 0 {
		return nil
	}
	validNodes := make(map[string]bool, len(srv.Nodes))
	for _, n := range srv.Nodes {
		tag := strings.TrimSpace(n.Tag)
		if tag == "" || isServerBalancerTag(st, srv, tag) {
			continue
		}
		if matchesBalancerSelector(tag, selectors) {
			validNodes[tag] = true
		}
	}
	if len(validNodes) <= 1 {
		return nil
	}

	strat := balancerStrategyType(st, srv, balancerTag)
	if strat == "random" {
		return nil
	}
	hasHealthStrategy := strat == "leastping" || strat == "leastload"

	out := make([]string, 0, len(rawTargets))
	seen := make(map[string]bool, len(rawTargets))
	for _, raw := range rawTargets {
		tag := strings.TrimSpace(raw)
		if tag == "" || seen[tag] || !validNodes[tag] {
			continue
		}
		seen[tag] = true
		out = append(out, tag)
	}
	if len(out) == 0 {
		return nil
	}
	if !hasHealthStrategy && len(out) >= len(validNodes) {
		return nil
	}
	return out
}

func balancerSelectorForState(st *actorState, srv *store.StoredServer) ([]string, bool) {
	balancerTag := activeBalancerTagForState(st, srv)
	if balancerTag == "" {
		return nil, false
	}
	if st != nil && st.activePatch != nil && st.activePatch.Config != nil {
		if sel, ok := balancerSelectorFromConfig(st.activePatch.Config, balancerTag); ok {
			return sel, true
		}
	}
	if srv != nil && len(srv.RawJSON) > 0 {
		var cfg map[string]any
		if err := json.Unmarshal(srv.RawJSON, &cfg); err == nil {
			if sel, ok := balancerSelectorFromConfig(cfg, balancerTag); ok {
				return sel, true
			}
		}
	}
	return nil, false
}

func resolveBalancerForFallbackTag(srv store.StoredServer, patchRes *patcher.PatchResult, targetTag string) string {
	target := strings.TrimSpace(targetTag)
	if target == "" || slices.Contains(srv.BalancerTags, target) {
		return ""
	}
	matchConfig := func(cfg map[string]any) string {
		if cfg == nil {
			return ""
		}
		routing, ok := cfg["routing"].(map[string]any)
		if !ok {
			return ""
		}
		balancers, ok := routing["balancers"].([]any)
		if !ok {
			return ""
		}
		for _, item := range balancers {
			b, ok := item.(map[string]any)
			if !ok {
				continue
			}
			bTag := strings.TrimSpace(strMapVal(b, "tag"))
			fbTag := strings.TrimSpace(strMapVal(b, "fallbackTag"))
			if bTag != "" && bTag != target && fbTag == target {
				return bTag
			}
		}
		return ""
	}
	if patchRes != nil && patchRes.Config != nil {
		return matchConfig(patchRes.Config)
	}
	if len(srv.RawJSON) > 0 {
		var cfg map[string]any
		if err := json.Unmarshal(srv.RawJSON, &cfg); err == nil {
			return matchConfig(cfg)
		}
	}
	return ""
}

func resolveBalancerForNodeTag(srv store.StoredServer, patchRes *patcher.PatchResult, targetTag string) string {
	target := strings.TrimSpace(targetTag)
	if target == "" || slices.Contains(srv.BalancerTags, target) {
		return ""
	}
	matchConfig := func(cfg map[string]any) string {
		if cfg == nil {
			return ""
		}
		routing, ok := cfg["routing"].(map[string]any)
		if !ok {
			return ""
		}
		balancers, ok := routing["balancers"].([]any)
		if !ok {
			return ""
		}
		for _, item := range balancers {
			b, ok := item.(map[string]any)
			if !ok {
				continue
			}
			bTag := strings.TrimSpace(strMapVal(b, "tag"))
			if bTag == "" {
				continue
			}
			if bTag == target {
				return ""
			}
			if selectors := toStringSlice(b["selector"]); len(selectors) > 0 && matchesBalancerSelector(target, selectors) {
				return bTag
			}
		}
		return ""
	}
	if patchRes != nil && patchRes.Config != nil {
		return matchConfig(patchRes.Config)
	}
	if len(srv.RawJSON) > 0 {
		var cfg map[string]any
		if err := json.Unmarshal(srv.RawJSON, &cfg); err == nil {
			return matchConfig(cfg)
		}
	}
	return ""
}
