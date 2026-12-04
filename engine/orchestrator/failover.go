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
	if q == nil {
		return false
	}
	for k, rec := range q.records {
		if strings.HasPrefix(k, prefix) && rec.active && now.Before(rec.until) {
			return true
		}
	}
	return false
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

func (w *WatchdogAdapter) OnTunnelStarted(ctx context.Context, params WatchdogStartParams) error {
	if w == nil || w.wd == nil {
		return nil
	}
	return w.wd.StartSession(ctx, watchdog.SessionConfig{
		EntryID:     params.EntryID,
		OutboundTag: params.OutboundTag,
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
		Profile: params.Profile,
		Timeout: params.Timeout,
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
	switch sig.Kind {
	case watchdog.SignalSpeed:
		if IsActiveState(st.state) && sig.Speed != nil {
			a.emitEvent(&enginev1.EngineEvent{
				Payload: &enginev1.EngineEvent_Speed{Speed: sig.Speed},
			})
		}

	case watchdog.SignalGeoUpdated:
		if !IsActiveState(st.state) || (sig.EntryID != "" && st.activeEntryID != "" && sig.EntryID != st.activeEntryID) {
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
		a.emitEvent(&enginev1.EngineEvent{
			Payload: &enginev1.EngineEvent_StateChanged{
				StateChanged: &enginev1.StateChangedEvent{
					PreviousState: st.state.ToProto(),
					CurrentState:  st.state.ToProto(),
					ReasonCode:    st.reason,
					Status:        a.buildStatus(st),
				},
			},
		})

	case watchdog.SignalPhase2Verified:
		if sig.EntryID != "" && st.activeEntryID != "" && sig.EntryID != st.activeEntryID {
			return
		}
		if st.state == StateConnectedUnverified || st.state == StateVerifying {
			a.handlePhase2Result(st, st.generation, Phase2Outcome{
				Passed:      true,
				ExitIP:      sig.ExitIP,
				CountryCode: sig.CountryCode,
				LatencyMs:   sig.LatencyMs,
				Detail:      sig.Detail,
				FirstByteAt: a.cfg.now(),
			})
		}

	case watchdog.SignalDegraded:
		if sig.EntryID != "" && st.activeEntryID != "" && sig.EntryID != st.activeEntryID {
			return
		}
		if sig.OutboundTag != "" && st.activeTag != "" && !a.matchesActiveOutboundOrPoolNode(st, sig.OutboundTag) {
			return
		}
		if st.state == StateVerifying {
			if st.fromApplying {
				return
			}
			a.handlePhase2Result(st, st.generation, Phase2Outcome{
				Passed:     false,
				ReasonCode: sig.ReasonCode,
				Detail:     sig.Detail,
			})
			return
		}
		if st.state == StateConnectedUnverified || st.state == StateConnectedVerified {
			a.onChannelDegradedWithTag(st, sig.OutboundTag, sig.ReasonCode, sig.Detail)
		}

	case watchdog.SignalNetDown:
		if st.state == StateIdle || st.state == StateStopping || st.state == StateOffline || st.state == StateAttention || st.state == StateFault {
			return
		}
		if sig.EntryID != "" && st.activeEntryID != "" && sig.EntryID != st.activeEntryID {
			return
		}
		detail := sig.Detail
		if detail == "" {
			detail = "watchdog confirmed network down"
		}
		if _, err := a.transition(st, EventNetworkLost3s, GuardContext{}, enginev1.ReasonCode_REASON_CODE_NET_DOWN, detail); err == nil {
			stopTransientTimersAndWorkers(st)
			st.generation++
			st.watchdogActive = false
			if a.cfg.watchdog != nil {
				a.cfg.watchdog.OnTunnelStopped()
			}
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
	if a.cfg.subStore != nil && st.activeEntryID != "" {
		if srv, err := a.cfg.subStore.GetServer(a.ctx, st.activeEntryID); err == nil {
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

func resolveActivePoolNode(srv *store.StoredServer, transport enginev1.NetworkTransportType, q *QuarantineTracker, now time.Time) string {
	if srv == nil || len(srv.Nodes) == 0 {
		return ""
	}
	var live []string
	var all []string
	for _, n := range srv.Nodes {
		tag := strings.TrimSpace(n.Tag)
		if tag == "" {
			continue
		}
		all = append(all, tag)
		if q == nil || !q.IsQuarantined(nodeQuarantineKey(srv.EntryID, tag), now) {
			live = append(live, tag)
		}
	}
	candidates := live
	if len(candidates) == 0 {
		candidates = all
	}
	if len(candidates) == 0 {
		return ""
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return transportTagPriority(candidates[i], transport) < transportTagPriority(candidates[j], transport)
	})
	return candidates[0]
}

func resolvePoolNodeFromBalancerInfo(
	srv *store.StoredServer,
	info *BalancerInfo,
	infoErr error,
	transport enginev1.NetworkTransportType,
	q *QuarantineTracker,
	now time.Time,
) string {
	if infoErr == nil && info != nil {
		if ov := strings.TrimSpace(info.OverrideTarget); ov != "" && !isServerBalancerTag(nil, srv, ov) {
			return ov
		}
		for _, pt := range info.PrincipleTargets {
			pt = strings.TrimSpace(pt)
			if pt == "" || isServerBalancerTag(nil, srv, pt) {
				continue
			}
			if srv == nil || q == nil || !q.IsQuarantined(nodeQuarantineKey(srv.EntryID, pt), now) {
				return pt
			}
		}
		for _, pt := range info.PrincipleTargets {
			pt = strings.TrimSpace(pt)
			if pt != "" && !isServerBalancerTag(nil, srv, pt) {
				return pt
			}
		}
	}
	return resolveActivePoolNode(srv, transport, q, now)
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
	var srv *store.StoredServer
	if a.cfg.subStore != nil && st.activeEntryID != "" {
		srv, _ = a.cfg.subStore.GetServer(a.ctx, st.activeEntryID)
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
		if balancerTag == "" && srv != nil && len(srv.BalancerTags) > 0 {
			balancerTag = srv.BalancerTags[0]
		}
		if balancerTag != "" && a.cfg.routing != nil && st.activePatch != nil && st.activePatch.Ports.APIPort > 0 && a.cfg.runner != nil && a.cfg.runner.IsRunning() {
			gen := st.generation
			apiPort := st.activePatch.Ports.APIPort
			cancelFn(&st.opCancel)
			opCtx, cancel := context.WithCancel(a.ctx)
			st.opCancel = cancel
			srvCopy := srv

			go func() {
				qCtx, qCancel := context.WithTimeout(opCtx, 300*time.Millisecond)
				info, gErr := a.cfg.routing.GetBalancerInfo(qCtx, apiPort, balancerTag)
				qCancel()
				if opCtx.Err() != nil {
					return
				}
				a.post(func(cur *actorState) {
					if cur.generation != gen || cur.state != StateDegraded {
						return
					}
					curNow := a.cfg.now()
					resolved := resolvePoolNodeFromBalancerInfo(srvCopy, info, gErr, cur.network.Transport, cur.quarantine, curNow)
					if cur.activeEntryID != "" && resolved != "" && cur.quarantine != nil {
						cur.quarantine.Quarantine(nodeQuarantineKey(cur.activeEntryID, resolved), curNow)
					}
					a.scheduleDegradedRecovery(cur, curNow)
				})
			}()
			return
		}
		failedTag = resolveActivePoolNode(srv, st.network.Transport, st.quarantine, now)
	}

	if failedTag == "" && !isPool {
		failedTag = st.activeTag
	}
	if st.activeEntryID != "" && failedTag != "" && st.quarantine != nil {
		st.quarantine.Quarantine(nodeQuarantineKey(st.activeEntryID, failedTag), now)
	}

	a.scheduleDegradedRecovery(st, now)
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

func (a *Actor) pickLiveNodeCandidate(st *actorState, now time.Time) string {
	if a.cfg.subStore == nil || st.activeEntryID == "" {
		return ""
	}
	srv, err := a.cfg.subStore.GetServer(a.ctx, st.activeEntryID)
	if err != nil || len(srv.Nodes) <= 1 {
		return ""
	}
	currentTag := st.pinnedNodeTag
	if currentTag == "" {
		currentTag = st.activeTag
	}

	var candidates []string
	for _, n := range srv.Nodes {
		tag := strings.TrimSpace(n.Tag)
		if tag == "" || tag == currentTag {
			continue
		}
		if st.quarantine.IsQuarantined(nodeQuarantineKey(st.activeEntryID, tag), now) {
			continue
		}
		candidates = append(candidates, tag)
	}
	if len(candidates) == 0 {
		return ""
	}
	sort.SliceStable(candidates, func(i, j int) bool {
		return transportTagPriority(candidates[i], st.network.Transport) < transportTagPriority(candidates[j], st.network.Transport)
	})
	return candidates[0]
}

func transportTagPriority(tag string, transport enginev1.NetworkTransportType) int {
	l := strings.ToLower(strings.TrimSpace(tag))
	switch transport {
	case enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR:
		if strings.HasPrefix(l, "lte-") {
			return 0
		}
		if strings.HasPrefix(l, "wifi-") {
			return 2
		}
	case enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI, enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_ETHERNET:
		if strings.HasPrefix(l, "wifi-") {
			return 0
		}
		if strings.HasPrefix(l, "lte-") {
			return 2
		}
	}
	return 1
}

func (a *Actor) switchToNode(st *actorState, nextNode string) {
	if _, err := a.transition(st, EventSwitchNode, GuardContext{HasLiveCandidate: true}, st.reason, "switching node to "+nextNode); err != nil {
		return
	}
	st.generation++
	gen := st.generation

	balancerTag := st.activeBalancerTag
	if balancerTag == "" && a.cfg.subStore != nil && st.activeEntryID != "" {
		if srv, err := a.cfg.subStore.GetServer(a.ctx, st.activeEntryID); err == nil && len(srv.BalancerTags) > 0 {
			balancerTag = srv.BalancerTags[0]
			st.activeBalancerTag = balancerTag
		}
	}

	if balancerTag != "" && a.cfg.routing != nil && st.activePatch != nil && st.activePatch.Ports.APIPort > 0 && a.cfg.runner.IsRunning() {
		cancelFn(&st.opCancel)
		opCtx, cancel := context.WithCancel(a.ctx)
		st.opCancel = cancel
		apiPort := st.activePatch.Ports.APIPort
		entryID := st.activeEntryID

		go func() {
			err := a.cfg.routing.OverrideBalancerTarget(opCtx, apiPort, balancerTag, nextNode)
			if opCtx.Err() != nil {
				return
			}
			a.post(func(cur *actorState) {
				if cur.generation != gen || cur.state != StateSwitching {
					return
				}
				if err == nil {
					cur.pinnedBalancerTag = balancerTag
					cur.pinnedNodeTag = nextNode
					cur.overrideActive = true
					cur.activeTag = nextNode
					cur.timing.TSwitchDone = a.cfg.now()
					_ = updateServerActiveTag(a.ctx, a.cfg.store, entryID, nextNode)

					if a.cfg.watchdog != nil && cur.activePatch != nil {
						a.cfg.watchdog.OnTunnelStopped()
						if wErr := a.cfg.watchdog.OnTunnelStarted(a.ctx, WatchdogStartParams{
							EntryID:     cur.activeEntryID,
							OutboundTag: nextNode,
							Ports:       cur.activePatch.Ports,
							ProbeAuth:   cur.activePatch.ProbeAuth,
							Profile:     cur.settings.GetWatchdogProfile(),
						}); wErr == nil {
							cur.watchdogActive = true
						}
					}

					if _, tErr := a.transition(cur, EventSwitchCompleted, GuardContext{}, cur.reason, "OverrideBalancerTarget pinned "+nextNode); tErr == nil {
						a.armDriftTimer(cur)
						a.beginPhase2(cur, gen, false, false)
					}
					return
				}
				a.restartCoreForNodeSwitch(cur, gen, nextNode)
			})
		}()
		return
	}

	a.restartCoreForNodeSwitch(st, gen, nextNode)
}

func (a *Actor) restartCoreForNodeSwitch(st *actorState, gen uint64, nextNode string) {
	if a.cfg.subStore == nil || st.activeEntryID == "" {
		a.failNodeSwitch(st, nextNode, "missing server for node switch")
		return
	}
	srv, err := a.cfg.subStore.GetServer(a.ctx, st.activeEntryID)
	if err != nil {
		a.failNodeSwitch(st, nextNode, "server lookup failed during node switch")
		return
	}
	cancelFn(&st.opCancel)
	opCtx, cancel := context.WithCancel(a.ctx)
	st.opCancel = cancel
	st.coreExited = nil
	st.activePatch = nil
	st.watchdogActive = false
	if a.cfg.watchdog != nil {
		a.cfg.watchdog.OnTunnelStopped()
	}
	settings := cloneSettings(st.settings)
	mode := st.mode
	transport := st.network.Transport
	zapretDir := a.cfg.zapretDir
	prewarm := a.cfg.prewarm

	go func() {
		patchRes, err := a.preparePatchedConfigWithTransport(*srv, settings, mode, nextNode, transport, zapretDir, prewarm)
		if err != nil {
			a.post(func(cur *actorState) {
				if cur.generation == gen && cur.state == StateSwitching {
					a.failNodeSwitch(cur, nextNode, err.Error())
				}
			})
			return
		}
		if opCtx.Err() != nil {
			return
		}
		_ = a.cfg.runner.Stop(context.Background())
		if err := a.cfg.adapter.TestXray(opCtx, string(patchRes.TrimmedTestJSON)); err != nil {
			a.post(func(cur *actorState) {
				if cur.generation == gen && cur.state == StateSwitching {
					a.failNodeSwitch(cur, nextNode, err.Error())
				}
			})
			return
		}
		if err := a.cfg.runner.Start(opCtx, CoreStartConfig{
			ConfigJSON:               string(patchRes.ConfigJSON),
			TrimmedTestJSON:          string(patchRes.TrimmedTestJSON),
			RequireSystemDNSFallback: patchRes.RequireSystemDNSFallback,
			ProbePort:                patchRes.Ports.ProbePort,
		}); err != nil {
			a.post(func(cur *actorState) {
				if cur.generation == gen && cur.state == StateSwitching {
					a.failNodeSwitch(cur, nextNode, err.Error())
				}
			})
			return
		}

		var pinnedBalancerTag string
		var pinnedOK bool
		if len(srv.BalancerTags) > 0 && a.cfg.routing != nil && patchRes.Ports.APIPort > 0 {
			pinnedBalancerTag = srv.BalancerTags[0]
			if oErr := a.cfg.routing.OverrideBalancerTarget(opCtx, patchRes.Ports.APIPort, pinnedBalancerTag, nextNode); oErr == nil {
				pinnedOK = true
			}
		}

		a.post(func(cur *actorState) {
			if cur.generation != gen || cur.state != StateSwitching {
				_ = a.cfg.runner.Stop(context.Background())
				return
			}
			cur.activePatch = patchRes
			cur.activeTag = nextNode
			cur.coreExited = a.cfg.runner.Exited()
			cur.timing.TSwitchDone = a.cfg.now()
			if pinnedOK {
				cur.pinnedBalancerTag = pinnedBalancerTag
				cur.pinnedNodeTag = nextNode
				cur.overrideActive = true
			}
			if a.cfg.watchdog != nil {
				if wErr := a.cfg.watchdog.OnTunnelStarted(a.ctx, WatchdogStartParams{
					EntryID:     cur.activeEntryID,
					OutboundTag: nextNode,
					Ports:       patchRes.Ports,
					ProbeAuth:   patchRes.ProbeAuth,
					Profile:     cur.settings.GetWatchdogProfile(),
				}); wErr == nil {
					cur.watchdogActive = true
				}
			}
			if _, tErr := a.transition(cur, EventSwitchCompleted, GuardContext{}, cur.reason, "restarted core on node "+nextNode); tErr == nil {
				a.armDriftTimer(cur)
				a.beginPhase2(cur, gen, false, false)
			}
		})
	}()
}

// failNodeSwitch routes a failed node switch from StateSwitching through the canonical
// Switching -> ConnectedUnverified (TR-08) -> Degraded (TR-06) -> Quarantine (TR-09) -> Failover (TR-10) path.
func (a *Actor) failNodeSwitch(st *actorState, failedNode, detail string) {
	now := a.cfg.now()
	stopTimer(&st.phase2Timer, &st.phase2C)
	stopTimer(&st.driftTimer, &st.driftC)
	cancelFn(&st.phase2Cancel)
	st.coreExited = nil
	st.activePatch = nil
	st.watchdogActive = false
	if a.cfg.watchdog != nil {
		a.cfg.watchdog.OnTunnelStopped()
	}
	if st.activeEntryID != "" && failedNode != "" && st.quarantine != nil {
		st.quarantine.Quarantine(nodeQuarantineKey(st.activeEntryID, failedNode), now)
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
	if st.activeEntryID != "" && st.quarantine != nil {
		_, until, _ := st.quarantine.Quarantine(entryQuarantineKey(st.activeEntryID), now)
		_ = updateServerQuarantine(a.ctx, a.cfg.store, st.activeEntryID, until.Unix())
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
				return
			}
		}
	}

	candidates, err := a.loadCandidateServers(st.activeSubID, "")
	if err != nil {
		return
	}
	if st.attemptedEntries == nil {
		st.attemptedEntries = make(map[string]bool)
	}
	if st.activeEntryID != "" {
		st.attemptedEntries[st.activeEntryID] = true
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

	sortCandidateServers(live, st.network.Transport)

	chosen := live[0]
	st.generation++
	gen := st.generation
	st.consecutiveStartFailures = 0
	st.lastCoreCrashReason = enginev1.ReasonCode_REASON_CODE_UNSPECIFIED
	st.lastCoreCrashDetail = ""
	st.overrideActive = false
	st.pinnedNodeTag = ""
	st.pinnedBalancerTag = ""
	st.activeBalancerTag = ""
	if len(chosen.BalancerTags) > 0 {
		st.activeBalancerTag = chosen.BalancerTags[0]
	}

	st.watchdogActive = false
	if a.cfg.watchdog != nil {
		a.cfg.watchdog.OnTunnelStopped()
	}
	_ = a.cfg.runner.Stop(context.Background())

	targetTag := pickServerTargetTag(chosen, "")
	st.attemptedEntries[chosen.EntryID] = true
	st.activeEntryID = chosen.EntryID
	st.activeTag = targetTag
	st.activeLatencyMs = chosen.LatencyMs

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

func sortCandidateServers(candidates []store.StoredServer, transport enginev1.NetworkTransportType) {
	sort.SliceStable(candidates, func(i, j int) bool {
		ti := candidatePriorityTier(candidates[i])
		tj := candidatePriorityTier(candidates[j])
		if ti != tj {
			return ti < tj
		}
		if candidates[i].LatencyMs > 0 && candidates[j].LatencyMs > 0 && candidates[i].LatencyMs != candidates[j].LatencyMs {
			return candidates[i].LatencyMs < candidates[j].LatencyMs
		}
		pi := serverTransportPriority(candidates[i], transport)
		pj := serverTransportPriority(candidates[j], transport)
		if pi != pj {
			return pi < pj
		}
		return candidates[i].SortOrder < candidates[j].SortOrder
	})
}

func serverTransportPriority(srv store.StoredServer, transport enginev1.NetworkTransportType) int {
	var want string
	switch transport {
	case enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR:
		want = "lte"
	case enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI, enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_ETHERNET:
		want = "wifi"
	default:
		return 1
	}
	for _, t := range srv.NetworkTags {
		if strings.EqualFold(strings.TrimSpace(t), want) {
			return 0
		}
	}
	return 1
}

func (a *Actor) armDriftTimer(st *actorState) {
	if st.state == StateIdle || st.state == StateStopping || st.state == StateOffline || st.state == StateSuspended || st.state == StateAttention || st.state == StateFault {
		stopTimer(&st.driftTimer, &st.driftC)
		return
	}
	if !st.overrideActive && !st.quarantine.HasActivePrefix("node:", a.cfg.now()) && !st.quarantine.HasActivePrefix("entry:", a.cfg.now()) {
		stopTimer(&st.driftTimer, &st.driftC)
		return
	}
	interval := a.cfg.timers.BalancerDriftCheckInterval
	if interval <= 0 {
		interval = 5 * time.Second
	}
	if exp, ok := st.quarantine.NextExpiry(a.cfg.now()); ok {
		if rem := exp.Sub(a.cfg.now()); rem > 0 && rem < interval {
			interval = rem
		}
	}
	if interval <= 0 {
		interval = time.Millisecond
	}
	resetTimer(&st.driftTimer, &st.driftC, interval)
}

// CheckBalancerDrift verifies quarantine expirations and guards OverrideBalancerTarget
// against burstObservatory drift, clearing the override with an empty target on expiry.
func (a *Actor) CheckBalancerDrift(ctx context.Context) error {
	type driftSnap struct {
		gen            uint64
		apiPort        int
		entryID        string
		balancerTag    string
		pinnedNodeTag  string
		overrideActive bool
		expiredKeys    []string
		quarantined    map[string]bool
	}
	snap, err := callActor(a, ctx, func(st *actorState) driftSnap {
		now := a.cfg.now()
		expired := st.quarantine.ClearExpired(now)
		for _, k := range expired {
			if strings.HasPrefix(k, "entry:") {
				_ = updateServerQuarantine(a.ctx, a.cfg.store, strings.TrimPrefix(k, "entry:"), 0)
			}
		}

		prefix := "node:" + st.activeEntryID + ":"
		qTags := make(map[string]bool)
		if a.cfg.subStore != nil && st.activeEntryID != "" {
			if srv, err := a.cfg.subStore.GetServer(a.ctx, st.activeEntryID); err == nil {
				for _, n := range srv.Nodes {
					if st.quarantine.IsQuarantined(nodeQuarantineKey(st.activeEntryID, n.Tag), now) {
						qTags[n.Tag] = true
					}
				}
			}
		}

		hasActiveEntryNodeQuarantine := st.activeEntryID != "" && st.quarantine.HasActivePrefix(prefix, now)
		shouldClearOverride := st.overrideActive && len(qTags) == 0 && !hasActiveEntryNodeQuarantine
		out := driftSnap{
			gen:            st.generation,
			entryID:        st.activeEntryID,
			balancerTag:    st.pinnedBalancerTag,
			pinnedNodeTag:  st.pinnedNodeTag,
			overrideActive: st.overrideActive,
			expiredKeys:    expired,
			quarantined:    qTags,
		}
		if st.activePatch != nil && a.cfg.runner.IsRunning() {
			out.apiPort = st.activePatch.Ports.APIPort
		}
		if shouldClearOverride && st.pinnedBalancerTag != "" {
			out.pinnedNodeTag = ""
		}
		return out
	})
	if err != nil {
		return err
	}

	if a.cfg.routing != nil && snap.apiPort > 0 && snap.balancerTag != "" && snap.overrideActive {
		if snap.pinnedNodeTag == "" {
			// Quarantine expired -> clear OverrideBalancerTarget with empty target so pool regains control.
			if cErr := a.cfg.routing.OverrideBalancerTarget(ctx, snap.apiPort, snap.balancerTag, ""); cErr == nil {
				_ = a.do(ctx, func(st *actorState) {
					if st.generation == snap.gen {
						st.overrideActive = false
						st.pinnedNodeTag = ""
						st.pinnedBalancerTag = ""
						if st.activeBalancerTag != "" {
							st.activeTag = st.activeBalancerTag
						}
						a.armDriftTimer(st)
					}
				})
				return nil
			}
		} else {
			info, gErr := a.cfg.routing.GetBalancerInfo(ctx, snap.apiPort, snap.balancerTag)
			if gErr == nil && info != nil {
				drifted := info.OverrideTarget != snap.pinnedNodeTag || snap.quarantined[info.OverrideTarget]
				if !drifted && info.OverrideTarget == "" {
					for _, pt := range info.PrincipleTargets {
						if snap.quarantined[pt] {
							drifted = true
							break
						}
					}
				}
				if drifted {
					_ = a.cfg.routing.OverrideBalancerTarget(ctx, snap.apiPort, snap.balancerTag, snap.pinnedNodeTag)
				}
			}
		}
	}

	_ = a.do(ctx, func(st *actorState) {
		if st.generation == snap.gen {
			a.armDriftTimer(st)
		}
	})
	return nil
}

func (a *Actor) preparePatchedConfigWithTransport(
	srv store.StoredServer,
	settings *enginev1.Settings,
	mode enginev1.ConnectionMode,
	targetTag string,
	transport enginev1.NetworkTransportType,
	zapretDir string,
	cache *PrewarmCache,
) (*patcher.PatchResult, error) {
	patchRes, err := a.preparePatchedConfig(srv, settings, mode, targetTag, zapretDir, cache)
	if err != nil {
		return nil, err
	}
	return clonePatchResultWithTransportCosts(patchRes, transport)
}

func clonePatchResultWithTransportCosts(patchRes *patcher.PatchResult, transport enginev1.NetworkTransportType) (*patcher.PatchResult, error) {
	if patchRes == nil || patchRes.Config == nil {
		return patchRes, nil
	}
	rawCfg, err := json.Marshal(patchRes.Config)
	if err != nil {
		return patchRes, nil
	}
	var clonedCfg map[string]any
	if err := json.Unmarshal(rawCfg, &clonedCfg); err != nil {
		return patchRes, nil
	}
	if !ApplyNetworkBalancerCosts(clonedCfg, transport) {
		return patchRes, nil
	}
	cfgJSON, err := json.Marshal(clonedCfg)
	if err != nil {
		return nil, err
	}
	trimmed, err := patcher.BuildTrimmedTestConfig(clonedCfg)
	if err != nil {
		return nil, err
	}
	trimmedJSON, err := json.Marshal(trimmed)
	if err != nil {
		return nil, err
	}
	cp := *patchRes
	cp.Config = clonedCfg
	cp.ConfigJSON = cfgJSON
	cp.TrimmedTestConfig = trimmed
	cp.TrimmedTestJSON = trimmedJSON
	return &cp, nil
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
	transport enginev1.NetworkTransportType,
) {
	cancelFn(&st.opCancel)
	opCtx, cancel := context.WithCancel(a.ctx)
	st.opCancel = cancel
	zapretDir := a.cfg.zapretDir

	go func() {
		patchRes, err := a.cfg.patcher.Patch(srv.RawJSON, patcher.PatchOptions{
			Mode:           mode,
			Rules:          settings.GetRules(),
			MTU:            settings.GetMtu(),
			BootstrapDNS:   settings.GetBootstrapDns(),
			ZapretDir:      zapretDir,
			TargetProbeTag: pickProbeTargetTag(srv, targetTag),
			FixedPorts:     &prevPatch.Ports,
			ProbeAuth:      &prevPatch.ProbeAuth,
		})
		if err == nil {
			patchRes, err = clonePatchResultWithTransportCosts(patchRes, transport)
		}
		var addErr error
		if err == nil && !outboundTagSetsEqual(prevPatch.Config, patchRes.Config) {
			addErr = fmt.Errorf("patched outbound tag set changed; hot AddRule rejected")
		} else if err == nil && a.cfg.routing != nil {
			rules := extractRoutingRulesSlice(patchRes.Config)
			addErr = a.cfg.routing.AddRule(opCtx, prevPatch.Ports.APIPort, rules, false)
		} else if err != nil {
			addErr = err
		} else {
			addErr = fmt.Errorf("routing client unavailable")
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
			cur.watchdogActive = false
			if a.cfg.watchdog != nil {
				a.cfg.watchdog.OnTunnelStopped()
			}
			_ = a.cfg.runner.Stop(context.Background())
			a.launchStartWorker(cur, gen, srv, mode, targetTag, true)
		})
	}()
}
