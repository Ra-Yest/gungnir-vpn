//go:build windows

// Package discord implements safe cache cleanup across all four Discord
// desktop release branches without modifying user tokens or settings.
package discord

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
)

// Canonical Discord desktop branch directory names under %APPDATA%.
var AllBranches = []string{
	"Discord",
	"DiscordPTB",
	"DiscordCanary",
	"DiscordDevelopment",
}

// Strict cache subdirectories cleared by ClearDiscordCache.
// User tokens (Local Storage), Session Storage, Cookies, and settings.json are never touched.
var CacheSubdirs = []string{
	"Cache",
	"Code Cache",
	"GPUCache",
}

// Config configures the 4-branch Discord cache cleaner.
type Config struct {
	// AppDataDirs overrides the %APPDATA% base directories scanned for Discord branches.
	// When empty, DefaultAppDataDirs() discovers active user Roaming AppData directories.
	AppDataDirs []string
}

// ClearResult summarizes cleared Discord branches and reclaimed disk bytes.
type ClearResult struct {
	ClearedBranches []string
	FreedBytes      uint64
}

// Cleaner removes Electron cache files strictly from Cache, Code Cache, and GPUCache
// across Discord, DiscordPTB, DiscordCanary, and DiscordDevelopment.
type Cleaner struct {
	cfg Config
}

// NewCleaner constructs a Cleaner with the given configuration.
func NewCleaner(cfg Config) *Cleaner {
	return &Cleaner{cfg: cfg}
}

// ClearCache cleans all 4 Discord branches safely within user cache directories.
func (c *Cleaner) ClearCache(ctx context.Context) (ClearResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return ClearResult{}, err
	}

	baseDirs := c.cfg.AppDataDirs
	if len(baseDirs) == 0 {
		baseDirs = DefaultAppDataDirs()
	}

	var result ClearResult
	seenBranches := make(map[string]struct{})

	for _, baseDir := range baseDirs {
		if err := ctx.Err(); err != nil {
			return result, err
		}
		cleanBase := filepath.Clean(strings.TrimSpace(baseDir))
		if cleanBase == "" || cleanBase == "." {
			continue
		}
		baseInfo, err := os.Lstat(cleanBase)
		if err != nil || !baseInfo.IsDir() || baseInfo.Mode()&os.ModeSymlink != 0 {
			continue
		}

		for _, branch := range AllBranches {
			if err := ctx.Err(); err != nil {
				return result, err
			}
			branchDir := filepath.Join(cleanBase, branch)
			branchInfo, err := os.Lstat(branchDir)
			if err != nil || !branchInfo.IsDir() || branchInfo.Mode()&os.ModeSymlink != 0 {
				continue
			}

			branchCleared := false
			for _, sub := range CacheSubdirs {
				if err := ctx.Err(); err != nil {
					return result, err
				}
				targetDir := filepath.Join(branchDir, sub)
				if !isStrictChild(branchDir, targetDir, sub) {
					continue
				}
				freed, existed, err := clearCacheDirSafely(ctx, targetDir)
				if err != nil {
					return result, err
				}
				if existed {
					branchCleared = true
					result.FreedBytes += freed
				}
			}

			if branchCleared {
				if _, dup := seenBranches[branch]; !dup {
					seenBranches[branch] = struct{}{}
					result.ClearedBranches = append(result.ClearedBranches, branch)
				}
			}
		}
	}

	return result, nil
}

// HandleClearDiscordCache serves the ClearDiscordCache Protobuf RPC.
func (c *Cleaner) HandleClearDiscordCache(ctx context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
	res, err := c.ClearCache(ctx)
	if err != nil {
		code := enginev1.ErrorCode_ERROR_CODE_INTERNAL
		if errors.Is(err, context.Canceled) {
			code = enginev1.ErrorCode_ERROR_CODE_CANCELLED
		}
		return &enginev1.EngineResponse{
			Result: &enginev1.EngineResponse_Error{
				Error: &enginev1.RpcError{
					Code:    code,
					Message: err.Error(),
				},
			},
		}
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_ClearDiscordCache{
			ClearDiscordCache: &enginev1.ClearDiscordCacheResponse{
				ClearedBranches: res.ClearedBranches,
				FreedBytes:      res.FreedBytes,
			},
		},
	}
}

