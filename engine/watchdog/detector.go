package watchdog

import (
	"fmt"
	"maps"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
)

const (
	DefaultNoDownlinkWindow       = 9 * time.Second
	DefaultSoftStartWindow        = 15 * time.Second
	DefaultMinUplinkBytes         = uint64(1024) // > 1 KiB
	DefaultStallMaxEpochAge       = 60 * time.Second
	DefaultConfirmationsRequired  = 2
	DefaultSoftStartConfirmations = 3
	DefaultCanaryIntervalNormal   = 45 * time.Second
	DefaultCanaryIntervalEco      = 120 * time.Second
	DefaultNetChangedSoftStart    = 30 * time.Second
)

// DetectorAction tells the Watchdog loop what action to take after evaluating a sample.
type DetectorAction string

const (
	ActionNone          DetectorAction = "none"
	ActionProbeDeadPipe DetectorAction = "probe_dead_pipe"
	ActionProbeCanary   DetectorAction = "probe_canary"
	ActionEmitDegraded  DetectorAction = "emit_degraded"
	ActionEmitNetDown   DetectorAction = "emit_net_down"
)

// DetectorConfig holds the ADR-004 watchdog thresholds.
type DetectorConfig struct {
	Profile                enginev1.WatchdogPowerProfile
	NoDownlinkWindow       time.Duration
	SoftStartWindow        time.Duration
	MinUplinkBytes         uint64
	StallMinBytes          uint64
	StallMaxBytes          uint64
	StallMaxEpochAge       time.Duration
	ConfirmationsRequired  int
	SoftStartConfirmations int
	CanaryIntervalNormal   time.Duration
	CanaryIntervalEco      time.Duration
	NetChangedSoftStart    time.Duration
}

// DefaultDetectorConfig returns the canonical TDD v3.5 ADR-004 thresholds.
func DefaultDetectorConfig(profile enginev1.WatchdogPowerProfile) DetectorConfig {
	return DetectorConfig{
		Profile:                profile,
		NoDownlinkWindow:       DefaultNoDownlinkWindow,
		SoftStartWindow:        DefaultSoftStartWindow,
		MinUplinkBytes:         DefaultMinUplinkBytes,
		StallMinBytes:          uint64(Stall16KBMinBytes),
		StallMaxBytes:          uint64(Stall16KBMaxBytes),
		StallMaxEpochAge:       DefaultStallMaxEpochAge,
		ConfirmationsRequired:  DefaultConfirmationsRequired,
		SoftStartConfirmations: DefaultSoftStartConfirmations,
		CanaryIntervalNormal:   DefaultCanaryIntervalNormal,
		CanaryIntervalEco:      DefaultCanaryIntervalEco,
		NetChangedSoftStart:    DefaultNetChangedSoftStart,
	}
}

func (c DetectorConfig) normalized() DetectorConfig {
	def := DefaultDetectorConfig(c.Profile)
	if c.NoDownlinkWindow <= 0 {
		c.NoDownlinkWindow = def.NoDownlinkWindow
	}
	if c.SoftStartWindow <= 0 {
		c.SoftStartWindow = def.SoftStartWindow
	}
	if c.MinUplinkBytes == 0 {
		c.MinUplinkBytes = def.MinUplinkBytes
	}
	if c.StallMinBytes == 0 {
		c.StallMinBytes = def.StallMinBytes
	}
	if c.StallMaxBytes == 0 {
		c.StallMaxBytes = def.StallMaxBytes
	}
	if c.StallMaxEpochAge <= 0 {
		c.StallMaxEpochAge = def.StallMaxEpochAge
	}
	if c.ConfirmationsRequired <= 0 {
		c.ConfirmationsRequired = def.ConfirmationsRequired
	}
	if c.SoftStartConfirmations < c.ConfirmationsRequired {
		c.SoftStartConfirmations = c.ConfirmationsRequired + 1
	}
	if c.CanaryIntervalNormal <= 0 {
		c.CanaryIntervalNormal = def.CanaryIntervalNormal
	}
	if c.CanaryIntervalEco <= 0 {
		c.CanaryIntervalEco = def.CanaryIntervalEco
	}
	if c.NetChangedSoftStart <= 0 {
		c.NetChangedSoftStart = def.NetChangedSoftStart
	}
	return c
}

