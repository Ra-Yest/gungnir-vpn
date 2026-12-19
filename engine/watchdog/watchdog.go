package watchdog

import (
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
)

const (
	defaultPollIntervalNormal = 1 * time.Second
	defaultPollIntervalEco    = 3 * time.Second
	defaultSignalBufferSize   = 64
)

// SignalKind classifies asynchronous signals emitted by Watchdog for downstream orchestrator wiring (T-08).
type SignalKind string

const (
	SignalPhase2Verified SignalKind = "phase2_verified"
	SignalGeoUpdated     SignalKind = "geo_updated"
	SignalDegraded       SignalKind = "degraded"
	SignalNetDown        SignalKind = "net_down"
	SignalSpeed          SignalKind = "speed"
)

// Signal is an immutable event emitted by Watchdog to its consumer channel.
type Signal struct {
	Kind        SignalKind
	SessionID   uint64
	NetEpoch    uint64
	EntryID     string
	OutboundTag string
	ReasonCode  enginev1.ReasonCode
	Detail      string
	ExitIP      string
	CountryCode string
	LatencyMs   int32
	Speed       *enginev1.SpeedEvent
	At          time.Duration
}

// SessionConfig describes the active tunnel monitored by Watchdog.
type SessionConfig struct {
	EntryID       string
	OutboundTag   string
	PoolTags      []string // Real outbound tags when OutboundTag is an unpinned balancer.
	DirectTag     string
	Ports         patcher.AllocatedPorts
	ProbeAuth     patcher.ProbeAuth
	Profile       enginev1.WatchdogPowerProfile
	SoftStart     time.Duration
	HeadURL       string
	LocationURL   string
	StatsOverride StatsSource
	DisableLoop   bool // If true, caller drives polls synchronously via Step (useful for deterministic clock tests).
	PollInterval  time.Duration
}

// Config configures a Watchdog instance.
type Config struct {
	Clock          Clock
	Prober         TunnelProber
	DirectProber   DirectProber
	GeoStore       GeoCacheUpdater
	DetectorConfig DetectorConfig
	ThresholdsPath string
	Phase2URLs     []string
	HeadURL        string
	LocationURL    string
	PollInterval   time.Duration
	SignalBuffer   int
	OnSignal       func(Signal)
}

// ThresholdsSource identifies where the active Watchdog session obtained its thresholds.
type ThresholdsSource uint8

const (
	ThresholdsSourceUnspecified ThresholdsSource = iota
	ThresholdsSourceBuiltin
	ThresholdsSourceFile
	ThresholdsSourceError
)

// ToProto converts ThresholdsSource to its Protobuf enum representation.
func (s ThresholdsSource) ToProto() enginev1.WatchdogThresholdsSource {
	switch s {
	case ThresholdsSourceBuiltin:
		return enginev1.WatchdogThresholdsSource_WATCHDOG_THRESHOLDS_SOURCE_BUILTIN
	case ThresholdsSourceFile:
		return enginev1.WatchdogThresholdsSource_WATCHDOG_THRESHOLDS_SOURCE_THRESHOLDS_FILE
	case ThresholdsSourceError:
		return enginev1.WatchdogThresholdsSource_WATCHDOG_THRESHOLDS_SOURCE_ERROR
	default:
		return enginev1.WatchdogThresholdsSource_WATCHDOG_THRESHOLDS_SOURCE_UNSPECIFIED
	}
}

// RuntimeStatus captures the live Watchdog session profile and thresholds resolution state.
type RuntimeStatus struct {
	Active           bool
	SessionID        uint64
	NetEpoch         uint64
	EffectiveProfile enginev1.WatchdogPowerProfile
	ThresholdsSource ThresholdsSource
	ThresholdsError  string
}

type sessionResolution struct {
	effectiveProfile enginev1.WatchdogPowerProfile
	thresholdsSource ThresholdsSource
	thresholdsError  string
}

