package orchestrator

import (
	"fmt"
	"slices"
	"strings"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
	"google.golang.org/protobuf/proto"
)

type pendingAutoSwitchState struct {
	kind        enginev1.WatchdogAutoSwitchKind
	fromEntryID string
	toEntryID   string
	fromNodeTag string
	toNodeTag   string
	reasonCode  enginev1.ReasonCode
}

func setPendingAutoSwitch(
	st *actorState,
	kind enginev1.WatchdogAutoSwitchKind,
	fromEntryID, toEntryID, fromNodeTag, toNodeTag string,
	reason enginev1.ReasonCode,
) {
	if st == nil {
		return
	}
	if st.pendingAutoSwitch != nil {
		if st.pendingAutoSwitch.fromEntryID != "" {
			fromEntryID = st.pendingAutoSwitch.fromEntryID
		}
		if st.pendingAutoSwitch.fromNodeTag != "" {
			fromNodeTag = st.pendingAutoSwitch.fromNodeTag
		}
		if reason == enginev1.ReasonCode_REASON_CODE_UNSPECIFIED && st.pendingAutoSwitch.reasonCode != enginev1.ReasonCode_REASON_CODE_UNSPECIFIED {
			reason = st.pendingAutoSwitch.reasonCode
		}
	}
	st.pendingAutoSwitch = &pendingAutoSwitchState{
		kind:        kind,
		fromEntryID: fromEntryID,
		toEntryID:   toEntryID,
		fromNodeTag: fromNodeTag,
		toNodeTag:   toNodeTag,
		reasonCode:  reason,
	}
}

func formatTimelineNodeID(tag string) string {
	return subscription.FormatTimelineNodeID(tag)
}

func formatWatchdogIPCNodeTag(tag string) string {
	return subscription.FormatIPCNodeTag(tag)
}

func formatAutoSwitchTimelineSummary(sw *enginev1.WatchdogAutoSwitch) string {
	if sw == nil {
		return "phase 2 verified"
	}
	reasonSuffix := ""
	if sw.GetReasonCode() != enginev1.ReasonCode_REASON_CODE_UNSPECIFIED {
		reasonSuffix = " (" + sw.GetReasonCode().String() + ")"
	}
	switch sw.GetKind() {
	case enginev1.WatchdogAutoSwitchKind_WATCHDOG_AUTO_SWITCH_KIND_NODE:
		fromID := formatTimelineNodeID(sw.GetFromNodeTag())
		toID := formatTimelineNodeID(sw.GetToNodeTag())
		return fmt.Sprintf("watchdog auto-switched node: %s -> %s%s", fromID, toID, reasonSuffix)
	case enginev1.WatchdogAutoSwitchKind_WATCHDOG_AUTO_SWITCH_KIND_ENTRY:
		fromID := sw.GetFromEntryId()
		if fromID == "" {
			fromID = "unknown"
		}
		toID := sw.GetToEntryId()
		if toID == "" {
			toID = "unknown"
		}
		return fmt.Sprintf("watchdog auto-switched server: %s -> %s%s", fromID, toID, reasonSuffix)
	default:
		return "phase 2 verified"
	}
}

func isWatchdogTelemetryState(s State) bool {
	switch s {
	case StateConnectedUnverified,
		StateConnectedVerified,
		StateDegraded,
		StateApplying,
		StateRollback,
		StateVerifying,
		StateSwitching:
		return true
	default:
		return false
	}
}

func isStandbyTimelineState(s State) bool {
	return s == StateConnectedVerified || s == StateConnectedUnverified || s == StateDegraded
}

func effectivePowerProfile(profile enginev1.WatchdogPowerProfile) enginev1.WatchdogPowerProfile {
	if profile == enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO {
		return enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO
	}
	return enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL
}

func cloneWatchdogStatus(w *enginev1.WatchdogStatus) *enginev1.WatchdogStatus {
	if w == nil {
		return nil
	}
	cp, _ := proto.Clone(w).(*enginev1.WatchdogStatus)
	return cp
}

