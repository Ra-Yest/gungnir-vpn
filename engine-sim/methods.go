package enginesim

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"time"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

const (
	rpcCodeInvalidRequest = -32600
	rpcCodeMethodNotFound = -32601
	rpcCodeInvalidParams  = -32602
	rpcCodeInternalError  = -32603
	rpcCodeUnauthorized   = -32001
	rpcCodeNotFound       = -32004
)

// SessionContext carries per-connection state for RPC dispatch.
type SessionContext struct {
	HelloCalled  bool
	SessionToken string
}

// HandleLine parses a single JSON-RPC 2.0 request line and returns the encoded JSON-RPC response bytes.
func (s *Simulator) HandleLine(line []byte, sess *SessionContext) []byte {
	req, err := rpc.ParseRequest(line)
	if err != nil {
		code := int64(rpcCodeInvalidRequest)
		if errors.Is(err, rpc.ErrUnknownMethod) {
			code = rpcCodeMethodNotFound
		}
		return mustEncodeError("error", code, err.Error(), nil, "")
	}

	if sess == nil {
		sess = &SessionContext{}
	}

	if req.Method != rpc.MethodHello {
		if s.requireSessionToken && (!sess.HelloCalled || req.SessionToken != sess.SessionToken) {
			return mustEncodeError(req.ID, rpcCodeUnauthorized, "missing or invalid sessionToken", nil, "")
		}
		if req.SessionToken != "" && sess.SessionToken != "" && req.SessionToken != sess.SessionToken {
			return mustEncodeError(req.ID, rpcCodeUnauthorized, "sessionToken mismatch", nil, "")
		}
	}

	result, rpcErr := s.dispatch(req, sess)
	if rpcErr != nil {
		return mustEncodeError(req.ID, rpcErr.Code, rpcErr.Message, rpcErr.ReasonCode, rpcErr.Details)
	}
	encoded, err := rpc.EncodeResponse(req.ID, result)
	if err != nil {
		return mustEncodeError(req.ID, rpcCodeInternalError, err.Error(), nil, "")
	}
	return encoded
}

func mustEncodeError(id string, code int64, message string, reasonCode *string, details string) []byte {
	if id == "" || len(id) > 128 {
		id = "error"
	}
	b, err := rpc.EncodeError(id, code, message, reasonCode, details)
	if err != nil {
		return []byte(`{"jsonrpc":"2.0","id":"error","error":{"code":-32603,"message":"internal encode error"}}`)
	}
	return b
}

func (s *Simulator) dispatch(req rpc.RpcRequest, sess *SessionContext) (any, *rpc.RpcError) {
	switch req.Method {
	case rpc.MethodHello:
		return s.handleHello(req, sess)
	case rpc.MethodStateSnapshot:
		return s.handleStateSnapshot(req)
	case rpc.MethodSubscriptionAdd:
		return s.handleSubscriptionAdd(req)
	case rpc.MethodSubscriptionRefresh:
		return s.handleSubscriptionRefresh(req)
	case rpc.MethodSubscriptionList:
		return s.handleSubscriptionList(req)
	case rpc.MethodServerSelect:
		return s.handleServerSelect(req)
	case rpc.MethodConnect:
		return s.handleConnect(req)
	case rpc.MethodDisconnect:
		return s.handleDisconnect(req)
	case rpc.MethodSettingsGet:
		return s.handleSettingsGet(req)
	case rpc.MethodSettingsSet:
		return s.handleSettingsSet(req)
	case rpc.MethodSpeedSparkline:
		return s.handleSpeedSparkline(req)
	case rpc.MethodTimelineList:
		return s.handleTimelineList(req)
	case rpc.MethodRouteTest:
		return s.handleRouteTest(req)
	case rpc.MethodNetReset:
		return s.handleNetReset(req)
	case rpc.MethodDiscordClearCache:
		return s.handleDiscordClearCache(req)
	case rpc.MethodDiagnosticsExport:
		return s.handleDiagnosticsExport(req)
	default:
		return nil, &rpc.RpcError{Code: rpcCodeMethodNotFound, Message: fmt.Sprintf("unknown method %q", req.Method)}
	}
}

