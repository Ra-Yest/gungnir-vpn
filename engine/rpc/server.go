package rpc

import (
	"context"
	"errors"
	"io"
	"strings"
	"sync"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
	"github.com/gungnir-vpn/gungnir-vpn/engine/update"
	"google.golang.org/protobuf/proto"
)

const (
	ProtocolVersion uint32 = 1
	EngineVersion          = "1.1.1"
)

// DefaultFeatures lists the capabilities advertised in HelloResponse.
var DefaultFeatures = []string{
	"protobuf-v3",
	"events-seq-gap",
	"prewarm-cache",
	"hwid-404",
	"rollback-15s",
}

// Canonical EngineRequest.method oneof names for RegisterHandler hooks.
const (
	MethodHello                 = "hello"
	MethodGetSnapshot           = "get_snapshot"
	MethodConnect               = "connect"
	MethodDisconnect            = "disconnect"
	MethodResetError            = "reset_error"
	MethodSubscribeEvents       = "subscribe_events"
	MethodAddSubscription       = "add_subscription"
	MethodRefreshSubscription   = "refresh_subscription"
	MethodDeleteSubscription    = "delete_subscription"
	MethodSetActiveSubscription = "set_active_subscription"
	MethodAddManualServer       = "add_manual_server"
	MethodDeleteManualServer    = "delete_manual_server"
	MethodExportSettingsBackup  = "export_settings_backup"
	MethodImportSettingsBackup  = "import_settings_backup"
	MethodListServers           = "list_servers"
	MethodSelectServer          = "select_server"
	MethodToggleFavorite        = "toggle_favorite"
	MethodPingServers           = "ping_servers"
	MethodCancelPing            = "cancel_ping"
	MethodGetSettings           = "get_settings"
	MethodSetSettings           = "set_settings"
	MethodResetHwid             = "reset_hwid"
	MethodTestRoute             = "test_route"
	MethodGetZapretStatus       = "get_zapret_status"
	MethodSetZapretConfig       = "set_zapret_config"
	MethodInstallOrUpdateZap    = "install_or_update_zapret"
	MethodRollbackZapret        = "rollback_zapret"
	MethodReadZapretUserList    = "read_zapret_user_list"
	MethodWriteZapretUserList   = "write_zapret_user_list"
	MethodStartZapretAutoProbe  = "start_zapret_auto_probe"
	MethodCancelStepOperation   = "cancel_step_operation"
	MethodClearDiscordCache     = "clear_discord_cache"
	MethodStartDiagnostics      = "start_diagnostics"
	MethodGetTimeline           = "get_timeline"
	MethodResetNetwork          = "reset_network"
	MethodExportDiagnostics     = "export_diagnostics"
	MethodCheckUpdate           = "check_update"
	MethodDownloadUpdate        = "download_update"
)

