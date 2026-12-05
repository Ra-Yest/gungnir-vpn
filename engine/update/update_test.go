package update

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
)

func TestSemverParseCompareAndValidateUpgrade(t *testing.T) {
	v1, err := ParseSemver("v1.0.0")
	if err != nil {
		t.Fatalf("ParseSemver(v1.0.0): %v", err)
	}
	if v1.String() != "1.0.0" {
		t.Fatalf("expected 1.0.0, got %q", v1.String())
	}

	order := []string{
		"1.0.0-alpha",
		"1.0.0-alpha.1",
		"1.0.0-alpha.beta",
		"1.0.0-beta",
		"1.0.0-beta.2",
		"1.0.0-beta.11",
		"1.0.0-rc.1",
		"1.0.0+build.42",
		"1.0.1",
		"1.2.0",
		"1.10.0",
		"2.0.0",
	}
	for i := 0; i < len(order)-1; i++ {
		cmp, err := CompareVersions(order[i], order[i+1])
		if err != nil {
			t.Fatalf("CompareVersions(%q, %q): %v", order[i], order[i+1], err)
		}
		if cmp >= 0 {
			t.Fatalf("expected %q < %q, got cmp=%d", order[i], order[i+1], cmp)
		}
		rev, _ := CompareVersions(order[i+1], order[i])
		if rev <= 0 {
			t.Fatalf("expected %q > %q, got rev=%d", order[i+1], order[i], rev)
		}
	}

	if cmp, err := CompareVersions("1.0.0+build1", "v1.0.0+build2"); err != nil || cmp != 0 {
		t.Fatalf("expected equal ignoring build metadata, got cmp=%d err=%v", cmp, err)
	}

	// Upgrade validation.
	if err := ValidateUpgrade("1.0.0", "1.0.1"); err != nil {
		t.Fatalf("expected valid upgrade 1.0.0 -> 1.0.1, got %v", err)
	}
	if err := ValidateUpgrade("1.0.0", "1.0.0"); !errors.Is(err, ErrAlreadyUpToDate) {
		t.Fatalf("expected ErrAlreadyUpToDate, got %v", err)
	}
	if err := ValidateUpgrade("1.2.0", "1.1.9"); !errors.Is(err, ErrDowngradeVersion) {
		t.Fatalf("expected ErrDowngradeVersion, got %v", err)
	}

	// Negative semver cases.
	for _, bad := range []string{"", "v", "1.0", "01.0.0", "1.0.0-", "1.0.0+", "1.0.x", "1.0.0-01"} {
		if _, err := ParseSemver(bad); !errors.Is(err, ErrInvalidSemver) {
			t.Fatalf("expected ErrInvalidSemver for %q, got %v", bad, err)
		}
	}
}

