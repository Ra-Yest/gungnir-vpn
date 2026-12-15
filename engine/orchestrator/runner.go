package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
)

var (
	ErrCoreAlreadyRunning = errors.New("orchestrator: core runner already running")
	ErrInvalidCoreConfig  = errors.New("orchestrator: invalid core start config")
)

// CoreStartConfig carries the parameters required by CoreRunner to launch Xray.
type CoreStartConfig struct {
	ConfigJSON               string
	TrimmedTestJSON          string
	Env                      map[string]string
	RequireSystemDNSFallback bool
	DNSListenAddr            string
	InterfaceName            string
	ErrorFilePath            string
	ProbePort                int
	Timeout                  time.Duration
}

// CoreExitInfo describes an unexpected core exit and parsed -error-file diagnostics.
type CoreExitInfo struct {
	Err          error
	ExitCode     int
	ErrorFileRaw string
	ReasonCode   enginev1.ReasonCode
	Detail       string
}

// CoreStartError is returned by CoreRunner.Start when the core process exits
// immediately during startup, preserving the parsed -error-file ReasonCode.
type CoreStartError struct {
	Err          error
	ExitCode     int
	ErrorFileRaw string
	ReasonCode   enginev1.ReasonCode
	Detail       string
}

func (e *CoreStartError) Error() string {
	if e == nil {
		return ""
	}
	if e.Err != nil {
		return e.Err.Error()
	}
	if e.Detail != "" {
		return fmt.Sprintf("orchestrator: core exited during startup (code %d): %s", e.ExitCode, e.Detail)
	}
	return fmt.Sprintf("orchestrator: core exited during startup (code %d)", e.ExitCode)
}

