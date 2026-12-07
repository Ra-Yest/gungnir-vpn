//go:build windows

package ipc

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"sync"
	"time"

	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
	"golang.org/x/sys/windows"
)

const (
	// DefaultPipeName is the canonical Windows Named Pipe path for the Gungnir VPN daemon.
	DefaultPipeName = rpc.DefaultPipeName

	pipeBufferBytes   = 64 * 1024
	pipeDefaultWaitMs = 500
	pipeFlushTimeout  = 250 * time.Millisecond
)

// ErrServerClosed is returned when Accept or Serve exits because PipeServer was closed.
var ErrServerClosed = errors.New("ipc: pipe server closed")

// PipeServerConfig configures the ACL-protected Windows Named Pipe IPC server.
type PipeServerConfig struct {
	PipeName     string
	SDDL         string
	RPCServer    *rpc.Server
	Validator    *Validator
	PeerPolicy   PeerPolicy
	PeerVerifier PeerVerifier
	OnPeerAccept func(PeerIdentity)
	OnPeerReject func(error)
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
	readyOnce sync.Once
	readyCh   chan struct{}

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
		readyCh:      make(chan struct{}),
	}, nil
}

// Ready returns a channel that is closed once Serve has entered its accept loop.
func (s *PipeServer) Ready() <-chan struct{} {
	return s.readyCh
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

	s.readyOnce.Do(func() { close(s.readyCh) })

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

	ov := &windows.Overlapped{HEvent: ovEvt}
	var pinner runtime.Pinner
	pinner.Pin(ov)
	defer pinner.Unpin()
	err = windows.ConnectNamedPipe(h, ov)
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
			_ = windows.CancelIoEx(h, ov)
		})
		waitRes, waitErr := windows.WaitForMultipleObjects([]windows.Handle{ovEvt, closeEvt}, false, windows.INFINITE)
		stopWatch()

		if waitErr != nil || waitRes != windows.WAIT_OBJECT_0 {
			_ = windows.CancelIoEx(h, ov)
			var ignored uint32
			_ = windows.GetOverlappedResult(h, ov, &ignored, true)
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
		if ovErr := windows.GetOverlappedResult(h, ov, &transferred, true); ovErr != nil {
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

	// Replenish a listening pipe instance before returning this connection so
	// concurrent or immediate follow-up clients never observe ERROR_FILE_NOT_FOUND.
	s.replenishPendingInstance()

	conn, err := newWinPipeConn(h, true)
	if err != nil {
		return nil, PeerIdentity{}, err
	}
	return conn, peer, nil
}

func (s *PipeServer) replenishPendingInstance() {
	s.mu.Lock()
	closed := s.closed
	hasPending := s.pending != 0
	s.mu.Unlock()
	if closed || hasPending {
		return
	}

	nextHandle, err := createACLServerPipe(s.pipeUTF, s.sddl)
	if err != nil {
		return
	}

	s.mu.Lock()
	if s.closed || s.pending != 0 {
		s.mu.Unlock()
		_ = windows.CloseHandle(nextHandle)
		return
	}
	s.pending = nextHandle
	s.mu.Unlock()
}

// serveValidatedConn enforces framing limits, zero-trust Protobuf validation,
// exact request_id preservation, and event streaming on a verified connection.
func (s *PipeServer) serveValidatedConn(ctx context.Context, rw io.ReadWriteCloser) error {
	return rpc.ServeStream(ctx, rw, rpc.ConnServeConfig{
		Bus:              s.rpcServer.Bus(),
		ValidateEnvelope: s.validator.ValidateEnvelope,
		HandleEnvelope:   s.rpcServer.HandleEnvelope,
		FlushTimeout:     pipeFlushTimeout,
	})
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