type activeSession struct {
	id         uint64
	netEpoch   uint64
	probeSeq   uint64
	cfg        SessionConfig
	resolution sessionResolution
	stats      StatsSource
	detector   *Detector
	endpoint   ProbeEndpoint
	cancel     context.CancelFunc
	done       chan struct{}
}

// Watchdog coordinates Phase 2 verification, async locationUrl geolocation,
// /debug/vars (+ gRPC StatsService fallback) counter polling, 16 KiB stall
// detection, two-phase Upload-safe dead-pipe checks, idle canary probes, and
// 30s NetChanged soft-start hysteresis.
type Watchdog struct {
	clock        Clock
	prober       TunnelProber
	directProber DirectProber
	geoStore     GeoCacheUpdater
	baseDetCfg     DetectorConfig
	thresholdsPath string
	phase2URLs     []string
	headURL      string
	locationURL  string
	pollInterval time.Duration
	onSignal     func(Signal)
	signals      chan Signal
	lifeCtx      context.Context
	lifeCancel   context.CancelFunc

	mu        sync.Mutex
	lifeMu    sync.Mutex
	closed    bool
	sessionID uint64
	session   *activeSession
	geoWG     sync.WaitGroup
}

// New constructs a Watchdog with sane defaults for any omitted dependencies.
func New(cfg Config) *Watchdog {
	clock := cfg.Clock
	if clock == nil {
		clock = NewRealClock()
	}
	prober := cfg.Prober
	if prober == nil {
		pc := NewProbeClient(clock)
		if len(cfg.Phase2URLs) > 0 {
			pc.DefaultURLs = append([]string(nil), cfg.Phase2URLs...)
		}
		if cfg.HeadURL != "" {
			pc.HeadURL = cfg.HeadURL
		}
		if cfg.LocationURL != "" {
			pc.LocationURL = cfg.LocationURL
		}
		prober = pc
	}
	direct := cfg.DirectProber
	if direct == nil {
		direct = &HTTPDirectProber{}
	}
	bufSize := cfg.SignalBuffer
	if bufSize <= 0 {
		bufSize = defaultSignalBufferSize
	}
	lifeCtx, lifeCancel := context.WithCancel(context.Background())
	return &Watchdog{
		clock:        clock,
		prober:       prober,
		directProber: direct,
		geoStore:     cfg.GeoStore,
		baseDetCfg:     cfg.DetectorConfig,
		thresholdsPath: cfg.ThresholdsPath,
		phase2URLs:     append([]string(nil), cfg.Phase2URLs...),
		headURL:      cfg.HeadURL,
		locationURL:  cfg.LocationURL,
		pollInterval: cfg.PollInterval,
		onSignal:     cfg.OnSignal,
		signals:      make(chan Signal, bufSize),
		lifeCtx:      lifeCtx,
		lifeCancel:   lifeCancel,
	}
}

// ActiveSessionID identifies the current session, or zero when stopped.
func (w *Watchdog) ActiveSessionID() uint64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.session == nil {
		return 0
	}
	return w.session.id
}

// ActiveNetEpoch identifies the current session's network epoch, or zero when stopped.
func (w *Watchdog) ActiveNetEpoch() uint64 {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.session == nil {
		return 0
	}
	return w.session.netEpoch
}

// RuntimeStatus returns the active Watchdog session's resolved profile and thresholds source.
func (w *Watchdog) RuntimeStatus() RuntimeStatus {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed || w.session == nil {
		return RuntimeStatus{}
	}
	return RuntimeStatus{
		Active:           true,
		SessionID:        w.session.id,
		NetEpoch:         w.session.netEpoch,
		EffectiveProfile: w.session.resolution.effectiveProfile,
		ThresholdsSource: w.session.resolution.thresholdsSource,
		ThresholdsError:  w.session.resolution.thresholdsError,
	}
}

// Signals returns a read-only channel of Watchdog signals for orchestrator consumption.
func (w *Watchdog) Signals() <-chan Signal {
	return w.signals
}

