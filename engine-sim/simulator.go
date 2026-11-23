package enginesim

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

const (
	// EngineVersion is the simulated engine version reported by hello.
	EngineVersion = "engine-sim/0.1.0"
	// SimulatedXrayVersion matches build/versions.json pinned XTLS/libXray version.
	SimulatedXrayVersion = "26.11.9"
	// DefaultPipeName is the Windows named pipe path used by Gungnir VPN IPC.
	DefaultPipeName = `\\.\pipe\gungnir-vpn-engine`
	// DefaultTCPAddr is the fallback TCP address on non-Windows or explicit TCP runs.
	DefaultTCPAddr = "127.0.0.1:17777"

	maxSpeedHistory = 60
)

// Option configures a Simulator instance.
type Option func(*Simulator)

// WithTimeScale scales scenario step delays (1.0 = real-time, 0 = instant playback).
func WithTimeScale(scale float64) Option {
	return func(s *Simulator) {
		if scale < 0 {
			scale = 0
		}
		s.timeScale = scale
	}
}

// WithRequireSessionToken enforces that non-hello RPC calls supply the sessionToken issued by hello.
func WithRequireSessionToken(require bool) Option {
	return func(s *Simulator) {
		s.requireSessionToken = require
	}
}

// WithNowFunc overrides the wall-clock unix timestamp helper for deterministic tests.
func WithNowFunc(fn func() int64) Option {
	return func(s *Simulator) {
		if fn != nil {
			s.nowFunc = fn
		}
	}
}

// Simulator replays a Scenario deterministically and serves all 16 JSON-RPC 2.0 methods.
type Simulator struct {
	mu                  sync.Mutex
	scenario            *Scenario
	timeScale           float64
	requireSessionToken bool
	nowFunc             func() int64

	seq           int64
	snapshot      rpc.StateSnapshot
	subscriptions []rpc.Subscription
	settings      rpc.Settings
	speedHistory  []rpc.SpeedSample
	timeline      []rpc.TimelineEvent
	eventLog      []rpc.EventEnvelope

	playbackCancel context.CancelFunc
	playbackDone   chan struct{}
	playbackGen    uint64

	nextSubID   uint64
	subscribers map[uint64]chan []byte
}

// NewSimulator creates a Simulator initialized from sc.
func NewSimulator(sc *Scenario, opts ...Option) (*Simulator, error) {
	if sc == nil {
		return nil, errors.New("simulator: scenario must not be nil")
	}
	if err := sc.Validate(); err != nil {
		return nil, fmt.Errorf("simulator: invalid scenario: %w", err)
	}

	sim := &Simulator{
		scenario:    sc,
		timeScale:   1.0,
		nowFunc:     func() int64 { return time.Now().Unix() },
		subscribers: make(map[uint64]chan []byte),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(sim)
		}
	}
	sim.resetFromScenarioLocked()
	return sim, nil
}

func (s *Simulator) resetFromScenarioLocked() {
	snap := s.scenario.InitialSnapshot()
	snap.Seq = s.seq

	subs := s.scenario.InitialSubscriptions()
	if subs == nil {
		subs = []rpc.Subscription{}
	}
	for i := range subs {
		if subs[i].Entries == nil {
			subs[i].Entries = []rpc.ServerEntry{}
		}
	}

	s.snapshot = snap
	s.subscriptions = subs
	s.settings = s.scenario.InitialSettings()
	s.speedHistory = nil
	if snap.Speed != nil {
		s.speedHistory = append(s.speedHistory, *snap.Speed)
	}
}

func (s *Simulator) resetSnapshotForReplayLocked() {
	prevSubID := cloneStrPtr(s.snapshot.ActiveSubscriptionID)
	prevEntryID := cloneStrPtr(s.snapshot.ActiveEntryID)
	prevNodeTag := cloneStrPtr(s.snapshot.ActiveNodeTag)

	snap := s.scenario.InitialSnapshot()
	snap.Seq = s.seq
	snap.Mode = s.settings.Mode
	if prevSubID != nil {
		snap.ActiveSubscriptionID = prevSubID
	}
	if prevEntryID != nil {
		snap.ActiveEntryID = prevEntryID
	}
	if prevNodeTag != nil {
		snap.ActiveNodeTag = prevNodeTag
	}

	s.snapshot = snap
	if snap.Speed != nil && len(s.speedHistory) == 0 {
		s.speedHistory = append(s.speedHistory, *snap.Speed)
	}
}

// ScenarioName returns the active scenario name.
func (s *Simulator) ScenarioName() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.scenario.Name
}

// Snapshot returns a copy of the current StateSnapshot.
func (s *Simulator) Snapshot() rpc.StateSnapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	return cloneSnapshot(s.snapshot)
}

// EventLog returns a copy of all emitted EventEnvelopes in seq order.
func (s *Simulator) EventLog() []rpc.EventEnvelope {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]rpc.EventEnvelope, len(s.eventLog))
	copy(out, s.eventLog)
	return out
}

