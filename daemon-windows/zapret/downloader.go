//go:build windows

package zapret

import (
	"archive/zip"
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"golang.org/x/sys/windows"
)

const (
	defaultGitHubLatestReleaseURL = "https://api.github.com/repos/" + DefaultRepo + "/releases/latest"
	maxArchiveDownloadBytes       = 128 * 1024 * 1024 // 128 MiB cap
	maxExtractedFileBytes         = 64 * 1024 * 1024  // 64 MiB per archive entry
	downloadTimeout               = 60 * time.Second
)

var (
	// ErrConsentRequired is returned when installation/update is requested without explicit user consent.
	ErrConsentRequired = errors.New("zapret: explicit user consent is required to download Zapret")
	// ErrMissingSHA256 is returned when release metadata does not carry a valid SHA-256 digest.
	ErrMissingSHA256 = errors.New("zapret: release asset SHA-256 digest is required")
	// ErrSHA256Mismatch is returned when downloaded archive bytes fail SHA-256 verification.
	ErrSHA256Mismatch = errors.New("zapret: SHA-256 checksum mismatch")
	// ErrNoBackupAvailable is returned when Rollback is invoked without a previous backup.
	ErrNoBackupAvailable = errors.New("zapret: no previous Zapret backup available for rollback")
	// ErrInvalidArchive is returned when a Zapret archive is malformed or fails zip-slip/layout checks.
	ErrInvalidArchive = errors.New("zapret: invalid Zapret archive")
)

// ReleaseAsset describes a verified downloadable Flowseal Zapret release.
type ReleaseAsset struct {
	Version     string `json:"version"`
	DownloadURL string `json:"download_url"`
	SHA256      string `json:"sha256"`
	Changelog   string `json:"changelog,omitempty"`
}

// InstallOptions controls InstallOrUpdate behavior.
type InstallOptions struct {
	Force          bool
	ConsentGranted bool
}

// ReleaseResolver resolves the latest Flowseal release asset metadata and SHA-256 checksum.
type ReleaseResolver func(ctx context.Context) (ReleaseAsset, error)

// NewGitHubReleaseResolver returns a ReleaseResolver targeting GitHub Releases for Flowseal/zapret-discord-youtube.
func NewGitHubReleaseResolver(client *http.Client, apiURL string) ReleaseResolver {
	if client == nil {
		client = &http.Client{Timeout: downloadTimeout}
	}
	if strings.TrimSpace(apiURL) == "" {
		apiURL = defaultGitHubLatestReleaseURL
	}
	return func(ctx context.Context) (ReleaseAsset, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, apiURL, nil)
		if err != nil {
			return ReleaseAsset{}, fmt.Errorf("zapret: build release request: %w", err)
		}
		req.Header.Set("Accept", "application/vnd.github+json")
		req.Header.Set("User-Agent", "Gungnir-VPN-Daemon/1.0")

		resp, err := client.Do(req)
		if err != nil {
			return ReleaseAsset{}, fmt.Errorf("zapret: query release metadata: %w", err)
		}
		defer func() { _ = resp.Body.Close() }()
		if resp.StatusCode != http.StatusOK {
			return ReleaseAsset{}, fmt.Errorf("zapret: release metadata HTTP %d", resp.StatusCode)
		}

		var rel struct {
			TagName string `json:"tag_name"`
			Body    string `json:"body"`
			Assets  []struct {
				Name               string `json:"name"`
				BrowserDownloadURL string `json:"browser_download_url"`
				Digest             string `json:"digest"`
			} `json:"assets"`
		}
		if err := json.NewDecoder(io.LimitReader(resp.Body, 4*1024*1024)).Decode(&rel); err != nil {
			return ReleaseAsset{}, fmt.Errorf("zapret: decode release metadata: %w", err)
		}
		ver := strings.TrimSpace(rel.TagName)
		if ver == "" {
			ver = DefaultVersion
		}
		if !isVersionAtLeast(ver, DefaultVersion) {
			return ReleaseAsset{}, fmt.Errorf("zapret: release %q is older than minimum %s", ver, DefaultVersion)
		}

		var zipURL, digest, shaAssetURL string
		for _, a := range rel.Assets {
			lower := strings.ToLower(strings.TrimSpace(a.Name))
			if strings.HasSuffix(lower, ".zip") && zipURL == "" {
				zipURL = strings.TrimSpace(a.BrowserDownloadURL)
				digest = parseSHA256String(a.Digest)
			}
			if (strings.HasSuffix(lower, ".sha256") || strings.Contains(lower, "sha256")) && shaAssetURL == "" {
				shaAssetURL = strings.TrimSpace(a.BrowserDownloadURL)
			}
		}
		if zipURL == "" {
			return ReleaseAsset{}, errors.New("zapret: no .zip asset found in release")
		}
		if digest == "" && shaAssetURL != "" {
			if fetched, fErr := fetchCompanionSHA256(ctx, client, shaAssetURL); fErr == nil {
				digest = fetched
			}
		}
		if digest == "" {
			return ReleaseAsset{}, ErrMissingSHA256
		}
		return ReleaseAsset{
			Version:     ver,
			DownloadURL: zipURL,
			SHA256:      digest,
			Changelog:   rel.Body,
		}, nil
	}
}

