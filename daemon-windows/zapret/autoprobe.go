//go:build windows

package zapret

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
)

const defaultProbeStepTimeout = 10 * time.Second

// StartAutoProbe launches a cancellable daemon-side strategy auto-probe across all
// manifest strategies and streams StepProgressEvent updates over the EventBus.
func (m *Manager) StartAutoProbe(ctx context.Context) (*enginev1.StartZapretAutoProbeResponse, error) {
	if m.cfg.StrategyProber == nil {
		if _, err := os.Stat(m.winwsExecutablePath()); err != nil {
			return nil, fmt.Errorf("zapret: cannot auto-probe before Zapret is installed (%w)", err)
		}
	}

	m.syncCatalogIfNeeded()
	m.mu.Lock()
	catalog := m.catalog
	strategies := append([]StrategySpec(nil), catalog.ordered...)
	m.mu.Unlock()

	if len(strategies) == 0 {
		return nil, ErrEmptyCatalog
	}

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
			opID := m.launchProbeLocked(catalog, strategies, false)
			m.probeMu.Unlock()

			return &enginev1.StartZapretAutoProbeResponse{
				OperationId: opID,
				TotalSteps:  uint32(len(strategies)),
			}, nil
		}
		m.probeMu.Unlock()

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

// CancelAutoProbe cancels an active strategy auto-probe matching operationID
// (or any active probe when operationID is empty).
func (m *Manager) CancelAutoProbe(_ context.Context, operationID string) (*enginev1.CancelStepOperationResponse, error) {
	targetID := strings.TrimSpace(operationID)
	m.probeMu.Lock()
	if m.activeStop == nil || (targetID != "" && m.activeOpID != targetID) {
		m.probeMu.Unlock()
		return &enginev1.CancelStepOperationResponse{Cancelled: false}, nil
	}
	stop := m.activeStop
	done := m.activeDone
	m.activeStop = nil
	m.probeMu.Unlock()

	stop()
	if done != nil {
		<-done
	}
	return &enginev1.CancelStepOperationResponse{Cancelled: true}, nil
}

// CheckStrategy never preempts a manual selection or another watchdog check.
func (m *Manager) CheckStrategy() {
	m.probeMu.Lock()
	defer m.probeMu.Unlock()
	if m.closed || !m.monitoring || m.resettingNetwork || m.activeDone != nil {
		return
	}
	m.mu.Lock()
	catalog := m.catalog
	m.mu.Unlock()
	if catalog != nil && len(catalog.ordered) > 0 {
		m.launchProbeLocked(catalog, catalog.ordered, true)
	}
}

func (m *Manager) launchProbeLocked(catalog *StrategyCatalog, strategies []StrategySpec, checkFirst bool) string {
	m.opSeq++
	prefix := "zapret-probe-"
	if checkFirst {
		prefix = "zapret-watchdog-"
	}
	id := fmt.Sprintf("%s%d-%d", prefix, m.cfg.Now().UnixNano(), m.opSeq)
	startNetEpoch := m.netEpoch.Load()
	startConfigGen := m.configGen.Load()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	m.activeOpID, m.activeStop, m.activeDone = id, cancel, done
	m.probeWG.Add(1)
	go func() {
		defer m.probeWG.Done()
		defer cancel()
		m.runAutoProbe(ctx, id, catalog, strategies, done, checkFirst, startNetEpoch, startConfigGen)
	}()
	return id
}

func (m *Manager) probeLiveOnce(ctx context.Context, id string, args []string) (StrategyProbeResult, error, bool) {
	step, cancel := context.WithTimeout(ctx, defaultProbeStepTimeout)
	defer cancel()
	switch {
	case m.cfg.StrategyProber != nil:
		res, err := m.cfg.StrategyProber(step, id, args)
		return res, err, true
	case m.cfg.TargetsProber != nil:
		res, err := m.cfg.TargetsProber.ProbeTargets(step, m.cfg.ZapretDir)
		return res, err, true
	case m.cfg.DirectProber != nil:
		ok, err := m.cfg.DirectProber.ProbeDirectInternet(step)
		return StrategyProbeResult{Passed: ok}, err, true
	default:
		return StrategyProbeResult{}, nil, false
	}
}

