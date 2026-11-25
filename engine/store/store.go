// Package store provides SQLite persistence (via pure-Go modernc.org/sqlite),
// versioned schema migrations, Windows DPAPI secret protection, and
// non-destructive UPSERT subscription/server storage per TDD v3.5 ADR-002/005.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	_ "modernc.org/sqlite"
)

var (
	ErrNotFound             = errors.New("store: record not found")
	ErrInvalidStoreArgument = errors.New("store: invalid argument")
)

// Store owns the single SQLite database connection for engine state.
type Store struct {
	db *sql.DB
}

// Open opens (or creates) a SQLite database at dbPath, enables WAL mode (for
// file-backed databases), foreign keys, busy_timeout, and runs pending migrations.
func Open(ctx context.Context, dbPath string) (*Store, error) {
	trimmed := strings.TrimSpace(dbPath)
	if trimmed == "" {
		return nil, fmt.Errorf("%w: empty db path", ErrInvalidStoreArgument)
	}

	isMemory := trimmed == ":memory:" || strings.Contains(trimmed, "mode=memory")
	if !isMemory {
		dir := filepath.Dir(trimmed)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("store: create db directory: %w", err)
			}
		}
	}

	db, err := sql.Open("sqlite", trimmed)
	if err != nil {
		return nil, fmt.Errorf("store: open sqlite: %w", err)
	}
	// Serialize SQLite writes through a single pooled connection to avoid SQLITE_BUSY under -race.
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)

	if err := db.PingContext(ctx); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("store: ping sqlite: %w", err)
	}

	pragmas := []string{
		"PRAGMA foreign_keys = ON;",
		"PRAGMA busy_timeout = 5000;",
	}
	if !isMemory {
		pragmas = append(pragmas, "PRAGMA journal_mode = WAL;")
	}
	for _, p := range pragmas {
		if _, err := db.ExecContext(ctx, p); err != nil {
			_ = db.Close()
			return nil, fmt.Errorf("store: exec %q: %w", p, err)
		}
	}

	s := &Store{db: db}
	if err := s.Migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

// Close closes the underlying SQLite database handle.
func (s *Store) Close() error {
	if s == nil || s.db == nil {
		return nil
	}
	return s.db.Close()
}

// DB exposes the underlying *sql.DB for sibling engine subsystems.
func (s *Store) DB() *sql.DB {
	return s.db
}
