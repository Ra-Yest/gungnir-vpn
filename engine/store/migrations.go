package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type migration struct {
	version int
	sql     string
}

var migrations = []migration{
	{
		version: 1,
		sql: `
CREATE TABLE IF NOT EXISTS subscriptions (
	id TEXT PRIMARY KEY,
	title TEXT NOT NULL DEFAULT '',
	url_secret_ref TEXT NOT NULL DEFAULT '',
	x_hwid TEXT NOT NULL DEFAULT '',
	upload_bytes INTEGER NOT NULL DEFAULT 0,
	download_bytes INTEGER NOT NULL DEFAULT 0,
	total_bytes INTEGER NOT NULL DEFAULT 0,
	expire_unix INTEGER NOT NULL DEFAULT 0,
	server_now_unix INTEGER NOT NULL DEFAULT 0,
	is_expired INTEGER NOT NULL DEFAULT 0,
	remaining_seconds INTEGER NOT NULL DEFAULT 0,
	days_remaining INTEGER NOT NULL DEFAULT 0,
	hours_remaining INTEGER NOT NULL DEFAULT 0,
	is_unlimited INTEGER NOT NULL DEFAULT 0,
	is_quota_exceeded INTEGER NOT NULL DEFAULT 0,
	usage_percent INTEGER NOT NULL DEFAULT 0,
	show_renew_button INTEGER NOT NULL DEFAULT 0,
	expire_button_link TEXT NOT NULL DEFAULT '',
	profile_web_page_url TEXT NOT NULL DEFAULT '',
	support_url TEXT NOT NULL DEFAULT '',
	update_interval_hours INTEGER NOT NULL DEFAULT 0,
	announce_text TEXT NOT NULL DEFAULT '',
	announce_sha256 TEXT NOT NULL DEFAULT '',
	announce_url TEXT NOT NULL DEFAULT '',
	always_hwid_enabled INTEGER NOT NULL DEFAULT 0,
	provider_app_mode INTEGER NOT NULL DEFAULT 1,
	provider_app_list_json TEXT NOT NULL DEFAULT '[]',
	autoconnect_enabled INTEGER NOT NULL DEFAULT 0,
	autoconnect_type TEXT NOT NULL DEFAULT '',
	no_limit_xhttp INTEGER NOT NULL DEFAULT 0,
	hwid_active INTEGER NOT NULL DEFAULT 0,
	hwid_limit INTEGER NOT NULL DEFAULT 0,
	hwid_max_devices_reached INTEGER NOT NULL DEFAULT 0,
	hwid_not_supported INTEGER NOT NULL DEFAULT 0,
	last_http_status INTEGER NOT NULL DEFAULT 0,
	last_updated_unix INTEGER NOT NULL DEFAULT 0,
	is_stub INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS routing_rule_sets (
	rule_hash TEXT PRIMARY KEY,
	rules_json TEXT NOT NULL,
	rule_count INTEGER NOT NULL DEFAULT 0,
	created_at_unix INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS servers (
	entry_id TEXT PRIMARY KEY,
	subscription_id TEXT NOT NULL REFERENCES subscriptions(id) ON DELETE CASCADE,
	sort_order INTEGER NOT NULL DEFAULT 0,
	remarks TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	country_code TEXT NOT NULL DEFAULT '',
	server_class INTEGER NOT NULL DEFAULT 1,
	network_tags_json TEXT NOT NULL DEFAULT '[]',
	node_count INTEGER NOT NULL DEFAULT 1,
	nodes_json TEXT NOT NULL DEFAULT '[]',
	balancer_tags_json TEXT NOT NULL DEFAULT '[]',
	routing_rule_hash TEXT NOT NULL DEFAULT '',
	dns_raw TEXT NOT NULL DEFAULT '',
	raw_json TEXT NOT NULL,
	is_favorite INTEGER NOT NULL DEFAULT 0,
	is_last_used INTEGER NOT NULL DEFAULT 0,
	latency_ms INTEGER NOT NULL DEFAULT -1,
	ping_cached_at_unix INTEGER NOT NULL DEFAULT 0,
	exit_ip TEXT NOT NULL DEFAULT '',
	geo_country_code TEXT NOT NULL DEFAULT '',
	quarantine_until_unix INTEGER NOT NULL DEFAULT 0,
	active_outbound_tag TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_servers_subscription ON servers(subscription_id, sort_order);

CREATE TABLE IF NOT EXISTS last_good_cache (
	entry_id TEXT NOT NULL REFERENCES servers(entry_id) ON DELETE CASCADE,
	net_fingerprint TEXT NOT NULL,
	latency_ms INTEGER NOT NULL DEFAULT -1,
	verified_at_unix INTEGER NOT NULL DEFAULT 0,
	PRIMARY KEY (entry_id, net_fingerprint)
);

CREATE TABLE IF NOT EXISTS geo_cache (
	entry_id TEXT PRIMARY KEY REFERENCES servers(entry_id) ON DELETE CASCADE,
	exit_ip TEXT NOT NULL DEFAULT '',
	country_code TEXT NOT NULL DEFAULT '',
	updated_at_unix INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS secrets (
	secret_ref TEXT PRIMARY KEY,
	encrypted_blob BLOB NOT NULL,
	updated_at_unix INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS session_state (
	id INTEGER PRIMARY KEY CHECK (id = 1),
	active_subscription_id TEXT NOT NULL DEFAULT '',
	active_entry_id TEXT NOT NULL DEFAULT '',
	active_mode INTEGER NOT NULL DEFAULT 1,
	settings_json TEXT NOT NULL DEFAULT '{}',
	updated_at_unix INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS timeline (
	id INTEGER PRIMARY KEY AUTOINCREMENT,
	timestamp_unix_ms INTEGER NOT NULL,
	from_state INTEGER NOT NULL,
	to_state INTEGER NOT NULL,
	reason_code INTEGER NOT NULL,
	transition_id TEXT NOT NULL DEFAULT '',
	summary TEXT NOT NULL DEFAULT ''
);
`,
	},
	{
		version: 2,
		sql: `
ALTER TABLE servers DROP COLUMN network_tags_json;
`,
	},
	{
		version: 3,
		sql: `
ALTER TABLE servers ADD COLUMN is_manual INTEGER NOT NULL DEFAULT 0;
ALTER TABLE servers ADD COLUMN secret_ref TEXT NOT NULL DEFAULT '';
ALTER TABLE servers ADD COLUMN host TEXT NOT NULL DEFAULT '';
ALTER TABLE servers ADD COLUMN port INTEGER NOT NULL DEFAULT 0;
ALTER TABLE servers ADD COLUMN protocol TEXT NOT NULL DEFAULT '';
ALTER TABLE servers ADD COLUMN transport TEXT NOT NULL DEFAULT '';
ALTER TABLE servers ADD COLUMN sni TEXT NOT NULL DEFAULT '';
CREATE INDEX IF NOT EXISTS idx_servers_manual ON servers(is_manual);
`,
	},
	{
		version: 4,
		sql: `
UPDATE session_state SET settings_json = json_insert(settings_json, '$.transport_mode', 'TRANSPORT_MODE_TUN')
WHERE CASE WHEN json_valid(settings_json) THEN
    json_type(settings_json) = 'object' AND json_type(settings_json, '$.transportMode') IS NULL
END;
`,
	},
}