// Probe the live process in place without launching a parallel winws.
// Requires confirmation before interrupting a healthy session, and respects manual mode,
// cancellations, process restarts, and network epoch changes.
func (m *Manager) confirmLiveFailure(ctx context.Context, catalog *StrategyCatalog, startNetEpoch, startConfigGen uint64) (confirmed bool, aborted bool, activeID string, reason string) {
	m.mu.Lock()
	cmd, id := m.cmd, m.state.ActiveStrategyID
	args := append([]string(nil), m.lastArgs...)
	manual := m.state.ManualMode
	m.mu.Unlock()

	if m.netEpoch.Load() != startNetEpoch || m.configGen.Load() != startConfigGen || ctx.Err() != nil {
		return false, true, id, ""
	}
	if cmd == nil {
		now := m.cfg.Now()
		m.mu.Lock()
		if m.catalog != catalog || m.state.ActiveStrategyID != id || m.netEpoch.Load() != startNetEpoch || m.configGen.Load() != startConfigGen {
			m.mu.Unlock()
			return false, true, id, ""
		}
		b := false
		m.state.LastHealthCheckMs = now.UnixMilli()
		m.state.LastHealthPassed = &b
		m.appendHistoryLocked(enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_HEALTH_CHECK_FAILED, id, "", "winws_not_running", 0, now)
		_ = m.saveStateLocked()
		manual = m.state.ManualMode
		m.mu.Unlock()
		m.notifyWatchdogUpdate()
		return !manual, false, id, "winws_not_running"
	}

	confirmations := m.effectiveConfirmations()
	retryDelay := m.effectiveConfirmRetryDelay()
	var lastReason string

	for attempt := 0; attempt < confirmations; attempt++ {
		if attempt > 0 && retryDelay > 0 {
			timer := time.NewTimer(retryDelay)
			select {
			case <-ctx.Done():
				timer.Stop()
				return false, true, id, ""
			case <-timer.C:
			}
		}
		if m.netEpoch.Load() != startNetEpoch || m.configGen.Load() != startConfigGen || ctx.Err() != nil {
			return false, true, id, ""
		}

		res, err, configured := m.probeLiveOnce(ctx, id, args)
		if !configured {
			return false, true, id, ""
		}
		if m.netEpoch.Load() != startNetEpoch || m.configGen.Load() != startConfigGen || ctx.Err() != nil {
			return false, true, id, ""
		}

		now := m.cfg.Now()
		m.mu.Lock()
		if m.catalog != catalog || m.state.ActiveStrategyID != id || (m.cmd != nil && m.cmd != cmd) || m.stopping || m.netEpoch.Load() != startNetEpoch || m.configGen.Load() != startConfigGen {
			m.mu.Unlock()
			return false, true, id, ""
		}
		if m.cmd == nil {
			b := false
			m.state.LastHealthCheckMs = now.UnixMilli()
			m.state.LastHealthPassed = &b
			m.appendHistoryLocked(enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_HEALTH_CHECK_FAILED, id, "", "winws_not_running", 0, now)
			_ = m.saveStateLocked()
			manual = m.state.ManualMode
			m.mu.Unlock()
			m.notifyWatchdogUpdate()
			return !manual, false, id, "winws_not_running"
		}
		if err == nil && res.Passed {
			b := true
			m.state.LastHealthCheckMs = now.UnixMilli()
			m.state.LastHealthPassed = &b
			_ = m.saveStateLocked()
			m.mu.Unlock()
			m.notifyWatchdogUpdate()
			return false, false, id, ""
		}
		m.mu.Unlock()
		lastReason = sanitizeZapretProbeReason(err, res, "health_check_failed")
	}

	now := m.cfg.Now()
	m.mu.Lock()
	if m.catalog != catalog || m.state.ActiveStrategyID != id || m.netEpoch.Load() != startNetEpoch || m.configGen.Load() != startConfigGen {
		m.mu.Unlock()
		return false, true, id, ""
	}
	b := false
	m.state.LastHealthCheckMs = now.UnixMilli()
	m.state.LastHealthPassed = &b
	m.appendHistoryLocked(enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_HEALTH_CHECK_FAILED, id, "", lastReason, 0, now)
	_ = m.saveStateLocked()
	manual = m.state.ManualMode
	m.mu.Unlock()
	m.notifyWatchdogUpdate()
	return !manual, false, id, lastReason
}

type probedCandidate struct {
	id        string
	score     int
	latencyMs int64
	orderIdx  int
}

