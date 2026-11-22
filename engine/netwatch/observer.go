package netwatch

import (
	"context"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

// SnapshotProvider reads the current network snapshot from the host platform.
type SnapshotProvider interface {
	Snapshot(ctx context.Context) (Snapshot, error)
}

// ChangeWatcher emits wakeups whenever the host platform reports an interface,
// route, or connectivity change.
type ChangeWatcher interface {
	Watch(ctx context.Context) (<-chan struct{}, error)
}

// PlatformBridge combines SnapshotProvider, ChangeWatcher, and cached-geo
// updates across Windows and Android/non-Windows targets.
type PlatformBridge interface {
	SnapshotProvider
	ChangeWatcher
	SetCachedGeo(country, asn string)
	Close() error
}

// Timer abstracts time.Timer so Observer debounce timing can use real or fake clocks.
type Timer interface {
	C() <-chan time.Time
	Stop() bool
	Reset(d time.Duration) bool
}

type realTimer struct{ t *time.Timer }

func (r realTimer) C() <-chan time.Time        { return r.t.C }
func (r realTimer) Stop() bool                 { return r.t.Stop() }
func (r realTimer) Reset(d time.Duration) bool { return r.t.Reset(d) }
func defaultNewTimer(d time.Duration) Timer    { return realTimer{t: time.NewTimer(d)} }

// ObserverConfig configures a debounced network Observer.
type ObserverConfig struct {
	Provider   SnapshotProvider
	Watcher    ChangeWatcher
	Debounce   time.Duration
	Clock      Clock
	NewTimer   func(time.Duration) Timer
	Initial    *Snapshot
	BufferSize int
}

// Observer monitors network changes from a SnapshotProvider + ChangeWatcher,
// applies 3-second debouncing via Debouncer, and emits rpc.NetChangedEvent on Events().
type Observer struct {
	provider               SnapshotProvider
	watcher                ChangeWatcher
	clock                  Clock
	newTimer               func(time.Duration) Timer
	mu                     sync.Mutex
	debouncer              *Debouncer
	lastEvent              rpc.NetChangedEvent
	hasLast                bool
	events                 chan rpc.NetChangedEvent
	triggerCh, powerWakeCh chan struct{}
}

// NewObserver constructs an Observer from cfg.
func NewObserver(cfg ObserverConfig) *Observer {
	clk := cfg.Clock
	if clk == nil {
		clk = realClock{}
	}
	newTimer := cfg.NewTimer
	if newTimer == nil {
		newTimer = defaultNewTimer
	}
	bufSize := max(cfg.BufferSize, 0)
	if bufSize == 0 {
		bufSize = 16
	}
	return &Observer{
		provider: cfg.Provider, watcher: cfg.Watcher, clock: clk, newTimer: newTimer,
		debouncer: NewDebouncer(Config{Debounce: cfg.Debounce, Clock: clk, Initial: cfg.Initial}),
		events:    make(chan rpc.NetChangedEvent, bufSize),
		triggerCh: make(chan struct{}, 1), powerWakeCh: make(chan struct{}, 1),
	}
}

// Events returns the channel receiving debounced NetChangedEvent notifications.
func (o *Observer) Events() <-chan rpc.NetChangedEvent { return o.events }

// Trigger requests an immediate snapshot re-evaluation by the running Observer.
func (o *Observer) Trigger() { notifyNonBlocking(o.triggerCh) }

// NotifyPowerResume signals an OS wake-from-sleep event (PowerBroadcast resume),
// forcing a fresh NetChanged emission so the orchestrator re-verifies the channel.
func (o *Observer) NotifyPowerResume() { notifyNonBlocking(o.powerWakeCh) }

// Epoch returns the current committed network epoch.
func (o *Observer) Epoch() int64 {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.debouncer.Epoch()
}

// LastEvent returns the most recently emitted NetChangedEvent, if any.
func (o *Observer) LastEvent() (rpc.NetChangedEvent, bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.lastEvent, o.hasLast
}

// Run starts watching for network changes until ctx is canceled.
func (o *Observer) Run(ctx context.Context) error {
	var watchCh <-chan struct{}
	if o.watcher != nil {
		ch, err := o.watcher.Watch(ctx)
		if err != nil {
			return err
		}
		watchCh = ch
	}

	var timer Timer
	var timerCh <-chan time.Time
	defer func() {
		if timer != nil {
			timer.Stop()
		}
	}()

	syncTimer := func() {
		o.mu.Lock()
		deadline, ok := o.debouncer.NextDeadline()
		o.mu.Unlock()
		if !ok {
			if timer != nil {
				timer.Stop()
				timerCh = nil
			}
			return
		}
		wait := max(deadline.Sub(o.clock.Now()), 0)
		if timer == nil {
			timer = o.newTimer(wait)
		} else {
			timer.Reset(wait)
		}
		timerCh = timer.C()
	}

	commit := func(ev rpc.NetChangedEvent, ok bool) {
		if ok {
			o.mu.Lock()
			o.lastEvent, o.hasLast = ev, true
			o.mu.Unlock()
			select {
			case o.events <- ev:
			case <-ctx.Done():
			}
		}
		syncTimer()
	}

	probe := func(force bool) {
		if o.provider == nil {
			return
		}
		snap, err := o.provider.Snapshot(ctx)
		if err != nil {
			return
		}
		o.mu.Lock()
		var ev rpc.NetChangedEvent
		var ok bool
		if force {
			ev, ok = o.debouncer.ForceCommit(snap), true
		} else {
			ev, ok = o.debouncer.Observe(snap)
		}
		o.mu.Unlock()
		commit(ev, ok)
	}

	if o.Epoch() == 0 {
		probe(false)
	}
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case _, ok := <-watchCh:
			if !ok {
				watchCh = nil
				continue
			}
			probe(false)
		case <-o.triggerCh:
			probe(false)
		case <-o.powerWakeCh:
			probe(true)
		case <-timerCh:
			o.mu.Lock()
			ev, ok := o.debouncer.Poll()
			o.mu.Unlock()
			commit(ev, ok)
		}
	}
}

