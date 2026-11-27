package rpc

import (
	"sync"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"google.golang.org/protobuf/proto"
)

const (
	defaultSubscriberBuffer = 64
	defaultHistorySize      = 128
	speedMinInterval        = time.Second
)

// Subscriber receives ordered EngineEvents with overflow gap tracking.
type Subscriber struct {
	mu              sync.Mutex
	cap             int
	queue           []*enginev1.EngineEvent
	notifyCh        chan struct{}
	closed          bool
	lastEnqueuedSeq uint64
	droppedCount    uint64
	firstDroppedSeq uint64
	lastDroppedSeq  uint64
	lastDroppedTs   int64
}

func newSubscriber(bufCap int, initialSeq uint64) *Subscriber {
	if bufCap <= 0 {
		bufCap = defaultSubscriberBuffer
	}
	return &Subscriber{
		cap:             bufCap,
		notifyCh:        make(chan struct{}, 1),
		lastEnqueuedSeq: initialSeq,
	}
}

func (s *Subscriber) enqueue(ev *enginev1.EngineEvent) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}

	if len(s.queue) >= s.cap {
		if s.droppedCount == 0 {
			s.firstDroppedSeq = ev.Seq
		}
		s.lastDroppedSeq = ev.Seq
		s.lastDroppedTs = ev.TimestampUnixMs
		s.droppedCount++
		return
	}

	if s.droppedCount > 0 {
		gapSeq := ev.Seq - 1
		if gapSeq <= s.lastEnqueuedSeq {
			gapSeq = s.firstDroppedSeq
		}
		gapEv := &enginev1.EngineEvent{
			Seq:             gapSeq,
			TimestampUnixMs: ev.TimestampUnixMs,
			Payload: &enginev1.EngineEvent_Gap{
				Gap: &enginev1.EventGap{
					ExpectedSeq:  s.firstDroppedSeq,
					ActualSeq:    ev.Seq,
					DroppedCount: s.droppedCount,
				},
			},
		}
		s.droppedCount = 0
		s.firstDroppedSeq = 0
		s.lastDroppedSeq = 0
		s.lastDroppedTs = 0
		s.queue = append(s.queue, gapEv)
	}

	s.queue = append(s.queue, ev)
	s.lastEnqueuedSeq = ev.Seq

	select {
	case s.notifyCh <- struct{}{}:
	default:
	}
}

// TryNext pops the next queued EngineEvent (or EventGap) without blocking.
func (s *Subscriber) TryNext() (*enginev1.EngineEvent, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.queue) == 0 {
		if s.droppedCount > 0 && !s.closed {
			actualSeq := s.lastDroppedSeq + 1
			if actualSeq <= s.firstDroppedSeq {
				actualSeq = s.firstDroppedSeq + s.droppedCount
			}
			gapSeq := s.lastDroppedSeq
			if gapSeq <= s.lastEnqueuedSeq {
				gapSeq = s.firstDroppedSeq
			}
			gapEv := &enginev1.EngineEvent{
				Seq:             gapSeq,
				TimestampUnixMs: s.lastDroppedTs,
				Payload: &enginev1.EngineEvent_Gap{
					Gap: &enginev1.EventGap{
						ExpectedSeq:  s.firstDroppedSeq,
						ActualSeq:    actualSeq,
						DroppedCount: s.droppedCount,
					},
				},
			}
			s.lastEnqueuedSeq = gapSeq
			s.droppedCount = 0
			s.firstDroppedSeq = 0
			s.lastDroppedSeq = 0
			s.lastDroppedTs = 0
			return gapEv, true
		}
		return nil, false
	}
	ev := s.queue[0]
	s.queue[0] = nil
	s.queue = s.queue[1:]
	return ev, true
}

// Notify returns a channel signaled whenever new events are queued.
func (s *Subscriber) Notify() <-chan struct{} {
	return s.notifyCh
}

func (s *Subscriber) close() {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.closed {
		return
	}
	s.closed = true
	close(s.notifyCh)
}

// EventBus fans out monotonic-seq EngineEvents to subscribers with <= 1 Hz Speed
// throttling and explicit EventGap reporting on subscriber buffer overflow.
type EventBus struct {
	mu          sync.Mutex
	seq         uint64
	lastSpeedAt time.Time
	now         func() time.Time
	subBufCap   int
	subs        map[*Subscriber]struct{}
	history     []*enginev1.EngineEvent
	historyCap  int
}

// NewEventBus creates an EventBus with optional clock and subscriber buffer capacity.
func NewEventBus(subBufCap int, now func() time.Time) *EventBus {
	if subBufCap <= 0 {
		subBufCap = defaultSubscriberBuffer
	}
	if now == nil {
		now = time.Now
	}
	return &EventBus{
		now:        now,
		subBufCap:  subBufCap,
		subs:       make(map[*Subscriber]struct{}),
		historyCap: defaultHistorySize,
	}
}

// CurrentSeq returns the most recently assigned event sequence number.
func (b *EventBus) CurrentSeq() uint64 {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.seq
}

// Publish assigns a monotonic seq (throttling Speed events to <= 1 Hz) and
// distributes the event to all active subscribers in strict seq order.
func (b *EventBus) Publish(ev *enginev1.EngineEvent) uint64 {
	if ev == nil {
		return b.CurrentSeq()
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	now := b.now()
	if ev.GetSpeed() != nil {
		if !b.lastSpeedAt.IsZero() && now.Sub(b.lastSpeedAt) < speedMinInterval {
			return b.seq
		}
		b.lastSpeedAt = now
	}

	b.seq++
	seq := b.seq
	cp, _ := proto.Clone(ev).(*enginev1.EngineEvent)
	cp.Seq = seq
	if cp.TimestampUnixMs == 0 {
		cp.TimestampUnixMs = now.UnixMilli()
	}

	if len(b.history) >= b.historyCap {
		copy(b.history, b.history[1:])
		b.history[len(b.history)-1] = cp
	} else {
		b.history = append(b.history, cp)
	}

	for s := range b.subs {
		s.enqueue(cp)
	}
	return seq
}

// Subscribe registers a new event subscriber and reports whether lastSeenSeq
// is out of sync with currentSeq (snapshotRequired == true).
func (b *EventBus) Subscribe(lastSeenSeq uint64, bufCapOverride int) (sub *Subscriber, currentSeq uint64, snapshotRequired bool) {
	b.mu.Lock()
	defer b.mu.Unlock()

	bufCap := b.subBufCap
	if bufCapOverride > 0 {
		bufCap = bufCapOverride
	}
	currentSeq = b.seq

	if lastSeenSeq > 0 && lastSeenSeq != currentSeq {
		snapshotRequired = true
	}

	sub = newSubscriber(bufCap, currentSeq)
	b.subs[sub] = struct{}{}
	return sub, currentSeq, snapshotRequired
}

// Unsubscribe detaches and closes a subscriber.
func (b *EventBus) Unsubscribe(sub *Subscriber) {
	if sub == nil {
		return
	}
	b.mu.Lock()
	delete(b.subs, sub)
	b.mu.Unlock()
	sub.close()
}
