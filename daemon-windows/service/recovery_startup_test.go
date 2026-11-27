//go:build windows

package service

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/recovery"
	"golang.org/x/sys/windows/svc"
)

func TestDaemonServiceAutomaticCrashRecoveryOnStartup(t *testing.T) {
	stateDir := t.TempDir()
	var cmds []string
	mgr := recovery.NewManager(recovery.Config{
		StateDir: stateDir,
		Runner: recoveryCommandFunc(func(_ context.Context, name string, args ...string) (recovery.CommandResult, error) {
			cmds = append(cmds, name)
			return recovery.CommandResult{}, nil
		}),
		InterfaceExists: func(context.Context, string) (bool, error) {
			return true, nil
		},
	})
	if err := mgr.MarkActive(); err != nil {
		t.Fatalf("MarkActive: %v", err)
	}

	var onStartCalled atomic.Int32
	ds := NewDaemonService(DaemonServiceConfig{
		ServiceName:  DefaultServiceName,
		RecoveryHook: mgr.StartupCleanup,
		OnStart: func(context.Context) error {
			onStartCalled.Add(1)
			return nil
		},
	})

	reqCh := make(chan svc.ChangeRequest, 2)
	statusCh := make(chan svc.Status, 8)
	done := make(chan struct{})
	go func() {
		defer close(done)
		ds.Execute(nil, reqCh, statusCh)
	}()

	// StartPending -> Running.
	st1 := readStatus(t, statusCh)
	if st1.State != svc.StartPending {
		t.Fatalf("expected StartPending, got %v", st1.State)
	}
	st2 := readStatus(t, statusCh)
	if st2.State != svc.Running {
		t.Fatalf("expected Running, got %v", st2.State)
	}
	if len(cmds) == 0 {
		t.Fatal("expected crash recovery cleanup commands to execute automatically on startup")
	}
	if onStartCalled.Load() != 1 {
		t.Fatalf("expected OnStart after recovery, got %d", onStartCalled.Load())
	}

	reqCh <- svc.ChangeRequest{Cmd: svc.Stop}
	<-done
}

func TestDaemonServiceRecoveryFailureAbortsStartup(t *testing.T) {
	var onStartCalled atomic.Int32
	ds := NewDaemonService(DaemonServiceConfig{
		RecoveryHook: func(context.Context) error {
			return errors.New("route cleanup failed")
		},
		OnStart: func(context.Context) error {
			onStartCalled.Add(1)
			return nil
		},
	})

	reqCh := make(chan svc.ChangeRequest, 2)
	statusCh := make(chan svc.Status, 8)
	ssec, errno := ds.Execute(nil, reqCh, statusCh)
	if !ssec || errno == 0 {
		t.Fatalf("expected non-zero service error when recovery fails, got (%v, %d)", ssec, errno)
	}
	if onStartCalled.Load() != 0 {
		t.Fatalf("OnStart must not run when startup recovery fails, got %d", onStartCalled.Load())
	}
	_ = time.Millisecond
}

type recoveryCommandFunc func(ctx context.Context, name string, args ...string) (recovery.CommandResult, error)

func (f recoveryCommandFunc) Run(ctx context.Context, name string, args ...string) (recovery.CommandResult, error) {
	return f(ctx, name, args...)
}