func (s *Simulator) handleHello(req rpc.RpcRequest, sess *SessionContext) (rpc.HelloResponse, *rpc.RpcError) {
	params, err := rpc.DecodeParams[rpc.HelloRequest](req)
	if err != nil {
		return rpc.HelloResponse{}, invalidParams(err.Error())
	}
	if params.Protocol < 0 {
		return rpc.HelloResponse{}, invalidParams("protocol must be >= 1")
	}

	s.mu.Lock()
	s.nextSubID++
	token := fmt.Sprintf("sim-session-%04d", s.nextSubID)
	s.mu.Unlock()

	sess.HelloCalled = true
	sess.SessionToken = token

	return rpc.HelloResponse{
		Protocol:      rpc.ProtocolVersion,
		EngineVersion: EngineVersion,
		XrayVersion:   SimulatedXrayVersion,
		Features: []string{
			"engine-sim",
			"scenario-replay",
			"zapret-user-lists",
			"age-x25519",
		},
		SessionToken: token,
	}, nil
}

func (s *Simulator) handleStateSnapshot(req rpc.RpcRequest) (rpc.StateSnapshot, *rpc.RpcError) {
	if _, err := rpc.DecodeParams[rpc.EmptyParams](req); err != nil {
		return rpc.StateSnapshot{}, invalidParams(err.Error())
	}
	return s.Snapshot(), nil
}

func (s *Simulator) handleSubscriptionAdd(req rpc.RpcRequest) (rpc.SubscriptionAddResponse, *rpc.RpcError) {
	params, err := rpc.DecodeParams[rpc.SubscriptionAddRequest](req)
	if err != nil {
		return rpc.SubscriptionAddResponse{}, invalidParams(err.Error())
	}
	trimmedURL := strings.TrimSpace(params.URL)
	if trimmedURL == "" || len(trimmedURL) > 2048 {
		return rpc.SubscriptionAddResponse{}, invalidParams("url must be 1..2048 characters")
	}
	if err := validateSubscriptionURL(trimmedURL); err != nil {
		return rpc.SubscriptionAddResponse{}, invalidParams(err.Error())
	}
	if len(params.AgeSecretKey) > 512 {
		return rpc.SubscriptionAddResponse{}, invalidParams("ageSecretKey exceeds 512 characters")
	}

	sum := sha256.Sum256([]byte(trimmedURL))
	shortHash := hex.EncodeToString(sum[:4])
	subID := "sub-" + shortHash
	entryID := "entry-" + shortHash + "-01"

	s.mu.Lock()
	defer s.mu.Unlock()

	for _, existing := range s.subscriptions {
		if existing.ID == subID {
			return rpc.SubscriptionAddResponse{Subscription: cloneSubscription(existing)}, nil
		}
	}

	now := s.nowFunc()
	lat := int64(38)
	days := int64(30)
	sub := rpc.Subscription{
		ID:                  subID,
		Title:               fmt.Sprintf("Sim Sub %s", shortHash[:4]),
		UpdateIntervalHours: 12,
		LastUpdatedAtUnix:   &now,
		UserInfo: &rpc.UserInfo{
			UploadBytes:    0,
			DownloadBytes:  1048576,
			TotalBytes:     107374182400,
			ExpireUnix:     now + 30*86400,
			DaysRemaining:  &days,
			ServerDateUnix: &now,
		},
		RoutingEnabled: true,
		Entries: []rpc.ServerEntry{
			{
				ID:             entryID,
				SubscriptionID: subID,
				Kind:           rpc.ServerEntryKindSingle,
				Remarks:        "Helsinki-Sim",
				CountryFlag:    "🇫🇮",
				CountryCode:    "FI",
				Protocol:       "vless",
				Transport:      "xhttp",
				LatencyMs:      &lat,
				ActiveNodeTag:  "fi-hel-sim",
			},
		},
	}
	s.subscriptions = append(s.subscriptions, sub)
	if s.snapshot.ActiveSubscriptionID == nil {
		s.snapshot.ActiveSubscriptionID = &subID
		s.snapshot.ActiveEntryID = &entryID
	}

	return rpc.SubscriptionAddResponse{Subscription: cloneSubscription(sub)}, nil
}

