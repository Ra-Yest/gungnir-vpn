//go:build windows

package netwatch

import (
	"context"
	"errors"
	"testing"
)

func TestWindowsSnapshotErrorNoDataIsOffline(t *testing.T) {
	snap, err := probeWindowsSnapshotWith(func(_ []byte, _ *uint32) uintptr {
		return errNoData
	})
	if err != nil {
		t.Fatalf("expected ERROR_NO_DATA (232) to map to offline snapshot, got err=%v", err)
	}
	if snap.Online {
		t.Fatalf("expected Online=false for ERROR_NO_DATA, got %+v", snap)
	}

	// Non-ERROR_NO_DATA failures remain errors.
	if _, err := probeWindowsSnapshotWith(func(_ []byte, _ *uint32) uintptr {
		return 5 // ERROR_ACCESS_DENIED
	}); err == nil {
		t.Fatal("expected non-ERROR_NO_DATA failure to return an error")
	}
}

func TestWindowsBridgeWatchRespectsCanceledContextAndCloseCleansAfterFunc(t *testing.T) {
	canceledCtx, cancel := context.WithCancel(context.Background())
	cancel()

	b1 := NewWindowsBridge()
	if _, err := b1.Watch(canceledCtx); !errors.Is(err, context.Canceled) {
		t.Fatalf("expected Watch with canceled context to return context.Canceled, got %v", err)
	}
	_ = b1.Close()

	b2 := NewWindowsBridge()
	if _, err := b2.Watch(context.Background()); err != nil {
		t.Fatalf("Watch(Background) failed: %v", err)
	}
	b2.mu.Lock()
	hasStop := b2.stopAfterFunc != nil
	b2.mu.Unlock()
	if !hasStop {
		t.Fatal("expected Watch to register context.AfterFunc stop hook")
	}
	if err := b2.Close(); err != nil {
		t.Fatalf("Close failed: %v", err)
	}
	b2.mu.Lock()
	stillHasStop := b2.stopAfterFunc != nil
	b2.mu.Unlock()
	if stillHasStop {
		t.Fatal("expected Close to clear stopAfterFunc")
	}
}