func (m *Manager) runAutoProbe(ctx context.Context, opID string, startCatalog *StrategyCatalog, strategies []StrategySpec, done chan struct{}, checkFirst bool, startNetEpoch, startConfigGen uint64) {
	refreshExpired := false
	defer close(done)
	defer func() {
		m.probeMu.Lock()
		if m.activeOpID == opID {
			m.activeOpID = ""
			m.activeStop = nil
			m.activeDone = nil
			if refreshExpired && m.netEpoch.Load() == startNetEpoch && m.configGen.Load() == startConfigGen {
				m.prepareReservesLocked(ctx)
			}
		}
		m.probeMu.Unlock()
	}()

	var failedID string
	var restored bool
	if checkFirst {
		confirmedFail, aborted, activeID, failReason := m.confirmLiveFailure(ctx, startCatalog, startNetEpoch, startConfigGen)
		if !aborted && !confirmedFail {
			m.mu.Lock()
			eligible, expired, _ := m.eligibleReservesLocked(m.cfg.Now())
			refreshExpired = expired && len(eligible) == 0 && !m.state.ManualMode
			m.mu.Unlock()
		}
		if aborted || !confirmedFail || ctx.Err() != nil || m.netEpoch.Load() != startNetEpoch || m.configGen.Load() != startConfigGen {
			return
		}
		failedID = activeID

		_ = m.stopProcess(context.Background())
		defer func() {
			if restored {
				return
			}
			if m.isMonitoring() {
				_ = m.startWinwsForStrategy(context.Background(), "", m.isMonitoring)
			}
		}()

		now := m.cfg.Now()
		m.mu.Lock()
		if m.netEpoch.Load() != startNetEpoch || m.configGen.Load() != startConfigGen {
			m.mu.Unlock()
			return
		}
		m.quarantineStrategyLocked(failedID, failReason, now)
		m.removeReserveLocked(failedID)
		eligible, hadExpired, _ := m.eligibleReservesLocked(now)
		_ = m.saveStateLocked()
		m.mu.Unlock()
		m.notifyWatchdogUpdate()

		if m.tryReservesWithReprobe(ctx, startCatalog, startNetEpoch, startConfigGen, failedID, eligible, &restored) {
			return
		}
		if ctx.Err() != nil || m.netEpoch.Load() != startNetEpoch || m.configGen.Load() != startConfigGen {
			m.recordProbeCancelled(failedID, startNetEpoch, startConfigGen)
			return
		}

		fallbackReason := "no_reserves"
		if len(eligible) > 0 {
			fallbackReason = "reserves_exhausted"
		} else if hadExpired {
			fallbackReason = "reserves_expired"
		}

		now = m.cfg.Now()
		m.mu.Lock()
		if m.netEpoch.Load() != startNetEpoch || m.configGen.Load() != startConfigGen {
			m.mu.Unlock()
			return
		}
		candidates := make([]StrategySpec, 0, len(strategies))
		for _, spec := range strategies {
			if !m.isQuarantinedLocked(spec.ID, now) {
				candidates = append(candidates, spec)
			}
		}
		m.appendHistoryLocked(enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_FULL_PROBE_FALLBACK, failedID, "", fallbackReason, 0, now)
		if len(candidates) == 0 {
			m.state.ReserveReason = int32(enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_QUARANTINED)
			m.state.LastError = "all zapret strategies are quarantined"
			m.appendHistoryLocked(enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_FULL_PROBE_FALLBACK, failedID, "", "all_strategies_quarantined", 0, now)
			_ = m.saveStateLocked()
			m.mu.Unlock()
			m.notifyWatchdogUpdate()
			return
		}
		_ = m.saveStateLocked()
		m.mu.Unlock()
		m.notifyWatchdogUpdate()

		m.probeCandidatesLoop(ctx, opID, startCatalog, startNetEpoch, startConfigGen, candidates, true, failedID, &restored)
		return
	}

	if m.IsRunning() {
		_ = m.stopProcess(context.Background())
		defer func() {
			if restored {
				return
			}
			// A user cancellation restores the session, a disconnect must not.
			if m.isMonitoring() {
				_ = m.startWinwsForStrategy(context.Background(), "", m.isMonitoring)
			}
		}()
	}

	m.mu.Lock()
	prevActive := m.state.ActiveStrategyID
	m.mu.Unlock()
	m.probeCandidatesLoop(ctx, opID, startCatalog, startNetEpoch, startConfigGen, strategies, false, prevActive, &restored)
}

