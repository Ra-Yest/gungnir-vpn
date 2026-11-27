//go:build windows

// Package recovery provides Windows crash recovery (stale route and Wintun
// adapter cleanup on service startup) and idempotent ResetNetwork operations.
package recovery

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
)

const (
	dirtyMarkerFileName = "daemon.active"
	defaultTunGatewayIP = "172.19.0.1"
	defaultTunSubnet    = "172.19.0.0"
	defaultTunMask      = "255.255.255.252"
	defaultCmdTimeout   = 8 * time.Second
)

// CommandResult captures stdout, stderr, and exit code from a system command.
type CommandResult struct {
	Stdout   string
	Stderr   string
	ExitCode int
}

// CommandRunner abstracts external Windows network command execution (route, netsh, ipconfig)
// so recovery and ResetNetwork remain deterministically testable.
type CommandRunner interface {
	Run(ctx context.Context, name string, args ...string) (CommandResult, error)
}

// ExecCommandRunner executes real Windows system commands with hidden console windows.
type ExecCommandRunner struct{}

// Run executes name with args under ctx and captures stdout, stderr, and exit code.
func (ExecCommandRunner) Run(ctx context.Context, name string, args ...string) (CommandResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	exitCode := 0
	if cmd.ProcessState != nil {
		exitCode = cmd.ProcessState.ExitCode()
	}
	return CommandResult{
		Stdout:   stdout.String(),
		Stderr:   stderr.String(),
		ExitCode: exitCode,
	}, err
}

// InterfaceChecker reports whether a named network interface currently exists on the host.
type InterfaceChecker func(ctx context.Context, name string) (bool, error)

// DefaultInterfaceExists inspects active OS network interfaces via net.Interfaces.
func DefaultInterfaceExists(ctx context.Context, name string) (bool, error) {
	if ctx != nil && ctx.Err() != nil {
		return false, ctx.Err()
	}
	target := strings.TrimSpace(name)
	if target == "" {
		return false, nil
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return false, err
	}
	for _, iface := range ifaces {
		if strings.EqualFold(iface.Name, target) {
			return true, nil
		}
	}
	return false, nil
}

// Config configures the Windows recovery and network-reset Manager.
type Config struct {
	StateDir        string
	AdapterName     string
	TunGatewayIP    string
	TunSubnet       string
	TunMask         string
	Runner          CommandRunner
	InterfaceExists InterfaceChecker
}

// CleanupReport describes the outcome of startup stale-state detection and cleanup.
type CleanupReport struct {
	DirtyMarkerFound  bool
	StaleAdapterFound bool
	Cleaned           bool
	CommandsRun       []string
	Warnings          []string
	Summary           string
}

// ResetResult describes the outcome of an explicit ResetNetwork execution.
type ResetResult struct {
	Succeeded    bool
	Summary      string
	CommandsRun  []string
	Warnings     []string
	StaleRemoved bool
}

// Manager performs idempotent stale route/Wintun cleanup after unexpected daemon
// crashes and handles ResetNetwork commands safely.
type Manager struct {
	cfg Config
	mu  sync.Mutex
}

// NewManager constructs a recovery Manager with canonical defaults.
func NewManager(cfg Config) *Manager {
	if strings.TrimSpace(cfg.AdapterName) == "" {
		cfg.AdapterName = patcher.DefaultTunName
	}
	if strings.TrimSpace(cfg.TunGatewayIP) == "" {
		cfg.TunGatewayIP = defaultTunGatewayIP
	}
	if strings.TrimSpace(cfg.TunSubnet) == "" {
		cfg.TunSubnet = defaultTunSubnet
	}
	if strings.TrimSpace(cfg.TunMask) == "" {
		cfg.TunMask = defaultTunMask
	}
	if cfg.Runner == nil {
		cfg.Runner = ExecCommandRunner{}
	}
	if cfg.InterfaceExists == nil {
		cfg.InterfaceExists = DefaultInterfaceExists
	}
	return &Manager{cfg: cfg}
}

// StartupCleanup implements service.StartupHook to automatically recover stale
// routes and Wintun state after an unexpected crash before entering svc.Running.
func (m *Manager) StartupCleanup(ctx context.Context) error {
	_, err := m.RunStartupCleanup(ctx)
	return err
}

