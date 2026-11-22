// Package store provides the pure-Go SQLite persistence layer (modernc.org/sqlite,
// WAL mode, versioned migrations) and secret-reference-only storage (ADR-002 / ADR-005).
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	_ "modernc.org/sqlite"
)

// Store manages the local SQLite database and delegates raw secret storage to a SecretVault.
type Store struct {
	db    *sql.DB
	vault SecretVault
}

// Open opens a pure-Go SQLite database at dsn (file path or ":memory:"),
// configures WAL mode and foreign keys, and runs pending versioned migrations.
func Open(ctx context.Context, dsn string, vault SecretVault) (*Store, error) {
	if vault == nil {
		return nil, errors.New("store: SecretVault must not be nil")
	}
	if strings.TrimSpace(dsn) == "" {
		return nil, errors.New("store: dsn must not be empty")
	}

	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("store: open sqlite: %w", err)
	}
	// Single writer connection prevents SQLITE_BUSY contention on Windows.
	db.SetMaxOpenConns(1)

	pragmas := []string{
		"PRAGMA foreign_keys = ON",
		"PRAGMA busy_timeout = 5000",
		"PRAGMA synchronous = NORMAL",
		"PRAGMA journal_mode = WAL",
	}
	for _, p := range pragmas {
		if _, err := db.ExecContext(ctx, p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("store: %s: %w", p, err)
		}
	}

	if err := applyMigrations(ctx, db); err != nil {
		_ = db.Close()
		return nil, err
	}

	return &Store{
		db:    db,
		vault: vault,
	}, nil
}

// Close closes the underlying SQLite connection.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// JournalMode returns the active SQLite PRAGMA journal_mode (e.g. "wal").
func (s *Store) JournalMode(ctx context.Context) (string, error) {
	var mode string
	if err := s.db.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil {
		return "", err
	}
	return strings.ToLower(strings.TrimSpace(mode)), nil
}

// SchemaVersion returns the highest applied migration version.
func (s *Store) SchemaVersion(ctx context.Context) (int, error) {
	var ver sql.NullInt64
	if err := s.db.QueryRowContext(ctx, "SELECT MAX(version) FROM schema_migrations").Scan(&ver); err != nil {
		return 0, err
	}
	if !ver.Valid {
		return 0, nil
	}
	return int(ver.Int64), nil
}

// Vault returns the configured SecretVault.
func (s *Store) Vault() SecretVault {
	return s.vault
}
