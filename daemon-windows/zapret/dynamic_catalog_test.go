//go:build windows

package zapret

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
)

func TestInstalledFlowsealBatsReadOnlyAndArgsWithoutLaunch(t *testing.T) {
	const installedDir = `C:\ProgramData\Gungnir VPN\zapret`
	if _, err := os.Stat(installedDir); err != nil {
		t.Skipf("installed Zapret directory not present at %s: %v", installedDir, err)
	}

	entries, err := os.ReadDir(installedDir)
	if err != nil {
		t.Fatalf("ReadDir(%s): %v", installedDir, err)
	}
	_, wantV2, knownBin := resolveWinwsExecutable(installedDir, "")

	var actualSourceFiles []string
	rawBatsByFile := make(map[string]string)
	for _, ent := range entries {
		if ent.IsDir() || ent.Type()&os.ModeSymlink != 0 {
			continue
		}
		name := ent.Name()
		lower := strings.ToLower(name)
		if !strings.HasPrefix(lower, "general") || !strings.HasSuffix(lower, ".bat") {
			continue
		}
		rawBytes, rErr := os.ReadFile(filepath.Join(installedDir, name))
		if rErr != nil {
			t.Fatalf("ReadFile(%s): %v", name, rErr)
		}
		rawText := strings.ReplaceAll(strings.ReplaceAll(string(rawBytes), "\r\n", "\n"), "\r", "\n")
		batIsV2, _, hasCmd := extractWinwsCommandTail(strings.Split(rawText, "\n"))
		if !hasCmd {
			t.Fatalf("installed general bat %s has no recognizable winws/winws2 command", name)
		}
		if knownBin && batIsV2 != wantV2 {
			continue
		}
		actualSourceFiles = append(actualSourceFiles, name)
		rawBatsByFile[name] = rawText
	}
	if len(actualSourceFiles) == 0 {
		t.Skipf("no matching general*.bat files present in %s", installedDir)
	}
	sort.Slice(actualSourceFiles, func(i, j int) bool {
		return compareBatNamesNatural(actualSourceFiles[i], actualSourceFiles[j])
	})

	cat := LoadManifestFromDir(installedDir)
	gotIDs := cat.IDs()
	gotSourceFiles := make([]string, 0, len(gotIDs))
	for _, id := range gotIDs {
		spec, ok := cat.Lookup(id)
		if !ok {
			t.Fatalf("Lookup(%q) failed", id)
		}
		gotSourceFiles = append(gotSourceFiles, spec.SourceFile)
	}
	if !slices.Equal(gotSourceFiles, actualSourceFiles) {
		t.Fatalf("catalog SourceFile mismatch against disk general*.bat:\ngot  (%d): %v\nwant (%d): %v", len(gotSourceFiles), gotSourceFiles, len(actualSourceFiles), actualSourceFiles)
	}
	t.Logf("verified %d installed Flowseal general*.bat strategies in %s (knownBin=%v, isV2=%v)", len(gotSourceFiles), installedDir, knownBin, wantV2)

	seenProfiles := make(map[string]string, len(gotIDs))
	for _, id := range gotIDs {
		spec, ok := cat.Lookup(id)
		if !ok || !spec.ParsedFromBat || spec.SourceFile == "" {
			t.Fatalf("strategy %q expected ParsedFromBat=true and non-empty SourceFile, got %+v", id, spec)
		}
		if knownBin && spec.IsV2 != wantV2 {
			t.Fatalf("strategy %q IsV2=%v, want %v for active binary", id, spec.IsV2, wantV2)
		}
		if spec.DisplayName == "" || spec.Description == "" {
			t.Fatalf("strategy %q missing DisplayName or Description: %+v", id, spec)
		}
		if (id == DefaultStrategyID) != spec.Recommended {
			t.Fatalf("strategy %q Recommended=%v, want %v", id, spec.Recommended, id == DefaultStrategyID)
		}

		rawBat := rawBatsByFile[spec.SourceFile]
		usesGameFilter := strings.Contains(rawBat, "%GameFilter")
		hasIPSetAll := slices.ContainsFunc(spec.Sections, func(s StrategySection) bool { return s.HasIPSetAll })

		// Verify RTMP-safe + LIST + Hybrid args without launching winws*.exe.
		argsRTMP, err := BuildWinwsArgsWithOptions(
			cat,
			installedDir,
			id,
			enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_RTMP_SAFE,
			enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_LIST,
			WinwsArgsOptions{HybridTunCIDR: "172.19.0.1/30"},
		)
		if err != nil {
			t.Fatalf("BuildWinwsArgsWithOptions(%s, RTMP_SAFE/LIST): %v", id, err)
		}
		if len(argsRTMP) == 0 {
			t.Fatalf("strategy %s built empty RTMP args", id)
		}
		joinedRTMP := strings.Join(argsRTMP, "\n")
		for _, unresolved := range []string{"%BIN%", "%LISTS%", "%LUA%", "%GameFilter", "%YoutubeWS"} {
			if strings.Contains(joinedRTMP, unresolved) {
				t.Fatalf("strategy %s leaked unresolved placeholder %q", id, unresolved)
			}
		}
		if usesGameFilter && !strings.Contains(joinedRTMP, GameFilterRTMPSafeRange) {
			t.Fatalf("strategy %s missing RTMP-safe range", id)
		}
		if hasIPSetAll && !strings.Contains(joinedRTMP, "--ipset="+filepath.Join(installedDir, "lists", "ipset-all.txt")) {
			t.Fatalf("strategy %s missing ipset-all.txt in LIST mode", id)
		}
		if spec.IsV2 && !slices.Contains(argsRTMP, "--wf-raw-filter=(!ip or ip.SrcAddr < 172.19.0.0 or ip.SrcAddr > 172.19.0.3)") {
			t.Fatalf("strategy %s missing Hybrid --wf-raw-filter", id)
		}
		if prevID, dup := seenProfiles[joinedRTMP]; dup {
			t.Fatalf("strategy %s produced identical CLI profile to %s (not using actual per-bat profile)", id, prevID)
		}
		seenProfiles[joinedRTMP] = id

		// Verify OFF / OFF strips GameFilter and ipset.
		argsOff, err := BuildWinwsArgs(
			cat,
			installedDir,
			id,
			enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_OFF,
			enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_OFF,
		)
		if err != nil {
			t.Fatalf("BuildWinwsArgs(%s, OFF/OFF): %v", id, err)
		}
		joinedOff := strings.Join(argsOff, " ")
		if strings.Contains(joinedOff, "1024-") || strings.Contains(joinedOff, "--ipset=") {
			t.Fatalf("strategy %s leaked GameFilter or --ipset in OFF/OFF mode: %v", id, argsOff)
		}

		// Verify FULL / ALL emits 1024-65535 (when GameFilter used) and omits --ipset=.
		argsFull, err := BuildWinwsArgs(
			cat,
			installedDir,
			id,
			enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_FULL,
			enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_ALL,
		)
		if err != nil {
			t.Fatalf("BuildWinwsArgs(%s, FULL/ALL): %v", id, err)
		}
		joinedFull := strings.Join(argsFull, " ")
		if (usesGameFilter && !strings.Contains(joinedFull, GameFilterFullRange)) || strings.Contains(joinedFull, "--ipset=") {
			t.Fatalf("strategy %s failed FULL/ALL invariants", id)
		}
	}
}

