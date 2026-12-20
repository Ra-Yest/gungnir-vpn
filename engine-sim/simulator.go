package enginesim

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net/netip"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
	"google.golang.org/protobuf/proto"
)

const (
	simEngineVersion  = "0.2.2-sim"
	simXrayVersion    = "26.11.9-sim"
	simLibXrayVersion = "v26.11.9"
)

// SimOption configures a Simulator instance.
type SimOption func(*Simulator)

// WithEventBus injects a custom rpc.EventBus (e.g. small buffer for overflow tests).
func WithEventBus(b *rpc.EventBus) SimOption {
	return func(s *Simulator) { s.bus = b }
}

// WithSubscriberBuffer sets the default EventBus subscriber buffer capacity.
func WithSubscriberBuffer(cap int) SimOption {
	return func(s *Simulator) { s.subBufCap = cap }
}

// WithStepScale scales YAML step delays (0 runs async steps without delay).
func WithStepScale(scale float64) SimOption {
	return func(s *Simulator) {
		if scale < 0 {
			scale = 0
		}
		s.stepScale = scale
		s.stepScaleSet = true
	}
}

// WithClock overrides the clock used by the simulator and EventBus.
func WithClock(now func() time.Time) SimOption {
	return func(s *Simulator) {
		if now != nil {
			s.now = now
		}
	}
}

type simHandlerFunc func(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse

// Simulator replays TDD v3.5 YAML scenarios over the canonical Protobuf IPC
// wire protocol and enforces all rpc_wire_negative.json and FSM invariants.
type Simulator struct {
	scenario     *Scenario
	bus          *rpc.EventBus
	subBufCap    int
	stepScale    float64
	stepScaleSet bool
	now          func() time.Time

	handlers map[string]simHandlerFunc

	mu                  sync.Mutex
	state               orchestrator.State
	fromApplying        bool
	status              *enginev1.EngineStatus
	subscription        *enginev1.SubscriptionInfo
	subscriptions       []*enginev1.SubscriptionInfo
	subURLs             map[string]string
	manualURIs          map[string]string
	servers             []*enginev1.ServerSummary
	settings            *enginev1.Settings
	prevWorkingSettings *enginev1.Settings
	zapret              *enginev1.ZapretStatus
	zapretUserList      []string
	timeline            []*enginev1.TimelineEntry
	timelineSeq         uint64
	replayCancel        context.CancelFunc
	replayGen           uint64
	pingCancel          context.CancelFunc
	pingOpID            string
	stepCancel          context.CancelFunc
	stepOpID            string
	stateCh             chan struct{}
	closed              bool
	pendingAutoSwitch      *enginev1.WatchdogAutoSwitch
	lastAutoSwitch         *enginev1.WatchdogAutoSwitch
	quarantinedNodesCnt    uint32
	zapretManualMode       bool
	zapretReserves         []*enginev1.ZapretReserveStrategy
	zapretReserveTTL       time.Duration
	zapretReserveUpdatedMs int64
	zapretReserveReason    enginev1.ZapretReserveUnavailableReason
	zapretLastAutoProbeMs  int64
	zapretLastHealthMs     int64
	zapretLastHealthPassed bool
	zapretQuarantined      []*enginev1.ZapretQuarantinedStrategy
	zapretLastSwitch       *enginev1.ZapretSwitchRecord
	zapretHistory          []*enginev1.ZapretSwitchRecord
	zapretLastReason       string
}

// NewSimulator constructs a Simulator initialized from sc.
func NewSimulator(sc *Scenario, opts ...SimOption) (*Simulator, error) {
	if sc == nil {
		return nil, errors.New("engine-sim: scenario is required")
	}
	if err := ValidateScenarioFSM(sc); err != nil {
		return nil, err
	}

	s := &Simulator{
		scenario:       sc,
		stepScale:      1.0,
		now:            time.Now,
		handlers:       make(map[string]simHandlerFunc),
		stateCh:        make(chan struct{}),
		zapretUserList: []string{"youtube.com", "discord.com"},
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	if s.bus == nil {
		s.bus = rpc.NewEventBus(s.subBufCap, s.now)
	}

	s.initFromScenario(sc)
	s.registerHandlers()
	return s, nil
}

func (s *Simulator) initFromScenario(sc *Scenario) {
	initState := orchestrator.State(strings.TrimSpace(sc.InitialState))
	mode := parseConnectionMode(sc.Mode)
	s.state = initState

	s.status = &enginev1.EngineStatus{
		State: initState.ToProto(),
		Mode:  mode,
		Network: &enginev1.NetworkFingerprint{
			FingerprintId: "fp-sim-wifi-01",
			Transport:     enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI,
			InterfaceName: "Wi-Fi",
			SsidHint:      "SimNet",
			CountryCode:   "RU",
			Asn:           "AS64512",
		},
		Detail: sc.Description,
	}

	s.subscription = buildProtoSubscription(sc.Subscription)
	s.subscriptions = []*enginev1.SubscriptionInfo{s.subscription}
	s.subURLs = make(map[string]string)
	s.manualURIs = make(map[string]string)
	s.servers = make([]*enginev1.ServerSummary, 0, len(sc.Servers))
	for _, srv := range sc.Servers {
		s.servers = append(s.servers, buildProtoServer(srv))
	}
	if len(s.servers) > 0 {
		for _, srv := range s.servers {
			if srv.GetIsLastUsed() {
				s.status.ActiveEntryId = srv.GetEntryId()
				s.status.ActiveOutboundTag = srv.GetActiveOutboundTag()
				break
			}
		}
	}

	s.settings = orchestrator.DefaultSettings()
	s.settings.DefaultMode = mode
	s.zapret = buildProtoZapret(sc.Zapret)
	s.zapretManualMode = false
	s.zapretReserves = nil
	s.zapretReserveTTL = 2 * time.Hour
	s.zapretReserveUpdatedMs = 0
	s.zapretReserveReason = enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_NOT_READY
	s.zapretLastAutoProbeMs = 0
	s.zapretLastHealthMs = 0
	s.zapretLastHealthPassed = false
	s.zapretQuarantined = nil
	s.zapretLastSwitch = nil
	s.zapretHistory = nil
	s.zapretLastReason = ""
	s.syncWatchdogStatusLocked()
}

func buildProtoSubscription(sc ScenarioSubscription) *enginev1.SubscriptionInfo {
	if sc.ID == "" && sc.Title == "" && !sc.IsStub && !sc.IsExpired && sc.UsagePercent == 0 {
		return &enginev1.SubscriptionInfo{
			Id:    "sub-sim-default",
			Title: "Gungnir Sim",
			Hwid: &enginev1.HwidInfo{
				MaskedHwid:  "WIN-9a8b****EF90",
				DeviceModel: "Desktop",
				DeviceOs:    "Windows 11",
			},
		}
	}
	return &enginev1.SubscriptionInfo{
		Id:                  sc.ID,
		Title:               sc.Title,
		UploadBytes:         sc.UploadBytes,
		DownloadBytes:       sc.DownloadBytes,
		TotalBytes:          sc.TotalBytes,
		ExpireUnix:          sc.ExpireUnix,
		ServerNowUnix:       sc.ServerNowUnix,
		IsExpired:           sc.IsExpired,
		RemainingSeconds:    sc.RemainingSeconds,
		DaysRemaining:       sc.DaysRemaining,
		HoursRemaining:      sc.HoursRemaining,
		IsUnlimited:         sc.IsUnlimited,
		IsQuotaExceeded:     sc.IsQuotaExceeded,
		UsagePercent:        sc.UsagePercent,
		ShowRenewButton:     sc.ShowRenewButton,
		ExpireButtonLink:    sc.ExpireButtonLink,
		ProfileWebPageUrl:   sc.ProfileWebPageURL,
		SupportUrl:          sc.SupportURL,
		UpdateIntervalHours: sc.UpdateIntervalHours,
		AnnounceText:        sc.AnnounceText,
		AnnounceSha256:      sc.AnnounceSHA256,
		AnnounceUrl:         sc.AnnounceURL,
		AlwaysHwidEnabled:   sc.AlwaysHwidEnabled,
		AutoconnectEnabled:  sc.AutoconnectEnabled,
		AutoconnectType:     sc.AutoconnectType,
		NoLimitXhttp:        sc.NoLimitXHTTP,
		LastUpdatedUnix:     sc.LastUpdatedUnix,
		IsStub:              sc.IsStub,
		Hwid: &enginev1.HwidInfo{
			MaskedHwid:            sc.Hwid.MaskedHwid,
			DeviceModel:           sc.Hwid.DeviceModel,
			DeviceOs:              sc.Hwid.DeviceOS,
			HwidActive:            sc.Hwid.HwidActive,
			HwidLimit:             sc.Hwid.HwidLimit,
			HwidMaxDevicesReached: sc.Hwid.HwidMaxDevicesReached,
			HwidNotSupported:      sc.Hwid.HwidNotSupported,
			LastHttpStatus:        sc.Hwid.LastHTTPStatus,
		},
	}
}

func buildProtoServer(sc ScenarioServer) *enginev1.ServerSummary {
	return &enginev1.ServerSummary{
		EntryId:             sc.EntryID,
		SubscriptionId:      sc.SubscriptionID,
		Remarks:             sc.Remarks,
		Description:         sc.Description,
		CountryCode:         sc.CountryCode,
		ServerClass:         parseServerClass(sc.ServerClass),
		IsFavorite:          sc.IsFavorite,
		IsLastUsed:          sc.IsLastUsed,
		LatencyMs:           sc.LatencyMs,
		PingCachedAtUnix:    sc.PingCachedAtUnix,
		ExitIp:              sc.ExitIP,
		GeoCountryCode:      sc.GeoCountryCode,
		QuarantineUntilUnix: sc.QuarantineUntilUnix,
		NodeCount:           sc.NodeCount,
		ActiveOutboundTag:   sc.ActiveOutboundTag,
	}
}

func buildProtoZapret(sc ScenarioZapret) *enginev1.ZapretStatus {
	strategies := make([]*enginev1.ZapretStrategy, 0, len(sc.Strategies))
	for _, st := range sc.Strategies {
		strategies = append(strategies, &enginev1.ZapretStrategy{
			Id:          st.ID,
			DisplayName: st.DisplayName,
			Description: st.Description,
			Recommended: st.Recommended,
		})
	}
	if len(strategies) == 0 {
		strategies = []*enginev1.ZapretStrategy{
			{
				Id:          "general_alt",
				DisplayName: "General ALT",
				Description: "Recommended balanced DPI bypass",
				Recommended: true,
			},
			{
				Id:          "general_mgts",
				DisplayName: "General MGTS",
				Description: "Profile for strict ISP filtering",
				Recommended: false,
			},
		}
	}
	activeID := sc.ActiveStrategyID
	if activeID == "" {
		activeID = strategies[0].Id
	}
	version := sc.Version
	if version == "" {
		version = "v1.10.4"
	}
	return &enginev1.ZapretStatus{
		Installed:         sc.Installed,
		Version:           version,
		PreviousVersion:   sc.PreviousVersion,
		RollbackAvailable: sc.RollbackAvailable,
		Running:           sc.Running,
		ActiveStrategyId:  activeID,
		Strategies:        strategies,
		GameFilterMode:    parseGameFilterMode(sc.GameFilterMode),
		IpsetMode:         parseIpsetMode(sc.IpsetMode),
		LastError:         sc.LastError,
	}
}

// Bus returns the simulator's rpc.EventBus.
func (s *Simulator) Bus() *rpc.EventBus {
	return s.bus
}

// Close cancels active scenario replay workers.
func (s *Simulator) Close() {
	s.mu.Lock()
	s.closed = true
	if s.replayCancel != nil {
		s.replayCancel()
		s.replayCancel = nil
	}
	if s.pingCancel != nil {
		s.pingCancel()
		s.pingCancel = nil
	}
	if s.stepCancel != nil {
		s.stepCancel()
		s.stepCancel = nil
	}
	s.mu.Unlock()
}

// Status returns a cloned snapshot of the current EngineStatus.
func (s *Simulator) Status() *enginev1.EngineStatus {
	s.mu.Lock()
	defer s.mu.Unlock()
	return proto.Clone(s.status).(*enginev1.EngineStatus)
}

// WaitForState blocks until the simulator enters target state or ctx expires.
func (s *Simulator) WaitForState(ctx context.Context, target orchestrator.State) error {
	for {
		s.mu.Lock()
		cur := s.state
		ch := s.stateCh
		s.mu.Unlock()
		if cur == target {
			return nil
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ch:
		}
	}
}

// ListenAndServe binds pipeName via ListenPipe, invokes onReady(pipeName),
// and serves concurrent client connections until ctx is cancelled.
func (s *Simulator) ListenAndServe(ctx context.Context, pipeName string, onReady func(string)) error {
	ln, err := ListenPipe(pipeName)
	if err != nil {
		return err
	}
	defer func() { _ = ln.Close() }()

	if onReady != nil {
		onReady(ln.Addr())
	}

	stopLn := context.AfterFunc(ctx, func() {
		_ = ln.Close()
	})
	defer stopLn()

	var wg sync.WaitGroup
	defer wg.Wait()

	for {
		conn, err := ln.Accept(ctx)
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, ErrListenerClosed) {
				return nil
			}
			return err
		}
		wg.Add(1)
		go func(c io.ReadWriteCloser) {
			defer wg.Done()
			defer func() { _ = c.Close() }()
			_ = s.ServeConn(ctx, c)
		}(conn)
	}
}

