package orchestrator

import (
	"context"
	"errors"
	"fmt"
	"log"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/netwatch"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
	"github.com/gungnir-vpn/gungnir-vpn/engine/watchdog"
)

const (
	defaultPingURL               = "https://www.gstatic.com/generate_204"
	maxFailoverEntriesPerAttempt = 8
)

var (
	ErrActorClosed        = errors.New("orchestrator: actor is closed")
	ErrInvalidArgument    = errors.New("orchestrator: invalid argument")
	ErrNoServersAvailable = errors.New("orchestrator: no servers available")
	ErrHwidResetForbidden = errors.New("orchestrator: subscription enforces always_hwid_enabled")
	ErrConfirmationNeeded = errors.New("orchestrator: confirmation required")
)

// Phase2Params describes the active tunnel parameters passed to Phase2Verifier.
type Phase2Params struct {
	EntryID        string
	OutboundTag    string
	ProbePort      int
	ProbeAuth      patcher.ProbeAuth
	Profile        enginev1.WatchdogPowerProfile
	Timeout        time.Duration
	IsAfterApply   bool
	IsAfterNetSwap bool
}

// Phase2Outcome reports the result of Phase 2 verification and optional locationUrl lookup.
type Phase2Outcome struct {
	Passed      bool
	ReasonCode  enginev1.ReasonCode
	Detail      string
	ExitIP      string
	CountryCode string
	LatencyMs   int32
	FirstByteAt time.Time
}

// Phase2Verifier runs Phase 2 (64/16 KiB + locationUrl via probe-inbound) asynchronously.
type Phase2Verifier interface {
	Verify(ctx context.Context, params Phase2Params) Phase2Outcome
}

// Phase2VerifierFunc adapts a function to Phase2Verifier.
type Phase2VerifierFunc func(ctx context.Context, params Phase2Params) Phase2Outcome

func (f Phase2VerifierFunc) Verify(ctx context.Context, params Phase2Params) Phase2Outcome {
	return f(ctx, params)
}

// WatchdogStartParams carries runtime details passed to an optional WatchdogHooks implementation (T-07).
type WatchdogStartParams struct {
	EntryID     string
	OutboundTag string
	PoolTags    []string
	Ports       patcher.AllocatedPorts
	ProbeAuth   patcher.ProbeAuth
	Profile     enginev1.WatchdogPowerProfile
	SoftStart   time.Duration
}

// WatchdogHooks allows T-07 (engine/watchdog) to plug into the actor lifecycle.
type WatchdogHooks interface {
	OnTunnelStarted(ctx context.Context, params WatchdogStartParams) error
	OnTunnelStopped()
	OnNetChanged(softStart time.Duration)
}

// ZapretHooks allows Windows Zapret management (T-15) to plug into VPN/Zapret/Hybrid modes.
type ZapretHooks interface {
	StartForMode(ctx context.Context, mode enginev1.ConnectionMode, patch *patcher.PatchResult) error
	Stop(ctx context.Context) error
	Status(ctx context.Context) *enginev1.ZapretStatus
}

// EventListener receives engine events produced by the actor.
type EventListener func(*enginev1.EngineEvent)

type actorConfig struct {
	store       *store.Store
	subStore    *store.SubscriptionStore
	vault       *store.Vault
	adapter     libxray.Adapter
	patcher     *patcher.Patcher
	runner      CoreRunner
	netwatch    *netwatch.Observer
	fetcher     *netwatch.Fetcher
	parser      *subscription.Parser
	phase2      Phase2Verifier
	watchdog    WatchdogHooks
	wd          *watchdog.Watchdog
	wdSignals   <-chan watchdog.Signal
	routing     RoutingClient
	zapret                       ZapretHooks
	timers                       Timers
	hasExplicitNetChangedSoftStart bool
	now                          func() time.Time
	prewarm     *PrewarmCache
	pingURL     string
	zapretDir   string
	deviceOS    string
	verOS       string
	deviceModel string
	listeners   []EventListener
}

// Option configures an Actor via extensible functional options.
type Option func(*actorConfig)