func TestBatParserZeroTrustRejectsMaliciousCommandsAndPaths(t *testing.T) {
	zapDir := t.TempDir()
	writeBatFilesToDir(t, zapDir, map[string]string{
		"general.bat":                 "@echo off\r\nstart \"zapret\" /min \"%BIN%winws2.exe\" --wf-tcp-out=80,443 --wf-udp-out=443 --name=\"Domain TLS\" --filter-tcp=80,443 --hostlist=\"%LISTS%list-general.txt\" --payload=tls_client_hello --lua-desync=multisplit:pos=1\r\n",
		"general (CMD CHAIN).bat":     "@echo off\r\nstart \"zapret\" /min \"%BIN%winws2.exe\" --wf-tcp-out=80 & calc.exe\r\n",
		"general (SEMICOLON).bat":     "@echo off\r\nstart \"zapret\" /min \"%BIN%winws2.exe\" --wf-tcp-out=80 --name=\"TLS\" --lua-desync=fake;whoami\r\n",
		"general (TRAVERSAL LUA).bat": "@echo off\r\nstart \"zapret\" /min \"%BIN%winws2.exe\" --wf-tcp-out=80 --lua-init=@\"%LUA%..\\evil.lua\" --name=\"TLS\" --lua-desync=fake\r\n",
		"general (ABS LIST).bat":      "@echo off\r\nstart \"zapret\" /min \"%BIN%winws2.exe\" --wf-tcp-out=80 --name=\"TLS\" --hostlist=\"C:\\Windows\\System32\\drivers\\etc\\hosts\" --lua-desync=fake\r\n",
		"general (ARBITRARY LUA).bat": "@echo off\r\nstart \"zapret\" /min \"%BIN%winws2.exe\" --wf-tcp-out=80 --lua-init=\"os.execute('calc')\" --name=\"TLS\" --lua-desync=fake\r\n",
		"general (BAD FLAG).bat":      "@echo off\r\nstart \"zapret\" /min \"%BIN%winws2.exe\" --wf-tcp-out=80 --chdir=C:\\Windows --name=\"TLS\" --lua-desync=fake\r\n",
		"service.bat":                 "@echo off\r\nstart \"zapret\" /min \"%BIN%winws2.exe\" --wf-tcp-out=80 --name=\"Ignored\" --lua-desync=fake\r\n",
	})

	cat := LoadManifestFromDir(zapDir)
	if got := cat.IDs(); !slices.Equal(got, []string{"general"}) {
		t.Fatalf("expected only safe general.bat in catalog, got %v", got)
	}
}

