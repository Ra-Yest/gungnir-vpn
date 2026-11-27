package orchestrator

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"sort"
	"strings"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/netwatch"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
	"google.golang.org/protobuf/proto"
)

func (a *Actor) handleConnect(st *actorState, req *enginev1.ConnectRequest, reply chan<- connectOutcome) {
	if st.state == StateAttention || st.state == StateFault {
		reply <- connectOutcome{
			status: a.buildStatus(st),
			err:    fmt.Errorf("%w: must call ResetError before Connect from %s", ErrForbiddenTransition, st.state),
		}
		return
	}
	if st.state != StateIdle {
		reply <- connectOutcome{
			status: a.buildStatus(st),
			err:    fmt.Errorf("%w: cannot Connect from %s", ErrInvalidTransition, st.state),
		}
		return
	}

	mode := normalizeEnum(req.GetMode(), enginev1.ConnectionMode_name, enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED)
	if mode == enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED {
		mode = normalizeEnum(st.settings.GetDefaultMode(), enginev1.ConnectionMode_name, enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED)
	}
	if mode == enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED {
		mode = enginev1.ConnectionMode_CONNECTION_MODE_VPN
	}
	st.mode = mode
	st.fromNetSwap = false
	st.lastCoreCrashReason = enginev1.ReasonCode_REASON_CODE_UNSPECIFIED
	st.lastCoreCrashDetail = ""
	st.overrideActive = false
	st.pinnedBalancerTag = ""
	st.pinnedNodeTag = ""
	st.activeBalancerTag = ""
	if st.backoff != nil {
		st.backoff.Reset()
	}
	if st.flapGuard != nil {
		st.flapGuard.Reset()
	}
	st.timing = SessionTiming{TUIFirstFrame: st.timing.TUIFirstFrame}
	st.generation++
	gen := st.generation

	subID := st.activeSubID
	if subID == "" && a.cfg.store != nil {
		if defID, err := findDefaultSubscriptionID(a.ctx, a.cfg.store); err == nil {
			subID = defID
			st.activeSubID = defID
		}
	}

	if a.cfg.subStore != nil && subID != "" {
		if sub, err := a.cfg.subStore.GetSubscription(a.ctx, subID); err == nil {
			if attnReason, isAttn := subscriptionAttentionReason(sub); isAttn {
				_, _ = a.transition(st, EventAttentionRequired, GuardContext{AttentionReason: attnReason}, attnReason, "subscription requires attention")
				reply <- connectOutcome{status: a.buildStatus(st)}
				return
			}
		}
	}

	if mode == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
		a.startZapretOnly(st, gen, reply)
		return
	}

	candidates, err := a.loadCandidateServers(subID, req.GetEntryId())
	if err != nil {
		reply <- connectOutcome{status: a.buildStatus(st), err: err}
		return
	}
	if len(candidates) == 0 {
		if a.hasOnlyStubServers(subID) {
			_, _ = a.transition(st, EventAttentionRequired, GuardContext{AttentionReason: enginev1.ReasonCode_REASON_CODE_SUB_STUB}, enginev1.ReasonCode_REASON_CODE_SUB_STUB, "only stub servers available")
			reply <- connectOutcome{status: a.buildStatus(st)}
			return
		}
		reply <- connectOutcome{status: a.buildStatus(st), err: ErrNoServersAvailable}
		return
	}

	a.refreshFingerprintIfEmpty(st)
	lastGoodEntryID, lastGoodLat, hasLastGood := findLastGoodForFingerprint(a.ctx, a.cfg.store, req.GetEntryId(), st.network.FingerprintID)

	if hasLastGood {
		targetSrv := findServerByID(candidates, lastGoodEntryID)
		if targetSrv == nil {
			hasLastGood = false
		} else {
			if _, tErr := a.transition(st, EventConnect, GuardContext{HasLastGood: true}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "instant connect via lastGood"); tErr != nil {
				reply <- connectOutcome{status: a.buildStatus(st), err: tErr}
				return
			}
			st.activeEntryID = targetSrv.EntryID
			st.activeTag = pickServerTargetTag(*targetSrv, req.GetTargetTag())
			st.activeLatencyMs = lastGoodLat
			st.pendingConnectResp = reply
			a.launchStartWorker(st, gen, *targetSrv, mode, st.activeTag, false)
			return
		}
	}

	// TR-02: Idle -> Probing (no_last_good).
	if _, tErr := a.transition(st, EventConnect, GuardContext{HasLastGood: false}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "probing servers via pingBatch"); tErr != nil {
		reply <- connectOutcome{status: a.buildStatus(st), err: tErr}
		return
	}
	st.probeCompleted = 0
	st.probeTotal = uint32(len(candidates))
	reply <- connectOutcome{status: a.buildStatus(st)}
	a.launchProbingWorker(st, gen, candidates, mode, req.GetTargetTag())
}

func (a *Actor) startZapretOnly(st *actorState, gen uint64, reply chan<- connectOutcome) {
	if _, err := a.transition(st, EventConnect, GuardContext{HasLastGood: true}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "starting zapret mode"); err != nil {
		reply <- connectOutcome{status: a.buildStatus(st), err: err}
		return
	}
	st.activePatch = nil
	st.activeEntryID = ""
	st.activeTag = ""
	st.watchdogActive = false
	st.timing.TCoreSpawn = a.cfg.now()
	if a.cfg.zapret != nil {
		if err := a.cfg.zapret.StartForMode(a.ctx, enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil); err != nil {
			st.consecutiveStartFailures++
			if st.consecutiveStartFailures >= a.cfg.timers.ConsecutiveStartFailuresForFault {
				_, _ = a.transition(st, EventCoreStartFailed, GuardContext{ConsecutiveFailures: st.consecutiveStartFailures}, enginev1.ReasonCode_REASON_CODE_CORE_CRASH, err.Error())
			}
			reply <- connectOutcome{status: a.buildStatus(st), err: err}
			return
		}
	}
	st.timing.TCoreReady = a.cfg.now()
	_, _ = a.transition(st, EventCoreStarted, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "zapret started")
	st.connectedSince = a.cfg.now().Unix()
	a.beginPhase2(st, gen, false, false)
	reply <- connectOutcome{status: a.buildStatus(st)}
}