func (w *Watchdog) canEmitPhase2(startSession *activeSession, startSessionID, startNetEpoch uint64) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closed {
		return false
	}
	if startSession != nil {
		return w.session == startSession && w.sessionID == startSessionID && startSession.netEpoch == startNetEpoch
	}
	return w.session == nil && w.sessionID == startSessionID
}

// VerifyPhase2 executes Phase 2 verification (64 KiB Normal / 16 KiB Economy across
// 3 neutral URLs majority) and launches async GET locationUrl (<=64 KiB) strictly
// through the local probe-inbound proxy, persisting exit geolocation to SQLite.
func (w *Watchdog) VerifyPhase2(ctx context.Context, target Phase2Target) Phase2Result {
	w.mu.Lock()
	startSession := w.session
	startSessionID := w.sessionID
	var startNetEpoch uint64
	if startSession != nil {
		startNetEpoch = startSession.netEpoch
	}
	w.mu.Unlock()

	if len(target.URLs) == 0 && len(w.phase2URLs) > 0 {
		target.URLs = append([]string(nil), w.phase2URLs...)
	}
	if target.LocationURL == "" {
		target.LocationURL = w.locationURL
	}

	// Launch async GET locationUrl in parallel strictly through probe-inbound.
	locCh := make(chan GeoResult, 1)
	if target.Endpoint.Port > 0 && target.Endpoint.Port <= 65535 {
		w.mu.Lock()
		canSpawn := !w.closed && w.lifeCtx != nil && w.lifeCtx.Err() == nil
		if canSpawn {
			w.geoWG.Add(1)
		}
		w.mu.Unlock()
		if canSpawn {
			go func(ep ProbeEndpoint, entryID, locURL string, origSess *activeSession, origSessID, origEpoch uint64) {
				defer w.geoWG.Done()
				locCtx, cancel := context.WithTimeout(w.lifeCtx, defaultLocationTimeout)
				defer cancel()
				geo, err := w.prober.FetchLocation(locCtx, ep, locURL)
				if err != nil || locCtx.Err() != nil {
					return
				}
				if !w.canEmitPhase2(origSess, origSessID, origEpoch) {
					return
				}
				geo.EntryID = entryID
				if geo.UpdatedAt.IsZero() {
					geo.UpdatedAt = w.clock.WallNow()
				}
				if w.geoStore != nil && strings.TrimSpace(entryID) != "" {
					_ = w.geoStore.UpsertGeoCache(locCtx, store.GeoCacheEntry{
						EntryID:       entryID,
						ExitIP:        geo.ExitIP,
						CountryCode:   geo.CountryCode,
						UpdatedAtUnix: geo.UpdatedAt.Unix(),
					})
				}
				if !w.canEmitPhase2(origSess, origSessID, origEpoch) {
					return
				}
				w.emit(Signal{
					Kind:        SignalGeoUpdated,
					SessionID:   origSessID,
					NetEpoch:    origEpoch,
					EntryID:     entryID,
					ExitIP:      geo.ExitIP,
					CountryCode: geo.CountryCode,
					Detail:      "locationUrl updated geo cache",
					At:          w.clock.Now(),
				})
				select {
				case locCh <- geo:
				default:
				}
			}(target.Endpoint, target.EntryID, target.LocationURL, startSession, startSessionID, startNetEpoch)
		}
	}

	res := w.prober.VerifyPhase2(ctx, target)

	// Non-blocking harvest of locationUrl if it already finished during Phase 2.
	select {
	case geo := <-locCh:
		res.ExitIP = geo.ExitIP
		res.CountryCode = geo.CountryCode
	default:
	}

	if target.SuppressResultSignal || (ctx != nil && ctx.Err() != nil) || !w.canEmitPhase2(startSession, startSessionID, startNetEpoch) {
		return res
	}

	if res.Passed {
		w.emit(Signal{
			Kind:        SignalPhase2Verified,
			SessionID:   startSessionID,
			NetEpoch:    startNetEpoch,
			EntryID:     target.EntryID,
			ExitIP:      res.ExitIP,
			CountryCode: res.CountryCode,
			LatencyMs:   res.LatencyMs,
			Detail:      res.Detail,
			At:          w.clock.Now(),
		})
	} else {
		w.emit(Signal{
			Kind:       SignalDegraded,
			SessionID:  startSessionID,
			NetEpoch:   startNetEpoch,
			EntryID:    target.EntryID,
			ReasonCode: res.ReasonCode,
			Detail:     res.Detail,
			At:         w.clock.Now(),
		})
	}
	return res
}

