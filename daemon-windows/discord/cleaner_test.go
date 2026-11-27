//go:build windows

package discord

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
)

func TestClearDiscordCacheAll4BranchesPreservesTokensAndSettings(t *testing.T) {
	appData := t.TempDir()

	var expectedBytes uint64
	for _, branch := range AllBranches {
		branchDir := filepath.Join(appData, branch)
		// Populate the 3 target cache subdirectories.
		for _, sub := range CacheSubdirs {
			nested := filepath.Join(branchDir, sub, "Cache_Data")
			if err := os.MkdirAll(nested, 0o755); err != nil {
				t.Fatalf("mkdir %s: %v", nested, err)
			}
			payload := []byte("cache-data-" + branch + "-" + sub)
			if err := os.WriteFile(filepath.Join(nested, "data_0"), payload, 0o600); err != nil {
				t.Fatalf("write cache file: %v", err)
			}
			expectedBytes += uint64(len(payload))
		}

		// Populate sensitive user tokens & settings that MUST NEVER be deleted.
		localStorageDir := filepath.Join(branchDir, "Local Storage", "leveldb")
		if err := os.MkdirAll(localStorageDir, 0o755); err != nil {
			t.Fatalf("mkdir Local Storage: %v", err)
		}
		if err := os.WriteFile(filepath.Join(localStorageDir, "000003.ldb"), []byte("user-token-keep"), 0o600); err != nil {
			t.Fatalf("write token file: %v", err)
		}
		if err := os.WriteFile(filepath.Join(branchDir, "settings.json"), []byte(`{"MINIMIZE_TO_TRAY":true}`), 0o600); err != nil {
			t.Fatalf("write settings.json: %v", err)
		}
		if err := os.WriteFile(filepath.Join(branchDir, "Cookies"), []byte("cookie-keep"), 0o600); err != nil {
			t.Fatalf("write Cookies: %v", err)
		}
	}

	cleaner := NewCleaner(Config{AppDataDirs: []string{appData}})
	resp := cleaner.HandleClearDiscordCache(context.Background(), &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_ClearDiscordCache{
			ClearDiscordCache: &enginev1.ClearDiscordCacheRequest{},
		},
	})
	cc := resp.GetClearDiscordCache()
	if cc == nil {
		t.Fatalf("expected ClearDiscordCacheResponse, got %+v", resp)
	}
	if cc.GetFreedBytes() != expectedBytes {
		t.Fatalf("expected freed_bytes=%d, got %d", expectedBytes, cc.GetFreedBytes())
	}
	for _, branch := range AllBranches {
		if !slices.Contains(cc.GetClearedBranches(), branch) {
			t.Fatalf("expected branch %q in cleared_branches=%v", branch, cc.GetClearedBranches())
		}
		// Verify cache contents are gone.
		for _, sub := range CacheSubdirs {
			entries, err := os.ReadDir(filepath.Join(appData, branch, sub))
			if err != nil {
				t.Fatalf("read cache dir %s/%s: %v", branch, sub, err)
			}
			if len(entries) != 0 {
				t.Fatalf("expected %s/%s to be empty, got %d entries", branch, sub, len(entries))
			}
		}
		// Verify user tokens, Cookies, and settings.json remain intact.
		if data, err := os.ReadFile(filepath.Join(appData, branch, "Local Storage", "leveldb", "000003.ldb")); err != nil || string(data) != "user-token-keep" {
			t.Fatalf("branch %s Local Storage token file was modified/deleted: err=%v data=%q", branch, err, string(data))
		}
		if data, err := os.ReadFile(filepath.Join(appData, branch, "settings.json")); err != nil || string(data) != `{"MINIMIZE_TO_TRAY":true}` {
			t.Fatalf("branch %s settings.json was modified/deleted: err=%v", branch, err)
		}
		if data, err := os.ReadFile(filepath.Join(appData, branch, "Cookies")); err != nil || string(data) != "cookie-keep" {
			t.Fatalf("branch %s Cookies was modified/deleted: err=%v", branch, err)
		}
	}

	// Idempotent repeat call succeeds with 0 freed bytes.
	res2, err := cleaner.ClearCache(context.Background())
	if err != nil {
		t.Fatalf("repeat ClearCache: %v", err)
	}
	if res2.FreedBytes != 0 {
		t.Fatalf("expected 0 freed bytes on repeat ClearCache, got %d", res2.FreedBytes)
	}
}

func TestClearDiscordCacheNegativeAndCancellation(t *testing.T) {
	// Missing AppDataDir should succeed cleanly with 0 branches.
	cleaner := NewCleaner(Config{AppDataDirs: []string{filepath.Join(t.TempDir(), "missing")}})
	res, err := cleaner.ClearCache(context.Background())
	if err != nil {
		t.Fatalf("expected nil error on missing AppDataDir, got %v", err)
	}
	if len(res.ClearedBranches) != 0 || res.FreedBytes != 0 {
		t.Fatalf("expected empty result on missing AppDataDir, got %+v", res)
	}

	// Cancelled context must fail with CANCELLED.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	resp := cleaner.HandleClearDiscordCache(ctx, &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_ClearDiscordCache{
			ClearDiscordCache: &enginev1.ClearDiscordCacheRequest{},
		},
	})
	if resp.GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_CANCELLED {
		t.Fatalf("expected ERROR_CODE_CANCELLED on cancelled ctx, got %+v", resp)
	}
}
