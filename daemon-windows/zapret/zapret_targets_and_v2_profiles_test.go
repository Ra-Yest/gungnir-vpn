//go:build windows

package zapret

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/runner"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
)

func TestHelperWinwsStayAliveForTargetsProbe(t *testing.T) {
	if os.Getenv("GO_WANT_WINWS_ALIVE_HELPER") != "1" {
		return
	}
	time.Sleep(30 * time.Second)
}

func TestLoadProbeTargetsParsesTargetsTxtAndSkipsPingAndInsecure(t *testing.T) {
	// Missing zapret dir falls back to built-in YouTube + Discord HTTPS targets.
	fallback := LoadProbeTargets(t.TempDir())
	if len(fallback) < 4 {
		t.Fatalf("expected fallback probe targets, got %d", len(fallback))
	}
	var fbYT, fbDiscord int
	for _, tgt := range fallback {
		switch tgt.Category {
		case "youtube":
			fbYT++
		case "discord":
			fbDiscord++
		}
	}
	if fbYT == 0 || fbDiscord == 0 {
		t.Fatalf("fallback must include both youtube and discord targets, got yt=%d discord=%d", fbYT, fbDiscord)
	}

	dir := t.TempDir()
	utilsDir := filepath.Join(dir, "utils")
	if err := os.MkdirAll(utilsDir, 0o755); err != nil {
		t.Fatalf("mkdir utils: %v", err)
	}
	content := `# Zapret targets
DiscordMain = "https://discord.com"
DiscordCDN = "https://cdn.discordapp.com"
YouTubeWeb = "https://www.youtube.com"
YouTubeVideo = "https://redirector.googlevideo.com"
CloudflareDNS = "PING:1.1.1.1"
InsecureHttp = "http://www.youtube.com"
CloudflareWeb = "https://www.cloudflare.com"
`
	if err := os.WriteFile(filepath.Join(utilsDir, "targets.txt"), []byte(content), 0o600); err != nil {
		t.Fatalf("write targets.txt: %v", err)
	}

	parsed := LoadProbeTargets(dir)
	if len(parsed) != 4 {
		t.Fatalf("expected 4 YouTube/Discord HTTPS targets, got %d: %#v", len(parsed), parsed)
	}
	for _, tgt := range parsed {
		if strings.HasPrefix(tgt.URL, "http://") || strings.Contains(tgt.URL, "cloudflare.com") {
			t.Fatalf("unexpected target included: %#v", tgt)
		}
	}
}