// StartSession starts (or restarts idempotently) monitoring an active tunnel epoch.
func (w *Watchdog) StartSession(ctx context.Context, cfg SessionConfig) error {
	if strings.TrimSpace(cfg.OutboundTag) == "" {
		return errors.New("watchdog: outbound tag is required")
	}
	if cfg.Ports.ProbePort <= 0 || cfg.Ports.ProbePort > 65535 {
		return fmt.Errorf("watchdog: invalid probe port %d", cfg.Ports.ProbePort)
	}
	if cfg.DirectTag == "" {
		cfg.DirectTag = defaultDirectStatTag
	}
	if cfg.HeadURL == "" {
		cfg.HeadURL = w.headURL
	}
	if cfg.LocationURL == "" {
		cfg.LocationURL = w.locationURL
	}

	stats := cfg.StatsOverride
	if stats == nil {
		cfg.PoolTags = append([]string(nil), cfg.PoolTags...)
		var primary, fallback StatsSource
		if cfg.Ports.MetricsPort > 0 {
			metrics := NewExpvarStatsClient(cfg.Ports.MetricsPort, nil)
			metrics.PoolTags = cfg.PoolTags
			primary = metrics
		}
		if cfg.Ports.APIPort > 0 {
			api := NewGRPCStatsClient(cfg.Ports.APIPort, nil)
			api.PoolTags = cfg.PoolTags
			fallback = api
		}
		if primary == nil && fallback == nil && !cfg.DisableLoop {
			return errors.New("watchdog: no statistics endpoint")
		}
		stats = &FallbackStatsSource{
			Primary:  primary,
			Fallback: fallback,
		}
	}

	detCfg, interval, resolution := w.resolveSessionConfigWithSource(cfg)
	now := w.clock.Now()
	det := NewDetector(detCfg, now)
	if cfg.SoftStart > 0 {
		det.NotifyNetChanged(now, cfg.SoftStart)
	}

	// Serialize StartSession/StopSession so concurrent callers cannot overwrite an
	// active session without cancelling it and waiting for its loop to exit.
	w.lifeMu.Lock()
	defer w.lifeMu.Unlock()
	w.stopSessionLocked()

	if ctx == nil {
		ctx = context.Background()
	}
	sessCtx, cancel := context.WithCancel(ctx)
	done := make(chan struct{})
	sess := &activeSession{
		netEpoch:   1,
		cfg:        cfg,
		resolution: resolution,
		stats:      stats,
		detector:   det,
		endpoint: ProbeEndpoint{
			Host: "127.0.0.1",
			Port: cfg.Ports.ProbePort,
			Auth: cfg.ProbeAuth,
		},
		cancel: cancel,
		done:   done,
	}

	w.mu.Lock()
	if w.closed {
		w.mu.Unlock()
		cancel()
		return errors.New("watchdog: closed")
	}
	w.sessionID++
	sess.id = w.sessionID
	w.session = sess
	w.mu.Unlock()

	if cfg.DisableLoop {
		close(done)
		return nil
	}

	go w.runSessionLoop(sessCtx, sess, interval)
	return nil
}

// StopSession stops the active monitoring session idempotently and waits for its loop to exit.
func (w *Watchdog) StopSession() {
	w.lifeMu.Lock()
	defer w.lifeMu.Unlock()
	w.stopSessionLocked()
}