func (a *Actor) launchProbingWorker(st *actorState, gen uint64, candidates []store.StoredServer, mode enginev1.ConnectionMode, requestedTag string) {
	cancelFn(&st.opCancel)
	opCtx, cancel := context.WithCancel(a.ctx)
	st.opCancel = cancel
	pingURL := a.cfg.pingURL

	go func() {
		type candidateProbe struct {
			srv      store.StoredServer
			probeCfg *patcher.ProbeConfig
		}
		var probes []candidateProbe
		for _, srv := range candidates {
			pc, err := patcher.BuildProbeConfig(srv.RawJSON, pickProbeTargetTag(srv, requestedTag))
			if err != nil {
				continue
			}
			probes = append(probes, candidateProbe{srv: srv, probeCfg: pc})
		}

		bestIdx := -1
		bestDelay := int64(1<<62 - 1)
		completed := uint32(0)
		total := uint32(len(probes))

		for start := 0; start < len(probes); start += libxray.MaxPingBatchConfigs {
			if opCtx.Err() != nil {
				return
			}
			end := min(start+libxray.MaxPingBatchConfigs, len(probes))
			batchCfgs := make([]string, 0, end-start)
			for i := start; i < end; i++ {
				batchCfgs = append(batchCfgs, string(probes[i].probeCfg.JSON))
			}

			results, err := a.cfg.adapter.PingBatch(opCtx, libxray.PingBatchRequest{
				Configs: batchCfgs,
				URL:     pingURL,
				Timeout: 4 * time.Second,
			})
			if err != nil && opCtx.Err() != nil {
				return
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
						if delay < bestDelay {
							bestDelay = delay
							bestIdx = idx
						}
					}
				}
				srv := probes[idx].srv
				_ = updateServerLatency(a.ctx, a.cfg.store, srv.EntryID, int32(delay), a.cfg.now().Unix())
				a.emitEvent(&enginev1.EngineEvent{
					Payload: &enginev1.EngineEvent_PingProgress{
						PingProgress: &enginev1.PingProgressEvent{
							OperationId: fmt.Sprintf("connect-probe-%d", gen),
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

			prog := completed
			a.post(func(cur *actorState) {
				if cur.generation == gen && cur.state == StateProbing {
					cur.probeCompleted = prog
				}
			})
		}

		var chosen store.StoredServer
		var chosenDelay int32 = -1
		if bestIdx >= 0 {
			chosen = probes[bestIdx].srv
			chosenDelay = int32(bestDelay)
		} else {
			chosen = candidates[0]
		}

		a.post(func(cur *actorState) {
			if cur.generation != gen || cur.state != StateProbing {
				return
			}
			if _, err := a.transition(cur, EventCandidateSelected, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "selected server "+chosen.EntryID); err != nil {
				return
			}
			cur.activeEntryID = chosen.EntryID
			cur.activeTag = pickServerTargetTag(chosen, requestedTag)
			cur.activeLatencyMs = chosenDelay
			a.launchStartWorker(cur, gen, chosen, mode, cur.activeTag, false)
		})
	}()
}

func (a *Actor) launchStartWorker(st *actorState, gen uint64, srv store.StoredServer, mode enginev1.ConnectionMode, targetTag string, isApply bool) {
	cancelFn(&st.opCancel)
	opCtx, cancel := context.WithCancel(a.ctx)
	st.opCancel = cancel

	settings := cloneSettings(st.settings)
	transport := st.network.Transport
	prewarm := a.cfg.prewarm
	zapretDir := a.cfg.zapretDir

	go func() {
		threshold := a.cfg.timers.ConsecutiveStartFailuresForFault
		var lastErr error
		var lastReason = enginev1.ReasonCode_REASON_CODE_CORE_CRASH

		for attempt := 0; attempt < threshold; attempt++ {
			if opCtx.Err() != nil {
				return
			}

			patchRes, err := a.preparePatchedConfigWithTransport(srv, settings, mode, targetTag, transport, zapretDir, prewarm)
			if err != nil {
				lastErr = err
				lastReason = enginev1.ReasonCode_REASON_CODE_CONFIG_INVALID
			} else {
				if err := a.cfg.adapter.TestXray(opCtx, string(patchRes.TrimmedTestJSON)); err != nil {
					lastErr = err
					lastReason = ClassifyCoreError(err.Error())
				} else {
					spawnAt := a.cfg.now()
					startCfg := CoreStartConfig{
						ConfigJSON:               string(patchRes.ConfigJSON),
						TrimmedTestJSON:          string(patchRes.TrimmedTestJSON),
						RequireSystemDNSFallback: patchRes.RequireSystemDNSFallback,
					}
					if err := a.cfg.runner.Start(opCtx, startCfg); err != nil {
						lastErr = err
						lastReason = reasonFromStartError(err)
					} else {
						if exitCh := a.cfg.runner.Exited(); exitCh != nil {
							select {
							case info := <-exitCh:
								lastErr = info.Err
								if lastErr == nil {
									lastErr = fmt.Errorf("core exited during startup (code %d): %s", info.ExitCode, info.Detail)
								}
								lastReason = info.ReasonCode
								if lastReason == enginev1.ReasonCode_REASON_CODE_UNSPECIFIED {
									lastReason = ClassifyCoreError(info.Detail)
								}
								goto nextAttempt
							default:
							}
						}
						readyAt := a.cfg.now()
						if a.cfg.zapret != nil && mode == enginev1.ConnectionMode_CONNECTION_MODE_HYBRID {
							if zErr := a.cfg.zapret.StartForMode(opCtx, mode, patchRes); zErr != nil {
								_ = a.cfg.runner.Stop(context.Background())
								lastErr = zErr
								lastReason = enginev1.ReasonCode_REASON_CODE_CORE_CRASH
								goto nextAttempt
							}
						}
						a.post(func(cur *actorState) {
							a.onCoreStarted(cur, gen, srv, mode, targetTag, patchRes, spawnAt, readyAt, isApply)
						})
						return
					}
				}
			}

		nextAttempt:
			doneCh := make(chan bool, 1)
			a.post(func(cur *actorState) {
				if cur.generation != gen {
					doneCh <- true
					return
				}
				cur.consecutiveStartFailures++
				if isApply {
					if attempt == threshold-1 || cur.consecutiveStartFailures >= threshold {
						cur.consecutiveStartFailures = 0
						a.handleApplyTimeout(cur)
						doneCh <- true
						return
					}
					doneCh <- false
					return
				}
				if cur.consecutiveStartFailures >= threshold {
					_, _ = a.transition(cur, EventCoreStartFailed, GuardContext{ConsecutiveFailures: cur.consecutiveStartFailures}, lastReason, lastErr.Error())
					a.resolvePendingConnect(cur, lastErr)
					doneCh <- true
					return
				}
				doneCh <- false
			})

			select {
			case <-opCtx.Done():
				return
			case stop := <-doneCh:
				if stop {
					return
				}
			}

			select {
			case <-opCtx.Done():
				return
			case <-time.After(10 * time.Millisecond):
			}
		}
	}()
}

func (a *Actor) onCoreStarted(
	st *actorState,
	gen uint64,
	srv store.StoredServer,
	mode enginev1.ConnectionMode,
	targetTag string,
	patchRes *patcher.PatchResult,
	spawnAt time.Time,
	readyAt time.Time,
	isApply bool,
) {
	if st.generation != gen {
		_ = a.cfg.runner.Stop(context.Background())
		return
	}

	st.timing.TCoreSpawn = spawnAt
	st.timing.TCoreReady = readyAt
	st.activePatch = patchRes
	st.activeEntryID = srv.EntryID
	st.activeTag = targetTag
	st.activeBalancerTag = ""
	if len(srv.BalancerTags) > 0 {
		st.activeBalancerTag = srv.BalancerTags[0]
	}
	st.mode = mode
	st.connectedSince = a.cfg.now().Unix()
	st.coreExited = a.cfg.runner.Exited()

	if isApply {
		if _, err := a.transition(st, EventApplySubmitted, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "settings applied, verifying connectivity"); err != nil {
			return
		}
		resetTimer(&st.rollbackTimer, &st.rollbackC, a.cfg.timers.ApplyingRollbackTimeout)
	} else {
		if _, err := a.transition(st, EventCoreStarted, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "core started; running Phase 2"); err != nil {
			return
		}
	}

	_ = markLastUsedServer(a.ctx, a.cfg.store, st.activeSubID, srv.EntryID)
	_ = saveSessionState(a.ctx, a.cfg.store, &persistedSession{
		ActiveSubscriptionID: st.activeSubID,
		ActiveEntryID:        srv.EntryID,
		ActiveMode:           st.mode,
		Settings:             st.settings,
	}, a.cfg.now())

	if a.cfg.watchdog != nil {
		if wErr := a.cfg.watchdog.OnTunnelStarted(a.ctx, WatchdogStartParams{
			EntryID:     srv.EntryID,
			OutboundTag: targetTag,
			Ports:       patchRes.Ports,
			ProbeAuth:   patchRes.ProbeAuth,
			Profile:     st.settings.GetWatchdogProfile(),
		}); wErr == nil {
			st.watchdogActive = true
		}
	}

	a.resolvePendingConnect(st, nil)
	a.beginPhase2(st, gen, isApply, false)
}

func (a *Actor) resolvePendingConnect(st *actorState, err error) {
	if st.pendingConnectResp != nil {
		st.pendingConnectResp <- connectOutcome{status: a.buildStatus(st), err: err}
		st.pendingConnectResp = nil
	}
}

func (a *Actor) beginPhase2(st *actorState, gen uint64, isAfterApply, isAfterNetSwap bool) {
	cancelFn(&st.phase2Cancel)
	resetTimer(&st.phase2Timer, &st.phase2C, a.cfg.timers.Phase2VerifyTimeout)
	st.fromNetSwap = isAfterNetSwap

	if st.mode != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET && a.cfg.runner != nil && !a.cfg.runner.IsRunning() {
		failReason := enginev1.ReasonCode_REASON_CODE_CORE_CRASH
		failDetail := "xray core is not running"
		if st.lastCoreCrashReason != enginev1.ReasonCode_REASON_CODE_UNSPECIFIED {
			failReason = st.lastCoreCrashReason
			if st.lastCoreCrashDetail != "" {
				failDetail = st.lastCoreCrashDetail
			}
		}
		a.post(func(cur *actorState) {
			a.handlePhase2Result(cur, gen, Phase2Outcome{
				Passed:     false,
				ReasonCode: failReason,
				Detail:     failDetail,
			})
		})
		return
	}

	verifier := a.cfg.phase2
	if verifier == nil || (st.mode == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET && st.activePatch == nil) {
		a.post(func(cur *actorState) {
			a.handlePhase2Result(cur, gen, Phase2Outcome{
				Passed:      true,
				LatencyMs:   cur.activeLatencyMs,
				FirstByteAt: a.cfg.now(),
			})
		})
		return
	}

	pCtx, cancel := context.WithTimeout(a.ctx, a.cfg.timers.Phase2VerifyTimeout)
	st.phase2Cancel = cancel

	var probePort int
	var probeAuth patcher.ProbeAuth
	if st.activePatch != nil {
		probePort = st.activePatch.Ports.ProbePort
		probeAuth = st.activePatch.ProbeAuth
	}
	params := Phase2Params{
		EntryID:        st.activeEntryID,
		OutboundTag:    st.activeTag,
		ProbePort:      probePort,
		ProbeAuth:      probeAuth,
		Profile:        st.settings.GetWatchdogProfile(),
		Timeout:        a.cfg.timers.Phase2VerifyTimeout,
		IsAfterApply:   isAfterApply,
		IsAfterNetSwap: isAfterNetSwap,
	}

	go func() {
		outcome := verifier.Verify(pCtx, params)
		a.post(func(cur *actorState) {
			a.handlePhase2Result(cur, gen, outcome)
		})
	}()
}

// ReportPhase2Result delivers an external Phase 2 verification outcome to the actor.
func (a *Actor) ReportPhase2Result(ctx context.Context, outcome Phase2Outcome) error {
	return a.do(ctx, func(st *actorState) {
		a.handlePhase2Result(st, st.generation, outcome)
	})
}

func (a *Actor) handlePhase2Result(st *actorState, gen uint64, outcome Phase2Outcome) {
	if st.generation != gen {
		return
	}
	if st.state != StateConnectedUnverified && st.state != StateVerifying {
		return
	}
	stopTimer(&st.phase2Timer, &st.phase2C)

	if outcome.Passed {
		stopTimer(&st.rollbackTimer, &st.rollbackC)
		st.fromApplying = false
		st.fromNetSwap = false
		st.consecutiveStartFailures = 0
		st.lastCoreCrashReason = enginev1.ReasonCode_REASON_CODE_UNSPECIFIED
		st.lastCoreCrashDetail = ""
		if st.backoff != nil {
			st.backoff.Reset()
		}
		if !outcome.FirstByteAt.IsZero() {
			st.timing.TFirstByte = outcome.FirstByteAt
		}
		st.timing.TVerified = a.cfg.now()
		if outcome.LatencyMs > 0 {
			st.activeLatencyMs = outcome.LatencyMs
		}
		if outcome.ExitIP != "" {
			if st.exitIP != "" && st.exitIP != outcome.ExitIP {
				st.previousExitIP = st.exitIP
			}
			st.exitIP = outcome.ExitIP
		}
		if outcome.CountryCode != "" {
			st.exitCountryCode = outcome.CountryCode
		}
		nextReason := enginev1.ReasonCode_REASON_CODE_UNSPECIFIED
		if st.reason == enginev1.ReasonCode_REASON_CODE_ROLLBACK_APPLIED {
			nextReason = enginev1.ReasonCode_REASON_CODE_ROLLBACK_APPLIED
		}
		if _, err := a.transition(st, EventPhase2Passed, GuardContext{}, nextReason, "phase 2 verified"); err != nil {
			return
		}
		a.armDriftTimer(st)
		if a.cfg.subStore != nil && st.activeEntryID != "" {
			nowUnix := a.cfg.now().Unix()
			if st.network.FingerprintID != "" {
				_ = a.cfg.subStore.UpsertLastGoodCache(a.ctx, store.LastGoodEntry{
					EntryID:        st.activeEntryID,
					NetFingerprint: st.network.FingerprintID,
					LatencyMs:      st.activeLatencyMs,
					VerifiedAtUnix: nowUnix,
				})
			}
			if st.exitIP != "" || st.exitCountryCode != "" {
				_ = a.cfg.subStore.UpsertGeoCache(a.ctx, store.GeoCacheEntry{
					EntryID:       st.activeEntryID,
					ExitIP:        st.exitIP,
					CountryCode:   st.exitCountryCode,
					UpdatedAtUnix: nowUnix,
				})
			}
		}
		return
	}

	// Failed Phase 2 while Verifying after Applying waits for the 15s rollback timer.
	if st.state == StateVerifying && st.fromApplying {
		return
	}

	reason := outcome.ReasonCode
	detail := outcome.Detail
	if reason == enginev1.ReasonCode_REASON_CODE_UNSPECIFIED {
		reason = enginev1.ReasonCode_REASON_CODE_DEAD_PIPE
	}
	if st.state == StateVerifying {
		if st.lastCoreCrashReason != enginev1.ReasonCode_REASON_CODE_UNSPECIFIED &&
			(outcome.ReasonCode == enginev1.ReasonCode_REASON_CODE_UNSPECIFIED ||
				outcome.ReasonCode == enginev1.ReasonCode_REASON_CODE_CORE_CRASH ||
				outcome.ReasonCode == enginev1.ReasonCode_REASON_CODE_DEAD_PIPE ||
				outcome.ReasonCode == enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT) {
			reason = st.lastCoreCrashReason
			if st.lastCoreCrashDetail != "" {
				detail = st.lastCoreCrashDetail
			}
		}
		st.consecutiveStartFailures++
		if st.consecutiveStartFailures >= a.cfg.timers.ConsecutiveStartFailuresForFault {
			st.fromNetSwap = false
			_, _ = a.transition(st, EventCoreStartFailed, GuardContext{ConsecutiveFailures: st.consecutiveStartFailures}, reason, detail)
			return
		}
		// Retry verification if below fault threshold.
		go func(retryGen uint64, netSwap bool) {
			select {
			case <-a.ctx.Done():
				return
			case <-time.After(15 * time.Millisecond):
			}
			a.post(func(cur *actorState) {
				if cur.generation == retryGen && cur.state == StateVerifying {
					a.beginPhase2(cur, retryGen, false, netSwap)
				}
			})
		}(gen, st.fromNetSwap)
		return
	}
	degradeReason := reason
	if !isDegradeReasonAllowed(degradeReason) {
		degradeReason = enginev1.ReasonCode_REASON_CODE_DEAD_PIPE
	}
	a.onChannelDegraded(st, degradeReason, outcome.Detail)
}

func (a *Actor) handleApplyTimeout(st *actorState) {
	if st.state != StateApplying && st.state != StateVerifying {
		return
	}
	stopTimer(&st.rollbackTimer, &st.rollbackC)
	if _, err := a.transition(st, EventApplyTimeout15s, GuardContext{FromApplying: st.fromApplying}, enginev1.ReasonCode_REASON_CODE_ROLLBACK_APPLIED, "15s apply timeout; rolling back"); err != nil {
		return
	}
	st.generation++
	st.fromApplying = false
	st.fromNetSwap = false
	st.consecutiveStartFailures = 0
	st.lastCoreCrashReason = enginev1.ReasonCode_REASON_CODE_UNSPECIFIED
	st.lastCoreCrashDetail = ""
	stopTimer(&st.phase2Timer, &st.phase2C)
	stopTimer(&st.failoverTimer, &st.failoverC)
	stopTimer(&st.driftTimer, &st.driftC)
	cancelFn(&st.opCancel)
	cancelFn(&st.phase2Cancel)

	if st.prevWorkingSettings != nil {
		st.settings = cloneSettings(st.prevWorkingSettings)
		if st.prevWorkingMode != enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED {
			st.mode = st.prevWorkingMode
		}
		if st.prevWorkingEntryID != "" {
			st.activeEntryID = st.prevWorkingEntryID
		}
		if st.prevWorkingTag != "" {
			st.activeTag = st.prevWorkingTag
		}
		_ = saveSessionState(a.ctx, a.cfg.store, &persistedSession{
			ActiveSubscriptionID: st.activeSubID,
			ActiveEntryID:        st.activeEntryID,
			ActiveMode:           st.mode,
			Settings:             st.settings,
		}, a.cfg.now())
	}

	// Restart core with restored settings if possible, then transition Rollback -> Verifying (TR-15).
	st.coreExited = nil
	st.activePatch = nil
	st.watchdogActive = false
	if a.cfg.watchdog != nil {
		a.cfg.watchdog.OnTunnelStopped()
	}
	_ = a.cfg.runner.Stop(context.Background())

	restarted := false
	if a.cfg.subStore != nil && st.activeEntryID != "" {
		if srv, err := a.cfg.subStore.GetServer(a.ctx, st.activeEntryID); err == nil {
			if patchRes, pErr := a.preparePatchedConfigWithTransport(*srv, st.settings, st.mode, st.activeTag, st.network.Transport, a.cfg.zapretDir, a.cfg.prewarm); pErr == nil {
				if tErr := a.cfg.adapter.TestXray(a.ctx, string(patchRes.TrimmedTestJSON)); tErr == nil {
					if rErr := a.cfg.runner.Start(a.ctx, CoreStartConfig{
						ConfigJSON:               string(patchRes.ConfigJSON),
						TrimmedTestJSON:          string(patchRes.TrimmedTestJSON),
						RequireSystemDNSFallback: patchRes.RequireSystemDNSFallback,
					}); rErr == nil {
						st.activePatch = patchRes
						st.coreExited = a.cfg.runner.Exited()
						restarted = true
					}
				}
			}
		}
	}

	if _, err := a.transition(st, EventRollbackRestored, GuardContext{}, enginev1.ReasonCode_REASON_CODE_ROLLBACK_APPLIED, "restored previous working config"); err != nil {
		return
	}
	if restarted && a.cfg.watchdog != nil && st.activePatch != nil {
		if wErr := a.cfg.watchdog.OnTunnelStarted(a.ctx, WatchdogStartParams{
			EntryID:     st.activeEntryID,
			OutboundTag: st.activeTag,
			Ports:       st.activePatch.Ports,
			ProbeAuth:   st.activePatch.ProbeAuth,
			Profile:     st.settings.GetWatchdogProfile(),
		}); wErr == nil {
			st.watchdogActive = true
		}
	}
	a.beginPhase2(st, st.generation, false, false)
}

func (a *Actor) handleCoreExited(st *actorState, info CoreExitInfo) {
	st.watchdogActive = false
	if a.cfg.watchdog != nil {
		a.cfg.watchdog.OnTunnelStopped()
	}
	if st.state == StateStopping || st.state == StateIdle || st.state == StateAttention || st.state == StateFault {
		return
	}
	reason := info.ReasonCode
	detail := info.Detail
	if reason != enginev1.ReasonCode_REASON_CODE_UNSPECIFIED {
		st.lastCoreCrashReason = reason
		if detail != "" {
			st.lastCoreCrashDetail = detail
		}
	} else if st.lastCoreCrashReason != enginev1.ReasonCode_REASON_CODE_UNSPECIFIED {
		reason = st.lastCoreCrashReason
		if detail == "" {
			detail = st.lastCoreCrashDetail
		}
	} else {
		reason = enginev1.ReasonCode_REASON_CODE_CORE_CRASH
	}
	if st.state == StateStarting || st.state == StateVerifying {
		st.consecutiveStartFailures++
		if st.consecutiveStartFailures >= a.cfg.timers.ConsecutiveStartFailuresForFault {
			_, _ = a.transition(st, EventCoreStartFailed, GuardContext{ConsecutiveFailures: st.consecutiveStartFailures}, reason, detail)
			a.resolvePendingConnect(st, info.Err)
			return
		}
	}
	// From ConnectedVerified/ConnectedUnverified: never jump straight to Fault (forbidden); go through Degraded.
	if st.state == StateConnectedUnverified || st.state == StateConnectedVerified {
		a.onChannelDegraded(st, reason, detail)
	}
}

func (a *Actor) handleDisconnect(st *actorState, reply chan<- connectOutcome) {
	if st.state == StateIdle {
		reply <- connectOutcome{status: a.buildStatus(st)}
		return
	}
	if st.state == StateAttention || st.state == StateFault {
		_, _ = a.transition(st, EventUserResetOrReconnect, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "disconnect cleared terminal state")
		reply <- connectOutcome{status: a.buildStatus(st)}
		return
	}

	st.generation++
	stopTimer(&st.phase2Timer, &st.phase2C)
	stopTimer(&st.rollbackTimer, &st.rollbackC)
	stopTimer(&st.offlineTimer, &st.offlineC)
	stopTimer(&st.failoverTimer, &st.failoverC)
	stopTimer(&st.driftTimer, &st.driftC)
	cancelFn(&st.opCancel)
	cancelFn(&st.phase2Cancel)
	st.coreExited = nil
	st.fromApplying = false
	st.fromNetSwap = false
	st.overrideActive = false
	st.pinnedNodeTag = ""
	st.pinnedBalancerTag = ""
	st.activeBalancerTag = ""
	if st.flapGuard != nil {
		st.flapGuard.Reset()
	}
	if st.backoff != nil {
		st.backoff.Reset()
	}

	if _, err := a.transition(st, EventDisconnect, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "stopping core"); err != nil {
		reply <- connectOutcome{status: a.buildStatus(st), err: err}
		return
	}

	st.watchdogActive = false
	if a.cfg.watchdog != nil {
		a.cfg.watchdog.OnTunnelStopped()
	}
	_ = a.cfg.runner.Stop(context.Background())
	if a.cfg.zapret != nil {
		_ = a.cfg.zapret.Stop(context.Background())
	}

	_, _ = a.transition(st, EventCoreStopped, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "core stopped")
	st.consecutiveStartFailures = 0
	st.lastCoreCrashReason = enginev1.ReasonCode_REASON_CODE_UNSPECIFIED
	st.lastCoreCrashDetail = ""
	a.resolvePendingConnect(st, context.Canceled)
	reply <- connectOutcome{status: a.buildStatus(st)}
}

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
	stopTimer(&st.phase2Timer, &st.phase2C)
	stopTimer(&st.rollbackTimer, &st.rollbackC)
	stopTimer(&st.offlineTimer, &st.offlineC)
	stopTimer(&st.failoverTimer, &st.failoverC)
	stopTimer(&st.driftTimer, &st.driftC)
	cancelFn(&st.opCancel)
	cancelFn(&st.phase2Cancel)
	st.fromApplying = false
	st.fromNetSwap = false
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
			stopTransientTimersAndWorkers(st)
			st.generation++
			st.watchdogActive = false
			if a.cfg.watchdog != nil {
				a.cfg.watchdog.OnTunnelStopped()
			}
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
	stopTransientTimersAndWorkers(st)
	st.generation++
	st.watchdogActive = false
	if a.cfg.watchdog != nil {
		a.cfg.watchdog.OnTunnelStopped()
	}
}

// ReportOsSuspend transitions active/non-idle states into Suspended (TR-17).
func (a *Actor) ReportOsSuspend(ctx context.Context) error {
	err, callErr := callActor(a, ctx, func(st *actorState) error {
		if st.state == StateAttention || st.state == StateFault {
			return nil
		}
		_, err := a.transition(st, EventOsSuspend, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "OS suspended")
		if err == nil {
			stopTransientTimersAndWorkers(st)
			st.generation++
			st.watchdogActive = false
			if a.cfg.watchdog != nil {
				a.cfg.watchdog.OnTunnelStopped()
			}
		}
		return err
	})
	if callErr != nil {
		return callErr
	}
	return err
}

// ReportNetChanged handles NetChanged (TR-18 -> Switching -> TR-19 -> Verifying).
func (a *Actor) ReportNetChanged(ctx context.Context, ev netwatch.NetChangedEvent) error {
	type netSwapAction struct {
		err               error
		gen               uint64
		apiPort           int
		balancerTag       string
		needClearOverride bool
	}
	res, callErr := callActor(a, ctx, func(st *actorState) netSwapAction {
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

		if st.state == StateIdle || st.state == StateStopping || st.state == StateAttention || st.state == StateFault {
			return netSwapAction{}
		}

		stopTransientTimersAndWorkers(st)
		st.consecutiveStartFailures = 0
		st.lastCoreCrashReason = enginev1.ReasonCode_REASON_CODE_UNSPECIFIED
		st.lastCoreCrashDetail = ""

		balancerTag := st.pinnedBalancerTag
		if balancerTag == "" {
			balancerTag = st.activeBalancerTag
		}
		shouldClearOverride := balancerTag != ""
		st.overrideActive = false
		st.pinnedNodeTag = ""
		st.pinnedBalancerTag = ""
		if st.activeBalancerTag != "" {
			st.activeTag = st.activeBalancerTag
		}

		if _, err := a.transition(st, EventNetChanged, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "network changed: "+ev.Fingerprint.FingerprintID); err != nil {
			return netSwapAction{err: err}
		}
		st.generation++
		gen := st.generation

		var apiPort int
		var restarted bool
		var startErr error
		if st.activePatch != nil {
			apiPort = st.activePatch.Ports.APIPort
			if updatedPatch, uErr := clonePatchResultWithTransportCosts(st.activePatch, st.network.Transport); uErr == nil && updatedPatch != st.activePatch {
				if a.cfg.runner != nil && a.cfg.runner.IsRunning() {
					if a.cfg.watchdog != nil && st.watchdogActive {
						st.watchdogActive = false
						a.cfg.watchdog.OnTunnelStopped()
					}
					_ = a.cfg.runner.Stop(context.Background())
					st.coreExited = nil
					st.activePatch = nil
					if tErr := a.cfg.adapter.TestXray(a.ctx, string(updatedPatch.TrimmedTestJSON)); tErr != nil {
						startErr = tErr
					} else if rErr := a.cfg.runner.Start(a.ctx, CoreStartConfig{
						ConfigJSON:               string(updatedPatch.ConfigJSON),
						TrimmedTestJSON:          string(updatedPatch.TrimmedTestJSON),
						RequireSystemDNSFallback: updatedPatch.RequireSystemDNSFallback,
					}); rErr != nil {
						startErr = rErr
					} else {
						st.activePatch = updatedPatch
						apiPort = updatedPatch.Ports.APIPort
						st.coreExited = a.cfg.runner.Exited()
						restarted = true
					}
				} else {
					st.activePatch = updatedPatch
				}
			}
		}
		if startErr == nil && a.cfg.runner != nil && !a.cfg.runner.IsRunning() && st.mode != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET && a.cfg.subStore != nil && st.activeEntryID != "" {
			if srv, sErr := a.cfg.subStore.GetServer(a.ctx, st.activeEntryID); sErr == nil {
				if patchRes, pErr := a.preparePatchedConfigWithTransport(*srv, st.settings, st.mode, st.activeTag, st.network.Transport, a.cfg.zapretDir, a.cfg.prewarm); pErr != nil {
					startErr = pErr
				} else if tErr := a.cfg.adapter.TestXray(a.ctx, string(patchRes.TrimmedTestJSON)); tErr != nil {
					startErr = tErr
				} else if rErr := a.cfg.runner.Start(a.ctx, CoreStartConfig{
					ConfigJSON:               string(patchRes.ConfigJSON),
					TrimmedTestJSON:          string(patchRes.TrimmedTestJSON),
					RequireSystemDNSFallback: patchRes.RequireSystemDNSFallback,
				}); rErr != nil {
					startErr = rErr
				} else {
					st.activePatch = patchRes
					apiPort = patchRes.Ports.APIPort
					st.coreExited = a.cfg.runner.Exited()
					restarted = true
				}
			}
		}

		needClearOverride := startErr == nil && shouldClearOverride && !restarted && a.cfg.routing != nil && apiPort > 0 && balancerTag != ""
		if needClearOverride {
			return netSwapAction{
				gen:               gen,
				apiPort:           apiPort,
				balancerTag:       balancerTag,
				needClearOverride: true,
			}
		}

		if err := a.finishNetChanged(st, gen, startErr); err != nil {
			return netSwapAction{err: err}
		}
		return netSwapAction{gen: gen}
	})
	if callErr != nil {
		return callErr
	}
	if res.err != nil {
		return res.err
	}
	if res.needClearOverride {
		clearCtx, cancel := context.WithTimeout(ctx, 300*time.Millisecond)
		_ = a.cfg.routing.OverrideBalancerTarget(clearCtx, res.apiPort, res.balancerTag, "")
		cancel()

		finErr, finCallErr := callActor(a, a.ctx, func(st *actorState) error {
			return a.finishNetChanged(st, res.gen, nil)
		})
		if finCallErr != nil {
			return finCallErr
		}
		if finErr != nil {
			return finErr
		}
		return ctx.Err()
	}
	return nil
}

func (a *Actor) finishNetChanged(st *actorState, gen uint64, startErr error) error {
	if st.generation != gen || st.state != StateSwitching {
		return nil
	}
	if a.cfg.watchdog != nil {
		if !st.watchdogActive && st.activePatch != nil && a.cfg.runner != nil && a.cfg.runner.IsRunning() {
			if wErr := a.cfg.watchdog.OnTunnelStarted(a.ctx, WatchdogStartParams{
				EntryID:     st.activeEntryID,
				OutboundTag: st.activeTag,
				Ports:       st.activePatch.Ports,
				ProbeAuth:   st.activePatch.ProbeAuth,
				Profile:     st.settings.GetWatchdogProfile(),
			}); wErr == nil {
				st.watchdogActive = true
			}
		}
		a.cfg.watchdog.OnNetChanged(a.cfg.timers.NetChangedSoftStart)
	}
	st.timing.TSwitchDone = a.cfg.now()
	if _, err := a.transition(st, EventNetSwitchReady, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "verifying tunnel after network change"); err != nil {
		return err
	}
	if startErr != nil {
		a.handlePhase2Result(st, gen, Phase2Outcome{
			Passed:     false,
			ReasonCode: ClassifyCoreError(startErr.Error()),
			Detail:     startErr.Error(),
		})
		return nil
	}
	a.beginPhase2(st, gen, false, true)
	return nil
}

// ReportAttention moves the FSM into Attention (TR-20) and stops any active core.
func (a *Actor) ReportAttention(ctx context.Context, reason enginev1.ReasonCode, detail string) error {
	err, callErr := callActor(a, ctx, func(st *actorState) error {
		stopTimer(&st.phase2Timer, &st.phase2C)
		stopTimer(&st.rollbackTimer, &st.rollbackC)
		stopTimer(&st.offlineTimer, &st.offlineC)
		stopTimer(&st.failoverTimer, &st.failoverC)
		stopTimer(&st.driftTimer, &st.driftC)
		cancelFn(&st.opCancel)
		cancelFn(&st.phase2Cancel)
		st.coreExited = nil
		if _, err := a.transition(st, EventAttentionRequired, GuardContext{AttentionReason: reason}, reason, detail); err != nil {
			return err
		}
		st.watchdogActive = false
		if a.cfg.watchdog != nil {
			a.cfg.watchdog.OnTunnelStopped()
		}
		_ = a.cfg.runner.Stop(context.Background())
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
		return nil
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
		prevEntry := st.activeEntryID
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
			return settingsRes{saved: cloneSettings(st.settings), hotApplied: false}
		}

		st.prevWorkingSettings = prev
		st.prevWorkingMode = prevMode
		st.prevWorkingEntryID = prevEntry
		st.prevWorkingTag = prevTag
		st.fromApplying = true

		if _, err := a.transition(st, EventApplySettings, GuardContext{LiveConfigChanged: true}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "applying live settings change"); err != nil {
			return settingsRes{saved: cloneSettings(st.settings), err: err}
		}

		st.generation++
		gen := st.generation
		st.consecutiveStartFailures = 0
		st.fromNetSwap = false
		stopTimer(&st.phase2Timer, &st.phase2C)
		stopTimer(&st.failoverTimer, &st.failoverC)
		cancelFn(&st.phase2Cancel)
		prevPatch := st.activePatch

		var srv *store.StoredServer
		if a.cfg.subStore != nil && st.activeEntryID != "" {
			srv, _ = a.cfg.subStore.GetServer(a.ctx, st.activeEntryID)
		}

		if srv != nil &&
			settingsCanHotApplyViaAddRule(prev, normalized) &&
			prevPatch != nil &&
			prevPatch.Ports.APIPort > 0 &&
			a.cfg.runner != nil &&
			a.cfg.runner.IsRunning() &&
			a.cfg.routing != nil &&
			normalized.GetDefaultMode() != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
			resetTimer(&st.rollbackTimer, &st.rollbackC, a.cfg.timers.ApplyingRollbackTimeout)
			a.launchApplyRulesWorker(st, gen, *srv, prevPatch, normalized, normalized.GetDefaultMode(), st.activeTag, st.network.Transport)
			return settingsRes{saved: cloneSettings(st.settings), hotApplied: true}
		}

		st.coreExited = nil
		st.activePatch = nil
		st.watchdogActive = false
		if a.cfg.watchdog != nil {
			a.cfg.watchdog.OnTunnelStopped()
		}
		_ = a.cfg.runner.Stop(context.Background())

		resetTimer(&st.rollbackTimer, &st.rollbackC, a.cfg.timers.ApplyingRollbackTimeout)

		if srv != nil {
			a.launchStartWorker(st, gen, *srv, normalized.GetDefaultMode(), st.activeTag, true)
		} else {
			// No active Xray server (e.g. Zapret mode): submit immediately and verify.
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
		oldS.GetMtu() != newS.GetMtu() ||
		oldS.GetIpv6Policy() != newS.GetIpv6Policy() ||
		oldS.GetBootstrapDns() != newS.GetBootstrapDns() {
		return true
	}
	return !proto.Equal(oldS.GetRules(), newS.GetRules())
}

// AddSubscription stores the subscription URL in the DPAPI Vault, fetches via Happy Eyeballs,
// parses entries, saves via SQLite UPSERT, and prewarms patched configs + probeConfigs by hash.
func (a *Actor) AddSubscription(ctx context.Context, req *enginev1.AddSubscriptionRequest) (*enginev1.AddSubscriptionResponse, error) {
	if req == nil || strings.TrimSpace(req.GetUrl()) == "" {
		return nil, fmt.Errorf("%w: subscription url is required", ErrNoServersAvailable)
	}
	rawURL := strings.TrimSpace(req.GetUrl())
	sum := sha256.Sum256([]byte(rawURL))
	subID := "sub-" + hex.EncodeToString(sum[:8])
	return a.fetchAndPersistSubscription(ctx, subID, rawURL, strings.TrimSpace(req.GetTitleOverride()))
}

// RefreshSubscription reloads the stored URL from Vault and refreshes the subscription.
func (a *Actor) RefreshSubscription(ctx context.Context, req *enginev1.RefreshSubscriptionRequest) (*enginev1.RefreshSubscriptionResponse, error) {
	if a.cfg.subStore == nil || a.cfg.vault == nil {
		return nil, errors.New("orchestrator: store and vault are required")
	}
	subID := ""
	if req != nil {
		subID = strings.TrimSpace(req.GetSubscriptionId())
	}
	if subID == "" {
		var err error
		subID, err = a.resolveActiveSubscriptionID(ctx)
		if err != nil {
			return nil, err
		}
	}
	sub, err := a.cfg.subStore.GetSubscription(ctx, subID)
	if err != nil {
		return nil, err
	}
	urlBytes, err := a.cfg.vault.GetSecret(ctx, sub.URLSecretRef)
	if err != nil {
		return nil, err
	}
	addResp, err := a.fetchAndPersistSubscription(ctx, subID, string(urlBytes), "")
	if err != nil {
		return nil, err
	}
	return &enginev1.RefreshSubscriptionResponse{
		Subscription: addResp.Subscription,
		Servers:      addResp.Servers,
		ReasonCode:   addResp.ReasonCode,
	}, nil
}

func (a *Actor) fetchAndPersistSubscription(ctx context.Context, subID, rawURL, titleOverride string) (*enginev1.AddSubscriptionResponse, error) {
	if a.cfg.subStore == nil || a.cfg.vault == nil {
		return nil, errors.New("orchestrator: store and vault are required")
	}

	var hwid string
	if existing, err := a.cfg.subStore.GetSubscription(ctx, subID); err == nil && subscription.ValidateHWID(existing.XHWID) {
		hwid = existing.XHWID
	}
	if hwid == "" {
		var err error
		hwid, err = subscription.GenerateHWID()
		if err != nil {
			return nil, err
		}
	}

	secretRef := "sub:" + subID
	if err := a.cfg.vault.PutSecret(ctx, secretRef, []byte(rawURL)); err != nil {
		return nil, err
	}

	status, _ := a.Status(ctx)
	tunnelVerified := status != nil && status.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED
	var probeCfg *netwatch.ProbeProxyConfig
	if tunnelVerified {
		var err error
		probeCfg, err = callActor(a, ctx, func(st *actorState) *netwatch.ProbeProxyConfig {
			if st.activePatch != nil && st.activePatch.Ports.ProbePort > 0 {
				return &netwatch.ProbeProxyConfig{
					Address:  fmt.Sprintf("127.0.0.1:%d", st.activePatch.Ports.ProbePort),
					Username: st.activePatch.ProbeAuth.Username,
					Password: st.activePatch.ProbeAuth.Password,
				}
			}
			return nil
		})
		if err != nil {
			return nil, err
		}
	}

	fetchRes, err := a.cfg.fetcher.Fetch(ctx, netwatch.FetchRequest{
		URL:            rawURL,
		HWID:           hwid,
		DeviceOS:       a.cfg.deviceOS,
		VerOS:          a.cfg.verOS,
		DeviceModel:    a.cfg.deviceModel,
		TunnelVerified: tunnelVerified,
		ProbeProxy:     probeCfg,
	})
	if err != nil {
		return &enginev1.AddSubscriptionResponse{
			ReasonCode: enginev1.ReasonCode_REASON_CODE_SUB_FETCH_FAIL,
		}, nil
	}

	parsed, parseErr := a.cfg.parser.Parse(ctx, subscription.ParseInput{
		SubscriptionID:        subID,
		StatusCode:            fetchRes.StatusCode,
		Headers:               fetchRes.Headers,
		Body:                  fetchRes.Body,
		FallbackServerNowUnix: a.cfg.now().Unix(),
	})
	if parsed != nil && parsed.HTTPAssessment.IsAttention {
		subRec := store.StoredSubscription{
			ID:           subID,
			Title:        titleOverride,
			URLSecretRef: secretRef,
			XHWID:        hwid,
		}
		_ = a.cfg.subStore.SaveSubscription(ctx, subRec, parsed)
		reason := parsed.HTTPAssessment.ReasonCode
		_ = a.ReportAttention(ctx, reason, "subscription HTTP 404 or stub requires attention")
		storedSub, _ := a.cfg.subStore.GetSubscription(ctx, subID)
		var subProto *enginev1.SubscriptionInfo
		if storedSub != nil {
			subProto = storedSub.ToProto()
		}
		return &enginev1.AddSubscriptionResponse{
			Subscription: subProto,
			ReasonCode:   reason,
		}, nil
	}
	if parseErr != nil {
		return nil, parseErr
	}

	if parsed.Metadata.ProfileTitle == "" && titleOverride != "" {
		parsed.Metadata.ProfileTitle = titleOverride
	}
	subRec := store.StoredSubscription{
		ID:           subID,
		Title:        parsed.Metadata.ProfileTitle,
		URLSecretRef: secretRef,
		XHWID:        hwid,
	}
	if err := a.cfg.subStore.SaveSubscription(ctx, subRec, parsed); err != nil {
		return nil, err
	}

	// Update active subscription in actor and SQLite session_state.
	settings, _ := a.GetSettings(ctx)
	_ = a.do(ctx, func(st *actorState) {
		st.activeSubID = subID
		_ = saveSessionState(a.ctx, a.cfg.store, &persistedSession{
			ActiveSubscriptionID: st.activeSubID,
			ActiveEntryID:        st.activeEntryID,
			ActiveMode:           st.mode,
			Settings:             st.settings,
		}, a.cfg.now())
	})

	storedSub, err := a.cfg.subStore.GetSubscription(ctx, subID)
	if err != nil {
		return nil, err
	}
	servers, err := a.cfg.subStore.ListServers(ctx, subID, false, "")
	if err != nil {
		return nil, err
	}

	// Prewarm patched configs + probeConfigs by hash for every non-stub server.
	a.prewarmServers(servers, settings, settings.GetDefaultMode())

	subProto := storedSub.ToProto()
	if parsed.Metadata.AnnounceText != "" {
		a.emitEvent(&enginev1.EngineEvent{
			Payload: &enginev1.EngineEvent_Announce{
				Announce: &enginev1.AnnounceEvent{
					Text:       parsed.Metadata.AnnounceText,
					Sha256Hash: parsed.Metadata.AnnounceSHA256,
					Url:        parsed.Metadata.AnnounceURL,
				},
			},
		})
	}
	a.emitEvent(&enginev1.EngineEvent{
		Payload: &enginev1.EngineEvent_UserInfo{
			UserInfo: &enginev1.UserInfoEvent{Subscription: subProto},
		},
	})

	summaries := make([]*enginev1.ServerSummary, 0, len(servers))
	for _, s := range servers {
		summaries = append(summaries, s.ToProto())
	}
	return &enginev1.AddSubscriptionResponse{
		Subscription: subProto,
		Servers:      summaries,
		ReasonCode:   parsed.Expiry.TargetReason,
	}, nil
}

func (a *Actor) prewarmServers(servers []store.StoredServer, settings *enginev1.Settings, mode enginev1.ConnectionMode) {
	if a.cfg.prewarm == nil {
		return
	}
	mode = normalizeEnum(mode, enginev1.ConnectionMode_name, enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED)
	if mode == enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED {
		mode = enginev1.ConnectionMode_CONNECTION_MODE_VPN
	}
	for _, srv := range servers {
		if srv.Class == subscription.ClassStub || len(srv.RawJSON) == 0 {
			continue
		}
		targetTag := pickServerTargetTag(srv, "")
		key := ComputePrewarmKey(srv.RawJSON, settings, mode, targetTag)
		if _, exists := a.cfg.prewarm.Get(key); exists {
			continue
		}
		patchRes, err := a.cfg.patcher.Patch(srv.RawJSON, patcher.PatchOptions{
			Mode:           mode,
			Rules:          settings.GetRules(),
			MTU:            settings.GetMtu(),
			BootstrapDNS:   settings.GetBootstrapDns(),
			ZapretDir:      a.cfg.zapretDir,
			TargetProbeTag: targetTag,
		})
		if err != nil {
			continue
		}
		a.cfg.prewarm.Put(&PrewarmedArtifact{
			Key:         key,
			EntryID:     srv.EntryID,
			Mode:        mode,
			PatchResult: patchRes,
			ProbeConfig: patchRes.ProbeConfig,
			CreatedAt:   a.cfg.now(),
		})
	}
}

func (a *Actor) preparePatchedConfig(
	srv store.StoredServer,
	settings *enginev1.Settings,
	mode enginev1.ConnectionMode,
	targetTag string,
	zapretDir string,
	cache *PrewarmCache,
) (*patcher.PatchResult, error) {
	probeTarget := pickProbeTargetTag(srv, targetTag)
	key := ComputePrewarmKey(srv.RawJSON, settings, mode, probeTarget)
	if cache != nil {
		if art, ok := cache.Get(key); ok && art.PatchResult != nil {
			return art.PatchResult, nil
		}
	}
	patchRes, err := a.cfg.patcher.Patch(srv.RawJSON, patcher.PatchOptions{
		Mode:           mode,
		Rules:          settings.GetRules(),
		MTU:            settings.GetMtu(),
		BootstrapDNS:   settings.GetBootstrapDns(),
		ZapretDir:      zapretDir,
		TargetProbeTag: probeTarget,
	})
	if err != nil {
		return nil, err
	}
	if cache != nil {
		cache.Put(&PrewarmedArtifact{
			Key:         key,
			EntryID:     srv.EntryID,
			Mode:        mode,
			PatchResult: patchRes,
			ProbeConfig: patchRes.ProbeConfig,
			CreatedAt:   a.cfg.now(),
		})
	}
	return patchRes, nil
}

// DeleteSubscription removes a subscription and clears active session references if matched.
func (a *Actor) DeleteSubscription(ctx context.Context, subID string) (bool, error) {
	if a.cfg.subStore == nil {
		return false, errors.New("orchestrator: store is required")
	}
	trimmed := strings.TrimSpace(subID)
	if trimmed == "" {
		var err error
		trimmed, err = a.resolveActiveSubscriptionID(ctx)
		if err != nil {
			return false, err
		}
	}
	if err := a.cfg.subStore.DeleteSubscription(ctx, trimmed); err != nil {
		return false, err
	}
	if a.cfg.vault != nil {
		_ = a.cfg.vault.DeleteSecret(ctx, "sub:"+trimmed)
	}
	_ = a.do(ctx, func(st *actorState) {
		if st.activeSubID == trimmed {
			st.activeSubID = ""
			st.activeEntryID = ""
			_ = saveSessionState(a.ctx, a.cfg.store, &persistedSession{
				ActiveMode: st.mode,
				Settings:   st.settings,
			}, a.cfg.now())
		}
	})
	return true, nil
}

// ListServers returns ServerSummary items from SQLite without exposing RawJSON.
func (a *Actor) ListServers(ctx context.Context, req *enginev1.ListServersRequest) (*enginev1.ListServersResponse, error) {
	if a.cfg.subStore == nil {
		return &enginev1.ListServersResponse{}, nil
	}
	subID := ""
	var favOnly bool
	var query string
	if req != nil {
		subID = strings.TrimSpace(req.GetSubscriptionId())
		favOnly = req.GetFavoritesOnly()
		query = req.GetQuery()
	}
	rows, err := a.cfg.subStore.ListServers(ctx, subID, favOnly, query)
	if err != nil {
		return nil, err
	}
	out := make([]*enginev1.ServerSummary, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.ToProto())
	}
	status, _ := a.Status(ctx)
	var activeID, lastGoodID string
	if status != nil {
		activeID = status.GetActiveEntryId()
		if id, _, ok := findLastGoodForFingerprint(ctx, a.cfg.store, "", status.GetNetwork().GetFingerprintId()); ok {
			lastGoodID = id
		}
	}
	return &enginev1.ListServersResponse{
		Servers:         out,
		ActiveEntryId:   activeID,
		LastGoodEntryId: lastGoodID,
	}, nil
}

// SelectServer selects a server entry and optionally reconnects if already active.
func (a *Actor) SelectServer(ctx context.Context, req *enginev1.SelectServerRequest) (*enginev1.SelectServerResponse, error) {
	if a.cfg.subStore == nil || req == nil || strings.TrimSpace(req.GetEntryId()) == "" {
		return nil, ErrNoServersAvailable
	}
	srv, err := a.cfg.subStore.GetServer(ctx, strings.TrimSpace(req.GetEntryId()))
	if err != nil {
		return nil, err
	}

	type selectOutcome struct {
		status          *enginev1.EngineStatus
		shouldReconnect bool
		reconnectMode   enginev1.ConnectionMode
	}
	sel, err := callActor(a, ctx, func(st *actorState) selectOutcome {
		st.activeEntryID = srv.EntryID
		st.activeSubID = srv.SubscriptionID
		st.activeTag = pickServerTargetTag(*srv, "")
		_ = markLastUsedServer(a.ctx, a.cfg.store, srv.SubscriptionID, srv.EntryID)
		_ = saveSessionState(a.ctx, a.cfg.store, &persistedSession{
			ActiveSubscriptionID: st.activeSubID,
			ActiveEntryID:        st.activeEntryID,
			ActiveMode:           st.mode,
			Settings:             st.settings,
		}, a.cfg.now())
		return selectOutcome{
			status:          a.buildStatus(st),
			shouldReconnect: req.GetReconnectIfActive() && IsActiveState(st.state),
			reconnectMode:   st.mode,
		}
	})
	if err != nil {
		return nil, err
	}
	status := sel.status

	if sel.shouldReconnect {
		if _, err := a.Disconnect(ctx); err != nil {
			return nil, err
		}
		status, err = a.Connect(ctx, &enginev1.ConnectRequest{
			Mode:    sel.reconnectMode,
			EntryId: srv.EntryID,
		})
		if err != nil {
			return nil, err
		}
	}
	return &enginev1.SelectServerResponse{
		ActiveEntryId: srv.EntryID,
		Status:        status,
	}, nil
}

// ToggleFavorite updates the favorite flag on a server entry.
func (a *Actor) ToggleFavorite(ctx context.Context, entryID string, fav bool) error {
	if a.cfg.subStore == nil {
		return errors.New("orchestrator: store is required")
	}
	return a.cfg.subStore.SetFavorite(ctx, strings.TrimSpace(entryID), fav)
}

// PingServers runs stopped-core PingBatch in batches <= 5 with PingProgressEvent streaming.
func (a *Actor) PingServers(ctx context.Context, req *enginev1.PingServersRequest) (*enginev1.PingServersResponse, error) {
	if a.cfg.subStore == nil {
		return nil, errors.New("orchestrator: store is required")
	}
	if a.cfg.adapter.GetXrayState() == libxray.StateRunning || (a.cfg.runner != nil && a.cfg.runner.IsRunning()) {
		return nil, libxray.ErrXrayRunning
	}
	active, err := callActor(a, ctx, func(st *actorState) bool {
		return IsActiveState(st.state)
	})
	if err != nil {
		return nil, err
	}
	if active {
		return nil, libxray.ErrXrayRunning
	}

	var targets []store.StoredServer
	if req != nil && !req.GetAllServers() && len(req.GetEntryIds()) > 0 {
		for _, id := range req.GetEntryIds() {
			if s, err := a.cfg.subStore.GetServer(ctx, id); err == nil && s.Class != subscription.ClassStub {
				targets = append(targets, *s)
			}
		}
	} else {
		subID, _ := a.resolveActiveSubscriptionID(ctx)
		rows, err := a.cfg.subStore.ListServers(ctx, subID, false, "")
		if err != nil {
			return nil, err
		}
		for _, s := range rows {
			if s.Class != subscription.ClassStub {
				targets = append(targets, s)
			}
		}
	}

	opID := fmt.Sprintf("ping-%d", a.cfg.now().UnixNano())
	total := uint32(len(targets))
	if total == 0 {
		return &enginev1.PingServersResponse{OperationId: opID, Total: 0}, nil
	}

	pingCtx, cancel := context.WithCancel(a.ctx)
	_ = a.do(ctx, func(st *actorState) {
		cancelFn(&st.pingCancel)
		st.pingCancel = cancel
		st.pingOpID = opID
	})

	pingURL := a.cfg.pingURL
	go func() {
		defer cancel()
		type item struct {
			entryID  string
			probeCfg *patcher.ProbeConfig
		}
		var list []item
		for _, s := range targets {
			if pc, err := patcher.BuildProbeConfig(s.RawJSON, pickProbeTargetTag(s, "")); err == nil {
				list = append(list, item{entryID: s.EntryID, probeCfg: pc})
			}
		}

		var completed uint32
		actualTotal := uint32(len(list))
		for start := 0; start < len(list); start += libxray.MaxPingBatchConfigs {
			if pingCtx.Err() != nil {
				a.emitEvent(&enginev1.EngineEvent{
					Payload: &enginev1.EngineEvent_PingProgress{
						PingProgress: &enginev1.PingProgressEvent{
							OperationId: opID,
							Completed:   completed,
							Total:       actualTotal,
							Finished:    true,
							Cancelled:   true,
						},
					},
				})
				return
			}
			end := min(start+libxray.MaxPingBatchConfigs, len(list))
			cfgs := make([]string, 0, end-start)
			for i := start; i < end; i++ {
				cfgs = append(cfgs, string(list[i].probeCfg.JSON))
			}
			results, err := a.cfg.adapter.PingBatch(pingCtx, libxray.PingBatchRequest{
				Configs: cfgs,
				URL:     pingURL,
				Timeout: 4 * time.Second,
			})
			for offset := 0; offset < end-start; offset++ {
				completed++
				eid := list[start+offset].entryID
				var lat int32 = -1
				var ok bool
				if err == nil && offset < len(results) {
					r := results[offset]
					if r.Success && r.Code != 10000 && r.Code != 11000 && r.DelayMs >= 0 {
						ok = true
						lat = int32(r.DelayMs)
					}
				}
				_ = updateServerLatency(a.ctx, a.cfg.store, eid, lat, a.cfg.now().Unix())
				a.emitEvent(&enginev1.EngineEvent{
					Payload: &enginev1.EngineEvent_PingProgress{
						PingProgress: &enginev1.PingProgressEvent{
							OperationId: opID,
							EntryId:     eid,
							LatencyMs:   lat,
							Success:     ok,
							Completed:   completed,
							Total:       actualTotal,
							Finished:    completed == actualTotal,
						},
					},
				})
			}
		}
	}()

	return &enginev1.PingServersResponse{
		OperationId: opID,
		Total:       total,
	}, nil
}

// CancelPing cancels an in-flight PingServers operation.
func (a *Actor) CancelPing(ctx context.Context, opID string) (bool, error) {
	return callActor(a, ctx, func(st *actorState) bool {
		if st.pingCancel != nil && (opID == "" || st.pingOpID == opID) {
			cancelFn(&st.pingCancel)
			st.pingOpID = ""
			return true
		}
		return false
	})
}

// ResetHwid rotates X-HWID unless the subscription sets always_hwid_enabled.
func (a *Actor) ResetHwid(ctx context.Context, req *enginev1.ResetHwidRequest) (*enginev1.ResetHwidResponse, error) {
	if a.cfg.subStore == nil {
		return nil, errors.New("orchestrator: store is required")
	}
	if req == nil || !req.GetConfirmed() {
		return nil, ErrConfirmationNeeded
	}
	subID := strings.TrimSpace(req.GetSubscriptionId())
	if subID == "" {
		var err error
		subID, err = a.resolveActiveSubscriptionID(ctx)
		if err != nil {
			return nil, err
		}
	}
	sub, err := a.cfg.subStore.GetSubscription(ctx, subID)
	if err != nil {
		return nil, err
	}
	if sub.AlwaysHwidEnabled {
		return nil, ErrHwidResetForbidden
	}
	newHWID, err := subscription.GenerateHWID()
	if err != nil {
		return nil, err
	}
	if err := a.cfg.subStore.UpdateHWID(ctx, subID, newHWID); err != nil {
		return nil, err
	}
	updated, err := a.cfg.subStore.GetSubscription(ctx, subID)
	if err != nil {
		return nil, err
	}
	return &enginev1.ResetHwidResponse{Hwid: updated.ToProto().GetHwid()}, nil
}

// TestRoute evaluates which outbound would handle a target domain/IP/process/port.
func (a *Actor) TestRoute(ctx context.Context, req *enginev1.TestRouteRequest) (*enginev1.TestRouteResponse, error) {
	if req == nil {
		return nil, fmt.Errorf("%w: test_route request is required", ErrInvalidArgument)
	}
	domain := strings.TrimSpace(req.GetDomain())
	rawIP := strings.TrimSpace(req.GetIp())
	proc := strings.TrimSpace(req.GetProcessName())
	protoName := strings.TrimSpace(req.GetProtocol())
	port := req.GetPort()
	if domain == "" && rawIP == "" && proc == "" && protoName == "" && port == 0 {
		return nil, fmt.Errorf("%w: at least one route criterion (domain, ip, process_name, port, protocol) is required", ErrInvalidArgument)
	}
	if rawIP != "" {
		if _, err := netip.ParseAddr(rawIP); err != nil {
			return nil, fmt.Errorf("%w: invalid ip %q", ErrInvalidArgument, rawIP)
		}
	}
	if port > 65535 {
		return nil, fmt.Errorf("%w: port %d out of range", ErrInvalidArgument, port)
	}

	type routeSnap struct {
		cfg          map[string]any
		mode         enginev1.ConnectionMode
		settings     *enginev1.Settings
		entryID      string
		subID        string
		activeTarget string
	}
	snap, err := callActor(a, ctx, func(st *actorState) routeSnap {
		var cfg map[string]any
		if st.activePatch != nil {
			cfg = st.activePatch.Config
		}
		activeTarget := st.pinnedNodeTag
		if activeTarget == "" && st.activeTag != st.activeBalancerTag {
			activeTarget = st.activeTag
		}
		return routeSnap{
			cfg:          cfg,
			mode:         st.mode,
			settings:     cloneSettings(st.settings),
			entryID:      st.activeEntryID,
			subID:        st.activeSubID,
			activeTarget: activeTarget,
		}
	})
	if err != nil {
		return nil, err
	}

	if snap.mode == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
		return &enginev1.TestRouteResponse{
			OutboundTag: patcher.DefaultDirectTag,
			MatchedRule: "mode:zapret",
			Explanation: "Zapret mode routes traffic directly through winws.exe without VPN tunnel",
			ViaVpn:      false,
		}, nil
	}

	cfg := snap.cfg
	if cfg == nil && a.cfg.subStore != nil {
		var srv *store.StoredServer
		if snap.entryID != "" {
			srv, _ = a.cfg.subStore.GetServer(ctx, snap.entryID)
		}
		if srv == nil {
			if list, err := a.cfg.subStore.ListServers(ctx, snap.subID, false, ""); err == nil {
				for i := range list {
					if list[i].Class != subscription.ClassStub {
						srv = &list[i]
						break
					}
				}
			}
		}
		if srv != nil {
			if res, err := a.cfg.patcher.Patch(srv.RawJSON, patcher.PatchOptions{
				Mode:         snap.mode,
				Rules:        snap.settings.GetRules(),
				MTU:          snap.settings.GetMtu(),
				BootstrapDNS: snap.settings.GetBootstrapDns(),
				ZapretDir:    a.cfg.zapretDir,
			}); err == nil {
				cfg = res.Config
			}
		}
	}

	if cfg == nil {
		const syntheticProxyJSON = `{"outbounds":[{"tag":"proxy","protocol":"socks","settings":{"servers":[{"address":"198.51.100.1","port":443}]}}]}`
		if res, pErr := a.cfg.patcher.Patch([]byte(syntheticProxyJSON), patcher.PatchOptions{
			Mode:         snap.mode,
			Rules:        snap.settings.GetRules(),
			MTU:          snap.settings.GetMtu(),
			BootstrapDNS: snap.settings.GetBootstrapDns(),
			ZapretDir:    a.cfg.zapretDir,
			FixedPorts:   &patcher.AllocatedPorts{ProbePort: 28001, MetricsPort: 28002, APIPort: 28003},
			ProbeAuth:    &patcher.ProbeAuth{Username: "test", Password: "test"},
		}); pErr == nil {
			cfg = res.Config
		}
	}

	if cfg == nil {
		return &enginev1.TestRouteResponse{
			OutboundTag: "proxy",
			MatchedRule: "default",
			Explanation: "No active or cached server config; default traffic routes via VPN",
			ViaVpn:      true,
		}, nil
	}
	return evaluatePatchedRoute(cfg, req, snap.activeTarget), nil
}

// Snapshot builds a secret-free GetSnapshotResponse from the actor and SQLite store.
func (a *Actor) Snapshot(ctx context.Context, req *enginev1.GetSnapshotRequest) (*enginev1.GetSnapshotResponse, error) {
	status, err := a.Status(ctx)
	if err != nil {
		return nil, err
	}
	settings, err := a.GetSettings(ctx)
	if err != nil {
		return nil, err
	}

	resp := &enginev1.GetSnapshotResponse{
		Status:   status,
		Settings: settings,
	}
	if a.cfg.zapret != nil {
		resp.Zapret = a.cfg.zapret.Status(ctx)
	}
	if a.cfg.subStore != nil {
		if subID, err := a.resolveActiveSubscriptionID(ctx); err == nil && subID != "" {
			if sub, err := a.cfg.subStore.GetSubscription(ctx, subID); err == nil {
				resp.Subscription = sub.ToProto()
			}
			if req == nil || req.GetIncludeServers() {
				if rows, err := a.cfg.subStore.ListServers(ctx, subID, false, ""); err == nil {
					resp.Servers = make([]*enginev1.ServerSummary, 0, len(rows))
					for _, r := range rows {
						resp.Servers = append(resp.Servers, r.ToProto())
					}
				}
			}
		}
	}
	if req == nil || req.GetIncludeTimeline() {
		if entries, err := a.Timeline(ctx, 50, 0); err == nil {
			resp.RecentTimeline = entries
		}
	}
	return resp, nil
}

func (a *Actor) resolveActiveSubscriptionID(ctx context.Context) (string, error) {
	id, err := callActor(a, ctx, func(st *actorState) string {
		return st.activeSubID
	})
	if err != nil {
		return "", err
	}
	if id != "" {
		return id, nil
	}
	return findDefaultSubscriptionID(ctx, a.cfg.store)
}

func (a *Actor) loadCandidateServers(subID, explicitEntryID string) ([]store.StoredServer, error) {
	if a.cfg.subStore == nil {
		return nil, nil
	}
	if explicitEntryID != "" {
		srv, err := a.cfg.subStore.GetServer(a.ctx, explicitEntryID)
		if err != nil {
			return nil, err
		}
		if srv.Class == subscription.ClassStub {
			return nil, nil
		}
		return []store.StoredServer{*srv}, nil
	}
	rows, err := a.cfg.subStore.ListServers(a.ctx, subID, false, "")
	if err != nil {
		return nil, err
	}
	out := make([]store.StoredServer, 0, len(rows))
	for _, r := range rows {
		if r.Class != subscription.ClassStub {
			out = append(out, r)
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].IsFavorite != out[j].IsFavorite {
			return out[i].IsFavorite
		}
		return out[i].SortOrder < out[j].SortOrder
	})
	return out, nil
}