func validateSubscriptionURL(raw string) error {
	if strings.HasPrefix(raw, `\\`) {
		return errors.New("UNC paths are not permitted")
	}
	u, err := url.Parse(raw)
	if err != nil {
		return fmt.Errorf("invalid subscription URL: %w", err)
	}
	switch strings.ToLower(u.Scheme) {
	case "https", "gungnir", "happ", "v2raytun":
		if u.Host == "" && u.Opaque == "" && u.Path == "" {
			return errors.New("subscription URL must include a host or path")
		}
		return nil
	default:
		return fmt.Errorf("unsupported URL scheme %q (expected https/gungnir/happ/v2raytun)", u.Scheme)
	}
}

func (s *Simulator) handleSubscriptionRefresh(req rpc.RpcRequest) (rpc.SubscriptionRefreshResponse, *rpc.RpcError) {
	params, err := rpc.DecodeParams[rpc.SubscriptionRefreshRequest](req)
	if err != nil {
		return rpc.SubscriptionRefreshResponse{}, invalidParams(err.Error())
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.nowFunc()
	matched := false
	out := make([]rpc.Subscription, 0, len(s.subscriptions))
	for i := range s.subscriptions {
		if params.SubscriptionID == "" || s.subscriptions[i].ID == params.SubscriptionID {
			ts := now
			s.subscriptions[i].LastUpdatedAtUnix = &ts
			matched = true
		}
		out = append(out, cloneSubscription(s.subscriptions[i]))
	}
	if params.SubscriptionID != "" && !matched {
		return rpc.SubscriptionRefreshResponse{}, &rpc.RpcError{
			Code:    rpcCodeNotFound,
			Message: fmt.Sprintf("subscription %q not found", params.SubscriptionID),
		}
	}

	return rpc.SubscriptionRefreshResponse{
		Subscriptions: out,
		UpdatedAtUnix: now,
	}, nil
}

func (s *Simulator) handleSubscriptionList(req rpc.RpcRequest) (rpc.SubscriptionListResponse, *rpc.RpcError) {
	if _, err := rpc.DecodeParams[rpc.EmptyParams](req); err != nil {
		return rpc.SubscriptionListResponse{}, invalidParams(err.Error())
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]rpc.Subscription, 0, len(s.subscriptions))
	for i := range s.subscriptions {
		out = append(out, cloneSubscription(s.subscriptions[i]))
	}
	return rpc.SubscriptionListResponse{
		Subscriptions:        out,
		ActiveSubscriptionID: cloneStrPtr(s.snapshot.ActiveSubscriptionID),
	}, nil
}