func (m *Manager) tryReservesWithReprobe(
	ctx context.Context,
	startCatalog *StrategyCatalog,
	startNetEpoch uint64,
	startConfigGen uint64,
	failedID string,
	eligible []persistedReserve,
	restored *bool,
) bool {
	for idx, resCand := range eligible {
		if ctx.Err() != nil || m.netEpoch.Load() != startNetEpoch || m.configGen.Load() != startConfigGen {
			return false
		}
		if idx > 0 && m.cfg.StrategyProber == nil {
			if settle := m.probeSettleDelay(); settle > 0 {
				timer := time.NewTimer(settle)
				select {
				case <-ctx.Done():
					timer.Stop()
					return false
				case <-timer.C:
				}
			}
		}
		if ctx.Err() != nil || m.netEpoch.Load() != startNetEpoch || m.configGen.Load() != startConfigGen {
			return false
		}
		spec, ok := startCatalog.Lookup(resCand.StrategyID)
		if !ok {
			continue
		}

		started := m.cfg.Now()
		stepCtx, stepCancel := context.WithTimeout(ctx, defaultProbeStepTimeout)
		pRes, pErr := m.probeSingleStrategy(stepCtx, spec)
		stepCancel()

		elapsedMs := pRes.LatencyMs
		if elapsedMs <= 0 {
			elapsedMs = max(int64(1), m.cfg.Now().Sub(started).Milliseconds())
		}
		if ctx.Err() != nil || m.netEpoch.Load() != startNetEpoch || m.configGen.Load() != startConfigGen {
			return false
		}

		if pErr == nil && pRes.Passed {
			isStillValid := func() bool {
				return ctx.Err() == nil &&
					m.netEpoch.Load() == startNetEpoch &&
					m.configGen.Load() == startConfigGen
			}
			canActivate := func() bool {
				return isStillValid() && m.isMonitoring()
			}
			if !canActivate() {
				return false
			}
			launchErr := m.startWinwsForStrategy(ctx, spec.ID, canActivate)
			if launchErr == nil {
				if !canActivate() {
					_ = m.stopProcess(context.Background())
					return false
				}
				now := m.cfg.Now()
				m.probeMu.Lock()
				m.mu.Lock()
				monitoring := m.monitoring && !m.closed
				if !monitoring || !m.running || m.catalog != startCatalog || !isStillValid() {
					m.mu.Unlock()
					m.probeMu.Unlock()
					_ = m.stopProcess(context.Background())
					return false
				}
				m.removeReserveLocked(spec.ID)
				m.state.ActiveStrategyID = spec.ID
				m.state.LastError = ""
				b := true
				m.state.LastHealthCheckMs = now.UnixMilli()
				m.state.LastHealthPassed = &b
				if len(m.state.Reserves) == 0 {
					m.state.ReserveReason = int32(enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_EMPTY)
				}
				m.appendHistoryLocked(enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_ACTIVATED, failedID, spec.ID, "reserve_reprobe_passed", elapsedMs, now)
				_ = m.saveStateLocked()
				m.mu.Unlock()
				m.probeMu.Unlock()
				if restored != nil {
					*restored = true
				}
				m.notifyWatchdogUpdate()
				return true
			}
			if !canActivate() {
				return false
			}

			now := m.cfg.Now()
			rejectReason := "reserve_launch_failed"
			m.mu.Lock()
			if m.catalog == startCatalog && m.netEpoch.Load() == startNetEpoch && m.configGen.Load() == startConfigGen {
				m.removeReserveLocked(spec.ID)
				m.appendHistoryLocked(enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_REJECTED, failedID, spec.ID, rejectReason, elapsedMs, now)
				m.quarantineStrategyLocked(spec.ID, rejectReason, now)
				_ = m.saveStateLocked()
			}
			m.mu.Unlock()
			m.notifyWatchdogUpdate()
			continue
		}

		now := m.cfg.Now()
		rejectReason := sanitizeZapretProbeReason(pErr, pRes, "reserve_reprobe_failed")
		m.mu.Lock()
		if m.catalog == startCatalog && m.netEpoch.Load() == startNetEpoch && m.configGen.Load() == startConfigGen {
			m.removeReserveLocked(spec.ID)
			m.appendHistoryLocked(enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_REJECTED, failedID, spec.ID, rejectReason, elapsedMs, now)
			m.quarantineStrategyLocked(spec.ID, rejectReason, now)
			_ = m.saveStateLocked()
		}
		m.mu.Unlock()
		m.notifyWatchdogUpdate()
	}
	return false
}

func (m *Manager) recordProbeCancelled(fromID string, startNetEpoch, startConfigGen uint64) {
	now := m.cfg.Now()
	m.mu.Lock()
	if m.netEpoch.Load() == startNetEpoch && m.configGen.Load() == startConfigGen {
		m.appendHistoryLocked(enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_PROBE_CANCELLED, fromID, "", "probe_cancelled", 0, now)
		_ = m.saveStateLocked()
	}
	m.mu.Unlock()
	m.notifyWatchdogUpdate()
}