func (e *CoreStartError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

func reasonFromStartError(err error) enginev1.ReasonCode {
	if err == nil {
		return enginev1.ReasonCode_REASON_CODE_UNSPECIFIED
	}
	var startErr *CoreStartError
	if errors.As(err, &startErr) && startErr.ReasonCode != enginev1.ReasonCode_REASON_CODE_UNSPECIFIED {
		return startErr.ReasonCode
	}
	return ClassifyCoreError(err.Error())
}

// CoreRunner abstracts Xray core process execution across Windows ProcRunner (T-10)
// and in-process libXray execution (InProcRunner).
type CoreRunner interface {
	Start(ctx context.Context, cfg CoreStartConfig) error
	Stop(ctx context.Context) error
	IsRunning() bool
	Exited() <-chan CoreExitInfo
}

// ClassifyCoreError maps an Xray stderr / -error-file message to a canonical ReasonCode.
func ClassifyCoreError(msg string) enginev1.ReasonCode {
	lower := strings.ToLower(strings.TrimSpace(msg))
	if lower == "" {
		return enginev1.ReasonCode_REASON_CODE_CORE_CRASH
	}
	switch {
	case strings.Contains(lower, "wintun"):
		return enginev1.ReasonCode_REASON_CODE_WINTUN_MISSING
	case strings.Contains(lower, "utun") ||
		strings.Contains(lower, "tun ") ||
		strings.Contains(lower, "tun:") ||
		strings.Contains(lower, "create tun") ||
		strings.Contains(lower, "access is denied") ||
		strings.Contains(lower, "wfp"):
		return enginev1.ReasonCode_REASON_CODE_TUN_FAIL
	case strings.Contains(lower, "config") ||
		strings.Contains(lower, "unmarshal") ||
		strings.Contains(lower, "invalid json") ||
		strings.Contains(lower, "failed to load"):
		return enginev1.ReasonCode_REASON_CODE_CONFIG_INVALID
	case strings.Contains(lower, "dns"):
		return enginev1.ReasonCode_REASON_CODE_DNS_FAIL
	default:
		return enginev1.ReasonCode_REASON_CODE_CORE_CRASH
	}
}

// ParseErrorFile reads and classifies an Xray -error-file if it exists and is non-empty.
func ParseErrorFile(path string) (raw string, reason enginev1.ReasonCode, detail string, err error) {
	trimmed := strings.TrimSpace(path)
	if trimmed == "" {
		return "", enginev1.ReasonCode_REASON_CODE_CORE_CRASH, "", nil
	}
	data, readErr := os.ReadFile(trimmed)
	if readErr != nil {
		if errors.Is(readErr, os.ErrNotExist) {
			return "", enginev1.ReasonCode_REASON_CODE_CORE_CRASH, "", nil
		}
		return "", enginev1.ReasonCode_REASON_CODE_CORE_CRASH, "", fmt.Errorf("orchestrator: read error-file: %w", readErr)
	}
	raw = strings.TrimSpace(string(data))
	if raw == "" {
		return "", enginev1.ReasonCode_REASON_CODE_CORE_CRASH, "", nil
	}
	return raw, ClassifyCoreError(raw), raw, nil
}

// InProcRunner implements CoreRunner using the strict 12-method libxray.Adapter.
type InProcRunner struct {
	adapter         libxray.Adapter
	opMu            sync.Mutex
	mu              sync.Mutex
	running         bool
	stopUnconfirmed bool
	errorFilePath   string
	exitCh          chan CoreExitInfo
}

// NewInProcRunner constructs an InProcRunner backed by adapter.
func NewInProcRunner(adapter libxray.Adapter) *InProcRunner {
	if adapter == nil {
		adapter = libxray.NewNativeAdapter()
	}
	return &InProcRunner{
		adapter: adapter,
	}
}

// Start launches Xray in-process via libxray.Adapter.RunXray.
func (r *InProcRunner) Start(ctx context.Context, cfg CoreStartConfig) error {
	if strings.TrimSpace(cfg.ConfigJSON) == "" {
		return fmt.Errorf("%w: empty ConfigJSON", ErrInvalidCoreConfig)
	}
	if ctx != nil && ctx.Err() != nil {
		return ctx.Err()
	}
	r.opMu.Lock()
	defer r.opMu.Unlock()
	if ctx != nil && ctx.Err() != nil {
		return ctx.Err()
	}

	r.mu.Lock()
	if r.running || (r.stopUnconfirmed && r.adapter.GetXrayState() != libxray.StateStopped) {
		r.mu.Unlock()
		return ErrCoreAlreadyRunning
	}
	r.stopUnconfirmed = false
	r.mu.Unlock()

	if err := r.adapter.RunXray(ctx, cfg.ConfigJSON, cfg.Env); err != nil {
		return err
	}

	r.mu.Lock()
	r.running = true
	r.stopUnconfirmed = false
	r.errorFilePath = cfg.ErrorFilePath
	r.exitCh = make(chan CoreExitInfo, 1)
	r.mu.Unlock()
	return nil
}

// Stop stops the active Xray instance via libxray.Adapter.StopXray. Stop is idempotent.
func (r *InProcRunner) Stop(_ context.Context) error {
	r.opMu.Lock()
	defer r.opMu.Unlock()

	r.mu.Lock()
	wasRunning := r.running
	stopUnconfirmed := r.stopUnconfirmed
	r.mu.Unlock()

	if !wasRunning && !stopUnconfirmed && r.adapter.GetXrayState() == libxray.StateStopped {
		return nil
	}
	if err := r.adapter.StopXray(); err != nil {
		if r.adapter.GetXrayState() == libxray.StateStopped {
			r.mu.Lock()
			r.running = false
			r.stopUnconfirmed = false
			r.errorFilePath = ""
			r.mu.Unlock()
			return err
		}
		r.mu.Lock()
		r.stopUnconfirmed = true
		r.mu.Unlock()
		return err
	}
	if state := r.adapter.GetXrayState(); state != libxray.StateStopped {
		r.mu.Lock()
		r.stopUnconfirmed = true
		r.mu.Unlock()
		return fmt.Errorf("orchestrator: core adapter state %s after StopXray", state)
	}
	r.mu.Lock()
	r.running = false
	r.stopUnconfirmed = false
	r.errorFilePath = ""
	r.mu.Unlock()
	return nil
}

// IsRunning reports whether the in-process core is currently active.
func (r *InProcRunner) IsRunning() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	state := r.adapter.GetXrayState()
	if state == libxray.StateStopped {
		return false
	}
	return r.stopUnconfirmed || (r.running && state == libxray.StateRunning)
}

// Exited returns the crash notification channel for the current run.
func (r *InProcRunner) Exited() <-chan CoreExitInfo {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.exitCh
}

// SimulateCrash forces an unexpected core exit (used by contract and actor tests),
// writes crashDetail into ErrorFilePath if configured, stops libxray, and emits CoreExitInfo.
func (r *InProcRunner) SimulateCrash(exitCode int, crashDetail string) {
	r.mu.Lock()
	if !r.running {
		r.mu.Unlock()
		return
	}
	errPath := r.errorFilePath
	ch := r.exitCh
	r.running = false
	r.mu.Unlock()

	if errPath != "" && crashDetail != "" {
		_ = os.WriteFile(errPath, []byte(crashDetail), 0o600)
	}
	_ = r.adapter.StopXray()
	if r.adapter.GetXrayState() == libxray.StateStopped {
		r.mu.Lock()
		r.stopUnconfirmed = false
		r.mu.Unlock()
	}

	raw, reason, detail, _ := ParseErrorFile(errPath)
	if detail == "" {
		detail = strings.TrimSpace(crashDetail)
		reason = ClassifyCoreError(detail)
	}
	if ch != nil {
		select {
		case ch <- CoreExitInfo{
			Err:          fmt.Errorf("core crashed (exit %d): %s", exitCode, detail),
			ExitCode:     exitCode,
			ErrorFileRaw: raw,
			ReasonCode:   reason,
			Detail:       detail,
		}:
		default:
		}
	}
}
