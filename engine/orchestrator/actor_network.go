package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net/netip"
	"net/url"
	"slices"
	"strings"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/netwatch"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
	"google.golang.org/protobuf/proto"
)

func callActor[T any](a *Actor, ctx context.Context, fn func(*actorState) T) (T, error) {
	var zero T
	if ctx == nil {
		ctx = context.Background()
	}
	ch := make(chan T, 1)
	if err := a.do(ctx, func(st *actorState) {
		ch <- fn(st)
	}); err != nil {
		return zero, err
	}
	select {
	case v := <-ch:
		return v, nil
	case <-a.ctx.Done():
		return zero, ErrActorClosed
	case <-ctx.Done():
		return zero, ctx.Err()
	}
}

// ReportChannelDegraded notifies the actor of channel degradation (TR-06).
func (a *Actor) ReportChannelDegraded(ctx context.Context, reason enginev1.ReasonCode, detail string) error {
	err, callErr := callActor(a, ctx, func(st *actorState) error {
		if st.state == StateConnectedUnverified || st.state == StateConnectedVerified {
			a.onChannelDegraded(st, reason, detail)
			return nil
		}
		_, err := a.transition(st, EventChannelDegraded, GuardContext{DegradeReason: reason}, reason, detail)
		return err
	})
	if callErr != nil {
		return callErr
	}
	return err
}

func stopTransientTimersAndWorkers(st *actorState) {
	stopTimer(&st.zapretTimer, &st.zapretC)
	st.nextZapretCheckAt = time.Time{}
	stopTimer(&st.phase2Timer, &st.phase2C)
	stopTimer(&st.rollbackTimer, &st.rollbackC)
	stopTimer(&st.offlineTimer, &st.offlineC)
	stopTimer(&st.failoverTimer, &st.failoverC)
	stopTimer(&st.driftTimer, &st.driftC)
	st.driftCheckToken = 0
	st.standbyStoreRetryCount = 0
	cancelFn(&st.opCancel)
	cancelFn(&st.phase2Cancel)
	st.fromApplying = false
	st.fromNetSwap = false
}

func (a *Actor) pauseZapretWatchdog() {
	if a.cfg.zapret == nil {
		return
	}
	if p, ok := a.cfg.zapret.(interface{ PauseWatchdog() }); ok {
		p.PauseWatchdog()
	}
}

func (a *Actor) resumeZapretWatchdog() {
	if a.cfg.zapret == nil {
		return
	}
	if r, ok := a.cfg.zapret.(interface{ ResumeWatchdog() }); ok {
		r.ResumeWatchdog()
	}
}

func (a *Actor) haltActiveSession(st *actorState) {
	stopTransientTimersAndWorkers(st)
	clearStandbyPool(st)
	a.bumpGeneration(st)
	st.clearOverrideRPCDone = false
	a.stopWatchdogSession(st)
	a.pauseZapretWatchdog()
}

// ReportNetworkLost immediately applies TR-16 (e.g. from netwatch 3s-debounced EventOffline).
func (a *Actor) ReportNetworkLost(ctx context.Context) error {
	err, callErr := callActor(a, ctx, func(st *actorState) error {
		stopTimer(&st.offlineTimer, &st.offlineC)
		if st.state == StateOffline || st.state == StateAttention || st.state == StateFault {
			return nil
		}
		_, err := a.transition(st, EventNetworkLost3s, GuardContext{}, enginev1.ReasonCode_REASON_CODE_NET_DOWN, "network lost for >= 3s")
		if err == nil {
			a.haltActiveSession(st)
		}
		return err
	})
	if callErr != nil {
		return callErr
	}
	return err
}

// NotifyRawNetworkDown starts the 3s offline debounce timer inside the actor.
func (a *Actor) NotifyRawNetworkDown(ctx context.Context) error {
	return a.do(ctx, func(st *actorState) {
		if st.state == StateIdle || st.state == StateStopping || st.state == StateOffline || st.state == StateAttention || st.state == StateFault {
			return
		}
		if st.offlineTimer == nil {
			resetTimer(&st.offlineTimer, &st.offlineC, a.cfg.timers.OfflineDebounce)
		}
	})
}

func (a *Actor) handleOfflineTimeout(st *actorState) {
	if st.state == StateIdle || st.state == StateStopping || st.state == StateOffline || st.state == StateAttention || st.state == StateFault {
		return
	}
	if _, err := a.transition(st, EventNetworkLost3s, GuardContext{}, enginev1.ReasonCode_REASON_CODE_NET_DOWN, "offline 3s debounce elapsed"); err != nil {
		return
	}
	a.haltActiveSession(st)
}

// ReportOsSuspend transitions active/non-idle states into Suspended (TR-17).
func (a *Actor) ReportOsSuspend(ctx context.Context) error {
	err, callErr := callActor(a, ctx, func(st *actorState) error {
		if st.state == StateAttention || st.state == StateFault {
			return nil
		}
		wasStopping := st.state == StateStopping
		_, err := a.transition(st, EventOsSuspend, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "OS suspended")
		if err == nil {
			if wasStopping {
				st.disconnectPending = true
			}
			a.haltActiveSession(st)
		}
		return err
	})
	if callErr != nil {
		return callErr
	}
	return err
}

func (a *Actor) completePendingDisconnectOnResume(st *actorState) netSwapAction {
	stopTransientTimersAndWorkers(st)
	clearStandbyPool(st)
	a.bumpGeneration(st)
	a.stopWatchdogSession(st)
	if st.state != StateStopping {
		if _, err := a.transition(st, EventDisconnect, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "completing pending disconnect after resume"); err != nil {
			return netSwapAction{err: err}
		}
	}
	stopErr := a.stopRunnerChecked(context.Background())
	zapretErr := a.stopZapretAll(context.Background())
	if err := combineStopErrors(stopErr, zapretErr); err != nil {
		return netSwapAction{err: err}
	}
	st.coreExited = nil
	st.activePatch = nil

	resetEntryID, resetTag := computeDisconnectResetTarget(st)
	if a.cfg.store != nil && resetEntryID != "" && resetTag != "" {
		if dbErr := updateServerActiveTag(a.ctx, a.cfg.store, resetEntryID, resetTag); dbErr != nil {
			return netSwapAction{err: dbErr}
		}
	}
	a.finalizeDisconnectedState(st, resetEntryID, resetTag)
	return netSwapAction{}
}

type netSwapAction struct {
	err                  error
	gen                  uint64
	apiPort              int
	balancerTag          string
	targetTag            string
	entryID              string
	mode                 enginev1.ConnectionMode
	settings             *enginev1.Settings
	needClearOverride    bool
	needTagPersistRetry  bool
	needPersistSelection bool
	needSelectAndStart   bool
	needZapretStart      bool
	connectEntryID       string
	connectTargetTag     string
	selectSeq            uint64
	opCtx                context.Context
	wasOverridden        bool
	cancelingPin         bool
	needWatchdogReset    bool
}

func (a netSwapAction) hasAsyncWork() bool {
	return a.needClearOverride || a.needTagPersistRetry || a.needPersistSelection || a.needSelectAndStart || a.needZapretStart
}

// ReportNetChanged handles NetChanged (TR-18 -> Switching -> TR-19 -> Verifying).
func (a *Actor) ReportNetChanged(ctx context.Context, ev netwatch.NetChangedEvent) error {
	if ctx == nil {
		ctx = context.Background()
	}
	ch := make(chan netSwapAction, 1)
	if err := a.do(ctx, func(st *actorState) {
		ch <- a.startNetChangedLocked(st, ev)
	}); err != nil {
		return err
	}
	var res netSwapAction
	select {
	case res = <-ch:
	case <-a.ctx.Done():
		return ErrActorClosed
	case <-ctx.Done():
		go func() {
			select {
			case late := <-ch:
				if late.err == nil && late.hasAsyncWork() {
					_ = a.completeNetChangedAction(ctx, late)
				}
			case <-a.ctx.Done():
			}
		}()
		return ctx.Err()
	}
	if res.err != nil {
		return res.err
	}
	if res.hasAsyncWork() {
		return a.completeNetChangedAction(ctx, res)
	}
	return nil
}

