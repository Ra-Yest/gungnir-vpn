package update

import (
	"bytes"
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
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
)

const (
	// DefaultRepo is the canonical GitHub repository for Gungnir VPN releases.
	DefaultRepo = "Ra-Yest/gungnir-vpn"
	// DefaultMetadataURL points to the latest GitHub Release endpoint.
	DefaultMetadataURL = "https://api.github.com/repos/" + DefaultRepo + "/releases/latest"

	defaultCheckTimeout    = 15 * time.Second
	defaultDownloadTimeout = 10 * time.Minute
	maxMetadataBytes       = 2 * 1024 * 1024
	maxInstallerBytes      = 512 * 1024 * 1024
	defaultCurrentVersion  = "1.1.0"
)

var (
	// ErrInvalidMetadata indicates release metadata JSON is malformed or missing required fields.
	ErrInvalidMetadata = errors.New("update: invalid release metadata")
	// ErrMissingSHA256 indicates release metadata does not include a SHA-256 digest.
	ErrMissingSHA256 = errors.New("update: release SHA-256 digest is required")
	// ErrInvalidSHA256 indicates a SHA-256 digest string is not a valid 64-character hex digest.
	ErrInvalidSHA256 = errors.New("update: invalid SHA-256 digest format")
	// ErrSHA256Mismatch indicates downloaded or verified bytes do not match the expected SHA-256 digest.
	ErrSHA256Mismatch = errors.New("update: SHA-256 verification failed")
	// ErrInsecureURL indicates a release metadata or installer URL does not use HTTPS.
	ErrInsecureURL = errors.New("update: URL must use https")
	// ErrNoInstallerAsset indicates a GitHub Release has no eligible Windows installer asset.
	ErrNoInstallerAsset = errors.New("update: no eligible Windows installer asset in release")
)

// ReleaseMetadata describes a parsed release entry from GitHub Releases JSON or
// a dedicated release metadata JSON manifest.
type ReleaseMetadata struct {
	Version         string `json:"version"`
	Changelog       string `json:"changelog"`
	DownloadURL     string `json:"download_url"`
	SHA256          string `json:"sha256"`
	PublishedAtUnix int64  `json:"published_at_unix"`
	Prerelease      bool   `json:"prerelease"`

	companionSHAURL   string
	selectedAssetName string
}

// CheckResult is the evaluated update check outcome comparing current vs latest release.
type CheckResult struct {
	UpdateAvailable bool
	CurrentVersion  string
	LatestVersion   string
	Changelog       string
	DownloadURL     string
	SHA256          string
	PublishedAtUnix int64
	Prerelease      bool
}

// CheckerConfig configures GitHub Releases update checking and installer verification.
type CheckerConfig struct {
	CurrentVersion        string
	MetadataURL           string
	HTTPClient            *http.Client
	AllowInsecureTestURLs bool
	RejectDowngrade       bool
}

// Checker fetches release metadata from GitHub Releases, evaluates semver upgrades,
// rejects SHA-256 failures and downgrades, and verifies downloaded installers.
type Checker struct {
	currentVersion        Semver
	metadataURL           string
	httpClient            *http.Client
	allowInsecureTestURLs bool
	rejectDowngrade       bool
}

// NewChecker constructs an update Checker with validated defaults.
func NewChecker(cfg CheckerConfig) (*Checker, error) {
	curRaw := strings.TrimSpace(cfg.CurrentVersion)
	if curRaw == "" {
		curRaw = defaultCurrentVersion
	}
	cur, err := ParseSemver(curRaw)
	if err != nil {
		return nil, fmt.Errorf("update: current version: %w", err)
	}
	metaURL := strings.TrimSpace(cfg.MetadataURL)
	if metaURL == "" {
		metaURL = DefaultMetadataURL
	}
	if err := validateHTTPURL(metaURL, cfg.AllowInsecureTestURLs); err != nil {
		return nil, err
	}
	client := cfg.HTTPClient
	if client == nil {
		client = &http.Client{}
	}
	return &Checker{
		currentVersion:        cur,
		metadataURL:           metaURL,
		httpClient:            client,
		allowInsecureTestURLs: cfg.AllowInsecureTestURLs,
		rejectDowngrade:       cfg.RejectDowngrade,
	}, nil
}