func TestExtractWinwsCommandTailInvalidUTF8AndExeNameBoundary(t *testing.T) {
	t.Run("long_invalid_utf8_prefix_in_start_title_no_panic", func(t *testing.T) {
		invalidPrefix := strings.Repeat("\xff", 128)
		lines := []string{
			"@echo off",
			`start "` + invalidPrefix + `" /min "%BIN%WINWS2.EXE" --wf-tcp-out=80,443 ^`,
			`--name="Domain TLS" --filter-tcp=80,443 --hostlist="%LISTS%list-general.txt" --payload=tls_client_hello --lua-desync=multisplit:pos=1`,
		}
		isV2, tail, ok := extractWinwsCommandTail(lines)
		if !ok || !isV2 {
			t.Fatalf("expected valid v2 command despite invalid UTF-8 prefix, got isV2=%v ok=%v tail=%q", isV2, ok, tail)
		}
		if !strings.HasPrefix(tail, "--wf-tcp-out=80,443 ") || !strings.Contains(tail, "--lua-desync=multisplit:pos=1") {
			t.Fatalf("unexpected tail after invalid UTF-8 prefix: %q", tail)
		}
		spec, parsed := parseFlowsealBat("general.bat", []byte(strings.Join(lines, "\r\n")))
		if !parsed || !spec.IsV2 || spec.ID != "general" {
			t.Fatalf("expected parseFlowsealBat to succeed with invalid UTF-8 title, got parsed=%v spec=%+v", parsed, spec)
		}
	})

	t.Run("rejects_false_executable_names", func(t *testing.T) {
		for _, tc := range []struct {
			name string
			line string
		}{
			{
				name: "fakewinws_exe",
				line: `start "zapret" /min "%BIN%fakewinws.exe" --wf-tcp-out=80 --name="TLS" --lua-desync=fake`,
			},
			{
				name: "fakewinws2_exe",
				line: `start "zapret" /min "%BIN%fakewinws2.exe" --wf-tcp-out=80 --name="TLS" --lua-desync=fake`,
			},
			{
				name: "hyphen_prefix_winws_exe",
				line: `start "zapret" /min "%BIN%my-winws.exe" --wf-tcp=80 --dpi-desync=fake`,
			},
			{
				name: "suffix_after_exe",
				line: `start "zapret" /min "%BIN%winws2.exe.bak" --wf-tcp-out=80 --name="TLS" --lua-desync=fake`,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				if isV2, tail, ok := extractWinwsCommandTail([]string{"@echo off", tc.line}); ok {
					t.Fatalf("expected %s to be rejected, got isV2=%v tail=%q", tc.name, isV2, tail)
				}
			})
		}
	})

	t.Run("accepts_case_insensitive_valid_boundaries", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			line   string
			wantV2 bool
		}{
			{
				name:   "uppercase_v1_quoted",
				line:   `start "zapret" /min "%BIN%WINWS.EXE" --wf-tcp=80 --dpi-desync=fake`,
				wantV2: false,
			},
			{
				name:   "direct_v2_start_of_line",
				line:   `WinWs2.ExE --wf-tcp-out=80 --name="TLS" --lua-desync=fake`,
				wantV2: true,
			},
			{
				name:   "fake_in_title_real_in_command",
				line:   `start "fakewinws.exe" /min "bin/winws2.exe" --wf-tcp-out=80 --name="TLS" --lua-desync=fake`,
				wantV2: true,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				isV2, tail, ok := extractWinwsCommandTail([]string{"@echo off", tc.line})
				if !ok || isV2 != tc.wantV2 || tail == "" {
					t.Fatalf("unexpected parse result for %s: isV2=%v ok=%v tail=%q", tc.name, isV2, ok, tail)
				}
			})
		}
	})
}