// CanaryInterval returns 120s in Economy profile and 45s otherwise.
func (c DetectorConfig) CanaryInterval() time.Duration {
	nc := c.normalized()
	if nc.Profile == enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO {
		return nc.CanaryIntervalEco
	}
	return nc.CanaryIntervalNormal
}

// Decision is the output of evaluating a counter sample or probe result.
type Decision struct {
	Action        DetectorAction
	NodeTag       string
	ReasonCode    enginev1.ReasonCode
	Detail        string
	Speed         *enginev1.SpeedEvent
	EpochUplink   uint64
	EpochDownlink uint64
	EpochAge      time.Duration
	InSoftStart   bool
	Confirmations int
}

type historyPoint struct {
	at        time.Duration
	epochUp   uint64
	epochDown uint64
	nodes     map[string]TrafficCounters
}

// Detector implements the pure, monotonic-clock ADR-004 signal detector.
// It is deterministic and safe to drive from either the live Watchdog loop
// or offline trace replay tests.
type Detector struct {
	cfg DetectorConfig

	epochStart     time.Duration
	softStartUntil time.Duration
	hasBaseline    bool
	baseActive     TrafficCounters
	baseDirect     TrafficCounters
	baseNodes      map[string]TrafficCounters
	prevRawActive  TrafficCounters
	prevRawDirect  TrafficCounters
	prevRawNodes   map[string]TrafficCounters
	prevAt         time.Duration
	prevEpochUp    uint64
	prevEpochDown  uint64
	lastTrafficAt  time.Duration
	lastCanaryAt   time.Duration

	history []historyPoint

	stallConfirmations    int
	stallNodeTag          string
	deadPipeConfirmations int
	deadPipeNodeTag       string
	pendingProbeNodeTag   string
	hasPendingProbeNode   bool
	netDownConfirmations  int
}

// NewDetector constructs a Detector anchored at epochStart.
func NewDetector(cfg DetectorConfig, epochStart time.Duration) *Detector {
	nc := cfg.normalized()
	d := &Detector{cfg: nc}
	d.ResetEpoch(epochStart)
	return d
}

// ResetEpoch starts a new node epoch at monotonic time now, clearing counters,
// sliding-window history, and confirmation streaks.
func (d *Detector) ResetEpoch(now time.Duration) {
	d.epochStart = now
	d.hasBaseline = false
	d.baseActive = TrafficCounters{}
	d.baseDirect = TrafficCounters{}
	d.baseNodes = nil
	d.prevRawActive = TrafficCounters{}
	d.prevRawDirect = TrafficCounters{}
	d.prevRawNodes = nil
	d.prevAt = now
	d.prevEpochUp = 0
	d.prevEpochDown = 0
	d.lastTrafficAt = now
	d.lastCanaryAt = now
	d.history = d.history[:0]
	d.stallConfirmations = 0
	d.stallNodeTag = ""
	d.deadPipeConfirmations = 0
	d.deadPipeNodeTag = ""
	d.pendingProbeNodeTag = ""
	d.hasPendingProbeNode = false
	d.netDownConfirmations = 0
}

// NotifyNetChanged activates the 30s NetChanged soft-start hysteresis window
// with raised thresholds and clears transient confirmation streaks.
func (d *Detector) NotifyNetChanged(now time.Duration, softStart time.Duration) {
	if softStart <= 0 {
		softStart = d.cfg.NetChangedSoftStart
	}
	d.softStartUntil = now + softStart
	d.stallConfirmations = 0
	d.stallNodeTag = ""
	d.deadPipeConfirmations = 0
	d.deadPipeNodeTag = ""
	d.pendingProbeNodeTag = ""
	d.hasPendingProbeNode = false
	d.netDownConfirmations = 0
}

// SetProfile updates the power profile (Normal vs Economy) dynamically.
func (d *Detector) SetProfile(profile enginev1.WatchdogPowerProfile) {
	d.cfg.Profile = profile
}

// InSoftStart reports whether monotonic time now is within the NetChanged soft-start window.
func (d *Detector) InSoftStart(now time.Duration) bool {
	return d.softStartUntil > 0 && now < d.softStartUntil
}

