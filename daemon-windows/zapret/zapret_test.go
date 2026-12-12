//go:build windows

package zapret

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/runner"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
)

// TestHelperWinwsProcess acts as a fake winws.exe child process when invoked
// with GO_WANT_WINWS_HELPER=1 so tests can verify real Job Object termination.
func TestHelperWinwsProcess(t *testing.T) {
	if os.Getenv("GO_WANT_WINWS_HELPER") != "1" {
		return
	}
	time.Sleep(60 * time.Second)
	os.Exit(0)
}

func buildTestZapretZip(t *testing.T, files map[string]string) ([]byte, string) {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for name, body := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatalf("zip.Create(%s): %v", name, err)
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Fatalf("zip.Write(%s): %v", name, err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatalf("zip.Close: %v", err)
	}
	raw := buf.Bytes()
	sum := sha256.Sum256(raw)
	return raw, hex.EncodeToString(sum[:])
}

func sampleV1BatFiles() map[string]string {
	return map[string]string{
		"general.bat": "@echo off\r\n" +
			"start \"zapret\" /min \"%BIN%winws.exe\" --wf-tcp=80,443,%GameFilter% --wf-udp=443,19294-19344,50000-50100,%GameFilter% ^\r\n" +
			"--filter-tcp=80,443 --hostlist=\"%LISTS%list-general.txt\" --hostlist=\"%LISTS%list-general-user.txt\" --hostlist-exclude=\"%LISTS%list-exclude.txt\" --hostlist-exclude=\"%LISTS%list-exclude-user.txt\" --ipset-exclude=\"%LISTS%ipset-exclude.txt\" --ipset-exclude=\"%LISTS%ipset-exclude-user.txt\" --dpi-desync=fake,multisplit --dpi-desync-repeats=6 --dpi-desync-fooling=ts --new ^\r\n" +
			"--filter-tcp=443 --hostlist=\"%LISTS%list-google.txt\" --hostlist-exclude=\"%LISTS%list-exclude.txt\" --ipset-exclude=\"%LISTS%ipset-exclude.txt\" --dpi-desync=fake,multisplit --dpi-desync-repeats=6 --new ^\r\n" +
			"--filter-tcp=443 --ipset=\"%LISTS%ipset-all.txt\" --ipset-exclude=\"%LISTS%ipset-exclude.txt\" --dpi-desync=fake,multisplit --dpi-desync-repeats=6 --new ^\r\n" +
			"--filter-udp=%GameFilter% --ipset=\"%LISTS%ipset-all.txt\" --ipset-exclude=\"%LISTS%ipset-exclude.txt\" --dpi-desync=fake --dpi-desync-autottl=2 --dpi-desync-repeats=12 --dpi-desync-any-protocol=1\r\n",
		"general (ALT).bat": "@echo off\r\n" +
			"start \"zapret\" /min \"%BIN%winws.exe\" --wf-tcp=80,443,%GameFilter% --wf-udp=443,19294-19344,50000-50100,%GameFilter% ^\r\n" +
			"--filter-tcp=80,443 --hostlist=\"%LISTS%list-general.txt\" --hostlist=\"%LISTS%list-general-user.txt\" --hostlist-exclude=\"%LISTS%list-exclude.txt\" --ipset-exclude=\"%LISTS%ipset-exclude.txt\" --dpi-desync=fake,fakedsplit --dpi-desync-repeats=6 --dpi-desync-fooling=ts --new ^\r\n" +
			"--filter-tcp=443 --hostlist=\"%LISTS%list-google.txt\" --hostlist-exclude=\"%LISTS%list-exclude.txt\" --ipset-exclude=\"%LISTS%ipset-exclude.txt\" --dpi-desync=fake,fakedsplit --new ^\r\n" +
			"--filter-tcp=443 --ipset=\"%LISTS%ipset-all.txt\" --ipset-exclude=\"%LISTS%ipset-exclude.txt\" --dpi-desync=fake,fakedsplit --new ^\r\n" +
			"--filter-udp=%GameFilter% --ipset=\"%LISTS%ipset-all.txt\" --ipset-exclude=\"%LISTS%ipset-exclude.txt\" --dpi-desync=fake --dpi-desync-repeats=12\r\n",
		"general (ALT2).bat": "@echo off\r\n" +
			"start \"zapret\" /min \"%BIN%winws.exe\" --wf-tcp=80,443,%GameFilter% --wf-udp=443,%GameFilter% ^\r\n" +
			"--filter-tcp=80,443 --hostlist=\"%LISTS%list-general.txt\" --dpi-desync=multisplit --dpi-desync-split-seqovl=652 --dpi-desync-split-pos=2 --new ^\r\n" +
			"--filter-udp=%GameFilter% --ipset=\"%LISTS%ipset-all.txt\" --dpi-desync=fake --dpi-desync-repeats=10\r\n",
		"general (ALT13).bat": "@echo off\r\n" +
			"start \"zapret\" /min \"%BIN%winws.exe\" --wf-tcp=80,443,%GameFilter% --wf-udp=443,19294-19344,50000-50100,%GameFilter% ^\r\n" +
			"--filter-tcp=80,443 --hostlist=\"%LISTS%list-general.txt\" --hostlist-exclude=\"%LISTS%list-exclude.txt\" --ipset-exclude=\"%LISTS%ipset-exclude.txt\" --dpi-desync=fake,hostfakesplit --dpi-desync-repeats=8 --dpi-desync-fooling=ts,badseq --new ^\r\n" +
			"--filter-tcp=443 --ipset=\"%LISTS%ipset-all.txt\" --ipset-exclude=\"%LISTS%ipset-exclude.txt\" --dpi-desync=fake,hostfakesplit --dpi-desync-repeats=8 --new ^\r\n" +
			"--filter-udp=%GameFilter% --ipset=\"%LISTS%ipset-all.txt\" --ipset-exclude=\"%LISTS%ipset-exclude.txt\" --dpi-desync=fake --dpi-desync-repeats=12\r\n",
		"general (FAKE TLS AUTO).bat": "@echo off\r\n" +
			"start \"zapret\" /min \"%BIN%winws.exe\" --wf-tcp=80,443,%GameFilter% --wf-udp=443,%GameFilter% ^\r\n" +
			"--filter-tcp=80,443 --hostlist=\"%LISTS%list-general.txt\" --dpi-desync=fake --dpi-desync-repeats=6 --dpi-desync-autottl=2 --new ^\r\n" +
			"--filter-udp=%GameFilter% --ipset=\"%LISTS%ipset-all.txt\" --dpi-desync=fake --dpi-desync-repeats=10\r\n",
	}
}

