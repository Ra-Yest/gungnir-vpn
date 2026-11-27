//go:build windows

package diag

import (
	"context"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"

	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
)

// SelfTestConfig configures the Windows daemon binary, Wintun, and loopback port checks.
type SelfTestConfig struct {
	XrayBinPath   string
	WintunDLLPath string
	Adapter       libxray.Adapter
	PortCount     int
}

// SelfTestCheck records the outcome of a single self-test assertion.
type SelfTestCheck struct {
	Name   string `json:"name"`
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// SelfTestReport captures binary presence, wintun.dll placement, and loopback port availability.
type SelfTestReport struct {
	OK              bool            `json:"ok"`
	XrayBinaryOK    bool            `json:"xray_binary_ok"`
	XrayBinaryPath  string          `json:"xray_binary_path"`
	XrayBinaryError string          `json:"xray_binary_error,omitempty"`
	WintunDLLOK     bool            `json:"wintun_dll_ok"`
	WintunDLLPath   string          `json:"wintun_dll_path"`
	WintunDLLError  string          `json:"wintun_dll_error,omitempty"`
	LoopbackPortsOK bool            `json:"loopback_ports_ok"`
	AllocatedPorts  []int           `json:"allocated_ports"`
	LoopbackError   string          `json:"loopback_error,omitempty"`
	Checks          []SelfTestCheck `json:"checks"`
}

// RunSelfTest verifies xray.exe binary presence, wintun.dll co-location beside xray.exe,
// and ephemeral loopback TCP port availability per TDD v3.5 ADR-007 & Rule 8.
func RunSelfTest(ctx context.Context, cfg SelfTestConfig) SelfTestReport {
	if ctx == nil {
		ctx = context.Background()
	}
	xrayPath := strings.TrimSpace(cfg.XrayBinPath)
	if xrayPath == "" {
		xrayPath = filepath.Join("bin", "xray.exe")
	}
	wintunPath := strings.TrimSpace(cfg.WintunDLLPath)
	if wintunPath == "" {
		wintunPath = filepath.Join(filepath.Dir(xrayPath), "wintun.dll")
	}
	portCount := cfg.PortCount
	if portCount <= 0 {
		portCount = 3
	}

	report := SelfTestReport{
		XrayBinaryPath: xrayPath,
		WintunDLLPath:  wintunPath,
	}

	if err := checkNonEmptyFile(xrayPath); err != nil {
		report.XrayBinaryError = err.Error()
		report.Checks = append(report.Checks, SelfTestCheck{
			Name:   "xray_binary",
			OK:     false,
			Detail: err.Error(),
		})
	} else {
		report.XrayBinaryOK = true
		report.Checks = append(report.Checks, SelfTestCheck{
			Name:   "xray_binary",
			OK:     true,
			Detail: fmt.Sprintf("found %s", xrayPath),
		})
	}

	if err := checkNonEmptyFile(wintunPath); err != nil {
		report.WintunDLLError = err.Error()
		report.Checks = append(report.Checks, SelfTestCheck{
			Name:   "wintun_dll",
			OK:     false,
			Detail: err.Error(),
		})
	} else if !sameDir(xrayPath, wintunPath) {
		errMsg := fmt.Sprintf("wintun.dll (%s) must sit alongside xray.exe (%s)", wintunPath, xrayPath)
		report.WintunDLLError = errMsg
		report.Checks = append(report.Checks, SelfTestCheck{
			Name:   "wintun_dll",
			OK:     false,
			Detail: errMsg,
		})
	} else {
		report.WintunDLLOK = true
		report.Checks = append(report.Checks, SelfTestCheck{
			Name:   "wintun_dll",
			OK:     true,
			Detail: fmt.Sprintf("found co-located %s", wintunPath),
		})
	}

	ports, portErr := checkLoopbackPorts(ctx, cfg.Adapter, portCount)
	if portErr != nil {
		report.LoopbackError = portErr.Error()
		report.Checks = append(report.Checks, SelfTestCheck{
			Name:   "loopback_ports",
			OK:     false,
			Detail: portErr.Error(),
		})
	} else {
		report.LoopbackPortsOK = true
		report.AllocatedPorts = ports
		report.Checks = append(report.Checks, SelfTestCheck{
			Name:   "loopback_ports",
			OK:     true,
			Detail: fmt.Sprintf("allocated %d loopback ports %v", len(ports), ports),
		})
	}

	report.OK = report.XrayBinaryOK && report.WintunDLLOK && report.LoopbackPortsOK
	return report
}

func checkNonEmptyFile(path string) error {
	info, err := os.Stat(path)
	if err != nil {
		return err
	}
	if info.IsDir() {
		return fmt.Errorf("%s is a directory, expected file", path)
	}
	if info.Size() == 0 {
		return fmt.Errorf("%s is empty (0 bytes)", path)
	}
	return nil
}

func sameDir(a, b string) bool {
	da := filepath.Clean(filepath.Dir(a))
	db := filepath.Clean(filepath.Dir(b))
	return strings.EqualFold(da, db)
}

func checkLoopbackPorts(ctx context.Context, adapter libxray.Adapter, count int) ([]int, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if adapter == nil {
		adapter = libxray.NewNativeAdapter()
	}
	ports, err := adapter.GetFreePorts(count, nil)
	if err != nil {
		return nil, err
	}
	if len(ports) != count {
		return nil, fmt.Errorf("expected %d ports, got %d", count, len(ports))
	}
	for _, p := range ports {
		if p == libxray.ReservedPortSOCKS || p == libxray.ReservedPortHTTP {
			return nil, fmt.Errorf("allocated reserved port %d", p)
		}
		ln, lerr := net.Listen("tcp", fmt.Sprintf("127.0.0.1:%d", p))
		if lerr != nil {
			return nil, fmt.Errorf("loopback port %d not bindable: %w", p, lerr)
		}
		_ = ln.Close()
	}
	return ports, nil
}