func WithStore(s *store.Store) Option { return func(c *actorConfig) { c.store = s } }
func WithSubscriptionStore(ss *store.SubscriptionStore) Option {
	return func(c *actorConfig) { c.subStore = ss }
}
func WithVault(v *store.Vault) Option                 { return func(c *actorConfig) { c.vault = v } }
func WithLibXray(a libxray.Adapter) Option            { return func(c *actorConfig) { c.adapter = a } }
func WithPatcher(p *patcher.Patcher) Option           { return func(c *actorConfig) { c.patcher = p } }
func WithCoreRunner(r CoreRunner) Option              { return func(c *actorConfig) { c.runner = r } }
func WithNetwatch(o *netwatch.Observer) Option        { return func(c *actorConfig) { c.netwatch = o } }
func WithFetcher(f *netwatch.Fetcher) Option          { return func(c *actorConfig) { c.fetcher = f } }
func WithParser(p *subscription.Parser) Option        { return func(c *actorConfig) { c.parser = p } }
func WithPhase2Verifier(v Phase2Verifier) Option      { return func(c *actorConfig) { c.phase2 = v } }
func WithWatchdogHooks(w WatchdogHooks) Option        { return func(c *actorConfig) { c.watchdog = w } }
func WithWatchdog(w *watchdog.Watchdog) Option        { return func(c *actorConfig) { c.wd = w } }
func WithWatchdogSignals(ch <-chan watchdog.Signal) Option {
	return func(c *actorConfig) { c.wdSignals = ch }
}
func WithRoutingClient(r RoutingClient) Option { return func(c *actorConfig) { c.routing = r } }
func WithZapretHooks(z ZapretHooks) Option     { return func(c *actorConfig) { c.zapret = z } }
func WithTimers(t Timers) Option {
	return func(c *actorConfig) {
		c.timers = t
		c.hasExplicitNetChangedSoftStart = t.NetChangedSoftStart > 0
	}
}

// WithNetChangedSoftStart explicitly overrides the NetChanged soft-start hysteresis duration.
// Passing d <= 0 clears any explicit override so the actor inherits the active watchdog profile.
func WithNetChangedSoftStart(d time.Duration) Option {
	return func(c *actorConfig) {
		if d > 0 {
			c.timers.NetChangedSoftStart = d
			c.hasExplicitNetChangedSoftStart = true
			return
		}
		c.timers.NetChangedSoftStart = 0
		c.hasExplicitNetChangedSoftStart = false
	}
}
func WithClock(now func() time.Time) Option           { return func(c *actorConfig) { c.now = now } }
func WithPrewarmCache(p *PrewarmCache) Option         { return func(c *actorConfig) { c.prewarm = p } }
func WithProbeURL(u string) Option                    { return func(c *actorConfig) { c.pingURL = u } }
func WithZapretDir(dir string) Option                 { return func(c *actorConfig) { c.zapretDir = dir } }
func WithEventListener(fn EventListener) Option {
	return func(c *actorConfig) {
		if fn != nil {
			c.listeners = append(c.listeners, fn)
		}
	}
}
func WithDeviceMetadata(osName, osVer, model string) Option {
	return func(c *actorConfig) {
		c.deviceOS = osName
		c.verOS = osVer
		c.deviceModel = model
	}
}

type actorState struct {
	state                    State
	mode                     enginev1.ConnectionMode
	reason                   enginev1.ReasonCode
	detail                   string
	activeSubID              string
	activeEntryID            string
	activeTag                string
	activeLatencyMs          int32
	exitIP                   string
	exitCountryCode          string
	previousExitIP           string
	connectedSince           int64
	probeCompleted           uint32
	probeTotal               uint32
	network                  netwatch.Fingerprint
	settings                 *enginev1.Settings
	prevWorkingSettings      *enginev1.Settings
	prevWorkingMode          enginev1.ConnectionMode
	prevWorkingEntryID        string
	prevWorkingTag            string
	prevWorkingOverrideActive bool
	prevWorkingUserPinned     bool
	prevWorkingPinnedBalancer string
	prevWorkingPinnedNode     string
	activePatch               *patcher.PatchResult
	coreOwnerEntryID          string
	activeBalancerTag         string
	pinnedBalancerTag         string
	pinnedNodeTag             string
	overrideActive            bool
	userPinnedOverride        bool
	fromApplying              bool
	fromNetSwap               bool
	watchdogActive            bool
	activeWatchdogSessionID   uint64
	activeWatchdogNetEpoch    uint64
	watchdogEpochInvalidated  bool
	phase2AttemptID           uint64
	consecutiveStartFailures  int
	clearTagPersistFailures   int
	clearOverrideRPCDone      bool
	overrideInFlight          bool
	lastCoreCrashReason       enginev1.ReasonCode
	lastCoreCrashDetail       string
	explicitConnect           bool
	connectEntryID            string
	connectTargetTag          string
	connectNeedsCandidateSelection bool
	zapretStartPending        bool
	disconnectPending         bool
	selectServerSeq           uint64
	generation                uint64
	timing                   SessionTiming
	ring                     *timelineRing
	quarantine               *QuarantineTracker
	flapGuard                *FlapGuard
	backoff                  *ExponentialBackoff
	attemptedEntries         map[string]bool
	standbyPool              *standbyPoolCache
	standbyReqSeq            uint64
	standbyPublishedSeq      uint64
	standbyStoreRetryCount   int
	clearOverrideSeq         uint64
	clearOverrideToken       uint64
	balancerInfoSeq          uint64
	driftObservedSeq         uint64
	driftResolvedSeq         uint64
	driftRepairSeq           uint64
	driftRepairToken         uint64
	driftedTargets           map[string]bool
	driftCheckSeq            uint64
	driftCheckToken          uint64
	lastDegradedNodeTag      string
	pendingAutoSwitch        *pendingAutoSwitchState
	lastAutoSwitch           *enginev1.WatchdogAutoSwitch
	lastPublishedWatchdog    *enginev1.WatchdogStatus
	lastStandbyEmitAt        time.Time
	lastTimelineStandbyTag   string
	lastZapretSwitchAt       int64

	zapretTimer       *time.Timer
	zapretC           <-chan time.Time
	nextZapretCheckAt time.Time
	phase2Timer   *time.Timer
	phase2C       <-chan time.Time
	rollbackTimer *time.Timer
	rollbackC     <-chan time.Time
	offlineTimer  *time.Timer
	offlineC      <-chan time.Time
	failoverTimer *time.Timer
	failoverC     <-chan time.Time
	driftTimer    *time.Timer
	driftC        <-chan time.Time

	coreExited <-chan CoreExitInfo

	opCancel           context.CancelFunc
	phase2Cancel       context.CancelFunc
	pingCancel         context.CancelFunc
	pingOpID           string
	pendingConnectResp chan<- connectOutcome
}

