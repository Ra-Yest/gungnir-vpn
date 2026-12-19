package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"strings"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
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
	st.clearTagPersistFailures = 0
	st.clearOverrideRPCDone = false
	st.overrideInFlight = false
	st.watchdogEpochInvalidated = false
	st.connectEntryID = ""
	st.connectTargetTag = ""
	st.connectNeedsCandidateSelection = false
	st.zapretStartPending = false
	st.disconnectPending = false
	st.coreOwnerEntryID = ""
	st.lastCoreCrashReason = enginev1.ReasonCode_REASON_CODE_UNSPECIFIED
	st.lastCoreCrashDetail = ""
	st.overrideActive = false
	st.userPinnedOverride = false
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
	st.attemptedEntries = make(map[string]bool)
	st.pendingAutoSwitch = nil
	st.lastAutoSwitch = nil
	clearStandbyPool(st)
	st.explicitConnect = strings.TrimSpace(req.GetEntryId()) != ""
	gen := a.bumpGeneration(st)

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
	sortCandidateServers(candidates)
	lastGoodEntryID, lastGoodLat, hasLastGood := findLastGoodForFingerprint(a.ctx, a.cfg.store, req.GetEntryId(), st.network.FingerprintID)

	if hasLastGood {
		targetSrv := findServerByID(candidates, lastGoodEntryID)
		if targetSrv == nil {
			hasLastGood = false
		} else {
			cancelFn(&st.pingCancel)
			if _, tErr := a.transition(st, EventConnect, GuardContext{HasLastGood: true}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "instant connect via lastGood"); tErr != nil {
				reply <- connectOutcome{status: a.buildStatus(st), err: tErr}
				return
			}
			st.activeEntryID = targetSrv.EntryID
			st.coreOwnerEntryID = targetSrv.EntryID
			st.activeTag = pickServerTargetTag(*targetSrv, req.GetTargetTag())
			st.activeLatencyMs = lastGoodLat
			st.attemptedEntries[targetSrv.EntryID] = true
			st.pendingConnectResp = reply
			a.launchStartWorker(st, gen, *targetSrv, mode, st.activeTag, false)
			return
		}
	}

	// TR-02: Idle -> Probing (no_last_good).
	if a.hasActiveOrUnconfirmedCore() {
		if stopErr := a.stopRunnerChecked(context.Background()); stopErr != nil {
			reply <- connectOutcome{status: a.buildStatus(st), err: stopErr}
			return
		}
		if a.cfg.adapter != nil && a.cfg.adapter.GetXrayState() == libxray.StateRunning {
			reply <- connectOutcome{status: a.buildStatus(st), err: libxray.ErrXrayRunning}
			return
		}
	}
	cancelFn(&st.pingCancel)
	prevCompleted, prevTotal := st.probeCompleted, st.probeTotal
	st.probeCompleted = 0
	st.probeTotal = uint32(len(candidates))
	if _, tErr := a.transition(st, EventConnect, GuardContext{HasLastGood: false}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "probing servers via pingBatch"); tErr != nil {
		st.probeCompleted = prevCompleted
		st.probeTotal = prevTotal
		reply <- connectOutcome{status: a.buildStatus(st), err: tErr}
		return
	}
	st.connectEntryID = strings.TrimSpace(req.GetEntryId())
	st.connectTargetTag = req.GetTargetTag()
	st.connectNeedsCandidateSelection = true
	reply <- connectOutcome{status: a.buildStatus(st)}
	a.launchProbingWorker(st, gen, candidates, mode, req.GetTargetTag())
}