// AndroidNetworkReport carries network state reported by Android's
// ConnectivityManager.registerDefaultNetworkCallback across the gomobile bridge.
type AndroidNetworkReport struct {
	InterfaceName string   `json:"interfaceName"`
	Transport     string   `json:"transport"`
	GatewayIP     string   `json:"gatewayIp,omitempty"`
	DNSServers    []string `json:"dnsServers,omitempty"`
	Country       string   `json:"country,omitempty"`
	ASN           string   `json:"asn,omitempty"`
	Online        bool     `json:"online"`
}

// AndroidBridge adapts push-based Android ConnectivityManager callbacks (and
// non-Windows manual triggers) to PlatformBridge.
type AndroidBridge struct {
	mu           sync.RWMutex
	snapshot     Snapshot
	country, asn string
	screenOff    atomic.Bool
	notifyCh     chan struct{}
	closed       atomic.Bool
}

// NewAndroidBridge creates an AndroidBridge with an optional initial report.
func NewAndroidBridge(initial *AndroidNetworkReport) *AndroidBridge {
	b := &AndroidBridge{notifyCh: make(chan struct{}, 1)}
	if initial != nil {
		b.country, b.asn = strings.TrimSpace(initial.Country), strings.TrimSpace(initial.ASN)
		b.snapshot = reportToSnapshot(*initial, b.country, b.asn)
	}
	return b
}

// ReportNetwork updates the active network snapshot from an Android callback and wakes Watch.
func (b *AndroidBridge) ReportNetwork(report AndroidNetworkReport) {
	b.mu.Lock()
	if c := strings.TrimSpace(report.Country); c != "" {
		b.country = c
	}
	if a := strings.TrimSpace(report.ASN); a != "" {
		b.asn = a
	}
	b.snapshot = reportToSnapshot(report, b.country, b.asn)
	b.mu.Unlock()
	b.signal()
}

// ReportLost marks the default network as offline and signals Watch consumers.
func (b *AndroidBridge) ReportLost() {
	b.mu.Lock()
	b.snapshot = Snapshot{InterfaceName: b.snapshot.InterfaceName, Transport: b.snapshot.Transport, Country: b.country, ASN: b.asn}
	b.mu.Unlock()
	b.signal()
}

// SetCachedGeo updates the cached country and ASN included in fingerprints.
func (b *AndroidBridge) SetCachedGeo(country, asn string) {
	b.mu.Lock()
	b.country, b.asn = strings.TrimSpace(country), strings.TrimSpace(asn)
	b.snapshot.Country, b.snapshot.ASN = b.country, b.asn
	b.mu.Unlock()
	b.signal()
}

// SetScreenOff records Android SCREEN_OFF state for power-aware polling.
func (b *AndroidBridge) SetScreenOff(off bool) { b.screenOff.Store(off) }

// IsScreenOff reports whether Android SCREEN_OFF is currently active.
func (b *AndroidBridge) IsScreenOff() bool { return b.screenOff.Load() }

// Snapshot returns the most recently reported Android network snapshot.
func (b *AndroidBridge) Snapshot(_ context.Context) (Snapshot, error) {
	b.mu.RLock()
	defer b.mu.RUnlock()
	out := b.snapshot
	out.DNSServers = slices.Clone(b.snapshot.DNSServers)
	return out, nil
}

// Watch returns the notification channel signaled on network or geo changes.
func (b *AndroidBridge) Watch(_ context.Context) (<-chan struct{}, error) { return b.notifyCh, nil }

// Close marks the bridge closed.
func (b *AndroidBridge) Close() error { b.closed.Store(true); return nil }

func (b *AndroidBridge) signal() {
	if !b.closed.Load() {
		notifyNonBlocking(b.notifyCh)
	}
}

func notifyNonBlocking(ch chan<- struct{}) {
	select {
	case ch <- struct{}{}:
	default:
	}
}

func reportToSnapshot(r AndroidNetworkReport, cachedCountry, cachedASN string) Snapshot {
	country, asn := strings.TrimSpace(r.Country), strings.TrimSpace(r.ASN)
	if country == "" {
		country = cachedCountry
	}
	if asn == "" {
		asn = cachedASN
	}
	return Snapshot{
		InterfaceName: strings.TrimSpace(r.InterfaceName),
		Transport:     normalizeTransport(rpc.NetworkTransport(r.Transport)),
		GatewayIP:     strings.TrimSpace(r.GatewayIP),
		DNSServers:    NormalizeDNSServers(r.DNSServers),
		Country:       country,
		ASN:           asn,
		Online:        r.Online,
	}
}