func fetchCompanionSHA256(ctx context.Context, client *http.Client, shaURL string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, shaURL, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Gungnir-VPN-Daemon/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("sha256 asset HTTP %d", resp.StatusCode)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if err != nil {
		return "", err
	}
	fields := strings.Fields(string(raw))
	if len(fields) == 0 {
		return "", ErrMissingSHA256
	}
	parsed := parseSHA256String(fields[0])
	if parsed == "" {
		return "", ErrMissingSHA256
	}
	return parsed, nil
}

func parseSHA256String(raw string) string {
	s := strings.TrimSpace(raw)
	s = strings.TrimPrefix(strings.ToLower(s), "sha256:")
	if len(s) != 64 {
		return ""
	}
	if _, err := hex.DecodeString(s); err != nil {
		return ""
	}
	return s
}

func isVersionAtLeast(actual, minVer string) bool {
	pa := parseSemverTuple(actual)
	pm := parseSemverTuple(minVer)
	for i := 0; i < 3; i++ {
		if pa[i] > pm[i] {
			return true
		}
		if pa[i] < pm[i] {
			return false
		}
	}
	return true
}

func parseSemverTuple(v string) [3]int {
	trimmed := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(v)), "v")
	if idx := strings.IndexAny(trimmed, "-+"); idx >= 0 {
		trimmed = trimmed[:idx]
	}
	parts := strings.Split(trimmed, ".")
	var out [3]int
	for i := 0; i < len(parts) && i < 3; i++ {
		var n int
		_, _ = fmt.Sscanf(parts[i], "%d", &n)
		out[i] = n
	}
	return out
}

func downloadAndVerifyArchive(
	ctx context.Context,
	client *http.Client,
	asset ReleaseAsset,
	tempDir string,
	allowInsecureTestURLs bool,
) (string, string, error) {
	if client == nil {
		client = &http.Client{Timeout: downloadTimeout}
	}
	expectedHex := parseSHA256String(asset.SHA256)
	if expectedHex == "" {
		return "", "", ErrMissingSHA256
	}
	parsedURL, err := url.Parse(strings.TrimSpace(asset.DownloadURL))
	if err != nil || parsedURL.Host == "" {
		return "", "", fmt.Errorf("zapret: invalid download URL %q", asset.DownloadURL)
	}
	if parsedURL.Scheme != "https" {
		if !allowInsecureTestURLs || parsedURL.Scheme != "http" {
			return "", "", fmt.Errorf("zapret: download URL must use https: %q", asset.DownloadURL)
		}
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, parsedURL.String(), nil)
	if err != nil {
		return "", "", fmt.Errorf("zapret: build download request: %w", err)
	}
	req.Header.Set("User-Agent", "Gungnir-VPN-Daemon/1.0")

	resp, err := client.Do(req)
	if err != nil {
		return "", "", fmt.Errorf("zapret: download archive: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", "", fmt.Errorf("zapret: download archive HTTP %d", resp.StatusCode)
	}

	if err := os.MkdirAll(tempDir, 0o700); err != nil {
		return "", "", fmt.Errorf("zapret: create temp dir: %w", err)
	}
	tmpFile, err := os.CreateTemp(tempDir, "zapret-dl-*.zip")
	if err != nil {
		return "", "", fmt.Errorf("zapret: create download file: %w", err)
	}
	tmpPath := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	hasher := sha256.New()
	limited := io.LimitReader(resp.Body, maxArchiveDownloadBytes+1)
	n, copyErr := io.Copy(io.MultiWriter(tmpFile, hasher), limited)
	closeErr := tmpFile.Close()
	if copyErr != nil {
		return "", "", fmt.Errorf("zapret: write downloaded archive: %w", copyErr)
	}
	if closeErr != nil {
		return "", "", fmt.Errorf("zapret: close downloaded archive: %w", closeErr)
	}
	if n > maxArchiveDownloadBytes {
		return "", "", fmt.Errorf("zapret: archive exceeds maximum size %d bytes", maxArchiveDownloadBytes)
	}

	actualBytes := hasher.Sum(nil)
	expectedBytes, _ := hex.DecodeString(expectedHex)
	if subtle.ConstantTimeCompare(actualBytes, expectedBytes) != 1 {
		return "", "", fmt.Errorf("%w: got %s, want %s", ErrSHA256Mismatch, hex.EncodeToString(actualBytes), expectedHex)
	}

	_ = StripZoneIdentifier(tmpPath)
	cleanup = false
	return tmpPath, expectedHex, nil
}

func extractZapretArchive(archivePath, stagingDir string) error {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return fmt.Errorf("%w: open zip: %v", ErrInvalidArchive, err)
	}
	defer func() { _ = zr.Close() }()

	if err := os.MkdirAll(stagingDir, 0o755); err != nil {
		return fmt.Errorf("zapret: create staging dir: %w", err)
	}

	// Detect optional single top-level wrapper folder (GitHub release zipballs often wrap files in repo-ver/).
	topPrefix := detectSingleTopPrefix(zr.File)

	cleanStage := filepath.Clean(stagingDir)
	for _, f := range zr.File {
		if f.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("%w: symlinks are forbidden in archive (%s)", ErrInvalidArchive, f.Name)
		}
		rel := strings.ReplaceAll(f.Name, "\\", "/")
		if topPrefix != "" && strings.HasPrefix(rel, topPrefix) {
			rel = strings.TrimPrefix(rel, topPrefix)
		}
		rel = strings.TrimPrefix(rel, "./")
		rel = strings.TrimSpace(rel)
		if rel == "" || rel == "." {
			continue
		}
		if strings.HasPrefix(rel, "/") || strings.Contains(rel, ":") || strings.Contains(rel, "..") {
			return fmt.Errorf("%w: unsafe archive entry path %q", ErrInvalidArchive, f.Name)
		}

		dstPath := filepath.Join(cleanStage, filepath.FromSlash(rel))
		if !isSubPath(cleanStage, dstPath) {
			return fmt.Errorf("%w: archive entry escapes staging dir %q", ErrInvalidArchive, f.Name)
		}

		if f.FileInfo().IsDir() {
			if err := os.MkdirAll(dstPath, 0o755); err != nil {
				return err
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(dstPath), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			_ = rc.Close()
			return err
		}
		written, copyErr := io.Copy(out, io.LimitReader(rc, maxExtractedFileBytes+1))
		closeOutErr := out.Close()
		_ = rc.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeOutErr != nil {
			return closeOutErr
		}
		if written > maxExtractedFileBytes {
			return fmt.Errorf("%w: entry %q exceeds max file size", ErrInvalidArchive, f.Name)
		}
	}

	if err := StripZoneIdentifierTree(cleanStage); err != nil {
		return err
	}

	if err := ensureExtractedWinwsBinary(cleanStage); err != nil {
		return err
	}
	return nil
}