func (w *Watchdog) stopSessionLocked() {
	w.mu.Lock()
	sess := w.session
	w.session = nil
	w.mu.Unlock()

	if sess == nil {
		return
	}
	if sess.cancel != nil {
		sess.cancel()
	}
	if sess.done != nil {
		<-sess.done
	}
}

// NotifyNetChanged enables the NetChanged soft-start hysteresis on the active session.
func (w *Watchdog) NotifyNetChanged(softStart time.Duration) {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.session != nil {
		w.session.netEpoch++
		if w.session.detector != nil {
			w.session.detector.NotifyNetChanged(w.clock.Now(), softStart)
		}
	}
}

// ResolveCanaryInterval also works without a tunnel session (Zapret-only).
func (w *Watchdog) ResolveCanaryInterval(profile enginev1.WatchdogPowerProfile) time.Duration {
	detCfg, _ := w.resolveSessionConfig(SessionConfig{Profile: profile})
	return detCfg.CanaryInterval()
}

// ResolveNetChangedSoftStart returns the resolved NetChanged soft-start duration
// for the active session, or for profile when no session is active.
func (w *Watchdog) ResolveNetChangedSoftStart(profile enginev1.WatchdogPowerProfile) time.Duration {
	w.mu.Lock()
	if w.session != nil && w.session.detector != nil {
		d := w.session.detector.cfg.NetChangedSoftStart
		w.mu.Unlock()
		if d > 0 {
			return d
		}
	} else {
		w.mu.Unlock()
	}
	detCfg, _ := w.resolveSessionConfig(SessionConfig{Profile: profile})
	return detCfg.NetChangedSoftStart
}

// WaitAsyncGeo waits for any in-flight asynchronous locationUrl goroutines to finish.
func (w *Watchdog) WaitAsyncGeo() {
	w.geoWG.Wait()
}

// Close stops any active session, cancels background location lookups, and waits for them to finish.
func (w *Watchdog) Close() error {
	w.mu.Lock()
	w.closed = true
	cancel := w.lifeCancel
	w.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	w.StopSession()
	w.WaitAsyncGeo()
	return nil
}

// Step executes one synchronous poll + detection + optional two-phase/canary probe
// cycle on the active session. Used both by the background loop and deterministic tests.
func (w *Watchdog) Step(ctx context.Context) (Decision, error) {
	w.mu.Lock()
	sess := w.session
	w.mu.Unlock()
	if sess == nil {
		return Decision{}, errors.New("watchdog: no active session")
	}
	return w.stepSession(ctx, sess)
}