func TestPhysicalTargetsProberRequiresBothYouTubeAndDiscordAndEnforcesFreshTLS(t *testing.T) {
	var ytMode atomic.Int32 // 0=ok, 1=http 503, 2=header reset
	var tlsHandshakes atomic.Int32

	ytSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead {
			http.Error(w, "expected HEAD", http.StatusMethodNotAllowed)
			return
		}
		switch ytMode.Load() {
		case 1:
			w.WriteHeader(http.StatusServiceUnavailable)
		case 2:
			if hj, ok := w.(http.Hijacker); ok {
				conn, _, err := hj.Hijack()
				if err == nil {
					_ = conn.Close()
				}
			}
		default:
			w.WriteHeader(http.StatusOK)
		}
	}))
	defer ytSrv.Close()

	discordSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead {
			http.Error(w, "expected HEAD", http.StatusMethodNotAllowed)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer discordSrv.Close()

	var discordFail atomic.Bool
	discordSrv2 := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead {
			http.Error(w, "expected HEAD", http.StatusMethodNotAllowed)
			return
		}
		if discordFail.Load() {
			w.WriteHeader(http.StatusBadGateway)
			return
		}
		w.WriteHeader(http.StatusOK)
	}))
	defer discordSrv2.Close()

	dialer := &net.Dialer{Timeout: 2 * time.Second}
	prober := NewPhysicalTargetsProber(TargetsProberConfig{
		Targets: []ProbeTarget{
			{Name: "YouTubeWeb", URL: ytSrv.URL, Category: "youtube"},
			{Name: "DiscordMain", URL: discordSrv.URL, Category: "discord"},
			{Name: "DiscordCDN", URL: discordSrv2.URL, Category: "discord"},
		},
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			tlsHandshakes.Add(1)
			return dialer.DialContext(ctx, network, addr)
		},
		TLSConfig:         &tls.Config{InsecureSkipVerify: true},
		RequestTimeout:    2 * time.Second,
		SkipInterfaceBind: true,
	})

	// Case 1: Both YouTube and Discord pass -> Passed=true, Score=3, fresh dial per target.
	res, err := prober.ProbeTargets(context.Background(), "")
	if err != nil {
		t.Fatalf("ProbeTargets ok case error: %v", err)
	}
	if !res.Passed || res.Score != 3 {
		t.Fatalf("expected Passed=true Score=3, got %#v", res)
	}
	if got := tlsHandshakes.Load(); got != 3 {
		t.Fatalf("expected 3 fresh dials, got %d", got)
	}

	// Case 2: Second pass still creates 3 fresh connections (DisableKeepAlives=true).
	_, err = prober.ProbeTargets(context.Background(), "")
	if err != nil {
		t.Fatalf("second ProbeTargets error: %v", err)
	}
	if got := tlsHandshakes.Load(); got != 6 {
		t.Fatalf("expected 6 total fresh dials across 2 steps, got %d", got)
	}

	// Case 3: YouTube returns 503 while Discord succeeds -> MUST FAIL!
	ytMode.Store(1)
	res, err = prober.ProbeTargets(context.Background(), "")
	if err != nil {
		t.Fatalf("ProbeTargets yt failure error: %v", err)
	}
	if res.Passed {
		t.Fatalf("expected Passed=false when YouTube fails even though Discord passed, got %#v", res)
	}

	// Case 4: YouTube drops TCP before response headers -> MUST FAIL!
	ytMode.Store(2)
	res, err = prober.ProbeTargets(context.Background(), "")
	if err != nil {
		t.Fatalf("ProbeTargets yt reset error: %v", err)
	}
	if res.Passed {
		t.Fatalf("expected Passed=false on YouTube header reset, got %#v", res)
	}

	// Case 5: YouTube recovers, one of two Discord targets fails -> passes with Score=2
	// and still includes the failed target in Detail.
	ytMode.Store(0)
	discordFail.Store(true)
	res, err = prober.ProbeTargets(context.Background(), "")
	if err != nil {
		t.Fatalf("ProbeTargets partial discord error: %v", err)
	}
	if !res.Passed || res.Score != 2 {
		t.Fatalf("expected Passed=true Score=2 when YT and 1 Discord pass, got %#v", res)
	}
	if !strings.Contains(res.Detail, "DiscordCDN") || !strings.Contains(res.Detail, "HTTP 502") {
		t.Fatalf("expected failed target DiscordCDN (HTTP 502) in Detail, got %q", res.Detail)
	}
}

func TestPhysicalTargetsProberUsesHeadNoRedirectsHTTP11AndReportsFailedHosts(t *testing.T) {
	var redirectTargetHits atomic.Int32
	redirectDest := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		redirectTargetHits.Add(1)
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer redirectDest.Close()

	var methods [3]atomic.Value
	var protos [3]atomic.Value

	ytShortSrv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods[0].Store(r.Method)
		protos[0].Store(r.ProtoMajor)
		w.Header().Set("Location", redirectDest.URL+"/watch?v=123")
		w.WriteHeader(http.StatusFound)
	}))
	ytShortSrv.EnableHTTP2 = true
	ytShortSrv.StartTLS()
	defer ytShortSrv.Close()

	ytRedirectSrv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods[1].Store(r.Method)
		protos[1].Store(r.ProtoMajor)
		w.Header().Set("Location", redirectDest.URL+"/videoplayback")
		w.WriteHeader(http.StatusFound)
	}))
	ytRedirectSrv.EnableHTTP2 = true
	ytRedirectSrv.StartTLS()
	defer ytRedirectSrv.Close()

	discordSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		methods[2].Store(r.Method)
		protos[2].Store(r.ProtoMajor)
		w.WriteHeader(http.StatusNotFound)
	}))
	defer discordSrv.Close()

	failingSrv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer failingSrv.Close()

	prober := NewPhysicalTargetsProber(TargetsProberConfig{
		Targets: []ProbeTarget{
			{Name: "YouTubeShort", URL: ytShortSrv.URL, Category: "youtube"},
			{Name: "YouTubeVideoRedirect", URL: ytRedirectSrv.URL, Category: "youtube"},
			{Name: "YouTubeFailing", URL: failingSrv.URL, Category: "youtube"},
			{Name: "DiscordMain", URL: discordSrv.URL, Category: "discord"},
		},
		TLSConfig:         &tls.Config{InsecureSkipVerify: true},
		RequestTimeout:    2 * time.Second,
		SkipInterfaceBind: true,
	})

	res, err := prober.ProbeTargets(context.Background(), "")
	if err != nil {
		t.Fatalf("ProbeTargets error: %v", err)
	}
	if !res.Passed || res.Score != 3 {
		t.Fatalf("expected Passed=true Score=3 (302+302+404 pass, 502 fails), got %#v", res)
	}
	if redirectTargetHits.Load() != 0 {
		t.Fatalf("expected redirects NOT to be followed, got %d hits on redirect target", redirectTargetHits.Load())
	}
	for i := range 3 {
		if got, _ := methods[i].Load().(string); got != http.MethodHead {
			t.Fatalf("target %d method = %q, want HEAD", i, got)
		}
		if got, _ := protos[i].Load().(int); got != 1 {
			t.Fatalf("target %d HTTP ProtoMajor = %d, want 1 (HTTP/1.1)", i, got)
		}
	}
	if !strings.Contains(res.Detail, "YouTubeFailing") || !strings.Contains(res.Detail, "HTTP 502") {
		t.Fatalf("expected failed host YouTubeFailing in Detail, got %q", res.Detail)
	}
}