func TestParseReleaseMetadataFormatsAndValidation(t *testing.T) {
	validSHA := sha256Hex([]byte("installer-payload"))

	// 1. Direct release metadata JSON.
	directJSON := fmt.Sprintf(`{
		"version": "v1.2.0",
		"changelog": "Added split tunneling polish",
		"download_url": "https://github.com/gungnir-vpn/gungnir-vpn/releases/download/v1.2.0/GungnirVPN-Setup-1.2.0.exe",
		"sha256": %q,
		"published_at": "2026-11-29T12:00:00Z"
	}`, validSHA)
	meta, err := ParseReleaseMetadata([]byte(directJSON), false)
	if err != nil {
		t.Fatalf("ParseReleaseMetadata(direct): %v", err)
	}
	if meta.Version != "1.2.0" || meta.SHA256 != validSHA || meta.PublishedAtUnix == 0 {
		t.Fatalf("unexpected direct metadata: %+v", meta)
	}

	// 2. GitHub Releases API array: skips draft, skips prerelease when includePrerelease=false, skips zapret asset.
	ghArrayJSON := fmt.Sprintf(`[
		{
			"tag_name": "v1.3.0-rc.1",
			"prerelease": true,
			"body": "RC notes",
			"published_at": "2026-11-30T08:00:00Z",
			"assets": [
				{"name": "GungnirVPN-Setup-1.3.0-rc.1.exe", "browser_download_url": "https://example.invalid/rc.exe", "digest": "sha256:%s"}
			]
		},
		{
			"tag_name": "v1.2.5",
			"prerelease": false,
			"draft": true,
			"assets": [
				{"name": "GungnirVPN-Setup-1.2.5.exe", "browser_download_url": "https://example.invalid/draft.exe", "digest": "sha256:%s"}
			]
		},
		{
			"tag_name": "v1.1.0",
			"prerelease": false,
			"body": "Stable 1.1.0",
			"published_at": "2026-11-28T10:00:00Z",
			"assets": [
				{"name": "zapret-discord-youtube-v1.10.4.zip", "browser_download_url": "https://example.invalid/zapret.zip", "digest": "sha256:%s"},
				{"name": "GungnirVPN-Setup-1.1.0.exe", "browser_download_url": "https://example.invalid/setup-1.1.0.exe", "digest": "sha256:%s"}
			]
		}
	]`, validSHA, validSHA, validSHA, validSHA)

	stableMeta, err := ParseReleaseMetadata([]byte(ghArrayJSON), false)
	if err != nil {
		t.Fatalf("ParseReleaseMetadata(ghArray stable): %v", err)
	}
	if stableMeta.Version != "1.1.0" || stableMeta.DownloadURL != "https://example.invalid/setup-1.1.0.exe" {
		t.Fatalf("expected stable 1.1.0 installer asset, got %+v", stableMeta)
	}

	preMeta, err := ParseReleaseMetadata([]byte(ghArrayJSON), true)
	if err != nil {
		t.Fatalf("ParseReleaseMetadata(ghArray prerelease): %v", err)
	}
	if preMeta.Version != "1.3.0-rc.1" || !preMeta.Prerelease {
		t.Fatalf("expected prerelease 1.3.0-rc.1, got %+v", preMeta)
	}

	// 3. Negative metadata cases.
	if _, err := ParseReleaseMetadata([]byte(`{"version":"1.2.0"`), false); !errors.Is(err, ErrInvalidMetadata) {
		t.Fatalf("expected ErrInvalidMetadata on truncated JSON, got %v", err)
	}
	if _, err := ParseReleaseMetadata([]byte(`{"version":"1.2.0"}{"extra":1}`), false); !errors.Is(err, ErrInvalidMetadata) {
		t.Fatalf("expected ErrInvalidMetadata on trailing JSON, got %v", err)
	}
	if _, err := ParseReleaseMetadata([]byte(`{"version":"1.2.0","sha256":"not-hex"}`), false); !errors.Is(err, ErrInvalidSHA256) {
		t.Fatalf("expected ErrInvalidSHA256 on bad sha256, got %v", err)
	}
}