func standbyUnavailableReasonLabel(reason enginev1.WatchdogStandbyUnavailableReason) string {
	switch reason {
	case enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_INACTIVE:
		return "inactive"
	case enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_ZAPRET_MODE:
		return "zapret mode"
	case enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_POOL:
		return "no pool"
	case enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSUPPORTED_STRATEGY:
		return "unsupported strategy"
	case enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_ROUTING_UNAVAILABLE:
		return "routing unavailable"
	case enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_NOT_READY:
		return "not ready"
	case enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_EXPIRED:
		return "expired"
	case enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_OVERRIDE_CLEARING:
		return "override clearing"
	case enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_QUARANTINED:
		return "quarantined"
	case enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_ELIGIBLE_TARGET:
		return "no eligible target"
	default:
		return ""
	}
}

func (a *Actor) buildWatchdogStatus(st *actorState, now time.Time) *enginev1.WatchdogStatus {
	if st == nil {
		return &enginev1.WatchdogStatus{
			StandbyUnavailableReason: enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_INACTIVE,
		}
	}

	telemetryState := isWatchdogTelemetryState(st.state) && st.mode != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET
	active := st.watchdogActive && telemetryState

	out := &enginev1.WatchdogStatus{
		Active: active,
	}

	if active {
		currentTag := st.activeTag
		if st.pinnedNodeTag != "" {
			currentTag = st.pinnedNodeTag
		}
		out.CurrentNodeTag = formatWatchdogIPCNodeTag(currentTag)
		if a.cfg.wd != nil {
			rt := a.cfg.wd.RuntimeStatus()
			if rt.Active {
				out.EffectiveProfile = rt.EffectiveProfile
				out.ThresholdsSource = rt.ThresholdsSource.ToProto()
				out.ThresholdsError = rt.ThresholdsError
			} else {
				out.EffectiveProfile = effectivePowerProfile(st.settings.GetWatchdogProfile())
				out.ThresholdsSource = enginev1.WatchdogThresholdsSource_WATCHDOG_THRESHOLDS_SOURCE_BUILTIN
			}
		} else {
			out.EffectiveProfile = effectivePowerProfile(st.settings.GetWatchdogProfile())
			out.ThresholdsSource = enginev1.WatchdogThresholdsSource_WATCHDOG_THRESHOLDS_SOURCE_BUILTIN
		}
	}

	ownerID := a.sessionEntryID(st)
	if telemetryState && ownerID != "" && st.quarantine != nil {
		out.QuarantinedNodesCount = uint32(st.quarantine.CountActivePrefix("node:"+ownerID+":", now))
	}

	if st.lastAutoSwitch != nil && st.mode != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET &&
		(telemetryState || st.state == StateFailover || st.state == StateQuarantine) {
		if cp, ok := proto.Clone(st.lastAutoSwitch).(*enginev1.WatchdogAutoSwitch); ok {
			cp.FromNodeTag = formatWatchdogIPCNodeTag(cp.GetFromNodeTag())
			cp.ToNodeTag = formatWatchdogIPCNodeTag(cp.GetToNodeTag())
			out.LastAutoSwitch = cp
		}
	}

	tag, ttlMs, updatedMs, expiresMs, reason := a.evaluateStandbyStatus(st, now)
	out.StandbyNodeTag = formatWatchdogIPCNodeTag(tag)
	out.StandbyTtlMs = ttlMs
	out.StandbyUpdatedAtUnixMs = updatedMs
	out.StandbyExpiresAtUnixMs = expiresMs
	out.StandbyUnavailableReason = reason
	out.Zapret = a.buildZapretWatchdogStatus(st, now)
	return out
}

func (a *Actor) buildZapretWatchdogStatus(st *actorState, now time.Time) *enginev1.ZapretWatchdogStatus {
	if st == nil || a.cfg.zapret == nil ||
		(st.mode != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET && st.mode != enginev1.ConnectionMode_CONNECTION_MODE_HYBRID) {
		return nil
	}
	telemetryActive := isWatchdogTelemetryState(st.state)
	if provider, ok := a.cfg.zapret.(interface {
		WatchdogStatus(time.Time) *enginev1.ZapretWatchdogStatus
	}); ok {
		zw := provider.WatchdogStatus(now)
		if zw == nil {
			return nil
		}
		cp, _ := proto.Clone(zw).(*enginev1.ZapretWatchdogStatus)
		if cp == nil {
			return nil
		}
		cp.Active = telemetryActive && cp.GetActive()
		if !telemetryActive {
			if len(cp.GetReserves()) == 0 {
				cp.ReserveUnavailableReason = enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_INACTIVE
			}
			cp.NextHealthCheckUnixMs = 0
		} else if !st.nextZapretCheckAt.IsZero() {
			cp.NextHealthCheckUnixMs = st.nextZapretCheckAt.UnixMilli()
		}
		return cp
	}
	stProto := a.cfg.zapret.Status(a.ctx)
	if stProto == nil {
		return nil
	}
	reason := enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_NOT_READY
	if !telemetryActive {
		reason = enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_INACTIVE
	}
	out := &enginev1.ZapretWatchdogStatus{
		Active:                   telemetryActive && stProto.GetRunning(),
		ActiveStrategyId:         stProto.GetActiveStrategyId(),
		ReserveUnavailableReason: reason,
	}
	if out.Active && !st.nextZapretCheckAt.IsZero() {
		out.NextHealthCheckUnixMs = st.nextZapretCheckAt.UnixMilli()
	}
	return out
}