func (w *Watchdog) stepSession(ctx context.Context, sess *activeSession) (Decision, error) {
	if sess == nil {
		return Decision{}, errors.New("watchdog: no active session")
	}
	w.mu.Lock()
	active := w.session == sess
	var pollEpoch uint64
	if active {
		pollEpoch = sess.netEpoch
	}
	w.mu.Unlock()
	if !active {
		return Decision{}, errors.New("watchdog: session replaced")
	}

	snap, err := sess.stats.PollOutbound(ctx, sess.cfg.OutboundTag, sess.cfg.DirectTag)
	if err != nil {
		return Decision{}, err
	}

	now := w.clock.Now()
	w.mu.Lock()
	if w.session != sess {
		w.mu.Unlock()
		return Decision{}, errors.New("watchdog: session replaced")
	}
	if sess.netEpoch != pollEpoch {
		inSoft := sess.detector.InSoftStart(now)
		w.mu.Unlock()
		return Decision{
			Action:      ActionNone,
			Detail:      "discarded stale stats poll from previous network epoch",
			InSoftStart: inSoft,
		}, nil
	}
	dec := sess.detector.EvaluateSample(now, snap)
	probeEpoch := sess.netEpoch
	var probeSeq uint64
	if dec.Action == ActionProbeDeadPipe || dec.Action == ActionProbeCanary {
		sess.probeSeq++
		probeSeq = sess.probeSeq
	} else if !sess.detector.hasPendingProbeNode {
		sess.probeSeq++
	}
	w.mu.Unlock()

	if dec.Speed != nil {
		w.emit(Signal{
			Kind:        SignalSpeed,
			SessionID:   sess.id,
			NetEpoch:    probeEpoch,
			EntryID:     sess.cfg.EntryID,
			OutboundTag: sess.cfg.OutboundTag,
			Speed:       dec.Speed,
			At:          now,
		})
	}

	switch dec.Action {
	case ActionEmitDegraded, ActionEmitNetDown:
		w.emitDecisionSignal(sess, dec, probeEpoch, now)
		return dec, nil

	case ActionProbeDeadPipe, ActionProbeCanary:
		headErr := w.prober.ProbeHead(ctx, sess.endpoint, sess.cfg.HeadURL)
		if ctx.Err() != nil {
			return Decision{}, ctx.Err()
		}
		headOK := headErr == nil
		directAlive := true
		if !headOK && w.directProber != nil {
			w.mu.Lock()
			if w.session != sess {
				w.mu.Unlock()
				return Decision{}, errors.New("watchdog: session replaced")
			}
			if sess.netEpoch != probeEpoch || sess.probeSeq != probeSeq || !sess.detector.hasPendingProbeNode {
				inSoft := sess.detector.InSoftStart(w.clock.Now())
				w.mu.Unlock()
				return Decision{
					Action:      ActionNone,
					Detail:      "discarded stale probe outcome from previous network epoch or superseded probe",
					InSoftStart: inSoft,
				}, nil
			}
			w.mu.Unlock()

			alive, _ := w.directProber.ProbeDirectInternet(ctx)
			if ctx.Err() != nil {
				return Decision{}, ctx.Err()
			}
			directAlive = alive
		}

		probeAt := w.clock.Now()
		w.mu.Lock()
		if w.session != sess {
			w.mu.Unlock()
			return Decision{}, errors.New("watchdog: session replaced")
		}
		if sess.netEpoch != probeEpoch || sess.probeSeq != probeSeq || !sess.detector.hasPendingProbeNode {
			inSoft := sess.detector.InSoftStart(probeAt)
			w.mu.Unlock()
			return Decision{
				Action:      ActionNone,
				Detail:      "discarded stale probe outcome from previous network epoch or superseded probe",
				InSoftStart: inSoft,
			}, nil
		}
		probeDec := sess.detector.RecordProbeOutcome(probeAt, headOK, directAlive)
		probeDec.NodeTag = dec.NodeTag
		w.mu.Unlock()

		w.emitDecisionSignal(sess, probeDec, probeEpoch, probeAt)
		return probeDec, nil
	}

	return dec, nil
}

func (w *Watchdog) emitDecisionSignal(sess *activeSession, dec Decision, epoch uint64, at time.Duration) {
	var kind SignalKind
	switch dec.Action {
	case ActionEmitDegraded:
		kind = SignalDegraded
	case ActionEmitNetDown:
		kind = SignalNetDown
	default:
		return
	}
	w.mu.Lock()
	stillCurrent := !w.closed && w.session == sess && sess.netEpoch == epoch
	w.mu.Unlock()
	if !stillCurrent {
		return
	}
	tag := sess.cfg.OutboundTag
	if dec.NodeTag != "" {
		tag = dec.NodeTag
	}
	w.emit(Signal{
		Kind:        kind,
		SessionID:   sess.id,
		NetEpoch:    epoch,
		EntryID:     sess.cfg.EntryID,
		OutboundTag: tag,
		ReasonCode:  dec.ReasonCode,
		Detail:      dec.Detail,
		At:          at,
	})
}