// CurrentVersion returns the normalized current semantic version string.
func (c *Checker) CurrentVersion() string {
	return c.currentVersion.String()
}

// Check fetches remote release metadata JSON, parses and validates it, and compares
// the latest eligible version against the current version.
func (c *Checker) Check(ctx context.Context, includePrerelease bool) (CheckResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultDownloadTimeout)
		defer cancel()
	}
	body, err := c.fetchBytes(ctx, c.metadataURL, maxMetadataBytes)
	if err != nil {
		return CheckResult{}, err
	}

	meta, hasEligible, err := parseReleaseMetadataInternal(body, includePrerelease)
	if err != nil {
		return CheckResult{}, err
	}
	if !hasEligible {
		return CheckResult{
			UpdateAvailable: false,
			CurrentVersion:  c.currentVersion.String(),
			LatestVersion:   c.currentVersion.String(),
		}, nil
	}

	if meta.SHA256 == "" && meta.companionSHAURL != "" {
		if err := validateHTTPURL(meta.companionSHAURL, c.allowInsecureTestURLs); err != nil {
			return CheckResult{}, err
		}
		shaBytes, sErr := c.fetchBytes(ctx, meta.companionSHAURL, 64*1024)
		if sErr != nil {
			return CheckResult{}, fmt.Errorf("update: fetch companion sha256: %w", sErr)
		}
		parsedSHA, pErr := parseCompanionSHA256(shaBytes, meta.selectedAssetName)
		if pErr != nil {
			return CheckResult{}, pErr
		}
		meta.SHA256 = parsedSHA
	}

	return c.evaluateMetadata(meta)
}

// CheckUpdate implements rpc.UpdateChecker by returning a Protobuf CheckUpdateResponse.
func (c *Checker) CheckUpdate(ctx context.Context, includePrerelease bool) (*enginev1.CheckUpdateResponse, error) {
	res, err := c.Check(ctx, includePrerelease)
	if err != nil {
		return nil, err
	}
	return &enginev1.CheckUpdateResponse{
		UpdateAvailable: res.UpdateAvailable,
		CurrentVersion:  res.CurrentVersion,
		LatestVersion:   res.LatestVersion,
		Changelog:       res.Changelog,
		DownloadUrl:     res.DownloadURL,
		Sha256:          res.SHA256,
		PublishedAtUnix: res.PublishedAtUnix,
	}, nil
}

// DownloadUpdate checks for an available update, downloads the installer into destDir,
// verifies its SHA-256 digest, and returns the local installer path.
func (c *Checker) DownloadUpdate(ctx context.Context, includePrerelease bool, destDir string) (*enginev1.DownloadUpdateResponse, error) {
	res, err := c.Check(ctx, includePrerelease)
	if err != nil {
		return nil, err
	}
	if !res.UpdateAvailable {
		return nil, ErrAlreadyUpToDate
	}
	if strings.TrimSpace(destDir) == "" {
		destDir = filepath.Join(os.TempDir(), "gungnir-updates")
	}
	path, err := c.DownloadAndVerify(ctx, ReleaseMetadata{
		Version:         res.LatestVersion,
		Changelog:       res.Changelog,
		DownloadURL:     res.DownloadURL,
		SHA256:          res.SHA256,
		PublishedAtUnix: res.PublishedAtUnix,
		Prerelease:      res.Prerelease,
	}, destDir)
	if err != nil {
		return nil, err
	}
	return &enginev1.DownloadUpdateResponse{
		InstallerPath: path,
		Version:       res.LatestVersion,
		Sha256:        res.SHA256,
	}, nil
}