func (m *Manager) probeCandidatesLoop(
	ctx context.Context,
	opID string,
	startCatalog *StrategyCatalog,
	startNetEpoch uint64,
	startConfigGen uint64,
	strategies []StrategySpec,
	isFallback bool,
	prevActiveID string,
	restored *bool,
) {
	total := uint32(len(strategies))
	passed := make([]probedCandidate, 0, len(strategies))

	for idx, spec := range strategies {
		if idx > 0 && m.cfg.StrategyProber == nil {
			if settle := m.probeSettleDelay(); settle > 0 {
				timer := time.NewTimer(settle)
				select {
				case <-ctx.Done():
					timer.Stop()
					m.recordProbeCancelled(prevActiveID, startNetEpoch, startConfigGen)
					m.publishProbeCancelled(opID, uint32(idx+1), total, spec, 0)
					return
				case <-timer.C:
				}
			}
		}

		stepIndex := uint32(idx + 1)
		if ctx.Err() != nil || m.netEpoch.Load() != startNetEpoch || m.configGen.Load() != startConfigGen {
			m.recordProbeCancelled(prevActiveID, startNetEpoch, startConfigGen)
			m.publishProbeCancelled(opID, stepIndex, total, spec, 0)
			return
		}

		m.publishProbeStep(opID, stepIndex, total, spec, enginev1.StepStatus_STEP_STATUS_RUNNING, "testing "+spec.DisplayName, 0, false, false)

		started := m.cfg.Now()
		stepCtx, stepCancel := context.WithTimeout(ctx, defaultProbeStepTimeout)
		res, probeErr := m.probeSingleStrategy(stepCtx, spec)
		stepCancel()

		elapsedMs := res.LatencyMs
		if elapsedMs <= 0 {
			elapsedMs = max(int64(1), m.cfg.Now().Sub(started).Milliseconds())
		}

		if ctx.Err() != nil || m.netEpoch.Load() != startNetEpoch || m.configGen.Load() != startConfigGen {
			m.recordProbeCancelled(prevActiveID, startNetEpoch, startConfigGen)
			m.publishProbeCancelled(opID, stepIndex, total, spec, elapsedMs)
			return
		}

		status := enginev1.StepStatus_STEP_STATUS_FAILED
		detail := res.Detail
		if probeErr == nil && res.Passed {
			status = enginev1.StepStatus_STEP_STATUS_PASSED
			if detail == "" {
				detail = fmt.Sprintf("strategy %s passed (%d ms)", spec.ID, elapsedMs)
			}
			score := res.Score
			if score <= 0 {
				score = 1
			}
			passed = append(passed, probedCandidate{
				id:        spec.ID,
				score:     score,
				latencyMs: elapsedMs,
				orderIdx:  idx,
			})
		} else if detail == "" {
			if probeErr != nil {
				detail = probeErr.Error()
			} else {
				detail = fmt.Sprintf("strategy %s failed", spec.ID)
			}
		}

		isLast := idx == len(strategies)-1
		if m.cfg.StopOnFirstPass && status == enginev1.StepStatus_STEP_STATUS_PASSED {
			isLast = true
		}

		if ctx.Err() != nil || m.netEpoch.Load() != startNetEpoch || m.configGen.Load() != startConfigGen {
			m.recordProbeCancelled(prevActiveID, startNetEpoch, startConfigGen)
			m.publishProbeCancelled(opID, stepIndex, total, spec, elapsedMs)
			return
		}

		// Commit winning strategy, verified reserves, and restart winws BEFORE clearing
		// active operation ownership and publishing finished=true (WIRE-3), so Stop/
		// StartAutoProbe wait for process restoration and callers immediately observe steady state.
		if isLast {
			if !m.commitProbeResults(ctx, startCatalog, startNetEpoch, startConfigGen, passed, isFallback, prevActiveID) {
				m.recordProbeCancelled(prevActiveID, startNetEpoch, startConfigGen)
				m.publishProbeCancelled(opID, stepIndex, total, spec, elapsedMs)
				return
			}
			restore := m.isMonitoring()
			if restore && restored != nil && !*restored {
				*restored = true
				_ = m.startWinwsForStrategy(context.Background(), "", m.isMonitoring)
			}
			m.probeMu.Lock()
			if m.activeOpID == opID {
				m.activeOpID = ""
				m.activeStop = nil
				m.activeDone = nil
			}
			m.probeMu.Unlock()
		}

		m.publishProbeStep(opID, stepIndex, total, spec, status, detail, elapsedMs, isLast, false)

		if isLast {
			m.notifyWatchdogUpdate()
			break
		}
	}
}