func writeBatFilesToDir(t *testing.T, dir string, files map[string]string) {
	t.Helper()
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", dir, err)
	}
	for name, body := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(body), 0o644); err != nil {
			t.Fatalf("write %s: %v", name, err)
		}
	}
}

func baseFlowsealArchiveFiles(marker string) map[string]string {
	files := map[string]string{
		"zapret-discord-youtube-" + marker + "/bin/winws.exe":                "MZ-winws-" + marker,
		"zapret-discord-youtube-" + marker + "/lists/list-general.txt":       "youtube.com\ndiscord.com\n",
		"zapret-discord-youtube-" + marker + "/lists/list-exclude.txt":       "localhost\n",
		"zapret-discord-youtube-" + marker + "/lists/ipset-all.txt":          "198.51.100.0/24\n",
		"zapret-discord-youtube-" + marker + "/lists/ipset-exclude.txt":      "127.0.0.0/8\n",
		"zapret-discord-youtube-" + marker + "/lists/list-general-user.txt":  "",
		"zapret-discord-youtube-" + marker + "/lists/list-exclude-user.txt":  "",
		"zapret-discord-youtube-" + marker + "/lists/ipset-exclude-user.txt": "",
	}
	for name, body := range sampleV1BatFiles() {
		files["zapret-discord-youtube-"+marker+"/"+name] = body
	}
	return files
}