// Migrate applies all pending versioned SQLite migrations idempotently.
func (s *Store) Migrate(ctx context.Context) error {
	if _, err := s.db.ExecContext(ctx, `
		CREATE TABLE IF NOT EXISTS schema_migrations (
			version INTEGER PRIMARY KEY,
			applied_at_unix INTEGER NOT NULL
		);
	`); err != nil {
		return fmt.Errorf("store: ensure schema_migrations: %w", err)
	}

	for _, m := range migrations {
		var existing int
		err := s.db.QueryRowContext(ctx, `SELECT version FROM schema_migrations WHERE version = ?`, m.version).Scan(&existing)
		if err == nil {
			continue
		}
		if err != sql.ErrNoRows {
			return fmt.Errorf("store: check migration %d: %w", m.version, err)
		}

		tx, err := s.db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("store: begin migration %d: %w", m.version, err)
		}
		if _, err := tx.ExecContext(ctx, m.sql); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("store: apply migration %d: %w", m.version, err)
		}
		if _, err := tx.ExecContext(ctx, `INSERT INTO schema_migrations (version, applied_at_unix) VALUES (?, ?)`, m.version, time.Now().Unix()); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("store: record migration %d: %w", m.version, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("store: commit migration %d: %w", m.version, err)
		}
	}
	return nil
}

// SchemaVersion returns the highest applied migration version.
func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	var ver sql.NullInt64
	if err := s.db.QueryRowContext(ctx, `SELECT MAX(version) FROM schema_migrations`).Scan(&ver); err != nil {
		return 0, err
	}
	if !ver.Valid {
		return 0, nil
	}
	return int(ver.Int64), nil
}