func TestCheckerCheckAndDownloadAndVerify(t *testing.T) {
	installerBytes := []byte("MZ-gungnir-installer-v1.1.0")
	goodSHA := sha256Hex(installerBytes)
	badSHA := sha256Hex([]byte("tampered-bytes"))

	var (
		mode     atomic.Value
		srvURL   string
		hitCount atomic.Int32
	)
	mode.Store("newer")

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			switch mode.Load().(string) {
			case "newer":
				_, _ = fmt.Fprintf(w, `{
					"tag_name": "v1.1.0",
					"body": "Bug fixes and stability",
					"published_at": "2026-11-29T12:00:00Z",
					"assets": [
						{"name": "GungnirVPN-Setup-1.1.0.exe", "browser_download_url": "%s/download/setup.exe"},
						{"name": "GungnirVPN-Setup-1.1.0.exe.sha256", "browser_download_url": "%s/download/setup.exe.sha256"}
					]
				}`, srvURL, srvURL)
			case "uptodate":
				_, _ = fmt.Fprintf(w, `{"version":"1.0.0","changelog":"Current","download_url":"%s/download/setup.exe","sha256":%q}`, srvURL, goodSHA)
			case "downgrade":
				_, _ = fmt.Fprintf(w, `{"version":"0.9.5","changelog":"Older","download_url":"%s/download/setup.exe","sha256":%q}`, srvURL, goodSHA)
			case "malformed":
				_, _ = w.Write([]byte(`{"version":`))
			case "missing-sha":
				_, _ = fmt.Fprintf(w, `{"version":"1.1.0","changelog":"No hash","download_url":"%s/download/setup.exe"}`, srvURL)
			}
		case "/download/setup.exe.sha256":
			_, _ = fmt.Fprintf(w, "%s  GungnirVPN-Setup-1.1.0.exe\n", goodSHA)
		case "/download/setup.exe":
			hitCount.Add(1)
			_, _ = w.Write(installerBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	srvURL = srv.URL

	checker, err := NewChecker(CheckerConfig{
		CurrentVersion:        "1.0.0",
		MetadataURL:           srv.URL + "/releases/latest",
		HTTPClient:            srv.Client(),
		AllowInsecureTestURLs: true,
	})
	if err != nil {
		t.Fatalf("NewChecker: %v", err)
	}

	// 1. Newer release detection + companion .sha256 resolution.
	res, err := checker.Check(context.Background(), false)
	if err != nil {
		t.Fatalf("Check(newer): %v", err)
	}
	if !res.UpdateAvailable || res.LatestVersion != "1.1.0" || res.SHA256 != goodSHA || res.Changelog != "Bug fixes and stability" {
		t.Fatalf("unexpected newer CheckResult: %+v", res)
	}

	// 2. DownloadAndVerify succeeds with matching SHA-256.
	dlDir := t.TempDir()
	verifiedPath, err := checker.DownloadAndVerify(context.Background(), ReleaseMetadata{
		Version:     res.LatestVersion,
		DownloadURL: res.DownloadURL,
		SHA256:      res.SHA256,
	}, dlDir)
	if err != nil {
		t.Fatalf("DownloadAndVerify(good): %v", err)
	}
	if filepath.Base(verifiedPath) != "GungnirVPN-Setup-1.1.0.exe" {
		t.Fatalf("unexpected verified filename: %s", verifiedPath)
	}
	if err := VerifyFileSHA256(verifiedPath, goodSHA); err != nil {
		t.Fatalf("VerifyFileSHA256(good): %v", err)
	}
	if err := VerifyFileSHA256(verifiedPath, badSHA); !errors.Is(err, ErrSHA256Mismatch) {
		t.Fatalf("expected ErrSHA256Mismatch from VerifyFileSHA256, got %v", err)
	}

	// 3. DownloadAndVerify rejects SHA-256 mismatch and removes temp files.
	mismatchDir := t.TempDir()
	if _, err := checker.DownloadAndVerify(context.Background(), ReleaseMetadata{
		Version:     "1.1.0",
		DownloadURL: res.DownloadURL,
		SHA256:      badSHA,
	}, mismatchDir); !errors.Is(err, ErrSHA256Mismatch) {
		t.Fatalf("expected ErrSHA256Mismatch, got %v", err)
	}
	entries, _ := os.ReadDir(mismatchDir)
	if len(entries) != 0 {
		t.Fatalf("expected failed download temp file cleanup, found %d entries", len(entries))
	}

	// 4. DownloadAndVerify rejects downgrade versions BEFORE making an HTTP request.
	beforeHits := hitCount.Load()
	if _, err := checker.DownloadAndVerify(context.Background(), ReleaseMetadata{
		Version:     "0.9.0",
		DownloadURL: res.DownloadURL,
		SHA256:      goodSHA,
	}, dlDir); !errors.Is(err, ErrDowngradeVersion) {
		t.Fatalf("expected ErrDowngradeVersion, got %v", err)
	}
	if hitCount.Load() != beforeHits {
		t.Fatalf("downgrade should reject before downloading")
	}

	// 5. Up-to-date no-op & idempotency.
	mode.Store("uptodate")
	for i := 0; i < 2; i++ {
		upRes, err := checker.Check(context.Background(), false)
		if err != nil {
			t.Fatalf("Check(uptodate #%d): %v", i, err)
		}
		if upRes.UpdateAvailable || upRes.CurrentVersion != "1.0.0" || upRes.LatestVersion != "1.0.0" {
			t.Fatalf("unexpected uptodate result #%d: %+v", i, upRes)
		}
	}

	// 6. Downgrade check: default returns UpdateAvailable=false; RejectDowngrade=true errors.
	mode.Store("downgrade")
	dgRes, err := checker.Check(context.Background(), false)
	if err != nil || dgRes.UpdateAvailable {
		t.Fatalf("expected no update on older server release, got res=%+v err=%v", dgRes, err)
	}
	strictChecker, err := NewChecker(CheckerConfig{
		CurrentVersion:        "1.0.0",
		MetadataURL:           srv.URL + "/releases/latest",
		HTTPClient:            srv.Client(),
		AllowInsecureTestURLs: true,
		RejectDowngrade:       true,
	})
	if err != nil {
		t.Fatalf("NewChecker(strict): %v", err)
	}
	if _, err := strictChecker.Check(context.Background(), false); !errors.Is(err, ErrDowngradeVersion) {
		t.Fatalf("expected ErrDowngradeVersion in strict mode, got %v", err)
	}

	// 7. Malformed JSON & missing SHA-256 rejected.
	mode.Store("malformed")
	if _, err := checker.Check(context.Background(), false); !errors.Is(err, ErrInvalidMetadata) {
		t.Fatalf("expected ErrInvalidMetadata, got %v", err)
	}
	mode.Store("missing-sha")
	if _, err := checker.Check(context.Background(), false); !errors.Is(err, ErrMissingSHA256) {
		t.Fatalf("expected ErrMissingSHA256, got %v", err)
	}

	// 8. Insecure HTTP URL rejected by default when AllowInsecureTestURLs is false.
	if _, err := NewChecker(CheckerConfig{MetadataURL: "http://example.invalid/latest.json"}); !errors.Is(err, ErrInsecureURL) {
		t.Fatalf("expected ErrInsecureURL, got %v", err)
	}
}

func TestParseReleaseMetadataFiltersImplicitSemverPrerelease(t *testing.T) {
	validSHA := sha256Hex([]byte("installer-payload"))

	// Array payload: prerelease semver tag omits "prerelease": true; must still be skipped when includePrerelease=false.
	arrayJSON := fmt.Sprintf(`[
		{
			"tag_name": "v1.2.0-rc.1",
			"prerelease": false,
			"body": "Implicit RC",
			"assets": [
				{"name": "GungnirVPN-Setup-1.2.0-rc.1.exe", "browser_download_url": "https://example.invalid/rc.exe", "digest": "sha256:%s"}
			]
		},
		{
			"tag_name": "v1.1.0",
			"prerelease": false,
			"body": "Stable 1.1.0",
			"assets": [
				{"name": "GungnirVPN-Setup-1.1.0.exe", "browser_download_url": "https://example.invalid/1.1.0.exe", "digest": "sha256:%s"}
			]
		}
	]`, validSHA, validSHA)

	stableMeta, err := ParseReleaseMetadata([]byte(arrayJSON), false)
	if err != nil {
		t.Fatalf("ParseReleaseMetadata(array, false): %v", err)
	}
	if stableMeta.Version != "1.1.0" {
		t.Fatalf("expected stable 1.1.0 when includePrerelease=false, got %+v", stableMeta)
	}

	preMeta, err := ParseReleaseMetadata([]byte(arrayJSON), true)
	if err != nil {
		t.Fatalf("ParseReleaseMetadata(array, true): %v", err)
	}
	if preMeta.Version != "1.2.0-rc.1" || !preMeta.Prerelease {
		t.Fatalf("expected 1.2.0-rc.1 when includePrerelease=true, got %+v", preMeta)
	}

	// Single-object payload: version "1.2.0-beta.1" omits "prerelease": true.
	singleJSON := fmt.Sprintf(`{
		"version": "1.2.0-beta.1",
		"changelog": "Beta release",
		"download_url": "https://example.invalid/beta.exe",
		"sha256": %q
	}`, validSHA)

	if _, err := ParseReleaseMetadata([]byte(singleJSON), false); !errors.Is(err, ErrInvalidMetadata) {
		t.Fatalf("expected ErrInvalidMetadata when single implicit prerelease is filtered, got %v", err)
	}
	singlePreMeta, err := ParseReleaseMetadata([]byte(singleJSON), true)
	if err != nil || singlePreMeta.Version != "1.2.0-beta.1" || !singlePreMeta.Prerelease {
		t.Fatalf("expected single implicit prerelease when includePrerelease=true, got meta=%+v err=%v", singlePreMeta, err)
	}

	// Checker.Check treats single implicit prerelease as no eligible update when includePrerelease=false.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write([]byte(singleJSON))
	}))
	defer srv.Close()

	checker, err := NewChecker(CheckerConfig{
		CurrentVersion:        "1.0.0",
		MetadataURL:           srv.URL,
		HTTPClient:            srv.Client(),
		AllowInsecureTestURLs: true,
	})
	if err != nil {
		t.Fatalf("NewChecker: %v", err)
	}
	res, err := checker.Check(context.Background(), false)
	if err != nil {
		t.Fatalf("Check(false): %v", err)
	}
	if res.UpdateAvailable {
		t.Fatalf("expected UpdateAvailable=false when only implicit prerelease exists, got %+v", res)
	}
	resPre, err := checker.Check(context.Background(), true)
	if err != nil || !resPre.UpdateAvailable || resPre.LatestVersion != "1.2.0-beta.1" {
		t.Fatalf("expected UpdateAvailable=true for 1.2.0-beta.1 with includePrerelease=true, got res=%+v err=%v", resPre, err)
	}
}