func (m *Manager) commitProbeResults(
	ctx context.Context,
	startCatalog *StrategyCatalog,
	startNetEpoch uint64,
	startConfigGen uint64,
	passed []probedCandidate,
	isFallback bool,
	prevActiveID string,
) bool {
	m.syncCatalogIfNeeded()
	now := m.cfg.Now()
	nowMs := now.UnixMilli()
	ttl := m.effectiveReserveTTL()
	expiresMs := now.Add(ttl).UnixMilli()

	sort.Slice(passed, func(i, j int) bool {
		if passed[i].score != passed[j].score {
			return passed[i].score > passed[j].score
		}
		if passed[i].latencyMs != passed[j].latencyMs {
			return passed[i].latencyMs < passed[j].latencyMs
		}
		return passed[i].orderIdx < passed[j].orderIdx
	})

	// Serialize final validation and publication with pause and stop.
	m.probeMu.Lock()
	defer m.probeMu.Unlock()
	m.mu.Lock()
	defer m.mu.Unlock()
	if ctx.Err() != nil || m.catalog != startCatalog || m.netEpoch.Load() != startNetEpoch || m.configGen.Load() != startConfigGen {
		return false
	}

	m.state.LastAutoProbeMs = nowMs
	m.state.ReserveTTLMs = ttl.Milliseconds()
	m.state.ReserveUpdatedMs = nowMs

	if len(passed) == 0 {
		m.state.Reserves = nil
		m.state.ReserveReason = int32(enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_EMPTY)
		m.state.LastError = "no zapret strategy passed auto-probe"
		_ = m.saveStateLocked()
		return true
	}

	best := passed[0]
	if _, ok := m.catalog.Lookup(best.id); !ok {
		return false
	}

	m.state.ActiveStrategyID = best.id
	m.state.ManualMode = false
	m.state.LastError = ""
	m.clearQuarantineLocked(best.id)
	b := true
	m.state.LastHealthCheckMs = nowMs
	m.state.LastHealthPassed = &b

	reserves := make([]persistedReserve, 0, maxZapretReserves)
	seen := map[string]bool{best.id: true}
	for _, cand := range passed[1:] {
		if seen[cand.id] {
			continue
		}
		if _, ok := m.catalog.Lookup(cand.id); !ok {
			continue
		}
		seen[cand.id] = true
		m.clearQuarantineLocked(cand.id)
		reserves = append(reserves, persistedReserve{
			StrategyID:       cand.id,
			Score:            int32(cand.score),
			LatencyMs:        cand.latencyMs,
			VerifiedAtUnixMs: nowMs,
			ExpiresAtUnixMs:  expiresMs,
		})
		if len(reserves) >= maxZapretReserves {
			break
		}
	}
	m.state.Reserves = reserves
	if len(reserves) > 0 {
		m.state.ReserveReason = int32(enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_UNSPECIFIED)
	} else {
		m.state.ReserveReason = int32(enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_EMPTY)
	}

	reason := "auto_probe_selected"
	if isFallback {
		reason = "full_probe_fallback"
	}
	m.appendHistoryLocked(enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_AUTO_PROBE_SELECTED, prevActiveID, best.id, reason, best.latencyMs, now)
	_ = m.saveStateLocked()
	return true
}

