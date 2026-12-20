package enginesim

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"strings"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/backup"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

func (s *Simulator) handleSetActiveSubscription(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	id := req.GetSetActiveSubscription().GetSubscriptionId()
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, sub := range s.subscriptions {
		if sub.GetId() == id {
			s.subscription = sub
			return &enginev1.EngineResponse{Result: &enginev1.EngineResponse_SetActiveSubscription{SetActiveSubscription: &enginev1.SetActiveSubscriptionResponse{ActiveSubscriptionId: id}}}
		}
	}
	return simErrResp(enginev1.ErrorCode_ERROR_CODE_NOT_FOUND, "subscription not found", 0)
}

func (s *Simulator) handleAddManualServer(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	m := req.GetAddManualServer()
	if m == nil || len(m.GetUri()) > 16384 {
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "invalid manual server", 0)
	}
	e, err := subscription.ParseVLESSLink(m.GetUri(), m.GetName())
	if err != nil {
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, err.Error(), 0)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, srv := range s.servers {
		if srv.GetEntryId() == e.EntryID {
			return &enginev1.EngineResponse{Result: &enginev1.EngineResponse_AddManualServer{AddManualServer: &enginev1.AddManualServerResponse{Server: proto.Clone(srv).(*enginev1.ServerSummary)}}}
		}
	}
	srv := e.ToProto()
	srv.IsManual = true
	s.servers = append(s.servers, srv)
	s.manualURIs[e.EntryID] = m.GetUri()
	return &enginev1.EngineResponse{Result: &enginev1.EngineResponse_AddManualServer{AddManualServer: &enginev1.AddManualServerResponse{Server: proto.Clone(srv).(*enginev1.ServerSummary)}}}
}

func (s *Simulator) handleDeleteManualServer(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	id := req.GetDeleteManualServer().GetServerId()
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, ok := s.manualURIs[id]; !ok {
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_NOT_FOUND, "manual server not found", 0)
	}
	delete(s.manualURIs, id)
	for i, srv := range s.servers {
		if srv.GetEntryId() == id {
			s.servers = append(s.servers[:i], s.servers[i+1:]...)
			break
		}
	}
	if s.status.ActiveEntryId == id {
		s.status.ActiveEntryId = ""
	}
	return &enginev1.EngineResponse{Result: &enginev1.EngineResponse_DeleteManualServer{DeleteManualServer: &enginev1.DeleteManualServerResponse{Deleted: true}}}
}

func (s *Simulator) handleExportSettingsBackup(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	s.mu.Lock()
	defer s.mu.Unlock()
	raw, err := protojson.Marshal(s.settings)
	if err != nil {
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_INTERNAL, "settings encoding failed", 0)
	}
	doc := backup.Document{SchemaVersion: 1, Settings: raw, Favorites: []string{}, Zapret: backup.Zapret{StrategyID: s.zapret.GetActiveStrategyId(), GameFilterMode: int32(s.zapret.GetGameFilterMode()), IpsetMode: int32(s.zapret.GetIpsetMode())}}
	for _, srv := range s.servers {
		if srv.GetIsFavorite() {
			doc.Favorites = append(doc.Favorites, srv.GetEntryId())
		}
		if req.GetExportSettingsBackup().GetIncludeSecrets() {
			if uri := s.manualURIs[srv.GetEntryId()]; uri != "" {
				doc.ManualServers = append(doc.ManualServers, backup.ManualServer{Name: srv.GetRemarks(), URI: uri})
			}
		}
	}
	if req.GetExportSettingsBackup().GetIncludeSecrets() {
		for _, sub := range s.subscriptions {
			if u := s.subURLs[sub.GetId()]; u != "" {
				doc.Subscriptions = append(doc.Subscriptions, backup.Subscription{Title: sub.GetTitle(), URL: u})
			}
		}
	}
	payload, err := backup.Encode(doc)
	if err != nil {
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, err.Error(), 0)
	}
	return &enginev1.EngineResponse{Result: &enginev1.EngineResponse_ExportSettingsBackup{ExportSettingsBackup: &enginev1.ExportSettingsBackupResponse{Payload: payload}}}
}

func (s *Simulator) handleImportSettingsBackup(_ context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	doc, settings, err := backup.Parse(req.GetImportSettingsBackup().GetPayload())
	if err != nil {
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, err.Error(), 0)
	}
	if err := validateSimSettings(settings); err != nil {
		return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, err.Error(), 0)
	}
	entries := make([]subscription.ServerEntry, 0, len(doc.ManualServers))
	for _, m := range doc.ManualServers {
		e, err := subscription.ParseVLESSLink(m.URI, m.Name)
		if err != nil {
			return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, err.Error(), 0)
		}
		entries = append(entries, e)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if doc.Zapret.StrategyID != "" && doc.Zapret.StrategyID != s.zapret.GetActiveStrategyId() {
		if err := validateZapretStrategyID(doc.Zapret.StrategyID, s.zapret.GetStrategies()); err != nil {
			return simErrResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, err.Error(), 0)
		}
	}
	s.settings = normalizeSimSettings(settings)
	s.updateProxyAddressLocked()
	for _, sub := range doc.Subscriptions {
		sum := sha256.Sum256([]byte(strings.TrimSpace(sub.URL)))
		id := "sub-" + hex.EncodeToString(sum[:8])
		found := false
		for _, prior := range s.subscriptions {
			if prior.GetId() == id {
				found = true
				break
			}
		}
		if !found {
			s.subscriptions = append(s.subscriptions, &enginev1.SubscriptionInfo{Id: id, Title: sub.Title})
		}
		s.subURLs[id] = sub.URL
	}
	if s.subscription == nil && len(s.subscriptions) > 0 {
		s.subscription = s.subscriptions[0]
	}
	for i, e := range entries {
		if _, ok := s.manualURIs[e.EntryID]; !ok {
			srv := e.ToProto()
			srv.IsManual = true
			s.servers = append(s.servers, srv)
		}
		s.manualURIs[e.EntryID] = doc.ManualServers[i].URI
	}
	favorites := make(map[string]bool, len(doc.Favorites))
	for _, id := range doc.Favorites {
		favorites[id] = true
	}
	for _, srv := range s.servers {
		srv.IsFavorite = favorites[srv.GetEntryId()]
	}
	if doc.Zapret.StrategyID != "" {
		s.zapret.ActiveStrategyId = doc.Zapret.StrategyID
		s.zapret.GameFilterMode = enginev1.ZapretGameFilterMode(doc.Zapret.GameFilterMode)
		s.zapret.IpsetMode = enginev1.ZapretIpsetMode(doc.Zapret.IpsetMode)
	}
	return &enginev1.EngineResponse{Result: &enginev1.EngineResponse_ImportSettingsBackup{ImportSettingsBackup: &enginev1.ImportSettingsBackupResponse{SubscriptionsImported: uint32(len(doc.Subscriptions)), ManualServersImported: uint32(len(doc.ManualServers))}}}
}