func TestV1BatBinPatternsAndUserListInjection(t *testing.T) {
	zapDir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(zapDir, "bin"), 0o755); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	if err := os.WriteFile(filepath.Join(zapDir, filepath.FromSlash(WinwsRelPath)), []byte("MZ-v1"), 0o755); err != nil {
		t.Fatalf("write winws.exe: %v", err)
	}
	writeBatFilesToDir(t, zapDir, map[string]string{
		"general (MGTS).bat": "@echo off\r\n" +
			"start \"zapret\" /min \"%BIN%winws.exe\" --wf-tcp=80,443,%GameFilter% --wf-udp=443,%GameFilter% ^\r\n" +
			"--filter-tcp=80,443 --hostlist=\"%LISTS%list-general.txt\" --hostlist-exclude=\"%LISTS%list-exclude.txt\" --ipset-exclude=\"%LISTS%ipset-exclude.txt\" --dpi-desync=fake,multisplit --dpi-desync-fake-tls=\"%BIN%tls_clienthello_www_google_com.bin\" --new ^\r\n" +
			"--filter-udp=%GameFilter% --ipset=\"%LISTS%ipset-all.txt\" --ipset-exclude=\"%LISTS%ipset-exclude.txt\" --dpi-desync=fake --dpi-desync-repeats=12\r\n",
	})

	cat := LoadManifestFromDir(zapDir)
	args, err := BuildWinwsArgs(cat, zapDir, "general-mgts",
		enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_RTMP_SAFE,
		enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_LIST,
	)
	if err != nil {
		t.Fatalf("BuildWinwsArgs(v1): %v", err)
	}
	wantBin := "--dpi-desync-fake-tls=" + filepath.Join(zapDir, "bin", "tls_clienthello_www_google_com.bin")
	if !slices.Contains(args, wantBin) {
		t.Fatalf("expected resolved %%BIN%% path %q in args: %v", wantBin, args)
	}
	for _, wantUser := range []string{
		"--hostlist=" + filepath.Join(zapDir, "lists", "list-general-user.txt"),
		"--hostlist-exclude=" + filepath.Join(zapDir, "lists", "list-exclude-user.txt"),
		"--ipset-exclude=" + filepath.Join(zapDir, "lists", "ipset-exclude-user.txt"),
	} {
		if !slices.Contains(args, wantUser) {
			t.Fatalf("expected injected writable user list %q in v1 args: %v", wantUser, args)
		}
	}
	if !slices.Contains(args, "--filter-udp="+GameFilterRTMPSafeRange) {
		t.Fatalf("expected RTMP-safe GameFilter in v1 args: %v", args)
	}
}

func TestManagerEmptyDirAndLiveDiskSyncReconciliation(t *testing.T) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")
	zapDir := filepath.Join(tmp, "zapret")

	var (
		mu          sync.Mutex
		lastAllowed []string
	)
	mgr, err := NewManager(Config{
		DataDir:   dataDir,
		ZapretDir: zapDir,
		OnManifestUpdate: func(ids []string) {
			mu.Lock()
			lastAllowed = append([]string(nil), ids...)
			mu.Unlock()
		},
	})
	if err != nil {
		t.Fatalf("NewManager(empty): %v", err)
	}
	defer func() { _ = mgr.Close() }()

	// 1. Empty directory: Installed=false, Strategies=[], ActiveStrategyId="", SetConfig/StartAutoProbe/StartForMode fail closed.
	stEmpty := mgr.Status(context.Background())
	if stEmpty.GetInstalled() || len(stEmpty.GetStrategies()) != 0 || stEmpty.GetActiveStrategyId() != "" {
		t.Fatalf("unexpected status on empty dir: %+v", stEmpty)
	}
	if _, err := mgr.SetConfig(context.Background(), &enginev1.SetZapretConfigRequest{StrategyId: "general-alt"}); !errors.Is(err, ErrInvalidStrategy) {
		t.Fatalf("expected ErrInvalidStrategy on empty dir, got %v", err)
	}
	if _, err := mgr.StartAutoProbe(context.Background()); err == nil {
		t.Fatal("expected StartAutoProbe to fail on empty dir")
	}
	if err := mgr.StartForMode(context.Background(), enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil); err == nil {
		t.Fatal("expected StartForMode(ZAPRET) to fail on empty dir")
	}

	// 2. Add bin/winws2.exe without .bat files: still fails closed with ErrEmptyCatalog.
	if err := os.MkdirAll(filepath.Join(zapDir, "bin"), 0o755); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	if err := os.WriteFile(filepath.Join(zapDir, filepath.FromSlash(Winws2RelPath)), []byte("MZ-v2"), 0o755); err != nil {
		t.Fatalf("write winws2.exe: %v", err)
	}
	stNoBats := mgr.Status(context.Background())
	if !stNoBats.GetInstalled() || len(stNoBats.GetStrategies()) != 0 || stNoBats.GetActiveStrategyId() != "" {
		t.Fatalf("expected Installed=true with empty catalog when no .bat files exist: %+v", stNoBats)
	}
	if err := mgr.StartForMode(context.Background(), enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil); !errors.Is(err, ErrEmptyCatalog) {
		t.Fatalf("expected ErrEmptyCatalog when no .bat files exist, got %v", err)
	}

	// 3. Populate .bat files on disk at runtime: Status & OnManifestUpdate sync immediately.
	v2Bats := sampleV2BatFiles()
	writeBatFilesToDir(t, zapDir, map[string]string{
		"general.bat":         v2Bats["general.bat"],
		"general (ALT13).bat": v2Bats["general (ALT13).bat"],
	})
	stSynced := mgr.Status(context.Background())
	if len(stSynced.GetStrategies()) != 2 || stSynced.GetActiveStrategyId() != "general" {
		t.Fatalf("expected live sync to discover [general general-alt13] and pick general, got %+v", stSynced)
	}
	if _, err := mgr.SetConfig(context.Background(), &enginev1.SetZapretConfigRequest{
		StrategyId:     "general-alt13",
		GameFilterMode: enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_RTMP_SAFE,
		IpsetMode:      enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_ALL,
	}); err != nil {
		t.Fatalf("SetConfig(general-alt13): %v", err)
	}

	// 4. Add general (ALT14).bat on disk: active selection and GameFilter/ipset modes preserved.
	writeBatFilesToDir(t, zapDir, map[string]string{
		"general (ALT14).bat": v2Bats["general (ALT14).bat"],
	})
	stAdded := mgr.Status(context.Background())
	if !slices.Equal(mgr.AllowedStrategyIDs(), []string{"general", "general-alt13", "general-alt14"}) {
		t.Fatalf("unexpected allowed IDs after add: %v", mgr.AllowedStrategyIDs())
	}
	if stAdded.GetActiveStrategyId() != "general-alt13" ||
		stAdded.GetGameFilterMode() != enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_RTMP_SAFE ||
		stAdded.GetIpsetMode() != enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_ALL {
		t.Fatalf("expected active selection and modes preserved after adding ALT14, got %+v", stAdded)
	}

	// 5. Remove general (ALT13).bat on disk: active selection falls back to general, modes preserved, allowlist updated.
	if err := os.Remove(filepath.Join(zapDir, "general (ALT13).bat")); err != nil {
		t.Fatalf("remove ALT13 bat: %v", err)
	}
	stRemoved := mgr.Status(context.Background())
	if stRemoved.GetActiveStrategyId() != "general" ||
		stRemoved.GetGameFilterMode() != enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_RTMP_SAFE ||
		stRemoved.GetIpsetMode() != enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_ALL {
		t.Fatalf("expected fallback to general preserving modes, got %+v", stRemoved)
	}
	mu.Lock()
	gotAllowed := append([]string(nil), lastAllowed...)
	mu.Unlock()
	if !slices.Equal(gotAllowed, []string{"general", "general-alt14"}) {
		t.Fatalf("OnManifestUpdate allowlist not synced after delete: %v", gotAllowed)
	}

	// 6. Remove remaining .bat files: returns to empty catalog state cleanly.
	_ = os.Remove(filepath.Join(zapDir, "general.bat"))
	_ = os.Remove(filepath.Join(zapDir, "general (ALT14).bat"))
	stCleared := mgr.Status(context.Background())
	if len(stCleared.GetStrategies()) != 0 || stCleared.GetActiveStrategyId() != "" {
		t.Fatalf("expected empty catalog after removing all .bat files, got %+v", stCleared)
	}
	mu.Lock()
	gotClearedAllowed := append([]string(nil), lastAllowed...)
	mu.Unlock()
	if len(gotClearedAllowed) != 0 {
		t.Fatalf("expected empty OnManifestUpdate allowlist after removing all .bat files, got %v", gotClearedAllowed)
	}
}