func TestAutoProbeUsesTargetsProberAndPrefersHighestScoreOverFastPartialPass(t *testing.T) {
	tmp := t.TempDir()
	zapretDir := filepath.Join(tmp, "zapret")
	binDir := filepath.Join(zapretDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	allV2 := sampleV2BatFiles()
	writeBatFilesToDir(t, zapretDir, map[string]string{
		"general.bat":       allV2["general.bat"],
		"general (ALT9).bat": allV2["general (ALT9).bat"],
	})
	if err := os.WriteFile(filepath.Join(binDir, "winws2.exe"), []byte("MZ-v2"), 0o755); err != nil {
		t.Fatalf("write winws2.exe: %v", err)
	}
	manifest := map[string]any{
		"strategies": []map[string]any{
			{"id": "general", "display_name": "General", "description": "first"},
			{"id": "general-alt9", "display_name": "ALT9", "description": "best"},
		},
	}
	rawManifest, err := json.Marshal(manifest)
	if err != nil {
		t.Fatalf("marshal manifest: %v", err)
	}
	if err := os.WriteFile(filepath.Join(zapretDir, "manifest.json"), rawManifest, 0o600); err != nil {
		t.Fatalf("write manifest: %v", err)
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

	bus := rpc.NewEventBus(16, time.Now)
	sub, _, _ := bus.Subscribe(0, 128)
	defer bus.Unsubscribe(sub)

	var currentStrat atomic.Value
	currentStrat.Store("")

	t.Setenv("GO_WANT_WINWS_ALIVE_HELPER", "1")
	mgr, err := NewManager(Config{
		DataDir:            filepath.Join(tmp, "data"),
		ZapretDir:          zapretDir,
		ExecutablePath:     exe,
		Job:                job,
		Bus:                bus,
		StartupGracePeriod: 50 * time.Millisecond,
		ProbeSettleDelay:   -1,
		ArgsBuilder: func(dir, strat string, gf enginev1.ZapretGameFilterMode, im enginev1.ZapretIpsetMode) ([]string, error) {
			if _, bErr := BuildWinwsArgs(nil, dir, strat, gf, im); bErr != nil {
				return nil, bErr
			}
			currentStrat.Store(strat)
			return []string{"-test.run=^TestHelperWinwsStayAliveForTargetsProbe$"}, nil
		},
		TargetsProber: TargetsProberFunc(func(_ context.Context, _ string) (StrategyProbeResult, error) {
			strat, _ := currentStrat.Load().(string)
			if strat == "general" {
				return StrategyProbeResult{Passed: true, Score: 2, LatencyMs: 40, Detail: "yt 1/4, discord 1/4"}, nil
			}
			return StrategyProbeResult{Passed: true, Score: 8, LatencyMs: 180, Detail: "yt 4/4, discord 4/4"}, nil
		}),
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
				if st.GetActiveStrategyId() != "general-alt9" {
					t.Fatalf("expected highest-score strategy general-alt9, got %q", st.GetActiveStrategyId())
				}
				return
			}
			continue
		}
		select {
		case <-deadline:
			t.Fatal("timed out waiting for StartAutoProbe completion")
		default:
			time.Sleep(10 * time.Millisecond)
		}
	}
}

func TestBuildWinws2ArgsEmitsYoutubeWSGooglevideoQuicUpgradeAndSanitizesManifest(t *testing.T) {
	dir := t.TempDir()
	binDir := filepath.Join(dir, "bin")
	listsDir := filepath.Join(dir, "lists")
	luaDir := filepath.Join(dir, "lua")
	for _, d := range []string{binDir, listsDir, luaDir} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	if err := os.WriteFile(filepath.Join(binDir, "winws2.exe"), []byte("MZ-v2"), 0o755); err != nil {
		t.Fatalf("write winws2.exe: %v", err)
	}
	for _, luaFile := range []string{
		"blobs.lua", "zapret-lib.lua", "zapret-antidpi.lua",
		"wssize-compensate.lua", "wssize-retry.lua", "quic-upgrade.lua",
	} {
		if err := os.WriteFile(filepath.Join(luaDir, luaFile), []byte("-- stub\n"), 0o600); err != nil {
			t.Fatalf("write lua/%s: %v", luaFile, err)
		}
	}
	writeBatFilesToDir(t, dir, sampleV2BatFiles())
	for _, listFile := range []string{
		"list-general.txt", "list-exclude.txt", "list-google.txt", "ipset-all.txt", "ipset-exclude.txt",
	} {
		if err := os.WriteFile(filepath.Join(listsDir, listFile), []byte("youtube.com\n"), 0o600); err != nil {
			t.Fatalf("write lists/%s: %v", listFile, err)
		}
	}

	// Verify Flowseal v2 list-google + Googlevideo + quic-upgrade for general-alt13,
	// and ensure GooglevideoWS does NOT intercept googlevideo.com ahead of strategy profiles.
	args, err := BuildWinwsArgs(nil, dir, "general-alt13", enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_OFF, enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_OFF)
	if err != nil {
		t.Fatalf("BuildWinwsArgs(general-alt13): %v", err)
	}
	joined := strings.Join(args, " ")
	for _, want := range []string{
		"quic-upgrade.lua",
		"--lua-desync=quic_upgrade",
		"--hostlist=" + filepath.Join(listsDir, "list-google.txt"),
		"--hostlist-domains=googlevideo.com",
		"--lua-desync=multisplit:pos=1,sld+2,midsld+2,endhost-3:seqovl=717:seqovl_pattern=tls_google2:ip_id=zero",
		"--lua-desync=hostfakesplit:host=www.google.com:midhost=midsld-1:tcp_ts=-600000:ip_id=zero:repeats=4",
	} {
		if !strings.Contains(joined, want) {
			t.Fatalf("expected %q in winws2 args, got:\n%s", want, joined)
		}
	}
	for _, forbidden := range []string{"--name=GooglevideoWS", "wssize_first_retry"} {
		if strings.Contains(joined, forbidden) {
			t.Fatalf("did not expect %q to override GooglevideoLuaDesyncArgs, got:\n%s", forbidden, joined)
		}
	}

	// Verify distinct per-strategy YouTube profile between general and general-alt9,
	// and neither is overridden by GooglevideoWS when list-google.txt is present.
	argsGen, err := BuildWinwsArgs(nil, dir, "general", enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_OFF, enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_OFF)
	if err != nil {
		t.Fatalf("BuildWinwsArgs(general): %v", err)
	}
	joinedGen := strings.Join(argsGen, " ")
	if strings.Contains(joinedGen, "--name=GooglevideoWS") || strings.Contains(joinedGen, "wssize_first_retry") {
		t.Fatalf("did not expect GooglevideoWS to override general YoutubeLuaDesyncArgs, got:\n%s", joinedGen)
	}
	if !slices.Contains(argsGen, "--lua-desync=multisplit:pos=1:seqovl=681:seqovl_pattern=tls_google:ip_id=zero") {
		t.Fatalf("expected general YoutubeLuaDesyncArgs in args, got: %v", argsGen)
	}
	argsAlt9, err := BuildWinwsArgs(nil, dir, "general-alt9", enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_OFF, enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_OFF)
	if err != nil {
		t.Fatalf("BuildWinwsArgs(general-alt9): %v", err)
	}
	if !slices.Contains(argsAlt9, "--lua-desync=hostfakesplit:host=www.google.com:tcp_ts=-600000:ip_id=zero:repeats=4") ||
		!slices.Contains(argsAlt9, "--lua-desync=multidisorder:pos=1,sld+2,midsld+2,endhost-3:ip_id=zero") {
		t.Fatalf("expected ALT9 YouTube hostfakesplit + Googlevideo multidisorder profile, got: %v", argsAlt9)
	}
	if strings.Contains(strings.Join(argsAlt9, " "), "--name=GooglevideoWS") {
		t.Fatalf("did not expect GooglevideoWS to override ALT9 GooglevideoLuaDesyncArgs, got: %v", argsAlt9)
	}
	if slices.Equal(argsGen, argsAlt9) {
		t.Fatalf("expected general and general-alt9 to produce distinct YouTube profiles")
	}

	// When list-google.txt is absent and strategy has no GooglevideoLuaDesyncArgs,
	// GooglevideoWS fallback (if Lua helpers exist) must appear after Discord Media
	// and use the strategy's YoutubeLuaDesyncArgs rather than hardcoded multidisorder.
	if err := os.Remove(filepath.Join(listsDir, "list-google.txt")); err != nil {
		t.Fatalf("remove list-google.txt: %v", err)
	}
	argsFallback, err := BuildWinws2ArgsWithOptions(nil, dir, "general", enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_OFF, enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_OFF, WinwsArgsOptions{})
	if err != nil {
		t.Fatalf("BuildWinws2ArgsWithOptions(fallback): %v", err)
	}
	wsIdx := slices.Index(argsFallback, "--name=GooglevideoWS")
	discordIdx := slices.Index(argsFallback, "--hostlist-domains=discord.media")
	if wsIdx < 0 || discordIdx < 0 || wsIdx < discordIdx {
		t.Fatalf("expected fallback GooglevideoWS after Discord Media (discordIdx=%d, wsIdx=%d): %v", discordIdx, wsIdx, argsFallback)
	}
	if !slices.Contains(argsFallback, "--lua-desync=multisplit:pos=1:seqovl=681:seqovl_pattern=tls_google:ip_id=zero") {
		t.Fatalf("expected fallback GooglevideoWS to use strategy YoutubeLuaDesyncArgs, got: %v", argsFallback)
	}

	// Verify LoadManifestFromDir filters unsafe tokens in custom profile fields.
	badManifest := map[string]any{
		"strategies": []map[string]any{
			{
				"id":           "general-alt9",
				"display_name": "ALT9",
				"youtube_lua_desync_args": []string{
					"--payload=tls_client_hello",
					"--bad-flag=rm -rf",
					"--lua-desync=multisplit:pos=1;calc.exe",
				},
			},
		},
	}
	raw, _ := json.Marshal(badManifest)
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), raw, 0o600); err != nil {
		t.Fatalf("write manifest.json: %v", err)
	}
	catalog := LoadManifestFromDir(dir)
	spec, ok := catalog.Lookup("general-alt9")
	if !ok {
		t.Fatal("expected general-alt9 in catalog")
	}
	for _, tok := range spec.YoutubeLuaDesyncArgs {
		if strings.Contains(tok, "rm -rf") || strings.Contains(tok, "calc.exe") || strings.Contains(tok, ";") {
			t.Fatalf("malicious token survived manifest filtering: %q", tok)
		}
	}
}