// Subscribe registers a listener channel for serialized EventEnvelope NDJSON lines.
// Call the returned unsubscribe function when done.
func (s *Simulator) Subscribe(bufSize int) (<-chan []byte, func()) {
	if bufSize < 1 {
		bufSize = 64
	}
	ch := make(chan []byte, bufSize)
	s.mu.Lock()
	s.nextSubID++
	id := s.nextSubID
	s.subscribers[id] = ch
	s.mu.Unlock()

	return ch, func() {
		s.mu.Lock()
		if existing, ok := s.subscribers[id]; ok {
			delete(s.subscribers, id)
			close(existing)
		}
		s.mu.Unlock()
	}
}

// StartPlayback cancels any prior playback and starts replaying scenario steps asynchronously.
func (s *Simulator) StartPlayback() {
	s.mu.Lock()
	s.startPlaybackLocked(0)
	s.mu.Unlock()
}

// PlaySync runs the scenario playback synchronously from step 0 and waits until completion.
func (s *Simulator) PlaySync(ctx context.Context) error {
	s.mu.Lock()
	done := s.startPlaybackLocked(0)
	s.mu.Unlock()
	if done == nil {
		return nil
	}
	select {
	case <-done:
		return nil
	case <-ctx.Done():
		s.StopPlayback()
		return ctx.Err()
	}
}

// StopPlayback cancels any active scenario playback and waits for its goroutine to exit.
func (s *Simulator) StopPlayback() {
	s.mu.Lock()
	cancel := s.playbackCancel
	done := s.playbackDone
	s.playbackGen++
	s.playbackCancel = nil
	s.playbackDone = nil
	s.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	if done != nil {
		<-done
	}
}

func (s *Simulator) startPlaybackLocked(initialDelay time.Duration) chan struct{} {
	if s.playbackCancel != nil {
		s.playbackCancel()
	}
	s.playbackGen++
	gen := s.playbackGen

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	s.playbackCancel = cancel
	s.playbackDone = done

	steps := make([]ScenarioStep, len(s.scenario.Steps))
	copy(steps, s.scenario.Steps)
	scale := s.timeScale

	go func() {
		defer close(done)
		if initialDelay > 0 && scale > 0 {
			timer := time.NewTimer(time.Duration(float64(initialDelay) * scale))
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
			}
		}
		var prevTMs int64
		for i := range steps {
			step := &steps[i]
			deltaMs := step.TMs - prevTMs
			prevTMs = step.TMs
			if deltaMs > 0 && scale > 0 {
				wait := time.Duration(float64(deltaMs)*scale) * time.Millisecond
				if wait > 0 {
					timer := time.NewTimer(wait)
					select {
					case <-ctx.Done():
						timer.Stop()
						return
					case <-timer.C:
					}
				}
			}

			s.mu.Lock()
			if ctx.Err() != nil || s.playbackGen != gen {
				s.mu.Unlock()
				return
			}
			_ = s.applyStepLocked(step)
			s.mu.Unlock()
		}
	}()

	return done
}

func (s *Simulator) applyStepLocked(step *ScenarioStep) error {
	nextSeq := s.seq + 1
	env, raw, err := step.ToEnvelope(nextSeq)
	if err != nil {
		return err
	}

	switch step.Event {
	case rpc.EventTypeStateChanged:
		var ev rpc.StateChangedEvent
		if err := rpc.DecodeStrict(env.Payload, &ev); err != nil {
			return err
		}
		s.snapshot.State = ev.State
		s.snapshot.Mode = ev.Mode
		s.snapshot.ReasonCode = cloneStrPtr(ev.ReasonCode)
		s.snapshot.ReasonDetail = cloneStrPtr(ev.ReasonDetail)
		if ev.ActiveSubscriptionID != nil {
			s.snapshot.ActiveSubscriptionID = cloneStrPtr(ev.ActiveSubscriptionID)
		}
		if ev.ActiveEntryID != nil {
			s.snapshot.ActiveEntryID = cloneStrPtr(ev.ActiveEntryID)
		}
		if ev.ActiveNodeTag != nil {
			s.snapshot.ActiveNodeTag = cloneStrPtr(ev.ActiveNodeTag)
		}
		if ev.ExitGeo != nil {
			geoCopy := *ev.ExitGeo
			s.snapshot.ExitGeo = &geoCopy
		}
		if ev.HWIDInfo != nil {
			hwidCopy := *ev.HWIDInfo
			s.snapshot.HWIDInfo = &hwidCopy
		}

	case rpc.EventTypeSpeed:
		var ev rpc.SpeedEvent
		if err := rpc.DecodeStrict(env.Payload, &ev); err != nil {
			return err
		}
		sample := rpc.SpeedSample{
			VPNDownBps:    ev.VPNDownBps,
			VPNUpBps:      ev.VPNUpBps,
			DirectDownBps: ev.DirectDownBps,
			DirectUpBps:   ev.DirectUpBps,
			TimestampUnix: ev.TimestampUnix,
		}
		s.snapshot.Speed = &sample
		s.appendSpeedSampleLocked(sample)

	case rpc.EventTypeAnnounce:
		var ev rpc.AnnounceEvent
		if err := rpc.DecodeStrict(env.Payload, &ev); err != nil {
			return err
		}
		for i := range s.subscriptions {
			if s.subscriptions[i].ID == ev.SubscriptionID {
				s.subscriptions[i].Announce = ev.Announce
				s.subscriptions[i].AnnounceHash = ev.AnnounceHash
				break
			}
		}

	case rpc.EventTypeUserInfo:
		var ev rpc.UserInfoEvent
		if err := rpc.DecodeStrict(env.Payload, &ev); err != nil {
			return err
		}
		for i := range s.subscriptions {
			if s.subscriptions[i].ID == ev.SubscriptionID {
				ui := ev.UserInfo
				s.subscriptions[i].UserInfo = &ui
				break
			}
		}

	case rpc.EventTypeNetChanged:
		var ev rpc.NetChangedEvent
		if err := rpc.DecodeStrict(env.Payload, &ev); err != nil {
			return err
		}
		fp := ev.Fingerprint
		s.snapshot.NetworkFingerprint = &fp

	case rpc.EventTypeTimelineEvent:
		var ev rpc.TimelineEvent
		if err := rpc.DecodeStrict(env.Payload, &ev); err != nil {
			return err
		}
		s.timeline = append(s.timeline, ev)
	}

	s.seq = nextSeq
	s.snapshot.Seq = nextSeq
	s.eventLog = append(s.eventLog, env)
	s.broadcastLocked(raw)
	return nil
}