// HandlerFunc processes an EngineRequest and returns an EngineResponse.
type HandlerFunc func(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse

// UpdateChecker checks GitHub Releases (or a configured endpoint) for newer app releases.
type UpdateChecker interface {
	CheckUpdate(ctx context.Context, includePrerelease bool) (*enginev1.CheckUpdateResponse, error)
}

// UpdateDownloader downloads and verifies an available app update installer.
type UpdateDownloader interface {
	DownloadUpdate(ctx context.Context, includePrerelease bool, destDir string) (*enginev1.DownloadUpdateResponse, error)
}

// ServerOption configures the RPC Server.
type ServerOption func(*Server)

// WithLibXray sets the libxray.Adapter reported by Hello.
func WithLibXray(a libxray.Adapter) ServerOption {
	return func(s *Server) { s.adapter = a }
}

// WithEventBus injects a custom EventBus (e.g. custom clock or small buffer for overflow tests).
func WithEventBus(b *EventBus) ServerOption {
	return func(s *Server) { s.bus = b }
}

// WithFeatures appends or overrides HelloResponse features.
func WithFeatures(features []string) ServerOption {
	return func(s *Server) { s.features = append([]string(nil), features...) }
}

// WithClock overrides the clock used by the default EventBus.
func WithClock(now func() time.Time) ServerOption {
	return func(s *Server) { s.now = now }
}

// WithUpdateChecker injects an UpdateChecker used by MethodCheckUpdate.
func WithUpdateChecker(u UpdateChecker) ServerOption {
	return func(s *Server) { s.updateChecker = u }
}

// WithUpdateDownloadDir sets the destination directory for verified update installers.
func WithUpdateDownloadDir(dir string) ServerOption {
	return func(s *Server) { s.updateDownloadDir = dir }
}

// WithEngineVersion overrides the engine version reported by HelloResponse and default update checker.
func WithEngineVersion(version string) ServerOption {
	return func(s *Server) {
		if trimmed := strings.TrimSpace(version); trimmed != "" {
			s.engineVersion = trimmed
		}
	}
}

// Server exposes length-prefixed binary Protobuf RPC handling over any stream
// or byte slice, with extensible RegisterHandler hooks for downstream modules.
type Server struct {
	actor             *orchestrator.Actor
	adapter           libxray.Adapter
	bus               *EventBus
	features          []string
	now               func() time.Time
	engineVersion     string
	updateChecker     UpdateChecker
	updateDownloadDir string

	mu       sync.RWMutex
	handlers map[string]HandlerFunc
	unsub    func()
}

// NewServer constructs an RPC Server bound to actor and registers core T-06 handlers.
func NewServer(actor *orchestrator.Actor, opts ...ServerOption) *Server {
	s := &Server{
		actor:         actor,
		adapter:       libxray.NewNativeAdapter(),
		features:      append([]string(nil), DefaultFeatures...),
		now:           time.Now,
		engineVersion: EngineVersion,
		handlers:      make(map[string]HandlerFunc),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(s)
		}
	}
	if s.bus == nil {
		s.bus = NewEventBus(defaultSubscriberBuffer, s.now)
	}
	if s.updateChecker == nil {
		if checker, err := update.NewChecker(update.CheckerConfig{CurrentVersion: s.engineVersion}); err == nil {
			s.updateChecker = checker
		}
	}
	s.registerCoreHandlers()
	if actor != nil {
		s.unsub = actor.AddListener(func(ev *enginev1.EngineEvent) {
			s.bus.Publish(ev)
		})
	}
	return s
}

// Close detaches the actor event listener.
func (s *Server) Close() {
	if s.unsub != nil {
		s.unsub()
		s.unsub = nil
	}
}

// Bus returns the server's EventBus.
func (s *Server) Bus() *EventBus {
	return s.bus
}

// RegisterHandler registers or overrides the handler for an EngineRequest method
// oneof name (e.g. MethodStartDiagnostics, MethodCheckUpdate, MethodGetZapretStatus).
func (s *Server) RegisterHandler(methodName string, fn HandlerFunc) {
	if methodName == "" || fn == nil {
		return
	}
	s.mu.Lock()
	s.handlers[methodName] = fn
	s.mu.Unlock()
}

// PublishEvent publishes an event through the server's EventBus (with <= 1 Hz Speed throttling).
func (s *Server) PublishEvent(ev *enginev1.EngineEvent) uint64 {
	return s.bus.Publish(ev)
}