// DownloadAndVerify downloads the installer referenced by meta into destDir,
// rejects downgrade versions and insecure URLs, verifies the SHA-256 digest in
// constant time, strips Zone.Identifier if present, and returns the verified file path.
func (c *Checker) DownloadAndVerify(ctx context.Context, meta ReleaseMetadata, destDir string) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultDownloadTimeout)
		defer cancel()
	}
	if err := ValidateUpgrade(c.currentVersion.String(), meta.Version); err != nil {
		return "", err
	}
	expectedHex, err := ParseSHA256(meta.SHA256)
	if err != nil {
		return "", err
	}
	if err := validateHTTPURL(meta.DownloadURL, c.allowInsecureTestURLs); err != nil {
		return "", err
	}
	if strings.TrimSpace(destDir) == "" {
		return "", errors.New("update: destination directory is required")
	}
	if err := os.MkdirAll(destDir, 0o755); err != nil {
		return "", fmt.Errorf("update: create destination dir: %w", err)
	}

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, strings.TrimSpace(meta.DownloadURL), nil)
	if err != nil {
		return "", fmt.Errorf("update: build download request: %w", err)
	}
	req.Header.Set("User-Agent", "Gungnir-VPN-Updater/1.0")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("update: download installer: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("update: installer download HTTP %d", resp.StatusCode)
	}

	tmpFile, err := os.CreateTemp(destDir, "gungnir-update-*.tmp")
	if err != nil {
		return "", fmt.Errorf("update: create temp installer file: %w", err)
	}
	tmpPath := tmpFile.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	hasher := sha256.New()
	n, copyErr := io.Copy(io.MultiWriter(tmpFile, hasher), io.LimitReader(resp.Body, maxInstallerBytes+1))
	closeErr := tmpFile.Close()
	if copyErr != nil {
		return "", fmt.Errorf("update: write installer: %w", copyErr)
	}
	if closeErr != nil {
		return "", fmt.Errorf("update: close installer: %w", closeErr)
	}
	if n > maxInstallerBytes {
		return "", fmt.Errorf("update: installer exceeds maximum size %d bytes", maxInstallerBytes)
	}

	actualBytes := hasher.Sum(nil)
	expectedBytes, _ := hex.DecodeString(expectedHex)
	if subtle.ConstantTimeCompare(actualBytes, expectedBytes) != 1 {
		return "", fmt.Errorf("%w: got %s, want %s", ErrSHA256Mismatch, hex.EncodeToString(actualBytes), expectedHex)
	}

	_ = os.Remove(tmpPath + ":Zone.Identifier")

	ver, _ := ParseSemver(meta.Version)
	finalName := fmt.Sprintf("GungnirVPN-Setup-%s.exe", ver.String())
	finalPath := filepath.Join(destDir, finalName)
	_ = os.Remove(finalPath)
	if err := os.Rename(tmpPath, finalPath); err != nil {
		return "", fmt.Errorf("update: finalize installer path: %w", err)
	}
	cleanup = false
	return finalPath, nil
}

// VerifyFileSHA256 computes the SHA-256 digest of filePath and compares it against
// expectedSHA256 in constant time.
func VerifyFileSHA256(filePath, expectedSHA256 string) error {
	expectedHex, err := ParseSHA256(expectedSHA256)
	if err != nil {
		return err
	}
	f, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("update: open file for verification: %w", err)
	}
	defer func() { _ = f.Close() }()

	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return fmt.Errorf("update: hash file: %w", err)
	}
	actual := h.Sum(nil)
	expected, _ := hex.DecodeString(expectedHex)
	if subtle.ConstantTimeCompare(actual, expected) != 1 {
		return fmt.Errorf("%w: got %s, want %s", ErrSHA256Mismatch, hex.EncodeToString(actual), expectedHex)
	}
	return nil
}