var simMethodOneofDesc = (&enginev1.EngineRequest{}).ProtoReflect().Descriptor().Oneofs().ByName("method")

// HandleEnvelope dispatches a single EngineEnvelope and always echoes request_id.
func (s *Simulator) HandleEnvelope(ctx context.Context, env *enginev1.EngineEnvelope) *enginev1.EngineEnvelope {
	if env == nil {
		return simErrorEnvelope("", enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "nil envelope", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	reqID := env.GetRequestId()
	req := env.GetRequest()
	if req == nil {
		return simErrorEnvelope(reqID, enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "missing request body", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}

	which := req.ProtoReflect().WhichOneof(simMethodOneofDesc)
	if which == nil {
		return simErrorEnvelope(reqID, enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "missing or unknown request method", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}

	h, ok := s.handlers[string(which.Name())]
	if !ok {
		return simErrorEnvelope(reqID, enginev1.ErrorCode_ERROR_CODE_UNKNOWN_METHOD, "method not registered: "+string(which.Name()), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}

	resp := h(ctx, req)
	if resp == nil {
		return simErrorEnvelope(reqID, enginev1.ErrorCode_ERROR_CODE_INTERNAL, "handler returned nil response", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	return &enginev1.EngineEnvelope{
		RequestId: reqID,
		Body:      &enginev1.EngineEnvelope_Response{Response: resp},
	}
}

// HandleBytes processes a single raw Protobuf EngineEnvelope payload (<= 256 KiB).
func (s *Simulator) HandleBytes(ctx context.Context, payload []byte) ([]byte, error) {
	if len(payload) == 0 {
		return nil, rpc.ErrEmptyFrame
	}
	if uint32(len(payload)) > rpc.MaxFrameBytes {
		return nil, rpc.ErrFrameTooLarge
	}
	var env enginev1.EngineEnvelope
	if err := proto.Unmarshal(payload, &env); err != nil {
		return proto.Marshal(simErrorEnvelope("", enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "malformed protobuf envelope: "+err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED))
	}
	return proto.Marshal(s.HandleEnvelope(ctx, &env))
}

// ServeConn serves length-prefixed binary Protobuf RPC requests and subscribed events.
func (s *Simulator) ServeConn(ctx context.Context, rw io.ReadWriteCloser) error {
	return rpc.ServeStream(ctx, rw, rpc.ConnServeConfig{
		Bus:            s.bus,
		HandleEnvelope: s.HandleEnvelope,
	})
}

func (s *Simulator) registerHandlers() {
	s.handlers[rpc.MethodHello] = s.handleHello
	s.handlers[rpc.MethodGetSnapshot] = s.handleGetSnapshot
	s.handlers[rpc.MethodConnect] = s.handleConnect
	s.handlers[rpc.MethodDisconnect] = s.handleDisconnect
	s.handlers[rpc.MethodResetError] = s.handleResetError
	s.handlers[rpc.MethodSubscribeEvents] = s.handleSubscribeEvents
	s.handlers[rpc.MethodAddSubscription] = s.handleAddSubscription
	s.handlers[rpc.MethodRefreshSubscription] = s.handleRefreshSubscription
	s.handlers[rpc.MethodDeleteSubscription] = s.handleDeleteSubscription
	s.handlers[rpc.MethodSetActiveSubscription] = s.handleSetActiveSubscription
	s.handlers[rpc.MethodAddManualServer] = s.handleAddManualServer
	s.handlers[rpc.MethodDeleteManualServer] = s.handleDeleteManualServer
	s.handlers[rpc.MethodExportSettingsBackup] = s.handleExportSettingsBackup
	s.handlers[rpc.MethodImportSettingsBackup] = s.handleImportSettingsBackup
	s.handlers[rpc.MethodListServers] = s.handleListServers
	s.handlers[rpc.MethodSelectServer] = s.handleSelectServer
	s.handlers[rpc.MethodToggleFavorite] = s.handleToggleFavorite
	s.handlers[rpc.MethodPingServers] = s.handlePingServers
	s.handlers[rpc.MethodCancelPing] = s.handleCancelPing
	s.handlers[rpc.MethodGetSettings] = s.handleGetSettings
	s.handlers[rpc.MethodSetSettings] = s.handleSetSettings
	s.handlers[rpc.MethodResetHwid] = s.handleResetHwid
	s.handlers[rpc.MethodTestRoute] = s.handleTestRoute
	s.handlers[rpc.MethodGetZapretStatus] = s.handleGetZapretStatus
	s.handlers[rpc.MethodSetZapretConfig] = s.handleSetZapretConfig
	s.handlers[rpc.MethodInstallOrUpdateZap] = s.handleInstallOrUpdateZapret
	s.handlers[rpc.MethodRollbackZapret] = s.handleRollbackZapret
	s.handlers[rpc.MethodReadZapretUserList] = s.handleReadZapretUserList
	s.handlers[rpc.MethodWriteZapretUserList] = s.handleWriteZapretUserList
	s.handlers[rpc.MethodStartZapretAutoProbe] = s.handleStartZapretAutoProbe
	s.handlers[rpc.MethodCancelStepOperation] = s.handleCancelStepOperation
	s.handlers[rpc.MethodClearDiscordCache] = s.handleClearDiscordCache
	s.handlers[rpc.MethodStartDiagnostics] = s.handleStartDiagnostics
	s.handlers[rpc.MethodGetTimeline] = s.handleGetTimeline
	s.handlers[rpc.MethodResetNetwork] = s.handleResetNetwork
	s.handlers[rpc.MethodExportDiagnostics] = s.handleExportDiagnostics
	s.handlers[rpc.MethodCheckUpdate] = s.handleCheckUpdate
	s.handlers[rpc.MethodDownloadUpdate] = s.handleDownloadUpdate
}

func (s *Simulator) handleHello(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	h := req.GetHello()
	compatible := h.GetProtocolVersion() == 0 || h.GetProtocolVersion() == rpc.ProtocolVersion
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_Hello{
			Hello: &enginev1.HelloResponse{
				ProtocolVersion: rpc.ProtocolVersion,
				Compatible:      compatible,
				EngineVersion:   simEngineVersion,
				XrayVersion:     simXrayVersion,
				LibxrayVersion:  simLibXrayVersion,
				Features:        append([]string(nil), rpc.DefaultFeatures...),
			},
		},
	}
}

func (s *Simulator) handleGetSnapshot(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	s.mu.Lock()
	defer s.mu.Unlock()

	gs := req.GetGetSnapshot()
	snap := &enginev1.GetSnapshotResponse{
		CurrentSeq: s.bus.CurrentSeq(),
		Status:     proto.Clone(s.status).(*enginev1.EngineStatus),
		Settings:   proto.Clone(s.settings).(*enginev1.Settings),
		Zapret:     proto.Clone(s.zapret).(*enginev1.ZapretStatus),
	}
	if s.subscription != nil {
		snap.Subscription = proto.Clone(s.subscription).(*enginev1.SubscriptionInfo)
	}
	if s.subscription != nil {
		snap.ActiveSubscriptionId = s.subscription.GetId()
	}
	for _, sub := range s.subscriptions {
		if sub != nil {
			cp := proto.Clone(sub).(*enginev1.SubscriptionInfo)
			cp.IsActive = s.subscription != nil && cp.GetId() == s.subscription.GetId()
			snap.Subscriptions = append(snap.Subscriptions, cp)
		}
	}
	if gs.GetIncludeServers() {
		snap.Servers = make([]*enginev1.ServerSummary, 0, len(s.servers))
		for _, srv := range s.servers {
			snap.Servers = append(snap.Servers, proto.Clone(srv).(*enginev1.ServerSummary))
		}
	}
	if gs.GetIncludeTimeline() {
		snap.RecentTimeline = s.copyTimelineLocked(50, 0)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_GetSnapshot{GetSnapshot: snap},
	}
}

func (s *Simulator) handleConnect(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	s.mu.Lock()
	if s.state == orchestrator.StateAttention || s.state == orchestrator.StateFault {
		cur := s.state
		s.mu.Unlock()
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, fmt.Sprintf("must call ResetError before Connect from %s", cur), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	if s.state != orchestrator.StateIdle {
		cur := s.state
		s.mu.Unlock()
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, fmt.Sprintf("cannot Connect from %s", cur), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}

	cReq := req.GetConnect()
	mode := normalizeEnum(cReq.GetMode(), enginev1.ConnectionMode_name, enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED)
	if mode != enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED {
		s.status.Mode = mode
	}
	if entryID := strings.TrimSpace(cReq.GetEntryId()); entryID != "" {
		s.status.ActiveEntryId = entryID
	}
	if tag := strings.TrimSpace(cReq.GetTargetTag()); tag != "" {
		s.status.ActiveOutboundTag = tag
	}

	steps := s.scenario.ConnectSteps
	if len(steps) == 0 {
		s.mu.Unlock()
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_INTERNAL, "scenario has no connect_steps", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}

	if err := s.applyStepLocked(steps[0]); err != nil {
		s.mu.Unlock()
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	statusCopy := proto.Clone(s.status).(*enginev1.EngineStatus)

	if len(steps) > 1 {
		s.launchReplayLocked(steps[1:])
	}
	s.mu.Unlock()

	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_Connect{
			Connect: &enginev1.ConnectResponse{Status: statusCopy},
		},
	}
}

func (s *Simulator) handleDisconnect(_ context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
	s.mu.Lock()
	if s.state == orchestrator.StateIdle || s.state == orchestrator.StateStopping {
		statusCopy := proto.Clone(s.status).(*enginev1.EngineStatus)
		s.mu.Unlock()
		return &enginev1.EngineResponse{
			Result: &enginev1.EngineResponse_Disconnect{
				Disconnect: &enginev1.DisconnectResponse{Status: statusCopy},
			},
		}
	}
	if s.state == orchestrator.StateAttention || s.state == orchestrator.StateFault {
		if s.replayCancel != nil {
			s.replayCancel()
			s.replayCancel = nil
		}
		step := ScenarioStep{
			TransitionID: "TR-24",
			From:         string(s.state),
			Event:        string(orchestrator.EventUserResetOrReconnect),
			To:           string(orchestrator.StateIdle),
			Detail:       "disconnect cleared terminal state",
		}
		if err := s.applyStepLocked(step); err != nil {
			s.mu.Unlock()
			return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
		}
		statusCopy := proto.Clone(s.status).(*enginev1.EngineStatus)
		s.mu.Unlock()
		return &enginev1.EngineResponse{
			Result: &enginev1.EngineResponse_Disconnect{
				Disconnect: &enginev1.DisconnectResponse{Status: statusCopy},
			},
		}
	}
	if !orchestrator.IsActiveState(s.state) {
		cur := s.state
		s.mu.Unlock()
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, fmt.Sprintf("cannot Disconnect from %s", cur), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	if s.replayCancel != nil {
		s.replayCancel()
		s.replayCancel = nil
	}

	steps := s.scenario.DisconnectSteps
	if len(steps) == 0 {
		steps = []ScenarioStep{
			{TransitionID: "TR-22", From: "*", Event: string(orchestrator.EventDisconnect), To: string(orchestrator.StateStopping), DelayMs: 10},
			{TransitionID: "TR-23", From: string(orchestrator.StateStopping), Event: string(orchestrator.EventCoreStopped), To: string(orchestrator.StateIdle), DelayMs: 10},
		}
	}

	if err := s.applyStepLocked(steps[0]); err != nil {
		s.mu.Unlock()
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	statusCopy := proto.Clone(s.status).(*enginev1.EngineStatus)
	if len(steps) > 1 {
		s.launchReplayLocked(steps[1:])
	}
	s.mu.Unlock()

	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_Disconnect{
			Disconnect: &enginev1.DisconnectResponse{Status: statusCopy},
		},
	}
}

func (s *Simulator) handleResetError(_ context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
	s.mu.Lock()
	if s.state == orchestrator.StateIdle {
		statusCopy := proto.Clone(s.status).(*enginev1.EngineStatus)
		s.mu.Unlock()
		return &enginev1.EngineResponse{
			Result: &enginev1.EngineResponse_ResetError{
				ResetError: &enginev1.ResetErrorResponse{Status: statusCopy},
			},
		}
	}
	if s.state != orchestrator.StateAttention && s.state != orchestrator.StateFault {
		cur := s.state
		s.mu.Unlock()
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, fmt.Sprintf("cannot ResetError from %s", cur), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	if s.replayCancel != nil {
		s.replayCancel()
		s.replayCancel = nil
	}
	steps := s.scenario.ResetSteps
	if len(steps) == 0 {
		steps = []ScenarioStep{
			{TransitionID: "TR-24", From: string(s.state), Event: string(orchestrator.EventUserResetOrReconnect), To: string(orchestrator.StateIdle), Detail: "Reset terminal state"},
		}
	}
	for _, st := range steps {
		if err := s.applyStepLocked(st); err != nil {
			s.mu.Unlock()
			return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
		}
	}
	statusCopy := proto.Clone(s.status).(*enginev1.EngineStatus)
	s.mu.Unlock()

	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_ResetError{
			ResetError: &enginev1.ResetErrorResponse{Status: statusCopy},
		},
	}
}

func (s *Simulator) handleSubscribeEvents(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	subReq := req.GetSubscribeEvents()
	sub, curSeq, snapReq := s.bus.Subscribe(subReq.GetLastSeenSeq(), 0)
	s.bus.Unsubscribe(sub)
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_SubscribeEvents{
			SubscribeEvents: &enginev1.SubscribeEventsResponse{
				CurrentSeq:       curSeq,
				SnapshotRequired: snapReq,
			},
		},
	}
}

func (s *Simulator) handleAddSubscription(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	add := req.GetAddSubscription()
	if add == nil || strings.TrimSpace(add.GetUrl()) == "" {
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "subscription url is required", enginev1.ReasonCode_REASON_CODE_SUB_FETCH_FAIL)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sum := sha256.Sum256([]byte(strings.TrimSpace(add.GetUrl())))
	id := "sub-" + hex.EncodeToString(sum[:8])
	var existing *enginev1.SubscriptionInfo
	for _, candidate := range s.subscriptions {
		if candidate.GetId() == id {
			existing = candidate
			break
		}
	}
	if existing == nil {
		existing = &enginev1.SubscriptionInfo{Id: id}
		s.subscriptions = append(s.subscriptions, existing)
	}
	s.subscription = existing
	s.subURLs[id] = add.GetUrl()
	if strings.TrimSpace(add.GetTitleOverride()) != "" {
		s.subscription.Title = strings.TrimSpace(add.GetTitleOverride())
	}
	s.subscription.LastUpdatedUnix = s.now().Unix()
	srvCopies := make([]*enginev1.ServerSummary, 0, len(s.servers))
	for _, srv := range s.servers {
		srvCopies = append(srvCopies, proto.Clone(srv).(*enginev1.ServerSummary))
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_AddSubscription{
			AddSubscription: &enginev1.AddSubscriptionResponse{
				Subscription: proto.Clone(s.subscription).(*enginev1.SubscriptionInfo),
				Servers:      srvCopies,
				ReasonCode:   s.status.GetReasonCode(),
			},
		},
	}
}

func (s *Simulator) handleRefreshSubscription(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	s.mu.Lock()
	defer s.mu.Unlock()
	target := s.subscription
	if id := req.GetRefreshSubscription().GetSubscriptionId(); id != "" {
		target = nil
		for _, sub := range s.subscriptions {
			if sub.GetId() == id {
				target = sub
				break
			}
		}
	}
	if target == nil {
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_NOT_FOUND, "subscription not found", 0)
	}
	target.LastUpdatedUnix = s.now().Unix()
	srvCopies := make([]*enginev1.ServerSummary, 0, len(s.servers))
	for _, srv := range s.servers {
		srvCopies = append(srvCopies, proto.Clone(srv).(*enginev1.ServerSummary))
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_RefreshSubscription{
			RefreshSubscription: &enginev1.RefreshSubscriptionResponse{
				Subscription: proto.Clone(target).(*enginev1.SubscriptionInfo),
				Servers:      srvCopies,
				ReasonCode:   s.status.GetReasonCode(),
			},
		},
	}
}

func (s *Simulator) handleDeleteSubscription(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	del := req.GetDeleteSubscription()
	if del == nil || strings.TrimSpace(del.GetSubscriptionId()) == "" {
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "subscription_id is required", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var found bool
	for _, sub := range s.subscriptions {
		if sub.GetId() == del.GetSubscriptionId() {
			found = true
			break
		}
	}
	if !found {
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_NOT_FOUND, "subscription not found", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	for i, sub := range s.subscriptions {
		if sub.GetId() == del.GetSubscriptionId() {
			s.subscriptions = append(s.subscriptions[:i], s.subscriptions[i+1:]...)
			break
		}
	}
	delete(s.subURLs, del.GetSubscriptionId())
	if s.subscription != nil && s.subscription.GetId() == del.GetSubscriptionId() {
		s.subscription = nil
		if len(s.subscriptions) > 0 {
			s.subscription = s.subscriptions[0]
		}
	}
	filtered := s.servers[:0]
	for _, srv := range s.servers {
		if srv.GetSubscriptionId() != del.GetSubscriptionId() {
			filtered = append(filtered, srv)
		}
	}
	s.servers = filtered
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_DeleteSubscription{
			DeleteSubscription: &enginev1.DeleteSubscriptionResponse{Deleted: true},
		},
	}
}

func (s *Simulator) handleListServers(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	s.mu.Lock()
	defer s.mu.Unlock()

	ls := req.GetListServers()
	subFilter := strings.TrimSpace(ls.GetSubscriptionId())
	favOnly := ls.GetFavoritesOnly()
	query := strings.ToLower(strings.TrimSpace(ls.GetQuery()))

	out := make([]*enginev1.ServerSummary, 0, len(s.servers))
	lastGoodID := ""
	for _, srv := range s.servers {
		if srv.GetIsLastUsed() && lastGoodID == "" {
			lastGoodID = srv.GetEntryId()
		}
		if subFilter != "" && srv.GetSubscriptionId() != subFilter {
			continue
		}
		if favOnly && !srv.GetIsFavorite() {
			continue
		}
		if query != "" {
			hay := strings.ToLower(srv.GetRemarks() + " " + srv.GetDescription() + " " + srv.GetCountryCode())
			if !strings.Contains(hay, query) {
				continue
			}
		}
		out = append(out, proto.Clone(srv).(*enginev1.ServerSummary))
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_ListServers{
			ListServers: &enginev1.ListServersResponse{
				Servers:         out,
				ActiveEntryId:   s.status.GetActiveEntryId(),
				LastGoodEntryId: lastGoodID,
			},
		},
	}
}

func (s *Simulator) handleSelectServer(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	sel := req.GetSelectServer()
	entryID := strings.TrimSpace(sel.GetEntryId())
	if entryID == "" {
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "entry_id is required", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	var found *enginev1.ServerSummary
	for _, srv := range s.servers {
		if srv.GetEntryId() == entryID {
			found = srv
			break
		}
	}
	if found == nil {
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_NOT_FOUND, "server not found: "+entryID, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	for _, srv := range s.servers {
		srv.IsLastUsed = srv.GetEntryId() == entryID
	}
	s.status.ActiveEntryId = entryID
	s.status.ActiveOutboundTag = found.GetActiveOutboundTag()
	if sel.GetReconnectIfActive() && found.GetExitIp() != "" {
		s.status.ExitIp = found.GetExitIp()
		s.status.ExitCountryCode = found.GetCountryCode()
		s.status.ActiveLatencyMs = found.GetLatencyMs()
	}

	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_SelectServer{
			SelectServer: &enginev1.SelectServerResponse{
				ActiveEntryId: entryID,
				Status:        proto.Clone(s.status).(*enginev1.EngineStatus),
			},
		},
	}
}

func (s *Simulator) handleToggleFavorite(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	tf := req.GetToggleFavorite()
	entryID := strings.TrimSpace(tf.GetEntryId())
	if entryID == "" {
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "entry_id is required", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	for _, srv := range s.servers {
		if srv.GetEntryId() == entryID {
			srv.IsFavorite = tf.GetIsFavorite()
			return &enginev1.EngineResponse{
				Result: &enginev1.EngineResponse_ToggleFavorite{
					ToggleFavorite: &enginev1.ToggleFavoriteResponse{
						EntryId:    entryID,
						IsFavorite: srv.GetIsFavorite(),
					},
				},
			}
		}
	}
	return simErrResp(enginev1.ErrorCode_ERROR_CODE_NOT_FOUND, "server not found: "+entryID, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
}

func (s *Simulator) handlePingServers(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	pr := req.GetPingServers()
	s.mu.Lock()
	if s.pingCancel != nil {
		s.pingCancel()
	}
	var targets []*enginev1.ServerSummary
	if pr.GetAllServers() || len(pr.GetEntryIds()) == 0 {
		for _, srv := range s.servers {
			if srv.GetServerClass() != enginev1.ServerClass_SERVER_CLASS_STUB {
				targets = append(targets, proto.Clone(srv).(*enginev1.ServerSummary))
			}
		}
	} else {
		want := make(map[string]struct{}, len(pr.GetEntryIds()))
		for _, id := range pr.GetEntryIds() {
			want[id] = struct{}{}
		}
		for _, srv := range s.servers {
			if _, ok := want[srv.GetEntryId()]; ok {
				targets = append(targets, proto.Clone(srv).(*enginev1.ServerSummary))
			}
		}
	}
	opID := fmt.Sprintf("ping-%d", s.now().UnixNano())
	pCtx, cancel := context.WithCancel(context.Background())
	s.pingCancel = cancel
	s.pingOpID = opID
	total := uint32(len(targets))
	s.mu.Unlock()

	go func() {
		for i, srv := range targets {
			if pCtx.Err() != nil {
				s.bus.Publish(&enginev1.EngineEvent{
					Payload: &enginev1.EngineEvent_PingProgress{
						PingProgress: &enginev1.PingProgressEvent{
							OperationId: opID,
							Completed:   uint32(i),
							Total:       total,
							Finished:    true,
							Cancelled:   true,
						},
					},
				})
				return
			}
			lat := srv.GetLatencyMs()
			if lat <= 0 {
				lat = 45
			}
			s.bus.Publish(&enginev1.EngineEvent{
				Payload: &enginev1.EngineEvent_PingProgress{
					PingProgress: &enginev1.PingProgressEvent{
						OperationId: opID,
						EntryId:     srv.GetEntryId(),
						LatencyMs:   lat,
						Success:     true,
						Completed:   uint32(i + 1),
						Total:       total,
						Finished:    i+1 == len(targets),
					},
				},
			})
		}
	}()

	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_PingServers{
			PingServers: &enginev1.PingServersResponse{
				OperationId: opID,
				Total:       total,
			},
		},
	}
}

func (s *Simulator) handleCancelPing(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	opID := strings.TrimSpace(req.GetCancelPing().GetOperationId())
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pingCancel != nil && (opID == "" || opID == s.pingOpID) {
		s.pingCancel()
		s.pingCancel = nil
		return &enginev1.EngineResponse{
			Result: &enginev1.EngineResponse_CancelPing{CancelPing: &enginev1.CancelPingResponse{Cancelled: true}},
		}
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_CancelPing{CancelPing: &enginev1.CancelPingResponse{Cancelled: false}},
	}
}

func (s *Simulator) handleGetSettings(_ context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
	s.mu.Lock()
	defer s.mu.Unlock()
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_GetSettings{
			GetSettings: &enginev1.GetSettingsResponse{
				Settings: proto.Clone(s.settings).(*enginev1.Settings),
			},
		},
	}
}

func (s *Simulator) handleSetSettings(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	next := req.GetSetSettings().GetSettings()
	if err := validateSimSettings(next); err != nil {
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	normalized := normalizeSimSettings(next)

	s.mu.Lock()
	defer s.mu.Unlock()
	prev := proto.Clone(s.settings).(*enginev1.Settings)
	s.settings = normalized
	s.updateProxyAddressLocked()

	liveChanged := prev.GetDefaultMode() != normalized.GetDefaultMode() ||
		prev.GetMtu() != normalized.GetMtu() ||
		prev.GetIpv6Policy() != normalized.GetIpv6Policy() ||
		prev.GetBootstrapDns() != normalized.GetBootstrapDns() ||
		!proto.Equal(prev.GetRules(), normalized.GetRules())

	hotApplied := false
	if liveChanged && len(s.scenario.ApplySteps) > 0 &&
		(s.state == orchestrator.StateConnectedVerified || s.state == orchestrator.StateConnectedUnverified || s.state == orchestrator.StateDegraded) {
		if s.replayCancel != nil {
			s.replayCancel()
			s.replayCancel = nil
		}
		s.prevWorkingSettings = prev
		if err := s.applyStepLocked(s.scenario.ApplySteps[0]); err == nil && s.state == orchestrator.StateApplying {
			hotApplied = true
			if len(s.scenario.ApplySteps) > 1 {
				s.launchReplayLocked(s.scenario.ApplySteps[1:])
			}
		} else {
			s.prevWorkingSettings = nil
		}
	}
	if !liveChanged && prev.GetWatchdogProfile() != normalized.GetWatchdogProfile() {
		s.syncWatchdogStatusLocked()
	}

	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_SetSettings{
			SetSettings: &enginev1.SetSettingsResponse{
				Settings:   proto.Clone(s.settings).(*enginev1.Settings),
				HotApplied: hotApplied,
			},
		},
	}
}

func (s *Simulator) handleResetHwid(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	rh := req.GetResetHwid()
	if rh == nil || !rh.GetConfirmed() {
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "reset_hwid confirmation required", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.subscription.GetAlwaysHwidEnabled() {
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_PERMISSION_DENIED, "subscription enforces always_hwid_enabled", enginev1.ReasonCode_REASON_CODE_HWID_LIMIT)
	}
	if s.subscription.Hwid == nil {
		s.subscription.Hwid = &enginev1.HwidInfo{}
	}
	s.subscription.Hwid.MaskedHwid = "WIN-1111****9999"
	s.subscription.Hwid.HwidMaxDevicesReached = false
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_ResetHwid{
			ResetHwid: &enginev1.ResetHwidResponse{
				Hwid: proto.Clone(s.subscription.GetHwid()).(*enginev1.HwidInfo),
			},
		},
	}
}

func (s *Simulator) handleTestRoute(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	tr := req.GetTestRoute()
	if tr == nil || (strings.TrimSpace(tr.GetDomain()) == "" && strings.TrimSpace(tr.GetIp()) == "" && strings.TrimSpace(tr.GetProcessName()) == "" && strings.TrimSpace(tr.GetProtocol()) == "" && tr.GetPort() == 0) {
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "at least one route criterion is required", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	if rawIP := strings.TrimSpace(tr.GetIp()); rawIP != "" {
		if _, err := netip.ParseAddr(rawIP); err != nil {
			return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "invalid ip: "+rawIP, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
		}
	}
	if tr.GetPort() > 65535 {
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "port out of range", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}

	s.mu.Lock()
	mode := s.status.GetMode()
	tag := s.status.GetActiveOutboundTag()
	rules := s.settings.GetRules()
	s.mu.Unlock()

	if tag == "" {
		tag = "proxy"
	}
	if mode == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
		return &enginev1.EngineResponse{
			Result: &enginev1.EngineResponse_TestRoute{
				TestRoute: &enginev1.TestRouteResponse{
					OutboundTag: "direct",
					MatchedRule: "mode:zapret",
					Explanation: "Zapret mode routes directly without VPN tunnel",
					ViaVpn:      false,
				},
			},
		}
	}
	domain := strings.ToLower(strings.TrimSpace(tr.GetDomain()))
	if rules != nil && rules.GetDirectRuPresetEnabled() && (strings.HasSuffix(domain, ".ru") || strings.HasSuffix(domain, ".xn--p1ai")) {
		return &enginev1.EngineResponse{
			Result: &enginev1.EngineResponse_TestRoute{
				TestRoute: &enginev1.TestRouteResponse{
					OutboundTag: "direct",
					MatchedRule: "domain:ru-preset",
					Explanation: "Matched Russian direct preset",
					ViaVpn:      false,
				},
			},
		}
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_TestRoute{
			TestRoute: &enginev1.TestRouteResponse{
				OutboundTag: tag,
				MatchedRule: "default",
				Explanation: "Routed through active VPN outbound",
				ViaVpn:      true,
			},
		},
	}
}

func (s *Simulator) handleGetZapretStatus(_ context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
	s.mu.Lock()
	defer s.mu.Unlock()
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_GetZapretStatus{
			GetZapretStatus: &enginev1.GetZapretStatusResponse{
				Status: proto.Clone(s.zapret).(*enginev1.ZapretStatus),
			},
		},
	}
}

func (s *Simulator) handleSetZapretConfig(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	cfg := req.GetSetZapretConfig()
	if cfg == nil {
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "set_zapret_config request is required", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	stratID := strings.TrimSpace(cfg.GetStrategyId())
	if err := validateZapretStrategyID(stratID, s.zapret.GetStrategies()); err != nil {
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	prevStrat := s.zapret.GetActiveStrategyId()
	prevGF := s.zapret.GetGameFilterMode()
	prevIM := s.zapret.GetIpsetMode()
	s.zapret.ActiveStrategyId = stratID
	if gf := cfg.GetGameFilterMode(); gf != enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_UNSPECIFIED {
		s.zapret.GameFilterMode = normalizeEnum(gf, enginev1.ZapretGameFilterMode_name, enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_UNSPECIFIED)
	}
	if im := cfg.GetIpsetMode(); im != enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_UNSPECIFIED {
		s.zapret.IpsetMode = normalizeEnum(im, enginev1.ZapretIpsetMode_name, enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_UNSPECIFIED)
	}
	switch cfg.GetSelectionMode() {
	case enginev1.ZapretSelectionMode_ZAPRET_SELECTION_MODE_MANUAL:
		s.zapretManualMode = true
	case enginev1.ZapretSelectionMode_ZAPRET_SELECTION_MODE_AUTO:
		s.zapretManualMode = false
	default:
		if stratID != prevStrat || (s.zapret.GetGameFilterMode() == prevGF && s.zapret.GetIpsetMode() == prevIM) {
			s.zapretManualMode = true
		}
	}
	if s.zapret.GetGameFilterMode() != prevGF || s.zapret.GetIpsetMode() != prevIM {
		s.zapretReserves = nil
		s.zapretReserveUpdatedMs = 0
		s.zapretReserveReason = enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_NOT_READY
	} else if stratID != prevStrat {
		filtered := s.zapretReserves[:0]
		for _, r := range s.zapretReserves {
			if r.GetStrategyId() != stratID {
				filtered = append(filtered, r)
			}
		}
		s.zapretReserves = filtered
	}
	s.appendZapretHistoryLocked(enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_MANUAL_SELECTED, prevStrat, stratID, "manual_set_config", 0)
	s.syncWatchdogStatusLocked()
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_SetZapretConfig{
			SetZapretConfig: &enginev1.SetZapretConfigResponse{
				Status: proto.Clone(s.zapret).(*enginev1.ZapretStatus),
			},
		},
	}
}

func (s *Simulator) handleInstallOrUpdateZapret(_ context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.zapret.Installed = true
	if s.zapret.Version == "" {
		s.zapret.Version = "v1.10.4"
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_InstallOrUpdateZapret{
			InstallOrUpdateZapret: &enginev1.InstallOrUpdateZapretResponse{
				OperationId: fmt.Sprintf("zapret-install-%d", s.now().Unix()),
				Status:      proto.Clone(s.zapret).(*enginev1.ZapretStatus),
			},
		},
	}
}

func (s *Simulator) handleRollbackZapret(_ context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
	s.mu.Lock()
	defer s.mu.Unlock()
	if !s.zapret.GetRollbackAvailable() || s.zapret.GetPreviousVersion() == "" {
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_NOT_FOUND, "no previous zapret version available", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	s.zapret.Version, s.zapret.PreviousVersion = s.zapret.PreviousVersion, s.zapret.Version
	s.zapret.RollbackAvailable = false
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_RollbackZapret{
			RollbackZapret: &enginev1.RollbackZapretResponse{
				Status: proto.Clone(s.zapret).(*enginev1.ZapretStatus),
			},
		},
	}
}

func (s *Simulator) handleReadZapretUserList(_ context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
	s.mu.Lock()
	defer s.mu.Unlock()
	lines := append([]string(nil), s.zapretUserList...)
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_ReadZapretUserList{
			ReadZapretUserList: &enginev1.ReadZapretUserListResponse{
				Lines:   lines,
				RawText: strings.Join(lines, "\n"),
			},
		},
	}
}

func (s *Simulator) handleWriteZapretUserList(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	wReq := req.GetWriteZapretUserList()
	if wReq == nil {
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "write_zapret_user_list request is required", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	cleaned := make([]string, 0, len(wReq.GetLines()))
	for _, line := range wReq.GetLines() {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "-") || strings.ContainsAny(trimmed, "\x00;|&$`") {
			return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "invalid user list line: "+trimmed, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
		}
		cleaned = append(cleaned, trimmed)
	}
	s.mu.Lock()
	s.zapretUserList = cleaned
	s.zapretReserves = nil
	s.zapretReserveUpdatedMs = 0
	s.zapretReserveReason = enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_NOT_READY
	s.syncWatchdogStatusLocked()
	s.mu.Unlock()
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_WriteZapretUserList{
			WriteZapretUserList: &enginev1.WriteZapretUserListResponse{
				LineCount: uint32(len(cleaned)),
			},
		},
	}
}

func (s *Simulator) handleStartZapretAutoProbe(_ context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
	s.mu.Lock()
	var stepIDs []string
	for _, st := range s.zapret.GetStrategies() {
		if id := strings.TrimSpace(st.GetId()); id != "" {
			stepIDs = append(stepIDs, id)
		}
	}
	if len(stepIDs) == 0 {
		stepIDs = []string{"general_alt", "general_mgts"}
	}
	s.mu.Unlock()
	opID := s.startStepOperation(enginev1.StepTaskKind_STEP_TASK_KIND_ZAPRET_AUTO_PROBE, stepIDs)
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_StartZapretAutoProbe{
			StartZapretAutoProbe: &enginev1.StartZapretAutoProbeResponse{
				OperationId: opID,
				TotalSteps:  uint32(len(stepIDs)),
			},
		},
	}
}

func (s *Simulator) handleStartDiagnostics(_ context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
	steps := []string{"dns", "tcp", "tls", "xray_core", "tun", "zapret"}
	opID := s.startStepOperation(enginev1.StepTaskKind_STEP_TASK_KIND_DIAGNOSTICS, steps)
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_StartDiagnostics{
			StartDiagnostics: &enginev1.StartDiagnosticsResponse{
				OperationId: opID,
				TotalSteps:  uint32(len(steps)),
			},
		},
	}
}

func (s *Simulator) startStepOperation(kind enginev1.StepTaskKind, stepIDs []string) string {
	s.mu.Lock()
	if s.stepCancel != nil {
		s.stepCancel()
	}
	opID := fmt.Sprintf("step-%d", s.now().UnixNano())
	opCtx, cancel := context.WithCancel(context.Background())
	s.stepCancel = cancel
	s.stepOpID = opID
	s.mu.Unlock()

	total := uint32(len(stepIDs))
	go func() {
		for i, id := range stepIDs {
			if opCtx.Err() != nil {
				s.bus.Publish(&enginev1.EngineEvent{
					Payload: &enginev1.EngineEvent_StepProgress{
						StepProgress: &enginev1.StepProgressEvent{
							OperationId: opID,
							TaskKind:    kind,
							StepIndex:   uint32(i + 1),
							TotalSteps:  total,
							StepId:      id,
							Title:       id,
							Status:      enginev1.StepStatus_STEP_STATUS_CANCELLED,
							Finished:    true,
							Cancelled:   true,
						},
					},
				})
				return
			}
			isLast := i+1 == len(stepIDs)
			if isLast && kind == enginev1.StepTaskKind_STEP_TASK_KIND_ZAPRET_AUTO_PROBE {
				s.commitSimZapretAutoProbe(stepIDs)
			}
			s.bus.Publish(&enginev1.EngineEvent{
				Payload: &enginev1.EngineEvent_StepProgress{
					StepProgress: &enginev1.StepProgressEvent{
						OperationId: opID,
						TaskKind:    kind,
						StepIndex:   uint32(i + 1),
						TotalSteps:  total,
						StepId:      id,
						Title:       id,
						Status:      enginev1.StepStatus_STEP_STATUS_PASSED,
						ElapsedMs:   15,
						Finished:    isLast,
					},
				},
			})
		}
	}()
	return opID
}

func (s *Simulator) handleCancelStepOperation(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	opID := strings.TrimSpace(req.GetCancelStepOperation().GetOperationId())
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.stepCancel != nil && (opID == "" || opID == s.stepOpID) {
		s.stepCancel()
		s.stepCancel = nil
		return &enginev1.EngineResponse{
			Result: &enginev1.EngineResponse_CancelStepOperation{
				CancelStepOperation: &enginev1.CancelStepOperationResponse{Cancelled: true},
			},
		}
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_CancelStepOperation{
			CancelStepOperation: &enginev1.CancelStepOperationResponse{Cancelled: false},
		},
	}
}

func (s *Simulator) handleClearDiscordCache(_ context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_ClearDiscordCache{
			ClearDiscordCache: &enginev1.ClearDiscordCacheResponse{
				ClearedBranches: []string{"discord"},
				FreedBytes:      1048576,
			},
		},
	}
}

func (s *Simulator) handleGetTimeline(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	s.mu.Lock()
	defer s.mu.Unlock()
	gt := req.GetGetTimeline()
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_GetTimeline{
			GetTimeline: &enginev1.GetTimelineResponse{
				Entries: s.copyTimelineLocked(gt.GetLimit(), gt.GetBeforeId()),
			},
		},
	}
}

func (s *Simulator) handleResetNetwork(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	if !req.GetResetNetwork().GetConfirmed() {
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "reset_network confirmation required", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_ResetNetwork{
			ResetNetwork: &enginev1.ResetNetworkResponse{
				Succeeded: true,
				Summary:   "Simulated network stack reset complete",
			},
		},
	}
}

func (s *Simulator) handleExportDiagnostics(_ context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_ExportDiagnostics{
			ExportDiagnostics: &enginev1.ExportDiagnosticsResponse{
				OutputPath:    filepath.Join("C:\\ProgramData\\GungnirVPN\\diag", "gungnir-sim-diag.zip"),
				SizeBytes:     4096,
				SecretsMasked: true,
			},
		},
	}
}