func TestCheckerMultiPlatformReleaseMatchesWindowsCompanionSHA256(t *testing.T) {
	winInstallerBytes := []byte("MZ-gungnir-windows-installer-1.2.0")
	winSHA := sha256Hex(winInstallerBytes)
	apkSHA := sha256Hex([]byte("PK-gungnir-android-apk-1.2.0"))

	var baseURL string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			_, _ = fmt.Fprintf(w, `{
				"tag_name": "v1.2.0",
				"body": "Multi-platform release",
				"published_at": "2026-11-30T12:00:00Z",
				"assets": [
					{"name": "gungnir-vpn-1.2.0.apk", "browser_download_url": "%s/download/app.apk"},
					{"name": "gungnir-vpn-1.2.0.apk.sha256", "browser_download_url": "%s/download/app.apk.sha256"},
					{"name": "GungnirVPN-Setup-1.2.0.exe", "browser_download_url": "%s/download/setup.exe"},
					{"name": "GungnirVPN-Setup-1.2.0.exe.sha256", "browser_download_url": "%s/download/setup.exe.sha256"}
				]
			}`, baseURL, baseURL, baseURL, baseURL)
		case "/download/app.apk.sha256":
			_, _ = fmt.Fprintf(w, "%s  gungnir-vpn-1.2.0.apk\n", apkSHA)
		case "/download/setup.exe.sha256":
			_, _ = fmt.Fprintf(w, "%s  GungnirVPN-Setup-1.2.0.exe\n", winSHA)
		case "/download/setup.exe":
			_, _ = w.Write(winInstallerBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	baseURL = srv.URL

	checker, err := NewChecker(CheckerConfig{
		CurrentVersion:        "1.0.0",
		MetadataURL:           srv.URL + "/releases/latest",
		HTTPClient:            srv.Client(),
		AllowInsecureTestURLs: true,
	})
	if err != nil {
		t.Fatalf("NewChecker: %v", err)
	}

	res, err := checker.Check(context.Background(), false)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if !res.UpdateAvailable || res.DownloadURL != baseURL+"/download/setup.exe" || res.SHA256 != winSHA {
		t.Fatalf("expected Windows installer and its companion SHA-256 (%s), got %+v", winSHA, res)
	}

	verifiedPath, err := checker.DownloadAndVerify(context.Background(), ReleaseMetadata{
		Version:     res.LatestVersion,
		DownloadURL: res.DownloadURL,
		SHA256:      res.SHA256,
	}, t.TempDir())
	if err != nil {
		t.Fatalf("DownloadAndVerify(multi-platform): %v", err)
	}
	if err := VerifyFileSHA256(verifiedPath, winSHA); err != nil {
		t.Fatalf("VerifyFileSHA256: %v", err)
	}
}

func TestCheckerSHA256SUMSFormatDownloadAndMismatchCleanup(t *testing.T) {
	installerBytes := []byte("MZ-gungnir-setup-1.0.1-release-binary")
	validSHA := sha256Hex(installerBytes)
	wrongSHA := sha256Hex([]byte("corrupted-installer-bytes"))

	var (
		baseURL  string
		serveBad atomic.Bool
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/releases/latest":
			shaToServe := validSHA
			if serveBad.Load() {
				shaToServe = wrongSHA
			}
			_, _ = fmt.Fprintf(w, `{
				"tag_name": "v1.0.1",
				"body": "Release 1.0.1 changelog",
				"published_at": "2026-12-05T18:00:00Z",
				"assets": [
					{"name": "GungnirVPN-Setup-1.0.1.exe", "browser_download_url": "%s/download/GungnirVPN-Setup-1.0.1.exe"},
					{"name": "SHA256SUMS.txt", "browser_download_url": "%s/download/SHA256SUMS.txt"}
				]
			}`, baseURL, baseURL)
			_ = shaToServe
		case "/download/SHA256SUMS.txt":
			shaToServe := validSHA
			if serveBad.Load() {
				shaToServe = wrongSHA
			}
			_, _ = fmt.Fprintf(w, "%s  other-file.zip\n%s  GungnirVPN-Setup-1.0.1.exe\n", wrongSHA, shaToServe)
		case "/download/GungnirVPN-Setup-1.0.1.exe":
			_, _ = w.Write(installerBytes)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	baseURL = srv.URL

	checker, err := NewChecker(CheckerConfig{
		CurrentVersion:        "1.0.0",
		MetadataURL:           srv.URL + "/releases/latest",
		HTTPClient:            srv.Client(),
		AllowInsecureTestURLs: true,
	})
	if err != nil {
		t.Fatalf("NewChecker: %v", err)
	}

	res, err := checker.Check(context.Background(), false)
	if err != nil {
		t.Fatalf("Check: %v", err)
	}
	if !res.UpdateAvailable || res.CurrentVersion != "1.0.0" || res.LatestVersion != "1.0.1" {
		t.Fatalf("expected 1.0.0 -> 1.0.1 update available, got %+v", res)
	}
	if res.Changelog != "Release 1.0.1 changelog" || res.SHA256 != validSHA {
		t.Fatalf("unexpected metadata from SHA256SUMS.txt: %+v", res)
	}

	destDir := t.TempDir()
	dlResp, err := checker.DownloadUpdate(context.Background(), false, destDir)
	if err != nil {
		t.Fatalf("DownloadUpdate(valid): %v", err)
	}
	if dlResp.GetVersion() != "1.0.1" || dlResp.GetSha256() != validSHA {
		t.Fatalf("unexpected DownloadUpdateResponse: %+v", dlResp)
	}
	if err := VerifyFileSHA256(dlResp.GetInstallerPath(), validSHA); err != nil {
		t.Fatalf("VerifyFileSHA256: %v", err)
	}

	// Mismatched SHA-256 must fail and leave no temporary or installer file behind.
	serveBad.Store(true)
	badDir := t.TempDir()
	if _, err := checker.DownloadUpdate(context.Background(), false, badDir); !errors.Is(err, ErrSHA256Mismatch) {
		t.Fatalf("expected ErrSHA256Mismatch, got %v", err)
	}
	entries, err := os.ReadDir(badDir)
	if err != nil {
		t.Fatalf("ReadDir(badDir): %v", err)
	}
	if len(entries) != 0 {
		t.Fatalf("expected failed download temp file to be deleted, found %d entries", len(entries))
	}
}

func sha256Hex(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
