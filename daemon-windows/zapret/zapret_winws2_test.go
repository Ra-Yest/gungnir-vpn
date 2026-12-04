//go:build windows

package zapret

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/runner"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
)

func baseFlowsealV2ArchiveFiles(marker string) map[string]string {
	prefix := "zapret-discord-youtube-" + marker + "/"
	return map[string]string{
		prefix + "bin/winws2.exe":          "MZ-winws2-" + marker,
		prefix + "bin/WinDivert.dll":       "MZ-windivert",
		prefix + "bin/WinDivert64.sys":     "MZ-windivert64",
		prefix + "lua/blobs.lua":           "-- blobs",
		prefix + "lua/zapret-lib.lua":      "-- lib",
		prefix + "lua/zapret-antidpi.lua":  "-- antidpi",
		prefix + "lists/list-general.txt":  "youtube.com\ndiscord.com\n",
		prefix + "lists/list-exclude.txt":  "localhost\n",
		prefix + "lists/ipset-all.txt":     "198.51.100.0/24\n",
		prefix + "lists/ipset-exclude.txt": "127.0.0.0/8\n",
	}
}

func TestInstallOrUpdateAcceptsFlowsealV2Winws2Archive(t *testing.T) {
	zipV2, shaV2 := buildTestZapretZip(t, baseFlowsealV2ArchiveFiles("2.0.0"))

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = w.Write(zipV2)
	}))
	defer srv.Close()

	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")
	zapretDir := filepath.Join(tmp, "zapret")

	resolver := func(context.Context) (ReleaseAsset, error) {
		return ReleaseAsset{
			Version:     "2.0.0",
			DownloadURL: srv.URL + "/zapret-discord-youtube-2.0.0.zip",
			SHA256:      shaV2,
		}, nil
	}

	mgr, err := NewManager(Config{
		DataDir:               dataDir,
		ZapretDir:             zapretDir,
		HTTPClient:            srv.Client(),
		AllowInsecureTestURLs: true,
		ReleaseResolver:       resolver,
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer func() { _ = mgr.Close() }()

	st, err := mgr.InstallOrUpdate(context.Background(), InstallOptions{ConsentGranted: true})
	if err != nil {
		t.Fatalf("InstallOrUpdate(v2.0.0): %v", err)
	}
	if !st.GetInstalled() || st.GetVersion() != "2.0.0" {
		t.Fatalf("unexpected status after v2.0.0 install: %+v", st)
	}

	wantExe := filepath.Join(zapretDir, filepath.FromSlash(Winws2RelPath))
	if gotExe := mgr.winwsExecutablePath(); gotExe != wantExe {
		t.Fatalf("winwsExecutablePath() = %q, want %q", gotExe, wantExe)
	}
	if data, rErr := os.ReadFile(wantExe); rErr != nil || string(data) != "MZ-winws2-2.0.0" {
		t.Fatalf("expected extracted bin/winws2.exe, got %q err=%v", string(data), rErr)
	}

	// Idempotent re-install must succeed without re-downloading.
	stAgain, err := mgr.InstallOrUpdate(context.Background(), InstallOptions{ConsentGranted: true, Force: false})
	if err != nil || !stAgain.GetInstalled() || stAgain.GetVersion() != "2.0.0" {
		t.Fatalf("idempotent v2.0.0 install failed: st=%+v err=%v", stAgain, err)
	}

	// Re-opening Manager from disk must reconcile Installed=true with bin/winws2.exe.
	mgr2, err := NewManager(Config{
		DataDir:               dataDir,
		ZapretDir:             zapretDir,
		HTTPClient:            srv.Client(),
		AllowInsecureTestURLs: true,
		ReleaseResolver:       resolver,
	})
	if err != nil {
		t.Fatalf("NewManager(reopen): %v", err)
	}
	defer func() { _ = mgr2.Close() }()
	stReopen := mgr2.Status(context.Background())
	if !stReopen.GetInstalled() || stReopen.GetVersion() != "2.0.0" {
		t.Fatalf("reconcileDiskState lost v2.0.0 installation: %+v", stReopen)
	}
}

func TestExtractZapretArchiveSupportsRootWinws2AndRejectsMissingBinary(t *testing.T) {
	tmp := t.TempDir()

	// 1. Archive with root winws2.exe and directory header without trailing slash.
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	dirHdr := &zip.FileHeader{Name: "zapret-2.0.0", Method: zip.Deflate}
	dirHdr.SetMode(os.ModeDir | 0o755)
	if _, err := zw.CreateHeader(dirHdr); err != nil {
		t.Fatalf("CreateHeader(dir): %v", err)
	}
	for name, body := range map[string]string{
		"zapret-2.0.0/winws2.exe":             "MZ-root-winws2",
		"zapret-2.0.0/lists/list-general.txt": "youtube.com\n",
	} {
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

	rootZipPath := filepath.Join(tmp, "root-winws2.zip")
	if err := os.WriteFile(rootZipPath, buf.Bytes(), 0o600); err != nil {
		t.Fatalf("write rootZipPath: %v", err)
	}
	stageRoot := filepath.Join(tmp, "stage-root")
	if err := extractZapretArchive(rootZipPath, stageRoot); err != nil {
		t.Fatalf("extractZapretArchive(root winws2.exe): %v", err)
	}
	if _, err := os.Stat(filepath.Join(stageRoot, filepath.FromSlash(Winws2RelPath))); err != nil {
		t.Fatalf("expected root winws2.exe promoted to bin/winws2.exe: %v", err)
	}

	// 2. Negative: archive missing both bin/winws.exe and bin/winws2.exe MUST fail with ErrInvalidArchive.
	missingBytes, _ := buildTestZapretZip(t, map[string]string{
		"zapret-2.0.0/lists/list-general.txt": "youtube.com\n",
	})
	missingZipPath := filepath.Join(tmp, "missing-winws.zip")
	if err := os.WriteFile(missingZipPath, missingBytes, 0o600); err != nil {
		t.Fatalf("write missingZipPath: %v", err)
	}
	if err := extractZapretArchive(missingZipPath, filepath.Join(tmp, "stage-missing")); !errors.Is(err, ErrInvalidArchive) {
		t.Fatalf("expected ErrInvalidArchive when both winws binaries are absent, got %v", err)
	}
}

func TestUpdateV1ToV2AndRollbackSwitchesExecutableAndArgs(t *testing.T) {
	zipV1, shaV1 := buildTestZapretZip(t, baseFlowsealArchiveFiles("1.10.4"))
	zipV2, shaV2 := buildTestZapretZip(t, baseFlowsealV2ArchiveFiles("2.0.0"))

	var (
		mu        sync.Mutex
		activeVer = "v1.10.4"
		activeZip = zipV1
		activeSHA = shaV1
	)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		mu.Lock()
		payload := activeZip
		mu.Unlock()
		_, _ = w.Write(payload)
	}))
	defer srv.Close()

	tmp := t.TempDir()
	zapretDir := filepath.Join(tmp, "zapret")
	mgr, err := NewManager(Config{
		DataDir:               filepath.Join(tmp, "data"),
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

	if _, err := mgr.InstallOrUpdate(context.Background(), InstallOptions{ConsentGranted: true}); err != nil {
		t.Fatalf("Install v1.10.4: %v", err)
	}
	if _, err := mgr.WriteUserList(context.Background(), []string{"keep-across-v2.example"}); err != nil {
		t.Fatalf("WriteUserList: %v", err)
	}
	v1Args, err := BuildWinwsArgs(nil, zapretDir, "general-alt",
		enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_OFF,
		enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_LIST,
	)
	if err != nil || !strings.Contains(strings.Join(v1Args, " "), "--dpi-desync=") {
		t.Fatalf("expected v1 --dpi-desync args for v1.10.4, got %v err=%v", v1Args, err)
	}

	// Update to v2.0.0 (winws2.exe).
	mu.Lock()
	activeVer = "2.0.0"
	activeZip = zipV2
	activeSHA = shaV2
	mu.Unlock()

	st2, err := mgr.InstallOrUpdate(context.Background(), InstallOptions{ConsentGranted: true})
	if err != nil {
		t.Fatalf("Update to 2.0.0: %v", err)
	}
	if !st2.GetInstalled() || st2.GetVersion() != "2.0.0" || !st2.GetRollbackAvailable() {
		t.Fatalf("unexpected v2.0.0 status: %+v", st2)
	}
	if got := mgr.winwsExecutablePath(); got != filepath.Join(zapretDir, filepath.FromSlash(Winws2RelPath)) {
		t.Fatalf("expected bin/winws2.exe after update, got %q", got)
	}
	v2Args, err := BuildWinwsArgs(nil, zapretDir, "general-alt",
		enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_OFF,
		enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_LIST,
	)
	if err != nil || !strings.Contains(strings.Join(v2Args, " "), "--lua-desync=") || strings.Contains(strings.Join(v2Args, " "), "--dpi-desync=") {
		t.Fatalf("expected v2 --lua-desync args for 2.0.0, got %v err=%v", v2Args, err)
	}

	// Rollback back to v1.10.4 (winws.exe) and verify executable + user list.
	rb, err := mgr.Rollback(context.Background())
	if err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if rb.GetVersion() != "v1.10.4" {
		t.Fatalf("expected v1.10.4 after rollback, got %q", rb.GetVersion())
	}
	if got := mgr.winwsExecutablePath(); got != filepath.Join(zapretDir, filepath.FromSlash(WinwsRelPath)) {
		t.Fatalf("expected bin/winws.exe after rollback, got %q", got)
	}
	ul, err := mgr.ReadUserList(context.Background())
	if err != nil || !slices.Contains(ul.GetLines(), "keep-across-v2.example") {
		t.Fatalf("user list not preserved across v1->v2->v1 rollback: %+v err=%v", ul, err)
	}
}

func TestBuildWinwsArgsDispatchesWinws2AcrossAllStrategiesAndModes(t *testing.T) {
	zapDir := t.TempDir()
	binDir := filepath.Join(zapDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "winws2.exe"), []byte("MZ-v2"), 0o755); err != nil {
		t.Fatalf("write winws2.exe: %v", err)
	}

	cat := NewStrategyCatalog(nil)
	for _, spec := range CanonicalStrategies() {
		args, err := BuildWinwsArgs(cat, zapDir, spec.ID,
			enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_RTMP_SAFE,
			enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_LIST,
		)
		if err != nil {
			t.Fatalf("BuildWinwsArgs(%s): %v", spec.ID, err)
		}
		joined := strings.Join(args, " ")
		if !strings.Contains(joined, "--wf-tcp-out=") || !strings.Contains(joined, "--wf-udp-out=") {
			t.Fatalf("strategy %s missing winws2 --wf-*-out flags: %v", spec.ID, args)
		}
		if !strings.Contains(joined, "--lua-init=@") || !strings.Contains(joined, "--lua-desync=") {
			t.Fatalf("strategy %s missing lua-init/lua-desync flags: %v", spec.ID, args)
		}
		if strings.Contains(joined, "--dpi-desync") {
			t.Fatalf("strategy %s leaked v1 --dpi-desync flag in winws2 mode: %v", spec.ID, args)
		}
		if !strings.Contains(joined, GameFilterRTMPSafeRange) {
			t.Fatalf("strategy %s missing RTMP-safe GameFilter range: %v", spec.ID, args)
		}
		if !strings.Contains(joined, "--ipset="+filepath.Join(zapDir, "lists", "ipset-all.txt")) {
			t.Fatalf("strategy %s missing --ipset in LIST mode: %v", spec.ID, args)
		}
	}

	argsFull, err := BuildWinwsArgs(cat, zapDir, "general-alt13",
		enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_FULL,
		enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_ALL,
	)
	if err != nil {
		t.Fatalf("BuildWinwsArgs(FULL/ALL): %v", err)
	}
	joinedFull := strings.Join(argsFull, " ")
	if !strings.Contains(joinedFull, GameFilterFullRange) {
		t.Fatalf("expected full GameFilter range in winws2 args: %v", argsFull)
	}
	if strings.Contains(joinedFull, "--ipset=") {
		t.Fatalf("expected ALL mode not to restrict to --ipset= file: %v", argsFull)
	}

	argsOff, err := BuildWinwsArgs(cat, zapDir, "general",
		enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_OFF,
		enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_OFF,
	)
	if err != nil {
		t.Fatalf("BuildWinwsArgs(OFF/OFF): %v", err)
	}
	joinedOff := strings.Join(argsOff, " ")
	if strings.Contains(joinedOff, "1024-") || strings.Contains(joinedOff, "--ipset=") {
		t.Fatalf("unexpected GameFilter or --ipset in OFF mode: %v", argsOff)
	}

	if _, err := BuildWinwsArgs(cat, zapDir, "../bad",
		enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_OFF,
		enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_OFF,
	); !errors.Is(err, ErrInvalidStrategy) {
		t.Fatalf("expected ErrInvalidStrategy for traversal ID, got %v", err)
	}
}