func (s *Simulator) emitEventLocked(eventType rpc.EventType, payload any) error {
	nextSeq := s.seq + 1
	raw, err := rpc.EncodeEvent(nextSeq, eventType, payload)
	if err != nil {
		return err
	}
	env, err := rpc.ParseEvent(raw)
	if err != nil {
		return err
	}
	s.seq = nextSeq
	s.snapshot.Seq = nextSeq
	s.eventLog = append(s.eventLog, env)
	s.broadcastLocked(raw)
	return nil
}

func (s *Simulator) broadcastLocked(raw []byte) {
	line := make([]byte, len(raw)+1)
	copy(line, raw)
	line[len(raw)] = '\n'
	for _, ch := range s.subscribers {
		select {
		case ch <- line:
		default:
			// Drop oldest buffered event for stalled subscriber rather than blocking the simulator.
			select {
			case <-ch:
			default:
			}
			select {
			case ch <- line:
			default:
			}
		}
	}
}

func (s *Simulator) appendSpeedSampleLocked(sample rpc.SpeedSample) {
	s.speedHistory = append(s.speedHistory, sample)
	if len(s.speedHistory) > maxSpeedHistory {
		s.speedHistory = append([]rpc.SpeedSample(nil), s.speedHistory[len(s.speedHistory)-maxSpeedHistory:]...)
	}
}

func cloneStrPtr(p *string) *string {
	if p == nil {
		return nil
	}
	v := *p
	return &v
}

func cloneSnapshot(in rpc.StateSnapshot) rpc.StateSnapshot {
	out := in
	out.ReasonCode = cloneStrPtr(in.ReasonCode)
	out.ReasonDetail = cloneStrPtr(in.ReasonDetail)
	out.ActiveSubscriptionID = cloneStrPtr(in.ActiveSubscriptionID)
	out.ActiveEntryID = cloneStrPtr(in.ActiveEntryID)
	out.ActiveNodeTag = cloneStrPtr(in.ActiveNodeTag)
	out.NetworkFingerprint = cloneStrPtr(in.NetworkFingerprint)
	if in.ExitGeo != nil {
		g := *in.ExitGeo
		out.ExitGeo = &g
	}
	if in.Speed != nil {
		sp := *in.Speed
		out.Speed = &sp
	}
	if in.HWIDInfo != nil {
		hw := *in.HWIDInfo
		out.HWIDInfo = &hw
	}
	return out
}

func cloneSubscription(in rpc.Subscription) rpc.Subscription {
	out := in
	if in.LastUpdatedAtUnix != nil {
		v := *in.LastUpdatedAtUnix
		out.LastUpdatedAtUnix = &v
	}
	if in.UserInfo != nil {
		u := *in.UserInfo
		out.UserInfo = &u
	}
	if in.ProviderAppList != nil {
		out.ProviderAppList = append([]string(nil), in.ProviderAppList...)
	}
	if in.Entries == nil {
		out.Entries = []rpc.ServerEntry{}
	} else {
		out.Entries = make([]rpc.ServerEntry, len(in.Entries))
		for i, e := range in.Entries {
			out.Entries[i] = e
			if e.NetworkTags != nil {
				out.Entries[i].NetworkTags = append([]string(nil), e.NetworkTags...)
			}
			if e.ExitGeo != nil {
				g := *e.ExitGeo
				out.Entries[i].ExitGeo = &g
			}
		}
	}
	return out
}
