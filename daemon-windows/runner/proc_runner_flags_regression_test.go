//go:build windows

package runner

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
)

func TestParseXrayRunCapabilities(t *testing.T) {
	t.Run("StandardUpstreamXrayCore26_11_9", func(t *testing.T) {
		helpOut := `usage: xray run [-c config.json] [-confdir dir]

Run Xray with config, the default command.

The -config=file, -c=file flags set the config files for
Xray. Multiple assign is accepted.

The -confdir=dir flag sets a dir with multiple json config

The -format=json flag sets the format of config files.
Default "auto".

The -test flag tells Xray to test config files only,
without launching the server.

The -dump flag tells Xray to print the merged config.
`
		caps := ParseXrayRunCapabilities(helpOut)
		if caps.SetDNS || caps.DNS || caps.Interface || caps.ErrorFile {
			t.Fatalf("expected all extended caps false for upstream xray.exe, got %+v", caps)
		}
	})

	t.Run("CustomWrapperWithAllExtendedFlags", func(t *testing.T) {
		helpOut := `usage: xray run -config <json> [-set-dns=true|false] [-dns <IP:port> -interface <name>] [-error-file <path>]`
		caps := ParseXrayRunCapabilities(helpOut)
		if !caps.SetDNS || !caps.DNS || !caps.Interface || !caps.ErrorFile {
			t.Fatalf("expected all extended caps true for wrapper help, got %+v", caps)
		}
	})

	t.Run("SetDNSDoesNotFalselyEnableDNSFlag", func(t *testing.T) {
		helpOut := `usage: xray run -config <json> [-set-dns=true|false]`
		caps := ParseXrayRunCapabilities(helpOut)
		if !caps.SetDNS {
			t.Fatalf("expected SetDNS=true, got %+v", caps)
		}
		if caps.DNS || caps.Interface || caps.ErrorFile {
			t.Fatalf("expected DNS/Interface/ErrorFile=false when only -set-dns is present, got %+v", caps)
		}
	})
}

func TestBuildXrayArgsWithCapabilities(t *testing.T) {
	cfg := orchestrator.CoreStartConfig{
		RequireSystemDNSFallback: false,
		DNSListenAddr:            "127.0.0.1:1053",
		InterfaceName:            "Ethernet",
	}

	t.Run("UpstreamXrayCoreOmitsUnsupportedFlags", func(t *testing.T) {
		args := BuildXrayArgsWithCapabilities(cfg, `C:\temp\cfg.json`, `C:\temp\err.log`, XrayRunCapabilities{})
		want := []string{"run", "-config", `C:\temp\cfg.json`}
		if !slices.Equal(args, want) {
			t.Fatalf("got %v, want %v", args, want)
		}
	})

	t.Run("WrapperCapabilitiesIncludeSupportedFlags", func(t *testing.T) {
		args := BuildXrayArgsWithCapabilities(cfg, `C:\temp\cfg.json`, `C:\temp\err.log`, XrayRunCapabilities{
			SetDNS:    true,
			DNS:       true,
			Interface: true,
			ErrorFile: true,
		})
		for _, wantTok := range []string{"run", "-config", `C:\temp\cfg.json`, "-set-dns=false", "-dns", "127.0.0.1:1053", "-interface", "Ethernet", "-error-file", `C:\temp\err.log`} {
			if !slices.Contains(args, wantTok) {
				t.Fatalf("expected token %q in args %v", wantTok, args)
			}
		}
	})
}

func TestProcRunnerProbesStagedXrayBinaryIfPresent(t *testing.T) {
	xrayPath := filepath.Clean(filepath.Join("..", "..", "build", "installer", "dist", "staging", "bin", "xray.exe"))
	if _, err := os.Stat(xrayPath); err != nil {
		t.Skipf("staged xray.exe not present at %s: %v", xrayPath, err)
	}

	pr := NewProcRunner(ProcRunnerConfig{
		ExecutablePath: xrayPath,
		WorkDir:        t.TempDir(),
	})
	caps := pr.resolveXrayCapabilities(context.Background(), xrayPath)
	if caps.SetDNS || caps.DNS || caps.Interface || caps.ErrorFile {
		t.Fatalf("expected staged upstream xray.exe to report no extended wrapper flags, got %+v", caps)
	}
	args := BuildXrayArgsWithCapabilities(
		orchestrator.CoreStartConfig{RequireSystemDNSFallback: true},
		`C:\temp\cfg.json`,
		`C:\temp\err.log`,
		caps,
	)
	want := []string{"run", "-config", `C:\temp\cfg.json`}
	if !slices.Equal(args, want) {
		t.Fatalf("got %v, want %v", args, want)
	}
}