// ParseSHA256 validates and normalizes a 64-character hexadecimal SHA-256 string
// (with optional "sha256:" prefix).
func ParseSHA256(raw string) (string, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return "", ErrMissingSHA256
	}
	s = strings.TrimPrefix(strings.ToLower(s), "sha256:")
	s = strings.TrimSpace(s)
	if len(s) != 64 {
		return "", fmt.Errorf("%w: length %d != 64", ErrInvalidSHA256, len(s))
	}
	if _, err := hex.DecodeString(s); err != nil {
		return "", fmt.Errorf("%w: %v", ErrInvalidSHA256, err)
	}
	return s, nil
}

// ParseReleaseMetadata parses either a direct release metadata JSON object or a
// GitHub Releases API response (single release object or array of releases).
func ParseReleaseMetadata(data []byte, includePrerelease bool) (ReleaseMetadata, error) {
	meta, hasEligible, err := parseReleaseMetadataInternal(data, includePrerelease)
	if err != nil {
		return ReleaseMetadata{}, err
	}
	if !hasEligible {
		return ReleaseMetadata{}, fmt.Errorf("%w: no eligible non-draft release", ErrInvalidMetadata)
	}
	return meta, nil
}

func (c *Checker) evaluateMetadata(meta ReleaseMetadata) (CheckResult, error) {
	cand, err := ParseSemver(meta.Version)
	if err != nil {
		return CheckResult{}, err
	}

	if meta.DownloadURL != "" {
		if err := validateHTTPURL(meta.DownloadURL, c.allowInsecureTestURLs); err != nil {
			return CheckResult{}, err
		}
		if meta.SHA256 == "" {
			return CheckResult{}, ErrMissingSHA256
		}
	}

	cmp := CompareSemver(cand, c.currentVersion)
	if cmp < 0 {
		if c.rejectDowngrade {
			return CheckResult{}, fmt.Errorf("%w: %s < %s", ErrDowngradeVersion, cand.String(), c.currentVersion.String())
		}
		return CheckResult{
			UpdateAvailable: false,
			CurrentVersion:  c.currentVersion.String(),
			LatestVersion:   cand.String(),
			PublishedAtUnix: meta.PublishedAtUnix,
			Prerelease:      meta.Prerelease,
		}, nil
	}
	if cmp == 0 {
		return CheckResult{
			UpdateAvailable: false,
			CurrentVersion:  c.currentVersion.String(),
			LatestVersion:   cand.String(),
			PublishedAtUnix: meta.PublishedAtUnix,
			Prerelease:      meta.Prerelease,
		}, nil
	}

	// Newer version found: installer download URL and SHA-256 are mandatory.
	if strings.TrimSpace(meta.DownloadURL) == "" {
		return CheckResult{}, ErrNoInstallerAsset
	}
	shaHex, err := ParseSHA256(meta.SHA256)
	if err != nil {
		return CheckResult{}, err
	}

	return CheckResult{
		UpdateAvailable: true,
		CurrentVersion:  c.currentVersion.String(),
		LatestVersion:   cand.String(),
		Changelog:       meta.Changelog,
		DownloadURL:     meta.DownloadURL,
		SHA256:          shaHex,
		PublishedAtUnix: meta.PublishedAtUnix,
		Prerelease:      meta.Prerelease,
	}, nil
}

func (c *Checker) fetchBytes(ctx context.Context, rawURL string, limit int64) ([]byte, error) {
	if _, hasDeadline := ctx.Deadline(); !hasDeadline {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, defaultCheckTimeout)
		defer cancel()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, fmt.Errorf("update: build request: %w", err)
	}
	req.Header.Set("Accept", "application/vnd.github+json, application/json")
	req.Header.Set("User-Agent", "Gungnir-VPN-Updater/1.0")

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("update: fetch %s: %w", rawURL, err)
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("update: HTTP %d from %s", resp.StatusCode, rawURL)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, fmt.Errorf("update: read response: %w", err)
	}
	if int64(len(raw)) > limit {
		return nil, fmt.Errorf("%w: payload exceeds %d bytes", ErrInvalidMetadata, limit)
	}
	return raw, nil
}