func TestDownloaderVerifySHA256ZoneIdentifierPreservesUserListsAndRollback(t *testing.T) {
	zipV1, shaV1 := buildTestZapretZip(t, baseFlowsealArchiveFiles("1.10.4"))
	zipV2, shaV2 := buildTestZapretZip(t, baseFlowsealArchiveFiles("1.10.5"))

	var (
		mu          sync.Mutex
		activeVer   = "v1.10.4"
		activeZip   = zipV1
		activeSHA   = shaV1
		serveCorrupt bool
	)

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		corrupt := serveCorrupt
		payload := activeZip
		mu.Unlock()
		if corrupt {
			_, _ = w.Write([]byte("corrupted-zip-payload"))
			return
		}
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")
	zapretDir := filepath.Join(tmp, "zapret")

	mgr, err := NewManager(Config{
		DataDir:               dataDir,
		ZapretDir:             zapretDir,
		HTTPClient:            srv.Client(),
		AllowInsecureTestURLs: true,
		ReleaseResolver: func(context.Context) (ReleaseAsset, error) {
			mu.Lock()
			defer mu.Unlock()
			return ReleaseAsset{
				Version:     activeVer,
				DownloadURL: srv.URL + "/zapret.zip",
				SHA256:      activeSHA,
			}, nil
		},
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer func() { _ = mgr.Close() }()

	// 1. Negative: missing explicit consent MUST be rejected.
	if _, err := mgr.InstallOrUpdate(context.Background(), InstallOptions{ConsentGranted: false}); !errors.Is(err, ErrConsentRequired) {
		t.Fatalf("expected ErrConsentRequired when ConsentGranted=false, got %v", err)
	}

	// 2. Negative: SHA-256 mismatch MUST fail closed without installing.
	mu.Lock()
	serveCorrupt = true
	mu.Unlock()
	if _, err := mgr.InstallOrUpdate(context.Background(), InstallOptions{ConsentGranted: true}); !errors.Is(err, ErrSHA256Mismatch) {
		t.Fatalf("expected ErrSHA256Mismatch on corrupt payload, got %v", err)
	}
	if mgr.Status(context.Background()).GetInstalled() {
		t.Fatal("expected Installed=false after failed SHA-256 check")
	}

	// 3. Install v1.10.4 cleanly.
	mu.Lock()
	serveCorrupt = false
	mu.Unlock()
	st1, err := mgr.InstallOrUpdate(context.Background(), InstallOptions{ConsentGranted: true})
	if err != nil {
		t.Fatalf("Install v1.10.4: %v", err)
	}
	if !st1.GetInstalled() || st1.GetVersion() != "v1.10.4" || st1.GetRollbackAvailable() {
		t.Fatalf("unexpected v1.10.4 status: %+v", st1)
	}

	// Verify idempotent repeat install (same version & SHA256, Force=false) succeeds cleanly.
	st1Again, err := mgr.InstallOrUpdate(context.Background(), InstallOptions{ConsentGranted: true, Force: false})
	if err != nil || st1Again.GetVersion() != "v1.10.4" {
		t.Fatalf("idempotent install failed: st=%+v err=%v", st1Again, err)
	}

	// 4. Write custom user lists AND attach a :Zone.Identifier ADS to verify stripping.
	if _, err := mgr.WriteUserList(context.Background(), []string{"custom-example.org", "192.0.2.0/24"}); err != nil {
		t.Fatalf("WriteUserList: %v", err)
	}
	excludeUserPath := filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealIPSetExcludeUserRelPath))
	if err := os.WriteFile(excludeUserPath, []byte("172.19.0.0/30\n"), 0o644); err != nil {
		t.Fatalf("write ipset-exclude-user.txt: %v", err)
	}

	winwsPath := filepath.Join(zapretDir, filepath.FromSlash(WinwsRelPath))
	adsPath := winwsPath + ":Zone.Identifier"
	if err := os.WriteFile(adsPath, []byte("[ZoneTransfer]\r\nZoneId=3\r\n"), 0o600); err != nil {
		t.Fatalf("write NTFS Zone.Identifier ADS: %v", err)
	}
	if err := StripZoneIdentifierTree(zapretDir); err != nil {
		t.Fatalf("StripZoneIdentifierTree: %v", err)
	}
	if _, err := os.Stat(adsPath); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected Zone.Identifier ADS to be removed, stat err=%v", err)
	}

	// 5. Update to v1.10.5 -> preserves lists/*-user.txt and creates backup for rollback.
	mu.Lock()
	activeVer = "v1.10.5"
	activeZip = zipV2
	activeSHA = shaV2
	mu.Unlock()

	st2, err := mgr.InstallOrUpdate(context.Background(), InstallOptions{ConsentGranted: true})
	if err != nil {
		t.Fatalf("Install v1.10.5: %v", err)
	}
	if st2.GetVersion() != "v1.10.5" || st2.GetPreviousVersion() != "v1.10.4" || !st2.GetRollbackAvailable() {
		t.Fatalf("unexpected v1.10.5 status: %+v", st2)
	}

	ul, err := mgr.ReadUserList(context.Background())
	if err != nil || !slices.Contains(ul.GetLines(), "custom-example.org") || !slices.Contains(ul.GetLines(), "192.0.2.0/24") {
		t.Fatalf("lists/list-general-user.txt was not preserved on update: %+v err=%v", ul, err)
	}
	exclData, err := os.ReadFile(excludeUserPath)
	if err != nil || !strings.Contains(string(exclData), "172.19.0.0/30") {
		t.Fatalf("lists/ipset-exclude-user.txt was not preserved on update: %q err=%v", string(exclData), err)
	}

	// Make a post-update edit to user list and verify Rollback preserves it too!
	if _, err := mgr.WriteUserList(context.Background(), []string{"custom-example.org", "rollback-keep.example"}); err != nil {
		t.Fatalf("WriteUserList post-update: %v", err)
	}

	// 6. Rollback to v1.10.4.
	rb, err := mgr.Rollback(context.Background())
	if err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if rb.GetVersion() != "v1.10.4" || rb.GetRollbackAvailable() || rb.GetPreviousVersion() != "" {
		t.Fatalf("unexpected rollback status: %+v", rb)
	}
	winwsData, err := os.ReadFile(winwsPath)
	if err != nil || string(winwsData) != "MZ-winws-1.10.4" {
		t.Fatalf("expected restored v1.10.4 winws.exe, got %q err=%v", string(winwsData), err)
	}
	ulAfterRB, err := mgr.ReadUserList(context.Background())
	if err != nil || !slices.Contains(ulAfterRB.GetLines(), "rollback-keep.example") {
		t.Fatalf("Rollback failed to preserve lists/list-general-user.txt: %+v err=%v", ulAfterRB, err)
	}

	// 7. Negative: second Rollback without backup fails with ErrNoBackupAvailable.
	if _, err := mgr.Rollback(context.Background()); !errors.Is(err, ErrNoBackupAvailable) {
		t.Fatalf("expected ErrNoBackupAvailable on second rollback, got %v", err)
	}
}