func (a *Actor) startNetChangedLocked(st *actorState, ev netwatch.NetChangedEvent) netSwapAction {
	stopTimer(&st.offlineTimer, &st.offlineC)
	stopTimer(&st.failoverTimer, &st.failoverC)
	stopTimer(&st.driftTimer, &st.driftC)
	st.network = ev.Fingerprint
	a.emitEvent(&enginev1.EngineEvent{
		Payload: &enginev1.EngineEvent_NetChanged{
			NetChanged: &enginev1.NetChangedEvent{Network: ev.Fingerprint.ToProto()},
		},
	})
	if st.quarantine != nil {
		st.quarantine.ResetAll()
	}
	_ = clearAllServerQuarantines(a.ctx, a.cfg.store, st.activeSubID)
	if st.flapGuard != nil {
		st.flapGuard.Reset()
	}
	if st.backoff != nil {
		st.backoff.Reset()
	}
	st.attemptedEntries = nil
	clearStandbyPool(st)
	if a.cfg.zapret != nil {
		if nz, ok := a.cfg.zapret.(interface{ NotifyNetChanged() }); ok {
			nz.NotifyNetChanged()
		}
	}

	if st.state == StateIdle || st.state == StateAttention || st.state == StateFault {
		return netSwapAction{}
	}
	if st.disconnectPending && (st.state == StateSuspended || st.state == StateOffline || st.state == StateStopping) {
		return a.completePendingDisconnectOnResume(st)
	}
	if st.state == StateStopping {
		return netSwapAction{}
	}

	cancelFn(&st.pingCancel)
	stopTransientTimersAndWorkers(st)
	st.consecutiveStartFailures = 0
	st.clearTagPersistFailures = 0
	st.clearOverrideRPCDone = false
	st.lastCoreCrashReason = enginev1.ReasonCode_REASON_CODE_UNSPECIFIED
	st.lastCoreCrashDetail = ""

	balancerTag := st.pinnedBalancerTag
	if balancerTag == "" {
		balancerTag = st.activeBalancerTag
	}
	wasOverridden := st.overrideActive || st.pinnedNodeTag != "" || st.pinnedBalancerTag != ""
	cancelingPin := st.overrideInFlight
	shouldClearOverride := balancerTag != ""
	poolTag := st.activeTag
	if st.activeBalancerTag != "" {
		poolTag = st.activeBalancerTag
	} else if balancerTag != "" {
		poolTag = balancerTag
	}

	if _, err := a.transition(st, EventNetChanged, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "network changed: "+ev.Fingerprint.FingerprintID); err != nil {
		return netSwapAction{err: err}
	}
	gen := a.bumpGeneration(st)
	st.pendingAutoSwitch = nil
	st.watchdogEpochInvalidated = true
	if st.activeWatchdogNetEpoch != 0 {
		st.activeWatchdogNetEpoch++
	}

	var apiPort int
	var restarted bool
	var startErr error
	var running bool
	var exited <-chan CoreExitInfo
	if a.cfg.runner != nil {
		a.runnerMu.Lock()
		running = a.cfg.runner.IsRunning() || a.stopUnconfirmed.Load()
		if running && st.activePatch != nil && st.coreExited == nil {
			exited = a.cfg.runner.Exited()
		}
		a.runnerMu.Unlock()
	}
	prevOwnerID := st.coreOwnerEntryID
	restartEntryID := prevOwnerID
	if restartEntryID == "" {
		restartEntryID = st.activeEntryID
	}
	if st.activePatch != nil {
		if a.cfg.runner != nil && !running {
			// Process exited before coreExited was handled: drop stale patch and Watchdog session.
			st.coreExited = nil
			st.activePatch = nil
			st.coreOwnerEntryID = ""
			a.stopWatchdogSession(st)
		} else {
			apiPort = st.activePatch.Ports.APIPort
			if st.coreExited == nil && a.cfg.runner != nil && running {
				st.coreExited = exited
			}
		}
	} else if a.cfg.runner != nil && running {
		if stopErr := a.stopRunnerChecked(context.Background()); stopErr != nil {
			a.failNetChangedToFault(st, gen, stopErr, false)
			return netSwapAction{gen: gen}
		}
		st.coreOwnerEntryID = ""
		running = false
	}

	if st.mode == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET && a.cfg.zapret != nil && (st.zapretStartPending || !a.hasActiveZapretForMode(st.mode)) {
		opCtx, cancel := context.WithCancel(a.ctx)
		st.opCancel = cancel
		return netSwapAction{
			gen:             gen,
			mode:            st.mode,
			needZapretStart: true,
			opCtx:           opCtx,
		}
	}

	if !running && st.mode != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET && st.connectNeedsCandidateSelection && a.cfg.subStore != nil {
		opCtx, cancel := context.WithCancel(a.ctx)
		st.opCancel = cancel
		return netSwapAction{
			gen:                gen,
			mode:               st.mode,
			settings:           cloneSettings(st.settings),
			needSelectAndStart: true,
			connectEntryID:     st.connectEntryID,
			connectTargetTag:   st.connectTargetTag,
			selectSeq:          st.selectServerSeq,
			opCtx:              opCtx,
		}
	}

	if a.cfg.runner != nil && !running && st.mode != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET && a.cfg.subStore != nil && restartEntryID != "" {
		if prevOwnerID != "" && prevOwnerID != restartEntryID {
			st.activeBalancerTag = ""
			poolTag = ""
		}
		if srv, sErr := a.cfg.subStore.GetServer(a.ctx, restartEntryID); sErr == nil {
			if st.activeBalancerTag != "" && !slices.Contains(srv.BalancerTags, st.activeBalancerTag) {
				st.activeBalancerTag = ""
				poolTag = ""
			}
			if poolTag != "" && !serverHasTag(*srv, poolTag) {
				poolTag = ""
			}
			if poolTag == "" {
				poolTag = pickServerTargetTag(*srv, "")
			}
			prepTag := poolTag
			if st.activeBalancerTag == "" {
				if bal := resolveBalancerTagForServer(*srv, nil, poolTag); bal != "" {
					prepTag = bal
				}
			}
			if patchRes, pErr := a.preparePatchedConfig(*srv, st.settings, st.mode, prepTag, a.cfg.zapretDir, a.cfg.prewarm); pErr != nil {
				startErr = pErr
			} else if exitCh, rErr := a.testAndStartRunner(a.ctx, string(patchRes.TrimmedTestJSON), CoreStartConfig{
				ConfigJSON:               string(patchRes.ConfigJSON),
				TrimmedTestJSON:          string(patchRes.TrimmedTestJSON),
				RequireSystemDNSFallback: patchRes.RequireSystemDNSFallback,
				ProbePort:                patchRes.Ports.ProbePort,
			}); rErr != nil {
				startErr = rErr
			} else {
				var zErr error
				if st.mode == enginev1.ConnectionMode_CONNECTION_MODE_HYBRID && a.cfg.zapret != nil {
					_, zErr = a.startZapretOwned(a.ctx, st.mode, patchRes)
				}
				if zErr != nil {
					if stopErr := a.stopRunnerChecked(context.Background()); stopErr != nil {
						a.failNetChangedToFault(st, gen, stopErr, false)
						return netSwapAction{gen: gen}
					}
					st.coreExited = nil
					st.activePatch = nil
					st.coreOwnerEntryID = ""
					startErr = zErr
				} else {
					st.activePatch = patchRes
					apiPort = patchRes.Ports.APIPort
					st.coreExited = exitCh
					st.coreOwnerEntryID = srv.EntryID
					restarted = true
					running = true
					bal := resolveBalancerTagForServer(*srv, patchRes, prepTag)
					st.activeBalancerTag = bal
					if bal != "" {
						st.activeTag = bal
					} else {
						st.activeTag = pickServerTargetTag(*srv, prepTag)
					}
				}
			}
		}
	}

	ownerID := a.sessionEntryID(st)
	var persistTagErr error
	var persistSelectionErr error
	if restarted || (a.cfg.runner != nil && !running) {
		if !restarted {
			st.coreOwnerEntryID = ""
			ownerID = restartEntryID
		}
		st.overrideActive = false
		st.userPinnedOverride = false
		st.pinnedNodeTag = ""
		st.pinnedBalancerTag = ""
		st.overrideInFlight = false
		st.clearOverrideRPCDone = false
		if st.activeBalancerTag != "" {
			st.activeTag = st.activeBalancerTag
		}
		if restarted && ownerID != "" && st.activeTag != "" {
			if dbErr := updateServerActiveTag(a.ctx, a.cfg.store, ownerID, st.activeTag); dbErr != nil {
				persistTagErr = dbErr
			} else if sErr := a.persistStartedSelection(st, ownerID); sErr != nil {
				persistSelectionErr = sErr
			}
		} else if restarted {
			if sErr := a.persistStartedSelection(st, ownerID); sErr != nil {
				persistSelectionErr = sErr
			}
		}
	}

	targetTag := st.activeTag
	if st.activeBalancerTag != "" {
		targetTag = st.activeBalancerTag
	} else if balancerTag != "" && (restarted && st.activeBalancerTag == "" || !restarted) {
		if !restarted {
			targetTag = balancerTag
		}
	}

	needWatchdogReset := restarted || (wasOverridden && st.activeBalancerTag != "")
	needClearOverride := startErr == nil && !restarted && (wasOverridden || cancelingPin || (shouldClearOverride && a.cfg.routing != nil && apiPort > 0 && balancerTag != ""))
	if needClearOverride || persistTagErr != nil || persistSelectionErr != nil {
		return netSwapAction{
			gen:                  gen,
			apiPort:              apiPort,
			balancerTag:          balancerTag,
			targetTag:            targetTag,
			entryID:              ownerID,
			mode:                 st.mode,
			settings:             cloneSettings(st.settings),
			needClearOverride:    needClearOverride,
			needTagPersistRetry:  persistTagErr != nil,
			needPersistSelection: restarted && (persistTagErr != nil || persistSelectionErr != nil),
			wasOverridden:        wasOverridden,
			cancelingPin:         cancelingPin,
			needWatchdogReset:    needWatchdogReset,
		}
	}

	if err := a.finishNetChanged(st, gen, startErr, needWatchdogReset); err != nil {
		return netSwapAction{err: err}
	}
	return netSwapAction{gen: gen}
}

