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
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"unsafe"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/runner"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
	"golang.org/x/sys/windows"
)

func sampleV2BatFiles() map[string]string {
	makeV2 := func(extraInit, domainQuic, discordMedia, googlevideo, youtube, domainTLS string) string {
		var b strings.Builder
		b.WriteString("@echo off\r\nchcp 65001 > nul\r\n")
		b.WriteString("start \"zapret: %~n0\" /min \"%BIN%winws2.exe\" --wf-tcp-out=80,443,2053,2083,2087,2096,8443,%GameFilterTCP% --wf-udp-out=443,19294-19344,50000-50100,%GameFilterUDP% %YoutubeWSOptions% ^\r\n")
		b.WriteString("--blob=zero4:0x00000000 ^\r\n")
		b.WriteString("--lua-init=@\"%LUA%blobs.lua\" ^\r\n")
		b.WriteString("--lua-init=@\"%LUA%zapret-lib.lua\" ^\r\n")
		b.WriteString("--lua-init=@\"%LUA%zapret-antidpi.lua\" ^\r\n")
		if extraInit != "" {
			b.WriteString(extraInit + " ^\r\n")
		}
		b.WriteString("--template=i --ipset-exclude=\"%LISTS%ipset-exclude.txt\" --ipset-exclude=\"%LISTS%ipset-exclude-user.txt\" --new ^\r\n")
		b.WriteString("--template=h --hostlist-exclude=\"%LISTS%list-exclude.txt\" --hostlist-exclude=\"%LISTS%list-exclude-user.txt\" --import=i --new ^\r\n")
		b.WriteString("%YoutubeWSProfile% ^\r\n")
		b.WriteString("--name=\"Domain Quic\" --filter-udp=443 --hostlist=\"%LISTS%list-general.txt\" --hostlist=\"%LISTS%list-general-user.txt\" --import=h " + domainQuic + " --new ^\r\n")
		b.WriteString("--name=\"Discord Voice\" --filter-udp=19294-19344,50000-50100 --filter-l7=discord,stun --payload=discord_ip_discovery,stun --lua-desync=fake:blob=ACTIVE_DISCORD:repeats=6 --new ^\r\n")
		b.WriteString("--name=\"Discord Media\" --filter-tcp=2053,2083,2087,2096,8443 --hostlist-domains=discord.media " + discordMedia + " --new ^\r\n")
		if googlevideo != "" {
			b.WriteString("--name=\"Googlevideo\" --filter-tcp=443 --hostlist-domains=googlevideo.com --import=h " + googlevideo + " --new ^\r\n")
		}
		b.WriteString("--name=\"Youtube\" --filter-tcp=443 --hostlist=\"%LISTS%list-google.txt\" " + youtube + " --new ^\r\n")
		b.WriteString("--name=\"Domain TLS\" --filter-tcp=80,443 --hostlist=\"%LISTS%list-general.txt\" --hostlist=\"%LISTS%list-general-user.txt\" --import=h " + domainTLS + " --new ^\r\n")
		b.WriteString("--name=\"IP Quic\" --filter-udp=443 --ipset=\"%LISTS%ipset-all.txt\" --import=h --payload=quic_initial --lua-desync=fake:blob=quic_google:repeats=6 --new ^\r\n")
		b.WriteString("--name=\"IP TLS\" --filter-tcp=80,443,8443 --ipset=\"%LISTS%ipset-all.txt\" --import=h " + domainTLS + " --new ^\r\n")
		b.WriteString("--name=\"GameFilter TCP\" --filter-tcp=%GameFilterTCP% --ipset=\"%LISTS%ipset-all.txt\" --import=i --out-range=-n3 " + domainTLS + " --new ^\r\n")
		b.WriteString("--name=\"GameFilter UDP\" --filter-udp=%GameFilterUDP% --ipset=\"%LISTS%ipset-all.txt\" --import=i --out-range=-n2 --payload=all --lua-desync=fake:blob=ACTIVE_GAME:repeats=12:payload=all\r\n")
		return b.String()
	}

	return map[string]string{
		"general.bat": makeV2(
			"",
			"--payload=quic_initial --lua-desync=fake:blob=quic_google:repeats=6",
			"--payload=tls_client_hello --lua-desync=multisplit:pos=1:seqovl=681:seqovl_pattern=tls_google",
			"",
			"--payload=tls_client_hello --lua-desync=multisplit:pos=1:seqovl=681:seqovl_pattern=tls_google:ip_id=zero",
			"--payload=tls_client_hello,http_req --lua-desync=multisplit:pos=1:seqovl=568:seqovl_pattern=tls_4pda",
		),
		"general (ALT).bat": makeV2(
			"",
			"--payload=quic_initial --lua-desync=fake:blob=quic_google2:repeats=4 --lua-desync=fake:blob=quic_google3:repeats=1 --lua-desync=send:repeats=1:dir=out",
			"--payload=tls_client_hello --lua-desync=fake:blob=fake_default_tls:tls_mod=rnd,dupsid,sni=www.google.com:tcp_ts=-600000:ip_id=zero:repeats=5 --lua-desync=fakedsplit:pos=1,sld+1,midsld+1:tcp_ts=-600000:nofake4:ip_id=zero:repeats=5",
			"",
			"--payload=tls_client_hello --lua-desync=fake:blob=fake_default_tls:tls_mod=rnd,dupsid,sni=www.google.com:tcp_ts=-600000:ip_id=zero:repeats=6 --lua-desync=fakedsplit:pos=1,sld+1,midsld+1:tcp_ts=-600000:seqovl=620:nofake4:ip_id=zero:repeats=5",
			"--payload=tls_client_hello --lua-desync=fake:blob=stun2:tcp_ts=-600000:repeats=6 --lua-desync=fakedsplit:tcp_ts=-600000:repeats=6",
		),
		"general (ALT2).bat": makeV2(
			"",
			"--payload=quic_initial --lua-desync=fake:blob=quic_google:repeats=6",
			"--payload=tls_client_hello --lua-desync=multisplit:pos=2:seqovl=652:seqovl_pattern=tls_google",
			"",
			"--payload=tls_client_hello --lua-desync=multisplit:pos=2:seqovl=652:seqovl_pattern=tls_google:ip_id=zero",
			"--payload=tls_client_hello,http_req --lua-desync=multisplit:pos=2:seqovl=652:seqovl_pattern=tls_google",
		),
		"general (ALT9).bat": makeV2(
			"",
			"--payload=quic_initial --lua-desync=fake:blob=quic_google2:repeats=4:ip_id=zero",
			"--payload=tls_client_hello --lua-desync=hostfakesplit:host=www.google.com:tcp_ts=-600000:repeats=4",
			"--payload=tls_client_hello --lua-desync=fake:blob=zero4:tcp_ts=-600000:ip_id=zero:repeats=11 --lua-desync=multidisorder:pos=1,sld+2,midsld+2,endhost-3:ip_id=zero",
			"--payload=tls_client_hello --lua-desync=hostfakesplit:host=www.google.com:tcp_ts=-600000:ip_id=zero:repeats=4",
			"--payload=tls_client_hello,http_req --lua-desync=hostfakesplit:host=ozon.ru:tcp_ts=-600000:tcp_md5:repeats=4",
		),
		"general (ALT13).bat": makeV2(
			"--lua-init=@\"%LUA%quic-upgrade.lua\"",
			"--payload=quic_initial --lua-desync=fake:blob=quic_google:repeats=5 --lua-desync=quic_upgrade",
			"--payload=tls_client_hello --lua-desync=fake:blob=tls_google:tcp_ts=-600000:repeats=7 --lua-desync=multisplit:pos=1:seqovl=681:seqovl_pattern=tls_google",
			"--payload=tls_client_hello --lua-desync=fake:blob=zero4:tcp_ts=-600000:ip_id=zero:repeats=11 --lua-desync=multisplit:pos=1,sld+2,midsld+2,endhost-3:seqovl=717:seqovl_pattern=tls_google2:ip_id=zero",
			"--payload=tls_client_hello --lua-desync=hostfakesplit:host=www.google.com:midhost=midsld-1:tcp_ts=-600000:ip_id=zero:repeats=4",
			"--payload=tls_client_hello --lua-desync=fake:blob=tls_sochi_park:tcp_ts=-600000:repeats=5 --lua-desync=hostfakesplit:host=mail.ru:tcp_ts=-600000:repeats=5",
		),
		"general (ALT14).bat": makeV2(
			"",
			"--payload=quic_initial --lua-desync=fake:blob=quic_google2:repeats=6",
			"--payload=tls_client_hello --lua-desync=multidisorder:pos=1,midsld",
			"",
			"--payload=tls_client_hello --lua-desync=multidisorder:pos=1,sld+2,midsld+2,endhost-3:ip_id=zero",
			"--payload=tls_client_hello,http_req --lua-desync=fake:blob=tls_sochi_park:tcp_seq=-10000:tcp_ack=-66000:repeats=6 --lua-desync=multidisorder:pos=1,midsld",
		),
	}
}

