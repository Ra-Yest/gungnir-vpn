package rpc

import (
	"context"
	"errors"
	"io"
	"sync"
	"sync/atomic"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"google.golang.org/protobuf/proto"
)

// ErrorResponse builds a canonical Protobuf EngineResponse carrying an RpcError.
func ErrorResponse(code enginev1.ErrorCode, msg string, reason enginev1.ReasonCode) *enginev1.EngineResponse {
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_Error{
			Error: &enginev1.RpcError{
				Code:       code,
				Message:    msg,
				ReasonCode: reason,
			},
		},
	}
}

// ErrorEnvelope builds a canonical Protobuf EngineEnvelope wrapping ErrorResponse
// while preserving the caller's exact request_id.
func ErrorEnvelope(requestID string, code enginev1.ErrorCode, msg string, reason enginev1.ReasonCode) *enginev1.EngineEnvelope {
	return &enginev1.EngineEnvelope{
		RequestId: requestID,
		Body: &enginev1.EngineEnvelope_Response{
			Response: ErrorResponse(code, msg, reason),
		},
	}
}

// ConnServeConfig configures ServeStream for serving length-prefixed binary
// Protobuf RPC requests and subscribed EventBus streams over a duplex stream.
type ConnServeConfig struct {
	Bus              *EventBus
	ValidateEnvelope func(env *enginev1.EngineEnvelope) *enginev1.EngineEnvelope
	HandleEnvelope   func(ctx context.Context, env *enginev1.EngineEnvelope) *enginev1.EngineEnvelope
	FlushTimeout     time.Duration
}

const maxConcurrentStreamRequests = 16

// ServeStream serves length-prefixed binary Protobuf RPC requests and optional
// subscribed EventBus streams on rw until EOF, framing error, or ctx cancellation.
func ServeStream(ctx context.Context, rw io.ReadWriteCloser, cfg ConnServeConfig) error {
	if rw == nil {
		return io.ErrClosedPipe
	}
	if cfg.HandleEnvelope == nil {
		return errors.New("rpc: HandleEnvelope callback is required")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	connCtx, cancel := context.WithCancel(ctx)
	stopCtxWatch := context.AfterFunc(ctx, func() {
		_ = rw.Close()
	})

	writeCh := make(chan *enginev1.EngineEnvelope, 64)
	writeDone := make(chan error, 1)
	var wroteAny atomic.Bool
	go func() {
		defer close(writeDone)
		for env := range writeCh {
			if err := WriteEnvelope(rw, env); err != nil {
				cancel()
				_ = rw.Close()
				writeDone <- err
				return
			}
			wroteAny.Store(true)
		}
		writeDone <- nil
	}()

	var (
		subMu   sync.Mutex
		sub     *Subscriber
		evStop  context.CancelFunc
		subDone chan struct{}
	)
	stopSub := func() {
		subMu.Lock()
		stop := evStop
		evStop = nil
		oldSub := sub
		sub = nil
		done := subDone
		subDone = nil
		subMu.Unlock()

		if stop != nil {
			stop()
		}
		if oldSub != nil && cfg.Bus != nil {
			cfg.Bus.Unsubscribe(oldSub)
		}
		if done != nil {
			<-done
		}
	}

	var reqWG sync.WaitGroup
	reqSem := make(chan struct{}, maxConcurrentStreamRequests)

	var (
		flushBeforeClose bool
		readErr          error
	)
	defer func() {
		stopCtxWatch()
		cancel()
		stopSub()
		reqWG.Wait()
		close(writeCh)
		<-writeDone
		shouldFlush := flushBeforeClose || (wroteAny.Load() && readErr != nil && !errors.Is(readErr, io.EOF) && ctx.Err() == nil)
		if shouldFlush && cfg.FlushTimeout > 0 {
			if f, ok := rw.(interface{ Flush(time.Duration) }); ok {
				f.Flush(cfg.FlushTimeout)
			}
		}
	}()

	sendEnv := func(env *enginev1.EngineEnvelope) bool {
		if connCtx.Err() != nil {
			return false
		}
		select {
		case <-connCtx.Done():
			return false
		case writeCh <- env:
			return true
		}
	}

	startSub := func(requestID string, lastSeenSeq uint64) bool {
		stopSub()
		newSub, curSeq, snapReq := cfg.Bus.Subscribe(lastSeenSeq, 0)
		resp := &enginev1.EngineEnvelope{
			RequestId: requestID,
			Body: &enginev1.EngineEnvelope_Response{
				Response: &enginev1.EngineResponse{
					Result: &enginev1.EngineResponse_SubscribeEvents{
						SubscribeEvents: &enginev1.SubscribeEventsResponse{
							CurrentSeq:       curSeq,
							SnapshotRequired: snapReq,
						},
					},
				},
			},
		}
		if !sendEnv(resp) {
			cfg.Bus.Unsubscribe(newSub)
			return false
		}

		evCtx, evCancel := context.WithCancel(connCtx)
		done := make(chan struct{})
		subMu.Lock()
		sub = newSub
		evStop = evCancel
		subDone = done
		subMu.Unlock()

		go func() {
			defer close(done)
			for {
				for {
					ev, ok := newSub.TryNext()
					if !ok {
						break
					}
					if !sendEnv(&enginev1.EngineEnvelope{
						Body: &enginev1.EngineEnvelope_Event{Event: ev},
					}) {
						return
					}
				}
				select {
				case <-evCtx.Done():
					return
				case _, ok := <-newSub.Notify():
					if !ok {
						return
					}
				}
			}
		}()
		return true
	}

	for {
		frame, err := ReadFrame(rw)
		if err != nil {
			readErr = err
			switch {
			case errors.Is(err, ErrEmptyFrame):
				sendEnv(ErrorEnvelope("", enginev1.ErrorCode_ERROR_CODE_EMPTY_FRAME, err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED))
				flushBeforeClose = true
				return err
			case errors.Is(err, ErrFrameTooLarge):
				sendEnv(ErrorEnvelope("", enginev1.ErrorCode_ERROR_CODE_FRAME_TOO_LARGE, err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED))
				flushBeforeClose = true
				return err
			case errors.Is(err, io.EOF):
				return nil
			default:
				return err
			}
		}

		env := new(enginev1.EngineEnvelope)
		if uErr := proto.Unmarshal(frame, env); uErr != nil {
			if !sendEnv(ErrorEnvelope("", enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT, "malformed protobuf envelope: "+uErr.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)) {
				return connCtx.Err()
			}
			continue
		}

		if cfg.ValidateEnvelope != nil {
			if errEnv := cfg.ValidateEnvelope(env); errEnv != nil {
				if !sendEnv(errEnv) {
					return connCtx.Err()
				}
				continue
			}
		}

		if subReq := env.GetRequest().GetSubscribeEvents(); subReq != nil && cfg.Bus != nil {
			if !startSub(env.GetRequestId(), subReq.GetLastSeenSeq()) {
				return connCtx.Err()
			}
			continue
		}

		select {
		case reqSem <- struct{}{}:
		case <-connCtx.Done():
			return connCtx.Err()
		}
		reqWG.Add(1)
		go func(e *enginev1.EngineEnvelope) {
			defer reqWG.Done()
			defer func() { <-reqSem }()
			respEnv := cfg.HandleEnvelope(connCtx, e)
			sendEnv(respEnv)
		}(env)
	}
}
