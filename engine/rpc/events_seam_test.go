package rpc_test

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
)

func TestEventBusConcurrentPublishStrictMonotonicSeq(t *testing.T) {
	const (
		goroutines = 8
		perWorker  = 100
		total      = goroutines * perWorker
	)

	bus := rpc.NewEventBus(total+16, time.Now)
	sub, _, _ := bus.Subscribe(0, total+16)
	defer bus.Unsubscribe(sub)

	var wg sync.WaitGroup
	start := make(chan struct{})
	for g := 0; g < goroutines; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			for i := 0; i < perWorker; i++ {
				bus.Publish(&enginev1.EngineEvent{
					Payload: &enginev1.EngineEvent_TimelineEvent{
						TimelineEvent: &enginev1.TimelineEvent{
							Entry: &enginev1.TimelineEntry{Summary: "concurrent"},
						},
					},
				})
			}
		}()
	}
	close(start)
	wg.Wait()

	var prevSeq uint64
	for i := 0; i < total; i++ {
		ev, ok := sub.TryNext()
		if !ok {
			t.Fatalf("expected event %d/%d, got none", i+1, total)
		}
		if ev.GetGap() != nil {
			t.Fatalf("unexpected EventGap at %d: %+v", i, ev.GetGap())
		}
		if ev.GetSeq() != prevSeq+1 {
			t.Fatalf("non-monotonic seq at index %d: got %d, want %d (prev=%d)", i, ev.GetSeq(), prevSeq+1, prevSeq)
		}
		prevSeq = ev.GetSeq()
	}
	if _, ok := sub.TryNext(); ok {
		t.Fatal("expected queue to be empty after draining all published events")
	}
}

func TestEventBusOverflowBurstTrailingEventGapWithoutSubsequentEvents(t *testing.T) {
	const burstSize = 80 // > default 64 subscriber buffer

	t.Run("subscriber_TryNext_synthesizes_trailing_EventGap", func(t *testing.T) {
		bus := rpc.NewEventBus(0, time.Now) // default 64
		sub, _, _ := bus.Subscribe(0, 0)
		defer bus.Unsubscribe(sub)

		for i := 1; i <= burstSize; i++ {
			bus.Publish(&enginev1.EngineEvent{
				Payload: &enginev1.EngineEvent_TimelineEvent{
					TimelineEvent: &enginev1.TimelineEvent{
						Entry: &enginev1.TimelineEntry{Summary: "burst"},
					},
				},
			})
		}

		// Drain the 64 buffered events.
		for i := 1; i <= 64; i++ {
			ev, ok := sub.TryNext()
			if !ok {
				t.Fatalf("expected buffered event %d", i)
			}
			if ev.GetSeq() != uint64(i) {
				t.Fatalf("expected seq %d, got %d", i, ev.GetSeq())
			}
		}

		// No subsequent events published: TryNext must still emit accumulated EventGap.
		gapEv, ok := sub.TryNext()
		if !ok || gapEv.GetGap() == nil {
			t.Fatalf("expected trailing EventGap when queue empties after overflow, got ok=%v ev=%+v", ok, gapEv)
		}
		gap := gapEv.GetGap()
		if gap.GetExpectedSeq() != 65 || gap.GetActualSeq() != 81 || gap.GetDroppedCount() != 16 {
			t.Fatalf("unexpected EventGap bounds: expected=65 actual=81 dropped=16, got %+v", gap)
		}
		if gapEv.GetSeq() <= 64 {
			t.Fatalf("expected gap event seq > 64, got %d", gapEv.GetSeq())
		}

		// Counters must be reset so a subsequent TryNext returns false and next event stays monotonic.
		if extra, ok := sub.TryNext(); ok {
			t.Fatalf("expected no duplicate EventGap, got %+v", extra)
		}
		bus.Publish(&enginev1.EngineEvent{
			Payload: &enginev1.EngineEvent_TimelineEvent{
				TimelineEvent: &enginev1.TimelineEvent{
					Entry: &enginev1.TimelineEntry{Summary: "after-gap"},
				},
			},
		})
		nextEv, ok := sub.TryNext()
		if !ok || nextEv.GetGap() != nil || nextEv.GetSeq() != 81 {
			t.Fatalf("expected normal event seq=81 after gap reset, got ok=%v ev=%+v", ok, nextEv)
		}
	})

	t.Run("ServeConn_delivers_trailing_EventGap_after_burst", func(t *testing.T) {
		bus := rpc.NewEventBus(64, time.Now)
		srv, _, _ := newTestServer(t, bus)

		cConn, sConn := net.Pipe()
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		defer func() { _ = cConn.Close() }()

		serveDone := make(chan error, 1)
		go func() {
			serveDone <- srv.ServeConn(ctx, sConn)
		}()

		if err := rpc.WriteEnvelope(cConn, &enginev1.EngineEnvelope{
			RequestId: "sub-burst",
			Body: &enginev1.EngineEnvelope_Request{
				Request: &enginev1.EngineRequest{
					Method: &enginev1.EngineRequest_SubscribeEvents{
						SubscribeEvents: &enginev1.SubscribeEventsRequest{},
					},
				},
			},
		}); err != nil {
			t.Fatalf("WriteEnvelope: %v", err)
		}
		subResp, err := rpc.ReadEnvelope(cConn)
		if err != nil || subResp.GetResponse().GetSubscribeEvents() == nil {
			t.Fatalf("ReadEnvelope SubscribeEvents: err=%v env=%+v", err, subResp)
		}

		// Hold off reading from cConn while publishing enough events to overflow both
		// ServeConn's writeCh (64) and the subscriber buffer (64).
		const streamBurst = 200
		for i := 0; i < streamBurst; i++ {
			srv.PublishEvent(&enginev1.EngineEvent{
				Payload: &enginev1.EngineEvent_TimelineEvent{
					TimelineEvent: &enginev1.TimelineEvent{
						Entry: &enginev1.TimelineEntry{Summary: "stream-burst"},
					},
				},
			})
		}

		// Now drain until we observe EventGap (must arrive without publishing any extra event).
		deadline := time.Now().Add(2 * time.Second)
		_ = cConn.SetReadDeadline(deadline)
		var sawGap *enginev1.EventGap
		var prevSeq uint64
		for {
			env, err := rpc.ReadEnvelope(cConn)
			if err != nil {
				t.Fatalf("ReadEnvelope waiting for trailing EventGap: %v", err)
			}
			ev := env.GetEvent()
			if ev == nil {
				continue
			}
			if ev.GetSeq() <= prevSeq {
				t.Fatalf("non-monotonic stream seq %d <= %d", ev.GetSeq(), prevSeq)
			}
			prevSeq = ev.GetSeq()
			if g := ev.GetGap(); g != nil {
				sawGap = g
				break
			}
		}
		if sawGap == nil || sawGap.GetDroppedCount() == 0 {
			t.Fatalf("expected non-empty trailing EventGap over ServeConn, got %+v", sawGap)
		}
		cancel()
		<-serveDone
	})
}