func formatZapretSwitchTimelineSummary(sw *enginev1.ZapretSwitchRecord) string {
	if sw == nil {
		return ""
	}
	fromID := sw.GetFromStrategyId()
	if fromID == "" {
		fromID = "none"
	}
	toID := sw.GetToStrategyId()
	if toID == "" {
		toID = "none"
	}
	reason := sw.GetReason()
	suffix := ""
	if reason != "" {
		suffix = " (" + reason + ")"
	}
	switch sw.GetKind() {
	case enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_ACTIVATED:
		return fmt.Sprintf("zapret reserve activated: %s -> %s%s", fromID, toID, suffix)
	case enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_AUTO_PROBE_SELECTED:
		return fmt.Sprintf("zapret strategy selected: %s -> %s%s", fromID, toID, suffix)
	case enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_MANUAL_SELECTED:
		return fmt.Sprintf("zapret strategy set manually: %s -> %s%s", fromID, toID, suffix)
	default:
		return fmt.Sprintf("zapret strategy updated: %s -> %s%s", fromID, toID, suffix)
	}
}

func (a *Actor) updateZapretTimelineLocked(st *actorState, wd *enginev1.WatchdogStatus) {
	if st == nil || wd == nil || wd.GetZapret() == nil {
		return
	}
	sw := wd.GetZapret().GetLastSwitch()
	if sw == nil || sw.GetTimestampUnixMs() <= 0 || sw.GetTimestampUnixMs() <= st.lastZapretSwitchAt {
		return
	}
	st.lastZapretSwitchAt = sw.GetTimestampUnixMs()
	if summary := formatZapretSwitchTimelineSummary(sw); summary != "" {
		a.appendDiagnosticTimelineLocked(st, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, summary)
	}
}

func zapretWatchdogTelemetryEqual(a, b *enginev1.ZapretWatchdogStatus) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	ca, _ := proto.Clone(a).(*enginev1.ZapretWatchdogStatus)
	cb, _ := proto.Clone(b).(*enginev1.ZapretWatchdogStatus)
	ca.NextHealthCheckUnixMs = 0
	cb.NextHealthCheckUnixMs = 0
	return proto.Equal(ca, cb)
}

