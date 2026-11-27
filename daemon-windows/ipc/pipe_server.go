//go:build windows

package ipc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"sync"
	"sync/atomic"
	"time"
	"unsafe"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
	"golang.org/x/sys/windows"
	"google.golang.org/protobuf/proto"
)

const (
	// DefaultPipeName is the canonical Windows Named Pipe path for the Gungnir VPN daemon.
	DefaultPipeName = rpc.DefaultPipeName

	pipeBufferBytes   = 64 * 1024
	pipeDefaultWaitMs = 500
	pipeFlushTimeout  = 250 * time.Millisecond
)

var (
	procWaitNamedPipeW      = kernel32DLL.NewProc("WaitNamedPipeW")
	procCancelSynchronousIo = kernel32DLL.NewProc("CancelSynchronousIo")

	// ErrServerClosed is returned when Accept or Serve exits because PipeServer was closed.
	ErrServerClosed = errors.New("ipc: pipe server closed")
)

// PipeServerConfig configures the ACL-protected Windows Named Pipe IPC server.
type PipeServerConfig struct {
	PipeName      string
	SDDL          string
	RPCServer     *rpc.Server
	Validator     *Validator
	PeerPolicy    PeerPolicy
	PeerVerifier  PeerVerifier
	OnPeerAccept  func(PeerIdentity)
	OnPeerReject  func(error)
}

// PipeServer serves length-prefixed binary Protobuf RPC over a Windows Named Pipe
// protected by an explicit INTERACTIVE/Users ACL, peer owner/session verification,
// and zero-trust Protobuf request validation.
type PipeServer struct {
	pipeName     string
	pipeUTF      *uint16
	sddl         string
	rpcServer    *rpc.Server
	validator    *Validator
	peerVerifier PeerVerifier
	onPeerAccept func(PeerIdentity)
	onPeerReject func(error)

	mu        sync.Mutex
	opMu      sync.RWMutex
	closeOnce sync.Once
	closed    bool
	pending   windows.Handle
	closeEvt  windows.Handle

	connWG sync.WaitGroup
}

// NewPipeServer creates and binds the initial Windows Named Pipe instance with
// explicit ACL so clients can connect immediately.
func NewPipeServer(cfg PipeServerConfig) (*PipeServer, error) {
	pipeName := cfg.PipeName
	if pipeName == "" {
		pipeName = DefaultPipeName
	}
	sddl := cfg.SDDL
	if sddl == "" {
		sddl = DefaultPipeSDDL
	}
	rpcSrv := cfg.RPCServer
	if rpcSrv == nil {
		rpcSrv = rpc.NewServer(nil)
	}
	val := cfg.Validator
	if val == nil {
		val = NewValidator(nil)
	}
	verifier := cfg.PeerVerifier
	if verifier == nil {
		policy := cfg.PeerPolicy
		verifier = func(h windows.Handle) (PeerIdentity, error) {
			return VerifyPeer(h, policy)
		}
	}

	u16, err := windows.UTF16PtrFromString(pipeName)
	if err != nil {
		return nil, fmt.Errorf("ipc: invalid pipe name %q: %w", pipeName, err)
	}

	closeEvt, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return nil, fmt.Errorf("ipc: create close event: %w", err)
	}

	firstHandle, err := createACLServerPipe(u16, sddl)
	if err != nil {
		_ = windows.CloseHandle(closeEvt)
		return nil, fmt.Errorf("ipc: CreateNamedPipe(%s): %w", pipeName, err)
	}

	return &PipeServer{
		pipeName:     pipeName,
		pipeUTF:      u16,
		sddl:         sddl,
		rpcServer:    rpcSrv,
		validator:    val,
		peerVerifier: verifier,
		onPeerAccept: cfg.OnPeerAccept,
		onPeerReject: cfg.OnPeerReject,
		pending:      firstHandle,
		closeEvt:     closeEvt,
	}, nil
}