func (m *Manager) probeSingleStrategy(ctx context.Context, spec StrategySpec) (StrategyProbeResult, error) {
	m.mu.Lock()
	catalog := m.catalog
	gameFilter := enginev1.ZapretGameFilterMode(m.state.GameFilterMode)
	ipsetMode := enginev1.ZapretIpsetMode(m.state.IpsetMode)
	hybridTunCIDR := m.hybridTunCIDR
	m.mu.Unlock()

	if m.cfg.StrategyProber == nil {
		if err := ensureWritableUserListsExist(m.cfg.ZapretDir); err != nil {
			return StrategyProbeResult{Passed: false, Detail: err.Error()}, err
		}
	}

	args, err := m.buildWinwsArgs(catalog, m.cfg.ZapretDir, spec.ID, gameFilter, ipsetMode, hybridTunCIDR)
	if err != nil {
		return StrategyProbeResult{Passed: false, Detail: err.Error()}, err
	}

	if m.cfg.StrategyProber != nil {
		return m.cfg.StrategyProber(ctx, spec.ID, args)
	}

	exePath := m.winwsExecutablePath()
	cmd, ownedJob, outputBuf, err := m.launchBoundProcess(ctx, exePath, args)
	if err != nil {
		return StrategyProbeResult{Passed: false, Detail: err.Error()}, err
	}

	waitDone := make(chan error, 1)
	go func() {
		waitDone <- cmd.Wait()
	}()

	stopAndWait := func() {
		if ownedJob != nil {
			_ = ownedJob.Close()
		} else if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		<-waitDone
	}

	started := m.cfg.Now()
	if grace := m.probeWarmupPeriod(); grace > 0 {
		timer := time.NewTimer(grace)
		select {
		case waitErr := <-waitDone:
			timer.Stop()
			if ownedJob != nil {
				_ = ownedJob.Close()
			}
			msg := formatWinwsExitDetail(cmd, waitErr, outputBuf)
			elapsed := max(int64(1), m.cfg.Now().Sub(started).Milliseconds())
			return StrategyProbeResult{Passed: false, Detail: msg, LatencyMs: elapsed}, errors.New(msg)
		case <-ctx.Done():
			timer.Stop()
			stopAndWait()
			return StrategyProbeResult{Passed: false, Detail: ctx.Err().Error()}, ctx.Err()
		case <-timer.C:
		}
	}

	if m.cfg.TargetsProber != nil {
		res, pErr := m.cfg.TargetsProber.ProbeTargets(ctx, m.cfg.ZapretDir)
		elapsed := res.LatencyMs
		if elapsed <= 0 {
			elapsed = max(int64(1), m.cfg.Now().Sub(started).Milliseconds())
		}

		// Check whether winws exited during the probe before tearing it down.
		select {
		case waitErr := <-waitDone:
			if ownedJob != nil {
				_ = ownedJob.Close()
			}
			msg := formatWinwsExitDetail(cmd, waitErr, outputBuf)
			return StrategyProbeResult{Passed: false, Detail: msg, LatencyMs: elapsed}, errors.New(msg)
		default:
			stopAndWait()
		}

		if pErr != nil {
			if res.Detail == "" {
				res.Detail = pErr.Error()
			}
			res.LatencyMs = elapsed
			return res, pErr
		}
		if res.Detail == "" {
			if res.Passed {
				res.Detail = fmt.Sprintf("strategy %s verified (%d ms)", spec.ID, elapsed)
			} else {
				res.Detail = fmt.Sprintf("strategy %s targets probe failed", spec.ID)
			}
		}
		res.LatencyMs = elapsed
		return res, nil
	}

	if m.cfg.DirectProber != nil {
		ok, pErr := m.cfg.DirectProber.ProbeDirectInternet(ctx)
		elapsed := max(int64(1), m.cfg.Now().Sub(started).Milliseconds())

		// Check whether winws exited during the probe before tearing it down.
		select {
		case waitErr := <-waitDone:
			if ownedJob != nil {
				_ = ownedJob.Close()
			}
			msg := formatWinwsExitDetail(cmd, waitErr, outputBuf)
			return StrategyProbeResult{Passed: false, Detail: msg, LatencyMs: elapsed}, errors.New(msg)
		default:
			stopAndWait()
		}

		if pErr != nil {
			return StrategyProbeResult{Passed: false, Detail: pErr.Error(), LatencyMs: elapsed}, pErr
		}
		if !ok {
			return StrategyProbeResult{Passed: false, Detail: "probe returned false", LatencyMs: elapsed}, nil
		}
		return StrategyProbeResult{
			Passed:    true,
			Detail:    fmt.Sprintf("strategy %s verified (%d ms)", spec.ID, elapsed),
			LatencyMs: elapsed,
		}, nil
	}

	stopAndWait()
	return StrategyProbeResult{
		Passed:    true,
		Detail:    fmt.Sprintf("strategy %s started under Job Object", spec.ID),
		LatencyMs: max(int64(1), m.cfg.Now().Sub(started).Milliseconds()),
	}, nil
}

func (m *Manager) probeWarmupPeriod() time.Duration {
	if m.cfg.StartupGracePeriod != 0 {
		return m.startupGracePeriod()
	}
	if m.cfg.TargetsProber != nil {
		return defaultProbeWinwsWarmup
	}
	return m.startupGracePeriod()
}

func (m *Manager) probeSettleDelay() time.Duration {
	if m.cfg.ProbeSettleDelay < 0 {
		return 0
	}
	if m.cfg.ProbeSettleDelay > 0 {
		return m.cfg.ProbeSettleDelay
	}
	return defaultProbeWinwsSettle
}

func (m *Manager) publishProbeCancelled(opID string, stepIndex, total uint32, spec StrategySpec, elapsedMs int64) {
	m.publishProbeStep(opID, stepIndex, total, spec, enginev1.StepStatus_STEP_STATUS_CANCELLED, "auto-probe cancelled", elapsedMs, true, true)
}

func (m *Manager) publishProbeStep(
	opID string,
	stepIndex uint32,
	total uint32,
	spec StrategySpec,
	status enginev1.StepStatus,
	detail string,
	elapsedMs int64,
	finished bool,
	cancelled bool,
) {
	if m.cfg.Bus == nil {
		return
	}
	m.cfg.Bus.Publish(&enginev1.EngineEvent{
		TimestampUnixMs: m.cfg.Now().UnixMilli(),
		Payload: &enginev1.EngineEvent_StepProgress{
			StepProgress: &enginev1.StepProgressEvent{
				OperationId: opID,
				TaskKind:    enginev1.StepTaskKind_STEP_TASK_KIND_ZAPRET_AUTO_PROBE,
				StepIndex:   stepIndex,
				TotalSteps:  total,
				StepId:      spec.ID,
				Title:       spec.DisplayName,
				Status:      status,
				Detail:      detail,
				ElapsedMs:   elapsedMs,
				Finished:    finished,
				Cancelled:   cancelled,
			},
		},
	})
}