func (a *Actor) startZapretOnly(st *actorState, gen uint64, reply chan<- connectOutcome) {
	cancelFn(&st.pingCancel)
	if _, err := a.transition(st, EventConnect, GuardContext{HasLastGood: true}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "starting zapret mode"); err != nil {
		reply <- connectOutcome{status: a.buildStatus(st), err: err}
		return
	}
	st.activePatch = nil
	st.activeEntryID = ""
	st.coreOwnerEntryID = ""
	st.activeTag = ""
	st.watchdogActive = false
	st.timing.TCoreSpawn = a.cfg.now()
	if a.cfg.zapret != nil {
		if _, err := a.startZapretOwned(a.ctx, enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil); err != nil {
			threshold := a.cfg.timers.ConsecutiveStartFailuresForFault
			if threshold <= 0 {
				threshold = 1
			}
			st.consecutiveStartFailures = threshold
			_, _ = a.transition(st, EventCoreStartFailed, GuardContext{ConsecutiveFailures: st.consecutiveStartFailures}, enginev1.ReasonCode_REASON_CODE_CORE_CRASH, err.Error())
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
	probeOpID := fmt.Sprintf("connect-probe-%d", gen)

	go func() {
		probeRes := a.probeAndSelectBestCandidate(
			opCtx,
			candidates,
			requestedTag,
			probeOpID,
			true,
			func() bool { return a.latestGen.Load() != gen },
			func(completed uint32) {
				a.post(func(cur *actorState) {
					if cur.generation == gen && cur.state == StateProbing {
						cur.probeCompleted = completed
					}
				})
			},
		)
		if probeRes.cancelled {
			return
		}
		chosen := probeRes.chosen
		chosenDelay := probeRes.chosenDelay

		a.post(func(cur *actorState) {
			if cur.generation != gen || cur.state != StateProbing {
				return
			}
			log.Printf("orchestrator: probing finished chosen=%s delay=%dms", chosen.EntryID, chosenDelay)
			if _, err := a.transition(cur, EventCandidateSelected, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "selected server "+chosen.EntryID); err != nil {
				return
			}
			if cur.attemptedEntries == nil {
				cur.attemptedEntries = make(map[string]bool)
			}
			cur.attemptedEntries[chosen.EntryID] = true
			cur.connectNeedsCandidateSelection = false
			cur.connectEntryID = ""
			cur.connectTargetTag = ""
			cur.activeEntryID = chosen.EntryID
			cur.coreOwnerEntryID = chosen.EntryID
			cur.activeTag = pickServerTargetTag(chosen, requestedTag)
			cur.activeLatencyMs = chosenDelay
			a.launchStartWorker(cur, gen, chosen, mode, cur.activeTag, false)
		})
	}()
}

func (a *Actor) launchZapretApplyWorker(st *actorState, gen uint64) {
	cancelFn(&st.opCancel)
	opCtx, cancel := context.WithCancel(a.ctx)
	st.opCancel = cancel
	go func() {
		if a.cfg.zapret != nil {
			stale, _, err := a.startZapretForGen(opCtx, gen, enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil)
			if stale {
				return
			}
			if err != nil {
				a.post(func(cur *actorState) {
					if cur.generation == gen {
						cur.consecutiveStartFailures = 0
						a.handleApplyTimeout(cur)
					}
				})
				return
			}
		}
		a.post(func(cur *actorState) {
			if cur.generation != gen || cur.state != StateApplying {
				return
			}
			cur.zapretStartPending = false
			_ = saveSessionState(a.ctx, a.cfg.store, &persistedSession{
				ActiveSubscriptionID: cur.activeSubID,
				ActiveEntryID:        cur.activeEntryID,
				ActiveMode:           cur.mode,
				Settings:             cur.settings,
			}, a.cfg.now())
			if _, err := a.transition(cur, EventApplySubmitted, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "settings applied"); err != nil {
				return
			}
			a.beginPhase2(cur, gen, true, false)
		})
	}()
}

func (a *Actor) launchStartWorker(st *actorState, gen uint64, srv store.StoredServer, mode enginev1.ConnectionMode, targetTag string, isApply bool) {
	cancelFn(&st.opCancel)
	opCtx, cancel := context.WithCancel(a.ctx)
	st.opCancel = cancel

	settings := cloneSettings(st.settings)
	prewarm := a.cfg.prewarm
	zapretDir := a.cfg.zapretDir
	var reapplyBal, reapplyNode string
	if isApply && st.overrideActive && st.pinnedBalancerTag != "" && st.pinnedNodeTag != "" && a.sessionEntryID(st) == srv.EntryID && mode != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
		reapplyBal = st.pinnedBalancerTag
		reapplyNode = st.pinnedNodeTag
	}

	go func() {
		threshold := a.cfg.timers.ConsecutiveStartFailuresForFault
		var lastErr error
		var lastReason = enginev1.ReasonCode_REASON_CODE_CORE_CRASH

		for attempt := 0; attempt < threshold; attempt++ {
			if opCtx.Err() != nil {
				return
			}

			var stopRunnerOnFail, stopZapretOnFail bool
			var abortStopErr error
			var launchID uint64
			var exitCh <-chan CoreExitInfo
			var zapretOwnerID uint64
			cleanupUnownedLaunch := func() {
				_, _ = a.stopRunnerIfLaunchID(context.Background(), launchID)
				if launchID != 0 && a.testHooks.betweenCleanupStops != nil {
					a.testHooks.betweenCleanupStops(launchID)
				}
				if zapretOwnerID != 0 {
					_ = a.stopZapretIfOwner(context.Background(), zapretOwnerID)
				}
				if launchID != 0 && a.testHooks.afterCleanupUnowned != nil {
					a.testHooks.afterCleanupUnowned(launchID)
				}
			}
			patchRes, err := a.preparePatchedConfig(srv, settings, mode, targetTag, zapretDir, prewarm)
			if err != nil {
				lastErr = err
				lastReason = enginev1.ReasonCode_REASON_CODE_CONFIG_INVALID
			} else {
				spawnAt := a.cfg.now()
				startCfg := CoreStartConfig{
					ConfigJSON:               string(patchRes.ConfigJSON),
					TrimmedTestJSON:          string(patchRes.TrimmedTestJSON),
					RequireSystemDNSFallback: patchRes.RequireSystemDNSFallback,
					ProbePort:                patchRes.Ports.ProbePort,
				}
				stale, lid, ch, phase, opErr := a.stopTestAndStartForGen(opCtx, gen, string(patchRes.TrimmedTestJSON), startCfg)
				if stale {
					return
				}
				launchID = lid
				exitCh = ch
				if opErr != nil {
					switch phase {
					case "stop":
						abortStopErr = opErr
						lastErr = opErr
						lastReason = enginev1.ReasonCode_REASON_CODE_CORE_CRASH
						goto nextAttempt
					case "test":
						lastErr = opErr
						lastReason = ClassifyCoreError(opErr.Error())
					default:
						if opCtx.Err() != nil {
							return
						}
						lastErr = opErr
						lastReason = reasonFromStartError(opErr)
					}
				} else {
					if opCtx.Err() != nil {
						cleanupUnownedLaunch()
						return
					}
					if exitCh != nil {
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
							stopRunnerOnFail = true
							lastErr = zErr
							lastReason = enginev1.ReasonCode_REASON_CODE_CORE_CRASH
							goto nextAttempt
						}
						zapretOwnerID = zOwner
					}
					var overrideBal string
					var overrideApplied bool
					if reapplyBal != "" && reapplyNode != "" {
						var oErr error
						if a.cfg.routing == nil || patchRes.Ports.APIPort <= 0 {
							oErr = fmt.Errorf("routing client unavailable to reapply override")
						} else {
							oErr = a.cfg.routing.OverrideBalancerTarget(opCtx, patchRes.Ports.APIPort, reapplyBal, reapplyNode)
						}
						if oErr != nil {
							if opCtx.Err() != nil {
								cleanupUnownedLaunch()
								return
							}
							stopRunnerOnFail = true
							stopZapretOnFail = mode == enginev1.ConnectionMode_CONNECTION_MODE_HYBRID
							lastErr = oErr
							lastReason = enginev1.ReasonCode_REASON_CODE_CORE_CRASH
							goto nextAttempt
						}
						overrideBal = reapplyBal
						overrideApplied = true
					} else if !isApply && mode != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
						if bal := resolveBalancerForNodeTag(srv, patchRes, targetTag); bal != "" {
							overrideBal = bal
							if a.cfg.routing != nil && patchRes.Ports.APIPort > 0 {
								if oErr := a.cfg.routing.OverrideBalancerTarget(opCtx, patchRes.Ports.APIPort, bal, targetTag); oErr == nil {
									overrideApplied = true
								} else {
									if opCtx.Err() != nil {
										cleanupUnownedLaunch()
										return
									}
									confirmed, safePool, ovErr := a.confirmOrClearBalancerOverride(opCtx, patchRes.Ports.APIPort, bal, targetTag)
									if opCtx.Err() != nil {
										cleanupUnownedLaunch()
										return
									}
									if confirmed {
										overrideApplied = true
									} else if !safePool {
										stopRunnerOnFail = true
										stopZapretOnFail = mode == enginev1.ConnectionMode_CONNECTION_MODE_HYBRID
										lastErr = ovErr
										if lastErr == nil {
											lastErr = oErr
										}
										lastReason = enginev1.ReasonCode_REASON_CODE_CORE_CRASH
										goto nextAttempt
									}
								}
								if opCtx.Err() != nil {
									cleanupUnownedLaunch()
									return
								}
							}
						}
					}
					if opCtx.Err() != nil {
						cleanupUnownedLaunch()
						return
					}
					if a.testHooks.beforePostCoreStarted != nil {
						a.testHooks.beforePostCoreStarted(gen)
					}
					a.post(func(cur *actorState) {
						a.onCoreStarted(cur, gen, launchID, exitCh, zapretOwnerID, srv, mode, targetTag, patchRes, spawnAt, readyAt, isApply, overrideBal, overrideApplied)
					})
					if a.testHooks.afterPostCoreStarted != nil {
						a.testHooks.afterPostCoreStarted(gen)
					}
					return
				}
			}

		nextAttempt:
			doneCh := make(chan bool, 1)
			a.post(func(cur *actorState) {
				if cur.generation != gen || opCtx.Err() != nil {
					if cur.state == StateIdle || cur.state == StateOffline || cur.state == StateSuspended || cur.state == StateStopping || cur.state == StateAttention || cur.state == StateFault {
						cleanupUnownedLaunch()
					}
					doneCh <- true
					return
				}
				if abortStopErr != nil {
					if stopZapretOnFail {
						_ = a.stopZapretIfOwner(context.Background(), zapretOwnerID)
					}
					if isApply {
						cur.consecutiveStartFailures = 0
						a.handleApplyTimeout(cur)
					} else {
						a.failToFaultFromActive(cur, lastReason, abortStopErr.Error())
					}
					doneCh <- true
					return
				}
				if stopRunnerOnFail || (a.cfg.runner != nil && a.cfg.runner.IsRunning()) {
					if stopErr := a.stopRunnerChecked(context.Background()); stopErr != nil {
						if stopZapretOnFail {
							_ = a.stopZapretIfOwner(context.Background(), zapretOwnerID)
						}
						if isApply {
							cur.consecutiveStartFailures = 0
							a.handleApplyTimeout(cur)
						} else {
							a.failToFaultFromActive(cur, enginev1.ReasonCode_REASON_CODE_CORE_CRASH, stopErr.Error())
						}
						doneCh <- true
						return
					}
				}
				if stopZapretOnFail {
					_ = a.stopZapretIfOwner(context.Background(), zapretOwnerID)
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
					if lastReason == enginev1.ReasonCode_REASON_CODE_CONFIG_INVALID &&
						!cur.explicitConnect &&
						a.tryAutoFailoverOnConfigInvalid(cur, lastErr) {
						doneCh <- true
						return
					}
					a.stopActiveCoreAndZapret(cur)
					_, _ = a.transition(cur, EventCoreStartFailed, GuardContext{ConsecutiveFailures: cur.consecutiveStartFailures}, lastReason, lastErr.Error())
					a.resolvePendingConnect(cur, lastErr)
					doneCh <- true
					return
				}
				doneCh <- false
			})

			select {
			case <-opCtx.Done():
				cleanupUnownedLaunch()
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
	launchID uint64,
	exitCh <-chan CoreExitInfo,
	zapretOwnerID uint64,
	srv store.StoredServer,
	mode enginev1.ConnectionMode,
	targetTag string,
	patchRes *patcher.PatchResult,
	spawnAt time.Time,
	readyAt time.Time,
	isApply bool,
	overrideBal string,
	overrideApplied bool,
) {
	if st.generation != gen {
		if st.state == StateIdle || st.state == StateOffline || st.state == StateSuspended || st.state == StateStopping || st.state == StateAttention || st.state == StateFault {
			_, _ = a.stopRunnerIfLaunchID(context.Background(), launchID)
			if zapretOwnerID != 0 {
				_ = a.stopZapretIfOwner(context.Background(), zapretOwnerID)
			}
		}
		return
	}

	effectiveTag := targetTag
	if !isApply {
		if overrideBal != "" {
			if overrideApplied {
				st.overrideActive = true
				st.userPinnedOverride = true
				st.pinnedBalancerTag = overrideBal
				st.pinnedNodeTag = targetTag
				effectiveTag = targetTag
			} else {
				st.overrideActive = false
				st.userPinnedOverride = false
				st.pinnedBalancerTag = ""
				st.pinnedNodeTag = ""
				effectiveTag = overrideBal
			}
		} else {
			st.overrideActive = false
			st.userPinnedOverride = false
			st.pinnedBalancerTag = ""
			st.pinnedNodeTag = ""
			if bal := resolveBalancerForFallbackTag(srv, patchRes, targetTag); bal != "" {
				effectiveTag = bal
			} else {
				effectiveTag = targetTag
			}
		}
	}

	prevActiveBalancer := st.activeBalancerTag
	st.timing.TCoreSpawn = spawnAt
	st.timing.TCoreReady = readyAt
	st.activePatch = patchRes
	if !isApply || st.activeEntryID == "" {
		st.activeEntryID = srv.EntryID
	}
	st.coreOwnerEntryID = srv.EntryID
	st.activeTag = effectiveTag
	st.activeBalancerTag = ""
	if slices.Contains(srv.BalancerTags, effectiveTag) {
		st.activeBalancerTag = effectiveTag
	} else if overrideBal != "" {
		st.activeBalancerTag = overrideBal
	} else if isApply && prevActiveBalancer != "" && slices.Contains(srv.BalancerTags, prevActiveBalancer) {
		st.activeBalancerTag = prevActiveBalancer
	} else if isApply && st.pinnedBalancerTag != "" && slices.Contains(srv.BalancerTags, st.pinnedBalancerTag) {
		st.activeBalancerTag = st.pinnedBalancerTag
	} else if bal := resolveBalancerForNodeTag(srv, patchRes, effectiveTag); bal != "" {
		st.activeBalancerTag = bal
	} else if len(srv.BalancerTags) > 0 {
		st.activeBalancerTag = srv.BalancerTags[0]
	}
	st.mode = mode
	st.connectedSince = a.cfg.now().Unix()
	st.coreExited = exitCh
	st.connectNeedsCandidateSelection = false
	st.connectEntryID = ""
	st.connectTargetTag = ""
	st.zapretStartPending = false
	if st.pendingAutoSwitch != nil && st.pendingAutoSwitch.toEntryID == srv.EntryID {
		st.pendingAutoSwitch.toNodeTag = st.activeTag
	}

	if isApply {
		if _, err := a.transition(st, EventApplySubmitted, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "settings applied, verifying connectivity"); err != nil {
			return
		}
		resetTimer(&st.rollbackTimer, &st.rollbackC, a.cfg.timers.ApplyingRollbackTimeout)
		if err := a.startWatchdogSession(st, WatchdogStartParams{
			EntryID:     srv.EntryID,
			OutboundTag: effectiveTag,
			PoolTags:    poolTagsForTarget(&srv, patchRes, effectiveTag, st.activeBalancerTag, st.pinnedBalancerTag),
			Ports:       patchRes.Ports,
			ProbeAuth:   patchRes.ProbeAuth,
			Profile:     st.settings.GetWatchdogProfile(),
		}); err != nil {
			log.Printf("orchestrator: watchdog start failed: %v", err)
			a.resolvePendingConnect(st, nil)
			a.handleApplyTimeout(st)
			return
		}
		if dbErr := updateServerActiveTag(a.ctx, a.cfg.store, srv.EntryID, st.activeTag); dbErr != nil {
			log.Printf("orchestrator: failed to persist active_outbound_tag on apply: %v", dbErr)
			a.resolvePendingConnect(st, nil)
			a.failToFaultFromActive(st, enginev1.ReasonCode_REASON_CODE_CORE_CRASH, dbErr.Error())
			return
		}
		a.syncWatchdogTelemetry(st)
	} else {
		if wErr := a.startWatchdogSession(st, WatchdogStartParams{
			EntryID:     srv.EntryID,
			OutboundTag: effectiveTag,
			PoolTags:    poolTagsForTarget(&srv, patchRes, effectiveTag, st.activeBalancerTag, st.pinnedBalancerTag),
			Ports:       patchRes.Ports,
			ProbeAuth:   patchRes.ProbeAuth,
			Profile:     st.settings.GetWatchdogProfile(),
		}); wErr != nil {
			log.Printf("orchestrator: watchdog start failed: %v", wErr)
			a.handleOnCoreStartedFailure(st, gen, srv, mode, targetTag, "watchdog start failed: ", wErr)
			return
		}
		if dbErr := updateServerActiveTag(a.ctx, a.cfg.store, srv.EntryID, st.activeTag); dbErr != nil {
			log.Printf("orchestrator: failed to persist active_outbound_tag on start: %v", dbErr)
			a.stopWatchdogSession(st)
			a.handleOnCoreStartedFailure(st, gen, srv, mode, targetTag, "active_outbound_tag write failed: ", dbErr)
			return
		}
		if _, err := a.transition(st, EventCoreStarted, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "core started; running Phase 2"); err != nil {
			a.stopWatchdogSession(st)
			return
		}
	}

	if st.activeEntryID == srv.EntryID {
		_ = markLastUsedServer(a.ctx, a.cfg.store, st.activeSubID, srv.EntryID)
	}
	_ = saveSessionState(a.ctx, a.cfg.store, &persistedSession{
		ActiveSubscriptionID: st.activeSubID,
		ActiveEntryID:        st.activeEntryID,
		ActiveMode:           st.mode,
		Settings:             st.settings,
	}, a.cfg.now())

	a.resolvePendingConnect(st, nil)
	a.beginPhase2(st, gen, isApply, false)
}

func (a *Actor) tryAutoFailoverOnConfigInvalid(st *actorState, lastErr error) bool {
	if st == nil || st.state != StateStarting || st.explicitConnect {
		return false
	}
	now := a.cfg.now()
	prevEntryID := st.activeEntryID
	prevNodeTag := st.activeTag
	if st.attemptedEntries == nil {
		st.attemptedEntries = make(map[string]bool)
	}
	if prevEntryID != "" {
		st.attemptedEntries[prevEntryID] = true
		if st.quarantine != nil {
			_, until, _ := st.quarantine.Quarantine(entryQuarantineKey(prevEntryID), now)
			_ = updateServerQuarantine(a.ctx, a.cfg.store, prevEntryID, until.Unix())
		}
	}

	candidates, err := a.loadCandidateServers(st.activeSubID, "")
	if err != nil {
		return false
	}
	var live []store.StoredServer
	for _, srv := range candidates {
		if st.attemptedEntries[srv.EntryID] {
			continue
		}
		if st.quarantine != nil && st.quarantine.IsQuarantined(entryQuarantineKey(srv.EntryID), now) {
			continue
		}
		live = append(live, srv)
	}
	if len(live) == 0 || len(st.attemptedEntries) >= maxFailoverEntriesPerAttempt {
		return false
	}

	sortCandidateServers(live)
	chosen := live[0]
	st.consecutiveStartFailures = 0
	gen := a.bumpGeneration(st)
	clearStandbyPool(st)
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

	targetTag := pickServerTargetTag(chosen, "")
	st.attemptedEntries[chosen.EntryID] = true
	st.activeEntryID = chosen.EntryID
	st.coreOwnerEntryID = chosen.EntryID
	st.activeTag = targetTag
	st.activeLatencyMs = chosen.LatencyMs
	setPendingAutoSwitch(st, enginev1.WatchdogAutoSwitchKind_WATCHDOG_AUTO_SWITCH_KIND_ENTRY, prevEntryID, chosen.EntryID, prevNodeTag, targetTag, enginev1.ReasonCode_REASON_CODE_CONFIG_INVALID)

	log.Printf("orchestrator: server %s failed with CONFIG_INVALID (%v); quarantined and failing over to %s", prevEntryID, lastErr, chosen.EntryID)
	a.appendDiagnosticTimelineLocked(st, enginev1.ReasonCode_REASON_CODE_CONFIG_INVALID, fmt.Sprintf("quarantined %s (%v); failing over to %s", prevEntryID, lastErr, chosen.EntryID))
	a.launchStartWorker(st, gen, chosen, st.mode, targetTag, false)
	return true
}

func (a *Actor) resolvePendingConnect(st *actorState, err error) {
	if st.pendingConnectResp != nil {
		st.pendingConnectResp <- connectOutcome{status: a.buildStatus(st), err: err}
		st.pendingConnectResp = nil
	}
}

func (a *Actor) ensureWatchdogMonitoring(st *actorState, isAfterNetSwap bool) error {
	if a.cfg.watchdog == nil || st.watchdogActive || st.mode == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
		return nil
	}
	if st.activePatch == nil || a.cfg.runner == nil || !a.cfg.runner.IsRunning() {
		return fmt.Errorf("watchdog cannot start without active tunnel")
	}
	if wErr := a.startWatchdogSession(st, WatchdogStartParams{
		EntryID:     a.sessionEntryID(st),
		OutboundTag: st.activeTag,
		PoolTags:    a.poolTagsForState(st, st.activeTag),
		Ports:       st.activePatch.Ports,
		ProbeAuth:   st.activePatch.ProbeAuth,
		Profile:     st.settings.GetWatchdogProfile(),
	}); wErr != nil {
		return wErr
	}
	if isAfterNetSwap {
		a.notifyWatchdogNetChanged(st)
	}
	return nil
}

func (a *Actor) beginPhase2(st *actorState, gen uint64, isAfterApply, isAfterNetSwap bool) {
	cancelFn(&st.phase2Cancel)
	resetTimer(&st.phase2Timer, &st.phase2C, a.cfg.timers.Phase2VerifyTimeout)
	st.fromNetSwap = isAfterNetSwap
	st.phase2AttemptID++
	attemptID := st.phase2AttemptID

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
			a.handlePhase2Result(cur, gen, attemptID, Phase2Outcome{
				Passed:     false,
				ReasonCode: failReason,
				Detail:     failDetail,
			})
		})
		return
	}
	if st.mode == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET && a.cfg.zapret != nil && (st.zapretStartPending || !a.hasActiveZapretForMode(st.mode)) {
		a.post(func(cur *actorState) {
			a.handlePhase2Result(cur, gen, attemptID, Phase2Outcome{
				Passed:     false,
				ReasonCode: enginev1.ReasonCode_REASON_CODE_CORE_CRASH,
				Detail:     "zapret is not running",
			})
		})
		return
	}

	wasWatchdogActive := st.watchdogActive
	if wErr := a.ensureWatchdogMonitoring(st, isAfterNetSwap); wErr != nil {
		log.Printf("orchestrator: watchdog start failed in beginPhase2: %v", wErr)
		a.post(func(cur *actorState) {
			a.handlePhase2Result(cur, gen, attemptID, Phase2Outcome{
				Passed:     false,
				ReasonCode: enginev1.ReasonCode_REASON_CODE_CORE_CRASH,
				Detail:     "watchdog start failed: " + wErr.Error(),
			})
		})
		return
	}
	if !wasWatchdogActive && st.watchdogActive {
		a.syncWatchdogTelemetry(st)
	}
	a.resolvePendingConnect(st, nil)

	a.checkZapretStrategy(st)
	verifier := a.cfg.phase2
	if verifier == nil || (st.mode == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET && st.activePatch == nil) {
		a.post(func(cur *actorState) {
			a.handlePhase2Result(cur, gen, attemptID, Phase2Outcome{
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
		EntryID:        a.sessionEntryID(st),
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
		if deadline, ok := pCtx.Deadline(); (ok && !time.Now().Before(deadline)) || errors.Is(pCtx.Err(), context.DeadlineExceeded) {
			outcome = Phase2Outcome{
				Passed:     false,
				ReasonCode: enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT,
				Detail:     "phase 2 verification timeout",
			}
		}
		a.post(func(cur *actorState) {
			a.handlePhase2Result(cur, gen, attemptID, outcome)
		})
	}()
}

// ReportPhase2Result delivers an external Phase 2 verification outcome to the actor.
func (a *Actor) ReportPhase2Result(ctx context.Context, outcome Phase2Outcome) error {
	return a.do(ctx, func(st *actorState) {
		a.handlePhase2Result(st, st.generation, st.phase2AttemptID, outcome)
	})
}

func (a *Actor) handlePhase2Result(st *actorState, gen, attemptID uint64, outcome Phase2Outcome) {
	if st.generation != gen || st.phase2AttemptID != attemptID {
		return
	}
	if st.state != StateConnectedUnverified && st.state != StateVerifying {
		return
	}
	stopTimer(&st.phase2Timer, &st.phase2C)
	cancelFn(&st.phase2Cancel)
	st.phase2AttemptID++

	if outcome.Passed {
		if wErr := a.ensureWatchdogMonitoring(st, st.fromNetSwap); wErr != nil {
			log.Printf("orchestrator: watchdog monitoring inactive on Phase 2 pass: %v", wErr)
			a.handlePhase2Result(st, gen, st.phase2AttemptID, Phase2Outcome{
				Passed:     false,
				ReasonCode: enginev1.ReasonCode_REASON_CODE_CORE_CRASH,
				Detail:     "watchdog start failed: " + wErr.Error(),
			})
			return
		}
		a.resolvePendingConnect(st, nil)
		stopTimer(&st.rollbackTimer, &st.rollbackC)
		st.fromApplying = false
		st.fromNetSwap = false
		st.prevWorkingOverrideActive = false
		st.prevWorkingUserPinned = false
		st.prevWorkingPinnedBalancer = ""
		st.prevWorkingPinnedNode = ""
		st.consecutiveStartFailures = 0
		st.lastCoreCrashReason = enginev1.ReasonCode_REASON_CODE_UNSPECIFIED
		st.lastCoreCrashDetail = ""
		st.attemptedEntries = nil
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
		verifyDetail := "phase 2 verified"
		st.lastDegradedNodeTag = ""
		if st.pendingAutoSwitch != nil {
			sw := &enginev1.WatchdogAutoSwitch{
				SwitchedAtUnixMs: a.cfg.now().UnixMilli(),
				Kind:             st.pendingAutoSwitch.kind,
				FromEntryId:      st.pendingAutoSwitch.fromEntryID,
				ToEntryId:        st.pendingAutoSwitch.toEntryID,
				FromNodeTag:      st.pendingAutoSwitch.fromNodeTag,
				ToNodeTag:        st.pendingAutoSwitch.toNodeTag,
				ReasonCode:       st.pendingAutoSwitch.reasonCode,
			}
			st.lastAutoSwitch = sw
			st.pendingAutoSwitch = nil
			verifyDetail = formatAutoSwitchTimelineSummary(sw)
		}
		if _, err := a.transition(st, EventPhase2Passed, GuardContext{}, nextReason, verifyDetail); err != nil {
			return
		}
		a.armDriftTimer(st)
		ownerID := a.sessionEntryID(st)
		if a.cfg.subStore != nil && ownerID != "" {
			nowUnix := a.cfg.now().Unix()
			if st.network.FingerprintID != "" {
				_ = a.cfg.subStore.UpsertLastGoodCache(a.ctx, store.LastGoodEntry{
					EntryID:        ownerID,
					NetFingerprint: st.network.FingerprintID,
					LatencyMs:      st.activeLatencyMs,
					VerifiedAtUnix: nowUnix,
				})
			}
			if st.exitIP != "" || st.exitCountryCode != "" {
				_ = a.cfg.subStore.UpsertGeoCache(a.ctx, store.GeoCacheEntry{
					EntryID:       ownerID,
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
			a.stopActiveCoreAndZapret(st)
			_, _ = a.transition(st, EventCoreStartFailed, GuardContext{ConsecutiveFailures: st.consecutiveStartFailures}, reason, detail)
			a.resolvePendingConnect(st, fmt.Errorf("%s", detail))
			return
		}
		// Retry verification if below fault threshold.
		retryToken := st.phase2AttemptID
		go func(retryGen, token uint64, netSwap bool) {
			select {
			case <-a.ctx.Done():
				return
			case <-time.After(15 * time.Millisecond):
			}
			a.post(func(cur *actorState) {
				if cur.generation == retryGen && cur.state == StateVerifying && cur.phase2AttemptID == token {
					a.beginPhase2(cur, retryGen, false, netSwap)
				}
			})
		}(gen, retryToken, st.fromNetSwap)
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
	a.bumpGeneration(st)
	clearStandbyPool(st)
	st.pendingAutoSwitch = nil
	st.fromApplying = false
	st.fromNetSwap = false
	st.zapretStartPending = false
	st.consecutiveStartFailures = 0
	wasClearedRPC := st.clearOverrideRPCDone
	st.clearOverrideRPCDone = false
	st.overrideInFlight = false
	st.lastCoreCrashReason = enginev1.ReasonCode_REASON_CODE_UNSPECIFIED
	st.lastCoreCrashDetail = ""
	stopTimer(&st.phase2Timer, &st.phase2C)
	stopTimer(&st.failoverTimer, &st.failoverC)
	stopTimer(&st.driftTimer, &st.driftC)
	cancelFn(&st.opCancel)
	cancelFn(&st.phase2Cancel)

	prevModeBeforeRollback := st.mode
	prevActiveBalancer := st.activeBalancerTag
	if st.prevWorkingSettings != nil {
		st.settings = cloneSettings(st.prevWorkingSettings)
		if st.prevWorkingMode != enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED {
			st.mode = st.prevWorkingMode
		}
		if st.mode == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
			st.activeEntryID = ""
			st.activeTag = ""
			st.overrideActive = false
			st.userPinnedOverride = false
			st.pinnedBalancerTag = ""
			st.pinnedNodeTag = ""
			st.activeBalancerTag = ""
		} else {
			if st.prevWorkingEntryID != "" {
				st.activeEntryID = st.prevWorkingEntryID
			}
			if st.prevWorkingTag != "" {
				st.activeTag = st.prevWorkingTag
			}
			st.overrideActive = st.prevWorkingOverrideActive
			st.userPinnedOverride = st.prevWorkingUserPinned
			st.pinnedBalancerTag = st.prevWorkingPinnedBalancer
			st.pinnedNodeTag = st.prevWorkingPinnedNode
		}
		st.prevWorkingOverrideActive = false
		st.prevWorkingUserPinned = false
		st.prevWorkingPinnedBalancer = ""
		st.prevWorkingPinnedNode = ""
		_ = saveSessionState(a.ctx, a.cfg.store, &persistedSession{
			ActiveSubscriptionID: st.activeSubID,
			ActiveEntryID:        st.activeEntryID,
			ActiveMode:           st.mode,
			Settings:             st.settings,
		}, a.cfg.now())
	}
	if wasClearedRPC && st.mode != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
		poolTag := st.activeBalancerTag
		if poolTag == "" {
			poolTag = st.pinnedBalancerTag
		}
		if poolTag == "" {
			poolTag = prevActiveBalancer
		}
		if poolTag == "" && a.cfg.subStore != nil && st.activeEntryID != "" {
			if srv, sErr := a.cfg.subStore.GetServer(a.ctx, st.activeEntryID); sErr == nil {
				poolTag = resolveBalancerTagForServer(*srv, st.activePatch, st.activeTag)
			}
		}
		st.overrideActive = false
		st.userPinnedOverride = false
		st.pinnedBalancerTag = ""
		st.pinnedNodeTag = ""
		if poolTag != "" {
			st.activeTag = poolTag
			st.prevWorkingTag = poolTag
		}
	}

	// Restart core with restored settings if possible, then transition Rollback -> Verifying (TR-15).
	st.coreExited = nil
	st.activePatch = nil
	st.coreOwnerEntryID = ""
	a.stopWatchdogSession(st)
	stopErr := a.stopRunnerChecked(context.Background())

	restarted := false
	var rollbackDBErr error
	var zapretErr error
	if stopErr != nil {
		if st.mode == enginev1.ConnectionMode_CONNECTION_MODE_VPN && prevModeBeforeRollback != enginev1.ConnectionMode_CONNECTION_MODE_VPN {
			_ = a.stopZapretAll(context.Background())
		}
	} else if st.mode == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
		if a.cfg.zapret != nil {
			if _, zErr := a.startZapretOwned(a.ctx, enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil); zErr != nil {
				zapretErr = zErr
				_ = a.stopZapretAll(context.Background())
			}
		}
	} else {
		if st.mode == enginev1.ConnectionMode_CONNECTION_MODE_VPN && prevModeBeforeRollback != enginev1.ConnectionMode_CONNECTION_MODE_VPN {
			_ = a.stopZapretAll(context.Background())
		}
		if a.cfg.subStore != nil && st.activeEntryID != "" {
			if srv, err := a.cfg.subStore.GetServer(a.ctx, st.activeEntryID); err == nil {
				if patchRes, pErr := a.preparePatchedConfig(*srv, st.settings, st.mode, st.activeTag, a.cfg.zapretDir, a.cfg.prewarm); pErr == nil {
					if exitCh, rErr := a.testAndStartRunner(a.ctx, string(patchRes.TrimmedTestJSON), CoreStartConfig{
						ConfigJSON:               string(patchRes.ConfigJSON),
						TrimmedTestJSON:          string(patchRes.TrimmedTestJSON),
						RequireSystemDNSFallback: patchRes.RequireSystemDNSFallback,
						ProbePort:                patchRes.Ports.ProbePort,
					}); rErr == nil {
						st.activePatch = patchRes
						st.coreExited = exitCh
						st.coreOwnerEntryID = st.activeEntryID
						switch {
						case slices.Contains(srv.BalancerTags, st.activeTag):
							st.activeBalancerTag = st.activeTag
						case st.pinnedBalancerTag != "" && slices.Contains(srv.BalancerTags, st.pinnedBalancerTag):
							st.activeBalancerTag = st.pinnedBalancerTag
						case prevActiveBalancer != "" && slices.Contains(srv.BalancerTags, prevActiveBalancer):
							st.activeBalancerTag = prevActiveBalancer
						default:
							if bal := resolveBalancerForNodeTag(*srv, patchRes, st.activeTag); bal != "" {
								st.activeBalancerTag = bal
							} else if len(srv.BalancerTags) > 0 {
								st.activeBalancerTag = srv.BalancerTags[0]
							} else {
								st.activeBalancerTag = ""
							}
						}
						restarted = true
					}
				}
			}
		}
		if restarted && st.overrideActive && st.pinnedBalancerTag != "" && st.pinnedNodeTag != "" && a.cfg.routing != nil && st.activePatch != nil && st.activePatch.Ports.APIPort > 0 {
			ovCtx, ovCancel := context.WithTimeout(a.ctx, 300*time.Millisecond)
			oErr := a.cfg.routing.OverrideBalancerTarget(ovCtx, st.activePatch.Ports.APIPort, st.pinnedBalancerTag, st.pinnedNodeTag)
			ovCancel()
			if oErr != nil {
				log.Printf("orchestrator: rollback OverrideBalancerTarget failed: %v", oErr)
				chkCtx, chkCancel := context.WithTimeout(a.ctx, 300*time.Millisecond)
				confirmed, safePool, chkErr := a.confirmOrClearBalancerOverride(chkCtx, st.activePatch.Ports.APIPort, st.pinnedBalancerTag, st.pinnedNodeTag)
				chkCancel()
				switch {
				case confirmed:
					if st.activeEntryID != "" && st.activeTag != "" {
						if dbErr := updateServerActiveTag(a.ctx, a.cfg.store, st.activeEntryID, st.activeTag); dbErr != nil {
							rollbackDBErr = dbErr
						}
					}
				case safePool:
					st.overrideActive = false
					st.userPinnedOverride = false
					st.pinnedBalancerTag = ""
					st.pinnedNodeTag = ""
					if st.activeBalancerTag != "" {
						st.activeTag = st.activeBalancerTag
						if dbErr := updateServerActiveTag(a.ctx, a.cfg.store, st.activeEntryID, st.activeTag); dbErr != nil {
							rollbackDBErr = dbErr
						}
					}
				default:
					if repErr := a.replaceCoreUnpinnedOnRollback(st, prevActiveBalancer); repErr != nil {
						restarted = false
						rollbackDBErr = repErr
						if rollbackDBErr == nil {
							rollbackDBErr = chkErr
						}
					} else if st.activeEntryID != "" && st.activeTag != "" {
						if dbErr := updateServerActiveTag(a.ctx, a.cfg.store, st.activeEntryID, st.activeTag); dbErr != nil {
							rollbackDBErr = dbErr
						}
					}
				}
			} else if st.activeEntryID != "" && st.activeTag != "" {
				if dbErr := updateServerActiveTag(a.ctx, a.cfg.store, st.activeEntryID, st.activeTag); dbErr != nil {
					rollbackDBErr = dbErr
				}
			}
		} else if restarted && st.activeEntryID != "" && st.activeTag != "" {
			if dbErr := updateServerActiveTag(a.ctx, a.cfg.store, st.activeEntryID, st.activeTag); dbErr != nil {
				rollbackDBErr = dbErr
			}
		}
		if restarted && rollbackDBErr == nil && st.mode == enginev1.ConnectionMode_CONNECTION_MODE_HYBRID && a.cfg.zapret != nil && st.activePatch != nil {
			if _, zErr := a.startZapretOwned(a.ctx, enginev1.ConnectionMode_CONNECTION_MODE_HYBRID, st.activePatch); zErr != nil {
				zapretErr = zErr
				restarted = false
				st.coreExited = nil
				st.activePatch = nil
				st.coreOwnerEntryID = ""
				if sErr := a.stopRunnerChecked(context.Background()); sErr != nil {
					stopErr = sErr
				}
				_ = a.stopZapretAll(context.Background())
			}
		}
	}

	if stopErr != nil {
		a.failToFaultFromActive(st, enginev1.ReasonCode_REASON_CODE_CORE_CRASH, stopErr.Error())
		return
	}
	if rollbackDBErr != nil {
		a.failToFaultFromActive(st, enginev1.ReasonCode_REASON_CODE_CORE_CRASH, rollbackDBErr.Error())
		return
	}
	if zapretErr != nil {
		a.failToFaultFromActive(st, enginev1.ReasonCode_REASON_CODE_CORE_CRASH, zapretErr.Error())
		return
	}
	if _, err := a.transition(st, EventRollbackRestored, GuardContext{}, enginev1.ReasonCode_REASON_CODE_ROLLBACK_APPLIED, "restored previous working config"); err != nil {
		return
	}
	if restarted && a.cfg.watchdog != nil && st.activePatch != nil {
		if wErr := a.startWatchdogSession(st, WatchdogStartParams{
			EntryID:     a.sessionEntryID(st),
			OutboundTag: st.activeTag,
			PoolTags:    a.poolTagsForState(st, st.activeTag),
			Ports:       st.activePatch.Ports,
			ProbeAuth:   st.activePatch.ProbeAuth,
			Profile:     st.settings.GetWatchdogProfile(),
		}); wErr != nil {
			log.Printf("orchestrator: watchdog start failed after rollback: %v", wErr)
			st.phase2AttemptID++
			a.handlePhase2Result(st, st.generation, st.phase2AttemptID, Phase2Outcome{
				Passed:     false,
				ReasonCode: enginev1.ReasonCode_REASON_CODE_CORE_CRASH,
				Detail:     "watchdog start failed: " + wErr.Error(),
			})
			return
		}
		a.syncWatchdogTelemetry(st)
	}
	a.beginPhase2(st, st.generation, false, false)
}

func (a *Actor) handleCoreExited(st *actorState, info CoreExitInfo) {
	a.stopWatchdogSession(st)
	clearStandbyPool(st)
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
			a.stopActiveCoreAndZapret(st)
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

func (a *Actor) stopActiveCoreAndZapret(st *actorState) {
	a.bumpGeneration(st)
	stopTransientTimersAndWorkers(st)
	clearStandbyPool(st)
	st.coreExited = nil
	st.activePatch = nil
	st.coreOwnerEntryID = ""
	st.clearOverrideRPCDone = false
	st.overrideInFlight = false
	st.watchdogEpochInvalidated = false
	st.connectEntryID = ""
	st.connectTargetTag = ""
	st.connectNeedsCandidateSelection = false
	st.zapretStartPending = false
	st.disconnectPending = false
	st.pendingAutoSwitch = nil
	st.lastDegradedNodeTag = ""
	a.stopWatchdogSession(st)
	_ = a.stopRunner(context.Background())
	_ = a.stopZapretAll(context.Background())
}

func (a *Actor) confirmOrClearBalancerOverride(ctx context.Context, apiPort int, balancerTag, targetTag string) (confirmed bool, safePool bool, err error) {
	if a.cfg.routing == nil || apiPort <= 0 || balancerTag == "" {
		return false, false, fmt.Errorf("routing client unavailable")
	}
	info, gErr := a.cfg.routing.GetBalancerInfo(ctx, apiPort, balancerTag)
	if ctx.Err() != nil {
		return false, false, ctx.Err()
	}
	if gErr == nil && info != nil {
		if info.OverrideTarget == targetTag {
			return true, false, nil
		}
		if info.OverrideTarget == "" {
			return false, true, nil
		}
	}
	cErr := a.cfg.routing.OverrideBalancerTarget(ctx, apiPort, balancerTag, "")
	if ctx.Err() != nil {
		return false, false, ctx.Err()
	}
	if cErr == nil {
		return false, true, nil
	}
	return false, false, cErr
}

func (a *Actor) replaceCoreUnpinnedOnRollback(st *actorState, prevActiveBalancer string) error {
	st.coreExited = nil
	st.activePatch = nil
	if stopErr := a.stopRunnerChecked(context.Background()); stopErr != nil {
		return stopErr
	}
	poolTag := st.activeBalancerTag
	if poolTag == "" {
		poolTag = prevActiveBalancer
	}
	if poolTag == "" {
		poolTag = st.pinnedBalancerTag
	}
	st.overrideActive = false
	st.userPinnedOverride = false
	st.pinnedBalancerTag = ""
	st.pinnedNodeTag = ""
	if a.cfg.subStore == nil || st.activeEntryID == "" {
		return fmt.Errorf("missing server to replace core on rollback")
	}
	srv, err := a.cfg.subStore.GetServer(a.ctx, st.activeEntryID)
	if err != nil {
		return err
	}
	if poolTag == "" {
		poolTag = resolveBalancerTagForServer(*srv, nil, st.activeTag)
	}
	if poolTag != "" {
		st.activeBalancerTag = poolTag
		st.activeTag = poolTag
	}
	patchRes, pErr := a.preparePatchedConfig(*srv, st.settings, st.mode, st.activeTag, a.cfg.zapretDir, a.cfg.prewarm)
	if pErr != nil {
		return pErr
	}
	exitCh, err := a.testAndStartRunner(a.ctx, string(patchRes.TrimmedTestJSON), CoreStartConfig{
		ConfigJSON:               string(patchRes.ConfigJSON),
		TrimmedTestJSON:          string(patchRes.TrimmedTestJSON),
		RequireSystemDNSFallback: patchRes.RequireSystemDNSFallback,
		ProbePort:                patchRes.Ports.ProbePort,
	})
	if err != nil {
		return err
	}
	st.activePatch = patchRes
	st.coreExited = exitCh
	st.coreOwnerEntryID = st.activeEntryID
	if st.activeBalancerTag == "" {
		if bal := resolveBalancerTagForServer(*srv, patchRes, st.activeTag); bal != "" {
			st.activeBalancerTag = bal
			st.activeTag = bal
		}
	}
	return nil
}

func (a *Actor) handleOnCoreStartedFailure(
	st *actorState,
	gen uint64,
	srv store.StoredServer,
	mode enginev1.ConnectionMode,
	targetTag string,
	detailPrefix string,
	cause error,
) {
	stopErr := a.stopRunnerChecked(context.Background())
	if mode == enginev1.ConnectionMode_CONNECTION_MODE_HYBRID {
		_ = a.stopZapretAll(context.Background())
	}
	st.coreExited = nil
	st.activePatch = nil
	st.coreOwnerEntryID = ""
	if stopErr != nil {
		a.failToFaultFromActive(st, enginev1.ReasonCode_REASON_CODE_CORE_CRASH, stopErr.Error())
		return
	}
	st.consecutiveStartFailures++
	threshold := a.cfg.timers.ConsecutiveStartFailuresForFault
	if threshold <= 0 {
		threshold = 3
	}
	if st.consecutiveStartFailures >= threshold {
		_, _ = a.transition(st, EventCoreStartFailed, GuardContext{ConsecutiveFailures: st.consecutiveStartFailures}, enginev1.ReasonCode_REASON_CODE_CORE_CRASH, detailPrefix+cause.Error())
		a.resolvePendingConnect(st, cause)
		return
	}
	go func(retryGen uint64) {
		select {
		case <-a.ctx.Done():
			return
		case <-time.After(10 * time.Millisecond):
		}
		a.post(func(cur *actorState) {
			if cur.generation == retryGen && cur.state == StateStarting {
				a.launchStartWorker(cur, retryGen, srv, mode, targetTag, false)
			}
		})
	}(gen)
}

func (a *Actor) handleDisconnect(st *actorState, reply chan<- connectOutcome) {
	cancelFn(&st.pingCancel)
	if st.state == StateIdle {
		if a.hasActiveOrUnconfirmedCore() || a.hasActiveZapret() {
			a.stopWatchdogSession(st)
			var stopErr error
			if a.hasActiveOrUnconfirmedCore() {
				stopErr = a.stopRunnerChecked(context.Background())
			}
			zapretErr := a.stopZapretAll(context.Background())
			if err := combineStopErrors(stopErr, zapretErr); err != nil {
				reply <- connectOutcome{status: a.buildStatus(st), err: err}
				return
			}
			st.coreExited = nil
			st.activePatch = nil
		}
		reply <- connectOutcome{status: a.buildStatus(st)}
		return
	}
	if st.state == StateAttention || st.state == StateFault {
		if a.hasActiveOrUnconfirmedCore() || a.hasActiveZapret() {
			a.stopWatchdogSession(st)
			var stopErr error
			if a.hasActiveOrUnconfirmedCore() {
				stopErr = a.stopRunnerChecked(context.Background())
			}
			zapretErr := a.stopZapretAll(context.Background())
			if err := combineStopErrors(stopErr, zapretErr); err != nil {
				reply <- connectOutcome{status: a.buildStatus(st), err: err}
				return
			}
		}
		a.stopActiveCoreAndZapret(st)
		_, _ = a.transition(st, EventUserResetOrReconnect, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "disconnect cleared terminal state")
		st.consecutiveStartFailures = 0
		st.lastCoreCrashReason = enginev1.ReasonCode_REASON_CODE_UNSPECIFIED
		st.lastCoreCrashDetail = ""
		st.attemptedEntries = nil
		st.pendingAutoSwitch = nil
		st.lastAutoSwitch = nil
		reply <- connectOutcome{status: a.buildStatus(st)}
		return
	}

	gen := a.bumpGeneration(st)
	stopTransientTimersAndWorkers(st)
	st.disconnectPending = true
	if st.state != StateStopping {
		if _, err := a.transition(st, EventDisconnect, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "stopping core"); err != nil {
			st.disconnectPending = false
			reply <- connectOutcome{status: a.buildStatus(st), err: err}
			return
		}
	}

	a.stopWatchdogSession(st)
	stopErr := a.stopRunnerChecked(context.Background())
	zapretErr := a.stopZapretAll(context.Background())
	if err := combineStopErrors(stopErr, zapretErr); err != nil {
		a.resolvePendingConnect(st, context.Canceled)
		reply <- connectOutcome{status: a.buildStatus(st), err: err}
		return
	}
	st.coreExited = nil
	st.activePatch = nil

	resetEntryID, resetTag := computeDisconnectResetTarget(st)
	finishDisconnect := func(cur *actorState) {
		a.finalizeDisconnectedState(cur, resetEntryID, resetTag)
		a.resolvePendingConnect(cur, context.Canceled)
		reply <- connectOutcome{status: a.buildStatus(cur)}
	}

	if a.cfg.store != nil && resetEntryID != "" && resetTag != "" {
		if dbErr := updateServerActiveTag(a.ctx, a.cfg.store, resetEntryID, resetTag); dbErr != nil {
			attempts := a.tagPersistRetryLimit()
			if attempts <= 1 {
				a.resolvePendingConnect(st, context.Canceled)
				reply <- connectOutcome{status: a.buildStatus(st), err: dbErr}
				return
			}
			entryID := resetEntryID
			go func(lastErr error) {
				for i := 1; i < attempts; i++ {
					select {
					case <-a.ctx.Done():
						reply <- connectOutcome{err: ErrActorClosed}
						return
					case <-time.After(10 * time.Millisecond):
					}
					type retryRes struct {
						stale bool
						done  bool
						err   error
					}
					res, callErr := callActor(a, a.ctx, func(cur *actorState) retryRes {
						if cur.generation != gen || cur.state != StateStopping {
							reply <- connectOutcome{status: a.buildStatus(cur), err: context.Canceled}
							return retryRes{stale: true}
						}
						if wErr := updateServerActiveTag(a.ctx, a.cfg.store, entryID, resetTag); wErr != nil {
							if i+1 < attempts {
								return retryRes{err: wErr}
							}
							a.resolvePendingConnect(cur, context.Canceled)
							reply <- connectOutcome{status: a.buildStatus(cur), err: wErr}
							return retryRes{done: true, err: wErr}
						}
						finishDisconnect(cur)
						return retryRes{done: true}
					})
					if callErr != nil {
						reply <- connectOutcome{err: callErr}
						return
					}
					if res.stale || res.done {
						return
					}
					lastErr = res.err
				}
				reply <- connectOutcome{err: lastErr}
			}(dbErr)
			return
		}
	}

	finishDisconnect(st)
}

func computeDisconnectResetTarget(st *actorState) (string, string) {
	resetEntryID := st.coreOwnerEntryID
	if resetEntryID == "" {
		resetEntryID = st.activeEntryID
	}
	resetTag := st.pinnedBalancerTag
	if resetTag == "" {
		resetTag = st.activeBalancerTag
	}
	return resetEntryID, resetTag
}

func (a *Actor) finalizeDisconnectedState(cur *actorState, resetEntryID, resetTag string) {
	if resetTag != "" && (cur.activeEntryID == "" || cur.activeEntryID == resetEntryID) {
		cur.activeTag = resetTag
	} else if cur.activeEntryID != "" && cur.activeEntryID != resetEntryID && a.cfg.subStore != nil {
		if selSrv, sErr := a.cfg.subStore.GetServer(a.ctx, cur.activeEntryID); sErr == nil {
			cur.activeTag = pickServerTargetTag(*selSrv, "")
		}
	}
	cur.coreOwnerEntryID = ""
	cur.overrideActive = false
	cur.userPinnedOverride = false
	cur.pinnedNodeTag = ""
	cur.pinnedBalancerTag = ""
	cur.activeBalancerTag = ""
	cur.clearOverrideRPCDone = false
	cur.overrideInFlight = false
	cur.watchdogEpochInvalidated = false
	cur.connectEntryID = ""
	cur.connectTargetTag = ""
	cur.connectNeedsCandidateSelection = false
	cur.zapretStartPending = false
	cur.disconnectPending = false
	if cur.flapGuard != nil {
		cur.flapGuard.Reset()
	}
	if cur.backoff != nil {
		cur.backoff.Reset()
	}
	_, _ = a.transition(cur, EventCoreStopped, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "core stopped")
	cur.consecutiveStartFailures = 0
	cur.clearTagPersistFailures = 0
	cur.lastCoreCrashReason = enginev1.ReasonCode_REASON_CODE_UNSPECIFIED
	cur.lastCoreCrashDetail = ""
	cur.attemptedEntries = nil
	cur.pendingAutoSwitch = nil
	cur.lastAutoSwitch = nil
	cur.lastDegradedNodeTag = ""
	clearStandbyPool(cur)
}