// Addr returns the Named Pipe path served by this PipeServer.
func (s *PipeServer) Addr() string {
	return s.pipeName
}

// RPCServer returns the underlying *rpc.Server.
func (s *PipeServer) RPCServer() *rpc.Server {
	return s.rpcServer
}

// Validator returns the zero-trust *Validator used by this PipeServer.
func (s *PipeServer) Validator() *Validator {
	return s.validator
}

// RegisterHandler registers or overrides an RPC method handler on the underlying
// rpc.Server. Downstream tasks (T-11, T-15, T-18a, T-20) use this hook to attach
// diagnostics, Zapret, and update handlers without modifying T-10.
func (s *PipeServer) RegisterHandler(methodName string, fn rpc.HandlerFunc) {
	s.rpcServer.RegisterHandler(methodName, fn)
}

// Serve accepts Named Pipe client connections until ctx is cancelled or Close is called.
func (s *PipeServer) Serve(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	stopWatch := context.AfterFunc(ctx, func() {
		_ = s.Close()
	})
	defer stopWatch()

	for {
		conn, peer, err := s.acceptVerified(ctx)
		if err != nil {
			if errors.Is(err, ErrServerClosed) || ctx.Err() != nil {
				s.connWG.Wait()
				return nil
			}
			// Rejected peer or transient accept failure: continue serving other clients.
			continue
		}
		if s.onPeerAccept != nil {
			s.onPeerAccept(peer)
		}
		s.connWG.Add(1)
		go func(c io.ReadWriteCloser) {
			defer s.connWG.Done()
			defer func() { _ = c.Close() }()
			_ = s.serveValidatedConn(ctx, c)
		}(conn)
	}
}

// Close closes the Named Pipe server idempotently and unblocks any pending Accept.
func (s *PipeServer) Close() error {
	s.closeOnce.Do(func() {
		s.mu.Lock()
		s.closed = true
		pending := s.pending
		s.pending = 0
		closeEvt := s.closeEvt
		s.mu.Unlock()

		if closeEvt != 0 {
			_ = windows.SetEvent(closeEvt)
		}
		if pending != 0 {
			_ = windows.CancelIoEx(pending, nil)
			_ = windows.CloseHandle(pending)
		}

		s.opMu.Lock()
		s.closeEvt = 0
		s.opMu.Unlock()

		if closeEvt != 0 {
			_ = windows.CloseHandle(closeEvt)
		}
	})
	return nil
}