// HandleGetZapretStatus serves the GetZapretStatus Protobuf RPC.
func (m *Manager) HandleGetZapretStatus(ctx context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_GetZapretStatus{
			GetZapretStatus: &enginev1.GetZapretStatusResponse{
				Status: m.Status(ctx),
			},
		},
	}
}

// HandleSetZapretConfig serves the SetZapretConfig Protobuf RPC.
func (m *Manager) HandleSetZapretConfig(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	st, err := m.SetConfig(ctx, req.GetSetZapretConfig())
	if err != nil {
		return mapZapretError(err)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_SetZapretConfig{
			SetZapretConfig: &enginev1.SetZapretConfigResponse{
				Status: st,
			},
		},
	}
}

// HandleInstallOrUpdateZapret serves the InstallOrUpdateZapret Protobuf RPC.
func (m *Manager) HandleInstallOrUpdateZapret(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	inReq := req.GetInstallOrUpdateZapret()
	force := false
	if inReq != nil {
		force = inReq.GetForce()
	}
	st, err := m.InstallOrUpdate(ctx, InstallOptions{
		Force:          force,
		ConsentGranted: true,
	})
	if err != nil {
		return mapZapretError(err)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_InstallOrUpdateZapret{
			InstallOrUpdateZapret: &enginev1.InstallOrUpdateZapretResponse{
				OperationId: fmt.Sprintf("zapret-install-%d", m.cfg.Now().UnixNano()),
				Status:      st,
			},
		},
	}
}

// HandleRollbackZapret serves the RollbackZapret Protobuf RPC.
func (m *Manager) HandleRollbackZapret(ctx context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
	st, err := m.Rollback(ctx)
	if err != nil {
		return mapZapretError(err)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_RollbackZapret{
			RollbackZapret: &enginev1.RollbackZapretResponse{
				Status: st,
			},
		},
	}
}

// HandleReadZapretUserList serves the ReadZapretUserList Protobuf RPC.
func (m *Manager) HandleReadZapretUserList(ctx context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
	res, err := m.ReadUserList(ctx)
	if err != nil {
		return mapZapretError(err)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_ReadZapretUserList{
			ReadZapretUserList: res,
		},
	}
}

// HandleWriteZapretUserList serves the WriteZapretUserList Protobuf RPC.
func (m *Manager) HandleWriteZapretUserList(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	wReq := req.GetWriteZapretUserList()
	if wReq == nil {
		return rpc.ErrorResponse(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "write_zapret_user_list request is required", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	res, err := m.WriteUserList(ctx, wReq.GetLines())
	if err != nil {
		return mapZapretError(err)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_WriteZapretUserList{
			WriteZapretUserList: res,
		},
	}
}

// HandleStartZapretAutoProbe serves the StartZapretAutoProbe Protobuf RPC.
func (m *Manager) HandleStartZapretAutoProbe(ctx context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
	res, err := m.StartAutoProbe(ctx)
	if err != nil {
		return mapZapretError(err)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_StartZapretAutoProbe{
			StartZapretAutoProbe: res,
		},
	}
}

func mapZapretError(err error) *enginev1.EngineResponse {
	switch {
	case errors.Is(err, ErrInvalidStrategy),
		errors.Is(err, ErrInvalidUserListLine),
		errors.Is(err, ErrUserListTooLarge),
		errors.Is(err, ErrConsentRequired),
		errors.Is(err, ErrBaseListReadOnly):
		return rpc.ErrorResponse(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	case errors.Is(err, ErrNoBackupAvailable), errors.Is(err, ErrEmptyCatalog), errors.Is(err, os.ErrNotExist):
		return rpc.ErrorResponse(enginev1.ErrorCode_ERROR_CODE_NOT_FOUND, err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	case errors.Is(err, context.Canceled):
		return rpc.ErrorResponse(enginev1.ErrorCode_ERROR_CODE_CANCELLED, err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	case errors.Is(err, context.DeadlineExceeded):
		return rpc.ErrorResponse(enginev1.ErrorCode_ERROR_CODE_TIMEOUT, err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	default:
		return rpc.ErrorResponse(enginev1.ErrorCode_ERROR_CODE_INTERNAL, err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
}
