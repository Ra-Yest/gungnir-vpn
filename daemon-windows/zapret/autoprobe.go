//go:build windows

package zapret

import (
	"context"
	"errors"
	"fmt"
	"os"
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
	if m.closed || !m.monitoring || m.activeDone != nil {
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
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	m.activeOpID, m.activeStop, m.activeDone = id, cancel, done
	m.probeWG.Add(1)
	go func() {
		defer m.probeWG.Done()
		defer cancel()
		m.runAutoProbe(ctx, id, catalog, strategies, done, checkFirst)
	}()
	return id
}

// Probe the live process in place: launching a second winws would interfere
// with traffic and invalidate the result. Ignore stale results after a restart.
func (m *Manager) needsSelection(ctx context.Context, catalog *StrategyCatalog) bool {
	m.mu.Lock()
	cmd, id := m.cmd, m.state.ActiveStrategyID
	args := append([]string(nil), m.lastArgs...)
	m.mu.Unlock()
	if cmd == nil {
		return true
	}
	step, cancel := context.WithTimeout(ctx, defaultProbeStepTimeout)
	defer cancel()
	var res StrategyProbeResult
	var err error
	switch {
	case m.cfg.StrategyProber != nil:
		res, err = m.cfg.StrategyProber(step, id, args)
	case m.cfg.TargetsProber != nil:
		res, err = m.cfg.TargetsProber.ProbeTargets(step, m.cfg.ZapretDir)
	case m.cfg.DirectProber != nil:
		res.Passed, err = m.cfg.DirectProber.ProbeDirectInternet(step)
	default:
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.catalog != catalog || m.state.ActiveStrategyID != id || (m.cmd != nil && m.cmd != cmd) || m.stopping {
		return false
	}
	return m.cmd == nil || err != nil || !res.Passed
}

func (m *Manager) runAutoProbe(ctx context.Context, opID string, startCatalog *StrategyCatalog, strategies []StrategySpec, done chan struct{}, checkFirst bool) {
	defer close(done)
	defer func() {
		m.probeMu.Lock()
		if m.activeOpID == opID {
			m.activeOpID = ""
			m.activeStop = nil
			m.activeDone = nil
		}
		m.probeMu.Unlock()
	}()

	if checkFirst && (!m.needsSelection(ctx, startCatalog) || ctx.Err() != nil) {
		return
	}
	if checkFirst || m.IsRunning() {
		_ = m.stopProcess(context.Background())
		defer func() {
			// A user cancellation restores the session, a disconnect must not.
			m.probeMu.Lock()
			restore := m.monitoring && !m.closed
			m.probeMu.Unlock()
			if restore {
				_ = m.startWinws(context.Background())
			}
		}()
	}

	total := uint32(len(strategies))
	var bestID string
	bestScore := -1
	bestLatency := int64(1<<62 - 1)

	for idx, spec := range strategies {
		if idx > 0 && m.cfg.StrategyProber == nil {
			if settle := m.probeSettleDelay(); settle > 0 {
				timer := time.NewTimer(settle)
				select {
				case <-ctx.Done():
					timer.Stop()
					m.publishProbeCancelled(opID, uint32(idx+1), total, spec, 0)
					return
				case <-timer.C:
				}
			}
		}

		stepIndex := uint32(idx + 1)
		if ctx.Err() != nil {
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

		if ctx.Err() != nil {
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
			if score > bestScore || (score == bestScore && elapsedMs < bestLatency) {
				bestScore = score
				bestLatency = elapsedMs
				bestID = spec.ID
			}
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

		if ctx.Err() != nil {
			m.publishProbeCancelled(opID, stepIndex, total, spec, elapsedMs)
			return
		}

		// Commit winning strategy to state and disk BEFORE publishing the terminal
		// finished=true event so subscribers immediately reading GetZapretStatus see it (WIRE-3).
		// Skip publishing a stale bestID if the catalog changed or was rotated mid-probe.
		if isLast {
			m.syncCatalogIfNeeded()
			if bestID != "" && ctx.Err() == nil {
				m.mu.Lock()
				if m.catalog == startCatalog {
					if _, ok := m.catalog.Lookup(bestID); ok {
						m.state.ActiveStrategyID = bestID
						m.state.LastError = ""
						_ = m.saveStateLocked()
					}
				}
				m.mu.Unlock()
			}
		}

		m.publishProbeStep(opID, stepIndex, total, spec, status, detail, elapsedMs, isLast, false)

		if isLast {
			break
		}
	}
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