func TestManifestALT13GameFilterRTMPSafeAndIpsetModes(t *testing.T) {
	if emptyCat := NewStrategyCatalog(nil); len(emptyCat.IDs()) != 0 {
		t.Fatalf("expected NewStrategyCatalog(nil) to be empty, got %v", emptyCat.IDs())
	}

	zapDir := t.TempDir()
	writeBatFilesToDir(t, zapDir, sampleV1BatFiles())
	cat := LoadManifestFromDir(zapDir)

	// Verify discovered strategies including general, ALT..ALT13, FAKE TLS AUTO.
	requiredIDs := []string{
		"general",
		"general-alt",
		"general-alt2",
		"general-alt13",
		"general-fake-tls-auto",
	}
	for _, id := range requiredIDs {
		if _, ok := cat.Lookup(id); !ok {
			t.Fatalf("discovered strategy %q missing from catalog", id)
		}
	}

	// RTMP-safe GameFilter MUST include 1024-1934,1936-65535 and exclude port 1935.
	argsRTMP, err := BuildWinwsArgs(cat, zapDir, "general-alt13",
		enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_RTMP_SAFE,
		enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_LIST,
	)
	if err != nil {
		t.Fatalf("BuildWinwsArgs(RTMP_SAFE): %v", err)
	}
	joinedRTMP := strings.Join(argsRTMP, " ")
	if !strings.Contains(joinedRTMP, GameFilterRTMPSafeRange) {
		t.Fatalf("expected RTMP-safe range %q in args: %v", GameFilterRTMPSafeRange, argsRTMP)
	}
	if !strings.Contains(joinedRTMP, "--ipset="+filepath.Join(zapDir, "lists", "ipset-all.txt")) {
		t.Fatalf("expected --ipset=list in LIST mode, got %v", argsRTMP)
	}

	// Full GameFilter MUST include 1024-65535.
	argsFull, err := BuildWinwsArgs(cat, zapDir, "general-alt13",
		enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_FULL,
		enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_ALL,
	)
	if err != nil {
		t.Fatalf("BuildWinwsArgs(FULL): %v", err)
	}
	if !strings.Contains(strings.Join(argsFull, " "), GameFilterFullRange) {
		t.Fatalf("expected Full range %q in args: %v", GameFilterFullRange, argsFull)
	}
	if strings.Contains(strings.Join(argsFull, " "), "--ipset=") {
		t.Fatalf("expected ALL mode not to restrict to ipset-all.txt, got %v", argsFull)
	}

	// OFF GameFilter & OFF ipset mode.
	argsOff, err := BuildWinwsArgs(cat, zapDir, "general",
		enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_OFF,
		enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_OFF,
	)
	if err != nil {
		t.Fatalf("BuildWinwsArgs(OFF): %v", err)
	}
	joinedOff := strings.Join(argsOff, " ")
	if strings.Contains(joinedOff, "1024-") || strings.Contains(joinedOff, "--ipset=") {
		t.Fatalf("unexpected GameFilter or ipset filter in OFF mode: %v", argsOff)
	}

	// Negative: raw CLI flags and path traversal rejected.
	for _, bad := range []string{"", "--dpi-desync=fake", `..\cmd.exe`, "nonexistent-alt99"} {
		if _, err := BuildWinwsArgs(cat, zapDir, bad,
			enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_OFF,
			enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_OFF,
		); !errors.Is(err, ErrInvalidStrategy) {
			t.Fatalf("expected ErrInvalidStrategy for %q, got %v", bad, err)
		}
	}
}