// EvaluateSample ingests a cumulative counter snapshot at monotonic time now
// and returns the resulting Decision.
func (d *Detector) EvaluateSample(now time.Duration, snap CounterSnapshot) Decision {
	if now < d.epochStart {
		now = d.epochStart
	}
	inSoft := d.InSoftStart(now)

	if !d.hasBaseline {
		d.hasBaseline = true
		d.baseActive = snap.Active
		d.baseDirect = snap.Direct
		d.baseNodes = maps.Clone(snap.Nodes)
		d.prevRawActive = snap.Active
		d.prevRawDirect = snap.Direct
		d.prevRawNodes = maps.Clone(snap.Nodes)
		d.prevAt = now
		d.prevEpochUp = 0
		d.prevEpochDown = 0
		d.lastTrafficAt = now
		d.lastCanaryAt = now
		d.history = append(d.history[:0], historyPoint{nodes: maps.Clone(snap.Nodes), at: now, epochUp: 0, epochDown: 0})
		return Decision{
			Action:      ActionNone,
			Detail:      "epoch baseline captured",
			InSoftStart: inSoft,
			Speed: &enginev1.SpeedEvent{
				VpnTotalRxBytes: 0,
				VpnTotalTxBytes: 0,
			},
		}
	}

	// Guard against Xray counter resets (e.g. core restart without explicit ResetEpoch).
	if snap.Active.Uplink < d.prevRawActive.Uplink || snap.Active.Downlink < d.prevRawActive.Downlink {
		d.epochStart = now
		d.baseActive = snap.Active
		d.baseNodes = maps.Clone(snap.Nodes)
		d.prevEpochUp = 0
		d.prevEpochDown = 0
		d.lastTrafficAt = now
		d.lastCanaryAt = now
		d.history = d.history[:0]
		d.stallConfirmations = 0
		d.stallNodeTag = ""
		d.deadPipeConfirmations = 0
		d.deadPipeNodeTag = ""
		d.pendingProbeNodeTag = ""
		d.hasPendingProbeNode = false
		d.netDownConfirmations = 0
	} else if len(snap.Nodes) > 0 {
		for tag, counters := range snap.Nodes {
			if prev, ok := d.prevRawNodes[tag]; ok && (counters.Uplink < prev.Uplink || counters.Downlink < prev.Downlink) {
				if d.baseNodes == nil {
					d.baseNodes = make(map[string]TrafficCounters, len(snap.Nodes))
				}
				d.baseNodes[tag] = counters
				if d.stallNodeTag == tag {
					d.stallConfirmations = 0
					d.stallNodeTag = ""
				}
				if d.deadPipeNodeTag == tag {
					d.deadPipeConfirmations = 0
					d.deadPipeNodeTag = ""
				}
			}
		}
	}
	if snap.Direct.Uplink < d.prevRawDirect.Uplink || snap.Direct.Downlink < d.prevRawDirect.Downlink {
		d.baseDirect = snap.Direct
	}

	epochUp := snap.Active.Uplink - d.baseActive.Uplink
	epochDown := snap.Active.Downlink - d.baseActive.Downlink
	stepUp := epochUp - d.prevEpochUp
	stepDown := epochDown - d.prevEpochDown

	var directStepUp, directStepDown uint64
	if snap.Direct.Uplink >= d.prevRawDirect.Uplink {
		directStepUp = snap.Direct.Uplink - d.prevRawDirect.Uplink
	}
	if snap.Direct.Downlink >= d.prevRawDirect.Downlink {
		directStepDown = snap.Direct.Downlink - d.prevRawDirect.Downlink
	}

	speed := buildSpeedEvent(now-d.prevAt, stepDown, stepUp, directStepDown, directStepUp, epochDown, epochUp)

	d.prevRawActive = snap.Active
	d.prevRawDirect = snap.Direct
	d.prevRawNodes = maps.Clone(snap.Nodes)
	d.prevAt = now
	d.prevEpochUp = epochUp
	d.prevEpochDown = epochDown

	d.history = append(d.history, historyPoint{
		at:        now,
		nodes:     maps.Clone(snap.Nodes),
		epochUp:   epochUp,
		epochDown: epochDown,
	})
	d.pruneHistory(now)

	epochAge := now - d.epochStart
	baseDecision := Decision{
		Action:        ActionNone,
		Speed:         speed,
		EpochUplink:   epochUp,
		EpochDownlink: epochDown,
		EpochAge:      epochAge,
		InSoftStart:   inSoft,
	}

	if stepDown > 0 {
		d.stallConfirmations = 0
		d.stallNodeTag = ""
		d.deadPipeConfirmations = 0
		d.deadPipeNodeTag = ""
		d.pendingProbeNodeTag = ""
		d.hasPendingProbeNode = false
		d.netDownConfirmations = 0
	}
	if stepUp > 0 || stepDown > 0 {
		d.lastTrafficAt = now
	}

	window := d.cfg.NoDownlinkWindow
	reqConf := d.cfg.ConfirmationsRequired
	if inSoft {
		window = d.cfg.SoftStartWindow
		reqConf = d.cfg.SoftStartConfirmations
	}

	if ref, ok := d.windowReference(now, window); ok {
		winUp := epochUp - ref.epochUp
		winDown := epochDown - ref.epochDown

		if winUp > d.cfg.MinUplinkBytes && winDown == 0 {
			// A balancer may spread connections across multiple nodes. Only
			// attribute a stall when exactly one outbound sent data in this window.
			for tag, counters := range snap.Nodes {
				prev, ok := ref.nodes[tag]
				if (ok && counters.Uplink > prev.Uplink) || (!ok && counters.Uplink > 0) {
					if baseDecision.NodeTag != "" {
						baseDecision.NodeTag = ""
						break
					}
					baseDecision.NodeTag = tag
				}
			}
			stallDown := epochDown
			stallAttributed := true
			if len(snap.Nodes) > 0 {
				if baseDecision.NodeTag == "" {
					stallAttributed = false
				} else {
					stallDown = d.nodeEpochDownlink(baseDecision.NodeTag, snap.Nodes[baseDecision.NodeTag])
				}
			}
			// Check ADR-004 16 KiB stall counter pattern first:
			// 9s uplink > 1 KiB, downlink == 0, 14-22 KiB epoch total received, epoch < 60s.
			if stallAttributed &&
				epochAge < d.cfg.StallMaxEpochAge &&
				stallDown >= d.cfg.StallMinBytes &&
				stallDown <= d.cfg.StallMaxBytes {
				if d.stallConfirmations > 0 && d.stallNodeTag != baseDecision.NodeTag {
					d.stallConfirmations = 0
				}
				d.stallNodeTag = baseDecision.NodeTag
				d.deadPipeConfirmations = 0
				d.deadPipeNodeTag = ""
				d.pendingProbeNodeTag = ""
				d.hasPendingProbeNode = false
				d.netDownConfirmations = 0
				d.stallConfirmations++
				baseDecision.Confirmations = d.stallConfirmations
				if d.stallConfirmations >= reqConf {
					baseDecision.Action = ActionEmitDegraded
					baseDecision.ReasonCode = enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB
					baseDecision.Detail = fmt.Sprintf(
						"16 KiB stall confirmed (%d/%d): winUp=%dB winDown=0 epochDown=%dB epochAge=%s",
						d.stallConfirmations, reqConf, winUp, stallDown, epochAge,
					)
					return baseDecision
				}
				baseDecision.Detail = fmt.Sprintf(
					"16 KiB stall pending hysteresis (%d/%d)",
					d.stallConfirmations, reqConf,
				)
				return baseDecision
			}

			// Otherwise trigger two-phase Upload-safe dead-pipe verification
			// (HEAD via probe-inbound + direct internet liveness check).
			d.stallConfirmations = 0
			d.stallNodeTag = ""
			if d.deadPipeConfirmations > 0 && d.deadPipeNodeTag != baseDecision.NodeTag {
				d.deadPipeConfirmations = 0
				d.deadPipeNodeTag = ""
			}
			d.pendingProbeNodeTag = baseDecision.NodeTag
			d.hasPendingProbeNode = true
			baseDecision.Action = ActionProbeDeadPipe
			baseDecision.Detail = fmt.Sprintf(
				"no downlink for %s with uplink=%dB; running two-phase dead-pipe probe",
				window, winUp,
			)
			return baseDecision
		}
	}

	// Reset 16 KiB stall streak when the current sample does not match the stall window
	// (keeping deadPipe/netDown confirmations intact across idle ticks between canaries).
	d.stallConfirmations = 0
	d.stallNodeTag = ""

	// Idle-only canary: fires ONLY when there is no user traffic for CanaryInterval
	// (45s Normal / 120s Economy).
	if stepUp == 0 && stepDown == 0 {
		canaryInt := d.cfg.CanaryInterval()
		if now-d.lastTrafficAt >= canaryInt && now-d.lastCanaryAt >= canaryInt {
			d.lastCanaryAt = now
			if d.deadPipeConfirmations > 0 && d.deadPipeNodeTag != "" {
				d.deadPipeConfirmations = 0
				d.deadPipeNodeTag = ""
			}
			d.pendingProbeNodeTag = ""
			d.hasPendingProbeNode = true
			baseDecision.Action = ActionProbeCanary
			baseDecision.Detail = fmt.Sprintf("idle for %s; running canary HEAD probe", now-d.lastTrafficAt)
			return baseDecision
		}
	}

	return baseDecision
}