func (s *PipeServer) acceptVerified(ctx context.Context) (io.ReadWriteCloser, PeerIdentity, error) {
	if err := ctx.Err(); err != nil {
		return nil, PeerIdentity{}, err
	}

	s.opMu.RLock()
	defer s.opMu.RUnlock()

	s.mu.Lock()
	if s.closed || s.closeEvt == 0 {
		s.mu.Unlock()
		return nil, PeerIdentity{}, ErrServerClosed
	}
	h := s.pending
	s.pending = 0
	closeEvt := s.closeEvt
	s.mu.Unlock()

	if h == 0 {
		var err error
		h, err = createACLServerPipe(s.pipeUTF, s.sddl)
		if err != nil {
			return nil, PeerIdentity{}, fmt.Errorf("ipc: CreateNamedPipe(%s): %w", s.pipeName, err)
		}
	}

	ovEvt, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		_ = windows.CloseHandle(h)
		return nil, PeerIdentity{}, fmt.Errorf("ipc: create accept event: %w", err)
	}
	defer func() { _ = windows.CloseHandle(ovEvt) }()

	ov := windows.Overlapped{HEvent: ovEvt}
	err = windows.ConnectNamedPipe(h, &ov)
	switch {
	case err == nil, errors.Is(err, windows.ERROR_PIPE_CONNECTED):
		s.mu.Lock()
		isClosed := s.closed
		s.mu.Unlock()
		if isClosed {
			_ = windows.DisconnectNamedPipe(h)
			_ = windows.CloseHandle(h)
			return nil, PeerIdentity{}, ErrServerClosed
		}
	case errors.Is(err, windows.ERROR_IO_PENDING):
		stopWatch := context.AfterFunc(ctx, func() {
			_ = windows.CancelIoEx(h, &ov)
		})
		waitRes, waitErr := windows.WaitForMultipleObjects([]windows.Handle{ovEvt, closeEvt}, false, windows.INFINITE)
		stopWatch()

		if waitErr != nil || waitRes != windows.WAIT_OBJECT_0 {
			_ = windows.CancelIoEx(h, &ov)
			var ignored uint32
			_ = windows.GetOverlappedResult(h, &ov, &ignored, true)
			_ = windows.CloseHandle(h)
			if ctx.Err() != nil {
				return nil, PeerIdentity{}, ctx.Err()
			}
			s.mu.Lock()
			isClosed := s.closed
			s.mu.Unlock()
			if isClosed {
				return nil, PeerIdentity{}, ErrServerClosed
			}
			if waitErr != nil {
				return nil, PeerIdentity{}, waitErr
			}
			return nil, PeerIdentity{}, ErrServerClosed
		}

		var transferred uint32
		if ovErr := windows.GetOverlappedResult(h, &ov, &transferred, true); ovErr != nil {
			_ = windows.CloseHandle(h)
			if ctx.Err() != nil {
				return nil, PeerIdentity{}, ctx.Err()
			}
			if errors.Is(ovErr, windows.ERROR_OPERATION_ABORTED) {
				return nil, PeerIdentity{}, ErrServerClosed
			}
			return nil, PeerIdentity{}, ovErr
		}
	default:
		_ = windows.CloseHandle(h)
		return nil, PeerIdentity{}, err
	}

	// Verify peer process owner SID & session BEFORE reading any RPC frames.
	peer, verifyErr := s.peerVerifier(h)
	if verifyErr != nil {
		if s.onPeerReject != nil {
			s.onPeerReject(verifyErr)
		}
		_ = windows.DisconnectNamedPipe(h)
		_ = windows.CloseHandle(h)
		return nil, PeerIdentity{}, verifyErr
	}

	conn, err := newWinPipeConn(h, true)
	if err != nil {
		return nil, PeerIdentity{}, err
	}
	return conn, peer, nil
}

