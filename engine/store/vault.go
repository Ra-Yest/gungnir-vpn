package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
)

// ErrSecretNotFound is returned when a secret reference cannot be resolved by a SecretVault.
var ErrSecretNotFound = errors.New("secret reference not found")

// SecretVault abstracts OS-backed encrypted storage (Windows DPAPI, Android Keystore)
// so SQLite stores only opaque secret references (ADR-005).
type SecretVault interface {
	Put(ctx context.Context, logicalKey string, plaintext []byte) (ref string, err error)
	Get(ctx context.Context, ref string) ([]byte, error)
	Delete(ctx context.Context, ref string) error
}

// MemorySecretVault is an in-memory SecretVault implementation for unit tests
// and ephemeral runs.
type MemorySecretVault struct {
	mu      sync.RWMutex
	seq     atomic.Uint64
	secrets map[string][]byte
	byKey   map[string]string
}

var _ SecretVault = (*MemorySecretVault)(nil)

// NewMemorySecretVault creates a thread-safe in-memory SecretVault.
func NewMemorySecretVault() *MemorySecretVault {
	return &MemorySecretVault{
		secrets: make(map[string][]byte),
		byKey:   make(map[string]string),
	}
}

func (v *MemorySecretVault) Put(ctx context.Context, logicalKey string, plaintext []byte) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if logicalKey == "" {
		return "", errors.New("vault: empty logical key")
	}
	sum := sha256.Sum256([]byte(logicalKey))
	n := v.seq.Add(1)
	ref := fmt.Sprintf("memref://%d-%s", n, hex.EncodeToString(sum[:8]))

	buf := make([]byte, len(plaintext))
	copy(buf, plaintext)

	v.mu.Lock()
	defer v.mu.Unlock()
	if oldRef, exists := v.byKey[logicalKey]; exists {
		delete(v.secrets, oldRef)
	}
	v.byKey[logicalKey] = ref
	v.secrets[ref] = buf
	return ref, nil
}

func (v *MemorySecretVault) Get(ctx context.Context, ref string) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if ref == "" {
		return nil, ErrSecretNotFound
	}
	v.mu.RLock()
	defer v.mu.RUnlock()
	raw, ok := v.secrets[ref]
	if !ok {
		return nil, ErrSecretNotFound
	}
	buf := make([]byte, len(raw))
	copy(buf, raw)
	return buf, nil
}

func (v *MemorySecretVault) Delete(ctx context.Context, ref string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if ref == "" {
		return nil
	}
	v.mu.Lock()
	defer v.mu.Unlock()
	delete(v.secrets, ref)
	for k, existing := range v.byKey {
		if existing == ref {
			delete(v.byKey, k)
		}
	}
	return nil
}
