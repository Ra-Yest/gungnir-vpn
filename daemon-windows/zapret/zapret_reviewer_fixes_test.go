//go:build windows

package zapret

import (
	"context"
	"encoding/json"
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
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
)

func TestLoadManifestFiltersMaliciousDesyncArgsOnCanonicalID(t *testing.T) {
	zapDir := t.TempDir()
	manifest := map[string]any{
		"strategies": []map[string]any{
			{
				"id": "general-alt",
				"desync_args": []string{
					"--wf-tcp=443",
					`--hostlist=C:\Windows\System32\evil.txt`,
					"--dpi-desync=fake;whoami",
					"--dpi-desync=fake --wf-tcp=80",
				},
			},
			{
				"id": "general",
				"desync_args": []string{
					"--wf-tcp=443",
					"--dpi-desync=fake|calc",
					"--dpi-desync=multisplit",
				},
			},
			{
				"id":           "custom-safe",
				"display_name": "Custom",
				"desync_args": []string{
					"--hostlist=/tmp/evil",
					"--dpi-desync=fake",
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

	// When all desync_args in manifest.json are malicious/filtered and no .bat exists,
	// there MUST be no fallback to any static catalog.
	altSpec, ok := cat.Lookup("general-alt")
	if !ok {
		t.Fatal("general-alt missing from loaded manifest")
	}
	if len(altSpec.DesyncArgs) != 0 {
		t.Fatalf("expected empty DesyncArgs without static fallback, got %v", altSpec.DesyncArgs)
	}

	// Mixed malicious + valid args MUST strip all malicious flags.
	genSpec, ok := cat.Lookup("general")
	if !ok {
		t.Fatal("general missing from loaded manifest")
	}
	if !slices.Equal(genSpec.DesyncArgs, []string{"--dpi-desync=multisplit"}) {
		t.Fatalf("expected only filtered safe arg [--dpi-desync=multisplit], got %v", genSpec.DesyncArgs)
	}

	// Non-canonical ID MUST also strip malicious flags.
	customSpec, ok := cat.Lookup("custom-safe")
	if !ok {
		t.Fatal("custom-safe missing from loaded manifest")
	}
	if !slices.Equal(customSpec.DesyncArgs, []string{"--dpi-desync=fake"}) {
		t.Fatalf("expected [--dpi-desync=fake] for custom-safe, got %v", customSpec.DesyncArgs)
	}

	// Verify BuildWinwsArgs never emits any injected malicious flags.
	args, err := BuildWinwsArgs(cat, zapDir, "general",
		enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_OFF,
		enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_OFF,
	)
	if err != nil {
		t.Fatalf("BuildWinwsArgs: %v", err)
	}
	joined := strings.Join(args, "\n")
	for _, forbidden := range []string{"evil.txt", "whoami", "calc", "--dpi-desync=fake --wf-tcp=80"} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("BuildWinwsArgs leaked forbidden token %q in args: %v", forbidden, args)
		}
	}
	if slices.Contains(args, "--wf-tcp=443") || slices.Contains(args, "--wf-tcp=80") {
		t.Fatalf("BuildWinwsArgs leaked injected --wf-tcp flag in args: %v", args)
	}
}

func TestStartForModeHybridRestartsRunningWinwsOnServerSwitch(t *testing.T) {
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
	if err := os.WriteFile(filepath.Join(binDir, "winws.exe"), []byte("MZ-dummy"), 0o755); err != nil {
		t.Fatalf("write dummy winws.exe: %v", err)
	}
	writeBatFilesToDir(t, zapretDir, sampleV1BatFiles())

	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}

	makePatch := func(ip, sni string) *patcher.PatchResult {
		rawCfg := `{
			"outbounds": [
				{
					"tag": "proxy-node",
					"protocol": "vless",
					"settings": {
						"vnext": [{"address": "` + ip + `", "port": 443, "users": [{"id": "00000000-0000-4000-8000-000000000009"}]}]
					},
					"streamSettings": {
						"security": "reality",
						"realitySettings": {"serverName": "` + sni + `"}
					}
				}
			]
		}`
		p := patcher.New(libxray.NewFakeAdapter())
		res, pErr := p.Patch([]byte(rawCfg), patcher.PatchOptions{
			Mode:      enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
			ZapretDir: zapretDir,
		})
		if pErr != nil {
			t.Fatalf("patcher.Patch(%s): %v", ip, pErr)
		}
		return res
	}

	patchA := makePatch("203.0.113.55", "node-a.example.invalid")
	patchB := makePatch("198.51.100.77", "node-b.example.invalid")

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
			if _, bErr := BuildWinwsArgs(nil, dir, strat, gf, im); bErr != nil {
				return nil, bErr
			}
			return []string{"-test.run=^TestHelperWinwsProcess$"}, nil
		},
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer func() { _ = mgr.Close() }()

	// Initial Hybrid start with node A.
	if err := mgr.StartForMode(context.Background(), enginev1.ConnectionMode_CONNECTION_MODE_HYBRID, patchA); err != nil {
		t.Fatalf("StartForMode(node A): %v", err)
	}
	if !mgr.IsRunning() {
		t.Fatal("expected winws to be running after first StartForMode")
	}
	pidA := mgr.LastPID()
	if pidA <= 0 {
		t.Fatalf("expected valid PID after first start, got %d", pidA)
	}

	// Switch to node B while winws is still running: MUST rewrite exclusions AND restart winws!
	if err := mgr.StartForMode(context.Background(), enginev1.ConnectionMode_CONNECTION_MODE_HYBRID, patchB); err != nil {
		t.Fatalf("StartForMode(node B): %v", err)
	}
	if !mgr.IsRunning() {
		t.Fatal("expected winws to remain running after Hybrid switch")
	}
	pidB := mgr.LastPID()
	if pidB <= 0 || pidB == pidA {
		t.Fatalf("expected winws to restart with a new PID on Hybrid switch (pidA=%d, pidB=%d)", pidA, pidB)
	}

	ipExclBytes, err := os.ReadFile(filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealIPSetExcludeUserRelPath)))
	if err != nil {
		t.Fatalf("read ipset-exclude-user.txt: %v", err)
	}
	if !strings.Contains(string(ipExclBytes), "198.51.100.77") || strings.Contains(string(ipExclBytes), "203.0.113.55") {
		t.Fatalf("ipset-exclude-user.txt not updated to node B: %s", string(ipExclBytes))
	}

	domExclBytes, err := os.ReadFile(filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealListExcludeUserRelPath)))
	if err != nil {
		t.Fatalf("read list-exclude-user.txt: %v", err)
	}
	if !strings.Contains(string(domExclBytes), "node-b.example.invalid") || strings.Contains(string(domExclBytes), "node-a.example.invalid") {
		t.Fatalf("list-exclude-user.txt not updated to node B: %s", string(domExclBytes))
	}
}