func (a *Actor) hasOnlyStubServers(subID string) bool {
	if a.cfg.subStore == nil {
		return false
	}
	rows, err := a.cfg.subStore.ListServers(a.ctx, subID, false, "")
	if err != nil || len(rows) == 0 {
		return false
	}
	for _, r := range rows {
		if r.Class != subscription.ClassStub {
			return false
		}
	}
	return true
}

func (a *Actor) refreshFingerprintIfEmpty(st *actorState) {
	if st.network.FingerprintID == "" && a.cfg.netwatch != nil {
		if _, fp, err := a.cfg.netwatch.Current(a.ctx); err == nil {
			st.network = fp
		}
	}
}

func findServerByID(list []store.StoredServer, entryID string) *store.StoredServer {
	for i := range list {
		if list[i].EntryID == entryID {
			return &list[i]
		}
	}
	return nil
}

func pickServerTargetTag(srv store.StoredServer, override string) string {
	if strings.TrimSpace(override) != "" {
		return strings.TrimSpace(override)
	}
	if srv.ActiveOutboundTag != "" {
		return srv.ActiveOutboundTag
	}
	if len(srv.BalancerTags) > 0 {
		return srv.BalancerTags[0]
	}
	if len(srv.Nodes) > 0 {
		return srv.Nodes[0].Tag
	}
	return ""
}

func pickProbeTargetTag(srv store.StoredServer, targetTag string) string {
	t := strings.TrimSpace(targetTag)
	if t != "" {
		if slices.Contains(srv.BalancerTags, t) {
			return ""
		}
		return t
	}
	if srv.ActiveOutboundTag != "" && !slices.Contains(srv.BalancerTags, srv.ActiveOutboundTag) {
		return srv.ActiveOutboundTag
	}
	return ""
}

func subscriptionAttentionReason(sub *store.StoredSubscription) (enginev1.ReasonCode, bool) {
	if sub == nil {
		return enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, false
	}
	switch {
	case sub.HwidMaxDevicesReached:
		return enginev1.ReasonCode_REASON_CODE_HWID_LIMIT, true
	case sub.IsStub || sub.HwidNotSupported:
		return enginev1.ReasonCode_REASON_CODE_SUB_STUB, true
	case sub.IsExpired:
		return enginev1.ReasonCode_REASON_CODE_SUB_EXPIRED, true
	case sub.IsQuotaExceeded:
		return enginev1.ReasonCode_REASON_CODE_SUB_QUOTA, true
	default:
		return enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, false
	}
}
