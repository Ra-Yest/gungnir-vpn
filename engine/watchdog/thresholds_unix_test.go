//go:build !windows

package watchdog

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
)

func TestLoadThresholdsFile_RejectsFIFOWithoutBlocking(t *testing.T) {
	dir := t.TempDir()
	fifoPath := filepath.Join(dir, DefaultThresholdsFileName)
	if err := syscall.Mkfifo(fifoPath, 0o600); err != nil {
		t.Fatalf("syscall.Mkfifo: %v", err)
	}

	loadErrCh := make(chan error, 1)
	go func() {
		_, err := LoadThresholdsFile(fifoPath)
		loadErrCh <- err
	}()

	select {
	case err := <-loadErrCh:
		if err == nil {
			t.Fatal("expected LoadThresholdsFile to reject FIFO without writer")
		}
		if errors.Is(err, os.ErrNotExist) {
			t.Fatalf("expected non-ErrNotExist rejection for FIFO, got %v", err)
		}
	case <-time.After(1 * time.Second):
		t.Fatal("LoadThresholdsFile blocked on FIFO without writer")
	}

	clk := NewSyntheticClock(time.Time{})
	wd := New(Config{
		Clock:          clk,
		ThresholdsPath: fifoPath,
		Prober:         &stubProber{headFn: func(context.Context, ProbeEndpoint, string) error { return errors.New("head fail") }},
		DirectProber:   DirectProberFunc(func(context.Context) (bool, error) { return true, nil }),
	})
	defer func() { _ = wd.Close() }()

	startErrCh := make(chan error, 1)
	go func() {
		startErrCh <- wd.StartSession(context.Background(), SessionConfig{
			EntryID:       "entry-fifo-fallback",
			OutboundTag:   "proxy",
			Ports:         patcher.AllocatedPorts{ProbePort: 19220},
			StatsOverride: &fakeStatsSource{},
			DisableLoop:   true,
		})
	}()

	select {
	case err := <-startErrCh:
		if err != nil {
			t.Fatalf("StartSession(fifo): %v", err)
		}
	case <-time.After(1 * time.Second):
		t.Fatal("StartSession blocked on FIFO thresholds.json without writer")
	}
}