type connectOutcome struct {
	status *enginev1.EngineStatus
	err    error
}

type actorTestHooks struct {
	beforePostCoreStarted func(gen uint64)
	afterPostCoreStarted  func(gen uint64)
	betweenCleanupStops   func(launchID uint64)
	afterCleanupUnowned   func(launchID uint64)
}

// Actor owns the canonical FSM state in a single goroutine and coordinates
// libXray, patcher, SQLite store, netwatch, CoreRunner, and optional Watchdog/Zapret hooks.
type Actor struct {
	cfg       actorConfig
	cmdCh     chan func(*actorState)
	wdSyncCh  chan struct{}
	ctx       context.Context
	cancel    context.CancelFunc
	doneCh    chan struct{}
	closeOnce sync.Once

	listenerMu        sync.RWMutex
	listeners         []EventListener
	routingMu         sync.Mutex
	runnerMu          sync.Mutex
	runnerLaunchSeq   uint64
	runnerLaunchID    uint64
	activeLaunchID    atomic.Uint64
	zapretMu          sync.Mutex
	zapretOwnerSeq    uint64
	zapretOwnerID     uint64
	zapretMode        enginev1.ConnectionMode
	stopUnconfirmed   atomic.Bool
	coreSessionActive atomic.Bool
	latestGen         atomic.Uint64
	testHooks         actorTestHooks
}

func (a *Actor) bumpGeneration(st *actorState) uint64 {
	st.generation++
	st.driftCheckToken = 0
	st.standbyStoreRetryCount = 0
	st.clearOverrideToken = 0
	st.driftRepairToken = 0
	st.driftObservedSeq = 0
	st.driftResolvedSeq = 0
	st.driftedTargets = nil
	st.lastDegradedNodeTag = ""
	st.lastTimelineStandbyTag = ""
	a.latestGen.Store(st.generation)
	return st.generation
}