func TestSyncCatalogSkipsWhileOpMuHeldWithoutCorruptingState(t *testing.T) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")
	zapDir := filepath.Join(tmp, "zapret")
	if err := os.MkdirAll(filepath.Join(zapDir, "bin"), 0o755); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	if err := os.WriteFile(filepath.Join(zapDir, filepath.FromSlash(Winws2RelPath)), []byte("MZ-v2"), 0o755); err != nil {
		t.Fatalf("write winws2.exe: %v", err)
	}
	writeBatFilesToDir(t, zapDir, sampleV2BatFiles())

	manifestUpdates := 0
	mgr, err := NewManager(Config{
		DataDir:   dataDir,
		ZapretDir: zapDir,
		OnManifestUpdate: func([]string) {
			manifestUpdates++
		},
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer func() { _ = mgr.Close() }()

	beforeUpdates := manifestUpdates
	stBefore := mgr.Status(context.Background())
	if !stBefore.GetInstalled() || stBefore.GetActiveStrategyId() != DefaultStrategyID {
		t.Fatalf("unexpected initial status: %+v", stBefore)
	}

	// Simulate an active InstallOrUpdate/Rollback filesystem rotation holding opMu,
	// during which ZapretDir is transiently absent on disk.
	mgr.opMu.Lock()
	asideDir := zapDir + ".rotating"
	if err := os.Rename(zapDir, asideDir); err != nil {
		mgr.opMu.Unlock()
		t.Fatalf("rename zapDir aside: %v", err)
	}

	done := make(chan struct{})
	go func() {
		defer close(done)
		stMid := mgr.Status(context.Background())
		if !stMid.GetInstalled() || stMid.GetActiveStrategyId() != DefaultStrategyID || len(stMid.GetStrategies()) == 0 {
			t.Errorf("Status() during opMu rotation corrupted state: %+v", stMid)
		}
		if ids := mgr.AllowedStrategyIDs(); len(ids) == 0 {
			t.Errorf("AllowedStrategyIDs() cleared during opMu rotation")
		}
	}()

	select {
	case <-done:
	case <-time.After(2 * time.Second):
		_ = os.Rename(asideDir, zapDir)
		mgr.opMu.Unlock()
		t.Fatal("Status/AllowedStrategyIDs blocked while opMu was held")
	}

	if manifestUpdates != beforeUpdates {
		_ = os.Rename(asideDir, zapDir)
		mgr.opMu.Unlock()
		t.Fatalf("OnManifestUpdate fired during opMu rotation (%d -> %d)", beforeUpdates, manifestUpdates)
	}

	if err := os.Rename(asideDir, zapDir); err != nil {
		mgr.opMu.Unlock()
		t.Fatalf("restore zapDir: %v", err)
	}
	// Mutate disk before releasing opMu to verify SyncCatalog refreshes cleanly afterwards.
	_ = os.Remove(filepath.Join(zapDir, "general (ALT14).bat"))
	mgr.opMu.Unlock()

	mgr.SyncCatalog()
	if slices.Contains(mgr.AllowedStrategyIDs(), "general-alt14") {
		t.Fatalf("expected SyncCatalog after opMu release to pick up disk removal")
	}
	if manifestUpdates <= beforeUpdates {
		t.Fatalf("expected OnManifestUpdate after opMu release")
	}
}

func TestRollbackTmpCleanedOnlyOnStartupNotRefresh(t *testing.T) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")
	zapDir := filepath.Join(tmp, "zapret")
	if err := os.MkdirAll(filepath.Join(zapDir, "bin"), 0o755); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	if err := os.WriteFile(filepath.Join(zapDir, filepath.FromSlash(Winws2RelPath)), []byte("MZ-v2"), 0o755); err != nil {
		t.Fatalf("write winws2.exe: %v", err)
	}
	v2Bats := sampleV2BatFiles()
	writeBatFilesToDir(t, zapDir, map[string]string{"general.bat": v2Bats["general.bat"]})

	mgr, err := NewManager(Config{
		DataDir:   dataDir,
		ZapretDir: zapDir,
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer func() { _ = mgr.Close() }()

	rollbackTmp := zapDir + ".rollback-tmp"
	if err := os.MkdirAll(rollbackTmp, 0o755); err != nil {
		t.Fatalf("mkdir rollback-tmp: %v", err)
	}
	marker := filepath.Join(rollbackTmp, "marker.txt")
	if err := os.WriteFile(marker, []byte("keep-during-refresh"), 0o600); err != nil {
		t.Fatalf("write marker: %v", err)
	}

	// Trigger a catalog refresh via disk change; refresh MUST NOT delete .rollback-tmp.
	writeBatFilesToDir(t, zapDir, map[string]string{"general (ALT).bat": v2Bats["general (ALT).bat"]})
	_ = mgr.Status(context.Background())
	if _, err := os.Stat(marker); err != nil {
		t.Fatalf("expected .rollback-tmp to remain untouched during refresh, got stat err=%v", err)
	}
	_ = mgr.Close()

	// Startup (NewManager) MUST clean up stale .rollback-tmp.
	mgr2, err := NewManager(Config{
		DataDir:   dataDir,
		ZapretDir: zapDir,
	})
	if err != nil {
		t.Fatalf("NewManager(startup): %v", err)
	}
	defer func() { _ = mgr2.Close() }()
	if _, err := os.Stat(rollbackTmp); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected .rollback-tmp to be removed on startup, stat err=%v", err)
	}
}

func TestAutoProbeDoesNotPublishStaleBestIDOnCatalogChange(t *testing.T) {
	t.Run("disk_bat_deleted_during_probe", func(t *testing.T) {
		tmp := t.TempDir()
		dataDir := filepath.Join(tmp, "data")
		zapDir := filepath.Join(tmp, "zapret")
		if err := os.MkdirAll(filepath.Join(zapDir, "bin"), 0o755); err != nil {
			t.Fatalf("mkdir bin: %v", err)
		}
		if err := os.WriteFile(filepath.Join(zapDir, filepath.FromSlash(Winws2RelPath)), []byte("MZ-v2"), 0o755); err != nil {
			t.Fatalf("write winws2.exe: %v", err)
		}
		v2Bats := sampleV2BatFiles()
		writeBatFilesToDir(t, zapDir, map[string]string{
			"general.bat":       v2Bats["general.bat"],
			"general (ALT).bat": v2Bats["general (ALT).bat"],
		})

		bus := rpc.NewEventBus(128, time.Now)
		sub, _, _ := bus.Subscribe(0, 128)
		defer bus.Unsubscribe(sub)

		mgr, err := NewManager(Config{
			DataDir:   dataDir,
			ZapretDir: zapDir,
			Bus:       bus,
			StrategyProber: func(_ context.Context, strategyID string, _ []string) (StrategyProbeResult, error) {
				if strategyID == "general" {
					return StrategyProbeResult{Passed: true, Score: 5, LatencyMs: 10}, nil
				}
				// Delete winning general.bat while probing general-alt.
				_ = os.Remove(filepath.Join(zapDir, "general.bat"))
				return StrategyProbeResult{Passed: false, LatencyMs: 20}, nil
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

		deadline := time.After(5 * time.Second)
		for {
			if ev, ok := sub.TryNext(); ok {
				sp := ev.GetStepProgress()
				if sp != nil && sp.GetOperationId() == resp.GetOperationId() && sp.GetFinished() {
					st := mgr.Status(context.Background())
					if st.GetActiveStrategyId() == "general" {
						t.Fatalf("published stale deleted bestID %q in status: %+v", "general", st)
					}
					if st.GetActiveStrategyId() != "general-alt" {
						t.Fatalf("expected fallback to valid remaining strategy general-alt, got %q", st.GetActiveStrategyId())
					}
					return
				}
				continue
			}
			select {
			case <-sub.Notify():
			case <-deadline:
				t.Fatal("timed out waiting for auto-probe completion")
			}
		}
	})

	t.Run("install_or_update_replaces_catalog_during_probe", func(t *testing.T) {
		zipV2, shaV2 := buildTestZapretZip(t, baseFlowsealV2ArchiveFiles("2.0.0"))
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			_, _ = w.Write(zipV2)
		}))
		defer srv.Close()

		tmp := t.TempDir()
		dataDir := filepath.Join(tmp, "data")
		zapDir := filepath.Join(tmp, "zapret")
		if err := os.MkdirAll(filepath.Join(zapDir, "bin"), 0o755); err != nil {
			t.Fatalf("mkdir bin: %v", err)
		}
		if err := os.WriteFile(filepath.Join(zapDir, filepath.FromSlash(WinwsRelPath)), []byte("MZ-v1"), 0o755); err != nil {
			t.Fatalf("write winws.exe: %v", err)
		}
		v1Bats := sampleV1BatFiles()
		writeBatFilesToDir(t, zapDir, map[string]string{
			"general.bat":                 v1Bats["general.bat"],
			"general (FAKE TLS AUTO).bat": v1Bats["general (FAKE TLS AUTO).bat"],
		})

		bus := rpc.NewEventBus(128, time.Now)
		sub, _, _ := bus.Subscribe(0, 128)
		defer bus.Unsubscribe(sub)

		secondStep := make(chan struct{})
		mgr, err := NewManager(Config{
			DataDir:               dataDir,
			ZapretDir:             zapDir,
			Bus:                   bus,
			HTTPClient:            srv.Client(),
			AllowInsecureTestURLs: true,
			ReleaseResolver: func(context.Context) (ReleaseAsset, error) {
				return ReleaseAsset{
					Version:     "2.0.0",
					DownloadURL: srv.URL + "/zapret-2.0.0.zip",
					SHA256:      shaV2,
				}, nil
			},
			StrategyProber: func(ctx context.Context, strategyID string, _ []string) (StrategyProbeResult, error) {
				if strategyID == "general" {
					return StrategyProbeResult{Passed: true, Score: 5, LatencyMs: 10}, nil
				}
				close(secondStep)
				<-ctx.Done()
				return StrategyProbeResult{}, ctx.Err()
			},
		})
		if err != nil {
			t.Fatalf("NewManager: %v", err)
		}
		defer func() { _ = mgr.Close() }()

		// Pick a v1-only active strategy so InstallOrUpdate to v2 selects DefaultStrategyID (general-alt).
		// Auto-probe has bestID="general" from step 1, which exists in v2 too, and must NOT overwrite
		// the newly installed v2 catalog's active strategy.
		if _, err := mgr.SetConfig(context.Background(), &enginev1.SetZapretConfigRequest{
			StrategyId: "general-fake-tls-auto",
		}); err != nil {
			t.Fatalf("SetConfig(general-fake-tls-auto): %v", err)
		}

		resp, err := mgr.StartAutoProbe(context.Background())
		if err != nil {
			t.Fatalf("StartAutoProbe: %v", err)
		}
		// An independent request cancels the probe and waits for its slot.
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		select {
		case <-secondStep:
		case <-ctx.Done():
			t.Fatal("probe did not reach step 2")
		}
		if _, err := mgr.InstallOrUpdate(ctx, InstallOptions{ConsentGranted: true}); err != nil {
			t.Fatalf("InstallOrUpdate mid-probe failed: %v", err)
		}

		deadline := time.After(5 * time.Second)
		for {
			if ev, ok := sub.TryNext(); ok {
				sp := ev.GetStepProgress()
				if sp != nil && sp.GetOperationId() == resp.GetOperationId() && sp.GetFinished() {
					st := mgr.Status(context.Background())
					if st.GetActiveStrategyId() == "general" {
						t.Fatalf("auto-probe overwrote v2 strategy with stale v1 bestID %q", "general")
					}
					if st.GetActiveStrategyId() != DefaultStrategyID {
						t.Fatalf("expected v2 strategy %q preserved after mid-probe upgrade, got %q", DefaultStrategyID, st.GetActiveStrategyId())
					}
					return
				}
				continue
			}
			select {
			case <-sub.Notify():
			case <-deadline:
				t.Fatal("timed out waiting for auto-probe completion")
			}
		}
	})
}

func TestMixedInstallReturnsOnlyBatsForActiveWinwsExecutableV2Priority(t *testing.T) {
	tmp := t.TempDir()
	dataDir := filepath.Join(tmp, "data")
	zapDir := filepath.Join(tmp, "zapret")
	binDir := filepath.Join(zapDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	v1Bin := filepath.Join(zapDir, filepath.FromSlash(WinwsRelPath))
	v2Bin := filepath.Join(zapDir, filepath.FromSlash(Winws2RelPath))
	if err := os.WriteFile(v1Bin, []byte("MZ-v1"), 0o755); err != nil {
		t.Fatalf("write winws.exe: %v", err)
	}
	if err := os.WriteFile(v2Bin, []byte("MZ-v2"), 0o755); err != nil {
		t.Fatalf("write winws2.exe: %v", err)
	}

	v1Bats := sampleV1BatFiles()
	v2Bats := sampleV2BatFiles()
	// Include both v1 and v2 .bat files, including a colliding slug "general-alt"
	// where general (ALT).bat (v1, sort key "alt") sorts before general-alt.bat (v2, sort key "general-alt").
	writeBatFilesToDir(t, zapDir, map[string]string{
		"general.bat":                 v2Bats["general.bat"],
		"general-alt.bat":             v2Bats["general (ALT).bat"],
		"general (ALT).bat":           v1Bats["general (ALT).bat"],
		"general (FAKE TLS AUTO).bat": v1Bats["general (FAKE TLS AUTO).bat"],
	})

	mgr, err := NewManager(Config{
		DataDir:   dataDir,
		ZapretDir: zapDir,
	})
	if err != nil {
		t.Fatalf("NewManager(mixed): %v", err)
	}
	defer func() { _ = mgr.Close() }()

	// Mixed install MUST prioritize bin/winws2.exe and expose ONLY v2 BATs.
	if got := mgr.winwsExecutablePath(); got != v2Bin {
		t.Fatalf("winwsExecutablePath() = %q, want v2 priority %q", got, v2Bin)
	}
	wantV2IDs := []string{"general", "general-alt"}
	if got := mgr.AllowedStrategyIDs(); !slices.Equal(got, wantV2IDs) {
		t.Fatalf("mixed install AllowedStrategyIDs() = %v, want only v2 %v", got, wantV2IDs)
	}
	catV2 := LoadManifestFromDir(zapDir)
	altV2, ok := catV2.Lookup("general-alt")
	if !ok || !altV2.IsV2 || altV2.SourceFile != "general-alt.bat" {
		t.Fatalf("expected v2 general-alt.bat to win over earlier-sorting v1 bat, got %+v", altV2)
	}
	if _, ok := catV2.Lookup("general-fake-tls-auto"); ok {
		t.Fatal("v1 strategy general-fake-tls-auto must not be exposed when winws2.exe is active")
	}
	if _, err := mgr.SetConfig(context.Background(), &enginev1.SetZapretConfigRequest{StrategyId: "general-fake-tls-auto"}); !errors.Is(err, ErrInvalidStrategy) {
		t.Fatalf("expected ErrInvalidStrategy for v1 bat under winws2.exe, got %v", err)
	}

	// Removing winws2.exe switches winwsExecutablePath() to bin/winws.exe and exposes ONLY v1 BATs.
	if err := os.Remove(v2Bin); err != nil {
		t.Fatalf("remove winws2.exe: %v", err)
	}
	if got := mgr.winwsExecutablePath(); got != v1Bin {
		t.Fatalf("winwsExecutablePath() after removing winws2.exe = %q, want %q", got, v1Bin)
	}
	wantV1IDs := []string{"general-alt", "general-fake-tls-auto"}
	if got := mgr.AllowedStrategyIDs(); !slices.Equal(got, wantV1IDs) {
		t.Fatalf("AllowedStrategyIDs() after switching to winws.exe = %v, want only v1 %v", got, wantV1IDs)
	}
	stV1 := mgr.Status(context.Background())
	if stV1.GetActiveStrategyId() != DefaultStrategyID {
		t.Fatalf("expected ActiveStrategyId=%q, got %q", DefaultStrategyID, stV1.GetActiveStrategyId())
	}

	// Explicit ExecutablePath=...\winws.exe in a mixed dir selects v1 BATs matching ExecutablePath.
	if err := os.WriteFile(v2Bin, []byte("MZ-v2"), 0o755); err != nil {
		t.Fatalf("restore winws2.exe: %v", err)
	}
	mgrOverrideV1, err := NewManager(Config{
		DataDir:        filepath.Join(tmp, "data-v1"),
		ZapretDir:      zapDir,
		ExecutablePath: filepath.Join(tmp, "custom", "winws.exe"),
	})
	if err != nil {
		t.Fatalf("NewManager(override v1): %v", err)
	}
	defer func() { _ = mgrOverrideV1.Close() }()
	if got := mgrOverrideV1.AllowedStrategyIDs(); !slices.Equal(got, wantV1IDs) {
		t.Fatalf("override ExecutablePath=winws.exe AllowedStrategyIDs() = %v, want %v", got, wantV1IDs)
	}
}
