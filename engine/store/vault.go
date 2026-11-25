package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"
	"time"
)

var (
	ErrEmptySecret = errors.New("store: secret plaintext/ciphertext must not be empty")
	ErrSecretDec   = errors.New("store: failed to decrypt secret")
)

// SecretProtector seals and opens secret bytes using OS-native protection
// (Windows DPAPI CryptProtectData/CryptUnprotectData on Windows per ADR-005).
type SecretProtector interface {
	Protect(plaintext []byte) ([]byte, error)
	Unprotect(ciphertext []byte) ([]byte, error)
}

// Vault persists DPAPI-protected secret blobs in the SQLite `secrets` table,
// keeping plaintext URLs and credentials out of `subscriptions` and `servers`.
type Vault struct {
	store     *Store
	protector SecretProtector
}

// NewVault creates a Vault backed by Store and the platform default SecretProtector.
func NewVault(store *Store) (*Vault, error) {
	return NewVaultWithProtector(store, newPlatformProtector())
}

// NewVaultWithProtector creates a Vault using an explicit SecretProtector.
func NewVaultWithProtector(store *Store, protector SecretProtector) (*Vault, error) {
	if store == nil {
		return nil, fmt.Errorf("%w: nil store", ErrInvalidStoreArgument)
	}
	if protector == nil {
		protector = newPlatformProtector()
	}
	return &Vault{store: store, protector: protector}, nil
}

// PutSecret encrypts plaintext via SecretProtector and upserts it under ref.
func (v *Vault) PutSecret(ctx context.Context, ref string, plaintext []byte) error {
	trimmedRef := strings.TrimSpace(ref)
	if trimmedRef == "" {
		return fmt.Errorf("%w: empty secret_ref", ErrInvalidStoreArgument)
	}
	if len(plaintext) == 0 {
		return ErrEmptySecret
	}
	blob, err := v.protector.Protect(plaintext)
	if err != nil {
		return fmt.Errorf("store: protect secret %q: %w", trimmedRef, err)
	}
	_, err = v.store.db.ExecContext(ctx, `
		INSERT INTO secrets (secret_ref, encrypted_blob, updated_at_unix)
		VALUES (?, ?, ?)
		ON CONFLICT(secret_ref) DO UPDATE SET
			encrypted_blob = excluded.encrypted_blob,
			updated_at_unix = excluded.updated_at_unix
	`, trimmedRef, blob, time.Now().Unix())
	if err != nil {
		return fmt.Errorf("store: upsert secret %q: %w", trimmedRef, err)
	}
	return nil
}

// GetSecret retrieves and decrypts the secret stored under ref.
func (v *Vault) GetSecret(ctx context.Context, ref string) ([]byte, error) {
	trimmedRef := strings.TrimSpace(ref)
	if trimmedRef == "" {
		return nil, fmt.Errorf("%w: empty secret_ref", ErrInvalidStoreArgument)
	}
	var blob []byte
	err := v.store.db.QueryRowContext(ctx, `SELECT encrypted_blob FROM secrets WHERE secret_ref = ?`, trimmedRef).Scan(&blob)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, fmt.Errorf("store: read secret %q: %w", trimmedRef, err)
	}
	if len(blob) == 0 {
		return nil, ErrEmptySecret
	}
	plain, err := v.protector.Unprotect(blob)
	if err != nil {
		return nil, fmt.Errorf("%w: %v", ErrSecretDec, err)
	}
	return plain, nil
}

// HasSecret returns true if an encrypted secret blob exists for ref.
func (v *Vault) HasSecret(ctx context.Context, ref string) (bool, error) {
	var count int
	err := v.store.db.QueryRowContext(ctx, `SELECT COUNT(1) FROM secrets WHERE secret_ref = ?`, strings.TrimSpace(ref)).Scan(&count)
	return count > 0, err
}

// DeleteSecret removes the encrypted secret entry for ref.
func (v *Vault) DeleteSecret(ctx context.Context, ref string) error {
	return execOneRow(ctx, v.store.db, `DELETE FROM secrets WHERE secret_ref = ?`, strings.TrimSpace(ref))
}
