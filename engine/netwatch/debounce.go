package netwatch

import (
	"slices"
	"strings"
	"time"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

// DefaultDebounce is the default 3-second debounce window for Offline and
// NetChanged transitions (api/thresholds.json: offline_debounce_seconds).
const DefaultDebounce = 3 * time.Second

// Clock provides monotonic-compatible timestamps for debounce calculations.
type Clock interface {
	Now() time.Time
}

type realClock struct{}

func (realClock) Now() time.Time { return time.Now() }

// Snapshot represents an observed network state before debouncing.
type Snapshot struct {
	InterfaceName string
	Transport     rpc.NetworkTransport
	GatewayIP     string
	DNSServers    []string
	Country       string
	ASN           string
	Online        bool
}

// Fingerprint computes the deterministic fingerprint for this snapshot.
func (s Snapshot) Fingerprint() string {
	return ComputeFingerprint(FingerprintInput{
		Transport: s.Transport, GatewayIP: s.GatewayIP,
		DNSServers: s.DNSServers, Country: s.Country, ASN: s.ASN,
	})
}

type normalizedSnapshot struct {
	interfaceName string
	transport     rpc.NetworkTransport
	dnsServers    []string
	fingerprint   string
	online        bool
}

func normalizeSnapshot(s Snapshot) normalizedSnapshot {
	fp := ""
	if s.Online {
		fp = s.Fingerprint()
	}
	return normalizedSnapshot{
		interfaceName: strings.TrimSpace(s.InterfaceName),
		transport:     normalizeTransport(s.Transport),
		dnsServers:    NormalizeDNSServers(s.DNSServers),
		fingerprint:   fp,
		online:        s.Online,
	}
}

func (a normalizedSnapshot) equal(b normalizedSnapshot) bool {
	if !a.online && !b.online {
		return true
	}
	return a.online == b.online && a.fingerprint == b.fingerprint && a.interfaceName == b.interfaceName
}

func (n normalizedSnapshot) toEvent(epoch int64) rpc.NetChangedEvent {
	return rpc.NetChangedEvent{
		InterfaceName: n.interfaceName,
		Transport:     n.transport,
		DNSServers:    slices.Clone(n.dnsServers),
		Fingerprint:   n.fingerprint,
		Epoch:         epoch,
		Online:        n.online,
	}
}

// Config configures a Debouncer instance.
type Config struct {
	Debounce time.Duration // Defaults to DefaultDebounce (3s) when <= 0.
	Clock    Clock         // Defaults to time.Now when nil.
	Initial  *Snapshot     // Optional initial baseline without emitting an event.
}

// Debouncer suppresses transient network drops and roaming flaps shorter than
// the debounce window, emitting NetChangedEvent only after a change persists
// for at least Debounce (default 3s).
type Debouncer struct {
	debounce     time.Duration
	clock        Clock
	hasCommitted bool
	committed    normalizedSnapshot
	epoch        int64
	hasPending   bool
	pending      normalizedSnapshot
	pendingSince time.Time
}

// NewDebouncer creates a new Debouncer with the given configuration.
func NewDebouncer(cfg Config) *Debouncer {
	debounce := cfg.Debounce
	if debounce <= 0 {
		debounce = DefaultDebounce
	}
	clk := cfg.Clock
	if clk == nil {
		clk = realClock{}
	}
	d := &Debouncer{debounce: debounce, clock: clk}
	if cfg.Initial != nil {
		d.hasCommitted = true
		d.committed = normalizeSnapshot(*cfg.Initial)
		d.epoch = 1
	}
	return d
}

// Observe records a newly observed network snapshot.
// If no baseline exists yet, it commits immediately as Epoch 1 and returns the event.
// Otherwise, changes are held until they persist for at least Debounce.
func (d *Debouncer) Observe(snap Snapshot) (rpc.NetChangedEvent, bool) {
	now := d.clock.Now()
	norm := normalizeSnapshot(snap)

	if !d.hasCommitted {
		d.hasCommitted = true
		d.committed = norm
		d.epoch = 1
		return norm.toEvent(d.epoch), true
	}
	if norm.equal(d.committed) {
		d.clearPending()
		return rpc.NetChangedEvent{}, false
	}
	if d.hasPending && norm.equal(d.pending) {
		return d.Poll()
	}
	d.hasPending = true
	d.pending = norm
	d.pendingSince = now
	return rpc.NetChangedEvent{}, false
}

// Poll checks whether a pending transition has persisted for at least Debounce.
// If so, it commits the transition, increments Epoch, and returns the event.
func (d *Debouncer) Poll() (rpc.NetChangedEvent, bool) {
	if !d.hasPending || d.clock.Now().Sub(d.pendingSince) < d.debounce {
		return rpc.NetChangedEvent{}, false
	}
	d.committed = d.pending
	d.epoch++
	d.clearPending()
	return d.committed.toEvent(d.epoch), true
}

// ForceCommit commits snap immediately, clears any pending transition,
// increments Epoch, and returns the resulting NetChangedEvent.
// Used on OS wake-from-sleep so channel verification runs even when the
// network fingerprint remains unchanged.
func (d *Debouncer) ForceCommit(snap Snapshot) rpc.NetChangedEvent {
	norm := normalizeSnapshot(snap)
	d.hasCommitted = true
	d.committed = norm
	d.epoch++
	d.clearPending()
	return norm.toEvent(d.epoch)
}

func (d *Debouncer) clearPending() {
	d.hasPending = false
	d.pending = normalizedSnapshot{}
	d.pendingSince = time.Time{}
}

// NextDeadline returns the timestamp when the current pending transition will
// mature, or (zero, false) if no transition is pending.
func (d *Debouncer) NextDeadline() (time.Time, bool) {
	if !d.hasPending {
		return time.Time{}, false
	}
	return d.pendingSince.Add(d.debounce), true
}

// Epoch returns the current committed network epoch.
func (d *Debouncer) Epoch() int64 {
	return d.epoch
}
