package netwatch

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	// DefaultDebounce is the canonical 3-second debounce for NetChanged bursts (TDD v3.5 ADR-008).
	DefaultDebounce = 3 * time.Second
	// DefaultOfflineDebounce is the >=3s connectivity loss window before emitting Offline (TDD v3.5 Section 4.1).
	DefaultOfflineDebounce = 3 * time.Second
	defaultEventBuffer     = 32
)

var (
	ErrObserverAlreadyRunning = errors.New("netwatch: observer already running")
	ErrObserverStopped        = errors.New("netwatch: observer stopped")
)

// EventKind identifies the type of debounced network or power event emitted by Observer.
type EventKind string

const (
	EventNetChanged   EventKind = "net_changed"
	EventOffline      EventKind = "offline"
	EventPowerSuspend EventKind = "power_suspend"
	EventPowerResume  EventKind = "power_resume"
)

// PowerBroadcastType represents OS sleep/wake transitions delivered by PowerBroadcast hooks.
type PowerBroadcastType string

const (
	PowerSuspend PowerBroadcastType = "suspend"
	PowerResume  PowerBroadcastType = "resume"
)

// NetChangedEvent carries the debounced interface, DNS, fingerprint, and epoch snapshot.
type NetChangedEvent struct {
	IfName      string
	DNS         []string
	GatewayIPs  []string
	Fingerprint Fingerprint
	Epoch       uint64
	Reason      string
}

// OfflineEvent indicates sustained loss of network connectivity (>= 3s).
type OfflineEvent struct {
	Epoch  uint64
	Reason string
}

// PowerEvent indicates an OS PowerBroadcast suspend or resume transition.
type PowerEvent struct {
	Type  PowerBroadcastType
	Epoch uint64
}

// Event is the tagged union delivered over Observer.Events().
type Event struct {
	Kind       EventKind
	Timestamp  time.Time
	NetChanged *NetChangedEvent
	Offline    *OfflineEvent
	Power      *PowerEvent
}

// NetworkProbe queries the current OS network state synchronously.
// Implementations exist per OS and can be mocked in unit tests or driven by platform bridges.
type NetworkProbe interface {
	Snapshot(ctx context.Context) (NetworkSnapshot, error)
}

// PlatformWatcher subscribes to OS-level network change notifications and invokes
// onSignal whenever an interface or route change occurs.
type PlatformWatcher interface {
	Start(ctx context.Context, onSignal func(reason string)) error
	Close() error
}

// ObserverConfig configures Observer debounce windows, platform hooks, and geo enrichment.
type ObserverConfig struct {
	Debounce        time.Duration
	OfflineDebounce time.Duration
	EventBuffer     int
	Probe           NetworkProbe
	Watcher         PlatformWatcher
	GeoProvider     func() (countryCode, asn string)
	Now             func() time.Time
}

type signalMsg struct {
	reason   string
	watcher  bool
	override *NetworkSnapshot
}

// Observer monitors OS network interfaces/routes and power broadcasts, collapsing
// rapid bursts into debounced NetChanged and Offline events via a single-goroutine loop.
type Observer struct {
	cfg     ObserverConfig
	probe   NetworkProbe
	watcher PlatformWatcher

	geoMu      sync.RWMutex
	geoCountry string
	geoASN     string

	events chan Event

	sigCh   chan signalMsg
	powerCh chan PowerBroadcastType

	mu      sync.Mutex
	startup *startupBaseline
	running bool
	cancel  context.CancelFunc
	done    chan struct{}
}

// NewObserver constructs an Observer with defaults aligned to TDD v3.5 ADR-008.
func NewObserver(cfg ObserverConfig) *Observer {
	if cfg.Debounce <= 0 {
		cfg.Debounce = DefaultDebounce
	}
	if cfg.OfflineDebounce <= 0 {
		cfg.OfflineDebounce = DefaultOfflineDebounce
	}
	if cfg.EventBuffer <= 0 {
		cfg.EventBuffer = defaultEventBuffer
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}

	probe := cfg.Probe
	if probe == nil {
		probe = newPlatformProbe()
	}
	watcher := cfg.Watcher
	if watcher == nil {
		watcher = newPlatformWatcher()
	}

	return &Observer{
		cfg:     cfg,
		probe:   probe,
		watcher: watcher,
		events:  make(chan Event, cfg.EventBuffer),
		sigCh:   make(chan signalMsg, 64),
		powerCh: make(chan PowerBroadcastType, 16),
	}
}