// serveValidatedConn enforces framing limits, zero-trust Protobuf validation,
// exact request_id preservation, and event streaming on a verified connection.
func (s *PipeServer) serveValidatedConn(ctx context.Context, rw io.ReadWriteCloser) error {
	connCtx, cancel := context.WithCancel(ctx)
	stopCtxWatch := context.AfterFunc(ctx, func() {
		_ = rw.Close()
	})

	writeCh := make(chan *enginev1.EngineEnvelope, 64)
	writeDone := make(chan error, 1)
	go func() {
		defer close(writeDone)
		for env := range writeCh {
			if err := rpc.WriteEnvelope(rw, env); err != nil {
				cancel()
				_ = rw.Close()
				writeDone <- err
				return
			}
		}
		writeDone <- nil
	}()

	var (
		subMu   sync.Mutex
		sub     *rpc.Subscriber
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
		if oldSub != nil {
			s.rpcServer.Bus().Unsubscribe(oldSub)
		}
		if done != nil {
			<-done
		}
	}
	var flushBeforeClose bool
	defer func() {
		stopCtxWatch()
		cancel()
		stopSub()
		close(writeCh)
		<-writeDone
		if flushBeforeClose {
			if f, ok := rw.(interface{ Flush(time.Duration) }); ok {
				f.Flush(pipeFlushTimeout)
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
		newSub, curSeq, snapReq := s.rpcServer.Bus().Subscribe(lastSeenSeq, 0)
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
			s.rpcServer.Bus().Unsubscribe(newSub)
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
		frame, err := rpc.ReadFrame(rw)
		if err != nil {
			switch {
			case errors.Is(err, rpc.ErrEmptyFrame):
				sendEnv(errorEnvelope("", enginev1.ErrorCode_ERROR_CODE_EMPTY_FRAME, err.Error()))
				flushBeforeClose = true
				return err
			case errors.Is(err, rpc.ErrFrameTooLarge):
				sendEnv(errorEnvelope("", enginev1.ErrorCode_ERROR_CODE_FRAME_TOO_LARGE, err.Error()))
				flushBeforeClose = true
				return err
			case errors.Is(err, io.EOF):
				return nil
			default:
				return err
			}
		}

		var env enginev1.EngineEnvelope
		if uErr := proto.Unmarshal(frame, &env); uErr != nil {
			if !sendEnv(invalidArgEnvelope("", "malformed protobuf envelope: "+uErr.Error())) {
				return connCtx.Err()
			}
			continue
		}

		if errEnv := s.validator.ValidateEnvelope(&env); errEnv != nil {
			if !sendEnv(errEnv) {
				return connCtx.Err()
			}
			continue
		}

		if subReq := env.GetRequest().GetSubscribeEvents(); subReq != nil {
			if !startSub(env.GetRequestId(), subReq.GetLastSeenSeq()) {
				return connCtx.Err()
			}
			continue
		}

		respEnv := s.rpcServer.HandleEnvelope(connCtx, &env)
		if !sendEnv(respEnv) {
			return connCtx.Err()
		}
	}
}

func errorEnvelope(requestID string, code enginev1.ErrorCode, msg string) *enginev1.EngineEnvelope {
	return &enginev1.EngineEnvelope{
		RequestId: requestID,
		Body: &enginev1.EngineEnvelope_Response{
			Response: &enginev1.EngineResponse{
				Result: &enginev1.EngineResponse_Error{
					Error: &enginev1.RpcError{
						Code:    code,
						Message: msg,
					},
				},
			},
		},
	}
}

func createACLServerPipe(pipeUTF *uint16, sddl string) (windows.Handle, error) {
	sa, err := BuildPipeSecurityAttributes(sddl)
	if err != nil {
		return 0, err
	}
	return windows.CreateNamedPipe(
		pipeUTF,
		windows.PIPE_ACCESS_DUPLEX|windows.FILE_FLAG_OVERLAPPED,
		windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_WAIT|windows.PIPE_REJECT_REMOTE_CLIENTS,
		windows.PIPE_UNLIMITED_INSTANCES,
		pipeBufferBytes,
		pipeBufferBytes,
		pipeDefaultWaitMs,
		sa,
	)
}

// DialPipe connects to a Windows Named Pipe using overlapped I/O.
func DialPipe(ctx context.Context, pipeName string) (io.ReadWriteCloser, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if pipeName == "" {
		return nil, errors.New("ipc: pipe name is required")
	}
	u16, err := windows.UTF16PtrFromString(pipeName)
	if err != nil {
		return nil, fmt.Errorf("ipc: invalid pipe name %q: %w", pipeName, err)
	}

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		h, err := windows.CreateFile(
			u16,
			windows.GENERIC_READ|windows.GENERIC_WRITE,
			0,
			nil,
			windows.OPEN_EXISTING,
			windows.FILE_FLAG_OVERLAPPED,
			0,
		)
		if err == nil {
			return newWinPipeConn(h, false)
		}
		if errors.Is(err, windows.ERROR_PIPE_BUSY) {
			_, _, _ = procWaitNamedPipeW.Call(uintptr(unsafe.Pointer(u16)), uintptr(100))
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(10 * time.Millisecond):
				continue
			}
		}
		return nil, fmt.Errorf("ipc: dial pipe %s: %w", pipeName, err)
	}
}

type winPipeConn struct {
	handle   windows.Handle
	isServer bool

	closed    atomic.Bool
	closeOnce sync.Once
	closeCh   chan struct{}
	opMu      sync.RWMutex
	closeEvt  windows.Handle

	readMu  sync.Mutex
	readEvt windows.Handle

	writeMu  sync.Mutex
	writeEvt windows.Handle
}