const maxSQLiteTagPersistRetries = 3

func (a *Actor) tagPersistRetryLimit() int {
	limit := a.cfg.timers.ConsecutiveStartFailuresForFault
	if limit <= 0 || limit > maxSQLiteTagPersistRetries {
		return maxSQLiteTagPersistRetries
	}
	return limit
}

func resolveBalancerTagForServer(srv store.StoredServer, patchRes *patcher.PatchResult, tag string) string {
	if slices.Contains(srv.BalancerTags, tag) {
		return tag
	}
	if bal := resolveBalancerForFallbackTag(srv, patchRes, tag); bal != "" {
		return bal
	}
	if bal := resolveBalancerForNodeTag(srv, patchRes, tag); bal != "" {
		return bal
	}
	if len(srv.BalancerTags) > 0 {
		return srv.BalancerTags[0]
	}
	return ""
}

func serverHasTag(srv store.StoredServer, tag string) bool {
	if tag == "" {
		return false
	}
	if slices.Contains(srv.BalancerTags, tag) {
		return true
	}
	for _, n := range srv.Nodes {
		if n.Tag == tag {
			return true
		}
	}
	return false
}

func (a *Actor) persistStartedSelection(st *actorState, startedEntryID string) error {
	if st == nil {
		return nil
	}
	if startedEntryID != "" && st.activeEntryID == startedEntryID {
		if err := markLastUsedServer(a.ctx, a.cfg.store, st.activeSubID, startedEntryID); err != nil {
			return err
		}
	}
	if err := saveSessionState(a.ctx, a.cfg.store, &persistedSession{
		ActiveSubscriptionID: st.activeSubID,
		ActiveEntryID:        st.activeEntryID,
		ActiveMode:           st.mode,
		Settings:             st.settings,
	}, a.cfg.now()); err != nil {
		return err
	}
	return nil
}

func (a *Actor) sessionEntryID(st *actorState) string {
	if st == nil {
		return ""
	}
	if st.coreOwnerEntryID != "" {
		return st.coreOwnerEntryID
	}
	return st.activeEntryID
}

func (a *Actor) consumeClearedOverrideOnProcessReplace(st *actorState, srv *store.StoredServer) string {
	if st == nil {
		return ""
	}
	wasCleared := st.clearOverrideRPCDone
	st.clearOverrideRPCDone = false
	st.overrideInFlight = false
	if !wasCleared {
		return st.activeTag
	}
	st.overrideActive = false
	st.userPinnedOverride = false
	st.pinnedBalancerTag = ""
	st.pinnedNodeTag = ""
	st.prevWorkingOverrideActive = false
	st.prevWorkingUserPinned = false
	st.prevWorkingPinnedBalancer = ""
	st.prevWorkingPinnedNode = ""
	poolTag := st.activeBalancerTag
	if poolTag == "" && srv != nil {
		poolTag = resolveBalancerTagForServer(*srv, nil, st.activeTag)
	}
	if poolTag != "" {
		st.activeTag = poolTag
		st.prevWorkingTag = poolTag
	}
	return st.activeTag
}

func (a *Actor) startZapretOwned(ctx context.Context, mode enginev1.ConnectionMode, patch *patcher.PatchResult) (uint64, error) {
	if a.cfg.zapret == nil {
		return 0, nil
	}
	a.zapretMu.Lock()
	defer a.zapretMu.Unlock()
	if err := a.cfg.zapret.StartForMode(ctx, mode, patch); err != nil {
		return 0, err
	}
	a.zapretOwnerSeq++
	a.zapretOwnerID = a.zapretOwnerSeq
	a.zapretMode = mode
	return a.zapretOwnerID, nil
}

func (a *Actor) startZapretForGen(opCtx context.Context, gen uint64, mode enginev1.ConnectionMode, patch *patcher.PatchResult) (stale bool, ownerID uint64, err error) {
	if a.cfg.zapret == nil {
		return false, 0, nil
	}
	a.zapretMu.Lock()
	defer a.zapretMu.Unlock()
	if opCtx.Err() != nil || a.latestGen.Load() != gen {
		return true, 0, nil
	}
	if err := a.cfg.zapret.StartForMode(opCtx, mode, patch); err != nil {
		return false, 0, err
	}
	a.zapretOwnerSeq++
	a.zapretOwnerID = a.zapretOwnerSeq
	a.zapretMode = mode
	if opCtx.Err() != nil || a.latestGen.Load() != gen {
		if err := a.cfg.zapret.Stop(context.Background()); err == nil {
			a.zapretOwnerID = 0
			a.zapretMode = enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED
		}
		return true, 0, nil
	}
	return false, a.zapretOwnerID, nil
}

func (a *Actor) stopZapretIfOwner(ctx context.Context, ownerID uint64) error {
	if ownerID == 0 || a.cfg.zapret == nil {
		return nil
	}
	a.zapretMu.Lock()
	defer a.zapretMu.Unlock()
	if a.zapretOwnerID != ownerID {
		return nil
	}
	if err := a.cfg.zapret.Stop(ctx); err != nil {
		return err
	}
	a.zapretOwnerID = 0
	a.zapretMode = enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED
	return nil
}

func (a *Actor) stopZapretAll(ctx context.Context) error {
	if a.cfg.zapret == nil {
		return nil
	}
	a.zapretMu.Lock()
	defer a.zapretMu.Unlock()
	if err := a.cfg.zapret.Stop(ctx); err != nil {
		return err
	}
	a.zapretOwnerID = 0
	a.zapretMode = enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED
	return nil
}

func combineStopErrors(stopErr, zapretErr error) error {
	switch {
	case stopErr != nil && zapretErr != nil:
		return errors.Join(stopErr, zapretErr)
	case stopErr != nil:
		return stopErr
	default:
		return zapretErr
	}
}

func (a *Actor) hasActiveZapret() bool {
	return a.hasActiveZapretForMode(enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED)
}

func (a *Actor) hasActiveZapretForMode(mode enginev1.ConnectionMode) bool {
	if a.cfg.zapret == nil {
		return false
	}
	a.zapretMu.Lock()
	defer a.zapretMu.Unlock()
	return a.zapretOwnerID != 0 && (mode == enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED || a.zapretMode == mode)
}

func (a *Actor) pingBatchSerialized(
	ctx context.Context,
	req libxray.PingBatchRequest,
	extraBlocked func() bool,
) (blocked bool, results []libxray.PingResult, err error) {
	a.runnerMu.Lock()
	defer a.runnerMu.Unlock()
	if (ctx != nil && ctx.Err() != nil) ||
		a.stopUnconfirmed.Load() ||
		a.cfg.adapter.GetXrayState() == libxray.StateRunning ||
		(a.cfg.runner != nil && a.cfg.runner.IsRunning()) ||
		(extraBlocked != nil && extraBlocked()) {
		return true, nil, nil
	}
	results, err = a.cfg.adapter.PingBatch(ctx, req)
	return false, results, err
}

func (a *Actor) hasActiveOrUnconfirmedCore() bool {
	if a.stopUnconfirmed.Load() {
		return true
	}
	if a.cfg.runner != nil && a.cfg.runner.IsRunning() {
		return true
	}
	if a.cfg.adapter != nil && a.cfg.adapter.GetXrayState() == libxray.StateRunning {
		return true
	}
	return false
}

func (a *Actor) stopRunnerChecked(ctx context.Context) error {
	a.runnerMu.Lock()
	defer a.runnerMu.Unlock()
	return a.stopRunnerCheckedUnlocked(ctx)
}

