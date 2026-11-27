//go:build windows

package runner

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
)

const (
	defaultStopTimeout        = 5 * time.Second
	defaultStartupGracePeriod = 200 * time.Millisecond
	maxStderrBytes            = 16 * 1024
)

// ProcRunnerConfig configures ProcRunner for executing bin/xray.exe under a Windows Job Object.
type ProcRunnerConfig struct {
	// ExecutablePath is the path to bin/xray.exe.
	ExecutablePath string
	// WorkDir is the directory for temporary config and default error files.
	WorkDir string
	// Job is an optional shared Windows Job Object (with JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE).
	// If nil, ProcRunner creates and owns a dedicated JobObject per Start().
	Job *JobObject
	// StopTimeout bounds graceful shutdown before force-terminating the process.
	StopTimeout time.Duration
	// StartupGracePeriod is how long Start waits to detect an immediate process crash
	// (e.g., WINTUN_MISSING / TUN_FAIL / CONFIG_INVALID written to -error-file).
	// Zero uses defaultStartupGracePeriod; negative disables the wait.
	StartupGracePeriod time.Duration
	// ArgsBuilder optionally overrides CLI argument construction (used by tests).
	ArgsBuilder func(cfg orchestrator.CoreStartConfig, configPath, errorFilePath string) []string
}

// ProcRunner implements orchestrator.CoreRunner by spawning bin/xray.exe as a
// child process bound to a Windows Job Object with JOB_OBJECT_LIMIT_KILL_ON_JOB_CLOSE.
type ProcRunner struct {
	cfg ProcRunnerConfig

	mu          sync.Mutex
	running     bool
	stopping    bool
	cmd         *exec.Cmd
	ownedJob    *JobObject
	configPath  string
	errorPath   string
	exitCh      chan orchestrator.CoreExitInfo
	waitDone    chan struct{}
	lastPID     int
	lastArgs    []string
}

var _ orchestrator.CoreRunner = (*ProcRunner)(nil)

// NewProcRunner constructs a ProcRunner with the given configuration.
func NewProcRunner(cfg ProcRunnerConfig) *ProcRunner {
	if cfg.StopTimeout <= 0 {
		cfg.StopTimeout = defaultStopTimeout
	}
	return &ProcRunner{cfg: cfg}
}

// BuildXrayArgs builds the canonical xray.exe command-line arguments per TDD v3.5 ADR-001.
// The -set-dns flag MUST always use '=' (-set-dns=false / -set-dns=true, PR #171).
func BuildXrayArgs(cfg orchestrator.CoreStartConfig, configPath, errorFilePath string) []string {
	setDNS := "-set-dns=false"
	if cfg.RequireSystemDNSFallback {
		setDNS = "-set-dns=true"
	}
	args := []string{
		"run",
		"-config", configPath,
		setDNS,
	}
	if dnsAddr := strings.TrimSpace(cfg.DNSListenAddr); dnsAddr != "" {
		args = append(args, "-dns", dnsAddr)
	}
	if iface := strings.TrimSpace(cfg.InterfaceName); iface != "" {
		args = append(args, "-interface", iface)
	}
	if errPath := strings.TrimSpace(errorFilePath); errPath != "" {
		args = append(args, "-error-file", errPath)
	}
	return args
}

