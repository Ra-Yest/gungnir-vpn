//go:build windows

package runner

import (
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator/runnertest"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
	"golang.org/x/sys/windows"
)

// TestHelperProcess acts as a deterministic fake xray.exe child process when
// invoked with GO_WANT_HELPER_PROCESS=1.
func TestHelperProcess(t *testing.T) {
	if os.Getenv("GO_WANT_HELPER_PROCESS") != "1" {
		return
	}
	// Sleep until terminated or killed by Job Object / Stop / TriggerCrash.
	time.Sleep(60 * time.Second)
	os.Exit(0)
}

func helperArgsBuilder(cfg orchestrator.CoreStartConfig, configPath, errorFilePath string) []string {
	// Still validate canonical Xray args generation while executing TestHelperProcess.
	_ = BuildXrayArgs(cfg, configPath, errorFilePath)
	return []string{"-test.run=^TestHelperProcess$", "--", configPath, errorFilePath}
}

func TestProcRunnerCoreRunnerContract(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}

	runnertest.RunCoreRunnerContractTests(t, runnertest.Harness{
		NewRunner: func(t *testing.T) orchestrator.CoreRunner {
			return NewProcRunner(ProcRunnerConfig{
				ExecutablePath: exe,
				WorkDir:        t.TempDir(),
				ArgsBuilder:    helperArgsBuilder,
				StopTimeout:    3 * time.Second,
			})
		},
		ValidConfig: func(_ *testing.T, errorFilePath string) orchestrator.CoreStartConfig {
			return orchestrator.CoreStartConfig{
				ConfigJSON:    `{"log":{"loglevel":"warning"},"inbounds":[],"outbounds":[{"tag":"direct","protocol":"freedom"}]}`,
				ErrorFilePath: errorFilePath,
				Env: map[string]string{
					"GO_WANT_HELPER_PROCESS": "1",
				},
			}
		},
		TriggerCrash: func(t *testing.T, r orchestrator.CoreRunner, errorFilePath string, errorMsg string) {
			t.Helper()
			pr, ok := r.(*ProcRunner)
			if !ok {
				t.Fatalf("expected *ProcRunner, got %T", r)
			}
			if err := os.WriteFile(errorFilePath, []byte(errorMsg), 0o600); err != nil {
				t.Fatalf("write crash error-file: %v", err)
			}
			pid := pr.LastPID()
			if pid <= 0 {
				t.Fatal("expected active child PID")
			}
			proc, err := os.FindProcess(pid)
			if err != nil {
				t.Fatalf("FindProcess(%d): %v", pid, err)
			}
			if err := proc.Kill(); err != nil {
				t.Fatalf("Kill(%d): %v", pid, err)
			}
		},
	})
}

func TestBuildXrayArgsSetDNSAndErrorFile(t *testing.T) {
	t.Run("DefaultSetDNSFalseWithEquals", func(t *testing.T) {
		patched, err := patcher.New(nil).Patch([]byte(`{"dns":{"servers":["localhost"]},"outbounds":[{"tag":"proxy","protocol":"socks","settings":{"servers":[{"address":"192.0.2.1","port":8888}]}}]}`), patcher.PatchOptions{
			TransportMode: enginev1.TransportMode_TRANSPORT_MODE_SYSTEM_PROXY,
		})
		if err != nil {
			t.Fatal(err)
		}
		args := BuildXrayArgs(orchestrator.CoreStartConfig{
			RequireSystemDNSFallback: patched.RequireSystemDNSFallback,
			DNSListenAddr:            "127.0.0.1:1053",
			InterfaceName:            "Ethernet",
		}, `C:\temp\cfg.json`, `C:\temp\err.log`)

		if !slices.Contains(args, "-set-dns=false") {
			t.Fatalf("expected -set-dns=false in args, got %v", args)
		}
		if slices.Contains(args, "-set-dns=true") {
			t.Fatalf("unexpected -set-dns=true in args: %v", args)
		}
		if !slices.Contains(args, "-error-file") || !slices.Contains(args, `C:\temp\err.log`) {
			t.Fatalf("expected -error-file flag in args, got %v", args)
		}
		if !slices.Contains(args, "-dns") || !slices.Contains(args, "127.0.0.1:1053") {
			t.Fatalf("expected -dns flag in args, got %v", args)
		}
		if !slices.Contains(args, "-interface") || !slices.Contains(args, "Ethernet") {
			t.Fatalf("expected -interface flag in args, got %v", args)
		}
	})

	t.Run("FallbackSetDNSTrueWithEquals", func(t *testing.T) {
		args := BuildXrayArgs(orchestrator.CoreStartConfig{
			RequireSystemDNSFallback: true,
		}, `C:\temp\cfg.json`, `C:\temp\err.log`)

		if !slices.Contains(args, "-set-dns=true") {
			t.Fatalf("expected -set-dns=true in args, got %v", args)
		}
		if slices.Contains(args, "-set-dns=false") {
			t.Fatalf("unexpected -set-dns=false in args: %v", args)
		}
	})
}