func (a *Actor) stopRunnerCheckedUnlocked(ctx context.Context) error {
	if a.cfg.runner == nil {
		a.runnerLaunchID = 0
		a.activeLaunchID.Store(0)
		a.stopUnconfirmed.Store(false)
		return nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := a.cfg.runner.Stop(ctx); err != nil {
		a.stopUnconfirmed.Store(true)
		return err
	}
	if a.cfg.runner.IsRunning() {
		a.stopUnconfirmed.Store(true)
		return fmt.Errorf("core runner still running after stop")
	}
	a.runnerLaunchID = 0
	a.activeLaunchID.Store(0)
	a.stopUnconfirmed.Store(false)
	return nil
}

func (a *Actor) startRunnerUnlocked(ctx context.Context, cfg CoreStartConfig) (uint64, <-chan CoreExitInfo, error) {
	if a.cfg.runner == nil {
		return 0, nil, nil
	}
	if err := a.cfg.runner.Start(ctx, cfg); err != nil {
		return 0, nil, err
	}
	a.runnerLaunchSeq++
	a.runnerLaunchID = a.runnerLaunchSeq
	a.activeLaunchID.Store(a.runnerLaunchID)
	a.stopUnconfirmed.Store(false)
	return a.runnerLaunchID, a.cfg.runner.Exited(), nil
}

func (a *Actor) stopTestAndStartForGen(
	opCtx context.Context,
	gen uint64,
	trimmedTestJSON string,
	cfg CoreStartConfig,
) (stale bool, launchID uint64, exitCh <-chan CoreExitInfo, phase string, err error) {
	a.runnerMu.Lock()
	defer a.runnerMu.Unlock()
	if opCtx.Err() != nil || a.latestGen.Load() != gen {
		return true, 0, nil, "", nil
	}
	if a.cfg.runner != nil && (a.cfg.runner.IsRunning() || a.stopUnconfirmed.Load()) {
		if stopErr := a.stopRunnerCheckedUnlocked(context.Background()); stopErr != nil {
			return false, 0, nil, "stop", stopErr
		}
	}
	if opCtx.Err() != nil || a.latestGen.Load() != gen {
		return true, 0, nil, "", nil
	}
	if tErr := a.cfg.adapter.TestXray(opCtx, trimmedTestJSON); tErr != nil {
		return false, 0, nil, "test", tErr
	}
	if opCtx.Err() != nil || a.latestGen.Load() != gen {
		return true, 0, nil, "", nil
	}
	lid, ch, sErr := a.startRunnerUnlocked(opCtx, cfg)
	if sErr != nil {
		return false, 0, nil, "start", sErr
	}
	return false, lid, ch, "", nil
}

func (a *Actor) stopTestAndStartUnlocked(ctx context.Context, trimmedTestJSON string, cfg CoreStartConfig) (launchID uint64, exitCh <-chan CoreExitInfo, phase string, err error) {
	a.runnerMu.Lock()
	defer a.runnerMu.Unlock()
	if a.cfg.runner != nil && (a.cfg.runner.IsRunning() || a.stopUnconfirmed.Load()) {
		if stopErr := a.stopRunnerCheckedUnlocked(context.Background()); stopErr != nil {
			return 0, nil, "stop", stopErr
		}
	}
	if tErr := a.cfg.adapter.TestXray(ctx, trimmedTestJSON); tErr != nil {
		return 0, nil, "test", tErr
	}
	lid, ch, sErr := a.startRunnerUnlocked(ctx, cfg)
	if sErr != nil {
		return 0, nil, "start", sErr
	}
	return lid, ch, "", nil
}

func (a *Actor) testAndStartRunner(ctx context.Context, trimmedTestJSON string, cfg CoreStartConfig) (<-chan CoreExitInfo, error) {
	a.runnerMu.Lock()
	defer a.runnerMu.Unlock()
	if a.cfg.runner != nil && (a.cfg.runner.IsRunning() || a.stopUnconfirmed.Load()) {
		return nil, ErrCoreAlreadyRunning
	}
	if tErr := a.cfg.adapter.TestXray(ctx, trimmedTestJSON); tErr != nil {
		return nil, tErr
	}
	_, ch, sErr := a.startRunnerUnlocked(ctx, cfg)
	return ch, sErr
}

func (a *Actor) stopRunnerIfLaunchID(ctx context.Context, launchID uint64) (bool, error) {
	if launchID == 0 {
		return false, nil
	}
	a.runnerMu.Lock()
	defer a.runnerMu.Unlock()
	if a.runnerLaunchID != launchID {
		return false, nil
	}
	if a.cfg.runner == nil {
		a.runnerLaunchID = 0
		a.activeLaunchID.Store(0)
		a.stopUnconfirmed.Store(false)
		return false, nil
	}
	return true, a.stopRunnerCheckedUnlocked(ctx)
}

func (a *Actor) stopRunner(ctx context.Context) error {
	a.runnerMu.Lock()
	defer a.runnerMu.Unlock()
	if a.cfg.runner == nil {
		a.runnerLaunchID = 0
		a.activeLaunchID.Store(0)
		a.stopUnconfirmed.Store(false)
		return nil
	}
	err := a.cfg.runner.Stop(ctx)
	if err == nil && !a.cfg.runner.IsRunning() {
		a.runnerLaunchID = 0
		a.activeLaunchID.Store(0)
		a.stopUnconfirmed.Store(false)
	} else {
		a.stopUnconfirmed.Store(true)
	}
	return err
}

func (a *Actor) failToFaultFromActive(st *actorState, reason enginev1.ReasonCode, detail string) {
	if reason == enginev1.ReasonCode_REASON_CODE_UNSPECIFIED {
		reason = enginev1.ReasonCode_REASON_CODE_CORE_CRASH
	}
	threshold := a.cfg.timers.ConsecutiveStartFailuresForFault
	if threshold <= 0 {
		threshold = 3
	}
	a.stopActiveCoreAndZapret(st)
	switch {
	case st.state == StateSwitching:
		if _, err := a.transition(st, EventNetSwitchReady, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, detail); err != nil {
			return
		}
	case st.state == StateRollback:
		if _, err := a.transition(st, EventRollbackRestored, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, detail); err != nil {
			return
		}
	case st.state != StateVerifying && st.state != StateStarting:
		if IsActiveState(st.state) || st.state == StateOffline || st.state == StateSuspended {
			if _, err := a.transition(st, EventNetChanged, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, detail); err != nil {
				return
			}
			if _, err := a.transition(st, EventNetSwitchReady, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, detail); err != nil {
				return
			}
		} else {
			return
		}
	}
	st.consecutiveStartFailures = threshold
	_, _ = a.transition(st, EventCoreStartFailed, GuardContext{ConsecutiveFailures: threshold}, reason, detail)
	a.resolvePendingConnect(st, fmt.Errorf("%s", detail))
}

func (a *Actor) persistActiveTagForGen(gen uint64, expectedState State, entryID, tag string) (bool, error) {
	if a.cfg.store == nil || entryID == "" || tag == "" {
		return false, nil
	}
	attempts := a.tagPersistRetryLimit()
	var lastErr error
	for i := 0; i < attempts; i++ {
		if a.ctx.Err() != nil {
			return false, ErrActorClosed
		}
		type writeRes struct {
			stale bool
			err   error
		}
		res, callErr := callActor(a, a.ctx, func(st *actorState) writeRes {
			if st.generation != gen || (expectedState != "" && st.state != expectedState) {
				return writeRes{stale: true}
			}
			return writeRes{err: updateServerActiveTag(a.ctx, a.cfg.store, entryID, tag)}
		})
		if callErr != nil {
			return false, callErr
		}
		if res.stale {
			return true, nil
		}
		if res.err == nil {
			return false, nil
		}
		lastErr = res.err
		if i+1 < attempts {
			select {
			case <-a.ctx.Done():
				return false, ErrActorClosed
			case <-time.After(10 * time.Millisecond):
			}
		}
	}
	return false, lastErr
}

func (a *Actor) persistStartedSelectionForGen(gen uint64, expectedState State, startedEntryID string) (bool, error) {
	if a.cfg.store == nil {
		return false, nil
	}
	attempts := a.tagPersistRetryLimit()
	var lastErr error
	for i := 0; i < attempts; i++ {
		if a.ctx.Err() != nil {
			return false, ErrActorClosed
		}
		type writeRes struct {
			stale bool
			err   error
		}
		res, callErr := callActor(a, a.ctx, func(st *actorState) writeRes {
			if st.generation != gen || (expectedState != "" && st.state != expectedState) {
				return writeRes{stale: true}
			}
			return writeRes{err: a.persistStartedSelection(st, startedEntryID)}
		})
		if callErr != nil {
			return false, callErr
		}
		if res.stale {
			return true, nil
		}
		if res.err == nil {
			return false, nil
		}
		lastErr = res.err
		if i+1 < attempts {
			select {
			case <-a.ctx.Done():
				return false, ErrActorClosed
			case <-time.After(10 * time.Millisecond):
			}
		}
	}
	return false, lastErr
}

func (a *Actor) failNetChangedToFault(st *actorState, gen uint64, err error, _ bool) {
	if st.generation != gen || st.state != StateSwitching {
		return
	}
	detail := "net changed failed"
	if err != nil {
		detail = err.Error()
	}
	a.failToFaultFromActive(st, ClassifyCoreError(detail), detail)
}

type candidateProbeResult struct {
	chosen      store.StoredServer
	chosenDelay int32
	cancelled   bool
}

func (a *Actor) probeAndSelectBestCandidate(
	opCtx context.Context,
	candidates []store.StoredServer,
	requestedTag string,
	probeOpID string,
	emitProgress bool,
	extraBlocked func() bool,
	onBatchDone func(completed uint32),
) candidateProbeResult {
	type candidateProbe struct {
		srv      store.StoredServer
		probeCfg *patcher.ProbeConfig
	}
	var probes []candidateProbe
	for _, srv := range candidates {
		if err := a.materializeServer(opCtx, &srv); err != nil {
			continue
		}
		pc, err := patcher.BuildProbeConfig(srv.RawJSON, pickProbeTargetTag(srv, requestedTag))
		if err != nil {
			continue
		}
		probes = append(probes, candidateProbe{srv: srv, probeCfg: pc})
	}

	bestFavIdx := -1
	bestFavDelay := int64(1<<62 - 1)
	bestAnyIdx := -1
	bestAnyDelay := int64(1<<62 - 1)
	completed := uint32(0)
	total := uint32(len(probes))
	emitProbeCancelled := func() {
		if !emitProgress {
			return
		}
		a.emitEvent(&enginev1.EngineEvent{
			Payload: &enginev1.EngineEvent_PingProgress{
				PingProgress: &enginev1.PingProgressEvent{
					OperationId: probeOpID,
					Completed:   completed,
					Total:       total,
					Finished:    true,
					Cancelled:   true,
				},
			},
		})
	}

	for start := 0; start < len(probes); start += libxray.MaxPingBatchConfigs {
		end := min(start+libxray.MaxPingBatchConfigs, len(probes))
		batchCfgs := make([]string, 0, end-start)
		for i := start; i < end; i++ {
			batchCfgs = append(batchCfgs, string(probes[i].probeCfg.JSON))
		}

		blocked, results, err := a.pingBatchSerialized(opCtx, libxray.PingBatchRequest{
			Configs: batchCfgs,
			URL:     a.cfg.pingURL,
			Timeout: 4 * time.Second,
		}, extraBlocked)
		if blocked || opCtx.Err() != nil || (extraBlocked != nil && extraBlocked()) || (err != nil && errors.Is(err, libxray.ErrXrayRunning)) {
			emitProbeCancelled()
			return candidateProbeResult{cancelled: true}
		}
		if err != nil {
			log.Printf("orchestrator: connect probe batch (%d..%d) failed: %v", start, end, err)
		}

		for offset := 0; offset < end-start; offset++ {
			idx := start + offset
			completed++
			var delay int64 = -1
			var success bool
			if err == nil && offset < len(results) {
				r := results[offset]
				if r.Success && r.Code != 10000 && r.Code != 11000 && r.DelayMs >= 0 {
					success = true
					delay = r.DelayMs
					if delay < bestAnyDelay {
						bestAnyDelay = delay
						bestAnyIdx = idx
					}
					if probes[idx].srv.IsFavorite && delay < bestFavDelay {
						bestFavDelay = delay
						bestFavIdx = idx
					}
				} else if r.Error != "" {
					log.Printf("orchestrator: connect probe %s failed: %s", probes[idx].srv.EntryID, r.Error)
				}
			}
			srv := probes[idx].srv
			_ = updateServerLatency(a.ctx, a.cfg.store, srv.EntryID, int32(delay), a.cfg.now().Unix())
			if emitProgress {
				a.emitEvent(&enginev1.EngineEvent{
					Payload: &enginev1.EngineEvent_PingProgress{
						PingProgress: &enginev1.PingProgressEvent{
							OperationId: probeOpID,
							EntryId:     srv.EntryID,
							LatencyMs:   int32(delay),
							Success:     success,
							Completed:   completed,
							Total:       total,
							Finished:    completed == total,
						},
					},
				})
			}
		}
		if onBatchDone != nil {
			onBatchDone(completed)
		}
	}

	var chosen store.StoredServer
	var chosenDelay int32 = -1
	switch {
	case bestFavIdx >= 0:
		chosen = probes[bestFavIdx].srv
		chosenDelay = int32(bestFavDelay)
	case bestAnyIdx >= 0:
		chosen = probes[bestAnyIdx].srv
		chosenDelay = int32(bestAnyDelay)
	default:
		chosen = candidates[0]
	}
	return candidateProbeResult{chosen: chosen, chosenDelay: chosenDelay}
}

func (a *Actor) selectAndStartForNetChanged(ctx context.Context, res netSwapAction) error {
	opCtx := res.opCtx
	if opCtx == nil {
		opCtx = a.ctx
	}
	type initSnap struct {
		valid bool
		subID string
		netFP string
	}
	snap, callErr := callActor(a, a.ctx, func(st *actorState) initSnap {
		if st.generation != res.gen || st.state != StateSwitching {
			return initSnap{}
		}
		return initSnap{
			valid: true,
			subID: st.activeSubID,
			netFP: st.network.FingerprintID,
		}
	})
	if callErr != nil {
		return callErr
	}
	if !snap.valid || opCtx.Err() != nil {
		return nil
	}

	candidates, loadErr := a.loadCandidateServers(snap.subID, res.connectEntryID)
	var chosen store.StoredServer
	var chosenDelay int32 = -1
	var prepTag string
	var patchRes *patcher.PatchResult
	var startErr error
	var launchID uint64
	var exitCh <-chan CoreExitInfo
	var phase string
	var zapretOwnerID uint64

	if loadErr == nil && len(candidates) == 0 {
		loadErr = ErrNoServersAvailable
	}
	if loadErr == nil {
		sortCandidateServers(candidates)
		lastGoodID, lastGoodLat, hasLastGood := findLastGoodForFingerprint(opCtx, a.cfg.store, res.connectEntryID, snap.netFP)
		if hasLastGood {
			if targetSrv := findServerByID(candidates, lastGoodID); targetSrv != nil {
				chosen = *targetSrv
				chosenDelay = lastGoodLat
			} else {
				hasLastGood = false
			}
		}
		if !hasLastGood {
			probeRes := a.probeAndSelectBestCandidate(
				opCtx,
				candidates,
				res.connectTargetTag,
				fmt.Sprintf("net-probe-%d", res.gen),
				false,
				func() bool { return a.latestGen.Load() != res.gen },
				nil,
			)
			if probeRes.cancelled || opCtx.Err() != nil {
				return nil
			}
			chosen = probeRes.chosen
			chosenDelay = probeRes.chosenDelay
		}

		prepTag = pickServerTargetTag(chosen, res.connectTargetTag)
		if bal := resolveBalancerTagForServer(chosen, nil, prepTag); bal != "" {
			prepTag = bal
		}
		var pErr error
		patchRes, pErr = a.preparePatchedConfig(chosen, res.settings, res.mode, prepTag, a.cfg.zapretDir, a.cfg.prewarm)
		if pErr != nil {
			startErr = pErr
		} else {
			startCfg := CoreStartConfig{
				ConfigJSON:               string(patchRes.ConfigJSON),
				TrimmedTestJSON:          string(patchRes.TrimmedTestJSON),
				RequireSystemDNSFallback: patchRes.RequireSystemDNSFallback,
				ProbePort:                patchRes.Ports.ProbePort,
			}
			var stale bool
			var opErr error
			stale, launchID, exitCh, phase, opErr = a.stopTestAndStartForGen(opCtx, res.gen, string(patchRes.TrimmedTestJSON), startCfg)
			if stale {
				return nil
			}
			if opErr != nil {
				startErr = opErr
			} else if res.mode == enginev1.ConnectionMode_CONNECTION_MODE_HYBRID && a.cfg.zapret != nil {
				staleZ, zOwner, zErr := a.startZapretForGen(opCtx, res.gen, res.mode, patchRes)
				if staleZ {
					_, _ = a.stopRunnerIfLaunchID(context.Background(), launchID)
					return nil
				}
				if zErr != nil {
					_, _ = a.stopRunnerIfLaunchID(context.Background(), launchID)
					startErr = zErr
				} else {
					zapretOwnerID = zOwner
				}
			}
		}
	} else {
		startErr = loadErr
	}

	cleanupLaunch := func() {
		_, _ = a.stopRunnerIfLaunchID(context.Background(), launchID)
		if zapretOwnerID != 0 {
			_ = a.stopZapretIfOwner(context.Background(), zapretOwnerID)
		}
	}

	if opCtx.Err() != nil {
		cleanupLaunch()
		return nil
	}

	var needTagRetry bool
	var needSelectionRetry bool
	finErr, finCallErr := callActor(a, a.ctx, func(st *actorState) error {
		if st.generation != res.gen || st.state != StateSwitching {
			if st.state == StateIdle || st.state == StateOffline || st.state == StateSuspended || st.state == StateStopping || st.state == StateAttention || st.state == StateFault {
				cleanupLaunch()
			}
			return nil
		}
		if phase == "stop" && startErr != nil {
			a.failNetChangedToFault(st, res.gen, startErr, false)
			return startErr
		}
		st.connectNeedsCandidateSelection = false
		st.connectEntryID = ""
		st.connectTargetTag = ""
		if chosen.EntryID != "" {
			if st.attemptedEntries == nil {
				st.attemptedEntries = make(map[string]bool)
			}
			st.attemptedEntries[chosen.EntryID] = true
			if st.selectServerSeq == res.selectSeq {
				st.activeEntryID = chosen.EntryID
				st.activeLatencyMs = chosenDelay
			}
		}
		if startErr != nil {
			st.coreExited = nil
			st.activePatch = nil
			st.coreOwnerEntryID = ""
			return a.finishNetChanged(st, res.gen, startErr, false)
		}
		st.activePatch = patchRes
		st.coreExited = exitCh
		st.coreOwnerEntryID = chosen.EntryID
		st.activeTag = prepTag
		st.activeBalancerTag = ""
		if bal := resolveBalancerTagForServer(chosen, patchRes, prepTag); bal != "" {
			st.activeBalancerTag = bal
		} else if len(chosen.BalancerTags) > 0 {
			st.activeBalancerTag = chosen.BalancerTags[0]
		}
		st.overrideActive = false
		st.userPinnedOverride = false
		st.pinnedNodeTag = ""
		st.pinnedBalancerTag = ""
		st.overrideInFlight = false
		st.clearOverrideRPCDone = false
		if chosen.EntryID != "" && prepTag != "" {
			if dbErr := updateServerActiveTag(a.ctx, a.cfg.store, chosen.EntryID, prepTag); dbErr != nil {
				needTagRetry = true
				needSelectionRetry = true
				return nil
			}
		}
		if dbErr := a.persistStartedSelection(st, chosen.EntryID); dbErr != nil {
			needSelectionRetry = true
			return nil
		}
		return a.finishNetChanged(st, res.gen, nil, true)
	})
	if finCallErr != nil {
		return finCallErr
	}
	if needTagRetry || needSelectionRetry {
		var dbErr error
		var stale bool
		if needTagRetry {
			stale, dbErr = a.persistActiveTagForGen(res.gen, StateSwitching, chosen.EntryID, prepTag)
			if stale {
				return nil
			}
		}
		if dbErr == nil && needSelectionRetry {
			stale, dbErr = a.persistStartedSelectionForGen(res.gen, StateSwitching, chosen.EntryID)
			if stale {
				return nil
			}
		}
		finErr, finCallErr = callActor(a, a.ctx, func(st *actorState) error {
			if st.generation != res.gen || st.state != StateSwitching {
				return nil
			}
			if dbErr != nil {
				a.failNetChangedToFault(st, res.gen, dbErr, true)
				return dbErr
			}
			return a.finishNetChanged(st, res.gen, nil, true)
		})
		if finCallErr != nil {
			return finCallErr
		}
	}
	if finErr != nil {
		return finErr
	}
	return ctx.Err()
}

func (a *Actor) completeNetChangedAction(ctx context.Context, res netSwapAction) error {
	if res.needZapretStart {
		opCtx := res.opCtx
		if opCtx == nil {
			opCtx = a.ctx
		}
		stale, ownerID, zErr := a.startZapretForGen(opCtx, res.gen, enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil)
		if stale || opCtx.Err() != nil {
			return nil
		}
		finErr, finCallErr := callActor(a, a.ctx, func(st *actorState) error {
			if st.generation != res.gen || st.state != StateSwitching {
				if ownerID != 0 && !IsActiveState(st.state) {
					_ = a.stopZapretIfOwner(context.Background(), ownerID)
				}
				return nil
			}
			if zErr == nil {
				st.zapretStartPending = false
			}
			return a.finishNetChanged(st, res.gen, zErr, false)
		})
		if finCallErr != nil {
			return finCallErr
		}
		if finErr != nil {
			return finErr
		}
		return ctx.Err()
	}

	if res.needSelectAndStart {
		return a.selectAndStartForNetChanged(ctx, res)
	}

	if !res.needClearOverride && (res.needTagPersistRetry || res.needPersistSelection) {
		var dbErr error
		var stale bool
		if res.needTagPersistRetry {
			stale, dbErr = a.persistActiveTagForGen(res.gen, StateSwitching, res.entryID, res.targetTag)
			if stale {
				return nil
			}
		}
		if dbErr == nil && res.needPersistSelection {
			stale, dbErr = a.persistStartedSelectionForGen(res.gen, StateSwitching, res.entryID)
			if stale {
				return nil
			}
		}
		finErr, finCallErr := callActor(a, a.ctx, func(st *actorState) error {
			if st.generation != res.gen || st.state != StateSwitching {
				return nil
			}
			if dbErr != nil {
				a.failNetChangedToFault(st, res.gen, dbErr, res.needWatchdogReset)
				return dbErr
			}
			return a.finishNetChanged(st, res.gen, nil, res.needWatchdogReset)
		})
		if finCallErr != nil {
			return finCallErr
		}
		if finErr != nil {
			return finErr
		}
		return ctx.Err()
	}

	var clearErr error
	var stale bool
	if a.cfg.routing != nil && res.apiPort > 0 && res.balancerTag != "" {
		a.routingMu.Lock()
		stillValid, checkErr := callActor(a, a.ctx, func(st *actorState) bool {
			return st.generation == res.gen && st.state == StateSwitching
		})
		if checkErr != nil {
			a.routingMu.Unlock()
			return checkErr
		}
		if !stillValid {
			a.routingMu.Unlock()
			return nil
		}
		clearCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
		clearErr = a.cfg.routing.OverrideBalancerTarget(clearCtx, res.apiPort, res.balancerTag, "")
		cancel()
		a.routingMu.Unlock()
	} else {
		clearErr = fmt.Errorf("routing client unavailable to clear balancer override")
	}

	if clearErr == nil {
		var dbErr error
		stale, dbErr = a.persistActiveTagForGen(res.gen, StateSwitching, res.entryID, res.targetTag)
		if stale {
			return nil
		}
		finErr, finCallErr := callActor(a, a.ctx, func(st *actorState) error {
			if st.generation != res.gen || st.state != StateSwitching {
				return nil
			}
			if dbErr != nil {
				a.failNetChangedToFault(st, res.gen, dbErr, res.needWatchdogReset)
				return dbErr
			}
			st.overrideActive = false
			st.userPinnedOverride = false
			st.pinnedNodeTag = ""
			st.pinnedBalancerTag = ""
			st.overrideInFlight = false
			st.clearOverrideRPCDone = false
			if st.activeBalancerTag != "" {
				st.activeTag = st.activeBalancerTag
			} else if res.balancerTag != "" {
				st.activeTag = res.balancerTag
			}
			return a.finishNetChanged(st, res.gen, nil, res.needWatchdogReset)
		})
		if finCallErr != nil {
			return finCallErr
		}
		if finErr != nil {
			return finErr
		}
		return ctx.Err()
	}

	if !res.wasOverridden && !res.cancelingPin {
		finErr, finCallErr := callActor(a, a.ctx, func(st *actorState) error {
			return a.finishNetChanged(st, res.gen, nil, false)
		})
		if finCallErr != nil {
			return finCallErr
		}
		if finErr != nil {
			return finErr
		}
		return ctx.Err()
	}

	// Override reset failed while Xray is still pinned to a node: replace the
	// running core with a fresh unpinned pool instance before switching state/DB/Watchdog.
	var prepPatch *patcher.PatchResult
	var prepErr error
	if a.cfg.subStore != nil && res.entryID != "" && a.cfg.runner != nil && res.mode != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
		srv, sErr := a.cfg.subStore.GetServer(a.ctx, res.entryID)
		if sErr != nil {
			prepErr = sErr
		} else {
			target := res.balancerTag
			if target == "" && len(srv.BalancerTags) > 0 {
				target = srv.BalancerTags[0]
			}
			prepPatch, prepErr = a.preparePatchedConfig(*srv, res.settings, res.mode, target, a.cfg.zapretDir, a.cfg.prewarm)
		}
	} else {
		prepErr = clearErr
	}

	var needDBRetry bool
	var nextTag string
	finErr, finCallErr := callActor(a, a.ctx, func(st *actorState) error {
		if st.generation != res.gen || st.state != StateSwitching {
			return nil
		}
		if prepErr == nil && prepPatch != nil {
			a.stopWatchdogSession(st)
			startCfg := CoreStartConfig{
				ConfigJSON:               string(prepPatch.ConfigJSON),
				TrimmedTestJSON:          string(prepPatch.TrimmedTestJSON),
				RequireSystemDNSFallback: prepPatch.RequireSystemDNSFallback,
				ProbePort:                prepPatch.Ports.ProbePort,
			}
			_, exitCh, phase, opErr := a.stopTestAndStartUnlocked(a.ctx, string(prepPatch.TrimmedTestJSON), startCfg)
			if opErr != nil {
				st.activePatch = nil
				st.coreExited = nil
				st.coreOwnerEntryID = ""
				if phase == "stop" {
					a.failNetChangedToFault(st, res.gen, opErr, false)
					return opErr
				}
				return a.finishNetChanged(st, res.gen, opErr, false)
			}
			if res.mode == enginev1.ConnectionMode_CONNECTION_MODE_HYBRID && a.cfg.zapret != nil {
				if _, zErr := a.startZapretOwned(a.ctx, res.mode, prepPatch); zErr != nil {
					if stopErr := a.stopRunnerChecked(context.Background()); stopErr != nil {
						st.activePatch = nil
						st.coreExited = nil
						st.coreOwnerEntryID = ""
						a.failNetChangedToFault(st, res.gen, stopErr, false)
						return stopErr
					}
					st.activePatch = nil
					st.coreExited = nil
					st.coreOwnerEntryID = ""
					return a.finishNetChanged(st, res.gen, zErr, false)
				}
			}
			st.activePatch = prepPatch
			st.coreExited = exitCh
			st.coreOwnerEntryID = res.entryID
			nextTag = st.activeTag
			if st.activeBalancerTag != "" {
				nextTag = st.activeBalancerTag
			} else if res.balancerTag != "" {
				nextTag = res.balancerTag
			}
			if res.entryID != "" && nextTag != "" {
				if dbErr := updateServerActiveTag(a.ctx, a.cfg.store, res.entryID, nextTag); dbErr != nil {
					needDBRetry = true
					return nil
				}
			}
			st.overrideActive = false
			st.userPinnedOverride = false
			st.pinnedNodeTag = ""
			st.pinnedBalancerTag = ""
			st.overrideInFlight = false
			st.clearOverrideRPCDone = false
			st.activeTag = nextTag
			return a.finishNetChanged(st, res.gen, nil, true)
		}
		a.stopWatchdogSession(st)
		_ = a.stopRunnerChecked(context.Background())
		st.activePatch = nil
		st.coreExited = nil
		st.coreOwnerEntryID = ""
		return a.finishNetChanged(st, res.gen, prepErr, false)
	})
	if finCallErr != nil {
		return finCallErr
	}
	if needDBRetry {
		var dbErr error
		stale, dbErr = a.persistActiveTagForGen(res.gen, StateSwitching, res.entryID, nextTag)
		if stale {
			return nil
		}
		finErr, finCallErr = callActor(a, a.ctx, func(st *actorState) error {
			if st.generation != res.gen || st.state != StateSwitching {
				return nil
			}
			if dbErr != nil {
				a.failNetChangedToFault(st, res.gen, dbErr, true)
				return dbErr
			}
			st.overrideActive = false
			st.userPinnedOverride = false
			st.pinnedNodeTag = ""
			st.pinnedBalancerTag = ""
			st.overrideInFlight = false
			st.clearOverrideRPCDone = false
			st.activeTag = nextTag
			return a.finishNetChanged(st, res.gen, nil, true)
		})
		if finCallErr != nil {
			return finCallErr
		}
	}
	if finErr != nil {
		return finErr
	}
	return ctx.Err()
}