// NewActor constructs and starts the single-goroutine orchestrator actor.
func NewActor(opts ...Option) (*Actor, error) {
	cfg := actorConfig{
		timers:      DefaultTimers(),
		now:         time.Now,
		prewarm:     NewPrewarmCache(),
		pingURL:     defaultPingURL,
		deviceOS:    "Windows",
		verOS:       "10",
		deviceModel: "Desktop",
	}
	for _, opt := range opts {
		if opt != nil {
			opt(&cfg)
		}
	}
	if cfg.adapter == nil {
		cfg.adapter = libxray.NewNativeAdapter()
	}
	if cfg.patcher == nil {
		cfg.patcher = patcher.New(cfg.adapter)
	}
	if cfg.parser == nil {
		cfg.parser = subscription.NewParser(cfg.adapter)
	}
	if cfg.fetcher == nil {
		cfg.fetcher = netwatch.NewFetcher(netwatch.FetcherConfig{Now: cfg.now})
	}
	if cfg.runner == nil {
		cfg.runner = NewInProcRunner(cfg.adapter)
	}
	if cfg.routing == nil {
		cfg.routing = NewGRPCRoutingClient(nil)
	}
	if cfg.wd != nil {
		wa := NewWatchdogAdapter(cfg.wd)
		if cfg.watchdog == nil {
			cfg.watchdog = wa
		}
		if cfg.phase2 == nil {
			cfg.phase2 = wa
		}
		if cfg.wdSignals == nil {
			cfg.wdSignals = cfg.wd.Signals()
		}
	}
	if cfg.store != nil {
		if cfg.subStore == nil {
			ss, err := store.NewSubscriptionStore(cfg.store)
			if err != nil {
				return nil, err
			}
			cfg.subStore = ss
		}
		if cfg.vault == nil {
			v, err := store.NewVault(cfg.store)
			if err != nil {
				return nil, err
			}
			cfg.vault = v
		}
	}
	if cfg.timers.ConsecutiveStartFailuresForFault <= 0 {
		cfg.timers.ConsecutiveStartFailuresForFault = 3
	}
	if cfg.timers.Phase2VerifyTimeout <= 0 {
		cfg.timers.Phase2VerifyTimeout = 6 * time.Second
	}
	if cfg.timers.ApplyingRollbackTimeout <= 0 {
		cfg.timers.ApplyingRollbackTimeout = 15 * time.Second
	}
	if cfg.timers.OfflineDebounce <= 0 {
		cfg.timers.OfflineDebounce = 3 * time.Second
	}
	if cfg.timers.NetChangedSoftStart <= 0 {
		cfg.timers.NetChangedSoftStart = DefaultTimers().NetChangedSoftStart
	}
	if cfg.timers.StandbyTTL <= 0 {
		cfg.timers.StandbyTTL = DefaultTimers().StandbyTTL
	}

	initCtx := context.Background()
	sess, err := loadSessionState(initCtx, cfg.store)
	if err != nil {
		return nil, err
	}
	ring := newTimelineRing(defaultTimelineRingCapacity)
	if cfg.store != nil {
		if rows, qErr := queryTimelineDB(initCtx, cfg.store, defaultTimelineRingCapacity, 0); qErr == nil {
			for i := len(rows) - 1; i >= 0; i-- {
				ring.push(rows[i])
			}
		}
	}

	var initFP netwatch.Fingerprint
	if cfg.netwatch != nil {
		if _, fp, cErr := cfg.netwatch.Current(initCtx); cErr == nil {
			initFP = fp
		}
	}

	ctx, cancel := context.WithCancel(context.Background())
	a := &Actor{
		cfg:       cfg,
		cmdCh:     make(chan func(*actorState), 128),
		wdSyncCh:  make(chan struct{}, 1),
		ctx:       ctx,
		cancel:    cancel,
		doneCh:    make(chan struct{}),
		listeners: slices.Clone(cfg.listeners),
	}

	initial := &actorState{
		state:         StateIdle,
		mode:          sess.ActiveMode,
		activeSubID:   sess.ActiveSubscriptionID,
		activeEntryID: sess.ActiveEntryID,
		settings:      sess.Settings,
		network:       initFP,
		ring:          ring,
		quarantine:    NewQuarantineTracker(cfg.timers.QuarantineBackoff),
		flapGuard:     NewFlapGuard(cfg.timers.MinSwitchInterval, cfg.timers.FlapGuardSwitches, cfg.timers.FlapGuardWindow),
		backoff:       NewExponentialBackoff(cfg.timers.BackoffInitial, cfg.timers.BackoffMax),
	}

	go a.runLoop(initial)
	if cfg.zapret != nil {
		if setter, ok := cfg.zapret.(interface{ SetOnWatchdogUpdate(func()) }); ok {
			setter.SetOnWatchdogUpdate(a.requestWatchdogTelemetrySync)
		}
	}
	if cfg.netwatch != nil {
		go a.bridgeNetwatch(cfg.netwatch.Events())
	}
	if cfg.wdSignals != nil {
		go a.bridgeWatchdog(cfg.wdSignals)
	}
	return a, nil
}

// AddListener registers an EngineEvent callback and returns an unsubscribe function.
func (a *Actor) AddListener(fn EventListener) func() {
	if fn == nil {
		return func() {}
	}
	a.listenerMu.Lock()
	idx := len(a.listeners)
	a.listeners = append(a.listeners, fn)
	a.listenerMu.Unlock()
	return func() {
		a.listenerMu.Lock()
		if idx >= 0 && idx < len(a.listeners) {
			a.listeners[idx] = nil
		}
		a.listenerMu.Unlock()
	}
}

func (a *Actor) emitEvent(ev *enginev1.EngineEvent) {
	if ev == nil {
		return
	}
	if ev.TimestampUnixMs == 0 {
		ev.TimestampUnixMs = a.cfg.now().UnixMilli()
	}
	a.listenerMu.RLock()
	ls := slices.Clone(a.listeners)
	a.listenerMu.RUnlock()
	for _, fn := range ls {
		if fn != nil {
			fn(ev)
		}
	}
}

// Close shuts down the actor goroutine cleanly and stops any active core.
func (a *Actor) Close() error {
	a.closeOnce.Do(func() {
		a.cancel()
		<-a.doneCh
	})
	return nil
}