// RunStartupCleanup inspects the crash marker and host TUN adapter, cleaning any
// leftover routes/DNS/Wintun state idempotently, and marks the session active.
func (m *Manager) RunStartupCleanup(ctx context.Context) (CleanupReport, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return CleanupReport{}, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	dirty := m.isDirtyLocked()
	staleIface, ifaceErr := m.cfg.InterfaceExists(ctx, m.cfg.AdapterName)
	report := CleanupReport{
		DirtyMarkerFound:  dirty,
		StaleAdapterFound: staleIface,
	}
	if ifaceErr != nil {
		report.Warnings = append(report.Warnings, fmt.Sprintf("interface check warning: %v", ifaceErr))
	}

	if dirty || staleIface {
		cmds, warnings, err := m.cleanupRoutesAndAdapter(ctx, staleIface)
		report.CommandsRun = cmds
		report.Warnings = append(report.Warnings, warnings...)
		if err != nil {
			return report, err
		}
		report.Cleaned = true
		report.Summary = fmt.Sprintf("cleaned stale TUN routes/adapter %q (dirty=%v, stale_iface=%v)", m.cfg.AdapterName, dirty, staleIface)
	} else {
		report.Summary = "clean startup; no stale routes or Wintun adapter detected"
	}

	if err := m.markActiveLocked(); err != nil {
		return report, err
	}
	return report, nil
}

// ResetNetwork idempotently clears stale TUN routes, resets TUN DNS settings,
// flushes the Windows DNS resolver cache, and removes any leftover TUN adapter state.
func (m *Manager) ResetNetwork(ctx context.Context) (ResetResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return ResetResult{}, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	staleIface, ifaceErr := m.cfg.InterfaceExists(ctx, m.cfg.AdapterName)
	var warnings []string
	if ifaceErr != nil {
		warnings = append(warnings, fmt.Sprintf("interface check warning: %v", ifaceErr))
	}

	cmds, cleanupWarnings, err := m.cleanupRoutesAndAdapter(ctx, staleIface)
	warnings = append(warnings, cleanupWarnings...)
	if err != nil {
		return ResetResult{
			Succeeded:   false,
			Summary:     fmt.Sprintf("network reset failed: %v", err),
			CommandsRun: cmds,
			Warnings:    warnings,
		}, err
	}

	flushCmd := "ipconfig /flushdns"
	cmds = append(cmds, flushCmd)
	res, runErr := m.runCmd(ctx, "ipconfig", "/flushdns")
	if runErr != nil {
		if ctx.Err() != nil {
			return ResetResult{Succeeded: false, CommandsRun: cmds, Warnings: warnings}, ctx.Err()
		}
		return ResetResult{
			Succeeded:   false,
			Summary:     fmt.Sprintf("dns flush failed: %v (%s)", runErr, strings.TrimSpace(res.Stderr)),
			CommandsRun: cmds,
			Warnings:    warnings,
		}, fmt.Errorf("recovery: ipconfig /flushdns: %w", runErr)
	}

	summary := fmt.Sprintf("cleared stale %s routes and flushed Windows DNS cache", m.cfg.AdapterName)
	return ResetResult{
		Succeeded:    true,
		Summary:      summary,
		CommandsRun:  cmds,
		Warnings:     warnings,
		StaleRemoved: staleIface,
	}, nil
}

// HandleResetNetwork serves the Protobuf ResetNetwork RPC with zero-trust confirmation enforcement.
func (m *Manager) HandleResetNetwork(
	ctx context.Context,
	req *enginev1.EngineRequest,
	beforeReset func(context.Context) error,
) *enginev1.EngineResponse {
	rn := req.GetResetNetwork()
	if rn == nil || !rn.GetConfirmed() {
		return errorResp(enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "reset_network requires confirmed=true", enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	if beforeReset != nil {
		if err := beforeReset(ctx); err != nil {
			return errorResp(enginev1.ErrorCode_ERROR_CODE_INTERNAL, fmt.Sprintf("stop active tunnel before reset: %v", err), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
		}
	}
	res, err := m.ResetNetwork(ctx)
	if err != nil {
		code := enginev1.ErrorCode_ERROR_CODE_INTERNAL
		if errors.Is(err, context.Canceled) {
			code = enginev1.ErrorCode_ERROR_CODE_CANCELLED
		} else if errors.Is(err, context.DeadlineExceeded) {
			code = enginev1.ErrorCode_ERROR_CODE_TIMEOUT
		}
		return errorResp(code, err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_ResetNetwork{
			ResetNetwork: &enginev1.ResetNetworkResponse{
				Succeeded: res.Succeeded,
				Summary:   res.Summary,
			},
		},
	}
}

// MarkActive records the runtime crash-detection marker inside StateDir (if configured).
func (m *Manager) MarkActive() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.markActiveLocked()
}

// MarkCleanShutdown removes the crash-detection marker after graceful daemon shutdown.
func (m *Manager) MarkCleanShutdown() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.markCleanLocked()
}

// IsDirty reports whether an unclean previous shutdown marker is currently present.
func (m *Manager) IsDirty() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.isDirtyLocked()
}

func (m *Manager) markerPath() string {
	dir := strings.TrimSpace(m.cfg.StateDir)
	if dir == "" {
		return ""
	}
	return filepath.Join(dir, dirtyMarkerFileName)
}

func (m *Manager) isDirtyLocked() bool {
	p := m.markerPath()
	if p == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}

func (m *Manager) markActiveLocked() error {
	p := m.markerPath()
	if p == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o700); err != nil {
		return fmt.Errorf("recovery: create state dir: %w", err)
	}
	payload := fmt.Sprintf("pid=%d\nstarted_unix=%d\n", os.Getpid(), time.Now().Unix())
	return os.WriteFile(p, []byte(payload), 0o600)
}