func (a *Actor) finishNetChanged(st *actorState, gen uint64, startErr error, needWatchdogReset bool) error {
	if st.generation != gen || st.state != StateSwitching {
		return nil
	}
	var wdErr error
	if a.cfg.watchdog != nil {
		if needWatchdogReset && st.watchdogActive {
			a.stopWatchdogSession(st)
		}
		if !st.watchdogActive && st.mode != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET && st.activePatch != nil && a.cfg.runner != nil && a.cfg.runner.IsRunning() {
			if wErr := a.startWatchdogSession(st, WatchdogStartParams{
				EntryID:     a.sessionEntryID(st),
				OutboundTag: st.activeTag,
				PoolTags:    a.poolTagsForState(st, st.activeTag),
				Ports:       st.activePatch.Ports,
				ProbeAuth:   st.activePatch.ProbeAuth,
				Profile:     st.settings.GetWatchdogProfile(),
			}); wErr != nil {
				log.Printf("orchestrator: watchdog start failed after NetChanged: %v", wErr)
				wdErr = wErr
			}
		}
		if wdErr == nil {
			st.watchdogEpochInvalidated = false
			a.notifyWatchdogNetChanged(st)
		}
	} else {
		st.watchdogEpochInvalidated = false
	}
	st.timing.TSwitchDone = a.cfg.now()
	if _, err := a.transition(st, EventNetSwitchReady, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "verifying tunnel after network change"); err != nil {
		return err
	}
	st.fromNetSwap = true
	if startErr != nil {
		st.phase2AttemptID++
		st.lastCoreCrashReason = ClassifyCoreError(startErr.Error())
		st.lastCoreCrashDetail = startErr.Error()
		a.handlePhase2Result(st, gen, st.phase2AttemptID, Phase2Outcome{
			Passed:     false,
			ReasonCode: st.lastCoreCrashReason,
			Detail:     st.lastCoreCrashDetail,
		})
		return nil
	}
	if wdErr != nil {
		st.phase2AttemptID++
		a.handlePhase2Result(st, gen, st.phase2AttemptID, Phase2Outcome{
			Passed:     false,
			ReasonCode: enginev1.ReasonCode_REASON_CODE_CORE_CRASH,
			Detail:     "watchdog start failed: " + wdErr.Error(),
		})
		return nil
	}
	if startErr == nil && wdErr == nil && (st.mode == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET || st.mode == enginev1.ConnectionMode_CONNECTION_MODE_HYBRID) {
		a.resumeZapretWatchdog()
	}
	a.beginPhase2(st, gen, false, true)
	return nil
}