func ensureExtractedWinwsBinary(cleanStage string) error {
	candidates := []string{WinwsRelPath, Winws2RelPath}
	for _, relPath := range candidates {
		binPath := filepath.Join(cleanStage, filepath.FromSlash(relPath))
		if info, err := os.Stat(binPath); err == nil && !info.IsDir() {
			return nil
		}
		rootPath := filepath.Join(cleanStage, filepath.Base(relPath))
		if info, err := os.Stat(rootPath); err == nil && !info.IsDir() {
			if mkErr := os.MkdirAll(filepath.Dir(binPath), 0o755); mkErr != nil {
				return mkErr
			}
			if mvErr := os.Rename(rootPath, binPath); mvErr != nil {
				return mvErr
			}
			return nil
		}
	}
	return fmt.Errorf("%w: archive missing %s or %s", ErrInvalidArchive, WinwsRelPath, Winws2RelPath)
}

func detectSingleTopPrefix(files []*zip.File) string {
	var top string
	for _, f := range files {
		rel := strings.ReplaceAll(f.Name, "\\", "/")
		rel = strings.TrimPrefix(rel, "./")
		if rel == "" {
			continue
		}
		if f.FileInfo().IsDir() && !strings.Contains(rel, "/") {
			rel += "/"
		}
		parts := strings.SplitN(rel, "/", 2)
		if len(parts) < 2 {
			// A top-level file exists directly at archive root.
			return ""
		}
		if top == "" {
			top = parts[0] + "/"
		} else if top != parts[0]+"/" {
			return ""
		}
	}
	if top == "bin/" || top == "lists/" || top == "lua/" {
		return ""
	}
	return top
}

func isSubPath(root, target string) bool {
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// StripZoneIdentifier removes the Windows NTFS Mark-of-the-Web Alternate Data Stream
// (:Zone.Identifier) from filePath if present.
func StripZoneIdentifier(filePath string) error {
	if strings.TrimSpace(filePath) == "" {
		return nil
	}
	adsPath := filePath + ":Zone.Identifier"
	err := os.Remove(adsPath)
	if err == nil || isNotFoundWinErr(err) {
		return nil
	}
	return fmt.Errorf("zapret: strip Zone.Identifier on %s: %w", filePath, err)
}

// StripZoneIdentifierTree removes :Zone.Identifier streams from rootDir and all
// files/directories inside it.
func StripZoneIdentifierTree(rootDir string) error {
	if strings.TrimSpace(rootDir) == "" {
		return nil
	}
	return filepath.WalkDir(rootDir, func(path string, _ os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return StripZoneIdentifier(path)
	})
}

func isNotFoundWinErr(err error) bool {
	if errors.Is(err, os.ErrNotExist) {
		return true
	}
	var errno syscall.Errno
	if errors.As(err, &errno) {
		return errno == windows.ERROR_FILE_NOT_FOUND || errno == windows.ERROR_PATH_NOT_FOUND
	}
	return false
}