func (a *Actor) do(ctx context.Context, fn func(*actorState)) error {
	if ctx == nil {
		ctx = context.Background()
	}
	select {
	case <-a.ctx.Done():
		return ErrActorClosed
	case <-ctx.Done():
		return ctx.Err()
	case a.cmdCh <- fn:
		return nil
	}
}

func (a *Actor) post(fn func(*actorState)) {
	select {
	case <-a.ctx.Done():
	case a.cmdCh <- fn:
	}
}

func (a *Actor) requestWatchdogTelemetrySync() {
	select {
	case a.wdSyncCh <- struct{}{}:
	default:
	}
}

func (a *Actor) runLoop(st *actorState) {
	defer close(a.doneCh)
	defer func() {
		stopTimer(&st.phase2Timer, &st.phase2C)
		stopTimer(&st.rollbackTimer, &st.rollbackC)
		stopTimer(&st.offlineTimer, &st.offlineC)
		stopTimer(&st.failoverTimer, &st.failoverC)
		stopTimer(&st.driftTimer, &st.driftC)
		stopTimer(&st.zapretTimer, &st.zapretC)
		cancelFn(&st.opCancel)
		cancelFn(&st.phase2Cancel)
		cancelFn(&st.pingCancel)
		st.coreExited = nil
		if a.cfg.watchdog != nil {
			a.cfg.watchdog.OnTunnelStopped()
		}
		_ = a.stopRunner(context.Background())
		_ = a.stopZapretAll(context.Background())
	}()

	for {
		select {
		case <-a.ctx.Done():
			return

		case fn := <-a.cmdCh:
			if fn != nil {
				fn(st)
			}

		case <-a.wdSyncCh:
			a.syncWatchdogTelemetry(st)

		case exitInfo := <-st.coreExited:
			st.coreExited = nil
			a.handleCoreExited(st, exitInfo)

		case <-st.zapretC:
			st.zapretTimer, st.zapretC = nil, nil
			st.nextZapretCheckAt = time.Time{}
			switch st.state {
			case StateConnectedVerified, StateConnectedUnverified, StateVerifying, StateDegraded:
				a.checkZapretStrategy(st)
			}
		case <-st.phase2C:
			st.phase2Timer = nil
			st.phase2C = nil
			a.handlePhase2Result(st, st.generation, st.phase2AttemptID, Phase2Outcome{
				Passed:     false,
				ReasonCode: enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT,
				Detail:     "phase 2 verification timeout",
			})

		case <-st.rollbackC:
			st.rollbackTimer = nil
			st.rollbackC = nil
			a.handleApplyTimeout(st)

		case <-st.offlineC:
			st.offlineTimer = nil
			st.offlineC = nil
			a.handleOfflineTimeout(st)

		case <-st.failoverC:
			st.failoverTimer = nil
			st.failoverC = nil
			a.handleFailoverTick(st)

		case <-st.driftC:
			st.driftTimer = nil
			st.driftC = nil
			if st.driftCheckToken != 0 {
				break
			}
			st.driftCheckSeq++
			token := st.driftCheckSeq
			st.driftCheckToken = token
			gen := st.generation
			go func() {
				defer func() {
					a.post(func(cur *actorState) {
						if cur.driftCheckToken == token {
							cur.driftCheckToken = 0
						}
						if cur.generation == gen {
							a.armDriftTimer(cur)
						}
					})
				}()
				dCtx, dCancel := context.WithTimeout(a.ctx, 2*time.Second)
				defer dCancel()
				_ = a.CheckBalancerDrift(dCtx)
			}()
		}
	}
}

func (a *Actor) bridgeNetwatch(events <-chan netwatch.Event) {
	if events == nil {
		return
	}
	for {
		select {
		case <-a.ctx.Done():
			return
		case ev, ok := <-events:
			if !ok {
				return
			}
			switch ev.Kind {
			case netwatch.EventOffline:
				_ = a.ReportNetworkLost(a.ctx)
			case netwatch.EventPowerSuspend:
				_ = a.ReportOsSuspend(a.ctx)
			case netwatch.EventNetChanged:
				if ev.NetChanged != nil {
					_ = a.ReportNetChanged(a.ctx, *ev.NetChanged)
				}
			}
		}
	}
}