// ReportAttention moves the FSM into Attention (TR-20) and stops any active core.
func (a *Actor) ReportAttention(ctx context.Context, reason enginev1.ReasonCode, detail string) error {
	err, callErr := callActor(a, ctx, func(st *actorState) error {
		if _, err := a.transition(st, EventAttentionRequired, GuardContext{AttentionReason: reason}, reason, detail); err != nil {
			return err
		}
		// Resolve pending Connect immediately after transitioning so an in-flight
		// Start holding runnerMu cannot stall the instant Connect reply.
		a.resolvePendingConnect(st, nil)
		a.stopActiveCoreAndZapret(st)
		return nil
	})
	if callErr != nil {
		return callErr
	}
	return err
}

func validateRuleValue(field, raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fmt.Errorf("%w: %s must not be empty", ErrInvalidArgument, field)
	}
	if strings.HasPrefix(trimmed, "-") {
		return fmt.Errorf("%w: %s must not start with '-' (raw CLI flags forbidden)", ErrInvalidArgument, field)
	}
	if strings.Contains(trimmed, "..") {
		return fmt.Errorf("%w: %s must not contain path traversal '..'", ErrInvalidArgument, field)
	}
	if strings.ContainsAny(trimmed, "\r\n\x00") {
		return fmt.Errorf("%w: %s must not contain control characters", ErrInvalidArgument, field)
	}
	return nil
}

