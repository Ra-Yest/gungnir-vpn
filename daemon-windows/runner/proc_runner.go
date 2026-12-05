//go:build windows

package runner

import (
	"context"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/diag"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"golang.org/x/sys/windows"
)

const (
	defaultStopTimeout        = 5 * time.Second
	defaultStartupGracePeriod = 200 * time.Millisecond
	defaultProbeReadyWait     = 2 * time.Second
	probeReadyPollStep        = 20 * time.Millisecond
	maxOutputTailBytes        = 4 * 1024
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
	lastPID        int
	lastArgs       []string
	cachedCapsPath string
	cachedCaps     XrayRunCapabilities
	hasCachedCaps  bool
}

// XrayRunCapabilities describes optional extended CLI flags supported by an
// xray.exe binary's `run` subcommand. Standard upstream XTLS/Xray-core binaries
// only support `-config`/`-c`, `-confdir`, `-format`, `-test`, and `-dump`,
// whereas custom libXray CLI wrappers may additionally expose `-set-dns`,
// `-dns`, `-interface`, and `-error-file`.
type XrayRunCapabilities struct {
	SetDNS    bool
	DNS       bool
	Interface bool
	ErrorFile bool
}

// ParseXrayRunCapabilities inspects the output of `xray help run` and detects
// which optional extended flags are supported by the target executable.
func ParseXrayRunCapabilities(helpOutput string) XrayRunCapabilities {
	return XrayRunCapabilities{
		SetDNS:    hasHelpFlagToken(helpOutput, "-set-dns"),
		DNS:       hasHelpFlagToken(helpOutput, "-dns"),
		Interface: hasHelpFlagToken(helpOutput, "-interface"),
		ErrorFile: hasHelpFlagToken(helpOutput, "-error-file"),
	}
}

func hasHelpFlagToken(text, flag string) bool {
	if flag == "" || len(text) < len(flag) {
		return false
	}
	isIdent := func(b byte) bool {
		return (b >= 'a' && b <= 'z') ||
			(b >= 'A' && b <= 'Z') ||
			(b >= '0' && b <= '9') ||
			b == '_' || b == '-'
	}
	for offset := 0; offset < len(text); {
		idx := strings.Index(text[offset:], flag)
		if idx < 0 {
			return false
		}
		start := offset + idx
		end := start + len(flag)
		beforeOK := start == 0 || !isIdent(text[start-1])
		afterOK := end == len(text) || !isIdent(text[end])
		if beforeOK && afterOK {
			return true
		}
		offset = start + 1
	}
	return false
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
	return BuildXrayArgsWithCapabilities(cfg, configPath, errorFilePath, XrayRunCapabilities{
		SetDNS:    true,
		DNS:       true,
		Interface: true,
		ErrorFile: true,
	})
}

// BuildXrayArgsWithCapabilities builds xray.exe `run` arguments filtered by the
// flags actually supported by the target executable.
func BuildXrayArgsWithCapabilities(
	cfg orchestrator.CoreStartConfig,
	configPath string,
	errorFilePath string,
	caps XrayRunCapabilities,
) []string {
	args := []string{
		"run",
		"-config", configPath,
	}
	if caps.SetDNS {
		setDNS := "-set-dns=false"
		if cfg.RequireSystemDNSFallback {
			setDNS = "-set-dns=true"
		}
		args = append(args, setDNS)
	}
	if caps.DNS {
		if dnsAddr := strings.TrimSpace(cfg.DNSListenAddr); dnsAddr != "" {
			args = append(args, "-dns", dnsAddr)
		}
	}
	if caps.Interface {
		if iface := strings.TrimSpace(cfg.InterfaceName); iface != "" {
			args = append(args, "-interface", iface)
		}
	}
	if caps.ErrorFile {
		if errPath := strings.TrimSpace(errorFilePath); errPath != "" {
			args = append(args, "-error-file", errPath)
		}
	}
	return args
}