// RecordProbeOutcome records the outcome of either a two-phase dead-pipe probe
// or an idle-only canary probe and applies 2-consecutive-confirmation hysteresis
// (or SoftStartConfirmations during the 30s NetChanged soft-start window).
func (d *Detector) RecordProbeOutcome(now time.Duration, headPassed bool, directInternetAlive bool) Decision {
	inSoft := d.InSoftStart(now)
	reqConf := d.cfg.ConfirmationsRequired
	if inSoft {
		reqConf = d.cfg.SoftStartConfirmations
	}

	var probeNodeTag string
	if d.hasPendingProbeNode {
		probeNodeTag = d.pendingProbeNodeTag
	}
	d.hasPendingProbeNode = false
	d.pendingProbeNodeTag = ""

	out := Decision{
		Action:        ActionNone,
		NodeTag:       probeNodeTag,
		EpochUplink:   d.prevEpochUp,
		EpochDownlink: d.prevEpochDown,
		EpochAge:      now - d.epochStart,
		InSoftStart:   inSoft,
	}

	if headPassed {
		d.stallConfirmations = 0
		d.stallNodeTag = ""
		d.deadPipeConfirmations = 0
		d.deadPipeNodeTag = ""
		d.netDownConfirmations = 0
		out.Detail = "probe-inbound HEAD succeeded; tunnel healthy"
		return out
	}

	if !directInternetAlive {
		d.deadPipeConfirmations = 0
		d.deadPipeNodeTag = ""
		d.netDownConfirmations++
		out.Confirmations = d.netDownConfirmations
		if d.netDownConfirmations >= reqConf {
			out.Action = ActionEmitNetDown
			out.ReasonCode = enginev1.ReasonCode_REASON_CODE_NET_DOWN
			out.Detail = fmt.Sprintf("direct internet probe failed (%d/%d); ISP network down", d.netDownConfirmations, reqConf)
			return out
		}
		out.Detail = fmt.Sprintf("direct internet failure pending hysteresis (%d/%d)", d.netDownConfirmations, reqConf)
		return out
	}

	if d.deadPipeConfirmations > 0 && d.deadPipeNodeTag != probeNodeTag {
		d.deadPipeConfirmations = 0
	}
	d.deadPipeNodeTag = probeNodeTag
	d.netDownConfirmations = 0
	d.deadPipeConfirmations++
	out.Confirmations = d.deadPipeConfirmations
	if d.deadPipeConfirmations >= reqConf {
		out.Action = ActionEmitDegraded
		out.ReasonCode = enginev1.ReasonCode_REASON_CODE_DEAD_PIPE
		out.Detail = fmt.Sprintf("two-phase dead-pipe confirmed (%d/%d): tunnel HEAD failed, direct internet alive", d.deadPipeConfirmations, reqConf)
		return out
	}
	out.Detail = fmt.Sprintf("dead-pipe pending hysteresis (%d/%d)", d.deadPipeConfirmations, reqConf)
	return out
}