func validateSettings(s *enginev1.Settings) error {
	if s == nil {
		return fmt.Errorf("%w: settings payload is required", ErrInvalidArgument)
	}
	if mtu := s.GetMtu(); mtu != 0 && (mtu < 576 || mtu > 9000) {
		return fmt.Errorf("%w: settings.mtu %d out of range [576, 9000]", ErrInvalidArgument, mtu)
	}
	if dns := strings.TrimSpace(s.GetBootstrapDns()); dns != "" {
		if strings.ContainsAny(dns, "\r\n\x00") || strings.HasPrefix(dns, "-") || strings.Contains(dns, "--") {
			return fmt.Errorf("%w: settings.bootstrap_dns rejected", ErrInvalidArgument)
		}
		if _, err := netip.ParseAddr(dns); err != nil {
			u, uErr := url.Parse(dns)
			if uErr != nil || (u.Scheme != "https" && u.Scheme != "tls") || u.Host == "" {
				return fmt.Errorf("%w: settings.bootstrap_dns %q must be an IP or https/tls URL", ErrInvalidArgument, dns)
			}
		}
	}
	rules := s.GetRules()
	if rules == nil {
		return nil
	}
	for i, app := range rules.GetAppRules() {
		if err := validateRuleValue(fmt.Sprintf("settings.rules.app_rules[%d]", i), app); err != nil {
			return err
		}
	}
	for i, dr := range rules.GetDomainRules() {
		if dr == nil {
			return fmt.Errorf("%w: settings.rules.domain_rules[%d] must not be nil", ErrInvalidArgument, i)
		}
		if err := validateRuleValue(fmt.Sprintf("settings.rules.domain_rules[%d].pattern", i), dr.GetPattern()); err != nil {
			return err
		}
	}
	return nil
}