// Events returns the read-only stream of debounced network and power events.
func (o *Observer) Events() <-chan Event {
	return o.events
}

// SetGeoHint updates the cached geo country/ASN included in future NetworkFingerprints.
func (o *Observer) SetGeoHint(countryCode, asn string) {
	o.geoMu.Lock()
	defer o.geoMu.Unlock()
	o.geoCountry = strings.ToUpper(strings.TrimSpace(countryCode))
	o.geoASN = strings.ToUpper(strings.TrimSpace(asn))
}

func (o *Observer) readGeoHint() (string, string) {
	if o.cfg.GeoProvider != nil {
		cc, asn := o.cfg.GeoProvider()
		return strings.ToUpper(strings.TrimSpace(cc)), strings.ToUpper(strings.TrimSpace(asn))
	}
	o.geoMu.RLock()
	defer o.geoMu.RUnlock()
	return o.geoCountry, o.geoASN
}

// Start begins watching platform network changes and runs the debounce actor loop.
func (o *Observer) Start(ctx context.Context) error {
	o.mu.Lock()
	if o.running {
		o.mu.Unlock()
		return ErrObserverAlreadyRunning
	}
	runCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	o.startup = nil
	o.running = true
	o.cancel = cancel
	o.done = done
	o.mu.Unlock()

	// Capture before registration so a change during Start is not swallowed.
	var st actorState
	if snap, err := o.probe.Snapshot(runCtx); err == nil && snap.HasConnectivity {
		st.baseline = &startupBaseline{fp: physicalFingerprint(snap)}
		o.mu.Lock()
		o.startup = st.baseline
		o.mu.Unlock()
	}
	if err := o.watcher.Start(runCtx, func(reason string) {
		o.enqueueSignal(reason, true)
	}); err != nil {
		cancel()
		o.mu.Lock()
		o.running = false
		o.cancel = nil
		o.done = nil
		o.mu.Unlock()
		close(done)
		return fmt.Errorf("netwatch: start platform watcher: %w", err)
	}

	// Registration does not replay changes since the initial snapshot.
	if st.baseline != nil {
		if snap, err := o.readSnapshot(runCtx, nil); err == nil {
			// Current can expose this network before the first debounce flush.
			if !snap.HasConnectivity || !st.matchesBaseline(snap) {
				st.baseline = nil
			}
			st.pendingReason = "startup_recheck"
			o.scheduleDebounce(&st, snap)
		}
	}
	go o.run(runCtx, done, st)
	return nil
}

// Stop cancels monitoring, closes platform notification handles, and waits for shutdown.
// Stop is idempotent.
func (o *Observer) Stop() error {
	o.mu.Lock()
	if !o.running {
		o.mu.Unlock()
		return nil
	}
	cancel := o.cancel
	done := o.done
	o.running = false
	o.cancel = nil
	o.done = nil
	o.mu.Unlock()

	cancel()
	err := o.watcher.Close()
	<-done
	return err
}

// NotifySignal injects an interface/route change signal into the debounce loop.
func (o *Observer) NotifySignal(reason string) {
	o.enqueueSignal(reason, false)
}

func (o *Observer) enqueueSignal(reason string, watcher bool) {
	if reason == "" {
		reason = "platform_signal"
	}
	select {
	case o.sigCh <- signalMsg{reason: reason, watcher: watcher}:
	default:
		// Signal queue saturated; existing pending signal will still trigger a fresh probe.
	}
}

// NotifySnapshot injects a platform-provided NetworkSnapshot (for bridge callbacks
// such as future mobile network callbacks) into the same debounce loop.
func (o *Observer) NotifySnapshot(snap NetworkSnapshot, reason string) {
	if reason == "" {
		reason = "bridge_snapshot"
	}
	copied := cloneSnapshot(snap)
	select {
	case o.sigCh <- signalMsg{reason: reason, override: &copied}:
	default:
	}
}

// NotifyPowerBroadcast delivers an OS suspend or resume notification.
func (o *Observer) NotifyPowerBroadcast(kind PowerBroadcastType) {
	select {
	case o.powerCh <- kind:
	default:
	}
}