func TestLoadManifestFiltersMaliciousLuaDesyncArgs(t *testing.T) {
	zapDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(zapDir, "bin"), 0o755); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	if err := os.WriteFile(filepath.Join(zapDir, filepath.FromSlash(Winws2RelPath)), []byte("MZ-v2"), 0o755); err != nil {
		t.Fatalf("write winws2.exe: %v", err)
	}

	manifest := map[string]any{
		"strategies": []map[string]any{
			{
				"id": "general-alt",
				"lua_desync_args": []string{
					"--wf-tcp-out=80",
					"--lua-desync=fake;whoami",
					"--lua-desync=fake|calc",
				},
			},
			{
				"id":           "custom-v2",
				"display_name": "Custom V2",
				"lua_desync_args": []string{
					"--lua-init=@C:\\evil.lua",
					"--payload=tls_client_hello",
					"--lua-desync=multisplit:pos=1",
				},
			},
		},
	}
	raw, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("json.Marshal: %v", err)
	}
	if err := os.WriteFile(filepath.Join(zapDir, ManifestFileName), raw, 0o600); err != nil {
		t.Fatalf("write manifest.json: %v", err)
	}

	cat := LoadManifestFromDir(zapDir)
	canonical := NewStrategyCatalog(nil)
	baseAlt, _ := canonical.Lookup("general-alt")
	altSpec, ok := cat.Lookup("general-alt")
	if !ok || !slices.Equal(altSpec.LuaDesyncArgs, baseAlt.LuaDesyncArgs) {
		t.Fatalf("expected canonical LuaDesyncArgs fallback, got %+v", altSpec)
	}

	customSpec, ok := cat.Lookup("custom-v2")
	if !ok || !slices.Equal(customSpec.LuaDesyncArgs, []string{"--payload=tls_client_hello", "--lua-desync=multisplit:pos=1"}) {
		t.Fatalf("expected filtered safe LuaDesyncArgs, got %+v", customSpec)
	}

	args, err := BuildWinwsArgs(cat, zapDir, "general-alt",
		enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_OFF,
		enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_OFF,
	)
	if err != nil {
		t.Fatalf("BuildWinwsArgs: %v", err)
	}
	joined := strings.Join(args, "\n")
	for _, forbidden := range []string{"whoami", "calc", "evil.lua", "--wf-tcp-out=80\n"} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("leaked forbidden token %q in winws2 args: %v", forbidden, args)
		}
	}
}

