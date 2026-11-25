//go:build windows

package netwatch

import (
	"context"
	"testing"
)

func TestWindowsWatcherAndProbeLifecycle(t *testing.T) {
	t.Parallel()

	probe := newPlatformProbe()
	snap, err := probe.Snapshot(context.Background())
	if err != nil {
		t.Fatalf("windows probe.Snapshot failed: %v", err)
	}
	if snap.HasConnectivity && snap.IfName == "" {
		t.Fatalf("expected non-empty IfName when HasConnectivity=true: %+v", snap)
	}

	w := newPlatformWatcher()
	if err := w.Start(context.Background(), func(string) {}); err != nil {
		t.Fatalf("windowsWatcher.Start failed: %v", err)
	}
	if err := w.Close(); err != nil {
		t.Fatalf("windowsWatcher.Close failed: %v", err)
	}
	// Idempotent close.
	if err := w.Close(); err != nil {
		t.Fatalf("second windowsWatcher.Close failed: %v", err)
	}
}