func (s *Simulator) handleServerSelect(req rpc.RpcRequest) (rpc.ServerSelectResponse, *rpc.RpcError) {
	params, err := rpc.DecodeParams[rpc.ServerSelectRequest](req)
	if err != nil {
		return rpc.ServerSelectResponse{}, invalidParams(err.Error())
	}
	if strings.TrimSpace(params.SubscriptionID) == "" || strings.TrimSpace(params.EntryID) == "" {
		return rpc.ServerSelectResponse{}, invalidParams("subscriptionId and entryId are required")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	var foundEntry *rpc.ServerEntry
	for i := range s.subscriptions {
		if s.subscriptions[i].ID != params.SubscriptionID {
			continue
		}
		for j := range s.subscriptions[i].Entries {
			if s.subscriptions[i].Entries[j].ID == params.EntryID {
				e := s.subscriptions[i].Entries[j]
				foundEntry = &e
				break
			}
		}
		break
	}
	if foundEntry == nil {
		return rpc.ServerSelectResponse{}, &rpc.RpcError{
			Code:    rpcCodeNotFound,
			Message: fmt.Sprintf("entry %q in subscription %q not found", params.EntryID, params.SubscriptionID),
		}
	}

	subID := params.SubscriptionID
	entryID := params.EntryID
	s.snapshot.ActiveSubscriptionID = &subID
	s.snapshot.ActiveEntryID = &entryID
	if foundEntry.ActiveNodeTag != "" {
		tag := foundEntry.ActiveNodeTag
		s.snapshot.ActiveNodeTag = &tag
	}

	if s.snapshot.State == rpc.ConnectionStateConnectedVerified || s.snapshot.State == rpc.ConnectionStateConnectedUnverified {
		prev := s.snapshot.State
		s.snapshot.State = rpc.ConnectionStateSwitching
		_ = s.emitEventLocked(rpc.EventTypeStateChanged, rpc.StateChangedEvent{
			State:                rpc.ConnectionStateSwitching,
			PreviousState:        prev,
			Mode:                 s.snapshot.Mode,
			ActiveSubscriptionID: cloneStrPtr(s.snapshot.ActiveSubscriptionID),
			ActiveEntryID:        cloneStrPtr(s.snapshot.ActiveEntryID),
			ActiveNodeTag:        cloneStrPtr(s.snapshot.ActiveNodeTag),
		})
		s.snapshot.State = rpc.ConnectionStateConnectedVerified
		_ = s.emitEventLocked(rpc.EventTypeStateChanged, rpc.StateChangedEvent{
			State:                rpc.ConnectionStateConnectedVerified,
			PreviousState:        rpc.ConnectionStateSwitching,
			Mode:                 s.snapshot.Mode,
			ActiveSubscriptionID: cloneStrPtr(s.snapshot.ActiveSubscriptionID),
			ActiveEntryID:        cloneStrPtr(s.snapshot.ActiveEntryID),
			ActiveNodeTag:        cloneStrPtr(s.snapshot.ActiveNodeTag),
		})
	}

	return rpc.ServerSelectResponse{
		SelectedEntryID: entryID,
		State:           s.snapshot.State,
	}, nil
}

func (s *Simulator) handleConnect(req rpc.RpcRequest) (rpc.ConnectResponse, *rpc.RpcError) {
	params, err := rpc.DecodeParams[rpc.ConnectRequest](req)
	if err != nil {
		return rpc.ConnectResponse{}, invalidParams(err.Error())
	}
	if params.Mode != "" && !params.Mode.IsValid() {
		return rpc.ConnectResponse{}, invalidParams(fmt.Sprintf("invalid mode %q", params.Mode))
	}

	// Stop any active playback before re-arming from scenario start.
	s.StopPlayback()

	s.mu.Lock()
	defer s.mu.Unlock()

	if params.SubscriptionID != "" || params.EntryID != "" {
		if !s.hasSelectionLocked(params.SubscriptionID, params.EntryID) {
			return rpc.ConnectResponse{}, &rpc.RpcError{
				Code:    rpcCodeNotFound,
				Message: "requested subscriptionId/entryId not found",
			}
		}
	}

	// Reset FSM snapshot to scenario initial state before replaying steps from t_ms=0,
	// preserving seq, subscriptions, and settings.
	s.resetSnapshotForReplayLocked()

	if params.Mode != "" {
		s.snapshot.Mode = params.Mode
		s.settings.Mode = params.Mode
	}
	if params.SubscriptionID != "" {
		subID := params.SubscriptionID
		s.snapshot.ActiveSubscriptionID = &subID
	}
	if params.EntryID != "" {
		entryID := params.EntryID
		s.snapshot.ActiveEntryID = &entryID
	}

	targetState := rpc.ConnectionStateStarting
	if len(s.scenario.Steps) > 0 && s.scenario.Steps[0].StateChanged != nil {
		targetState = s.scenario.Steps[0].StateChanged.State
	}
	mode := s.snapshot.Mode

	// Defer async step replay slightly when scaled so the ConnectResponse is flushed first.
	s.startPlaybackLocked(5 * time.Millisecond)

	return rpc.ConnectResponse{
		State: targetState,
		Mode:  mode,
	}, nil
}

func (s *Simulator) hasSelectionLocked(subID, entryID string) bool {
	if subID == "" && entryID == "" {
		return true
	}
	for i := range s.subscriptions {
		if subID != "" && s.subscriptions[i].ID != subID {
			continue
		}
		if entryID == "" {
			return true
		}
		for j := range s.subscriptions[i].Entries {
			if s.subscriptions[i].Entries[j].ID == entryID {
				return true
			}
		}
	}
	return false
}

func (s *Simulator) handleDisconnect(req rpc.RpcRequest) (rpc.DisconnectResponse, *rpc.RpcError) {
	if _, err := rpc.DecodeParams[rpc.EmptyParams](req); err != nil {
		return rpc.DisconnectResponse{}, invalidParams(err.Error())
	}

	s.StopPlayback()

	s.mu.Lock()
	defer s.mu.Unlock()

	cur := s.snapshot.State
	if cur != rpc.ConnectionStateIdle {
		if cur != rpc.ConnectionStateStopping {
			s.snapshot.State = rpc.ConnectionStateStopping
			s.snapshot.ReasonCode = nil
			s.snapshot.ReasonDetail = nil
			_ = s.emitEventLocked(rpc.EventTypeStateChanged, rpc.StateChangedEvent{
				State:                rpc.ConnectionStateStopping,
				PreviousState:        cur,
				Mode:                 s.snapshot.Mode,
				ActiveSubscriptionID: cloneStrPtr(s.snapshot.ActiveSubscriptionID),
				ActiveEntryID:        cloneStrPtr(s.snapshot.ActiveEntryID),
			})
			cur = rpc.ConnectionStateStopping
		}
		s.snapshot.State = rpc.ConnectionStateIdle
		s.snapshot.ReasonCode = nil
		s.snapshot.ReasonDetail = nil
		s.snapshot.ExitGeo = nil
		if s.snapshot.Speed != nil {
			s.snapshot.Speed = &rpc.SpeedSample{TimestampUnix: s.nowFunc()}
		}
		_ = s.emitEventLocked(rpc.EventTypeStateChanged, rpc.StateChangedEvent{
			State:                rpc.ConnectionStateIdle,
			PreviousState:        cur,
			Mode:                 s.snapshot.Mode,
			ActiveSubscriptionID: cloneStrPtr(s.snapshot.ActiveSubscriptionID),
			ActiveEntryID:        cloneStrPtr(s.snapshot.ActiveEntryID),
		})
	}

	return rpc.DisconnectResponse{State: rpc.ConnectionStateIdle}, nil
}

func (s *Simulator) handleSettingsGet(req rpc.RpcRequest) (rpc.Settings, *rpc.RpcError) {
	if _, err := rpc.DecodeParams[rpc.EmptyParams](req); err != nil {
		return rpc.Settings{}, invalidParams(err.Error())
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneSettings(s.settings), nil
}

func (s *Simulator) handleSettingsSet(req rpc.RpcRequest) (rpc.SettingsSetResponse, *rpc.RpcError) {
	params, err := rpc.DecodeParams[rpc.SettingsSetRequest](req)
	if err != nil {
		return rpc.SettingsSetResponse{}, invalidParams(err.Error())
	}
	if err := validateRPCSettings(params.Settings); err != nil {
		return rpc.SettingsSetResponse{}, invalidParams(err.Error())
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	s.settings = cloneSettings(params.Settings)
	s.snapshot.Mode = s.settings.Mode

	return rpc.SettingsSetResponse{
		Settings: cloneSettings(s.settings),
		Applied:  true,
		State:    s.snapshot.State,
	}, nil
}

func validateRPCSettings(cfg rpc.Settings) error {
	if strings.TrimSpace(cfg.Language) == "" {
		return errors.New("settings.language is required")
	}
	if !cfg.Theme.IsValid() || !cfg.Mode.IsValid() || !cfg.WatchdogProfile.IsValid() ||
		!cfg.IPv6Policy.IsValid() || !cfg.PerAppMode.IsValid() || !cfg.GameFilter.IsValid() ||
		!cfg.IPSetMode.IsValid() || !cfg.UpdateChannel.IsValid() {
		return errors.New("settings contains invalid enum value")
	}
	if cfg.MTU != nil && (*cfg.MTU < 1280 || *cfg.MTU > 1500) {
		return fmt.Errorf("settings.mtu=%d out of range [1280,1500]", *cfg.MTU)
	}
	if cfg.UpdateIntervalOverrideHours != nil && *cfg.UpdateIntervalOverrideHours < 0 {
		return errors.New("settings.updateIntervalOverrideHours must be >= 0")
	}
	for i, rule := range cfg.DomainRules {
		if strings.TrimSpace(rule.Pattern) == "" || len(rule.Pattern) > 253 || !rule.Action.IsValid() {
			return fmt.Errorf("settings.domainRules[%d] invalid", i)
		}
	}
	return nil
}

func cloneSettings(in rpc.Settings) rpc.Settings {
	out := in
	if in.PerAppList != nil {
		out.PerAppList = append([]string(nil), in.PerAppList...)
	}
	if in.DomainRules != nil {
		out.DomainRules = append([]rpc.DomainRule(nil), in.DomainRules...)
	}
	if in.ZapretUserDomains != nil {
		out.ZapretUserDomains = append([]string(nil), in.ZapretUserDomains...)
	}
	if in.MTU != nil {
		v := *in.MTU
		out.MTU = &v
	}
	if in.UpdateIntervalOverrideHours != nil {
		v := *in.UpdateIntervalOverrideHours
		out.UpdateIntervalOverrideHours = &v
	}
	return out
}

func (s *Simulator) handleSpeedSparkline(req rpc.RpcRequest) (rpc.SpeedSparklineResponse, *rpc.RpcError) {
	params, err := rpc.DecodeParams[rpc.SpeedSparklineRequest](req)
	if err != nil {
		return rpc.SpeedSparklineResponse{}, invalidParams(err.Error())
	}
	points := params.Points
	if points == 0 {
		points = 60
	}
	if points < 1 || points > 60 {
		return rpc.SpeedSparklineResponse{}, invalidParams("points must be in [1, 60]")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	samples := s.speedHistory
	if int64(len(samples)) > points {
		samples = samples[len(samples)-int(points):]
	}
	out := make([]rpc.SpeedSample, len(samples))
	copy(out, samples)

	return rpc.SpeedSparklineResponse{
		Samples:         out,
		IntervalSeconds: 1,
	}, nil
}

func (s *Simulator) handleTimelineList(req rpc.RpcRequest) (rpc.TimelineListResponse, *rpc.RpcError) {
	params, err := rpc.DecodeParams[rpc.TimelineListRequest](req)
	if err != nil {
		return rpc.TimelineListResponse{}, invalidParams(err.Error())
	}
	limit := params.Limit
	if limit == 0 {
		limit = 50
	}
	if limit < 1 || limit > 200 {
		return rpc.TimelineListResponse{}, invalidParams("limit must be in [1, 200]")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	out := make([]rpc.TimelineEvent, 0, len(s.timeline))
	for i := len(s.timeline) - 1; i >= 0; i-- {
		ev := s.timeline[i]
		if params.BeforeUnix != nil && ev.TimestampUnix >= *params.BeforeUnix {
			continue
		}
		out = append(out, ev)
		if int64(len(out)) >= limit {
			break
		}
	}

	return rpc.TimelineListResponse{Events: out}, nil
}

func (s *Simulator) handleRouteTest(req rpc.RpcRequest) (rpc.RouteTestResult, *rpc.RpcError) {
	params, err := rpc.DecodeParams[rpc.RouteTestRequest](req)
	if err != nil {
		return rpc.RouteTestResult{}, invalidParams(err.Error())
	}
	target := strings.ToLower(strings.TrimSpace(params.Target))
	if target == "" || len(target) > 253 {
		return rpc.RouteTestResult{}, invalidParams("target must be 1..253 characters")
	}

	s.mu.Lock()
	defer s.mu.Unlock()

	for idx, rule := range s.settings.DomainRules {
		pat := strings.ToLower(strings.TrimPrefix(rule.Pattern, "domain:"))
		if target == pat || strings.HasSuffix(target, "."+pat) {
			ruleIdx := int64(idx + 1)
			return rpc.RouteTestResult{
				Target:            target,
				OutboundTag:       string(rule.Action),
				MatchedRuleSource: "user",
				RuleIndex:         &ruleIdx,
			}, nil
		}
	}

	if s.settings.RUServicesDirect && (strings.HasSuffix(target, ".ru") || target == "gosuslugi.ru" || target == "yandex.ru") {
		idx := int64(1)
		return rpc.RouteTestResult{
			Target:            target,
			OutboundTag:       "direct",
			MatchedRuleSource: "ru-preset",
			RuleIndex:         &idx,
		}, nil
	}

	if s.settings.Mode == rpc.OperationModeZapret {
		return rpc.RouteTestResult{
			Target:            target,
			OutboundTag:       "direct",
			MatchedRuleSource: "mode-zapret",
		}, nil
	}

	return rpc.RouteTestResult{
		Target:            target,
		OutboundTag:       "proxy",
		MatchedRuleSource: "default-proxy",
	}, nil
}

func (s *Simulator) handleNetReset(req rpc.RpcRequest) (rpc.NetResetResponse, *rpc.RpcError) {
	if _, err := rpc.DecodeParams[rpc.EmptyParams](req); err != nil {
		return rpc.NetResetResponse{}, invalidParams(err.Error())
	}
	return rpc.NetResetResponse{
		OK:            true,
		RoutesCleared: 2,
		WFPCleared:    true,
		Message:       "simulated network routes and WFP filters cleared",
	}, nil
}

func (s *Simulator) handleDiscordClearCache(req rpc.RpcRequest) (rpc.DiscordClearCacheResponse, *rpc.RpcError) {
	if _, err := rpc.DecodeParams[rpc.EmptyParams](req); err != nil {
		return rpc.DiscordClearCacheResponse{}, invalidParams(err.Error())
	}
	return rpc.DiscordClearCacheResponse{
		OK:              true,
		ClearedChannels: []string{"Cache", "Code Cache", "GPUCache", "DawnCache"},
		FreedBytes:      4194304,
	}, nil
}

func (s *Simulator) handleDiagnosticsExport(req rpc.RpcRequest) (rpc.DiagnosticsExportResponse, *rpc.RpcError) {
	params, err := rpc.DecodeParams[rpc.DiagnosticsExportRequest](req)
	if err != nil {
		return rpc.DiagnosticsExportResponse{}, invalidParams(err.Error())
	}

	s.mu.Lock()
	snap := cloneSnapshot(s.snapshot)
	scName := s.scenario.Name
	tlLen := len(s.timeline)
	now := s.nowFunc()
	s.mu.Unlock()

	var b strings.Builder
	fmt.Fprintf(&b, "Gungnir VPN Simulator Diagnostics\n")
	fmt.Fprintf(&b, "scenario=%s state=%s mode=%s seq=%d\n", scName, snap.State, snap.Mode, snap.Seq)
	if snap.ReasonCode != nil {
		fmt.Fprintf(&b, "reason=%s\n", *snap.ReasonCode)
	}
	if params.IncludeLogs {
		fmt.Fprintf(&b, "timeline_events=%d\n", tlLen)
		fmt.Fprintf(&b, "subscription_url=https://panel.example.invalid/sub/MASKED\n")
	}
	content := b.String()

	return rpc.DiagnosticsExportResponse{
		FileName:      fmt.Sprintf("gungnir-sim-diag-%s.log", scName),
		CreatedAtUnix: now,
		SizeBytes:     int64(len(content)),
		Masked:        true,
		Content:       content,
	}, nil
}

func invalidParams(msg string) *rpc.RpcError {
	return &rpc.RpcError{
		Code:    rpcCodeInvalidParams,
		Message: msg,
	}
}