func (a *Actor) transition(
	st *actorState,
	event Event,
	gctx GuardContext,
	reason enginev1.ReasonCode,
	detail string,
) (TransitionResult, error) {
	gctx.FaultThreshold = a.cfg.timers.ConsecutiveStartFailuresForFault
	res, err := EvaluateTransition(st.state, event, gctx)
	if err != nil {
		return TransitionResult{}, err
	}

	prev := st.state
	st.state = res.To
	a.coreSessionActive.Store((IsActiveState(res.To) && res.To != StateProbing) || res.To == StateStopping)
	st.reason = reason
	st.detail = detail
	if detail != "" && (reason != enginev1.ReasonCode_REASON_CODE_UNSPECIFIED || res.To == StateFault || res.To == StateAttention) {
		log.Printf("orchestrator: %s %s -> %s reason=%s detail=%q", res.TransitionID, prev, res.To, reason, detail)
	} else {
		log.Printf("orchestrator: %s %s -> %s reason=%s", res.TransitionID, prev, res.To, reason)
	}

	summary := res.Action
	if detail != "" {
		summary = detail
	}
	tl := &enginev1.TimelineEntry{
		TimestampUnixMs: a.cfg.now().UnixMilli(),
		FromState:       prev.ToProto(),
		ToState:         res.To.ToProto(),
		ReasonCode:      reason,
		TransitionId:    res.TransitionID,
		Summary:         summary,
	}
	if id, dbErr := appendTimelineDB(a.ctx, a.cfg.store, tl); dbErr == nil && id > 0 {
		tl.Id = id
	}
	storedTL := st.ring.push(tl)
	statusSnap := a.buildStatus(st)
	a.recordPublishedWatchdogLocked(st, statusSnap.GetWatchdog())

	a.emitEvent(&enginev1.EngineEvent{
		Payload: &enginev1.EngineEvent_StateChanged{
			StateChanged: &enginev1.StateChangedEvent{
				PreviousState: prev.ToProto(),
				CurrentState:  res.To.ToProto(),
				ReasonCode:    reason,
				TransitionId:  res.TransitionID,
				Status:        statusSnap,
			},
		},
	})
	a.emitEvent(&enginev1.EngineEvent{
		Payload: &enginev1.EngineEvent_TimelineEvent{
			TimelineEvent: &enginev1.TimelineEvent{Entry: storedTL},
		},
	})
	a.updateStandbyTimelineLocked(st, statusSnap.GetWatchdog())
	return res, nil
}

func (a *Actor) recordDiagnosticTimeline(ctx context.Context, reason enginev1.ReasonCode, summary string) {
	if summary == "" {
		return
	}
	_ = a.do(ctx, func(st *actorState) {
		a.appendDiagnosticTimelineLocked(st, reason, summary)
	})
}

func (a *Actor) appendDiagnosticTimelineLocked(st *actorState, reason enginev1.ReasonCode, summary string) {
	if st == nil || summary == "" {
		return
	}
	tl := &enginev1.TimelineEntry{
		TimestampUnixMs: a.cfg.now().UnixMilli(),
		FromState:       st.state.ToProto(),
		ToState:         st.state.ToProto(),
		ReasonCode:      reason,
		Summary:         summary,
	}
	if id, dbErr := appendTimelineDB(a.ctx, a.cfg.store, tl); dbErr == nil && id > 0 {
		tl.Id = id
	}
	storedTL := st.ring.push(tl)
	a.emitEvent(&enginev1.EngineEvent{
		Payload: &enginev1.EngineEvent_TimelineEvent{
			TimelineEvent: &enginev1.TimelineEvent{Entry: storedTL},
		},
	})
}

func (a *Actor) buildStatus(st *actorState) *enginev1.EngineStatus {
	return a.buildStatusWithNow(st, a.cfg.now())
}

func (a *Actor) buildStatusWithNow(st *actorState, now time.Time) *enginev1.EngineStatus {
	var address string
	switch st.state {
	case StateConnectedVerified, StateConnectedUnverified, StateVerifying, StateDegraded:
		if st.activePatch != nil && st.activePatch.Ports.SystemProxyPort > 0 && a.cfg.runner != nil && a.cfg.runner.IsRunning() {
			address = fmt.Sprintf("127.0.0.1:%d", st.activePatch.Ports.SystemProxyPort)
		}
	}
	return &enginev1.EngineStatus{
		SystemProxyAddress: address,
		State:              st.state.ToProto(),
		Mode:               st.mode,
		ReasonCode:         st.reason,
		ActiveEntryId:      st.activeEntryID,
		ActiveOutboundTag:  formatWatchdogIPCNodeTag(st.activeTag),
		ExitIp:             st.exitIP,
		ExitCountryCode:    st.exitCountryCode,
		PreviousExitIp:     st.previousExitIP,
		ActiveLatencyMs:    st.activeLatencyMs,
		ConnectedSinceUnix: st.connectedSince,
		Network:            st.network.ToProto(),
		ProbeCompleted:     st.probeCompleted,
		ProbeTotal:         st.probeTotal,
		Detail:             st.detail,
		Watchdog:           a.buildWatchdogStatus(st, now),
	}
}

