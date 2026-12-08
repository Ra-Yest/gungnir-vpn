package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
)

// SaveManualServer stores only non-secret metadata. The caller must put its URI
// in Vault before this transaction and remove it if the transaction fails.
func (ss *SubscriptionStore) SaveManualServer(ctx context.Context, e subscription.ServerEntry, secretRef string) error {
	if e.SubscriptionID != "manual" || !strings.HasPrefix(e.EntryID, "manual-") || secretRef != "manual_server:"+e.EntryID || len(e.Nodes) != 1 {
		return fmt.Errorf("%w: invalid manual server", ErrInvalidStoreArgument)
	}
	n := e.Nodes[0]
	tx, err := ss.store.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err = tx.ExecContext(ctx, `INSERT OR IGNORE INTO subscriptions(id,title) VALUES('manual','Manual')`); err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, `INSERT INTO servers(entry_id,subscription_id,remarks,server_class,node_count,raw_json,is_manual,secret_ref,host,port,protocol,transport,sni) VALUES(?, 'manual', ?, ?, 1, '', 1, ?, ?, ?, ?, ?, ?) ON CONFLICT(entry_id) DO UPDATE SET remarks=excluded.remarks`, e.EntryID, e.Remarks, int32(e.Class.ToProto()), secretRef, n.Address, n.Port, n.Protocol, n.Transport, n.SNI)
	if err != nil {
		return err
	}
	return tx.Commit()
}

func (ss *SubscriptionStore) DeleteManualServer(ctx context.Context, id string) (string, error) {
	var ref string
	tx, err := ss.store.db.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, `SELECT secret_ref FROM servers WHERE entry_id = ? AND is_manual = 1`, id).Scan(&ref)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", err
	}
	if _, err = tx.ExecContext(ctx, `DELETE FROM servers WHERE entry_id = ? AND is_manual = 1`, id); err != nil {
		return "", err
	}
	return ref, tx.Commit()
}
