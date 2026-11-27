//go:build windows

package service

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/recovery"
	"golang.org/x/sys/windows/svc"
)

const (
	// DefaultServiceName is the canonical Windows Service name for the Gungnir VPN daemon.
	DefaultServiceName = "GungnirVPNDaemon"

	defaultShutdownTimeout = 15 * time.Second

	pbtAPMSuspend        uint32 = 4
	pbtAPMResumeSuspend  uint32 = 7
	pbtAPMResumeAuto     uint32 = 18
)

// StartupHook is executed during service initialization before entering svc.Running.
// Downstream tasks (such as T-11 stale route/Wintun cleanup) can register hooks here.
type StartupHook func(ctx context.Context) error

// DaemonServiceConfig configures DaemonService lifecycle callbacks.
type DaemonServiceConfig struct {
	ServiceName         string
	RecoveryHook        StartupHook
	RecoveryStateDir    string
	DisableAutoRecovery bool
	StartupHooks        []StartupHook
	OnStart             func(ctx context.Context) error
	OnShutdown          func(ctx context.Context) error
	OnPowerEvent        func(suspend bool)
	ShutdownTimeout     time.Duration
}

// DaemonService implements golang.org/x/sys/windows/svc.Handler with full
// SERVICE_CONTROL_PRESHUTDOWN, power broadcast, and graceful shutdown handling.
type DaemonService struct {
	name            string
	recoveryHook    StartupHook
	startupHooks    []StartupHook
	onStart         func(ctx context.Context) error
	onShutdown      func(ctx context.Context) error
	onPowerEvent    func(suspend bool)
	shutdownTimeout time.Duration

	mu           sync.Mutex
	shutdownOnce sync.Once
	shutdownErr  error
}

var _ svc.Handler = (*DaemonService)(nil)

// NewDaemonService constructs a DaemonService handler.
func NewDaemonService(cfg DaemonServiceConfig) *DaemonService {
	name := cfg.ServiceName
	if name == "" {
		name = DefaultServiceName
	}
	timeout := cfg.ShutdownTimeout
	if timeout <= 0 {
		timeout = defaultShutdownTimeout
	}
	recoveryHook := cfg.RecoveryHook
	if recoveryHook == nil && !cfg.DisableAutoRecovery {
		mgr := recovery.NewManager(recovery.Config{StateDir: cfg.RecoveryStateDir})
		recoveryHook = mgr.StartupCleanup
	}
	hooks := append([]StartupHook(nil), cfg.StartupHooks...)
	return &DaemonService{
		name:            name,
		recoveryHook:    recoveryHook,
		startupHooks:    hooks,
		onStart:         cfg.OnStart,
		onShutdown:      cfg.OnShutdown,
		onPowerEvent:    cfg.OnPowerEvent,
		shutdownTimeout: timeout,
	}
}

// SetRecoveryHook replaces the automatic startup crash recovery hook.
func (s *DaemonService) SetRecoveryHook(fn StartupHook) {
	s.mu.Lock()
	s.recoveryHook = fn
	s.mu.Unlock()
}

// AddStartupHook registers an additional startup hook to run prior to svc.Running.
func (s *DaemonService) AddStartupHook(fn StartupHook) {
	if fn == nil {
		return
	}
	s.mu.Lock()
	s.startupHooks = append(s.startupHooks, fn)
	s.mu.Unlock()
}

// Execute implements svc.Handler for the Windows Service Control Manager (SCM).
func (s *DaemonService) Execute(_ []string, r <-chan svc.ChangeRequest, changes chan<- svc.Status) (bool, uint32) {
	const accepted = svc.AcceptStop | svc.AcceptShutdown | svc.AcceptPreShutdown | svc.AcceptPowerEvent

	changes <- svc.Status{State: svc.StartPending, WaitHint: 5000}

	runCtx, runCancel := context.WithCancel(context.Background())
	defer runCancel()

	if err := s.runStartup(runCtx); err != nil {
		s.triggerShutdown()
		changes <- svc.Status{State: svc.Stopped}
		return true, 1
	}

	changes <- svc.Status{State: svc.Running, Accepts: accepted}

	for req := range r {
		switch req.Cmd {
		case svc.Interrogate:
			changes <- req.CurrentStatus
		case svc.PreShutdown, svc.Stop, svc.Shutdown:
			changes <- svc.Status{
				State:    svc.StopPending,
				WaitHint: uint32(s.shutdownTimeout.Milliseconds()),
			}
			runCancel()
			s.triggerShutdown()
			changes <- svc.Status{State: svc.Stopped}
			return false, 0
		case svc.PowerEvent:
			if s.onPowerEvent != nil {
				switch req.EventType {
				case pbtAPMSuspend:
					s.onPowerEvent(true)
				case pbtAPMResumeAuto, pbtAPMResumeSuspend:
					s.onPowerEvent(false)
				}
			}
		}
	}

	runCancel()
	s.triggerShutdown()
	changes <- svc.Status{State: svc.Stopped}
	return false, 0
}

// Run starts the daemon either under Windows SCM (when running as a Windows Service
// and forceConsole is false) or in interactive console mode until ctx is cancelled.
func (s *DaemonService) Run(ctx context.Context, forceConsole bool) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if !forceConsole {
		if isSvc, err := svc.IsWindowsService(); err == nil && isSvc {
			return svc.Run(s.name, s)
		}
	}

	if err := s.runStartup(ctx); err != nil {
		s.triggerShutdown()
		return err
	}
	<-ctx.Done()
	s.triggerShutdown()
	return s.shutdownErr
}

func (s *DaemonService) runStartup(ctx context.Context) error {
	s.mu.Lock()
	recoveryHook := s.recoveryHook
	hooks := append([]StartupHook(nil), s.startupHooks...)
	s.mu.Unlock()

	if recoveryHook != nil {
		if err := recoveryHook(ctx); err != nil {
			return fmt.Errorf("service: crash recovery failed: %w", err)
		}
	}
	for i, hook := range hooks {
		if err := hook(ctx); err != nil {
			return fmt.Errorf("service: startup hook %d failed: %w", i, err)
		}
	}
	if s.onStart != nil {
		if err := s.onStart(ctx); err != nil {
			return fmt.Errorf("service: start failed: %w", err)
		}
	}
	return nil
}

func (s *DaemonService) triggerShutdown() {
	s.shutdownOnce.Do(func() {
		if s.onShutdown == nil {
			return
		}
		ctx, cancel := context.WithTimeout(context.Background(), s.shutdownTimeout)
		defer cancel()
		s.shutdownErr = s.onShutdown(ctx)
	})
}

// ShutdownError returns any error captured during graceful shutdown.
func (s *DaemonService) ShutdownError() error {
	return s.shutdownErr
}

// ValidateServiceName checks that a Windows service name is non-empty and free of path separators.
func ValidateServiceName(name string) error {
	if name == "" {
		return errors.New("service: service name is empty")
	}
	for _, r := range name {
		if r == '\\' || r == '/' {
			return fmt.Errorf("service: invalid character %q in service name", r)
		}
	}
	return nil
}