func baseFlowsealV2ArchiveFiles(marker string) map[string]string {
	prefix := "zapret-discord-youtube-" + marker + "/"
	files := map[string]string{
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
	for name, body := range sampleV2BatFiles() {
		files[prefix+name] = body
	}
	return files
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
	writeBatFilesToDir(t, zapDir, sampleV2BatFiles())

	cat := LoadManifestFromDir(zapDir)
	for _, id := range cat.IDs() {
		args, err := BuildWinwsArgs(cat, zapDir, id,
			enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_RTMP_SAFE,
			enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_LIST,
		)
		if err != nil {
			t.Fatalf("BuildWinwsArgs(%s): %v", id, err)
		}
		joined := strings.Join(args, " ")
		if !strings.Contains(joined, "--wf-tcp-out=") || !strings.Contains(joined, "--wf-udp-out=") {
			t.Fatalf("strategy %s missing winws2 --wf-*-out flags: %v", id, args)
		}
		if !strings.Contains(joined, "--lua-init=@") || !strings.Contains(joined, "--lua-desync=") {
			t.Fatalf("strategy %s missing lua-init/lua-desync flags: %v", id, args)
		}
		if strings.Contains(joined, "--dpi-desync") {
			t.Fatalf("strategy %s leaked v1 --dpi-desync flag in winws2 mode: %v", id, args)
		}
		if !strings.Contains(joined, GameFilterRTMPSafeRange) {
			t.Fatalf("strategy %s missing RTMP-safe GameFilter range: %v", id, args)
		}
		if !strings.Contains(joined, "--ipset="+filepath.Join(zapDir, "lists", "ipset-all.txt")) {
			t.Fatalf("strategy %s missing --ipset in LIST mode: %v", id, args)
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
	altSpec, ok := cat.Lookup("general-alt")
	if !ok || len(altSpec.LuaDesyncArgs) != 0 {
		t.Fatalf("expected all malicious LuaDesyncArgs stripped without static fallback, got %+v", altSpec)
	}

	customSpec, ok := cat.Lookup("custom-v2")
	if !ok || !slices.Equal(customSpec.LuaDesyncArgs, []string{"--payload=tls_client_hello", "--lua-desync=multisplit:pos=1"}) {
		t.Fatalf("expected filtered safe LuaDesyncArgs, got %+v", customSpec)
	}

	args, err := BuildWinwsArgs(cat, zapDir, "custom-v2",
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
	writeBatFilesToDir(t, zapretDir, sampleV2BatFiles())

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

func TestBuildHybridTunRawFilter(t *testing.T) {
	cases := []struct {
		name string
		cidr string
		want string
	}{
		{
			name: "default_tun_slash_30",
			cidr: "172.19.0.1/30",
			want: "(!ip or ip.SrcAddr < 172.19.0.0 or ip.SrcAddr > 172.19.0.3)",
		},
		{
			name: "custom_slash_24",
			cidr: "10.8.0.5/24",
			want: "(!ip or ip.SrcAddr < 10.8.0.0 or ip.SrcAddr > 10.8.0.255)",
		},
		{
			name: "ipv4_slash_32",
			cidr: "172.19.0.1/32",
			want: "(!ip or ip.SrcAddr != 172.19.0.1)",
		},
		{
			name: "bare_ipv4",
			cidr: "172.19.0.1",
			want: "(!ip or ip.SrcAddr != 172.19.0.1)",
		},
		{
			name: "ipv4_mapped_ipv6",
			cidr: "::ffff:172.19.0.1",
			want: "(!ip or ip.SrcAddr != 172.19.0.1)",
		},
		{
			name: "ipv6_slash_64",
			cidr: "fd00:10::1/64",
			want: "(!ipv6 or ipv6.SrcAddr < fd00:10:: or ipv6.SrcAddr > fd00:10::ffff:ffff:ffff:ffff)",
		},
		{
			name: "ipv6_slash_128",
			cidr: "fd00:10::1/128",
			want: "(!ipv6 or ipv6.SrcAddr != fd00:10::1)",
		},
		{
			name: "empty",
			cidr: "   ",
			want: "",
		},
		{
			name: "injection_rejected",
			cidr: "172.19.0.1/30; whoami",
			want: "",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := BuildHybridTunRawFilter(tc.cidr)
			if got != tc.want {
				t.Fatalf("BuildHybridTunRawFilter(%q) = %q, want %q", tc.cidr, got, tc.want)
			}
			// WinDivert rejects parenthesized negation ("!(...)" / "not (...)") with error 87.
			if strings.Contains(got, "!(") || strings.Contains(got, "not (") {
				t.Fatalf("BuildHybridTunRawFilter(%q) emitted unsupported parenthesized negation: %q", tc.cidr, got)
			}
		})
	}
}

func TestBuildHybridTunRawFilterCompilesWithWinDivertDLL(t *testing.T) {
	const dllPath = `C:\ProgramData\Gungnir VPN\zapret\bin\WinDivert.dll`
	if _, err := os.Stat(dllPath); err != nil {
		t.Skipf("WinDivert.dll not installed at %s: %v", dllPath, err)
	}
	dll := syscall.NewLazyDLL(dllPath)
	compileProc := dll.NewProc("WinDivertHelperCompileFilter")
	if err := compileProc.Find(); err != nil {
		t.Skipf("WinDivertHelperCompileFilter unavailable: %v", err)
	}

	cidrs := []string{
		"172.19.0.1/30",
		"10.8.0.5/24",
		"172.19.0.1/32",
		"172.19.0.1",
		"::ffff:172.19.0.1",
		"fd00:10::1/64",
		"fd00:10::1/128",
	}
	for _, cidr := range cidrs {
		raw := BuildHybridTunRawFilter(cidr)
		if raw == "" {
			t.Fatalf("BuildHybridTunRawFilter(%q) returned empty", cidr)
		}
		fullExpr := "(outbound and ((ip and tcp) or (ipv6 and tcp))) and " + raw
		buf := append([]byte(fullExpr), 0)
		var errPtr uintptr
		var errPos uint32
		r1, _, callErr := compileProc.Call(
			uintptr(unsafe.Pointer(&buf[0])),
			0,
			0,
			0,
			uintptr(unsafe.Pointer(&errPtr)),
			uintptr(unsafe.Pointer(&errPos)),
		)
		runtime.KeepAlive(buf)
		if r1 == 0 {
			t.Fatalf("WinDivertHelperCompileFilter rejected %q (pos=%d, callErr=%v)", fullExpr, errPos, callErr)
		}
	}

	// Also verify the exact filter emitted by installed winws2.exe (--wf-save) compiles cleanly.
	const winws2Path = `C:\ProgramData\Gungnir VPN\zapret\bin\winws2.exe`
	const installedZapretDir = `C:\ProgramData\Gungnir VPN\zapret`
	if _, err := os.Stat(winws2Path); err == nil {
		args, err := BuildWinws2ArgsWithOptions(
			LoadManifestFromDir(installedZapretDir),
			installedZapretDir,
			DefaultStrategyID,
			enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_RTMP_SAFE,
			enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_LIST,
			WinwsArgsOptions{HybridTunCIDR: "172.19.0.1/30"},
		)
		if err != nil {
			t.Fatalf("BuildWinws2ArgsWithOptions: %v", err)
		}
		savedFilter := filepath.Join(t.TempDir(), "wf.txt")
		args = append(args, "--wf-save="+savedFilter)
		cmd := exec.Command(winws2Path, args...)
		cmd.Dir = filepath.Dir(winws2Path)
		if out, err := cmd.CombinedOutput(); err != nil {
			if errors.Is(err, windows.ERROR_ELEVATION_REQUIRED) || strings.Contains(strings.ToLower(err.Error()), "requires elevation") {
				t.Skip("winws2 requires elevation")
			}
			t.Fatalf("winws2 --wf-save failed: %v\n%s", err, string(out))
		}
		rawBytes, err := os.ReadFile(savedFilter)
		if err != nil {
			t.Fatalf("read saved winws2 filter: %v", err)
		}
		savedExpr := strings.TrimSpace(string(rawBytes))
		buf := append([]byte(savedExpr), 0)
		var errPtr uintptr
		var errPos uint32
		r1, _, callErr := compileProc.Call(
			uintptr(unsafe.Pointer(&buf[0])),
			0,
			0,
			0,
			uintptr(unsafe.Pointer(&errPtr)),
			uintptr(unsafe.Pointer(&errPos)),
		)
		runtime.KeepAlive(buf)
		if r1 == 0 {
			t.Fatalf("WinDivertHelperCompileFilter rejected winws2 --wf-save output %q (pos=%d, callErr=%v)", savedExpr, errPos, callErr)
		}
	}
}

func TestBuildWinwsArgsWithOptionsHybridExcludesTunSubnet(t *testing.T) {
	zapDir := t.TempDir()
	binDir := filepath.Join(zapDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	if err := os.WriteFile(filepath.Join(binDir, "winws2.exe"), []byte("MZ-v2"), 0o755); err != nil {
		t.Fatalf("write winws2.exe: %v", err)
	}
	writeBatFilesToDir(t, zapDir, sampleV2BatFiles())

	cat := LoadManifestFromDir(zapDir)
	hybridArgs, err := BuildWinwsArgsWithOptions(
		cat,
		zapDir,
		"general-alt",
		enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_RTMP_SAFE,
		enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_OFF,
		WinwsArgsOptions{HybridTunCIDR: "172.19.0.1/30"},
	)
	if err != nil {
		t.Fatalf("BuildWinwsArgsWithOptions(Hybrid): %v", err)
	}

	wantFilter := "--wf-raw-filter=(!ip or ip.SrcAddr < 172.19.0.0 or ip.SrcAddr > 172.19.0.3)"
	filterIdx := slices.Index(hybridArgs, wantFilter)
	if filterIdx < 0 {
		t.Fatalf("expected %q in hybrid winws2 args: %v", wantFilter, hybridArgs)
	}
	udpIdx := -1
	for i, a := range hybridArgs {
		if strings.HasPrefix(a, "--wf-udp-out=") {
			udpIdx = i
			break
		}
	}
	if udpIdx < 0 || filterIdx != udpIdx+1 {
		t.Fatalf("expected --wf-raw-filter immediately after --wf-udp-out (udpIdx=%d, filterIdx=%d)", udpIdx, filterIdx)
	}

	zapretArgs, err := BuildWinwsArgsWithOptions(
		cat,
		zapDir,
		"general-alt",
		enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_RTMP_SAFE,
		enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_OFF,
		WinwsArgsOptions{},
	)
	if err != nil {
		t.Fatalf("BuildWinwsArgsWithOptions(Zapret): %v", err)
	}
	for _, a := range zapretArgs {
		if strings.HasPrefix(a, "--wf-raw-filter=") {
			t.Fatalf("unexpected --wf-raw-filter in non-Hybrid args: %v", zapretArgs)
		}
	}
}

func TestManagerHybridTunFilterPreservedAcrossRestartsAndClearedOnModeChangeOrStop(t *testing.T) {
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
	if err := os.WriteFile(filepath.Join(binDir, "winws2.exe"), []byte("MZ-dummy-v2"), 0o755); err != nil {
		t.Fatalf("write dummy winws2.exe: %v", err)
	}
	writeBatFilesToDir(t, zapretDir, sampleV2BatFiles())

	helperCmd := filepath.Join(tmp, "winws2_helper.cmd")
	if err := os.WriteFile(helperCmd, []byte("@echo off\r\nping -n 30 127.0.0.1 >nul\r\n"), 0o755); err != nil {
		t.Fatalf("write helper cmd: %v", err)
	}

	mgr, err := NewManager(Config{
		DataDir:        filepath.Join(tmp, "data"),
		ZapretDir:      zapretDir,
		ExecutablePath: helperCmd,
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer func() { _ = mgr.Close() }()

	customPatch := &patcher.PatchResult{
		Config: map[string]any{
			"inbounds": []any{
				map[string]any{
					"tag":      "tun",
					"protocol": "tun",
					"settings": map[string]any{
						"gateway": []any{"10.19.0.1/30"},
					},
				},
			},
		},
		ConfigJSON: []byte(`{"outbounds":[{"tag":"proxy","protocol":"vless","settings":{"vnext":[{"address":"203.0.113.55","port":443}]}}]}`),
	}

	if err := mgr.StartForMode(context.Background(), enginev1.ConnectionMode_CONNECTION_MODE_HYBRID, customPatch); err != nil {
		t.Fatalf("StartForMode(HYBRID): %v", err)
	}
	wantCustomFilter := "--wf-raw-filter=(!ip or ip.SrcAddr < 10.19.0.0 or ip.SrcAddr > 10.19.0.3)"
	if !slices.Contains(mgr.LastArgs(), wantCustomFilter) {
		t.Fatalf("expected %q in Hybrid LastArgs, got %v", wantCustomFilter, mgr.LastArgs())
	}

	// Strategy change while Hybrid is active must preserve the Hybrid TUN filter.
	if _, err := mgr.SetConfig(context.Background(), &enginev1.SetZapretConfigRequest{
		StrategyId: "general-alt2",
	}); err != nil {
		t.Fatalf("SetConfig(general-alt2): %v", err)
	}
	if !slices.Contains(mgr.LastArgs(), wantCustomFilter) {
		t.Fatalf("expected %q preserved after SetConfig restart, got %v", wantCustomFilter, mgr.LastArgs())
	}

	// User list update while Hybrid is active must preserve the Hybrid TUN filter.
	if _, err := mgr.WriteUserList(context.Background(), []string{"discord.com"}); err != nil {
		t.Fatalf("WriteUserList: %v", err)
	}
	if !slices.Contains(mgr.LastArgs(), wantCustomFilter) {
		t.Fatalf("expected %q preserved after WriteUserList restart, got %v", wantCustomFilter, mgr.LastArgs())
	}

	// Switching from Hybrid to Zapret must restart without --wf-raw-filter.
	if err := mgr.StartForMode(context.Background(), enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil); err != nil {
		t.Fatalf("StartForMode(ZAPRET): %v", err)
	}
	for _, a := range mgr.LastArgs() {
		if strings.HasPrefix(a, "--wf-raw-filter=") {
			t.Fatalf("unexpected --wf-raw-filter after switching to ZAPRET: %v", mgr.LastArgs())
		}
	}

	// Hybrid start with nil patch must fall back to DefaultTunGateway (172.19.0.1/30).
	if err := mgr.StartForMode(context.Background(), enginev1.ConnectionMode_CONNECTION_MODE_HYBRID, nil); err != nil {
		t.Fatalf("StartForMode(HYBRID, nil): %v", err)
	}
	wantDefaultFilter := "--wf-raw-filter=(!ip or ip.SrcAddr < 172.19.0.0 or ip.SrcAddr > 172.19.0.3)"
	if !slices.Contains(mgr.LastArgs(), wantDefaultFilter) {
		t.Fatalf("expected default %q in Hybrid LastArgs, got %v", wantDefaultFilter, mgr.LastArgs())
	}

	// Stop clears Hybrid TUN state so subsequent standalone start omits --wf-raw-filter.
	if err := mgr.Stop(context.Background()); err != nil {
		t.Fatalf("Stop: %v", err)
	}
	mgr.mu.Lock()
	gotHybridCIDR := mgr.hybridTunCIDR
	mgr.mu.Unlock()
	if gotHybridCIDR != "" {
		t.Fatalf("expected hybridTunCIDR cleared after Stop, got %q", gotHybridCIDR)
	}
}