func TestConcurrentInstallOrUpdateAndRollbackSerializedAndClearsSHA256(t *testing.T) {
	for _, tc := range []struct {
		name  string
		lines []string
	}{
		{"append", []string{"keep-concurrent.example", "more.example"}},
		{"replace", []string{"replacement.example"}},
	} {
		t.Run(tc.name, func(t *testing.T) { checkConcurrentUpdateAndRollback(t, tc.lines) })
	}
}

func checkConcurrentUpdateAndRollback(t *testing.T, lines []string) {
	zipV1, shaV1 := buildTestZapretZip(t, baseFlowsealArchiveFiles("1.10.4"))
	zipV2, shaV2 := buildTestZapretZip(t, baseFlowsealArchiveFiles("1.10.5"))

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

	if _, err := mgr.InstallOrUpdate(context.Background(), InstallOptions{ConsentGranted: true}); err != nil {
		t.Fatalf("Install v1.10.4: %v", err)
	}
	if _, err := mgr.WriteUserList(context.Background(), []string{"keep-concurrent.example"}); err != nil {
		t.Fatalf("WriteUserList: %v", err)
	}

	mu.Lock()
	activeVer = "v1.10.5"
	activeZip = zipV2
	activeSHA = shaV2
	mu.Unlock()

	// Let a writer win the slot between probe cancellation and the installer's retry.
	ctx := context.Background()
	{
		done := make(chan struct{})
		mgr.probeMu.Lock()
		mgr.activeDone = done
		mgr.activeStop = func() {
			mgr.probeMu.Lock()
			mgr.activeStop, mgr.activeDone = nil, nil
			mgr.probeMu.Unlock()
			defer close(done)
			if _, err := mgr.WriteUserList(ctx, lines); err != nil {
				t.Fatalf("WriteUserList: %v", err)
			}
		}
		mgr.probeMu.Unlock()
		if _, err := mgr.InstallOrUpdate(ctx, InstallOptions{ConsentGranted: true}); err != nil {
			t.Fatalf("Install v1.10.5: %v", err)
		}
		got, err := mgr.ReadUserList(ctx)
		if err != nil || !slices.Equal(got.GetLines(), lines) {
			t.Fatalf("confirmed edit lost after update: %v", err)
		}
	}

	// Rollback MUST clear InstalledSHA256 so state doesn't retain the rolled-back v1.10.5 digest.
	rb, err := mgr.Rollback(context.Background())
	if err != nil {
		t.Fatalf("Rollback: %v", err)
	}
	if rb.GetVersion() != "v1.10.4" {
		t.Fatalf("expected v1.10.4 after rollback, got %q", rb.GetVersion())
	}
	mgr.mu.Lock()
	shaAfterRB := mgr.state.InstalledSHA256
	mgr.mu.Unlock()
	if shaAfterRB != "" {
		t.Fatalf("expected InstalledSHA256 to be cleared on Rollback, got %q", shaAfterRB)
	}

	// Run concurrent InstallOrUpdate and Rollback calls to verify opMu serialization without races or directory corruption.
	const workers = 6
	var wg sync.WaitGroup
	wg.Add(workers)
	for i := 0; i < workers; i++ {
		i := i
		go func() {
			defer wg.Done()
			if i%2 == 0 {
				_, _ = mgr.InstallOrUpdate(context.Background(), InstallOptions{ConsentGranted: true, Force: true})
			} else {
				_, _ = mgr.Rollback(context.Background())
			}
		}()
	}
	wg.Wait()

	// Active ZapretDir and preserved user list must remain intact after concurrent operations.
	if _, err := os.Stat(filepath.Join(zapretDir, filepath.FromSlash(WinwsRelPath))); err != nil {
		t.Fatalf("winws.exe missing after concurrent InstallOrUpdate/Rollback: %v", err)
	}
	ul, err := mgr.ReadUserList(context.Background())
	if err != nil || !slices.Equal(ul.GetLines(), lines) {
		t.Fatalf("user list corrupted after concurrent InstallOrUpdate/Rollback: %+v err=%v", ul, err)
	}
}