func (m *Manager) markCleanLocked() error {
	p := m.markerPath()
	if p == "" {
		return nil
	}
	err := os.Remove(p)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}

func (m *Manager) cleanupRoutesAndAdapter(ctx context.Context, adapterPresent bool) ([]string, []string, error) {
	routeSpecs := [][]string{
		{"delete", "0.0.0.0", "mask", "128.0.0.0", m.cfg.TunGatewayIP},
		{"delete", "128.0.0.0", "mask", "128.0.0.0", m.cfg.TunGatewayIP},
		{"delete", m.cfg.TunSubnet, "mask", m.cfg.TunMask},
	}

	var cmds []string
	var warnings []string
	for _, args := range routeSpecs {
		if err := ctx.Err(); err != nil {
			return cmds, warnings, err
		}
		cmds = append(cmds, "route "+strings.Join(args, " "))
		res, err := m.runCmd(ctx, "route", args...)
		if err != nil {
			if ctx.Err() != nil {
				return cmds, warnings, ctx.Err()
			}
			if isBenignAbsentOutput(res.Stdout, res.Stderr, err) {
				continue
			}
			return cmds, warnings, fmt.Errorf("recovery: route %s: %w", strings.Join(args, " "), err)
		}
	}

	if adapterPresent {
		netshSteps := [][]string{
			{"interface", "ipv4", "set", "dnsservers", "name=" + m.cfg.AdapterName, "source=dhcp"},
			{"interface", "ipv6", "set", "dnsservers", "name=" + m.cfg.AdapterName, "source=dhcp"},
			{"interface", "set", "interface", "name=" + m.cfg.AdapterName, "admin=disabled"},
		}
		for _, args := range netshSteps {
			if err := ctx.Err(); err != nil {
				return cmds, warnings, err
			}
			cmds = append(cmds, "netsh "+strings.Join(args, " "))
			res, err := m.runCmd(ctx, "netsh", args...)
			if err != nil {
				if ctx.Err() != nil {
					return cmds, warnings, ctx.Err()
				}
				if isBenignAbsentOutput(res.Stdout, res.Stderr, err) {
					continue
				}
				warnings = append(warnings, fmt.Sprintf("netsh %s warning: %v", strings.Join(args, " "), err))
			}
		}
	}

	return cmds, warnings, nil
}

func (m *Manager) runCmd(ctx context.Context, name string, args ...string) (CommandResult, error) {
	cmdCtx, cancel := context.WithTimeout(ctx, defaultCmdTimeout)
	defer cancel()
	return m.cfg.Runner.Run(cmdCtx, name, args...)
}

func isBenignAbsentOutput(stdout, stderr string, err error) bool {
	combined := strings.ToLower(stdout + "\n" + stderr + "\n" + err.Error())
	markers := []string{
		"not found",
		"element not found",
		"cannot find",
		"does not exist",
		"no such",
		"the route deletion failed",
		"не найден",
		"элемент не найден",
		"не удается найти",
	}
	for _, marker := range markers {
		if strings.Contains(combined, marker) {
			return true
		}
	}
	return false
}

func errorResp(code enginev1.ErrorCode, msg string, reason enginev1.ReasonCode) *enginev1.EngineResponse {
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_Error{
			Error: &enginev1.RpcError{
				Code:       code,
				Message:    msg,
				ReasonCode: reason,
			},
		},
	}
}