func (d *Detector) nodeEpochDownlink(tag string, counters TrafficCounters) uint64 {
	base, ok := d.baseNodes[tag]
	if !ok || counters.Downlink < base.Downlink {
		return counters.Downlink
	}
	return counters.Downlink - base.Downlink
}

func (d *Detector) windowReference(now time.Duration, window time.Duration) (historyPoint, bool) {
	if len(d.history) == 0 {
		return historyPoint{}, false
	}
	cutoff := now - window
	if d.history[0].at > cutoff {
		return historyPoint{}, false
	}
	// Latest point with at <= cutoff.
	ref := d.history[0]
	for i := 1; i < len(d.history); i++ {
		if d.history[i].at <= cutoff {
			ref = d.history[i]
		} else {
			break
		}
	}
	return ref, true
}

func (d *Detector) pruneHistory(now time.Duration) {
	maxWin := d.cfg.NoDownlinkWindow
	if d.cfg.SoftStartWindow > maxWin {
		maxWin = d.cfg.SoftStartWindow
	}
	cutoff := now - maxWin - 5*time.Second
	keepIdx := 0
	for i := 0; i < len(d.history)-1; i++ {
		if d.history[i+1].at <= cutoff {
			keepIdx = i + 1
		} else {
			break
		}
	}
	if keepIdx > 0 {
		d.history = append(d.history[:0], d.history[keepIdx:]...)
	}
}