func TestEventBusSubscribeSnapshotRequiredOnSeqMismatch(t *testing.T) {
	bus := rpc.NewEventBus(16, time.Now)

	// 1. Fresh daemon (currentSeq == 0), client claims lastSeenSeq == 42 (daemon restarted).
	sub1, cur1, snap1 := bus.Subscribe(42, 0)
	bus.Unsubscribe(sub1)
	if cur1 != 0 || !snap1 {
		t.Fatalf("expected currentSeq=0 snapshotRequired=true when lastSeenSeq(42) > currentSeq(0), got cur=%d snap=%v", cur1, snap1)
	}

	// Publish 5 events -> currentSeq = 5.
	for i := 0; i < 5; i++ {
		bus.Publish(&enginev1.EngineEvent{
			Payload: &enginev1.EngineEvent_TimelineEvent{
				TimelineEvent: &enginev1.TimelineEvent{Entry: &enginev1.TimelineEntry{Summary: "ev"}},
			},
		})
	}

	// 2. Client lastSeenSeq == 0 (initial subscribe) -> snapshotRequired == false.
	sub2, cur2, snap2 := bus.Subscribe(0, 0)
	bus.Unsubscribe(sub2)
	if cur2 != 5 || snap2 {
		t.Fatalf("expected currentSeq=5 snapshotRequired=false for lastSeenSeq=0, got cur=%d snap=%v", cur2, snap2)
	}

	// 3. Client caught up (lastSeenSeq == currentSeq == 5) -> snapshotRequired == false.
	sub3, cur3, snap3 := bus.Subscribe(5, 0)
	bus.Unsubscribe(sub3)
	if cur3 != 5 || snap3 {
		t.Fatalf("expected currentSeq=5 snapshotRequired=false when lastSeenSeq==currentSeq, got cur=%d snap=%v", cur3, snap3)
	}

	// 4. Client behind (lastSeenSeq == 3 < currentSeq == 5) -> snapshotRequired == true.
	sub4, cur4, snap4 := bus.Subscribe(3, 0)
	bus.Unsubscribe(sub4)
	if cur4 != 5 || !snap4 {
		t.Fatalf("expected currentSeq=5 snapshotRequired=true when lastSeenSeq(3) < currentSeq(5), got cur=%d snap=%v", cur4, snap4)
	}

	// 5. Client ahead after daemon restart (lastSeenSeq == 10 > currentSeq == 5) -> snapshotRequired == true.
	sub5, cur5, snap5 := bus.Subscribe(10, 0)
	bus.Unsubscribe(sub5)
	if cur5 != 5 || !snap5 {
		t.Fatalf("expected currentSeq=5 snapshotRequired=true when lastSeenSeq(10) > currentSeq(5), got cur=%d snap=%v", cur5, snap5)
	}
}

func TestRpcSetSettingsZeroTrustValidationPreservesRequestID(t *testing.T) {
	srv, _, _ := newTestServer(t, nil)

	badAppRules := []struct {
		reqID string
		rule  string
	}{
		{reqID: "req-app-empty", rule: "   "},
		{reqID: "req-app-cli-1", rule: "--dpi-desync=fake --wf-tcp=443"},
		{reqID: "req-app-cli-2", rule: "-insecure"},
		{reqID: "req-app-trav-win", rule: `..\..\Windows\System32\cmd.exe`},
		{reqID: "req-app-trav-posix", rule: "../../etc/passwd"},
	}

	for _, tc := range badAppRules {
		env := srv.HandleEnvelope(context.Background(), &enginev1.EngineEnvelope{
			RequestId: tc.reqID,
			Body: &enginev1.EngineEnvelope_Request{
				Request: &enginev1.EngineRequest{
					Method: &enginev1.EngineRequest_SetSettings{
						SetSettings: &enginev1.SetSettingsRequest{
							Settings: &enginev1.Settings{
								Rules: &enginev1.RulesConfig{
									AppRules: []string{tc.rule},
								},
							},
						},
					},
				},
			},
		})
		if env.GetRequestId() != tc.reqID {
			t.Fatalf("case %s: request_id=%q, want %q", tc.reqID, env.GetRequestId(), tc.reqID)
		}
		rpcErr := env.GetResponse().GetError()
		if rpcErr == nil || rpcErr.GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
			t.Fatalf("case %s (%q): expected ERROR_CODE_INVALID_ARGUMENT, got %+v", tc.reqID, tc.rule, env.GetResponse())
		}
	}
}