func TestLaunchBoundProcessSetsWorkingDirToZapretDirAndWarmupIs800ms(t *testing.T) {
	if defaultProbeWinwsWarmup != 800*time.Millisecond {
		t.Fatalf("defaultProbeWinwsWarmup = %v, want 800ms", defaultProbeWinwsWarmup)
	}

	tmp := t.TempDir()
	zapretDir := filepath.Join(tmp, "zapret")
	binDir := filepath.Join(zapretDir, "bin")
	if err := os.MkdirAll(binDir, 0o755); err != nil {
		t.Fatalf("mkdir bin: %v", err)
	}
	allV2 := sampleV2BatFiles()
	writeBatFilesToDir(t, zapretDir, map[string]string{
		"general.bat":       allV2["general.bat"],
		"general (ALT9).bat": allV2["general (ALT9).bat"],
	})

	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	job, err := runner.NewJobObject()
	if err != nil {
		t.Fatalf("NewJobObject: %v", err)
	}
	defer func() { _ = job.Close() }()

	t.Setenv("GO_WANT_WINWS_ALIVE_HELPER", "1")
	mgr, err := NewManager(Config{
		DataDir:        filepath.Join(tmp, "data"),
		ZapretDir:      zapretDir,
		ExecutablePath: exe,
		Job:            job,
	})
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	defer func() { _ = mgr.Close() }()

	cmd, ownedJob, _, err := mgr.launchBoundProcess(context.Background(), exe, []string{"-test.run=^TestHelperWinwsStayAliveForTargetsProbe$"})
	if err != nil {
		t.Fatalf("launchBoundProcess: %v", err)
	}
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		_ = cmd.Wait()
		if ownedJob != nil {
			_ = ownedJob.Close()
		}
	}()

	if cmd.Dir != zapretDir {
		t.Fatalf("launchBoundProcess cmd.Dir = %q, want %q (not bin subdir)", cmd.Dir, zapretDir)
	}
}