func (s *Server) requireActor(fn HandlerFunc) HandlerFunc {
	return func(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
		if s.actor == nil {
			return ErrorResponse(enginev1.ErrorCode_ERROR_CODE_UNAVAILABLE, "actor unavailable", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
		}
		return fn(ctx, req)
	}
}

func (s *Server) registerCoreHandlers() {
	s.RegisterHandler(MethodHello, s.handleHello)
	s.RegisterHandler(MethodGetSnapshot, s.requireActor(s.handleGetSnapshot))
	s.RegisterHandler(MethodConnect, s.requireActor(s.handleConnect))
	s.RegisterHandler(MethodDisconnect, s.requireActor(s.handleDisconnect))
	s.RegisterHandler(MethodResetError, s.requireActor(s.handleResetError))
	s.RegisterHandler(MethodSubscribeEvents, s.handleSubscribeEvents)

	s.RegisterHandler(MethodAddSubscription, s.requireActor(s.handleAddSubscription))
	s.RegisterHandler(MethodRefreshSubscription, s.requireActor(s.handleRefreshSubscription))
	s.RegisterHandler(MethodDeleteSubscription, s.requireActor(s.handleDeleteSubscription))
	s.RegisterHandler(MethodSetActiveSubscription, s.requireActor(s.handleSetActiveSubscription))
	s.RegisterHandler(MethodAddManualServer, s.requireActor(s.handleAddManualServer))
	s.RegisterHandler(MethodDeleteManualServer, s.requireActor(s.handleDeleteManualServer))
	s.RegisterHandler(MethodExportSettingsBackup, s.requireActor(s.handleExportSettingsBackup))
	s.RegisterHandler(MethodImportSettingsBackup, s.requireActor(s.handleImportSettingsBackup))
	s.RegisterHandler(MethodListServers, s.requireActor(s.handleListServers))
	s.RegisterHandler(MethodSelectServer, s.requireActor(s.handleSelectServer))
	s.RegisterHandler(MethodToggleFavorite, s.requireActor(s.handleToggleFavorite))
	s.RegisterHandler(MethodPingServers, s.requireActor(s.handlePingServers))
	s.RegisterHandler(MethodCancelPing, s.requireActor(s.handleCancelPing))

	s.RegisterHandler(MethodGetSettings, s.requireActor(s.handleGetSettings))
	s.RegisterHandler(MethodSetSettings, s.requireActor(s.handleSetSettings))
	s.RegisterHandler(MethodResetHwid, s.requireActor(s.handleResetHwid))
	s.RegisterHandler(MethodTestRoute, s.requireActor(s.handleTestRoute))
	s.RegisterHandler(MethodGetTimeline, s.requireActor(s.handleGetTimeline))
	s.RegisterHandler(MethodCheckUpdate, s.handleCheckUpdate)
	s.RegisterHandler(MethodDownloadUpdate, s.handleDownloadUpdate)
}

var methodOneofDesc = (&enginev1.EngineRequest{}).ProtoReflect().Descriptor().Oneofs().ByName("method")

// HandleEnvelope dispatches a decoded EngineEnvelope and always echoes the caller's exact request_id.
func (s *Server) HandleEnvelope(ctx context.Context, env *enginev1.EngineEnvelope) *enginev1.EngineEnvelope {
	if env == nil {
		return errorEnvelope("", enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "nil envelope", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	reqID := env.GetRequestId()
	req := env.GetRequest()
	if req == nil {
		return errorEnvelope(reqID, enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "missing request body", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}

	which := req.ProtoReflect().WhichOneof(methodOneofDesc)
	if which == nil {
		return errorEnvelope(reqID, enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "missing or unknown request method", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}

	s.mu.RLock()
	h, ok := s.handlers[string(which.Name())]
	s.mu.RUnlock()
	if !ok {
		return errorEnvelope(reqID, enginev1.ErrorCode_ERROR_CODE_UNKNOWN_METHOD, "method not registered: "+string(which.Name()), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}

	resp := h(ctx, req)
	if resp == nil {
		return errorEnvelope(reqID, enginev1.ErrorCode_ERROR_CODE_INTERNAL, "handler returned nil response", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	return &enginev1.EngineEnvelope{
		RequestId: reqID,
		Body:      &enginev1.EngineEnvelope_Response{Response: resp},
	}
}

// HandleBytes processes a single raw Protobuf EngineEnvelope payload (<= 256 KiB).
func (s *Server) HandleBytes(ctx context.Context, payload []byte) ([]byte, error) {
	if len(payload) == 0 {
		return nil, ErrEmptyFrame
	}
	if uint32(len(payload)) > MaxFrameBytes {
		return nil, ErrFrameTooLarge
	}
	var env enginev1.EngineEnvelope
	if err := proto.Unmarshal(payload, &env); err != nil {
		errResp := errorEnvelope("", enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "malformed protobuf envelope: "+err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
		return proto.Marshal(errResp)
	}
	respEnv := s.HandleEnvelope(ctx, &env)
	return proto.Marshal(respEnv)
}

// ServeConn serves length-prefixed Protobuf RPC requests and optional subscribed
// event streams on rw until EOF, framing error, or ctx cancellation.
func (s *Server) ServeConn(ctx context.Context, rw io.ReadWriteCloser) error {
	return ServeStream(ctx, rw, ConnServeConfig{
		Bus:            s.bus,
		HandleEnvelope: s.HandleEnvelope,
	})
}

func (s *Server) handleHello(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	h := req.GetHello()
	xrayVer, _ := s.adapter.XrayVersion()
	compatible := h.GetProtocolVersion() == 0 || h.GetProtocolVersion() == ProtocolVersion
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_Hello{
			Hello: &enginev1.HelloResponse{
				ProtocolVersion: ProtocolVersion,
				Compatible:      compatible,
				EngineVersion:   s.engineVersion,
				XrayVersion:     xrayVer,
				LibxrayVersion:  libxray.LibXrayVersion,
				Features:        append([]string(nil), s.features...),
			},
		},
	}
}

func (s *Server) handleGetSnapshot(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	snap, err := s.actor.Snapshot(ctx, req.GetGetSnapshot())
	if err != nil {
		return mapErrResp(err)
	}
	snap.CurrentSeq = s.bus.CurrentSeq()
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_GetSnapshot{GetSnapshot: snap},
	}
}

func (s *Server) handleConnect(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	status, err := s.actor.Connect(ctx, req.GetConnect())
	if err != nil {
		return mapErrResp(err)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_Connect{Connect: &enginev1.ConnectResponse{Status: status}},
	}
}

func (s *Server) handleDisconnect(ctx context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
	status, err := s.actor.Disconnect(ctx)
	if err != nil {
		return mapErrResp(err)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_Disconnect{Disconnect: &enginev1.DisconnectResponse{Status: status}},
	}
}

func (s *Server) handleResetError(ctx context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
	status, err := s.actor.ResetError(ctx)
	if err != nil {
		return mapErrResp(err)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_ResetError{ResetError: &enginev1.ResetErrorResponse{Status: status}},
	}
}

func (s *Server) handleSubscribeEvents(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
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

func (s *Server) handleAddSubscription(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	res, err := s.actor.AddSubscription(ctx, req.GetAddSubscription())
	if err != nil {
		return mapErrResp(err)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_AddSubscription{AddSubscription: res},
	}
}

func (s *Server) handleRefreshSubscription(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	res, err := s.actor.RefreshSubscription(ctx, req.GetRefreshSubscription())
	if err != nil {
		return mapErrResp(err)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_RefreshSubscription{RefreshSubscription: res},
	}
}

func (s *Server) handleDeleteSubscription(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	deleted, err := s.actor.DeleteSubscription(ctx, req.GetDeleteSubscription().GetSubscriptionId())
	if err != nil {
		return mapErrResp(err)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_DeleteSubscription{
			DeleteSubscription: &enginev1.DeleteSubscriptionResponse{Deleted: deleted},
		},
	}
}

func (s *Server) handleSetActiveSubscription(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	id, err := s.actor.SetActiveSubscription(ctx, req.GetSetActiveSubscription().GetSubscriptionId())
	if err != nil {
		return mapErrResp(err)
	}
	return &enginev1.EngineResponse{Result: &enginev1.EngineResponse_SetActiveSubscription{SetActiveSubscription: &enginev1.SetActiveSubscriptionResponse{ActiveSubscriptionId: id}}}
}

func (s *Server) handleAddManualServer(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	m := req.GetAddManualServer()
	if m == nil {
		return mapErrResp(orchestrator.ErrInvalidArgument)
	}
	server, err := s.actor.AddManualServer(ctx, m.GetUri(), m.GetName())
	if err != nil {
		return mapErrResp(err)
	}
	return &enginev1.EngineResponse{Result: &enginev1.EngineResponse_AddManualServer{AddManualServer: &enginev1.AddManualServerResponse{Server: server}}}
}

func (s *Server) handleDeleteManualServer(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	m := req.GetDeleteManualServer()
	if m == nil {
		return mapErrResp(orchestrator.ErrInvalidArgument)
	}
	deleted, err := s.actor.DeleteManualServer(ctx, m.GetServerId())
	if err != nil {
		return mapErrResp(err)
	}
	return &enginev1.EngineResponse{Result: &enginev1.EngineResponse_DeleteManualServer{DeleteManualServer: &enginev1.DeleteManualServerResponse{Deleted: deleted}}}
}

func (s *Server) handleExportSettingsBackup(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	payload, err := s.actor.ExportSettingsBackup(ctx, req.GetExportSettingsBackup().GetIncludeSecrets())
	if err != nil {
		return mapErrResp(err)
	}
	return &enginev1.EngineResponse{Result: &enginev1.EngineResponse_ExportSettingsBackup{ExportSettingsBackup: &enginev1.ExportSettingsBackupResponse{Payload: payload}}}
}

func (s *Server) handleImportSettingsBackup(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	m := req.GetImportSettingsBackup()
	if m == nil {
		return mapErrResp(orchestrator.ErrInvalidArgument)
	}
	subs, manuals, err := s.actor.ImportSettingsBackup(ctx, m.GetPayload())
	if err != nil {
		return mapErrResp(err)
	}
	return &enginev1.EngineResponse{Result: &enginev1.EngineResponse_ImportSettingsBackup{ImportSettingsBackup: &enginev1.ImportSettingsBackupResponse{SubscriptionsImported: subs, ManualServersImported: manuals}}}
}

func (s *Server) handleListServers(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	res, err := s.actor.ListServers(ctx, req.GetListServers())
	if err != nil {
		return mapErrResp(err)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_ListServers{ListServers: res},
	}
}

func (s *Server) handleSelectServer(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	res, err := s.actor.SelectServer(ctx, req.GetSelectServer())
	if err != nil {
		return mapErrResp(err)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_SelectServer{SelectServer: res},
	}
}

func (s *Server) handleToggleFavorite(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	tf := req.GetToggleFavorite()
	if err := s.actor.ToggleFavorite(ctx, tf.GetEntryId(), tf.GetIsFavorite()); err != nil {
		return mapErrResp(err)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_ToggleFavorite{
			ToggleFavorite: &enginev1.ToggleFavoriteResponse{
				EntryId:    tf.GetEntryId(),
				IsFavorite: tf.GetIsFavorite(),
			},
		},
	}
}

func (s *Server) handlePingServers(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	res, err := s.actor.PingServers(ctx, req.GetPingServers())
	if err != nil {
		return mapErrResp(err)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_PingServers{PingServers: res},
	}
}

func (s *Server) handleCancelPing(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	cancelled, err := s.actor.CancelPing(ctx, req.GetCancelPing().GetOperationId())
	if err != nil {
		return mapErrResp(err)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_CancelPing{
			CancelPing: &enginev1.CancelPingResponse{Cancelled: cancelled},
		},
	}
}

func (s *Server) handleGetSettings(ctx context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
	settings, err := s.actor.GetSettings(ctx)
	if err != nil {
		return mapErrResp(err)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_GetSettings{
			GetSettings: &enginev1.GetSettingsResponse{Settings: settings},
		},
	}
}

func (s *Server) handleSetSettings(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	setReq := req.GetSetSettings()
	if setReq == nil || setReq.GetSettings() == nil {
		return errResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "settings payload is required", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	saved, hotApplied, err := s.actor.SetSettings(ctx, setReq.GetSettings())
	if err != nil {
		return mapErrResp(err)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_SetSettings{
			SetSettings: &enginev1.SetSettingsResponse{
				Settings:   saved,
				HotApplied: hotApplied,
			},
		},
	}
}

func (s *Server) handleResetHwid(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	res, err := s.actor.ResetHwid(ctx, req.GetResetHwid())
	if err != nil {
		return mapErrResp(err)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_ResetHwid{ResetHwid: res},
	}
}

func (s *Server) handleTestRoute(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	trReq := req.GetTestRoute()
	if trReq == nil {
		return errResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "test_route request is required", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	res, err := s.actor.TestRoute(ctx, trReq)
	if err != nil {
		return mapErrResp(err)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_TestRoute{TestRoute: res},
	}
}

func (s *Server) handleGetTimeline(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	gt := req.GetGetTimeline()
	entries, err := s.actor.Timeline(ctx, gt.GetLimit(), gt.GetBeforeId())
	if err != nil {
		return mapErrResp(err)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_GetTimeline{
			GetTimeline: &enginev1.GetTimelineResponse{Entries: entries},
		},
	}
}

func (s *Server) handleCheckUpdate(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	cu := req.GetCheckUpdate()
	if cu == nil {
		return errResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "check_update request is required", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	if s.updateChecker == nil {
		return errResp(enginev1.ErrorCode_ERROR_CODE_UNAVAILABLE, "update checker unavailable", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	res, err := s.updateChecker.CheckUpdate(ctx, cu.GetIncludePrerelease())
	if err != nil {
		return mapUpdateErrResp(err)
	}
	if res == nil {
		return errResp(enginev1.ErrorCode_ERROR_CODE_INTERNAL, "update checker returned nil response", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_CheckUpdate{CheckUpdate: res},
	}
}

func (s *Server) handleDownloadUpdate(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	du := req.GetDownloadUpdate()
	if du == nil {
		return errResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "download_update request is required", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	if s.updateChecker == nil {
		return errResp(enginev1.ErrorCode_ERROR_CODE_UNAVAILABLE, "update checker unavailable", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	downloader, ok := s.updateChecker.(UpdateDownloader)
	if !ok {
		return errResp(enginev1.ErrorCode_ERROR_CODE_UNAVAILABLE, "update downloader unavailable", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	res, err := downloader.DownloadUpdate(ctx, du.GetIncludePrerelease(), s.updateDownloadDir)
	if err != nil {
		return mapUpdateErrResp(err)
	}
	if res == nil {
		return errResp(enginev1.ErrorCode_ERROR_CODE_INTERNAL, "update downloader returned nil response", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_DownloadUpdate{DownloadUpdate: res},
	}
}

func mapUpdateErrResp(err error) *enginev1.EngineResponse {
	switch {
	case errors.Is(err, context.Canceled):
		return errResp(enginev1.ErrorCode_ERROR_CODE_CANCELLED, err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	case errors.Is(err, context.DeadlineExceeded):
		return errResp(enginev1.ErrorCode_ERROR_CODE_TIMEOUT, err.Error(), enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT)
	case errors.Is(err, update.ErrAlreadyUpToDate):
		return errResp(enginev1.ErrorCode_ERROR_CODE_NOT_FOUND, err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	case errors.Is(err, update.ErrInvalidMetadata),
		errors.Is(err, update.ErrMissingSHA256),
		errors.Is(err, update.ErrInvalidSHA256),
		errors.Is(err, update.ErrSHA256Mismatch),
		errors.Is(err, update.ErrDowngradeVersion),
		errors.Is(err, update.ErrInvalidSemver),
		errors.Is(err, update.ErrInsecureURL),
		errors.Is(err, update.ErrNoInstallerAsset):
		return errResp(enginev1.ErrorCode_ERROR_CODE_INTERNAL, err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	default:
		return errResp(enginev1.ErrorCode_ERROR_CODE_UNAVAILABLE, err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
}

func mapErrResp(err error) *enginev1.EngineResponse {
	switch {
	case errors.Is(err, store.ErrNotFound), errors.Is(err, orchestrator.ErrNoServersAvailable):
		return errResp(enginev1.ErrorCode_ERROR_CODE_NOT_FOUND, err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	case errors.Is(err, libxray.ErrXrayRunning):
		return errResp(enginev1.ErrorCode_ERROR_CODE_LIFECYCLE_LOCKED, err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	case errors.Is(err, orchestrator.ErrHwidResetForbidden):
		return errResp(enginev1.ErrorCode_ERROR_CODE_PERMISSION_DENIED, err.Error(), enginev1.ReasonCode_REASON_CODE_HWID_LIMIT)
	case errors.Is(err, orchestrator.ErrConfirmationNeeded),
		errors.Is(err, orchestrator.ErrInvalidArgument),
		errors.Is(err, orchestrator.ErrInvalidTransition),
		errors.Is(err, orchestrator.ErrForbiddenTransition),
		errors.Is(err, store.ErrInvalidStoreArgument):
		return errResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	case errors.Is(err, context.Canceled):
		return errResp(enginev1.ErrorCode_ERROR_CODE_CANCELLED, err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	case errors.Is(err, context.DeadlineExceeded):
		return errResp(enginev1.ErrorCode_ERROR_CODE_TIMEOUT, err.Error(), enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT)
	default:
		return errResp(enginev1.ErrorCode_ERROR_CODE_INTERNAL, err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
}

func errResp(code enginev1.ErrorCode, msg string, reason enginev1.ReasonCode) *enginev1.EngineResponse {
	return ErrorResponse(code, msg, reason)
}

func errorEnvelope(requestID string, code enginev1.ErrorCode, msg string, reason enginev1.ReasonCode) *enginev1.EngineEnvelope {
	return ErrorEnvelope(requestID, code, msg, reason)
}