// Start writes the Xray config, pre-creates -error-file from the daemon account,
// launches xray.exe, and assigns it to the Windows Job Object.
func (r *ProcRunner) Start(ctx context.Context, cfg orchestrator.CoreStartConfig) error {
	if strings.TrimSpace(cfg.ConfigJSON) == "" {
		return fmt.Errorf("%w: empty ConfigJSON", orchestrator.ErrInvalidCoreConfig)
	}
	exePath := strings.TrimSpace(r.cfg.ExecutablePath)
	if exePath == "" {
		return fmt.Errorf("%w: empty ExecutablePath", orchestrator.ErrInvalidCoreConfig)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	r.mu.Lock()
	if r.running {
		r.mu.Unlock()
		return orchestrator.ErrCoreAlreadyRunning
	}
	r.mu.Unlock()

	workDir := strings.TrimSpace(r.cfg.WorkDir)
	if workDir == "" {
		workDir = os.TempDir()
	}
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		return fmt.Errorf("runner: create work dir: %w", err)
	}

	configFile, err := os.CreateTemp(workDir, "xray-config-*.json")
	if err != nil {
		return fmt.Errorf("runner: create config file: %w", err)
	}
	configPath := configFile.Name()
	if _, err := configFile.WriteString(cfg.ConfigJSON); err != nil {
		_ = configFile.Close()
		_ = os.Remove(configPath)
		return fmt.Errorf("runner: write config file: %w", err)
	}
	if err := configFile.Close(); err != nil {
		_ = os.Remove(configPath)
		return fmt.Errorf("runner: close config file: %w", err)
	}

	errorPath := strings.TrimSpace(cfg.ErrorFilePath)
	if errorPath == "" {
		errorPath = filepath.Join(workDir, fmt.Sprintf("xray-error-%d.log", time.Now().UnixNano()))
	}
	if err := preCreateErrorFile(errorPath); err != nil {
		_ = os.Remove(configPath)
		return err
	}

	argsBuilder := r.cfg.ArgsBuilder
	if argsBuilder == nil {
		argsBuilder = BuildXrayArgs
	}
	args := argsBuilder(cfg, configPath, errorPath)

	job := r.cfg.Job
	var ownedJob *JobObject
	if job == nil {
		var jErr error
		ownedJob, jErr = NewJobObject()
		if jErr != nil {
			_ = os.Remove(configPath)
			return jErr
		}
		job = ownedJob
	}

	cmd := exec.Command(exePath, args...)
	cmd.Dir = filepath.Dir(exePath)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	if len(cfg.Env) > 0 {
		env := os.Environ()
		for k, v := range cfg.Env {
			env = append(env, k+"="+v)
		}
		cmd.Env = env
	}
	stderrBuf := &cappedBuffer{max: maxStderrBytes}
	cmd.Stderr = stderrBuf

	if err := cmd.Start(); err != nil {
		if ownedJob != nil {
			_ = ownedJob.Close()
		}
		_ = os.Remove(configPath)
		return fmt.Errorf("runner: start %s: %w", exePath, err)
	}

	if err := job.AssignPID(cmd.Process.Pid); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		if ownedJob != nil {
			_ = ownedJob.Close()
		}
		_ = os.Remove(configPath)
		return fmt.Errorf("runner: assign pid %d to job object: %w", cmd.Process.Pid, err)
	}

	exitCh := make(chan orchestrator.CoreExitInfo, 1)
	waitDone := make(chan struct{})

	r.mu.Lock()
	if r.running {
		r.mu.Unlock()
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		if ownedJob != nil {
			_ = ownedJob.Close()
		}
		_ = os.Remove(configPath)
		return orchestrator.ErrCoreAlreadyRunning
	}
	r.running = true
	r.stopping = false
	r.cmd = cmd
	r.ownedJob = ownedJob
	r.configPath = configPath
	r.errorPath = errorPath
	r.exitCh = exitCh
	r.waitDone = waitDone
	r.lastPID = cmd.Process.Pid
	r.lastArgs = append([]string(nil), args...)
	r.mu.Unlock()

	go r.watchProcess(cmd, ownedJob, configPath, errorPath, stderrBuf, exitCh, waitDone)

	grace := r.cfg.StartupGracePeriod
	if grace == 0 {
		grace = defaultStartupGracePeriod
	}
	if grace > 0 {
		if cfg.Timeout > 0 && cfg.Timeout < grace {
			grace = cfg.Timeout
		}
		timer := time.NewTimer(grace)
		defer timer.Stop()
		select {
		case info := <-exitCh:
			return &orchestrator.CoreStartError{
				Err:          info.Err,
				ExitCode:     info.ExitCode,
				ErrorFileRaw: info.ErrorFileRaw,
				ReasonCode:   info.ReasonCode,
				Detail:       info.Detail,
			}
		case <-ctx.Done():
			_ = r.Stop(context.Background())
			return ctx.Err()
		case <-timer.C:
		}
	}
	return nil
}