func (a *Actor) evaluateStandbyStatus(
	st *actorState,
	now time.Time,
) (tag string, ttlMs, updatedAtMs, expiresAtMs int64, reason enginev1.WatchdogStandbyUnavailableReason) {
	if st == nil {
		return "", 0, 0, 0, enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_INACTIVE
	}
	if st.mode == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
		return "", 0, 0, 0, enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_ZAPRET_MODE
	}
	if !isWatchdogTelemetryState(st.state) {
		return "", 0, 0, 0, enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_INACTIVE
	}
	if !isStandbyTimelineState(st.state) {
		return "", 0, 0, 0, enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_NOT_READY
	}
	if a.cfg.routing == nil || st.activePatch == nil || st.activePatch.Ports.APIPort <= 0 ||
		a.cfg.runner == nil || !a.cfg.runner.IsRunning() || a.stopUnconfirmed.Load() {
		return "", 0, 0, 0, enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_ROUTING_UNAVAILABLE
	}

	ownerID := a.sessionEntryID(st)
	if a.cfg.subStore == nil || ownerID == "" {
		return "", 0, 0, 0, enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_POOL
	}
	srv, err := a.cfg.subStore.GetServer(a.ctx, ownerID)
	if err != nil || srv == nil || len(srv.Nodes) <= 1 {
		return "", 0, 0, 0, enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_POOL
	}

	activeBal := activeBalancerTagForState(st, srv)
	selectors, hasBalancer := balancerSelectorForState(st, srv)
	if activeBal == "" || !hasBalancer || len(selectors) == 0 {
		return "", 0, 0, 0, enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_POOL
	}

	currentTag := st.pinnedNodeTag
	if currentTag == "" {
		currentTag = st.activeTag
	}

	ttl := a.effectiveStandbyTTL(st)
	ttlMs = ttl.Milliseconds()

	sb := st.standbyPool
	hasMatchingStandby := sb != nil && sb.entryID == ownerID && sb.balancerTag == activeBal && len(sb.targets) > 0
	standbyFresh := hasMatchingStandby && isStandbyTimestampFresh(now, sb.updatedAt, ttl)

	// In automatic pool mode, activeTag holds the balancer tag rather than a node tag.
	// When the fresh observation resolves to a single PrincipleTarget (mirroring
	// resolvePoolNodeFromBalancerInfo / resolveUniquePrincipleTarget in failover.go),
	// that target is the active node itself rather than an eligible standby alternative.
	resolvedActive := ""
	if st.pinnedNodeTag == "" && !st.overrideActive && len(st.driftedTargets) == 0 && standbyFresh {
		resolvedActive = resolveUniquePrincipleTarget(
			srv,
			activeBal,
			srv.BalancerTags,
			balancerProxyFallbackTag(srv, st.activePatch, activeBal),
			sb.targets,
		)
	}

	matchedPoolNodes := 0
	hasQuarantinedCandidate := false
	candidates := make([]string, 0, len(srv.Nodes))
	validPoolNodes := make(map[string]bool, len(srv.Nodes))
	for _, n := range srv.Nodes {
		nodeTag := strings.TrimSpace(n.Tag)
		if nodeTag == "" || isServerBalancerTag(st, srv, nodeTag) {
			continue
		}
		if !matchesBalancerSelector(nodeTag, selectors) {
			continue
		}
		matchedPoolNodes++
		validPoolNodes[nodeTag] = true
		if nodeTag == currentTag || (resolvedActive != "" && nodeTag == resolvedActive) {
			continue
		}
		if st.quarantine != nil && st.quarantine.IsQuarantined(nodeQuarantineKey(ownerID, nodeTag), now) {
			hasQuarantinedCandidate = true
			continue
		}
		if st.driftedTargets[nodeTag] {
			continue
		}
		candidates = append(candidates, nodeTag)
	}
	if matchedPoolNodes <= 1 {
		return "", 0, 0, 0, enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_POOL
	}
	if balancerStrategyType(st, srv, activeBal) == "random" {
		return "", 0, 0, 0, enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSUPPORTED_STRATEGY
	}

	if st.clearOverrideRPCDone || st.clearOverrideToken != 0 {
		return "", ttlMs, 0, 0, enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_OVERRIDE_CLEARING
	}
	minCandidates := 1
	if resolvedActive == "" && len(st.driftedTargets) == 0 && isServerBalancerTag(st, srv, currentTag) {
		minCandidates = 2
	}
	if len(candidates) < minCandidates {
		if hasQuarantinedCandidate {
			return "", ttlMs, 0, 0, enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_QUARANTINED
		}
		return "", ttlMs, 0, 0, enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_ELIGIBLE_TARGET
	}

	if !hasMatchingStandby {
		return "", ttlMs, 0, 0, enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_NOT_READY
	}

	updatedAtMs = sb.updatedAt.UnixMilli()
	expiresAtMs = sb.updatedAt.Add(ttl).UnixMilli()
	if !standbyFresh {
		return "", ttlMs, updatedAtMs, expiresAtMs, enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_EXPIRED
	}

	for _, target := range sb.targets {
		if !st.driftedTargets[target] && slices.Contains(candidates, target) {
			return target, ttlMs, updatedAtMs, expiresAtMs, enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_UNSPECIFIED
		}
	}

	for _, target := range sb.targets {
		if validPoolNodes[target] && target != currentTag && (resolvedActive == "" || target != resolvedActive) &&
			st.quarantine != nil && st.quarantine.IsQuarantined(nodeQuarantineKey(ownerID, target), now) {
			return "", ttlMs, updatedAtMs, expiresAtMs, enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_QUARANTINED
		}
	}
	return "", ttlMs, updatedAtMs, expiresAtMs, enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_ELIGIBLE_TARGET
}