type rawReleasePayload struct {
	Version         string            `json:"version"`
	TagName         string            `json:"tag_name"`
	Changelog       string            `json:"changelog"`
	Body            string            `json:"body"`
	DownloadURL     string            `json:"download_url"`
	SHA256          string            `json:"sha256"`
	PublishedAt     string            `json:"published_at"`
	PublishedAtUnix int64             `json:"published_at_unix"`
	Prerelease      bool              `json:"prerelease"`
	Draft           bool              `json:"draft"`
	Assets          []rawReleaseAsset `json:"assets"`
}

type rawReleaseAsset struct {
	Name               string `json:"name"`
	BrowserDownloadURL string `json:"browser_download_url"`
	Digest             string `json:"digest"`
	SHA256             string `json:"sha256"`
}

func parseReleaseMetadataInternal(data []byte, includePrerelease bool) (ReleaseMetadata, bool, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return ReleaseMetadata{}, false, fmt.Errorf("%w: empty body", ErrInvalidMetadata)
	}

	if trimmed[0] == '[' {
		var list []rawReleasePayload
		if err := decodeStrictJSON(trimmed, &list); err != nil {
			return ReleaseMetadata{}, false, fmt.Errorf("%w: %v", ErrInvalidMetadata, err)
		}
		var (
			bestMeta ReleaseMetadata
			bestVer  Semver
			found    bool
		)
		for _, item := range list {
			if item.Draft || (item.Prerelease && !includePrerelease) {
				continue
			}
			meta, err := normalizeRawPayload(item)
			if err != nil {
				return ReleaseMetadata{}, false, err
			}
			if meta.Prerelease && !includePrerelease {
				continue
			}
			v, _ := ParseSemver(meta.Version)
			if !found || CompareSemver(v, bestVer) > 0 {
				bestMeta = meta
				bestVer = v
				found = true
			}
		}
		return bestMeta, found, nil
	}

	if trimmed[0] != '{' {
		return ReleaseMetadata{}, false, fmt.Errorf("%w: expected JSON object or array", ErrInvalidMetadata)
	}

	var single rawReleasePayload
	if err := decodeStrictJSON(trimmed, &single); err != nil {
		return ReleaseMetadata{}, false, fmt.Errorf("%w: %v", ErrInvalidMetadata, err)
	}
	if single.Draft || (single.Prerelease && !includePrerelease) {
		return ReleaseMetadata{}, false, nil
	}
	meta, err := normalizeRawPayload(single)
	if err != nil {
		return ReleaseMetadata{}, false, err
	}
	if meta.Prerelease && !includePrerelease {
		return ReleaseMetadata{}, false, nil
	}
	return meta, true, nil
}

func decodeStrictJSON(data []byte, dst any) error {
	dec := json.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(dst); err != nil {
		return err
	}
	var trailing any
	if err := dec.Decode(&trailing); err != io.EOF {
		return errors.New("unexpected trailing JSON tokens")
	}
	return nil
}

