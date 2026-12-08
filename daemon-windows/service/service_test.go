//go:build windows

package service

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/sys/windows/svc"
)

func TestParseServiceSDDL(t *testing.T) {
	sd, err := ParseServiceSDDL(DefaultServiceSDDL)
	if err != nil {
		t.Fatalf("ParseServiceSDDL(DefaultServiceSDDL): %v", err)
	}
	if sd == nil {
		t.Fatal("expected non-nil SecurityDescriptor")
	}
	out := sd.String()
	if !strings.Contains(out, "SY") || !strings.Contains(out, "BA") {
		t.Fatalf("expected SY and BA ACEs in service SDDL, got %q", out)
	}

	// Negative tests.
	if _, err := ParseServiceSDDL(""); err == nil {
		t.Fatal("expected error for empty SDDL")
	}
	if _, err := ParseServiceSDDL("NOT_A_VALID_SDDL"); err == nil {
		t.Fatal("expected error for invalid SDDL")
	}
	if err := ApplyServiceDACL(0, DefaultServiceSDDL); err == nil {
		t.Fatal("expected ApplyServiceDACL(0) to fail")
	}
}

func TestDaemonServicePreShutdownGracefulCoreShutdown(t *testing.T) {
	var startupHookCalled atomic.Int32
	var started atomic.Int32
	var shutdownCount atomic.Int32
	var suspendEvents atomic.Int32
	var resumeEvents atomic.Int32

	ds := NewDaemonService(DaemonServiceConfig{
		ServiceName:         DefaultServiceName,
		DisableAutoRecovery: true,
		ShutdownTimeout:     3 * time.Second,
		OnStart: func(_ context.Context) error {
			started.Add(1)
			return nil
		},
		OnShutdown: func(_ context.Context) error {
			shutdownCount.Add(1)
			return nil
		},
		OnPowerEvent: func(suspend bool) {
			if suspend {
				suspendEvents.Add(1)
			} else {
				resumeEvents.Add(1)
			}
		},
	})
	ds.AddStartupHook(func(_ context.Context) error {
		startupHookCalled.Add(1)
		return nil
	})

	reqCh := make(chan svc.ChangeRequest, 8)
	statusCh := make(chan svc.Status, 16)

	done := make(chan struct{})
	var ssec bool
	var errno uint32
	go func() {
		defer close(done)
		ssec, errno = ds.Execute(nil, reqCh, statusCh)
	}()

	// Expect StartPending -> Running with AcceptPreShutdown.
	st1 := readStatus(t, statusCh)
	if st1.State != svc.StartPending {
		t.Fatalf("expected StartPending, got %v", st1.State)
	}
	st2 := readStatus(t, statusCh)
	if st2.State != svc.Running {
		t.Fatalf("expected Running, got %v", st2.State)
	}
	if st2.Accepts&svc.AcceptPreShutdown == 0 {
		t.Fatalf("expected AcceptPreShutdown flag in Running status, got %v", st2.Accepts)
	}
	if startupHookCalled.Load() != 1 || started.Load() != 1 {
		t.Fatalf("expected startup hook and OnStart once, got hook=%d start=%d", startupHookCalled.Load(), started.Load())
	}

	// Interrogate should echo current status.
	reqCh <- svc.ChangeRequest{Cmd: svc.Interrogate, CurrentStatus: st2}
	stInterr := readStatus(t, statusCh)
	if stInterr.State != svc.Running {
		t.Fatalf("expected Running on Interrogate, got %v", stInterr.State)
	}

	// Power events should dispatch suspend and resume callbacks.
	reqCh <- svc.ChangeRequest{Cmd: svc.PowerEvent, EventType: pbtAPMSuspend}
	reqCh <- svc.ChangeRequest{Cmd: svc.PowerEvent, EventType: pbtAPMResumeAuto}

	// Send SERVICE_CONTROL_PRESHUTDOWN and verify graceful shutdown + StopPending -> Stopped.
	reqCh <- svc.ChangeRequest{Cmd: svc.PreShutdown}

	stStopPending := readStatus(t, statusCh)
	if stStopPending.State != svc.StopPending {
		t.Fatalf("expected StopPending on PreShutdown, got %v", stStopPending.State)
	}
	stStopped := readStatus(t, statusCh)
	if stStopped.State != svc.Stopped {
		t.Fatalf("expected Stopped after PreShutdown, got %v", stStopped.State)
	}

	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for Execute to exit after PreShutdown")
	}

	if ssec || errno != 0 {
		t.Fatalf("expected clean exit (false, 0), got (%v, %d)", ssec, errno)
	}
	if shutdownCount.Load() != 1 {
		t.Fatalf("expected OnShutdown to run exactly once, got %d", shutdownCount.Load())
	}
	if suspendEvents.Load() != 1 || resumeEvents.Load() != 1 {
		t.Fatalf("expected 1 suspend and 1 resume power event, got suspend=%d resume=%d", suspendEvents.Load(), resumeEvents.Load())
	}
}

func TestDaemonServiceStartupFailureAbortsCleanly(t *testing.T) {
	var shutdownCalled atomic.Int32
	ds := NewDaemonService(DaemonServiceConfig{
		DisableAutoRecovery: true,
		StartupHooks: []StartupHook{
			func(context.Context) error {
				return errors.New("simulated startup failure")
			},
		},
		OnShutdown: func(context.Context) error {
			shutdownCalled.Add(1)
			return nil
		},
	})

	reqCh := make(chan svc.ChangeRequest, 2)
	statusCh := make(chan svc.Status, 8)
	ssec, errno := ds.Execute(nil, reqCh, statusCh)

	if !ssec || errno == 0 {
		t.Fatalf("expected non-zero service specific error on startup failure, got (%v, %d)", ssec, errno)
	}
	if shutdownCalled.Load() != 1 {
		t.Fatalf("expected OnShutdown cleanup on startup failure, got %d", shutdownCalled.Load())
	}
}

func TestDaemonServiceConsoleRunIdempotentShutdown(t *testing.T) {
	var shutdownCount atomic.Int32
	ds := NewDaemonService(DaemonServiceConfig{
		DisableAutoRecovery: true,
		OnShutdown: func(context.Context) error {
			shutdownCount.Add(1)
			return nil
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(30 * time.Millisecond)
		cancel()
	}()
	if err := ds.Run(ctx, true); err != nil {
		t.Fatalf("Run(console): %v", err)
	}
	// Repeat shutdown trigger is idempotent.
	ds.triggerShutdown()
	if shutdownCount.Load() != 1 {
		t.Fatalf("expected idempotent shutdown count 1, got %d", shutdownCount.Load())
	}
}

func readStatus(t *testing.T, ch <-chan svc.Status) svc.Status {
	t.Helper()
	select {
	case st := <-ch:
		return st
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for svc.Status update")
		return svc.Status{}
	}
}
