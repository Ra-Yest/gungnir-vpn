package store

import (
	"context"
	"database/sql"
	"fmt"
	"time"
)

type migration struct {
	Version int
	Name    string
	SQL     string
}

var migrations = []migration{
	{
		Version: 1,
		Name:    "initial_schema",
		SQL: `
CREATE TABLE IF NOT EXISTS subscriptions (
	id TEXT PRIMARY KEY,
	title TEXT NOT NULL,
	url_secret_ref TEXT NOT NULL,
	age_key_secret_ref TEXT NOT NULL DEFAULT '',
	update_interval_hours INTEGER NOT NULL DEFAULT 0,
	last_updated_at_unix INTEGER,
	user_info_json TEXT NOT NULL DEFAULT '',
	announce TEXT NOT NULL DEFAULT '',
	announce_hash TEXT NOT NULL DEFAULT '',
	sub_expire_enabled INTEGER NOT NULL DEFAULT 0,
	expire_button_link TEXT NOT NULL DEFAULT '',
	support_url TEXT NOT NULL DEFAULT '',
	profile_web_page_url TEXT NOT NULL DEFAULT '',
	always_hwid_enabled INTEGER NOT NULL DEFAULT 0,
	provider_app_mode TEXT NOT NULL DEFAULT '',
	provider_app_list_json TEXT NOT NULL DEFAULT '[]',
	autoconnect_enabled INTEGER NOT NULL DEFAULT 0,
	autoconnect_type TEXT NOT NULL DEFAULT '',
	no_limit_xhttp INTEGER NOT NULL DEFAULT 0,
	routing_enabled INTEGER NOT NULL DEFAULT 1,
	color_profile TEXT NOT NULL DEFAULT '',
	provider_id TEXT NOT NULL DEFAULT '',
	body_sha256 TEXT NOT NULL DEFAULT '',
	sort_order INTEGER NOT NULL DEFAULT 0
);

CREATE TABLE IF NOT EXISTS server_entries (
	id TEXT PRIMARY KEY,
	subscription_id TEXT NOT NULL,
	kind TEXT NOT NULL,
	remarks TEXT NOT NULL,
	description TEXT NOT NULL DEFAULT '',
	country_flag TEXT NOT NULL DEFAULT '',
	country_code TEXT NOT NULL DEFAULT '',
	protocol TEXT NOT NULL DEFAULT '',
	transport TEXT NOT NULL DEFAULT '',
	latency_ms INTEGER,
	latency_updated_at_unix INTEGER,
	network_tags_json TEXT NOT NULL DEFAULT '[]',
	favorite INTEGER NOT NULL DEFAULT 0,
	last_used_at_unix INTEGER,
	active_node_tag TEXT NOT NULL DEFAULT '',
	exit_geo_json TEXT NOT NULL DEFAULT '',
	stub_reason TEXT NOT NULL DEFAULT '',
	config_secret_ref TEXT NOT NULL,
	sort_order INTEGER NOT NULL DEFAULT 0,
	FOREIGN KEY (subscription_id) REFERENCES subscriptions(id) ON DELETE CASCADE
);

CREATE INDEX IF NOT EXISTS idx_server_entries_sub_sort
	ON server_entries(subscription_id, sort_order);

CREATE TABLE IF NOT EXISTS routing_rules (
	rule_hash TEXT PRIMARY KEY,
	rule_json TEXT NOT NULL,
	created_at_unix INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS entry_routing_rules (
	entry_id TEXT NOT NULL,
	seq INTEGER NOT NULL,
	rule_hash TEXT NOT NULL,
	PRIMARY KEY (entry_id, seq),
	FOREIGN KEY (entry_id) REFERENCES server_entries(id) ON DELETE CASCADE,
	FOREIGN KEY (rule_hash) REFERENCES routing_rules(rule_hash) ON DELETE RESTRICT
);

CREATE INDEX IF NOT EXISTS idx_entry_routing_rules_hash
	ON entry_routing_rules(rule_hash);

CREATE TABLE IF NOT EXISTS app_state (
	key TEXT PRIMARY KEY,
	value_json TEXT NOT NULL,
	updated_at_unix INTEGER NOT NULL
);

CREATE TABLE IF NOT EXISTS timeline_events (
	id TEXT PRIMARY KEY,
	timestamp_unix INTEGER NOT NULL,
	from_state TEXT NOT NULL,
	to_state TEXT NOT NULL,
	reason_code TEXT NOT NULL,
	details TEXT NOT NULL DEFAULT ''
);

CREATE INDEX IF NOT EXISTS idx_timeline_events_ts
	ON timeline_events(timestamp_unix DESC);

CREATE TABLE IF NOT EXISTS last_good_cache (
	entry_id TEXT NOT NULL,
	network_fingerprint TEXT NOT NULL,
	node_tag TEXT NOT NULL,
	exit_geo_json TEXT NOT NULL DEFAULT '',
	updated_at_unix INTEGER NOT NULL,
	PRIMARY KEY (entry_id, network_fingerprint),
	FOREIGN KEY (entry_id) REFERENCES server_entries(id) ON DELETE CASCADE
);
`,
	},
}

func applyMigrations(ctx context.Context, db *sql.DB) error {
	if _, err := db.ExecContext(ctx, `
CREATE TABLE IF NOT EXISTS schema_migrations (
	version INTEGER PRIMARY KEY,
	name TEXT NOT NULL,
	applied_at_unix INTEGER NOT NULL
);`); err != nil {
		return fmt.Errorf("create schema_migrations: %w", err)
	}

	applied := make(map[int]bool)
	rows, err := db.QueryContext(ctx, `SELECT version FROM schema_migrations`)
	if err != nil {
		return fmt.Errorf("query schema_migrations: %w", err)
	}
	for rows.Next() {
		var ver int
		if err := rows.Scan(&ver); err != nil {
			_ = rows.Close()
			return fmt.Errorf("scan schema_migrations: %w", err)
		}
		applied[ver] = true
	}
	if err := rows.Close(); err != nil {
		return fmt.Errorf("close schema_migrations rows: %w", err)
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("iterate schema_migrations: %w", err)
	}

	for _, m := range migrations {
		if applied[m.Version] {
			continue
		}
		tx, err := db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("begin migration %d (%s): %w", m.Version, m.Name, err)
		}
		if _, err := tx.ExecContext(ctx, m.SQL); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("exec migration %d (%s): %w", m.Version, m.Name, err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO schema_migrations (version, name, applied_at_unix) VALUES (?, ?, ?)`,
			m.Version, m.Name, time.Now().Unix(),
		); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("record migration %d (%s): %w", m.Version, m.Name, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("commit migration %d (%s): %w", m.Version, m.Name, err)
		}
	}
	return nil
}