func TestProcRunnerPreCreatesErrorFile(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}
	errFile := filepath.Join(t.TempDir(), "nested", "xray-error.log")
	pr := NewProcRunner(ProcRunnerConfig{
		ExecutablePath: exe,
		WorkDir:        t.TempDir(),
		ArgsBuilder:    helperArgsBuilder,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	err = pr.Start(ctx, orchestrator.CoreStartConfig{
		ConfigJSON:    `{"outbounds":[]}`,
		ErrorFilePath: errFile,
		Env:           map[string]string{"GO_WANT_HELPER_PROCESS": "1"},
	})
	if err != nil {
		t.Fatalf("Start failed: %v", err)
	}
	defer func() { _ = pr.Stop(ctx) }()

	info, statErr := os.Stat(errFile)
	if statErr != nil {
		t.Fatalf("expected -error-file to be pre-created before spawn: %v", statErr)
	}
	if info.IsDir() {
		t.Fatalf("expected regular file at %s", errFile)
	}
}

func TestJobObjectKillOnCloseTerminatesChild(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}

	job, err := NewJobObject()
	if err != nil {
		t.Fatalf("NewJobObject: %v", err)
	}
	defer func() { _ = job.Close() }()

	cmd := exec.Command(exe, "-test.run=^TestHelperProcess$")
	cmd.Env = append(os.Environ(), "GO_WANT_HELPER_PROCESS=1")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if err := cmd.Start(); err != nil {
		t.Fatalf("start helper child: %v", err)
	}

	if err := job.AssignPID(cmd.Process.Pid); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		t.Fatalf("AssignPID: %v", err)
	}

	// Closing the Job Object handle MUST terminate the attached child process.
	if err := job.Close(); err != nil {
		t.Fatalf("job.Close: %v", err)
	}
	// Second Close is idempotent.
	if err := job.Close(); err != nil {
		t.Fatalf("second job.Close: %v", err)
	}
	if !job.IsClosed() {
		t.Fatal("expected job.IsClosed() == true")
	}

	done := make(chan error, 1)
	go func() {
		done <- cmd.Wait()
	}()

	select {
	case <-done:
		// Child terminated cleanly by OS upon Job handle close.
	case <-time.After(5 * time.Second):
		_ = cmd.Process.Kill()
		t.Fatal("child process was NOT terminated when Job Object handle closed")
	}

	// Negative test: assigning to a closed JobObject must return ErrJobClosed.
	if err := job.AssignPID(os.Getpid()); err == nil {
		t.Fatal("expected AssignPID on closed JobObject to fail")
	}
}

func TestBindSocketToInterfaceRealRawConn(t *testing.T) {
	pc, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("ListenPacket(udp4): %v", err)
	}
	defer func() { _ = pc.Close() }()

	udpConn, ok := pc.(*net.UDPConn)
	if !ok {
		t.Fatalf("expected *net.UDPConn, got %T", pc)
	}
	rawConn, err := udpConn.SyscallConn()
	if err != nil {
		t.Fatalf("SyscallConn: %v", err)
	}

	// Negative: nil RawConn must be rejected.
	if err := BindSocketToInterface("udp4", nil, 1); err == nil {
		t.Fatal("expected error for nil RawConn")
	}

	// Negative: ifIndex == 0 with a real RawConn must be rejected.
	if err := BindSocketToInterface("udp4", rawConn, 0); err == nil {
		t.Fatal("expected error for ifIndex == 0 with real RawConn")
	}

	// Negative: unsupported network name must be rejected.
	if err := BindSocketToInterface("unix", rawConn, 1); err == nil {
		t.Fatal("expected error for unsupported network")
	}

	// Positive: find a valid Windows interface index and execute setIPv4UnicastIF on real socket.
	var validIfIndex uint32
	if idx, err := ActivePhysicalInterfaceIndex(context.Background()); err == nil && idx > 0 {
		validIfIndex = idx
	} else {
		ifaces, ifErr := net.Interfaces()
		if ifErr == nil {
			for _, iface := range ifaces {
				if iface.Index > 0 {
					validIfIndex = uint32(iface.Index)
					break
				}
			}
		}
	}
	if validIfIndex == 0 {
		validIfIndex = 1
	}

	if err := BindSocketToInterface("udp4", rawConn, validIfIndex); err != nil {
		t.Fatalf("BindSocketToInterface(udp4, ifIndex=%d) failed: %v", validIfIndex, err)
	}

	// Verify IPv6 binding if IPv6 loopback is available on the host.
	if pc6, err6 := net.ListenPacket("udp6", "[::1]:0"); err6 == nil {
		defer func() { _ = pc6.Close() }()
		if u6, ok := pc6.(*net.UDPConn); ok {
			if raw6, err := u6.SyscallConn(); err == nil {
				if err := BindSocketToInterface("udp6", raw6, validIfIndex); err != nil {
					t.Fatalf("BindSocketToInterface(udp6, ifIndex=%d) failed: %v", validIfIndex, err)
				}
			}
		}
	}
}

