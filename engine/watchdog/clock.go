// Package watchdog implements the TDD v3.5 ADR-004 tunnel health watchdog:
// monotonic clock epochs, /debug/vars counter polling with gRPC StatsService
// fallback, Phase 2 (64/16 KiB) and locationUrl (<=64 KiB) strictly routed
// through the local probe-inbound SOCKS5 proxy, 16 KiB stall detection,
// two-phase Upload-safe dead-pipe detection, idle-only canary, and 30s
// NetChanged soft-start hysteresis.
package watchdog

import (
	"sync"
	"time"
)

// Clock provides monotonic elapsed durations for watchdog timers/epochs
// and wall-clock timestamps for persistence metadata (e.g. SQLite geo cache).
type Clock interface {
	Now() time.Duration
	WallNow() time.Time
}

// RealClock is a production Clock backed by Go's monotonic time.Since.
type RealClock struct {
	origin time.Time
}

// NewRealClock constructs a RealClock anchored at the current monotonic instant.
func NewRealClock() *RealClock {
	return &RealClock{origin: time.Now()}
}

// Now returns the monotonic duration elapsed since clock creation.
func (c *RealClock) Now() time.Duration {
	return time.Since(c.origin)
}

// WallNow returns the current wall-clock time.
func (c *RealClock) WallNow() time.Time {
	return time.Now()
}

// SyntheticClock is a deterministic, thread-safe monotonic clock for tests
// and trace replays.
type SyntheticClock struct {
	mu      sync.RWMutex
	elapsed time.Duration
	wall    time.Time
}

// NewSyntheticClock constructs a SyntheticClock starting at elapsed=0 and the
// given wall time (defaults to 2026-11-26T00:00:00Z if zero).
func NewSyntheticClock(wall time.Time) *SyntheticClock {
	if wall.IsZero() {
		wall = time.Date(2026, 11, 26, 0, 0, 0, 0, time.UTC)
	}
	return &SyntheticClock{wall: wall}
}

// Now returns the synthetic monotonic duration.
func (c *SyntheticClock) Now() time.Duration {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.elapsed
}

// WallNow returns the synthetic wall-clock time.
func (c *SyntheticClock) WallNow() time.Time {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.wall
}

// Advance moves both the monotonic and wall clocks forward by d (ignored if d < 0).
func (c *SyntheticClock) Advance(d time.Duration) {
	if d < 0 {
		return
	}
	c.mu.Lock()
	c.elapsed += d
	c.wall = c.wall.Add(d)
	c.mu.Unlock()
}

// Set sets the synthetic monotonic elapsed time directly (must be non-negative).
func (c *SyntheticClock) Set(elapsed time.Duration) {
	if elapsed < 0 {
		return
	}
	c.mu.Lock()
	diff := elapsed - c.elapsed
	c.elapsed = elapsed
	c.wall = c.wall.Add(diff)
	c.mu.Unlock()
}