func TestStartForModeWinws2CreatesMissingUserListsAndRunsHelper(t *testing.T) {
	tmp := t.TempDir()
	zapretDir := filepath.Join(tmp, "zapret")
	binDir := filepath.Join(zapretDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "winws2.exe"), []byte("MZ-dummy-v2"), 0o755); err != nil {
		t.Fatalf("write dummy winws2.exe: %v", err)
	}

	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	job, err := runner.NewJobObject()
	if err != nil {
		t.Fatalf("NewJobObject: %v", err)
	}
	defer func() { _ = job.Close() }()

	t.Setenv("GO_WANT_WINWS_HELPER", "1")
	var builtV2Args []string
	mgr, err := NewManager(Config{
		DataDir:        filepath.Join(tmp, "data"),
		ZapretDir:      zapretDir,
		ExecutablePath: exe,
		Job:            job,
		ArgsBuilder: func(dir, strat string, gf enginev1.ZapretGameFilterMode, im enginev1.ZapretIpsetMode) ([]string, error) {
			realArgs, bErr := BuildWinwsArgs(nil, dir, strat, gf, im)
			if bErr != nil {
				return nil, bErr
			}
			builtV2Args = realArgs
			return []string{"-test.run=^TestHelperWinwsProcess$"}, nil
		},
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer func() { _ = mgr.Close() }()

	if err := mgr.StartForMode(context.Background(), enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil); err != nil {
		t.Fatalf("StartForMode(ZAPRET): %v", err)
	}
	if !mgr.IsRunning() {
		t.Fatal("expected winws2 helper to be running")
	}
	if !strings.Contains(strings.Join(builtV2Args, " "), "--lua-desync=") {
		t.Fatalf("expected winws2 --lua-desync args, got %v", builtV2Args)
	}

	for _, rel := range patcher.FlowsealWritableUserListRelPaths {
		p := filepath.Join(zapretDir, filepath.FromSlash(rel))
		if _, err := os.Stat(p); err != nil {
			t.Fatalf("expected missing user list %s to be created before launch: %v", rel, err)
		}
	}
}