// Current synchronously probes the active physical network and returns its NetworkFingerprint.
func (o *Observer) Current(ctx context.Context) (NetworkSnapshot, Fingerprint, error) {
	o.mu.Lock()
	startup := o.startup
	o.mu.Unlock()
	snap, err := o.probe.Snapshot(ctx)
	if err != nil {
		return NetworkSnapshot{}, Fingerprint{}, err
	}
	fp := o.fingerprintForSnapshot(snap)
	// The daemon can observe a transient network that the actor never samples.
	if startup != nil && (!snap.HasConnectivity || !startup.matches(snap)) {
		startup.invalid.Store(true)
	}
	return snap, fp, nil
}

func (o *Observer) fingerprintForSnapshot(snap NetworkSnapshot) Fingerprint {
	cc, asn := o.readGeoHint()
	return ComputeFingerprint(FingerprintInput{
		Transport:     snap.Transport,
		InterfaceName: snap.IfName,
		GatewayIPs:    snap.GatewayIPs,
		DNSServers:    snap.DNSServers,
		SSIDHint:      snap.SSIDHint,
		CountryCode:   cc,
		ASN:           asn,
	})
}

// Geo hints may arrive after startup without a physical network change.
func physicalFingerprint(s NetworkSnapshot) Fingerprint {
	return ComputeFingerprint(FingerprintInput{
		Transport: s.Transport, InterfaceName: s.IfName,
		GatewayIPs: s.GatewayIPs, DNSServers: s.DNSServers,
	})
}

// Shared only within one Start; invalidation is irreversible.
type startupBaseline struct {
	fp      Fingerprint
	invalid atomic.Bool
}

type actorState struct {
	baseline              *startupBaseline
	epoch                 uint64
	suspended             bool
	offline               bool
	hasEmittedNet         bool
	forceEmitOnNextOnline bool
	lastEmitted           NetChangedEvent
	pendingReason         string
	latestOverride        *NetworkSnapshot

	debounceTimer *time.Timer
	debounceC     <-chan time.Time
	offlineTimer  *time.Timer
	offlineC      <-chan time.Time
}

func (s *actorState) stopDebounce() {
	if s.debounceTimer != nil {
		s.debounceTimer.Stop()
		s.debounceTimer = nil
	}
	s.debounceC = nil
}

func (s *actorState) resetDebounce(d time.Duration) {
	if s.debounceTimer == nil {
		s.debounceTimer = time.NewTimer(d)
	} else {
		if !s.debounceTimer.Stop() {
			select {
			case <-s.debounceTimer.C:
			default:
			}
		}
		s.debounceTimer.Reset(d)
	}
	s.debounceC = s.debounceTimer.C
}

func (s *actorState) stopOffline() {
	if s.offlineTimer != nil {
		s.offlineTimer.Stop()
		s.offlineTimer = nil
	}
	s.offlineC = nil
}

func (s *actorState) ensureOfflineTimer(d time.Duration) {
	if s.offline || s.offlineTimer != nil {
		return
	}
	s.offlineTimer = time.NewTimer(d)
	s.offlineC = s.offlineTimer.C
}

func (o *Observer) run(ctx context.Context, done chan struct{}, st actorState) {
	defer close(done)

	defer func() {
		st.stopDebounce()
		st.stopOffline()
	}()

	for {
		select {
		case <-ctx.Done():
			return

		case p := <-o.powerCh:
			o.handlePower(ctx, &st, p)

		case sig := <-o.sigCh:
			o.handleSignal(ctx, &st, sig)

		case <-st.debounceC:
			st.debounceTimer = nil
			st.debounceC = nil
			o.flushOnlineDebounce(ctx, &st)

		case <-st.offlineC:
			st.offlineTimer = nil
			st.offlineC = nil
			o.flushOfflineDebounce(ctx, &st)
		}
	}
}

func (o *Observer) handlePower(ctx context.Context, st *actorState, kind PowerBroadcastType) {
	switch kind {
	case PowerSuspend:
		st.suspended = true
		st.stopDebounce()
		st.stopOffline()
		o.emit(ctx, Event{
			Kind:      EventPowerSuspend,
			Timestamp: o.cfg.Now(),
			Power:     &PowerEvent{Type: PowerSuspend, Epoch: st.epoch},
		})
	case PowerResume:
		st.suspended = false
		st.forceEmitOnNextOnline = true
		o.emit(ctx, Event{
			Kind:      EventPowerResume,
			Timestamp: o.cfg.Now(),
			Power:     &PowerEvent{Type: PowerResume, Epoch: st.epoch},
		})
		o.handleSignal(ctx, st, signalMsg{reason: "power_resume"})
	}
}