func (r *ProcRunner) watchProcess(
	cmd *exec.Cmd,
	ownedJob *JobObject,
	configPath string,
	errorPath string,
	stderrBuf *cappedBuffer,
	exitCh chan orchestrator.CoreExitInfo,
	waitDone chan struct{},
) {
	defer close(waitDone)
	waitErr := cmd.Wait()

	r.mu.Lock()
	intentionalStop := r.stopping
	if r.cmd == cmd {
		r.running = false
		r.cmd = nil
		r.ownedJob = nil
		r.configPath = ""
		r.errorPath = ""
	}
	r.mu.Unlock()

	if ownedJob != nil {
		_ = ownedJob.Close()
	}
	if configPath != "" {
		_ = os.Remove(configPath)
	}

	if intentionalStop {
		return
	}

	exitCode := 0
	if cmd.ProcessState != nil {
		exitCode = cmd.ProcessState.ExitCode()
	}
	raw, reason, detail, _ := orchestrator.ParseErrorFile(errorPath)
	if detail == "" {
		detail = strings.TrimSpace(stderrBuf.String())
		if detail != "" {
			reason = orchestrator.ClassifyCoreError(detail)
		}
	}
	if reason == enginev1.ReasonCode_REASON_CODE_UNSPECIFIED {
		reason = enginev1.ReasonCode_REASON_CODE_CORE_CRASH
	}
	if waitErr == nil {
		waitErr = fmt.Errorf("runner: xray exited unexpectedly (code %d): %s", exitCode, detail)
	} else if detail != "" {
		waitErr = fmt.Errorf("runner: xray exited (code %d): %s: %w", exitCode, detail, waitErr)
	}

	select {
	case exitCh <- orchestrator.CoreExitInfo{
		Err:          waitErr,
		ExitCode:     exitCode,
		ErrorFileRaw: raw,
		ReasonCode:   reason,
		Detail:       detail,
	}:
	default:
	}
}

// Stop terminates the active xray.exe process idempotently and waits for cleanup.
func (r *ProcRunner) Stop(ctx context.Context) error {
	r.mu.Lock()
	if !r.running || r.cmd == nil {
		r.mu.Unlock()
		return nil
	}
	r.stopping = true
	cmd := r.cmd
	ownedJob := r.ownedJob
	waitDone := r.waitDone
	r.mu.Unlock()

	if ownedJob != nil {
		_ = ownedJob.Close()
	} else if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}

	if ctx == nil {
		ctx = context.Background()
	}
	timeout := r.cfg.StopTimeout
	if timeout <= 0 {
		timeout = defaultStopTimeout
	}
	timer := time.NewTimer(timeout)
	defer timer.Stop()

	select {
	case <-waitDone:
		return nil
	case <-ctx.Done():
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		return ctx.Err()
	case <-timer.C:
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		return errors.New("runner: timed out waiting for xray process exit")
	}
}

// IsRunning reports whether xray.exe is currently active.
func (r *ProcRunner) IsRunning() bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.running
}

// Exited returns the unexpected exit notification channel for the current run.
func (r *ProcRunner) Exited() <-chan orchestrator.CoreExitInfo {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.exitCh
}

// LastPID returns the PID of the most recently started process (0 if never started).
func (r *ProcRunner) LastPID() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.lastPID
}

// LastArgs returns a copy of the CLI arguments used in the most recent Start call.
func (r *ProcRunner) LastArgs() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string(nil), r.lastArgs...)
}

func preCreateErrorFile(path string) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return fmt.Errorf("runner: create error-file dir: %w", err)
		}
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o600)
	if err != nil {
		return fmt.Errorf("runner: pre-create error-file %s: %w", path, err)
	}
	return f.Close()
}

type cappedBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
	max int
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.buf.Len() < b.max {
		rem := b.max - b.buf.Len()
		if len(p) > rem {
			_, _ = b.buf.Write(p[:rem])
		} else {
			_, _ = b.buf.Write(p)
		}
	}
	return len(p), nil
}

func (b *cappedBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