func (r *ProcRunner) resolveXrayCapabilities(ctx context.Context, exePath string) XrayRunCapabilities {
	r.mu.Lock()
	if r.hasCachedCaps && r.cachedCapsPath == exePath {
		caps := r.cachedCaps
		r.mu.Unlock()
		return caps
	}
	r.mu.Unlock()

	probeCtx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	cmd := exec.CommandContext(probeCtx, exePath, "help", "run")
	cmd.Dir = filepath.Dir(exePath)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	out, _ := cmd.CombinedOutput()
	caps := ParseXrayRunCapabilities(string(out))

	r.mu.Lock()
	r.cachedCapsPath = exePath
	r.cachedCaps = caps
	r.hasCachedCaps = true
	r.mu.Unlock()
	return caps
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

	var args []string
	if r.cfg.ArgsBuilder != nil {
		args = r.cfg.ArgsBuilder(cfg, configPath, errorPath)
	} else {
		caps := r.resolveXrayCapabilities(ctx, exePath)
		args = BuildXrayArgsWithCapabilities(cfg, configPath, errorPath, caps)
	}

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
	cmd.SysProcAttr = &syscall.SysProcAttr{
		HideWindow:    true,
		CreationFlags: windows.CREATE_NEW_PROCESS_GROUP,
	}
	if len(cfg.Env) > 0 {
		env := os.Environ()
		for k, v := range cfg.Env {
			env = append(env, k+"="+v)
		}
		cmd.Env = env
	}
	stderrBuf := &ringBuffer{max: maxOutputTailBytes}
	stdoutBuf := &ringBuffer{max: maxOutputTailBytes}
	cmd.Stderr = stderrBuf
	cmd.Stdout = stdoutBuf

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

	go r.watchProcess(cmd, ownedJob, configPath, errorPath, stderrBuf, stdoutBuf, exitCh, waitDone)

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
	if cfg.ProbePort > 0 && cfg.ProbePort <= 65535 {
		waitMax := defaultProbeReadyWait
		if cfg.Timeout > 0 && cfg.Timeout < waitMax {
			waitMax = cfg.Timeout
		}
		if err := r.waitProbePortReady(ctx, cfg.ProbePort, exitCh, waitMax); err != nil {
			return err
		}
	}
	return nil
}

func (r *ProcRunner) waitProbePortReady(
	ctx context.Context,
	probePort int,
	exitCh <-chan orchestrator.CoreExitInfo,
	maxWait time.Duration,
) error {
	addr := net.JoinHostPort("127.0.0.1", strconv.Itoa(probePort))
	deadline := time.Now().Add(maxWait)
	for {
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
		default:
		}

		conn, err := net.DialTimeout("tcp", addr, 80*time.Millisecond)
		if err == nil {
			_ = conn.Close()
			return nil
		}
		if !time.Now().Before(deadline) {
			return nil
		}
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
		case <-time.After(probeReadyPollStep):
		}
	}
}

