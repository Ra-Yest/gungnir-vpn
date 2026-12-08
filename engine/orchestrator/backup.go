package orchestrator

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/url"
	"strings"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/backup"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
	"google.golang.org/protobuf/encoding/protojson"
)

func (a *Actor) ExportSettingsBackup(ctx context.Context, includeSecrets bool) ([]byte, error) {
	if a.cfg.subStore == nil {
		return nil, errors.New("backup store unavailable")
	}
	settings, err := a.GetSettings(ctx)
	if err != nil {
		return nil, err
	}
	rawSettings, err := protojson.Marshal(settings)
	if err != nil {
		return nil, err
	}
	doc := backup.Document{SchemaVersion: 1, Settings: rawSettings, Favorites: []string{}}
	if a.cfg.zapret != nil {
		z := a.cfg.zapret.Status(ctx)
		if z != nil {
			doc.Zapret = backup.Zapret{StrategyID: z.GetActiveStrategyId(), GameFilterMode: int32(z.GetGameFilterMode()), IpsetMode: int32(z.GetIpsetMode())}
		}
	}
	servers, err := a.cfg.subStore.ListServers(ctx, "", false, "")
	if err != nil {
		return nil, err
	}
	for _, srv := range servers {
		if srv.IsFavorite {
			doc.Favorites = append(doc.Favorites, srv.EntryID)
		}
		if includeSecrets && srv.IsManual {
			if a.cfg.vault == nil {
				return nil, errors.New("backup Vault unavailable")
			}
			uri, err := a.cfg.vault.GetSecret(ctx, srv.SecretRef)
			if err != nil {
				return nil, err
			}
			doc.ManualServers = append(doc.ManualServers, backup.ManualServer{Name: srv.Remarks, URI: string(uri)})
		}
	}
	if includeSecrets {
		if a.cfg.vault == nil {
			return nil, errors.New("backup Vault unavailable")
		}
		subs, err := a.cfg.subStore.ListSubscriptions(ctx)
		if err != nil {
			return nil, err
		}
		for _, sub := range subs {
			if sub.URLSecretRef == "" {
				continue
			}
			u, err := a.cfg.vault.GetSecret(ctx, sub.URLSecretRef)
			if err != nil {
				return nil, err
			}
			doc.Subscriptions = append(doc.Subscriptions, backup.Subscription{Title: sub.Title, URL: string(u)})
		}
	}
	return backup.Encode(doc)
}

func (a *Actor) ImportSettingsBackup(ctx context.Context, payload []byte) (uint32, uint32, error) {
	if a.cfg.subStore == nil {
		return 0, 0, errors.New("backup store unavailable")
	}
	doc, settings, err := backup.Parse(payload)
	if err != nil {
		return 0, 0, fmt.Errorf("%w: %v", ErrInvalidArgument, err)
	}
	if err := validateSettings(settings); err != nil {
		return 0, 0, err
	}
	for _, sub := range doc.Subscriptions {
		u, err := url.Parse(sub.URL)
		if err != nil || u.Host == "" || (u.Scheme != "https" && u.Scheme != "http") {
			return 0, 0, ErrInvalidArgument
		}
	}
	for _, manual := range doc.ManualServers {
		if _, err := subscription.ParseVLESSLink(manual.URI, manual.Name); err != nil {
			return 0, 0, ErrInvalidArgument
		}
	}
	if (len(doc.Subscriptions) > 0 || len(doc.ManualServers) > 0) && a.cfg.vault == nil {
		return 0, 0, errors.New("backup Vault unavailable")
	}
	var subCount, manualCount uint32
	for _, sub := range doc.Subscriptions {
		sum := sha256.Sum256([]byte(strings.TrimSpace(sub.URL)))
		id := "sub-" + hex.EncodeToString(sum[:8])
		ref := "sub:" + id
		if err := a.cfg.vault.PutSecret(ctx, ref, []byte(sub.URL)); err != nil {
			return subCount, manualCount, err
		}
		if err := a.cfg.subStore.SaveImportedSubscription(ctx, id, sub.Title, ref); err != nil {
			return subCount, manualCount, err
		}
		subCount++
	}
	for _, manual := range doc.ManualServers {
		if _, err := a.AddManualServer(ctx, manual.URI, manual.Name); err != nil {
			return subCount, manualCount, err
		}
		manualCount++
	}
	favorites := make(map[string]bool, len(doc.Favorites))
	for _, id := range doc.Favorites {
		favorites[id] = true
	}
	servers, err := a.cfg.subStore.ListServers(ctx, "", false, "")
	if err != nil {
		return subCount, manualCount, err
	}
	for _, srv := range servers {
		if srv.IsFavorite != favorites[srv.EntryID] {
			if err := a.cfg.subStore.SetFavorite(ctx, srv.EntryID, favorites[srv.EntryID]); err != nil {
				return subCount, manualCount, err
			}
		}
	}
	if _, _, err := a.SetSettings(ctx, settings); err != nil {
		return subCount, manualCount, err
	}
	if z, ok := a.cfg.zapret.(interface {
		SetConfig(context.Context, *enginev1.SetZapretConfigRequest) (*enginev1.ZapretStatus, error)
	}); ok && doc.Zapret.StrategyID != "" {
		_, err := z.SetConfig(ctx, &enginev1.SetZapretConfigRequest{StrategyId: doc.Zapret.StrategyID, GameFilterMode: enginev1.ZapretGameFilterMode(doc.Zapret.GameFilterMode), IpsetMode: enginev1.ZapretIpsetMode(doc.Zapret.IpsetMode)})
		if err != nil {
			return subCount, manualCount, err
		}
	}
	return subCount, manualCount, nil
}