func newWinPipeConn(h windows.Handle, isServer bool) (*winPipeConn, error) {
	closeEvt, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		_ = windows.CloseHandle(h)
		return nil, err
	}
	readEvt, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		_ = windows.CloseHandle(closeEvt)
		_ = windows.CloseHandle(h)
		return nil, err
	}
	writeEvt, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		_ = windows.CloseHandle(readEvt)
		_ = windows.CloseHandle(closeEvt)
		_ = windows.CloseHandle(h)
		return nil, err
	}
	return &winPipeConn{
		handle:   h,
		isServer: isServer,
		closeCh:  make(chan struct{}),
		closeEvt: closeEvt,
		readEvt:  readEvt,
		writeEvt: writeEvt,
	}, nil
}

func (c *winPipeConn) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	c.opMu.RLock()
	defer c.opMu.RUnlock()
	if c.closed.Load() {
		return 0, io.ErrClosedPipe
	}

	c.readMu.Lock()
	defer c.readMu.Unlock()
	if c.closed.Load() {
		return 0, io.ErrClosedPipe
	}

	_ = windows.ResetEvent(c.readEvt)
	ov := windows.Overlapped{HEvent: c.readEvt}
	var n uint32
	err := windows.ReadFile(c.handle, p, &n, &ov)
	if err == nil {
		if n == 0 {
			return 0, io.EOF
		}
		return int(n), nil
	}
	if errors.Is(err, windows.ERROR_BROKEN_PIPE) || errors.Is(err, windows.ERROR_NO_DATA) || errors.Is(err, windows.ERROR_HANDLE_EOF) {
		return 0, io.EOF
	}
	if !errors.Is(err, windows.ERROR_IO_PENDING) {
		return 0, err
	}

	waitRes, waitErr := windows.WaitForMultipleObjects([]windows.Handle{c.readEvt, c.closeEvt}, false, windows.INFINITE)
	if waitErr != nil || waitRes != windows.WAIT_OBJECT_0 {
		_ = windows.CancelIoEx(c.handle, &ov)
		var done uint32
		_ = windows.GetOverlappedResult(c.handle, &ov, &done, true)
		if c.closed.Load() {
			return 0, io.EOF
		}
		if waitErr != nil {
			return 0, waitErr
		}
		return 0, io.EOF
	}

	if ovErr := windows.GetOverlappedResult(c.handle, &ov, &n, true); ovErr != nil {
		if errors.Is(ovErr, windows.ERROR_BROKEN_PIPE) || errors.Is(ovErr, windows.ERROR_NO_DATA) || errors.Is(ovErr, windows.ERROR_HANDLE_EOF) || errors.Is(ovErr, windows.ERROR_OPERATION_ABORTED) {
			return 0, io.EOF
		}
		return 0, ovErr
	}
	if n == 0 {
		return 0, io.EOF
	}
	return int(n), nil
}