// DefaultAppDataDirs returns deduplicated Roaming AppData directories for the current
// user and (when running as LocalSystem service) local user profiles under %SystemDrive%\Users.
func DefaultAppDataDirs() []string {
	var candidates []string
	if appData := strings.TrimSpace(os.Getenv("APPDATA")); appData != "" {
		candidates = append(candidates, appData)
	} else if cfgDir, err := os.UserConfigDir(); err == nil && strings.TrimSpace(cfgDir) != "" {
		candidates = append(candidates, cfgDir)
	}

	sysDrive := os.Getenv("SystemDrive")
	if sysDrive == "" {
		sysDrive = "C:"
	}
	usersRoot := filepath.Join(sysDrive+`\`, "Users")
	if entries, err := os.ReadDir(usersRoot); err == nil {
		for _, entry := range entries {
			if !entry.IsDir() {
				continue
			}
			name := entry.Name()
			if strings.EqualFold(name, "Public") ||
				strings.EqualFold(name, "Default") ||
				strings.EqualFold(name, "Default User") ||
				strings.EqualFold(name, "All Users") {
				continue
			}
			roaming := filepath.Join(usersRoot, name, "AppData", "Roaming")
			if info, statErr := os.Stat(roaming); statErr == nil && info.IsDir() {
				candidates = append(candidates, roaming)
			}
		}
	}

	seen := make(map[string]struct{}, len(candidates))
	out := make([]string, 0, len(candidates))
	for _, c := range candidates {
		cleaned := filepath.Clean(c)
		key := strings.ToLower(cleaned)
		if _, ok := seen[key]; ok {
			continue
		}
		seen[key] = struct{}{}
		out = append(out, cleaned)
	}
	return out
}

func isStrictChild(parentDir, childDir, expectedBase string) bool {
	if !slices.Contains(CacheSubdirs, expectedBase) {
		return false
	}
	cleanParent := filepath.Clean(parentDir)
	cleanChild := filepath.Clean(childDir)
	if filepath.Dir(cleanChild) != cleanParent {
		return false
	}
	return filepath.Base(cleanChild) == expectedBase
}

func clearCacheDirSafely(ctx context.Context, cacheDir string) (freedBytes uint64, existed bool, err error) {
	info, lerr := os.Lstat(cacheDir)
	if lerr != nil {
		if errors.Is(lerr, os.ErrNotExist) {
			return 0, false, nil
		}
		return 0, false, fmt.Errorf("discord: stat %s: %w", cacheDir, lerr)
	}
	// Never follow symlinks/junctions out of the cache directory.
	if info.Mode()&os.ModeSymlink != 0 || !info.IsDir() {
		return 0, false, nil
	}

	entries, err := os.ReadDir(cacheDir)
	if err != nil {
		return 0, true, fmt.Errorf("discord: read %s: %w", cacheDir, err)
	}

	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return freedBytes, true, err
		}
		childPath := filepath.Join(cacheDir, entry.Name())
		childInfo, lerr := os.Lstat(childPath)
		if lerr != nil {
			continue
		}
		if childInfo.Mode()&os.ModeSymlink != 0 {
			// Remove the symlink entry itself without recursing into its target.
			_ = os.Remove(childPath)
			continue
		}
		if childInfo.IsDir() {
			freedBytes += removeDirContentsSafely(ctx, childPath)
			_ = os.Remove(childPath)
			continue
		}
		size := uint64(max(0, childInfo.Size()))
		if remErr := os.Remove(childPath); remErr == nil {
			freedBytes += size
		}
	}
	return freedBytes, true, nil
}

func removeDirContentsSafely(ctx context.Context, dirPath string) uint64 {
	var freed uint64
	entries, err := os.ReadDir(dirPath)
	if err != nil {
		return 0
	}
	for _, entry := range entries {
		if ctx.Err() != nil {
			return freed
		}
		p := filepath.Join(dirPath, entry.Name())
		info, lerr := os.Lstat(p)
		if lerr != nil {
			continue
		}
		if info.Mode()&os.ModeSymlink != 0 {
			_ = os.Remove(p)
			continue
		}
		if info.IsDir() {
			freed += removeDirContentsSafely(ctx, p)
			_ = os.Remove(p)
			continue
		}
		sz := uint64(max(0, info.Size()))
		if remErr := os.Remove(p); remErr == nil {
			freed += sz
		}
	}
	return freed
}

var _ = fs.ErrNotExist