func (a *Actor) updateStandbyTimelineLocked(st *actorState, wd *enginev1.WatchdogStatus) {
	if st == nil || wd == nil {
		return
	}
	if !isStandbyTimelineState(st.state) || st.mode == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
		st.lastTimelineStandbyTag = ""
		return
	}
	prev := st.lastTimelineStandbyTag
	curr := wd.GetStandbyNodeTag()
	if prev == curr {
		return
	}
	st.lastTimelineStandbyTag = curr
	prevID := formatTimelineNodeID(prev)
	currID := formatTimelineNodeID(curr)
	switch {
	case prev == "" && curr != "":
		a.appendDiagnosticTimelineLocked(st, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "watchdog standby ready: "+currID)
	case prev != "" && curr != "":
		a.appendDiagnosticTimelineLocked(st, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, fmt.Sprintf("watchdog standby changed: %s -> %s", prevID, currID))
	case prev != "" && curr == "":
		label := standbyUnavailableReasonLabel(wd.GetStandbyUnavailableReason())
		summary := "watchdog standby lost: " + prevID
		if label != "" {
			summary += " (" + label + ")"
		}
		a.appendDiagnosticTimelineLocked(st, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, summary)
	}
}

func (a *Actor) recordPublishedWatchdogLocked(st *actorState, wd *enginev1.WatchdogStatus) {
	if st == nil {
		return
	}
	st.lastPublishedWatchdog = cloneWatchdogStatus(wd)
	if wd != nil && wd.GetStandbyNodeTag() != "" && wd.GetStandbyUpdatedAtUnixMs() > 0 {
		st.lastStandbyEmitAt = time.UnixMilli(wd.GetStandbyUpdatedAtUnixMs())
	} else {
		st.lastStandbyEmitAt = time.Time{}
	}
}

func (a *Actor) shouldEmitWatchdogTelemetry(st *actorState, wd *enginev1.WatchdogStatus, now time.Time) bool {
	if st == nil || wd == nil {
		return false
	}
	prev := st.lastPublishedWatchdog
	if prev == nil {
		return true
	}
	if prev.GetActive() != wd.GetActive() ||
		prev.GetCurrentNodeTag() != wd.GetCurrentNodeTag() ||
		prev.GetEffectiveProfile() != wd.GetEffectiveProfile() ||
		prev.GetThresholdsSource() != wd.GetThresholdsSource() ||
		prev.GetThresholdsError() != wd.GetThresholdsError() ||
		prev.GetStandbyNodeTag() != wd.GetStandbyNodeTag() ||
		prev.GetStandbyTtlMs() != wd.GetStandbyTtlMs() ||
		prev.GetStandbyUnavailableReason() != wd.GetStandbyUnavailableReason() ||
		prev.GetQuarantinedNodesCount() != wd.GetQuarantinedNodesCount() ||
		!proto.Equal(prev.GetLastAutoSwitch(), wd.GetLastAutoSwitch()) ||
		!zapretWatchdogTelemetryEqual(prev.GetZapret(), wd.GetZapret()) {
		return true
	}
	if wd.GetStandbyNodeTag() != "" && wd.GetStandbyUpdatedAtUnixMs() > 0 && wd.GetStandbyTtlMs() > 0 {
		if prev.GetStandbyUpdatedAtUnixMs() != wd.GetStandbyUpdatedAtUnixMs() {
			ttl := time.Duration(wd.GetStandbyTtlMs()) * time.Millisecond
			if st.lastStandbyEmitAt.IsZero() || !now.Before(st.lastStandbyEmitAt.Add(ttl/2)) {
				return true
			}
		}
	}
	return false
}

func (a *Actor) syncWatchdogTelemetry(st *actorState) {
	if st == nil {
		return
	}
	now := a.cfg.now()
	statusSnap := a.buildStatusWithNow(st, now)
	wd := statusSnap.GetWatchdog()
	a.updateStandbyTimelineLocked(st, wd)
	a.updateZapretTimelineLocked(st, wd)
	if !a.shouldEmitWatchdogTelemetry(st, wd, now) {
		return
	}
	a.recordPublishedWatchdogLocked(st, wd)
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
}