func (w *Watchdog) runSessionLoop(ctx context.Context, sess *activeSession, interval time.Duration) {
	defer close(sess.done)
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	// Capture initial baseline immediately on start.
	failed := false
	poll := func() {
		_, err := w.stepSession(ctx, sess)
		if err != nil && !failed && ctx.Err() == nil {
			log.Print("watchdog: statistics poll failed")
		}
		failed = err != nil
	}
	poll()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			poll()
		}
	}
}

func (w *Watchdog) resolveSessionConfig(cfg SessionConfig) (DetectorConfig, time.Duration) {
	detCfg, interval, _ := w.resolveSessionConfigWithSource(cfg)
	return detCfg, interval
}

func sanitizeThresholdsError(path string, err error) string {
	if err == nil {
		return ""
	}
	msg := err.Error()
	trimmed := strings.TrimSpace(path)
	if trimmed != "" {
		msg = strings.ReplaceAll(msg, trimmed, DefaultThresholdsFileName)
		cleaned := filepath.Clean(trimmed)
		if cleaned != "" && cleaned != "." {
			msg = strings.ReplaceAll(msg, cleaned, DefaultThresholdsFileName)
		}
		slash := filepath.ToSlash(trimmed)
		if slash != "" {
			msg = strings.ReplaceAll(msg, slash, DefaultThresholdsFileName)
		}
	}
	const maxErrLen = 200
	if len(msg) > maxErrLen {
		msg = msg[:maxErrLen]
	}
	return msg
}

func (w *Watchdog) resolveSessionConfigWithSource(cfg SessionConfig) (DetectorConfig, time.Duration, sessionResolution) {
	isEco := isEcoProfile(cfg.Profile)
	effectiveProfile := enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL
	pollInterval := defaultPollIntervalNormal
	if isEco {
		effectiveProfile = enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO
		pollInterval = defaultPollIntervalEco
	}

	res := sessionResolution{
		effectiveProfile: effectiveProfile,
		thresholdsSource: ThresholdsSourceBuiltin,
	}

	var loadedThresholds *ThresholdsConfig
	if strings.TrimSpace(w.thresholdsPath) != "" {
		th, err := LoadThresholdsFile(w.thresholdsPath)
		if err != nil {
			if !errors.Is(err, os.ErrNotExist) {
				res.thresholdsSource = ThresholdsSourceError
				res.thresholdsError = sanitizeThresholdsError(w.thresholdsPath, err)
				log.Printf("watchdog: ignoring invalid thresholds file %q, using defaults: %v", w.thresholdsPath, err)
			}
		} else {
			loadedThresholds = &th
			res.thresholdsSource = ThresholdsSourceFile
		}
	}

	var detCfg DetectorConfig
	if loadedThresholds != nil {
		detCfg = DefaultDetectorConfig(cfg.Profile)
		detCfg.CanaryIntervalNormal = loadedThresholds.Normal.CanaryInterval
		detCfg.CanaryIntervalEco = loadedThresholds.Eco.CanaryInterval
		active := loadedThresholds.Normal
		if isEco {
			active = loadedThresholds.Eco
		}
		detCfg = active.applyToDetectorConfig(detCfg)
		pollInterval = active.PollInterval
		detCfg = applyDetectorConfigOverrides(detCfg, w.baseDetCfg)
	} else {
		detCfg = w.baseDetCfg
	}
	detCfg.Profile = cfg.Profile
	detCfg = detCfg.normalized()

	if cfg.PollInterval > 0 {
		pollInterval = cfg.PollInterval
	} else if w.pollInterval > 0 {
		pollInterval = w.pollInterval
	}
	return detCfg, pollInterval, res
}

func (w *Watchdog) emit(sig Signal) {
	if w.onSignal != nil {
		w.onSignal(sig)
	}
	select {
	case w.signals <- sig:
	default:
		// Drop oldest signal if consumer buffer is full so watchdog loop never blocks.
		select {
		case <-w.signals:
		default:
		}
		select {
		case w.signals <- sig:
		default:
		}
	}
}