func TestPhysicalDirectProberDefaultsDoNotNeedDNS(t *testing.T) {
	probe := NewPhysicalDirectProber(DirectProberConfig{}).httpProber(1)
	if len(probe.URLs) < 2 {
		t.Fatal("expected independent direct probe endpoints")
	}
	for _, raw := range probe.URLs {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme != "https" || net.ParseIP(u.Hostname()) == nil {
			t.Fatalf("direct probe requires a numeric HTTPS endpoint, got %q", raw)
		}
	}
	redirect := httptest.NewRequest(http.MethodHead, "https://unreachable.invalid/", nil)
	if probe.Client.CheckRedirect == nil || probe.Client.CheckRedirect(redirect, nil) != http.ErrUseLastResponse {
		t.Fatal("direct probe must not follow redirects to hostnames")
	}
}

func TestPhysicalDirectProber(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodHead {
			w.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	defer srv.Close()

	// Find loopback interface index so IP_UNICAST_IF can reach 127.0.0.1 httptest server.
	var loopbackIdx uint32
	ifaces, err := net.Interfaces()
	if err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagLoopback != 0 && iface.Index > 0 {
				loopbackIdx = uint32(iface.Index)
				break
			}
		}
	}
	if loopbackIdx == 0 {
		loopbackIdx = 1
	}

	prober := NewPhysicalDirectProber(DirectProberConfig{
		URLs:    []string{srv.URL},
		Timeout: 3 * time.Second,
		ResolveIf: func(context.Context) (uint32, error) {
			return loopbackIdx, nil
		},
	})

	ok, err := prober.ProbeDirectInternet(context.Background())
	if err != nil || !ok {
		t.Fatalf("expected direct probe to succeed via loopback ifIndex=%d, got ok=%v err=%v", loopbackIdx, ok, err)
	}

	// Negative: resolver returning 0 must fail cleanly.
	badProber := NewPhysicalDirectProber(DirectProberConfig{
		URLs: []string{srv.URL},
		ResolveIf: func(context.Context) (uint32, error) {
			return 0, nil
		},
	})
	ok, err = badProber.ProbeDirectInternet(context.Background())
	if ok || err == nil || !strings.Contains(err.Error(), "no active physical") {
		t.Fatalf("expected error for ifIndex=0, got ok=%v err=%v", ok, err)
	}

	// Ensure windows package constant check (compile-time sanity).
	if windows.IPPROTO_IP == 0 && ipUnicastIF != 31 {
		t.Fatal("unexpected socket option constant")
	}
}

func TestPhysicalDirectProberDoesNotFollowRedirectsWithCustomURLs(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "https://unreachable.invalid/captive", http.StatusFound)
	}))
	defer srv.Close()

	var loopbackIdx uint32 = 1
	if ifaces, err := net.Interfaces(); err == nil {
		for _, iface := range ifaces {
			if iface.Flags&net.FlagLoopback != 0 && iface.Index > 0 {
				loopbackIdx = uint32(iface.Index)
				break
			}
		}
	}

	prober := NewPhysicalDirectProber(DirectProberConfig{
		URLs:      []string{srv.URL},
		Timeout:   2 * time.Second,
		ResolveIf: func(context.Context) (uint32, error) { return loopbackIdx, nil },
	})
	ok, err := prober.ProbeDirectInternet(context.Background())
	if err != nil || !ok {
		t.Fatalf("expected direct probe to stop at 302 without DNS lookup, got ok=%v err=%v", ok, err)
	}
}