func (r *ProcRunner) watchProcess(
	cmd *exec.Cmd,
	ownedJob *JobObject,
	configPath string,
	errorPath string,
	stderrBuf *ringBuffer,
	stdoutBuf *ringBuffer,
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
		stderrTail := strings.TrimSpace(stderrBuf.String())
		stdoutTail := strings.TrimSpace(stdoutBuf.String())
		rawTail := combineOutputTails(stderrTail, stdoutTail, maxOutputTailBytes)
		if rawTail != "" {
			maskedTail := diag.MaskSecrets(rawTail)
			detail = maskedTail
			reason = orchestrator.ClassifyCoreError(maskedTail)
			if exitCode != 0 {
				log.Printf("runner: xray exited (code %d) with empty error-file; output tail: %s", exitCode, maskedTail)
			}
		} else if exitCode != 0 {
			log.Printf("runner: xray exited (code %d) with empty error-file and empty stdout/stderr", exitCode)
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

// Stop terminates the active xray.exe process idempotently, attempting a
// graceful CTRL_BREAK_EVENT shutdown first (bounded by StopTimeout) so Xray can
// close the Wintun adapter and WFP filters before falling back to force-kill.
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

	if ctx == nil {
		ctx = context.Background()
	}
	timeout := r.cfg.StopTimeout
	if timeout <= 0 {
		timeout = defaultStopTimeout
	}

	gracefulSent := false
	if cmd.Process != nil && cmd.Process.Pid > 0 {
		if err := windows.GenerateConsoleCtrlEvent(windows.CTRL_BREAK_EVENT, uint32(cmd.Process.Pid)); err == nil {
			gracefulSent = true
		}
	}

	if gracefulSent && waitDone != nil {
		graceTimer := time.NewTimer(timeout)
		select {
		case <-waitDone:
			graceTimer.Stop()
			if ownedJob != nil {
				_ = ownedJob.Close()
			}
			return nil
		case <-ctx.Done():
			graceTimer.Stop()
			forceTerminateCore(ownedJob, cmd)
			select {
			case <-waitDone:
			case <-time.After(time.Second):
			}
			return ctx.Err()
		case <-graceTimer.C:
			log.Printf("runner: graceful stop timed out after %s; force-terminating xray.exe (pid=%d)", timeout, cmd.Process.Pid)
		}
	}

	forceTerminateCore(ownedJob, cmd)

	if waitDone == nil {
		return nil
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

func forceTerminateCore(ownedJob *JobObject, cmd *exec.Cmd) {
	if ownedJob != nil {
		_ = ownedJob.Close()
	} else if cmd != nil && cmd.Process != nil {
		_ = cmd.Process.Kill()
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

func combineOutputTails(stderrTail, stdoutTail string, maxBytes int) string {
	switch {
	case stderrTail == "" && stdoutTail == "":
		return ""
	case stderrTail == "":
		if maxBytes > 0 && len(stdoutTail) > maxBytes {
			return stdoutTail[len(stdoutTail)-maxBytes:]
		}
		return stdoutTail
	case stdoutTail == "":
		if maxBytes > 0 && len(stderrTail) > maxBytes {
			return stderrTail[len(stderrTail)-maxBytes:]
		}
		return stderrTail
	}

	if maxBytes <= 0 || len(stdoutTail)+1+len(stderrTail) <= maxBytes {
		return stdoutTail + "\n" + stderrTail
	}

	// Preserve the tail of both streams when their combined size exceeds maxBytes.
	half := maxBytes / 2
	if len(stderrTail) <= half {
		rem := maxBytes - len(stderrTail) - 1
		if rem > 0 && len(stdoutTail) > rem {
			stdoutTail = stdoutTail[len(stdoutTail)-rem:]
		}
	} else if len(stdoutTail) <= half {
		rem := maxBytes - len(stdoutTail) - 1
		if rem > 0 && len(stderrTail) > rem {
			stderrTail = stderrTail[len(stderrTail)-rem:]
		}
	} else {
		stdoutTail = stdoutTail[len(stdoutTail)-half:]
		rem := maxBytes - len(stdoutTail) - 1
		if rem > 0 && len(stderrTail) > rem {
			stderrTail = stderrTail[len(stderrTail)-rem:]
		}
	}
	return stdoutTail + "\n" + stderrTail
}

// ringBuffer is a thread-safe fixed-capacity byte ring buffer that retains the
// last max bytes written to it.
type ringBuffer struct {
	mu   sync.Mutex
	buf  []byte
	max  int
	head int
	full bool
}

func (b *ringBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.max <= 0 || len(p) == 0 {
		return len(p), nil
	}
	if b.buf == nil {
		b.buf = make([]byte, b.max)
	}
	if len(p) >= b.max {
		copy(b.buf, p[len(p)-b.max:])
		b.head = 0
		b.full = true
		return len(p), nil
	}
	n := len(p)
	first := b.max - b.head
	if first > n {
		first = n
	}
	copy(b.buf[b.head:], p[:first])
	if first < n {
		copy(b.buf[0:], p[first:])
	}
	if !b.full && b.head+n >= b.max {
		b.full = true
	}
	b.head = (b.head + n) % b.max
	return len(p), nil
}

func (b *ringBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.buf == nil {
		return ""
	}
	if !b.full {
		return string(b.buf[:b.head])
	}
	out := make([]byte, b.max)
	n := copy(out, b.buf[b.head:])
	copy(out[n:], b.buf[:b.head])
	return string(out)
}