// Status returns a point-in-time snapshot of EngineStatus from the actor.
func (a *Actor) Status(ctx context.Context) (*enginev1.EngineStatus, error) {
	ch := make(chan *enginev1.EngineStatus, 1)
	if err := a.do(ctx, func(st *actorState) {
		ch <- a.buildStatus(st)
	}); err != nil {
		return nil, err
	}
	select {
	case s := <-ch:
		return s, nil
	case <-a.ctx.Done():
		return nil, ErrActorClosed
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// SessionTimings returns a copy of the session phase timing markers.
func (a *Actor) SessionTimings(ctx context.Context) (SessionTiming, error) {
	ch := make(chan SessionTiming, 1)
	if err := a.do(ctx, func(st *actorState) {
		ch <- st.timing
	}); err != nil {
		return SessionTiming{}, err
	}
	select {
	case t := <-ch:
		return t, nil
	case <-a.ctx.Done():
		return SessionTiming{}, ErrActorClosed
	case <-ctx.Done():
		return SessionTiming{}, ctx.Err()
	}
}

// RecordUIFirstFrame records the t_ui_first_frame timing marker.
func (a *Actor) RecordUIFirstFrame(ctx context.Context, ts time.Time) error {
	if ts.IsZero() {
		ts = a.cfg.now()
	}
	done := make(chan struct{}, 1)
	if err := a.do(ctx, func(st *actorState) {
		st.timing.TUIFirstFrame = ts
		done <- struct{}{}
	}); err != nil {
		return err
	}
	select {
	case <-done:
		return nil
	case <-a.ctx.Done():
		return ErrActorClosed
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Timeline returns recent timeline entries from SQLite or the in-memory ring.
func (a *Actor) Timeline(ctx context.Context, limit uint32, beforeID uint64) ([]*enginev1.TimelineEntry, error) {
	if a.cfg.store != nil {
		entries, err := queryTimelineDB(ctx, a.cfg.store, limit, beforeID)
		if err == nil && len(entries) > 0 {
			return entries, nil
		}
	}
	ch := make(chan []*enginev1.TimelineEntry, 1)
	if err := a.do(ctx, func(st *actorState) {
		ch <- st.ring.list(limit, beforeID)
	}); err != nil {
		return nil, err
	}
	select {
	case items := <-ch:
		return items, nil
	case <-a.ctx.Done():
		return nil, ErrActorClosed
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// GetSettings returns a clone of the current persisted settings.
func (a *Actor) GetSettings(ctx context.Context) (*enginev1.Settings, error) {
	ch := make(chan *enginev1.Settings, 1)
	if err := a.do(ctx, func(st *actorState) {
		ch <- cloneSettings(st.settings)
	}); err != nil {
		return nil, err
	}
	select {
	case s := <-ch:
		return s, nil
	case <-a.ctx.Done():
		return nil, ErrActorClosed
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// PrewarmCache exposes the actor's hash-keyed patch/probeConfig prewarm cache.
func (a *Actor) PrewarmCache() *PrewarmCache {
	return a.cfg.prewarm
}

// InvalidatePrewarm clears all cached patched configs and probeConfigs so
// subsequent connections recompute routing from updated external lists.
func (a *Actor) InvalidatePrewarm() {
	if a == nil || a.cfg.prewarm == nil {
		return
	}
	a.cfg.prewarm.Clear()
}

// Connect initiates VPN/Zapret/Hybrid connection (TR-01 Instant Connect or TR-02 Probing).
func (a *Actor) Connect(ctx context.Context, req *enginev1.ConnectRequest) (*enginev1.EngineStatus, error) {
	if req == nil {
		req = &enginev1.ConnectRequest{}
	}
	reply := make(chan connectOutcome, 1)
	if err := a.do(ctx, func(st *actorState) {
		a.handleConnect(st, req, reply)
	}); err != nil {
		return nil, err
	}
	select {
	case res := <-reply:
		return res.status, res.err
	case <-a.ctx.Done():
		return nil, ErrActorClosed
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Disconnect stops any active tunnel/probing (TR-22 -> Stopping -> TR-23 -> Idle).
func (a *Actor) Disconnect(ctx context.Context) (*enginev1.EngineStatus, error) {
	reply := make(chan connectOutcome, 1)
	if err := a.do(ctx, func(st *actorState) {
		a.handleDisconnect(st, reply)
	}); err != nil {
		return nil, err
	}
	select {
	case res := <-reply:
		return res.status, res.err
	case <-a.ctx.Done():
		return nil, ErrActorClosed
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// ResetError clears Attention or Fault state back to Idle upon explicit user action (TR-24).
func (a *Actor) ResetError(ctx context.Context) (*enginev1.EngineStatus, error) {
	reply := make(chan connectOutcome, 1)
	if err := a.do(ctx, func(st *actorState) {
		if st.state == StateIdle {
			if a.hasActiveOrUnconfirmedCore() {
				cancelFn(&st.pingCancel)
				a.stopWatchdogSession(st)
				stopErr := a.stopRunnerChecked(context.Background())
				_ = a.stopZapretAll(context.Background())
				if stopErr != nil {
					reply <- connectOutcome{status: a.buildStatus(st), err: stopErr}
					return
				}
				if a.cfg.adapter != nil && a.cfg.adapter.GetXrayState() == libxray.StateRunning {
					reply <- connectOutcome{status: a.buildStatus(st), err: libxray.ErrXrayRunning}
					return
				}
				st.coreExited = nil
				st.activePatch = nil
				st.coreOwnerEntryID = ""
			}
			reply <- connectOutcome{status: a.buildStatus(st)}
			return
		}
		if _, err := EvaluateTransition(st.state, EventUserResetOrReconnect, GuardContext{}); err != nil {
			reply <- connectOutcome{status: a.buildStatus(st), err: err}
			return
		}
		cancelFn(&st.pingCancel)
		stopTransientTimersAndWorkers(st)
		a.stopWatchdogSession(st)
		if a.hasActiveOrUnconfirmedCore() {
			stopErr := a.stopRunnerChecked(context.Background())
			_ = a.stopZapretAll(context.Background())
			if stopErr != nil {
				reply <- connectOutcome{status: a.buildStatus(st), err: stopErr}
				return
			}
			if a.cfg.adapter != nil && a.cfg.adapter.GetXrayState() == libxray.StateRunning {
				reply <- connectOutcome{status: a.buildStatus(st), err: libxray.ErrXrayRunning}
				return
			}
		} else {
			_ = a.stopZapretAll(context.Background())
		}
		if _, err := a.transition(st, EventUserResetOrReconnect, GuardContext{}, enginev1.ReasonCode_REASON_CODE_UNSPECIFIED, "user reset terminal state"); err != nil {
			reply <- connectOutcome{status: a.buildStatus(st), err: err}
			return
		}
		a.bumpGeneration(st)
		st.coreExited = nil
		st.activePatch = nil
		st.coreOwnerEntryID = ""
		st.consecutiveStartFailures = 0
		st.clearTagPersistFailures = 0
		st.clearOverrideRPCDone = false
		st.overrideInFlight = false
		st.watchdogEpochInvalidated = false
		st.connectEntryID = ""
		st.connectTargetTag = ""
		st.connectNeedsCandidateSelection = false
		st.zapretStartPending = false
		st.disconnectPending = false
		st.lastCoreCrashReason = enginev1.ReasonCode_REASON_CODE_UNSPECIFIED
		st.lastCoreCrashDetail = ""
		st.fromApplying = false
		st.fromNetSwap = false
		st.attemptedEntries = nil
		st.pendingAutoSwitch = nil
		st.lastAutoSwitch = nil
		clearStandbyPool(st)
		reply <- connectOutcome{status: a.buildStatus(st)}
	}); err != nil {
		return nil, err
	}
	select {
	case res := <-reply:
		return res.status, res.err
	case <-a.ctx.Done():
		return nil, ErrActorClosed
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

// Zapret-only has no SOCKS watchdog session. Schedule the same independent
// target check in both modes, using the watchdog profile's canary interval.
func (a *Actor) checkZapretStrategy(st *actorState) {
	stopTimer(&st.zapretTimer, &st.zapretC)
	st.nextZapretCheckAt = time.Time{}
	if st.mode != enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET && st.mode != enginev1.ConnectionMode_CONNECTION_MODE_HYBRID {
		return
	}
	checker, ok := a.cfg.zapret.(interface{ CheckStrategy() })
	if !ok {
		return
	}
	checker.CheckStrategy()
	profile := st.settings.GetWatchdogProfile()
	interval := (watchdog.DetectorConfig{Profile: profile}).CanaryInterval()
	if a.cfg.wd != nil {
		interval = a.cfg.wd.ResolveCanaryInterval(profile)
	}
	if interval > 0 {
		st.nextZapretCheckAt = a.cfg.now().Add(interval)
	}
	resetTimer(&st.zapretTimer, &st.zapretC, interval)
}

func stopTimer(t **time.Timer, ch *<-chan time.Time) {
	if *t != nil {
		(*t).Stop()
		*t = nil
	}
	*ch = nil
}

func resetTimer(t **time.Timer, ch *<-chan time.Time, d time.Duration) {
	stopTimer(t, ch)
	if d <= 0 {
		return
	}
	timer := time.NewTimer(d)
	*t = timer
	*ch = timer.C
}

func cancelFn(fn *context.CancelFunc) {
	if *fn != nil {
		(*fn)()
		*fn = nil
	}
}
