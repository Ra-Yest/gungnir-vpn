package orchestrator

import (
	"context"
	"fmt"
	"log"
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
	st.attemptedEntries = make(map[string]bool)
	st.explicitConnect = strings.TrimSpace(req.GetEntryId()) != ""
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
	sortCandidateServers(candidates)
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
			st.attemptedEntries[targetSrv.EntryID] = true
			st.pendingConnectResp = reply
			a.launchStartWorker(st, gen, *targetSrv, mode, st.activeTag, false)
			return
		}
	}

	// TR-02: Idle -> Probing (no_last_good).
	prevCompleted, prevTotal := st.probeCompleted, st.probeTotal
	st.probeCompleted = 0
	st.probeTotal = uint32(len(candidates))
	if _, tErr := a.transition(st, EventConnect, GuardContext{HasLastGood: false}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "probing servers via pingBatch"); tErr != nil {
		st.probeCompleted = prevCompleted
		st.probeTotal = prevTotal
		reply <- connectOutcome{status: a.buildStatus(st), err: tErr}
		return
	}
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
	pingURL := a.cfg.pingURL

	go func() {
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
		probeOpID := fmt.Sprintf("connect-probe-%d", gen)
		emitProbeCancelled := func() {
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
			if opCtx.Err() != nil {
				emitProbeCancelled()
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
				emitProbeCancelled()
				return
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

			prog := completed
			a.post(func(cur *actorState) {
				if cur.generation == gen && cur.state == StateProbing {
					cur.probeCompleted = prog
				}
			})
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

		a.post(func(cur *actorState) {
			if cur.generation != gen || cur.state != StateProbing {
				return
			}
			log.Printf("orchestrator: probing finished total=%d chosen=%s delay=%dms", total, chosen.EntryID, chosenDelay)
			if _, err := a.transition(cur, EventCandidateSelected, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "selected server "+chosen.EntryID); err != nil {
				return
			}
			if cur.attemptedEntries == nil {
				cur.attemptedEntries = make(map[string]bool)
			}
			cur.attemptedEntries[chosen.EntryID] = true
			cur.activeEntryID = chosen.EntryID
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
			if err := a.cfg.zapret.StartForMode(opCtx, enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil); err != nil {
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

	go func() {
		threshold := a.cfg.timers.ConsecutiveStartFailuresForFault
		var lastErr error
		var lastReason = enginev1.ReasonCode_REASON_CODE_CORE_CRASH

		for attempt := 0; attempt < threshold; attempt++ {
			if opCtx.Err() != nil {
				return
			}

			patchRes, err := a.preparePatchedConfig(srv, settings, mode, targetTag, zapretDir, prewarm)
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
						ProbePort:                patchRes.Ports.ProbePort,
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

func (a *Actor) tryAutoFailoverOnConfigInvalid(st *actorState, lastErr error) bool {
	if st == nil || st.state != StateStarting || st.explicitConnect {
		return false
	}
	now := a.cfg.now()
	prevEntryID := st.activeEntryID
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
	st.generation++
	gen := st.generation
	st.lastCoreCrashReason = enginev1.ReasonCode_REASON_CODE_UNSPECIFIED
	st.lastCoreCrashDetail = ""
	st.overrideActive = false
	st.pinnedNodeTag = ""
	st.pinnedBalancerTag = ""
	st.activeBalancerTag = ""
	if len(chosen.BalancerTags) > 0 {
		st.activeBalancerTag = chosen.BalancerTags[0]
	}

	targetTag := pickServerTargetTag(chosen, "")
	st.attemptedEntries[chosen.EntryID] = true
	st.activeEntryID = chosen.EntryID
	st.activeTag = targetTag
	st.activeLatencyMs = chosen.LatencyMs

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
			a.stopActiveCoreAndZapret(st)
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

	prevModeBeforeRollback := st.mode
	if st.prevWorkingSettings != nil {
		st.settings = cloneSettings(st.prevWorkingSettings)
		if st.prevWorkingMode != enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED {
			st.mode = st.prevWorkingMode
		}
		if st.mode == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
			st.activeEntryID = ""
			st.activeTag = ""
		} else {
			if st.prevWorkingEntryID != "" {
				st.activeEntryID = st.prevWorkingEntryID
			}
			if st.prevWorkingTag != "" {
				st.activeTag = st.prevWorkingTag
			}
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
	if st.mode == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
		if a.cfg.zapret != nil {
			_ = a.cfg.zapret.StartForMode(a.ctx, enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil)
		}
	} else {
		if st.mode == enginev1.ConnectionMode_CONNECTION_MODE_VPN && prevModeBeforeRollback != enginev1.ConnectionMode_CONNECTION_MODE_VPN && a.cfg.zapret != nil {
			_ = a.cfg.zapret.Stop(context.Background())
		}
		if a.cfg.subStore != nil && st.activeEntryID != "" {
			if srv, err := a.cfg.subStore.GetServer(a.ctx, st.activeEntryID); err == nil {
				if patchRes, pErr := a.preparePatchedConfig(*srv, st.settings, st.mode, st.activeTag, a.cfg.zapretDir, a.cfg.prewarm); pErr == nil {
					if tErr := a.cfg.adapter.TestXray(a.ctx, string(patchRes.TrimmedTestJSON)); tErr == nil {
						if rErr := a.cfg.runner.Start(a.ctx, CoreStartConfig{
							ConfigJSON:               string(patchRes.ConfigJSON),
							TrimmedTestJSON:          string(patchRes.TrimmedTestJSON),
							RequireSystemDNSFallback: patchRes.RequireSystemDNSFallback,
							ProbePort:                patchRes.Ports.ProbePort,
						}); rErr == nil {
							st.activePatch = patchRes
							st.coreExited = a.cfg.runner.Exited()
							restarted = true
						}
					}
				}
			}
		}
		if restarted && st.mode == enginev1.ConnectionMode_CONNECTION_MODE_HYBRID && a.cfg.zapret != nil && st.activePatch != nil {
			_ = a.cfg.zapret.StartForMode(a.ctx, enginev1.ConnectionMode_CONNECTION_MODE_HYBRID, st.activePatch)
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
	st.generation++
	stopTransientTimersAndWorkers(st)
	st.coreExited = nil
	st.activePatch = nil
	st.watchdogActive = false
	if a.cfg.watchdog != nil {
		a.cfg.watchdog.OnTunnelStopped()
	}
	if a.cfg.runner != nil {
		_ = a.cfg.runner.Stop(context.Background())
	}
	if a.cfg.zapret != nil {
		_ = a.cfg.zapret.Stop(context.Background())
	}
}

func (a *Actor) handleDisconnect(st *actorState, reply chan<- connectOutcome) {
	if st.state == StateIdle {
		if a.cfg.runner != nil && a.cfg.runner.IsRunning() {
			a.stopActiveCoreAndZapret(st)
		}
		reply <- connectOutcome{status: a.buildStatus(st)}
		return
	}
	if st.state == StateAttention || st.state == StateFault {
		a.stopActiveCoreAndZapret(st)
		_, _ = a.transition(st, EventUserResetOrReconnect, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "disconnect cleared terminal state")
		st.consecutiveStartFailures = 0
		st.lastCoreCrashReason = enginev1.ReasonCode_REASON_CODE_UNSPECIFIED
		st.lastCoreCrashDetail = ""
		st.attemptedEntries = nil
		reply <- connectOutcome{status: a.buildStatus(st)}
		return
	}

	st.generation++
	stopTransientTimersAndWorkers(st)
	st.coreExited = nil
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
	st.attemptedEntries = nil
	a.resolvePendingConnect(st, context.Canceled)
	reply <- connectOutcome{status: a.buildStatus(st)}
}
