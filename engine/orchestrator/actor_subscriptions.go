package orchestrator

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net/netip"
	"slices"
	"strings"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/netwatch"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
)

// AddSubscription stores the subscription URL in the DPAPI Vault, fetches via Happy Eyeballs,
// parses entries, saves via SQLite UPSERT, and prewarms patched configs + probeConfigs by hash.
func (a *Actor) AddSubscription(ctx context.Context, req *enginev1.AddSubscriptionRequest) (*enginev1.AddSubscriptionResponse, error) {
	if req == nil || strings.TrimSpace(req.GetUrl()) == "" {
		return nil, fmt.Errorf("%w: subscription url is required", ErrInvalidArgument)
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

	_, parsed, parseErr, err := a.fetchAndParseWithStubFallback(ctx, subID, rawURL, hwid, tunnelVerified, probeCfg)
	if err != nil {
		return &enginev1.AddSubscriptionResponse{
			ReasonCode: enginev1.ReasonCode_REASON_CODE_SUB_FETCH_FAIL,
		}, nil
	}
	if parsed != nil && parsed.HTTPAssessment.IsAttention {
		title := parsed.Metadata.ProfileTitle
		if title == "" {
			title = titleOverride
		}
		subRec := store.StoredSubscription{
			ID:           subID,
			Title:        title,
			URLSecretRef: secretRef,
			XHWID:        hwid,
		}
		_ = a.cfg.subStore.SaveSubscription(ctx, subRec, parsed)
		a.setActiveSubscription(ctx, subID)
		reason := parsed.HTTPAssessment.ReasonCode
		if shouldPreserveActiveTunnelOnStub(status, reason, a.hasNonStubServers(subID)) {
			log.Printf("orchestrator: subscription %s returned %v during refresh while tunnel is active and cached servers exist; keeping active tunnel", subID, reason)
		} else {
			_ = a.ReportAttention(ctx, reason, "subscription HTTP 404 or stub requires attention")
		}
		storedSub, _ := a.cfg.subStore.GetSubscription(ctx, subID)
		subProto := a.subscriptionToProto(storedSub)
		return &enginev1.AddSubscriptionResponse{
			Subscription: subProto,
			ReasonCode:   reason,
		}, nil
	}
	if parsed != nil && !parsed.HTTPAssessment.IsAttention && parsed.HTTPAssessment.ReasonCode == enginev1.ReasonCode_REASON_CODE_SUB_FETCH_FAIL {
		subRec := store.StoredSubscription{
			ID:           subID,
			Title:        titleOverride,
			URLSecretRef: secretRef,
			XHWID:        hwid,
		}
		_ = a.cfg.subStore.SaveSubscription(ctx, subRec, parsed)
		storedSub, _ := a.cfg.subStore.GetSubscription(ctx, subID)
		return &enginev1.AddSubscriptionResponse{
			Subscription: a.subscriptionToProto(storedSub),
			ReasonCode:   enginev1.ReasonCode_REASON_CODE_SUB_FETCH_FAIL,
		}, nil
	}
	if parseErr != nil {
		log.Printf("orchestrator: subscription %s parse failed: %v", subID, parseErr)
		a.recordDiagnosticTimeline(ctx, enginev1.ReasonCode_REASON_CODE_CONFIG_INVALID, fmt.Sprintf("subscription %s parse failed: %v", subID, parseErr))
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
	a.setActiveSubscription(ctx, subID)

	storedSub, err := a.cfg.subStore.GetSubscription(ctx, subID)
	if err != nil {
		return nil, err
	}
	if _, subAttn := subscriptionAttentionReason(storedSub); !subAttn && !IsAttentionReason(parsed.Expiry.TargetReason) {
		a.clearSubscriptionAttentionIfRecovered(ctx)
	}
	servers, err := a.cfg.subStore.ListServers(ctx, subID, false, "")
	if err != nil {
		return nil, err
	}

	// Prewarm patched configs + probeConfigs by hash for every non-stub server.
	a.prewarmServers(servers, settings, settings.GetDefaultMode())

	subProto := a.subscriptionToProto(storedSub)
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
			TransportMode:  settings.GetTransportMode(),
			Rules:          settings.GetRules(),
			MTU:            settings.GetMtu(),
			BootstrapDNS:   settings.GetBootstrapDns(),
			Ipv6Policy:     settings.GetIpv6Policy(),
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
	if err := a.materializeServer(a.ctx, &srv); err != nil {
		return nil, err
	}
	probeTarget := pickProbeTargetTag(srv, targetTag)
	key := ComputePrewarmKey(srv.RawJSON, settings, mode, probeTarget)
	if cache != nil {
		if art, ok := cache.Get(key); ok && art.PatchResult != nil {
			return art.PatchResult, nil
		}
	}
	patchRes, err := a.cfg.patcher.Patch(srv.RawJSON, patcher.PatchOptions{
		Mode:           mode,
		TransportMode:  settings.GetTransportMode(),
		Rules:          settings.GetRules(),
		MTU:            settings.GetMtu(),
		BootstrapDNS:   settings.GetBootstrapDns(),
		Ipv6Policy:     settings.GetIpv6Policy(),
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
	subs, err := a.cfg.subStore.ListSubscriptions(ctx)
	if err != nil {
		return false, err
	}
	nextID := ""
	if len(subs) > 0 {
		nextID = subs[0].ID
	}
	_ = a.do(ctx, func(st *actorState) {
		if st.activeSubID == trimmed {
			st.activeSubID = nextID
			st.activeEntryID = ""
			_ = saveSessionState(a.ctx, a.cfg.store, &persistedSession{
				ActiveMode: st.mode,
				Settings:   st.settings,
			}, a.cfg.now())
		}
	})
	return true, nil
}

func (a *Actor) SetActiveSubscription(ctx context.Context, id string) (string, error) {
	if a.cfg.subStore == nil || id == "manual" || strings.TrimSpace(id) == "" {
		return "", ErrInvalidArgument
	}
	if _, err := a.cfg.subStore.GetSubscription(ctx, id); err != nil {
		return "", err
	}
	a.setActiveSubscription(ctx, id)
	return id, nil
}

// AddManualServer keeps the credential in Vault and only metadata in SQLite.
func (a *Actor) AddManualServer(ctx context.Context, uri, name string) (*enginev1.ServerSummary, error) {
	if a.cfg.subStore == nil || a.cfg.vault == nil {
		return nil, errors.New("orchestrator: store and vault are required")
	}
	if len(uri) > 16*1024 || len(name) > 256 {
		return nil, ErrInvalidArgument
	}
	entry, err := subscription.ParseVLESSLink(uri, name)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidArgument, err)
	}
	ref := "manual_server:" + entry.EntryID
	if err := a.cfg.vault.PutSecret(ctx, ref, []byte(uri)); err != nil {
		return nil, err
	}
	if err := a.cfg.subStore.SaveManualServer(ctx, entry, ref); err != nil {
		_ = a.cfg.vault.DeleteSecret(ctx, ref)
		return nil, err
	}
	stored, err := a.cfg.subStore.GetServer(ctx, entry.EntryID)
	if err != nil {
		return nil, err
	}
	return stored.ToProto(), nil
}

func (a *Actor) DeleteManualServer(ctx context.Context, id string) (bool, error) {
	if a.cfg.subStore == nil || a.cfg.vault == nil {
		return false, errors.New("orchestrator: store and vault are required")
	}
	srv, err := a.cfg.subStore.GetServer(ctx, id)
	if err != nil {
		return false, err
	}
	if !srv.IsManual {
		return false, ErrInvalidArgument
	}
	status, err := a.Status(ctx)
	if err != nil {
		return false, err
	}
	if status.GetActiveEntryId() == id && a.isCoreActiveForPing(ctx) {
		if _, err := a.Disconnect(ctx); err != nil {
			return false, err
		}
	}
	ref, err := a.cfg.subStore.DeleteManualServer(ctx, id)
	if err != nil {
		return false, err
	}
	if err := a.cfg.vault.DeleteSecret(ctx, ref); err != nil {
		return false, err
	}
	_, err = callActor(a, ctx, func(st *actorState) bool {
		if st.activeEntryID == id {
			st.activeEntryID = ""
			st.activeTag = ""
			st.activeSubID = ""
			_ = saveSessionState(a.ctx, a.cfg.store, &persistedSession{ActiveMode: st.mode, Settings: st.settings}, a.cfg.now())
		}
		return true
	})
	return err == nil, err
}

func (a *Actor) materializeServer(ctx context.Context, srv *store.StoredServer) error {
	if !srv.IsManual {
		return nil
	}
	if a.cfg.vault == nil || srv.SecretRef != "manual_server:"+srv.EntryID {
		return ErrInvalidArgument
	}
	uri, err := a.cfg.vault.GetSecret(ctx, srv.SecretRef)
	if err != nil {
		return err
	}
	entry, err := subscription.ParseVLESSLink(string(uri), srv.Remarks)
	if err != nil {
		return err
	}
	if entry.EntryID != srv.EntryID {
		return ErrInvalidArgument
	}
	srv.RawJSON, srv.Nodes = entry.RawJSON, entry.Nodes
	return nil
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
	if req == nil || strings.TrimSpace(req.GetEntryId()) == "" {
		return nil, fmt.Errorf("%w: entry_id is required", ErrInvalidArgument)
	}
	if a.cfg.subStore == nil {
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
		st.selectServerSeq++
		st.activeEntryID = srv.EntryID
		st.activeSubID = srv.SubscriptionID
		if !IsActiveState(st.state) && st.state != StateStopping {
			st.activeTag = pickServerTargetTag(*srv, "")
			st.coreOwnerEntryID = srv.EntryID
		}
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
	trimmed := strings.TrimSpace(entryID)
	if trimmed == "" {
		return fmt.Errorf("%w: entry_id is required", ErrInvalidArgument)
	}
	return a.cfg.subStore.SetFavorite(ctx, trimmed, fav)
}

func (a *Actor) isCoreActiveForPing(ctx context.Context) bool {
	if a.stopUnconfirmed.Load() || a.cfg.adapter.GetXrayState() == libxray.StateRunning || (a.cfg.runner != nil && a.cfg.runner.IsRunning()) {
		return true
	}
	active, err := callActor(a, ctx, func(st *actorState) bool {
		return IsActiveState(st.state) || st.state == StateStopping
	})
	return err != nil || active
}

// PingServers runs stopped-core PingBatch in batches <= 5 with PingProgressEvent streaming.
func (a *Actor) PingServers(ctx context.Context, req *enginev1.PingServersRequest) (*enginev1.PingServersResponse, error) {
	if a.cfg.subStore == nil {
		return nil, errors.New("orchestrator: store is required")
	}
	if a.isCoreActiveForPing(ctx) {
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

	type probeItem struct {
		entryID  string
		probeCfg *patcher.ProbeConfig
	}
	list := make([]probeItem, 0, len(targets))
	for _, s := range targets {
		if err := a.materializeServer(ctx, &s); err != nil {
			return nil, err
		}
		pc, pErr := patcher.BuildProbeConfig(s.RawJSON, pickProbeTargetTag(s, ""))
		if pErr != nil {
			log.Printf("orchestrator: ping build probe config %s failed: %v", s.EntryID, pErr)
			continue
		}
		list = append(list, probeItem{entryID: s.EntryID, probeCfg: pc})
	}

	opID := fmt.Sprintf("ping-%d", a.cfg.now().UnixNano())
	actualTotal := uint32(len(list))
	if actualTotal == 0 {
		return &enginev1.PingServersResponse{OperationId: opID, Total: 0}, nil
	}

	pingCtx, cancel := context.WithCancel(a.ctx)
	active, err := callActor(a, ctx, func(st *actorState) bool {
		if IsActiveState(st.state) || st.state == StateStopping {
			return true
		}
		cancelFn(&st.pingCancel)
		st.pingCancel = cancel
		st.pingOpID = opID
		return false
	})
	if err != nil {
		cancel()
		return nil, err
	}
	if active {
		cancel()
		return nil, libxray.ErrXrayRunning
	}

	pingURL := a.cfg.pingURL
	go func() {
		defer cancel()
		var completed uint32
		emitCancelled := func() {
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
		}

		for start := 0; start < len(list); start += libxray.MaxPingBatchConfigs {
			end := min(start+libxray.MaxPingBatchConfigs, len(list))
			cfgs := make([]string, 0, end-start)
			for i := start; i < end; i++ {
				cfgs = append(cfgs, string(list[i].probeCfg.JSON))
			}
			blocked, results, err := a.pingBatchSerialized(pingCtx, libxray.PingBatchRequest{
				Configs: cfgs,
				URL:     pingURL,
				Timeout: 4 * time.Second,
			}, func() bool { return a.coreSessionActive.Load() })
			if blocked || pingCtx.Err() != nil || a.coreSessionActive.Load() || (err != nil && errors.Is(err, libxray.ErrXrayRunning)) {
				emitCancelled()
				return
			}
			if err != nil {
				log.Printf("orchestrator: ping batch (%d..%d) failed: %v", start, end, err)
			}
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
					} else if r.Error != "" {
						log.Printf("orchestrator: ping %s failed: %s", eid, r.Error)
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
		Total:       actualTotal,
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
	return &enginev1.ResetHwidResponse{Hwid: a.subscriptionToProto(updated).GetHwid()}, nil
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
			entryID:      a.sessionEntryID(st),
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
			if err := a.materializeServer(ctx, srv); err != nil {
				return nil, err
			}
			if res, err := a.cfg.patcher.Patch(srv.RawJSON, patcher.PatchOptions{
				Mode:          snap.mode,
				TransportMode: snap.settings.GetTransportMode(),
				Rules:         snap.settings.GetRules(),
				MTU:          snap.settings.GetMtu(),
				BootstrapDNS: snap.settings.GetBootstrapDns(),
				Ipv6Policy:   snap.settings.GetIpv6Policy(),
				ZapretDir:    a.cfg.zapretDir,
			}); err == nil {
				cfg = res.Config
			}
		}
	}

	if cfg == nil {
		const syntheticProxyJSON = `{"outbounds":[{"tag":"proxy","protocol":"socks","settings":{"servers":[{"address":"198.51.100.1","port":443}]}}]}`
		if res, pErr := a.cfg.patcher.Patch([]byte(syntheticProxyJSON), patcher.PatchOptions{
			Mode:          snap.mode,
			TransportMode: snap.settings.GetTransportMode(),
			Rules:         snap.settings.GetRules(),
			MTU:          snap.settings.GetMtu(),
			BootstrapDNS: snap.settings.GetBootstrapDns(),
			Ipv6Policy:   snap.settings.GetIpv6Policy(),
			ZapretDir:    a.cfg.zapretDir,
			FixedPorts:   &patcher.AllocatedPorts{ProbePort: 28001, MetricsPort: 28002, APIPort: 28003, SystemProxyPort: 28004},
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
		subID, err := a.resolveActiveSubscriptionID(ctx)
		if err != nil && !errors.Is(err, store.ErrNotFound) {
			return nil, err
		}
		if subID != "manual" {
			resp.ActiveSubscriptionId = subID
		}
		subs, err := a.cfg.subStore.ListSubscriptions(ctx)
		if err != nil {
			return nil, err
		}
		for i := range subs {
			p := a.subscriptionToProto(&subs[i])
			p.IsActive = subs[i].ID == subID
			resp.Subscriptions = append(resp.Subscriptions, p)
		}
		if subID != "" && subID != "manual" {
			sub, sErr := a.cfg.subStore.GetSubscription(ctx, subID)
			if sErr != nil && !errors.Is(sErr, store.ErrNotFound) {
				return nil, sErr
			}
			if sub != nil {
				resp.Subscription = a.subscriptionToProto(sub)
			}
			if req == nil || req.GetIncludeServers() {
				rows, lErr := a.cfg.subStore.ListServers(ctx, "", false, "")
				if lErr != nil {
					return nil, lErr
				}
				resp.Servers = make([]*enginev1.ServerSummary, 0, len(rows))
				for _, r := range rows {
					resp.Servers = append(resp.Servers, r.ToProto())
				}
			}
		}
		if (subID == "" || subID == "manual") && (req == nil || req.GetIncludeServers()) {
			rows, lErr := a.cfg.subStore.ListServers(ctx, "manual", false, "")
			if lErr != nil {
				return nil, lErr
			}
			for _, r := range rows {
				resp.Servers = append(resp.Servers, r.ToProto())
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

func (a *Actor) setActiveSubscription(ctx context.Context, subID string) {
	_ = a.do(ctx, func(st *actorState) {
		st.activeSubID = subID
		_ = saveSessionState(a.ctx, a.cfg.store, &persistedSession{
			ActiveSubscriptionID: st.activeSubID,
			ActiveEntryID:        st.activeEntryID,
			ActiveMode:           st.mode,
			Settings:             st.settings,
		}, a.cfg.now())
	})
}

func (a *Actor) clearSubscriptionAttentionIfRecovered(ctx context.Context) {
	_ = a.do(ctx, func(st *actorState) {
		if st.state != StateAttention || !isSubscriptionAttentionCode(st.reason) {
			return
		}
		if _, err := a.transition(st, EventUserResetOrReconnect, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "working subscription recovered from attention"); err == nil {
			st.consecutiveStartFailures = 0
			st.lastCoreCrashReason = enginev1.ReasonCode_REASON_CODE_UNSPECIFIED
			st.lastCoreCrashDetail = ""
			st.fromApplying = false
			st.fromNetSwap = false
		}
	})
}

func isSubscriptionAttentionCode(code enginev1.ReasonCode) bool {
	switch code {
	case enginev1.ReasonCode_REASON_CODE_HWID_LIMIT,
		enginev1.ReasonCode_REASON_CODE_SUB_STUB,
		enginev1.ReasonCode_REASON_CODE_SUB_EXPIRED,
		enginev1.ReasonCode_REASON_CODE_SUB_QUOTA:
		return true
	default:
		return false
	}
}

func (a *Actor) subscriptionToProto(sub *store.StoredSubscription) *enginev1.SubscriptionInfo {
	if sub == nil {
		return nil
	}
	p := sub.ToProto()
	if p.Hwid == nil {
		p.Hwid = &enginev1.HwidInfo{}
	}
	if strings.TrimSpace(p.Hwid.DeviceModel) == "" {
		p.Hwid.DeviceModel = a.cfg.deviceModel
	}
	if strings.TrimSpace(p.Hwid.DeviceOs) == "" {
		p.Hwid.DeviceOs = a.cfg.deviceOS
	}
	return p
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
		if err := a.materializeServer(a.ctx, srv); err != nil {
			return nil, err
		}
		return []store.StoredServer{*srv}, nil
	}
	rows, err := a.cfg.subStore.ListServers(a.ctx, subID, false, "")
	if err != nil {
		return nil, err
	}
	out := make([]store.StoredServer, 0, len(rows))
	var lastMatErr error
	for _, r := range rows {
		if r.Class != subscription.ClassStub {
			if err := a.materializeServer(a.ctx, &r); err != nil {
				log.Printf("orchestrator: skipping unmaterializable candidate %s: %v", r.EntryID, err)
				lastMatErr = err
				continue
			}
			out = append(out, r)
		}
	}
	if len(out) == 0 && lastMatErr != nil {
		return nil, lastMatErr
	}
	sortCandidateServers(out)
	return out, nil
}

var stubFallbackUserAgents = []string{"Happ/3.0", "v2rayN/7.0", "HiddifyNext/2.0", "v2rayNG/1.9"}

func (a *Actor) fetchAndParseWithStubFallback(
	ctx context.Context,
	subID, rawURL, hwid string,
	tunnelVerified bool,
	probeCfg *netwatch.ProbeProxyConfig,
) (*netwatch.FetchResult, *subscription.ParsedSubscription, error, error) {
	doFetchAndParse := func(userAgent string) (*netwatch.FetchResult, *subscription.ParsedSubscription, error, error) {
		res, err := a.cfg.fetcher.Fetch(ctx, netwatch.FetchRequest{
			URL:            rawURL,
			UserAgent:      userAgent,
			HWID:           hwid,
			DeviceOS:       a.cfg.deviceOS,
			VerOS:          a.cfg.verOS,
			DeviceModel:    a.cfg.deviceModel,
			TunnelVerified: tunnelVerified,
			ProbeProxy:     probeCfg,
		})
		if err != nil {
			return nil, nil, nil, err
		}
		parsed, parseErr := a.cfg.parser.Parse(ctx, subscription.ParseInput{
			SubscriptionID:        subID,
			StatusCode:            res.StatusCode,
			Headers:               res.Headers,
			Body:                  res.Body,
			FallbackServerNowUnix: a.cfg.now().Unix(),
		})
		return res, parsed, parseErr, nil
	}

	res, parsed, parseErr, err := doFetchAndParse("")
	if err != nil || !shouldRetryStubWithFallbackUA(parsed) {
		return res, parsed, parseErr, err
	}

	log.Printf(
		"orchestrator: subscription %s returned stub with default user-agent (status=%d entries=%d hwid_active=%v hwid_not_supported=%v); retrying with compatible user-agents",
		subID, res.StatusCode, len(parsed.Entries),
		parsed.HTTPAssessment.HwidActive, parsed.HTTPAssessment.HwidNotSupported,
	)
	for _, ua := range stubFallbackUserAgents {
		altRes, altParsed, altParseErr, altErr := doFetchAndParse(ua)
		if altErr != nil || altParsed == nil {
			continue
		}
		if !shouldRetryStubWithFallbackUA(altParsed) &&
			(!altParsed.HTTPAssessment.IsAttention || altParsed.HTTPAssessment.HwidMaxDevicesReached) {
			log.Printf(
				"orchestrator: subscription %s recovered with user-agent %q (status=%d entries=%d hwid_active=%v hwid_max=%v)",
				subID, ua, altRes.StatusCode, len(altParsed.Entries),
				altParsed.HTTPAssessment.HwidActive, altParsed.HTTPAssessment.HwidMaxDevicesReached,
			)
			return altRes, altParsed, altParseErr, nil
		}
	}
	log.Printf("orchestrator: subscription %s still returned stub after fallback user-agents", subID)
	return res, parsed, parseErr, nil
}

func shouldRetryStubWithFallbackUA(parsed *subscription.ParsedSubscription) bool {
	if parsed == nil {
		return false
	}
	return parsed.HTTPAssessment.ReasonCode == enginev1.ReasonCode_REASON_CODE_SUB_STUB &&
		!parsed.HTTPAssessment.HwidMaxDevicesReached &&
		(parsed.HasOnlyStubs || parsed.HTTPAssessment.HwidNotSupported)
}

func shouldPreserveActiveTunnelOnStub(status *enginev1.EngineStatus, reason enginev1.ReasonCode, hasCachedRealServers bool) bool {
	if !hasCachedRealServers || reason != enginev1.ReasonCode_REASON_CODE_SUB_STUB || status == nil {
		return false
	}
	switch status.GetState() {
	case enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED,
		enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_UNVERIFIED,
		enginev1.ConnectionState_CONNECTION_STATE_DEGRADED,
		enginev1.ConnectionState_CONNECTION_STATE_VERIFYING:
		return true
	default:
		return false
	}
}

func (a *Actor) hasNonStubServers(subID string) bool {
	if a.cfg.subStore == nil {
		return false
	}
	rows, err := a.cfg.subStore.ListServers(a.ctx, subID, false, "")
	if err != nil || len(rows) == 0 {
		return false
	}
	for _, r := range rows {
		if r.Class != subscription.ClassStub {
			return true
		}
	}
	return false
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
	if len(srv.BalancerTags) > 0 {
		return srv.BalancerTags[0]
	}
	if srv.ActiveOutboundTag != "" {
		return srv.ActiveOutboundTag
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