func (o *Observer) handleSignal(ctx context.Context, st *actorState, sig signalMsg) {
	if st.suspended {
		return
	}
	if !sig.watcher {
		st.baseline = nil
	}
	st.pendingReason = sig.reason
	if sig.override != nil {
		cp := cloneSnapshot(*sig.override)
		st.latestOverride = &cp
	} else {
		st.latestOverride = nil
	}

	snap, err := o.readSnapshot(ctx, st.latestOverride)
	if err != nil {
		return
	}

	o.scheduleDebounce(st, snap)
}

func (st *actorState) matchesBaseline(snap NetworkSnapshot) bool {
	return st.baseline != nil && st.baseline.matches(snap) && !st.baseline.invalid.Load()
}

func (b *startupBaseline) matches(snap NetworkSnapshot) bool {
	current := physicalFingerprint(snap)
	return b.fp.InterfaceName == current.InterfaceName && b.fp.FingerprintID == current.FingerprintID
}

func (o *Observer) scheduleDebounce(st *actorState, snap NetworkSnapshot) {
	if snap.HasConnectivity {
		st.stopOffline()
		st.resetDebounce(o.cfg.Debounce)
		return
	}

	st.stopDebounce()
	st.ensureOfflineTimer(o.cfg.OfflineDebounce)
}

func (o *Observer) flushOnlineDebounce(ctx context.Context, st *actorState) {
	if st.suspended {
		return
	}
	snap, err := o.readSnapshot(ctx, st.latestOverride)
	if err != nil {
		return
	}
	if !snap.HasConnectivity {
		st.ensureOfflineTimer(o.cfg.OfflineDebounce)
		return
	}

	if !st.offline && !st.forceEmitOnNextOnline && st.matchesBaseline(snap) {
		return
	}
	st.baseline = nil
	fp := o.fingerprintForSnapshot(snap)
	dns := canonicalizeAddrList(snap.DNSServers)
	gateways := canonicalizeAddrList(snap.GatewayIPs)

	changed := !st.hasEmittedNet ||
		st.offline ||
		st.forceEmitOnNextOnline ||
		st.lastEmitted.IfName != fp.InterfaceName ||
		st.lastEmitted.Fingerprint.FingerprintID != fp.FingerprintID ||
		!slices.Equal(st.lastEmitted.DNS, dns)

	if !changed {
		return
	}

	st.epoch++
	st.offline = false
	st.hasEmittedNet = true
	st.forceEmitOnNextOnline = false
	ev := NetChangedEvent{
		IfName:      fp.InterfaceName,
		DNS:         dns,
		GatewayIPs:  gateways,
		Fingerprint: fp,
		Epoch:       st.epoch,
		Reason:      st.pendingReason,
	}
	st.lastEmitted = ev
	o.emit(ctx, Event{
		Kind:       EventNetChanged,
		Timestamp:  o.cfg.Now(),
		NetChanged: &ev,
	})
}

func (o *Observer) flushOfflineDebounce(ctx context.Context, st *actorState) {
	if st.suspended || st.offline {
		return
	}
	snap, err := o.readSnapshot(ctx, st.latestOverride)
	if err != nil {
		return
	}
	if snap.HasConnectivity {
		st.resetDebounce(o.cfg.Debounce)
		return
	}

	st.offline = true
	st.epoch++
	ev := OfflineEvent{
		Epoch:  st.epoch,
		Reason: st.pendingReason,
	}
	o.emit(ctx, Event{
		Kind:      EventOffline,
		Timestamp: o.cfg.Now(),
		Offline:   &ev,
	})
}

func (o *Observer) readSnapshot(ctx context.Context, override *NetworkSnapshot) (NetworkSnapshot, error) {
	if override != nil {
		return cloneSnapshot(*override), nil
	}
	return o.probe.Snapshot(ctx)
}

func (o *Observer) emit(ctx context.Context, ev Event) {
	select {
	case o.events <- ev:
	case <-ctx.Done():
	}
}

func cloneSnapshot(s NetworkSnapshot) NetworkSnapshot {
	cp := s
	cp.GatewayIPs = append([]string(nil), s.GatewayIPs...)
	cp.DNSServers = append([]string(nil), s.DNSServers...)
	return cp
}