func buildSpeedEvent(dt time.Duration, vpnDown, vpnUp, dirDown, dirUp, totalRx, totalTx uint64) *enginev1.SpeedEvent {
	var vpnDownBps, vpnUpBps, dirDownBps, dirUpBps uint64
	if dt > 0 {
		secs := dt.Seconds()
		vpnDownBps = uint64(float64(vpnDown) / secs)
		vpnUpBps = uint64(float64(vpnUp) / secs)
		dirDownBps = uint64(float64(dirDown) / secs)
		dirUpBps = uint64(float64(dirUp) / secs)
	}
	return &enginev1.SpeedEvent{
		VpnDownBps:      vpnDownBps,
		VpnUpBps:        vpnUpBps,
		DirectDownBps:   dirDownBps,
		DirectUpBps:     dirUpBps,
		VpnTotalRxBytes: totalRx,
		VpnTotalTxBytes: totalTx,
	}
}

// TraceStep represents one deterministic sample in a JSON trace replay fixture.
type TraceStep struct {
	AtSeconds           int64  `json:"at_seconds"`
	UplinkBytes         uint64 `json:"uplink_bytes"`
	DownlinkBytes       uint64 `json:"downlink_bytes"`
	NetChanged          bool   `json:"net_changed,omitempty"`
	SoftStartSeconds    int64  `json:"soft_start_seconds,omitempty"`
	HeadProbeOK         *bool  `json:"head_probe_ok,omitempty"`
	DirectInternetAlive *bool  `json:"direct_internet_alive,omitempty"`
}

// TraceFixture is a serializable trace replay scenario stored under testdata/traces/.
type TraceFixture struct {
	Name        string      `json:"name"`
	Description string      `json:"description"`
	Profile     string      `json:"profile,omitempty"` // "normal" or "eco"
	Steps       []TraceStep `json:"steps"`
}

// TraceReplayResult summarizes all decisions and probe invocations from replaying a TraceFixture.
type TraceReplayResult struct {
	Decisions      []Decision
	HeadProbes     int
	DirectProbes   int
	CanaryProbes   int
	EmittedReasons []enginev1.ReasonCode
}

// ReplayTrace replays a TraceFixture against a fresh Detector using synthetic monotonic timestamps.
func ReplayTrace(fix TraceFixture) TraceReplayResult {
	profile := enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL
	if fix.Profile == "eco" {
		profile = enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO
	}
	det := NewDetector(DefaultDetectorConfig(profile), 0)
	var res TraceReplayResult

	for _, step := range fix.Steps {
		now := time.Duration(step.AtSeconds) * time.Second
		if step.NetChanged {
			det.NotifyNetChanged(now, time.Duration(step.SoftStartSeconds)*time.Second)
		}
		dec := det.EvaluateSample(now, CounterSnapshot{
			ActiveTag: "proxy",
			Active: TrafficCounters{
				Uplink:   step.UplinkBytes,
				Downlink: step.DownlinkBytes,
			},
		})
		res.Decisions = append(res.Decisions, dec)

		switch dec.Action {
		case ActionEmitDegraded, ActionEmitNetDown:
			res.EmittedReasons = append(res.EmittedReasons, dec.ReasonCode)
		case ActionProbeDeadPipe, ActionProbeCanary:
			if dec.Action == ActionProbeCanary {
				res.CanaryProbes++
			}
			res.HeadProbes++
			headOK := true
			if step.HeadProbeOK != nil {
				headOK = *step.HeadProbeOK
			}
			directAlive := true
			if !headOK {
				res.DirectProbes++
				if step.DirectInternetAlive != nil {
					directAlive = *step.DirectInternetAlive
				}
			}
			probeDec := det.RecordProbeOutcome(now, headOK, directAlive)
			res.Decisions = append(res.Decisions, probeDec)
			if probeDec.Action == ActionEmitDegraded || probeDec.Action == ActionEmitNetDown {
				res.EmittedReasons = append(res.EmittedReasons, probeDec.ReasonCode)
			}
		}
	}

	return res
}