func TestHybridModeWritesOnlyUserExcludeListsWithoutTouchingBaseLists(t *testing.T) {
	tmp := t.TempDir()
	zapretDir := filepath.Join(tmp, "zapret")
	binDir := filepath.Join(zapretDir, "bin")
	listsDir := filepath.Join(zapretDir, "lists")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	if err := os.MkdirAll(listsDir, 0o755); err != nil {
		t.Fatalf("mkdir lists: %v", err)
	}

	baseFiles := map[string]string{
		patcher.FlowsealListGeneralRelPath:  "youtube.com\ndiscord.com\n",
		patcher.FlowsealListExcludeRelPath:  "localhost\ninternal.local\n",
		patcher.FlowsealIPSetAllRelPath:     "198.51.100.0/24\n",
		patcher.FlowsealIPSetExcludeRelPath: "127.0.0.0/8\n",
	}
	for rel, content := range baseFiles {
		p := filepath.Join(zapretDir, filepath.FromSlash(rel))
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatalf("write base list %s: %v", rel, err)
		}
	}
	userGeneralPath := filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealListGeneralUserRelPath))
	const userGeneralContent = "my-custom-site.example\n"
	if err := os.WriteFile(userGeneralPath, []byte(userGeneralContent), 0o644); err != nil {
		t.Fatalf("write user list: %v", err)
	}

	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	// Place dummy bin/winws.exe so disk reconciliation marks installed=true,
	// while ExecutablePath points to test binary with GO_WANT_WINWS_HELPER=1.
	if err := os.WriteFile(filepath.Join(binDir, "winws.exe"), []byte("MZ-dummy"), 0o755); err != nil {
		t.Fatalf("write dummy winws.exe: %v", err)
	}
	writeBatFilesToDir(t, zapretDir, sampleV1BatFiles())

	const rawProviderCfg = `{
		"outbounds": [
			{
				"tag": "proxy-de",
				"protocol": "vless",
				"settings": {
					"vnext": [{"address": "203.0.113.55", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000009"}]}]
				},
				"streamSettings": {
					"security": "reality",
					"realitySettings": {"serverName": "cdn.example.invalid"}
				}
			},
			{
				"tag": "proxy-fi",
				"protocol": "vless",
				"settings": {
					"vnext": [{"address": "fi-edge.example.invalid", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000010"}]}]
				},
				"streamSettings": {
					"security": "tls",
					"tlsSettings": {"serverName": "tls.fi.example.invalid"}
				}
			}
		]
	}`

	p := patcher.New(libxray.NewFakeAdapter())
	patchRes, err := p.Patch([]byte(rawProviderCfg), patcher.PatchOptions{
		Mode:      enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
		ZapretDir: zapretDir,
	})
	if err != nil {
		t.Fatalf("patcher.Patch(HYBRID): %v", err)
	}

	job, err := runner.NewJobObject()
	if err != nil {
		t.Fatalf("NewJobObject: %v", err)
	}
	defer func() { _ = job.Close() }()

	t.Setenv("GO_WANT_WINWS_HELPER", "1")
	mgr, err := NewManager(Config{
		DataDir:        filepath.Join(tmp, "data"),
		ZapretDir:      zapretDir,
		ExecutablePath: exe,
		Job:            job,
		ArgsBuilder: func(dir, strat string, gf enginev1.ZapretGameFilterMode, im enginev1.ZapretIpsetMode) ([]string, error) {
			if _, err := BuildWinwsArgs(nil, dir, strat, gf, im); err != nil {
				return nil, err
			}
			return []string{"-test.run=^TestHelperWinwsProcess$"}, nil
		},
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer func() { _ = mgr.Close() }()

	if err := mgr.StartForMode(context.Background(), enginev1.ConnectionMode_CONNECTION_MODE_HYBRID, patchRes); err != nil {
		t.Fatalf("StartForMode(HYBRID): %v", err)
	}
	if !mgr.IsRunning() {
		t.Fatal("expected winws child process to be running in Hybrid mode")
	}

	// Verify lists/ipset-exclude-user.txt has TUN gateway subnet + node IP.
	ipExclBytes, err := os.ReadFile(filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealIPSetExcludeUserRelPath)))
	if err != nil {
		t.Fatalf("read ipset-exclude-user.txt: %v", err)
	}
	ipExclStr := string(ipExclBytes)
	for _, want := range []string{"172.19.0.0/30", "203.0.113.55"} {
		if !strings.Contains(ipExclStr, want) {
			t.Fatalf("ipset-exclude-user.txt missing %q: %s", want, ipExclStr)
		}
	}

	// Verify lists/list-exclude-user.txt has node hostnames & SNIs.
	domExclBytes, err := os.ReadFile(filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealListExcludeUserRelPath)))
	if err != nil {
		t.Fatalf("read list-exclude-user.txt: %v", err)
	}
	domExclStr := string(domExclBytes)
	for _, want := range []string{"cdn.example.invalid", "fi-edge.example.invalid", "tls.fi.example.invalid"} {
		if !strings.Contains(domExclStr, want) {
			t.Fatalf("list-exclude-user.txt missing %q: %s", want, domExclStr)
		}
	}

	// Verify base Flowseal lists and user general list were NOT modified.
	for rel, orig := range baseFiles {
		got, rErr := os.ReadFile(filepath.Join(zapretDir, filepath.FromSlash(rel)))
		if rErr != nil || string(got) != orig {
			t.Fatalf("base Flowseal list %s was modified! got=%q want=%q err=%v", rel, string(got), orig, rErr)
		}
	}
	gotUserGen, err := os.ReadFile(userGeneralPath)
	if err != nil || string(gotUserGen) != userGeneralContent {
		t.Fatalf("list-general-user.txt unexpectedly modified: got=%q want=%q err=%v", string(gotUserGen), userGeneralContent, err)
	}

	// Verify closing the shared Windows Job Object terminates the winws.exe child process!
	pid := mgr.LastPID()
	if pid <= 0 {
		t.Fatal("expected valid winws child PID")
	}
	if err := job.Close(); err != nil {
		t.Fatalf("job.Close: %v", err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for mgr.IsRunning() && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if mgr.IsRunning() {
		t.Fatalf("winws child PID %d stayed alive after JobObject.Close()", pid)
	}
}

func TestAutoProbeStreamsStepProgressAndSupportsCancellation(t *testing.T) {
	bus := rpc.NewEventBus(128, time.Now)
	sub, _, _ := bus.Subscribe(0, 128)
	defer bus.Unsubscribe(sub)

	tmp := t.TempDir()
	zapretDir := filepath.Join(tmp, "zapret")
	writeBatFilesToDir(t, zapretDir, sampleV1BatFiles())
	mgr, err := NewManager(Config{
		DataDir:   filepath.Join(tmp, "data"),
		ZapretDir: zapretDir,
		Bus:       bus,
		StrategyProber: func(_ context.Context, strategyID string, _ []string) (StrategyProbeResult, error) {
			if strategyID == "general-alt13" {
				return StrategyProbeResult{Passed: true, LatencyMs: 12, Detail: "best latency"}, nil
			}
			return StrategyProbeResult{Passed: false, LatencyMs: 50, Detail: "blocked"}, nil
		},
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer func() { _ = mgr.Close() }()

	resp, err := mgr.StartAutoProbe(context.Background())
	if err != nil {
		t.Fatalf("StartAutoProbe: %v", err)
	}
	if resp.GetOperationId() == "" || resp.GetTotalSteps() == 0 {
		t.Fatalf("unexpected StartAutoProbe response: %+v", resp)
	}

	var (
		finished bool
		passedID string
	)
	deadline := time.After(5 * time.Second)
	for !finished {
		ev, ok := sub.TryNext()
		if ok {
			sp := ev.GetStepProgress()
			if sp != nil && sp.GetOperationId() == resp.GetOperationId() {
				if sp.GetTaskKind() != enginev1.StepTaskKind_STEP_TASK_KIND_ZAPRET_AUTO_PROBE {
					t.Fatalf("expected STEP_TASK_KIND_ZAPRET_AUTO_PROBE, got %v", sp.GetTaskKind())
				}
				if sp.GetStatus() == enginev1.StepStatus_STEP_STATUS_PASSED {
					passedID = sp.GetStepId()
				}
				if sp.GetFinished() {
					finished = true
				}
			}
			continue
		}
		select {
		case <-sub.Notify():
		case <-deadline:
			t.Fatal("timed out waiting for auto-probe StepProgressEvents")
		}
	}

	if passedID != "general-alt13" {
		t.Fatalf("expected general-alt13 to pass, got %q", passedID)
	}
	if got := mgr.Status(context.Background()).GetActiveStrategyId(); got != "general-alt13" {
		t.Fatalf("expected active_strategy_id to switch to winning general-alt13, got %q", got)
	}

	// Cancellation test: block on 2nd strategy and cancel via CancelAutoProbe.
	subCancel, _, _ := bus.Subscribe(0, 128)
	defer bus.Unsubscribe(subCancel)

	step2Entered := make(chan struct{})
	var step2Once sync.Once
	cancelZapretDir := filepath.Join(tmp, "zapret-cancel")
	writeBatFilesToDir(t, cancelZapretDir, sampleV1BatFiles())
	cancelMgr, err := NewManager(Config{
		DataDir:   filepath.Join(tmp, "data-cancel"),
		ZapretDir: cancelZapretDir,
		Bus:       bus,
		StrategyProber: func(ctx context.Context, strategyID string, _ []string) (StrategyProbeResult, error) {
			if strategyID == "general" {
				return StrategyProbeResult{Passed: false, LatencyMs: 10}, nil
			}
			step2Once.Do(func() { close(step2Entered) })
			<-ctx.Done()
			return StrategyProbeResult{Passed: false}, ctx.Err()
		},
	})
	if err != nil {
		t.Fatalf("NewManager(cancel): %v", err)
	}
	defer func() { _ = cancelMgr.Close() }()

	cStart, err := cancelMgr.StartAutoProbe(context.Background())
	if err != nil {
		t.Fatalf("StartAutoProbe(cancel): %v", err)
	}
	<-step2Entered

	cRes, err := cancelMgr.CancelAutoProbe(context.Background(), cStart.GetOperationId())
	if err != nil || !cRes.GetCancelled() {
		t.Fatalf("expected CancelAutoProbe=true, got %+v err=%v", cRes, err)
	}
	// Negative: unknown opID returns Cancelled=false.
	cUnknown, err := cancelMgr.CancelAutoProbe(context.Background(), "zapret-probe-nonexistent")
	if err != nil || cUnknown.GetCancelled() {
		t.Fatalf("expected Cancelled=false for unknown op, got %+v err=%v", cUnknown, err)
	}

	var sawCancelled bool
	deadline2 := time.After(5 * time.Second)
	for !sawCancelled {
		ev, ok := subCancel.TryNext()
		if ok {
			sp := ev.GetStepProgress()
			if sp != nil && sp.GetOperationId() == cStart.GetOperationId() && sp.GetCancelled() && sp.GetFinished() {
				sawCancelled = true
			}
			continue
		}
		select {
		case <-subCancel.Notify():
		case <-deadline2:
			t.Fatal("timed out waiting for cancelled StepProgressEvent")
		}
	}
}

func TestUserListIdempotencyAndNegativeValidation(t *testing.T) {
	zapDir := filepath.Join(t.TempDir(), "zapret")

	lines := []string{
		"# My custom domains",
		"youtube.com",
		"192.168.10.0/24",
		"2001:db8::/32",
	}
	// Write twice to verify idempotency and preservation.
	for i := 0; i < 2; i++ {
		n, err := WriteUserList(zapDir, lines)
		if err != nil {
			t.Fatalf("iter %d WriteUserList: %v", i, err)
		}
		if n != 4 {
			t.Fatalf("iter %d expected 4 lines, got %d", i, n)
		}
	}
	readLines, rawText, err := ReadUserList(zapDir)
	if err != nil {
		t.Fatalf("ReadUserList: %v", err)
	}
	if len(readLines) != 4 || !strings.Contains(rawText, "youtube.com") {
		t.Fatalf("unexpected ReadUserList output: lines=%v raw=%q", readLines, rawText)
	}

	// Negative inputs.
	badInputs := []string{
		"--dpi-desync=fake",
		`..\..\Windows\System32\cmd.exe`,
		"bad/path",
		"example.com;rm -rf /",
		"bad\nline",
	}
	for _, bad := range badInputs {
		if _, err := WriteUserList(zapDir, []string{bad}); !errors.Is(err, ErrInvalidUserListLine) {
			t.Fatalf("expected ErrInvalidUserListLine for %q, got %v", bad, err)
		}
	}
}

func TestSetConfigPreservesModesAndRejectsInvalidStrategy(t *testing.T) {
	tmp := t.TempDir()
	zapretDir := filepath.Join(tmp, "zapret")
	writeBatFilesToDir(t, zapretDir, sampleV1BatFiles())
	mgr, err := NewManager(Config{
		DataDir:   filepath.Join(tmp, "data"),
		ZapretDir: zapretDir,
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer func() { _ = mgr.Close() }()

	st, err := mgr.SetConfig(context.Background(), &enginev1.SetZapretConfigRequest{
		StrategyId:     "general-alt13",
		GameFilterMode: enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_RTMP_SAFE,
		IpsetMode:      enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_ALL,
	})
	if err != nil {
		t.Fatalf("SetConfig(general-alt13): %v", err)
	}
	if st.GetActiveStrategyId() != "general-alt13" ||
		st.GetGameFilterMode() != enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_RTMP_SAFE ||
		st.GetIpsetMode() != enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_ALL {
		t.Fatalf("unexpected SetConfig status: %+v", st)
	}

	// Negative: invalid/traversal strategy ID rejected.
	if _, err := mgr.SetConfig(context.Background(), &enginev1.SetZapretConfigRequest{
		StrategyId: "../evil",
	}); !errors.Is(err, ErrInvalidStrategy) {
		t.Fatalf("expected ErrInvalidStrategy, got %v", err)
	}
	if _, err := mgr.SetConfig(context.Background(), nil); err == nil {
		t.Fatal("expected error for nil SetZapretConfigRequest")
	}
	if fmt.Sprintf("%T", mgr) == "" {
		t.Fatal("unreachable")
	}
}
