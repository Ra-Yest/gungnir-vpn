package orchestrator

import (
	"context"
	"fmt"
	"net/netip"
	"net/url"
	"strings"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/netwatch"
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

func (a *Actor) haltActiveSession(st *actorState) {
	stopTransientTimersAndWorkers(st)
	st.generation++
	st.watchdogActive = false
	if a.cfg.watchdog != nil {
		a.cfg.watchdog.OnTunnelStopped()
	}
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
		_, err := a.transition(st, EventOsSuspend, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "OS suspended")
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
		st.attemptedEntries = nil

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
		stopTransientTimersAndWorkers(st)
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

		targetMode := st.mode
		if prev.GetDefaultMode() != normalized.GetDefaultMode() || targetMode == enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED {
			targetMode = normalized.GetDefaultMode()
		}

		if targetMode == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
			st.mode = enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET
			st.activeEntryID = ""
			st.activeTag = ""
			a.launchZapretApplyWorker(st, gen)
			return settingsRes{saved: cloneSettings(st.settings), hotApplied: true}
		}

		if prevMode != enginev1.ConnectionMode_CONNECTION_MODE_VPN && targetMode == enginev1.ConnectionMode_CONNECTION_MODE_VPN && a.cfg.zapret != nil {
			_ = a.cfg.zapret.Stop(context.Background())
		}
		st.mode = targetMode

		if srv == nil {
			if candidates, cErr := a.loadCandidateServers(st.activeSubID, ""); cErr == nil && len(candidates) > 0 {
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
			a.launchStartWorker(st, gen, *srv, targetMode, st.activeTag, true)
		} else if prevMode != targetMode {
			a.handleApplyTimeout(st)
			return settingsRes{saved: cloneSettings(st.settings), hotApplied: false}
		} else {
			// No active Xray server: submit immediately and verify.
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