func normalizeRawPayload(raw rawReleasePayload) (ReleaseMetadata, error) {
	verStr := strings.TrimSpace(raw.Version)
	if verStr == "" {
		verStr = strings.TrimSpace(raw.TagName)
	}
	if verStr == "" {
		return ReleaseMetadata{}, fmt.Errorf("%w: missing version or tag_name", ErrInvalidMetadata)
	}
	ver, err := ParseSemver(verStr)
	if err != nil {
		return ReleaseMetadata{}, err
	}

	changelog := raw.Changelog
	if strings.TrimSpace(changelog) == "" {
		changelog = raw.Body
	}

	publishedUnix := raw.PublishedAtUnix
	if publishedUnix == 0 && strings.TrimSpace(raw.PublishedAt) != "" {
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(raw.PublishedAt))
		if err != nil {
			return ReleaseMetadata{}, fmt.Errorf("%w: invalid published_at %q: %v", ErrInvalidMetadata, raw.PublishedAt, err)
		}
		publishedUnix = t.Unix()
	}

	dlURL := strings.TrimSpace(raw.DownloadURL)
	shaRaw := strings.TrimSpace(raw.SHA256)
	var (
		companionSHAURL   string
		selectedAssetName string
	)

	if dlURL == "" && len(raw.Assets) > 0 {
		for _, a := range raw.Assets {
			lower := strings.ToLower(strings.TrimSpace(a.Name))
			// Never treat Zapret/WinDivert archives as main app installer assets.
			if strings.Contains(lower, "zapret") || strings.Contains(lower, "windivert") || strings.Contains(lower, "winws") {
				continue
			}
			if strings.HasSuffix(lower, ".exe") || strings.HasSuffix(lower, ".msi") {
				selectedAssetName = lower
				dlURL = strings.TrimSpace(a.BrowserDownloadURL)
				if shaRaw == "" {
					shaRaw = strings.TrimSpace(a.Digest)
					if shaRaw == "" {
						shaRaw = strings.TrimSpace(a.SHA256)
					}
				}
				break
			}
		}
		if selectedAssetName != "" && shaRaw == "" {
			wantCompanion := selectedAssetName + ".sha256"
			var sumsURL string
			for _, a := range raw.Assets {
				lower := strings.ToLower(strings.TrimSpace(a.Name))
				if lower == wantCompanion {
					companionSHAURL = strings.TrimSpace(a.BrowserDownloadURL)
					break
				}
				if lower == "sha256sums.txt" || lower == "sha256sums" {
					sumsURL = strings.TrimSpace(a.BrowserDownloadURL)
				}
			}
			if companionSHAURL == "" && sumsURL != "" {
				companionSHAURL = sumsURL
			}
		}
	}

	var shaHex string
	if shaRaw != "" {
		parsed, err := ParseSHA256(shaRaw)
		if err != nil {
			return ReleaseMetadata{}, err
		}
		shaHex = parsed
	}

	return ReleaseMetadata{
		Version:           ver.String(),
		Changelog:         strings.TrimSpace(changelog),
		DownloadURL:       dlURL,
		SHA256:            shaHex,
		PublishedAtUnix:   publishedUnix,
		Prerelease:        raw.Prerelease || ver.PreRelease != "",
		companionSHAURL:   companionSHAURL,
		selectedAssetName: selectedAssetName,
	}, nil
}

func parseCompanionSHA256(data []byte, assetName string) (string, error) {
	lines := strings.Split(string(data), "\n")
	want := strings.ToLower(strings.TrimSpace(assetName))
	var nonEmpty []string
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			continue
		}
		nonEmpty = append(nonEmpty, trimmed)
	}
	if len(nonEmpty) == 0 {
		return "", ErrMissingSHA256
	}
	if want != "" {
		for _, line := range nonEmpty {
			fields := strings.Fields(line)
			if len(fields) >= 2 {
				fileToken := strings.ToLower(strings.TrimPrefix(fields[1], "*"))
				if fileToken == want || strings.ToLower(filepath.Base(fileToken)) == want {
					return ParseSHA256(fields[0])
				}
			}
		}
		if len(nonEmpty) > 1 {
			return "", ErrMissingSHA256
		}
	}
	fields := strings.Fields(nonEmpty[0])
	if len(fields) == 0 {
		return "", ErrMissingSHA256
	}
	return ParseSHA256(fields[0])
}

func validateHTTPURL(raw string, allowHTTP bool) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return fmt.Errorf("%w: empty URL", ErrInvalidMetadata)
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Host == "" {
		return fmt.Errorf("%w: invalid URL %q", ErrInvalidMetadata, raw)
	}
	switch strings.ToLower(u.Scheme) {
	case "https":
		return nil
	case "http":
		if allowHTTP {
			return nil
		}
		return fmt.Errorf("%w: %q", ErrInsecureURL, raw)
	default:
		return fmt.Errorf("%w: unsupported scheme in %q", ErrInsecureURL, raw)
	}
}