func (c *winPipeConn) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	c.opMu.RLock()
	defer c.opMu.RUnlock()
	if c.closed.Load() {
		return 0, io.ErrClosedPipe
	}

	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	total := 0
	for total < len(p) {
		if c.closed.Load() {
			return total, io.ErrClosedPipe
		}
		_ = windows.ResetEvent(c.writeEvt)
		ov := windows.Overlapped{HEvent: c.writeEvt}
		var n uint32
		err := windows.WriteFile(c.handle, p[total:], &n, &ov)
		if err == nil {
			if n == 0 {
				return total, io.ErrShortWrite
			}
			total += int(n)
			continue
		}
		if !errors.Is(err, windows.ERROR_IO_PENDING) {
			if errors.Is(err, windows.ERROR_BROKEN_PIPE) || errors.Is(err, windows.ERROR_NO_DATA) {
				return total, io.ErrClosedPipe
			}
			return total, err
		}

		waitRes, waitErr := windows.WaitForMultipleObjects([]windows.Handle{c.writeEvt, c.closeEvt}, false, windows.INFINITE)
		if waitErr != nil || waitRes != windows.WAIT_OBJECT_0 {
			_ = windows.CancelIoEx(c.handle, &ov)
			var done uint32
			_ = windows.GetOverlappedResult(c.handle, &ov, &done, true)
			if c.closed.Load() {
				return total, io.ErrClosedPipe
			}
			if waitErr != nil {
				return total, waitErr
			}
			return total, io.ErrClosedPipe
		}

		if ovErr := windows.GetOverlappedResult(c.handle, &ov, &n, true); ovErr != nil {
			if errors.Is(ovErr, windows.ERROR_BROKEN_PIPE) || errors.Is(ovErr, windows.ERROR_NO_DATA) || errors.Is(ovErr, windows.ERROR_OPERATION_ABORTED) {
				return total, io.ErrClosedPipe
			}
			return total, ovErr
		}
		if n == 0 {
			return total, io.ErrShortWrite
		}
		total += int(n)
	}
	return total, nil
}

// Flush waits up to timeout for the client to drain buffered server writes via
// FlushFileBuffers, cancelling the synchronous flush on timeout or Close so
// shutdown never hangs on an unresponsive client.
func (c *winPipeConn) Flush(timeout time.Duration) {
	if !c.isServer || c.closed.Load() {
		return
	}
	c.opMu.RLock()
	defer c.opMu.RUnlock()
	if c.closed.Load() {
		return
	}
	c.writeMu.Lock()
	defer c.writeMu.Unlock()
	if c.closed.Load() {
		return
	}
	if timeout <= 0 {
		timeout = pipeFlushTimeout
	}

	type flushStart struct {
		thread windows.Handle
		err    error
	}
	startedCh := make(chan flushStart, 1)
	doneCh := make(chan struct{})
	go func() {
		runtime.LockOSThread()
		defer runtime.UnlockOSThread()
		defer close(doneCh)

		var threadHandle windows.Handle
		curProc := windows.CurrentProcess()
		dupErr := windows.DuplicateHandle(
			curProc,
			windows.CurrentThread(),
			curProc,
			&threadHandle,
			0,
			false,
			windows.DUPLICATE_SAME_ACCESS,
		)
		if dupErr != nil {
			startedCh <- flushStart{err: dupErr}
			return
		}
		startedCh <- flushStart{thread: threadHandle}
		_ = windows.FlushFileBuffers(c.handle)
	}()

	st := <-startedCh
	if st.err != nil {
		<-doneCh
		return
	}
	defer func() { _ = windows.CloseHandle(st.thread) }()

	timer := time.NewTimer(timeout)
	defer timer.Stop()
	select {
	case <-doneCh:
	case <-c.closeCh:
		_, _, _ = procCancelSynchronousIo.Call(uintptr(st.thread))
		_ = windows.CancelIoEx(c.handle, nil)
		<-doneCh
	case <-timer.C:
		_, _, _ = procCancelSynchronousIo.Call(uintptr(st.thread))
		_ = windows.CancelIoEx(c.handle, nil)
		<-doneCh
	}
}

func (c *winPipeConn) Close() error {
	var closeErr error
	c.closeOnce.Do(func() {
		c.closed.Store(true)
		close(c.closeCh)
		_ = windows.SetEvent(c.closeEvt)
		_ = windows.CancelIoEx(c.handle, nil)

		c.opMu.Lock()
		defer c.opMu.Unlock()

		if c.isServer {
			_ = windows.DisconnectNamedPipe(c.handle)
		}
		closeErr = windows.CloseHandle(c.handle)
		_ = windows.CloseHandle(c.readEvt)
		_ = windows.CloseHandle(c.writeEvt)
		_ = windows.CloseHandle(c.closeEvt)
	})
	return closeErr
}