// SetSettings updates settings in SQLite and triggers Applying -> Verifying -> Rollback (15s)
// when rules, mode, or MTU change while connected.
func (a *Actor) SetSettings(ctx context.Context, next *enginev1.Settings) (*enginev1.Settings, bool, error) {
	type settingsRes struct {
		saved      *enginev1.Settings
		hotApplied bool
		err        error
	}
	res, err := callActor(a, ctx, func(st *actorState) settingsRes {
		if vErr := validateSettings(next); vErr != nil {
			return settingsRes{err: vErr}
		}
		normalized := cloneSettings(next)
		liveChanged := settingsRequireLiveApply(st.settings, normalized)
		prev := cloneSettings(st.settings)
		prevMode := st.mode
		prevEntry := a.sessionEntryID(st)
		prevTag := st.activeTag

		st.settings = normalized
		if err := saveSessionState(a.ctx, a.cfg.store, &persistedSession{
			ActiveSubscriptionID: st.activeSubID,
			ActiveEntryID:        st.activeEntryID,
			ActiveMode:           st.mode,
			Settings:             st.settings,
		}, a.cfg.now()); err != nil {
			st.settings = prev
			return settingsRes{err: err}
		}

		if !liveChanged || (st.state != StateConnectedVerified && st.state != StateConnectedUnverified && st.state != StateDegraded) {
			if !liveChanged && prev.GetWatchdogProfile() != normalized.GetWatchdogProfile() && st.state == StateConnectedVerified {
				a.armDriftTimer(st)
				a.syncWatchdogTelemetry(st)
			}
			return settingsRes{saved: cloneSettings(st.settings), hotApplied: false}
		}

		st.prevWorkingSettings = prev
		st.prevWorkingMode = prevMode
		st.prevWorkingEntryID = prevEntry
		st.prevWorkingTag = prevTag
		st.prevWorkingOverrideActive = st.overrideActive
		st.prevWorkingUserPinned = st.userPinnedOverride
		st.prevWorkingPinnedBalancer = st.pinnedBalancerTag
		st.prevWorkingPinnedNode = st.pinnedNodeTag
		if st.clearOverrideRPCDone && prevMode != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
			poolTag := st.activeBalancerTag
			if poolTag == "" {
				poolTag = st.pinnedBalancerTag
			}
			if poolTag == "" && prevEntry != "" && a.cfg.subStore != nil {
				if prevSrv, sErr := a.cfg.subStore.GetServer(a.ctx, prevEntry); sErr == nil {
					poolTag = resolveBalancerTagForServer(*prevSrv, st.activePatch, prevTag)
				}
			}
			if poolTag != "" {
				st.prevWorkingTag = poolTag
			}
			st.prevWorkingOverrideActive = false
			st.prevWorkingUserPinned = false
			st.prevWorkingPinnedBalancer = ""
			st.prevWorkingPinnedNode = ""
		}
		st.fromApplying = true

		if _, err := a.transition(st, EventApplySettings, GuardContext{LiveConfigChanged: true}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "applying live settings change"); err != nil {
			return settingsRes{saved: cloneSettings(st.settings), err: err}
		}

		gen := a.bumpGeneration(st)
		clearStandbyPool(st)
		st.pendingAutoSwitch = nil
		st.consecutiveStartFailures = 0
		st.fromNetSwap = false
		stopTimer(&st.phase2Timer, &st.phase2C)
		stopTimer(&st.failoverTimer, &st.failoverC)
		cancelFn(&st.phase2Cancel)
		prevPatch := st.activePatch

		var srv *store.StoredServer
		if a.cfg.subStore != nil && prevEntry != "" {
			srv, _ = a.cfg.subStore.GetServer(a.ctx, prevEntry)
		}

		targetMode := st.mode
		if prev.GetDefaultMode() != normalized.GetDefaultMode() || targetMode == enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED {
			targetMode = normalized.GetDefaultMode()
		}

		if srv != nil &&
			settingsCanHotApplyViaAddRule(prev, normalized) &&
			prevPatch != nil &&
			prevPatch.Ports.APIPort > 0 &&
			a.cfg.runner != nil &&
			a.cfg.runner.IsRunning() &&
			a.cfg.routing != nil &&
			targetMode != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
			resetTimer(&st.rollbackTimer, &st.rollbackC, a.cfg.timers.ApplyingRollbackTimeout)
			a.launchApplyRulesWorker(st, gen, *srv, prevPatch, normalized, targetMode, st.activeTag)
			return settingsRes{saved: cloneSettings(st.settings), hotApplied: true}
		}

		st.coreExited = nil
		st.activePatch = nil
		st.coreOwnerEntryID = ""
		a.consumeClearedOverrideOnProcessReplace(st, srv)
		a.stopWatchdogSession(st)
		resetTimer(&st.rollbackTimer, &st.rollbackC, a.cfg.timers.ApplyingRollbackTimeout)
		if stopErr := a.stopRunnerChecked(context.Background()); stopErr != nil {
			a.handleApplyTimeout(st)
			return settingsRes{saved: cloneSettings(st.settings), hotApplied: false}
		}

		if targetMode == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
			st.lastAutoSwitch = nil
			st.mode = enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET
			st.activeEntryID = ""
			st.activeTag = ""
			st.coreOwnerEntryID = ""
			st.overrideActive = false
			st.userPinnedOverride = false
			st.pinnedBalancerTag = ""
			st.pinnedNodeTag = ""
			st.activeBalancerTag = ""
			st.zapretStartPending = true
			a.launchZapretApplyWorker(st, gen)
			return settingsRes{saved: cloneSettings(st.settings), hotApplied: true}
		}

		if prevMode != enginev1.ConnectionMode_CONNECTION_MODE_VPN && targetMode == enginev1.ConnectionMode_CONNECTION_MODE_VPN {
			if zErr := a.stopZapretAll(context.Background()); zErr != nil {
				a.handleApplyTimeout(st)
				return settingsRes{saved: cloneSettings(st.settings), hotApplied: false}
			}
		}
		st.zapretStartPending = false
		st.mode = targetMode

		var loadErr error
		if srv == nil {
			var candidates []store.StoredServer
			candidates, loadErr = a.loadCandidateServers(st.activeSubID, "")
			if loadErr == nil && len(candidates) > 0 {
				a.refreshFingerprintIfEmpty(st)
				chosen := candidates[0]
				if lgID, _, ok := findLastGoodForFingerprint(a.ctx, a.cfg.store, "", st.network.FingerprintID); ok {
					if lgSrv := findServerByID(candidates, lgID); lgSrv != nil {
						chosen = *lgSrv
					}
				}
				srv = &chosen
				st.activeEntryID = chosen.EntryID
				st.activeTag = pickServerTargetTag(chosen, "")
			}
		}

		if srv != nil {
			st.coreOwnerEntryID = srv.EntryID
			a.launchStartWorker(st, gen, *srv, targetMode, st.activeTag, true)
		} else if prevMode != targetMode || loadErr != nil || a.cfg.subStore != nil {
			a.handleApplyTimeout(st)
			return settingsRes{saved: cloneSettings(st.settings), hotApplied: false}
		} else {
			// No active Xray server (no subStore configured): submit immediately and verify.
			_, _ = a.transition(st, EventApplySubmitted, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "settings applied")
			a.beginPhase2(st, gen, true, false)
		}

		return settingsRes{saved: cloneSettings(st.settings), hotApplied: true}
	})
	if err != nil {
		return nil, false, err
	}
	return res.saved, res.hotApplied, res.err
}

func settingsRequireLiveApply(oldS, newS *enginev1.Settings) bool {
	if oldS == nil || newS == nil {
		return true
	}
	if oldS.GetDefaultMode() != newS.GetDefaultMode() ||
		systemProxyEnabled(oldS) != systemProxyEnabled(newS) ||
		oldS.GetMtu() != newS.GetMtu() ||
		oldS.GetIpv6Policy() != newS.GetIpv6Policy() ||
		oldS.GetBootstrapDns() != newS.GetBootstrapDns() {
		return true
	}
	return !proto.Equal(oldS.GetRules(), newS.GetRules())
}