func (s *Simulator) handleCheckUpdate(_ context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_CheckUpdate{
			CheckUpdate: &enginev1.CheckUpdateResponse{
				UpdateAvailable: false,
				CurrentVersion:  simEngineVersion,
				LatestVersion:   simEngineVersion,
			},
		},
	}
}

func (s *Simulator) handleDownloadUpdate(_ context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
	return simErrResp(enginev1.ErrorCode_ERROR_CODE_NOT_FOUND, "no update available in simulator", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
}

func (s *Simulator) launchReplayLocked(steps []ScenarioStep) {
	if s.closed {
		return
	}
	if s.replayCancel != nil {
		s.replayCancel()
	}
	s.replayGen++
	gen := s.replayGen
	ctx, cancel := context.WithCancel(context.Background())
	s.replayCancel = cancel
	stepsCopy := slices.Clone(steps)

	go func() {
		for _, step := range stepsCopy {
			if ctx.Err() != nil {
				return
			}
			delay := s.effectiveDelay(step.DelayMs)
			if delay > 0 {
				timer := time.NewTimer(delay)
				select {
				case <-ctx.Done():
					timer.Stop()
					return
				case <-timer.C:
				}
			}
			s.mu.Lock()
			if s.closed || s.replayGen != gen || ctx.Err() != nil {
				s.mu.Unlock()
				return
			}
			_ = s.applyStepLocked(step)
			s.mu.Unlock()
		}
	}()
}

func (s *Simulator) effectiveDelay(delayMs int) time.Duration {
	if delayMs <= 0 || s.stepScale == 0 {
		return 0
	}
	return time.Duration(float64(delayMs)*s.stepScale) * time.Millisecond
}

func (s *Simulator) applyStepLocked(step ScenarioStep) error {
	target := orchestrator.State(strings.TrimSpace(step.To))
	reason, err := parseReasonCode(step.ReasonCode)
	if err != nil {
		return err
	}
	gctx := orchestrator.GuardContext{
		HasLastGood:         step.Guard.HasLastGood,
		HasLiveCandidate:    step.Guard.HasLiveCandidate,
		LiveConfigChanged:   step.Guard.LiveConfigChanged,
		FromApplying:        step.Guard.FromApplying || s.fromApplying,
		ConsecutiveFailures: step.Guard.ConsecutiveFailures,
	}
	switch orchestrator.Event(step.Event) {
	case orchestrator.EventChannelDegraded:
		gctx.DegradeReason = reason
	case orchestrator.EventAttentionRequired:
		gctx.AttentionReason = reason
	}

	res, err := orchestrator.EvaluateTransition(s.state, orchestrator.Event(step.Event), gctx)
	if err != nil {
		return err
	}
	if res.To != target {
		return fmt.Errorf("FSM produced %s, step requested %s", res.To, target)
	}
	if err := orchestrator.ValidateDirectTransition(s.state, target); err != nil {
		return err
	}

	prev := s.state
	prevEntryID := s.status.GetActiveEntryId()
	prevOutboundTag := s.status.GetActiveOutboundTag()
	s.state = target
	if target == orchestrator.StateApplying {
		s.fromApplying = true
		if s.prevWorkingSettings == nil && s.settings != nil {
			s.prevWorkingSettings = proto.Clone(s.settings).(*enginev1.Settings)
		}
	} else if res.TransitionID == "TR-14" || target == orchestrator.StateRollback {
		s.fromApplying = false
		if s.prevWorkingSettings != nil {
			s.settings = proto.Clone(s.prevWorkingSettings).(*enginev1.Settings)
			s.prevWorkingSettings = nil
		}
	} else if target == orchestrator.StateConnectedVerified || target == orchestrator.StateIdle || target == orchestrator.StateAttention || target == orchestrator.StateFault {
		s.fromApplying = false
		s.prevWorkingSettings = nil
	}

	s.status.State = target.ToProto()
	s.updateProxyAddressLocked()
	s.status.ReasonCode = reason
	if step.ActiveEntryID != "" {
		s.status.ActiveEntryId = step.ActiveEntryID
	}
	if step.ActiveOutboundTag != "" {
		s.status.ActiveOutboundTag = step.ActiveOutboundTag
	}
	if step.ExitIP != "" {
		s.status.ExitIp = step.ExitIP
	}
	if step.ExitCountryCode != "" {
		s.status.ExitCountryCode = step.ExitCountryCode
	}
	if step.PreviousExitIP != "" {
		s.status.PreviousExitIp = step.PreviousExitIP
	}
	if step.ActiveLatencyMs != 0 {
		s.status.ActiveLatencyMs = step.ActiveLatencyMs
	}
	if step.ProbeTotal > 0 {
		s.status.ProbeTotal = step.ProbeTotal
		s.status.ProbeCompleted = step.ProbeCompleted
	}
	if step.Detail != "" {
		s.status.Detail = step.Detail
	}
	if target == orchestrator.StateConnectedVerified && s.status.ConnectedSinceUnix == 0 {
		s.status.ConnectedSinceUnix = s.now().Unix()
	}
	if target == orchestrator.StateIdle {
		s.status.ConnectedSinceUnix = 0
		s.status.ProbeCompleted = 0
		s.status.ProbeTotal = 0
		s.pendingAutoSwitch = nil
		s.lastAutoSwitch = nil
		s.quarantinedNodesCnt = 0
	}
	switch target {
	case orchestrator.StateDegraded:
		s.quarantinedNodesCnt = 1
	case orchestrator.StateSwitching:
		if orchestrator.Event(step.Event) == orchestrator.EventSwitchNode {
			s.pendingAutoSwitch = &enginev1.WatchdogAutoSwitch{
				Kind:        enginev1.WatchdogAutoSwitchKind_WATCHDOG_AUTO_SWITCH_KIND_NODE,
				FromEntryId: prevEntryID,
				ToEntryId:   s.status.GetActiveEntryId(),
				FromNodeTag: prevOutboundTag,
				ToNodeTag:   s.status.GetActiveOutboundTag(),
				ReasonCode:  reason,
			}
		} else {
			s.pendingAutoSwitch = nil
		}
	case orchestrator.StateFailover:
		s.pendingAutoSwitch = &enginev1.WatchdogAutoSwitch{
			Kind:        enginev1.WatchdogAutoSwitchKind_WATCHDOG_AUTO_SWITCH_KIND_ENTRY,
			FromEntryId: prevEntryID,
			ToEntryId:   s.status.GetActiveEntryId(),
			FromNodeTag: prevOutboundTag,
			ToNodeTag:   s.status.GetActiveOutboundTag(),
			ReasonCode:  reason,
		}
	case orchestrator.StateApplying, orchestrator.StateRollback, orchestrator.StateAttention, orchestrator.StateFault:
		s.pendingAutoSwitch = nil
	case orchestrator.StateConnectedVerified:
		if s.pendingAutoSwitch != nil {
			s.pendingAutoSwitch.ToEntryId = s.status.GetActiveEntryId()
			s.pendingAutoSwitch.ToNodeTag = s.status.GetActiveOutboundTag()
			s.pendingAutoSwitch.SwitchedAtUnixMs = s.now().UnixMilli()
			s.lastAutoSwitch = proto.Clone(s.pendingAutoSwitch).(*enginev1.WatchdogAutoSwitch)
			s.pendingAutoSwitch = nil
		}
	}
	s.syncWatchdogStatusLocked()

	s.timelineSeq++
	entry := &enginev1.TimelineEntry{
		Id:              s.timelineSeq,
		TimestampUnixMs: s.now().UnixMilli(),
		FromState:       prev.ToProto(),
		ToState:         target.ToProto(),
		ReasonCode:      reason,
		TransitionId:    res.TransitionID,
		Summary:         step.Detail,
	}
	s.timeline = append(s.timeline, entry)
	if len(s.timeline) > 256 {
		s.timeline = s.timeline[len(s.timeline)-256:]
	}

	statusSnap := proto.Clone(s.status).(*enginev1.EngineStatus)
	s.bus.Publish(&enginev1.EngineEvent{
		Payload: &enginev1.EngineEvent_StateChanged{
			StateChanged: &enginev1.StateChangedEvent{
				PreviousState: prev.ToProto(),
				CurrentState:  target.ToProto(),
				ReasonCode:    reason,
				TransitionId:  res.TransitionID,
				Status:        statusSnap,
			},
		},
	})
	s.bus.Publish(&enginev1.EngineEvent{
		Payload: &enginev1.EngineEvent_TimelineEvent{
			TimelineEvent: &enginev1.TimelineEvent{Entry: proto.Clone(entry).(*enginev1.TimelineEntry)},
		},
	})
	if step.Speed != nil {
		s.bus.Publish(&enginev1.EngineEvent{
			Payload: &enginev1.EngineEvent_Speed{
				Speed: &enginev1.SpeedEvent{
					VpnDownBps:      step.Speed.VpnDownBps,
					VpnUpBps:        step.Speed.VpnUpBps,
					DirectDownBps:   step.Speed.DirectDownBps,
					DirectUpBps:     step.Speed.DirectUpBps,
					VpnTotalRxBytes: step.Speed.VpnTotalRxBytes,
					VpnTotalTxBytes: step.Speed.VpnTotalTxBytes,
				},
			},
		})
	}

	close(s.stateCh)
	s.stateCh = make(chan struct{})
	return nil
}

func (s *Simulator) commitSimZapretAutoProbe(stepIDs []string) {
	if len(stepIDs) == 0 {
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.now()
	nowMs := now.UnixMilli()
	ttl := s.zapretReserveTTL
	if ttl <= 0 {
		ttl = 2 * time.Hour
	}
	expiresMs := now.Add(ttl).UnixMilli()
	prevStrat := s.zapret.GetActiveStrategyId()
	bestID := stepIDs[0]
	s.zapret.ActiveStrategyId = bestID
	s.zapretManualMode = false
	s.zapretQuarantined = nil
	s.zapretLastAutoProbeMs = nowMs
	s.zapretLastHealthMs = nowMs
	s.zapretLastHealthPassed = true
	s.zapretReserveUpdatedMs = nowMs

	reserves := make([]*enginev1.ZapretReserveStrategy, 0, 3)
	for i, id := range stepIDs[1:] {
		if id == bestID {
			continue
		}
		reserves = append(reserves, &enginev1.ZapretReserveStrategy{
			StrategyId:       id,
			Score:            int32(90 - i*5),
			LatencyMs:        int64(20 + i*5),
			VerifiedAtUnixMs: nowMs,
			ExpiresAtUnixMs:  expiresMs,
		})
		if len(reserves) >= 3 {
			break
		}
	}
	s.zapretReserves = reserves
	if len(reserves) > 0 {
		s.zapretReserveReason = enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_UNSPECIFIED
	} else {
		s.zapretReserveReason = enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_EMPTY
	}
	s.appendZapretHistoryLocked(enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_AUTO_PROBE_SELECTED, prevStrat, bestID, "auto_probe_selected", 15)
	s.syncWatchdogStatusLocked()
}

func (s *Simulator) appendZapretHistoryLocked(kind enginev1.ZapretWatchdogEventKind, fromID, toID, reason string, latencyMs int64) {
	rec := &enginev1.ZapretSwitchRecord{
		TimestampUnixMs: s.now().UnixMilli(),
		Kind:            kind,
		FromStrategyId:  fromID,
		ToStrategyId:    toID,
		Reason:          reason,
		LatencyMs:       latencyMs,
	}
	s.zapretHistory = append(s.zapretHistory, rec)
	if len(s.zapretHistory) > 16 {
		s.zapretHistory = append([]*enginev1.ZapretSwitchRecord(nil), s.zapretHistory[len(s.zapretHistory)-16:]...)
	}
	if reason != "" {
		s.zapretLastReason = reason
	}
	switch kind {
	case enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_AUTO_PROBE_SELECTED,
		enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_RESERVE_ACTIVATED,
		enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_MANUAL_SELECTED:
		s.zapretLastSwitch = proto.Clone(rec).(*enginev1.ZapretSwitchRecord)
	}
}

func (s *Simulator) buildZapretWatchdogStatusLocked(active bool) *enginev1.ZapretWatchdogStatus {
	mode := s.status.GetMode()
	if mode != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET && mode != enginev1.ConnectionMode_CONNECTION_MODE_HYBRID {
		return nil
	}
	nowMs := s.now().UnixMilli()
	ttlMs := s.zapretReserveTTL.Milliseconds()
	if ttlMs <= 0 {
		ttlMs = (2 * time.Hour).Milliseconds()
	}

	reserves := make([]*enginev1.ZapretReserveStrategy, 0, len(s.zapretReserves))
	hadExpired := false
	for _, r := range s.zapretReserves {
		if r.GetExpiresAtUnixMs() > 0 && nowMs >= r.GetExpiresAtUnixMs() {
			hadExpired = true
			continue
		}
		reserves = append(reserves, proto.Clone(r).(*enginev1.ZapretReserveStrategy))
	}

	var expiresAtMs int64
	if len(reserves) > 0 {
		expiresAtMs = reserves[0].GetExpiresAtUnixMs()
	} else if s.zapretReserveUpdatedMs > 0 {
		expiresAtMs = s.zapretReserveUpdatedMs + ttlMs
	}

	unavailReason := enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_UNSPECIFIED
	if len(reserves) == 0 {
		switch {
		case !active:
			unavailReason = enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_INACTIVE
		case s.zapretManualMode:
			unavailReason = enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_MANUAL_MODE
		case hadExpired:
			unavailReason = enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_EXPIRED
		case s.zapretReserveReason != enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_UNSPECIFIED:
			unavailReason = s.zapretReserveReason
		default:
			unavailReason = enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_NOT_READY
		}
	}

	quars := make([]*enginev1.ZapretQuarantinedStrategy, 0, len(s.zapretQuarantined))
	for _, q := range s.zapretQuarantined {
		if q.GetUntilUnixMs() > nowMs {
			quars = append(quars, proto.Clone(q).(*enginev1.ZapretQuarantinedStrategy))
		}
	}

	hist := make([]*enginev1.ZapretSwitchRecord, 0, len(s.zapretHistory))
	for _, h := range s.zapretHistory {
		hist = append(hist, proto.Clone(h).(*enginev1.ZapretSwitchRecord))
	}

	var lastSwitch *enginev1.ZapretSwitchRecord
	if s.zapretLastSwitch != nil {
		lastSwitch = proto.Clone(s.zapretLastSwitch).(*enginev1.ZapretSwitchRecord)
	}

	var nextCheckMs int64
	if active {
		intervalMs := int64(45000)
		if s.settings.GetWatchdogProfile() == enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO {
			intervalMs = 120000
		}
		nextCheckMs = nowMs + intervalMs
	}

	return &enginev1.ZapretWatchdogStatus{
		Active:                   active,
		ActiveStrategyId:         s.zapret.GetActiveStrategyId(),
		ManualMode:               s.zapretManualMode,
		Reserves:                 reserves,
		ReserveTtlMs:             ttlMs,
		ReserveUpdatedAtUnixMs:   s.zapretReserveUpdatedMs,
		ReserveExpiresAtUnixMs:   expiresAtMs,
		ReserveUnavailableReason: unavailReason,
		LastHealthCheckUnixMs:    s.zapretLastHealthMs,
		LastHealthCheckPassed:    s.zapretLastHealthPassed,
		LastAutoProbeAtUnixMs:    s.zapretLastAutoProbeMs,
		NextHealthCheckUnixMs:    nextCheckMs,
		QuarantinedCount:         uint32(len(quars)),
		Quarantined:              quars,
		LastSwitch:               lastSwitch,
		History:                  hist,
		LastReason:               s.zapretLastReason,
	}
}

func (s *Simulator) syncWatchdogStatusLocked() {
	if s.status == nil {
		return
	}
	active := s.state == orchestrator.StateConnectedUnverified ||
		s.state == orchestrator.StateConnectedVerified ||
		s.state == orchestrator.StateDegraded ||
		s.state == orchestrator.StateApplying ||
		s.state == orchestrator.StateRollback ||
		s.state == orchestrator.StateVerifying ||
		s.state == orchestrator.StateSwitching
	zapretWD := s.buildZapretWatchdogStatusLocked(active)

	if s.status.GetMode() == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
		s.status.Watchdog = &enginev1.WatchdogStatus{
			StandbyUnavailableReason: enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_ZAPRET_MODE,
			Zapret:                   zapretWD,
		}
		return
	}
	if !active {
		s.status.Watchdog = &enginev1.WatchdogStatus{
			StandbyUnavailableReason: enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_INACTIVE,
			Zapret:                   zapretWD,
		}
		return
	}
	effProfile := enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL
	if s.settings.GetWatchdogProfile() == enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO {
		effProfile = enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO
	}
	wd := &enginev1.WatchdogStatus{
		Active:                true,
		CurrentNodeTag:        s.status.GetActiveOutboundTag(),
		EffectiveProfile:      effProfile,
		ThresholdsSource:      enginev1.WatchdogThresholdsSource_WATCHDOG_THRESHOLDS_SOURCE_BUILTIN,
		QuarantinedNodesCount: s.quarantinedNodesCnt,
		Zapret:                zapretWD,
	}
	if s.lastAutoSwitch != nil {
		wd.LastAutoSwitch = proto.Clone(s.lastAutoSwitch).(*enginev1.WatchdogAutoSwitch)
	}
	var activeSrv *enginev1.ServerSummary
	for _, srv := range s.servers {
		if srv.GetEntryId() == s.status.GetActiveEntryId() {
			activeSrv = srv
			break
		}
	}
	if activeSrv == nil || activeSrv.GetServerClass() != enginev1.ServerClass_SERVER_CLASS_POOL || activeSrv.GetNodeCount() <= 1 {
		wd.StandbyUnavailableReason = enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_NO_POOL
	} else if s.state == orchestrator.StateConnectedVerified && s.quarantinedNodesCnt == 0 {
		ttlMs := int64(30000)
		if effProfile == enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO {
			ttlMs = 45000
		}
		nowMs := s.now().UnixMilli()
		standbyTag := "proxy-de-2"
		if s.status.GetActiveOutboundTag() == standbyTag {
			standbyTag = "proxy-de-3"
		}
		wd.StandbyNodeTag = standbyTag
		wd.StandbyTtlMs = ttlMs
		wd.StandbyUpdatedAtUnixMs = nowMs
		wd.StandbyExpiresAtUnixMs = nowMs + ttlMs
	} else if s.quarantinedNodesCnt > 0 && activeSrv.GetNodeCount() <= 2 {
		wd.StandbyUnavailableReason = enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_QUARANTINED
	} else {
		wd.StandbyUnavailableReason = enginev1.WatchdogStandbyUnavailableReason_WATCHDOG_STANDBY_UNAVAILABLE_REASON_NOT_READY
	}
	s.status.Watchdog = wd
}

func (s *Simulator) copyTimelineLocked(limit uint32, beforeID uint64) []*enginev1.TimelineEntry {
	if limit == 0 {
		limit = 50
	}
	out := make([]*enginev1.TimelineEntry, 0, min(int(limit), len(s.timeline)))
	for i := len(s.timeline) - 1; i >= 0; i-- {
		e := s.timeline[i]
		if beforeID > 0 && e.GetId() >= beforeID {
			continue
		}
		out = append(out, proto.Clone(e).(*enginev1.TimelineEntry))
		if uint32(len(out)) >= limit {
			break
		}
	}
	return out
}

func validateZapretStrategyID(id string, manifest []*enginev1.ZapretStrategy) error {
	if id == "" {
		return errors.New("strategy_id is required")
	}
	if strings.HasPrefix(id, "-") ||
		strings.Contains(id, "..") ||
		strings.ContainsAny(id, `/\ ;&|$`+"`\"'\n\r\t") {
		return fmt.Errorf("invalid strategy_id %q: raw CLI flags or path traversal forbidden", id)
	}
	for _, st := range manifest {
		if st.GetId() == id {
			return nil
		}
	}
	return fmt.Errorf("unknown zapret strategy_id %q", id)
}

func (s *Simulator) updateProxyAddressLocked() {
	s.status.SystemProxyAddress = ""
	if s.status.GetMode() == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET ||
		s.settings.GetTransportMode() != enginev1.TransportMode_TRANSPORT_MODE_SYSTEM_PROXY {
		return
	}
	switch s.status.GetState() {
	case orchestrator.StateConnectedVerified.ToProto(), orchestrator.StateConnectedUnverified.ToProto():
		s.status.SystemProxyAddress = "127.0.0.1:18080"
	}
}

func validateSimSettings(s *enginev1.Settings) error {
	if s == nil {
		return errors.New("settings payload is required")
	}
	if _, ok := enginev1.TransportMode_name[int32(s.GetTransportMode())]; !ok {
		return errors.New("invalid transport_mode")
	}
	if s.GetMtu() != 0 && (s.GetMtu() < 576 || s.GetMtu() > 9000) {
		return fmt.Errorf("invalid mtu %d", s.GetMtu())
	}
	if dns := strings.TrimSpace(s.GetBootstrapDns()); dns != "" {
		if _, err := netip.ParseAddr(dns); err != nil {
			return fmt.Errorf("invalid bootstrap_dns %q: %w", dns, err)
		}
	}
	if rules := s.GetRules(); rules != nil {
		for _, rule := range rules.GetAppRules() {
			trimmed := strings.TrimSpace(rule)
			if trimmed == "" ||
				strings.HasPrefix(trimmed, "-") ||
				strings.Contains(trimmed, "..") ||
				strings.ContainsAny(trimmed, `/\;&|$`+"`") {
				return fmt.Errorf("invalid app_rule %q", rule)
			}
		}
	}
	return nil
}

func normalizeSimSettings(s *enginev1.Settings) *enginev1.Settings {
	cp := proto.Clone(s).(*enginev1.Settings)
	if cp.TransportMode == enginev1.TransportMode_TRANSPORT_MODE_UNSPECIFIED {
		cp.TransportMode = enginev1.TransportMode_TRANSPORT_MODE_TUN
	}
	cp.DefaultMode = normalizeEnum(cp.DefaultMode, enginev1.ConnectionMode_name, enginev1.ConnectionMode_CONNECTION_MODE_VPN)
	cp.WatchdogProfile = normalizeEnum(cp.WatchdogProfile, enginev1.WatchdogPowerProfile_name, enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_UNSPECIFIED)
	cp.Ipv6Policy = normalizeEnum(cp.Ipv6Policy, enginev1.Ipv6Policy_name, enginev1.Ipv6Policy_IPV6_POLICY_UNSPECIFIED)
	if cp.Mtu == 0 {
		cp.Mtu = 1420
	}
	if cp.Rules != nil {
		cp.Rules.Mode = normalizeEnum(cp.Rules.Mode, enginev1.RulesMode_name, enginev1.RulesMode_RULES_MODE_UNSPECIFIED)
		cp.Rules.AppPolicy = normalizeEnum(cp.Rules.AppPolicy, enginev1.AppRoutingPolicy_name, enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_UNSPECIFIED)
		for _, dr := range cp.Rules.DomainRules {
			if dr != nil {
				dr.Action = normalizeEnum(dr.Action, enginev1.DomainRuleAction_name, enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_UNSPECIFIED)
			}
		}
	}
	return cp
}

func normalizeEnum[E ~int32](v E, names map[int32]string, fallback E) E {
	if _, ok := names[int32(v)]; !ok {
		return fallback
	}
	return v
}

func simErrResp(code enginev1.ErrorCode, msg string, reason enginev1.ReasonCode) *enginev1.EngineResponse {
	return rpc.ErrorResponse(code, msg, reason)
}

func simErrorEnvelope(requestID string, code enginev1.ErrorCode, msg string, reason enginev1.ReasonCode) *enginev1.EngineEnvelope {
	return rpc.ErrorEnvelope(requestID, code, msg, reason)
}
