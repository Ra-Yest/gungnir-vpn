package enginesim

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

// DefaultIPCAddr returns the platform-default IPC endpoint for engine-sim and vpnctl.
func DefaultIPCAddr() string {
	if pipeSupported() {
		return "pipe://" + DefaultPipeName
	}
	return "tcp://" + DefaultTCPAddr
}

// ParseListenAddr classifies an endpoint string into ("tcp"|"pipe"|"stdio", target).
func ParseListenAddr(addr string) (scheme string, target string, err error) {
	trimmed := strings.TrimSpace(addr)
	if trimmed == "" {
		trimmed = DefaultIPCAddr()
	}
	switch {
	case trimmed == "stdio" || trimmed == "stdio://":
		return "stdio", "", nil
	case strings.HasPrefix(trimmed, "tcp://"):
		hostPort := strings.TrimPrefix(trimmed, "tcp://")
		if hostPort == "" {
			return "", "", errors.New("ipc: empty tcp address")
		}
		return "tcp", hostPort, nil
	case strings.HasPrefix(trimmed, "pipe://"):
		pipeName := strings.TrimPrefix(trimmed, "pipe://")
		if pipeName == "" {
			return "", "", errors.New("ipc: empty pipe name")
		}
		return "pipe", pipeName, nil
	case strings.HasPrefix(trimmed, `\\.\pipe\`):
		return "pipe", trimmed, nil
	case strings.Contains(trimmed, ":"):
		return "tcp", trimmed, nil
	default:
		return "", "", fmt.Errorf("ipc: unsupported address %q", addr)
	}
}

// Listen opens a net.Listener for tcp:// or pipe:// endpoints.
func Listen(addr string) (net.Listener, error) {
	scheme, target, err := ParseListenAddr(addr)
	if err != nil {
		return nil, err
	}
	switch scheme {
	case "tcp":
		return net.Listen("tcp", target)
	case "pipe":
		return listenNamedPipe(target)
	default:
		return nil, fmt.Errorf("ipc: %q does not support net.Listener (use ServeStream for stdio)", addr)
	}
}

// ListenAndServe serves Simulator requests and EventEnvelopes over TCP, Windows named pipe, or stdio.
func ListenAndServe(ctx context.Context, sim *Simulator, addr string, rw io.ReadWriteCloser) error {
	scheme, _, err := ParseListenAddr(addr)
	if err != nil {
		return err
	}
	if scheme == "stdio" {
		if rw == nil {
			return errors.New("ipc: stdio stream must not be nil")
		}
		return ServeStream(ctx, sim, rw, rw)
	}
	ln, err := Listen(addr)
	if err != nil {
		return err
	}
	return ServeListener(ctx, sim, ln)
}

// ServeListener accepts connections on ln until ctx is canceled.
func ServeListener(ctx context.Context, sim *Simulator, ln net.Listener) error {
	defer ln.Close()

	stop := context.AfterFunc(ctx, func() {
		_ = ln.Close()
	})
	defer stop()

	var wg sync.WaitGroup
	defer wg.Wait()

	for {
		conn, err := ln.Accept()
		if err != nil {
			if ctx.Err() != nil || errors.Is(err, net.ErrClosed) {
				return nil
			}
			return err
		}
		wg.Add(1)
		go func(c net.Conn) {
			defer wg.Done()
			defer c.Close()
			_ = ServeConn(ctx, sim, c)
		}(conn)
	}
}

// ServeConn serves JSON-RPC requests and streams EventEnvelopes over conn.
func ServeConn(ctx context.Context, sim *Simulator, conn net.Conn) error {
	stop := context.AfterFunc(ctx, func() {
		_ = conn.Close()
	})
	defer stop()
	return ServeStream(ctx, sim, conn, conn)
}

// ServeStream serves line-delimited JSON-RPC 2.0 requests and EventEnvelopes over r and w.
func ServeStream(ctx context.Context, sim *Simulator, r io.Reader, w io.Writer) error {
	evCh, unsub := sim.Subscribe(128)
	defer unsub()

	streamCtx, cancelStream := context.WithCancel(ctx)
	defer cancelStream()

	outCh := make(chan []byte, 128)
	writerDone := make(chan error, 1)

	go func() {
		defer cancelStream()
		for {
			select {
			case data, ok := <-outCh:
				if !ok {
					writerDone <- nil
					return
				}
				if _, err := w.Write(data); err != nil {
					writerDone <- err
					return
				}
			case evLine, ok := <-evCh:
				if !ok {
					writerDone <- nil
					return
				}
				if _, err := w.Write(evLine); err != nil {
					writerDone <- err
					return
				}
			case <-streamCtx.Done():
				writerDone <- streamCtx.Err()
				return
			}
		}
	}()

	sess := &SessionContext{}
	br := bufio.NewReaderSize(r, 8192)
	var readErr error

	for {
		if streamCtx.Err() != nil {
			break
		}
		line, tooLarge, err := readLineBounded(br, rpc.MaxMessageBytes)
		if tooLarge {
			resp := mustEncodeError("error", rpcCodeInvalidRequest, rpc.ErrMessageTooLarge.Error(), nil, "")
			if !sendLine(streamCtx, outCh, resp) {
				break
			}
			continue
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				readErr = err
			}
			break
		}
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) == 0 {
			continue
		}
		resp := sim.HandleLine(trimmed, sess)
		if !sendLine(streamCtx, outCh, resp) {
			break
		}
	}

	close(outCh)
	writeErr := <-writerDone
	if readErr != nil && ctx.Err() == nil {
		return readErr
	}
	if writeErr != nil && !errors.Is(writeErr, context.Canceled) && ctx.Err() == nil {
		return writeErr
	}
	return nil
}

func sendLine(ctx context.Context, outCh chan<- []byte, payload []byte) bool {
	if ctx.Err() != nil {
		return false
	}
	buf := make([]byte, len(payload)+1)
	copy(buf, payload)
	buf[len(payload)] = '\n'
	select {
	case outCh <- buf:
		return true
	case <-ctx.Done():
		return false
	}
}

func readLineBounded(br *bufio.Reader, maxBytes int) ([]byte, bool, error) {
	var buf []byte
	tooLarge := false
	for {
		frag, err := br.ReadSlice('\n')
		if len(frag) > 0 {
			if !tooLarge {
				if len(buf)+len(frag) > maxBytes+1 { // allow trailing '\n' within maxBytes+1
					tooLarge = true
					buf = nil
				} else {
					buf = append(buf, frag...)
				}
			}
		}
		if err == nil {
			break
		}
		if errors.Is(err, bufio.ErrBufferFull) {
			continue
		}
		if errors.Is(err, io.EOF) {
			if len(buf) > 0 && !tooLarge {
				return bytes.TrimRight(buf, "\r\n"), false, nil
			}
			if tooLarge {
				return nil, true, nil
			}
			return nil, false, io.EOF
		}
		return nil, false, err
	}
	if tooLarge {
		return nil, true, nil
	}
	trimmed := bytes.TrimRight(buf, "\r\n")
	if len(trimmed) > maxBytes {
		return nil, true, nil
	}
	return trimmed, false, nil
}

// Client is a line-delimited JSON-RPC 2.0 client with monotonic seq tracking and automatic snapshot resync.
type Client struct {
	rwc       io.ReadWriteCloser
	writeMu   sync.Mutex
	pendingMu sync.Mutex
	pending   map[string]chan rpc.RpcResponse
	nextID    atomic.Int64

	seqMu      sync.Mutex
	lastSeq    int64
	sessionTok string
	resyncing  bool

	events    chan rpc.EventEnvelope
	done      chan struct{}
	closeOnce sync.Once
	readErr   error

	onSeqGap func(expectedSeq, gotSeq int64)
	onResync func(rpc.StateSnapshot)
}

// ClientOption configures a Client.
type ClientOption func(*Client)

// WithOnSeqGap registers a callback invoked whenever an incoming EventEnvelope skips a seq number.
func WithOnSeqGap(fn func(expectedSeq, gotSeq int64)) ClientOption {
	return func(c *Client) {
		c.onSeqGap = fn
	}
}

// WithOnResync registers a callback invoked after automatic state.snapshot recovery from a seq gap.
func WithOnResync(fn func(rpc.StateSnapshot)) ClientOption {
	return func(c *Client) {
		c.onResync = fn
	}
}

// Dial connects to a tcp:// or pipe:// IPC server and starts the background reader.
func Dial(ctx context.Context, addr string, opts ...ClientOption) (*Client, error) {
	scheme, target, err := ParseListenAddr(addr)
	if err != nil {
		return nil, err
	}
	var conn net.Conn
	switch scheme {
	case "tcp":
		var d net.Dialer
		conn, err = d.DialContext(ctx, "tcp", target)
	case "pipe":
		conn, err = dialNamedPipe(ctx, target)
	default:
		return nil, fmt.Errorf("ipc: cannot dial scheme %q", scheme)
	}
	if err != nil {
		return nil, err
	}
	return NewClient(conn, opts...), nil
}

// NewClient wraps an open bidirectional stream (e.g. net.Conn or net.Pipe) as a JSON-RPC Client.
func NewClient(rwc io.ReadWriteCloser, opts ...ClientOption) *Client {
	c := &Client{
		rwc:     rwc,
		pending: make(map[string]chan rpc.RpcResponse),
		events:  make(chan rpc.EventEnvelope, 128),
		done:    make(chan struct{}),
	}
	for _, opt := range opts {
		if opt != nil {
			opt(c)
		}
	}
	go c.readLoop()
	return c
}

// Close closes the underlying transport and stops the reader loop.
func (c *Client) Close() error {
	var err error
	c.closeOnce.Do(func() {
		err = c.rwc.Close()
		<-c.done
	})
	return err
}

// Events returns the channel of received EventEnvelopes.
func (c *Client) Events() <-chan rpc.EventEnvelope {
	return c.events
}

// LastSeq returns the highest synchronized sequence number seen by the client.
func (c *Client) LastSeq() int64 {
	c.seqMu.Lock()
	defer c.seqMu.Unlock()
	return c.lastSeq
}

func (c *Client) readLoop() {
	defer close(c.done)
	defer close(c.events)
	defer c.failAllPending()

	br := bufio.NewReaderSize(c.rwc, 8192)
	for {
		line, tooLarge, err := readLineBounded(br, rpc.MaxMessageBytes)
		if tooLarge {
			c.readErr = rpc.ErrMessageTooLarge
			return
		}
		if err != nil {
			if !errors.Is(err, io.EOF) {
				c.readErr = err
			}
			return
		}
		trimmed := bytes.TrimSpace(line)
		if len(trimmed) == 0 {
			continue
		}

		var probe struct {
			JSONRPC string `json:"jsonrpc"`
		}
		if err := json.Unmarshal(trimmed, &probe); err != nil {
			continue
		}
		if probe.JSONRPC == rpc.JSONRPCVersion {
			var resp rpc.RpcResponse
			if err := rpc.DecodeStrict(trimmed, &resp); err != nil {
				continue
			}
			c.pendingMu.Lock()
			ch := c.pending[resp.ID]
			delete(c.pending, resp.ID)
			c.pendingMu.Unlock()
			if ch != nil {
				ch <- resp
			}
			continue
		}

		env, err := rpc.ParseEvent(trimmed)
		if err != nil {
			continue
		}
		c.handleIncomingEvent(env)
	}
}

func (c *Client) handleIncomingEvent(env rpc.EventEnvelope) {
	c.seqMu.Lock()
	if env.Seq <= c.lastSeq {
		c.seqMu.Unlock()
		return
	}
	expected := c.lastSeq + 1
	gap := false
	needResync := false
	if env.Seq > expected {
		gap = true
		if !c.resyncing {
			c.resyncing = true
			needResync = true
		}
	}
	c.lastSeq = env.Seq
	onGap := c.onSeqGap
	c.seqMu.Unlock()

	if gap && onGap != nil {
		onGap(expected, env.Seq)
	}
	if needResync {
		go c.resyncSnapshot()
	}

	select {
	case c.events <- env:
	default:
	}
}

func (c *Client) resyncSnapshot() {
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	snap, err := c.StateSnapshot(ctx)

	c.seqMu.Lock()
	c.resyncing = false
	onResync := c.onResync
	c.seqMu.Unlock()

	if err == nil && onResync != nil {
		onResync(snap)
	}
}

func (c *Client) failAllPending() {
	c.pendingMu.Lock()
	for id, ch := range c.pending {
		close(ch)
		delete(c.pending, id)
	}
	c.pendingMu.Unlock()
}

// Call executes a JSON-RPC 2.0 request and strictly decodes the result into out (if non-nil).
func (c *Client) Call(ctx context.Context, method string, params any, out any) error {
	id := fmt.Sprintf("req-%d", c.nextID.Add(1))

	var rawParams json.RawMessage
	if params != nil {
		b, err := rpc.MarshalMessage(params)
		if err != nil {
			return err
		}
		rawParams = b
	}

	c.seqMu.Lock()
	tok := c.sessionTok
	c.seqMu.Unlock()

	req := rpc.RpcRequest{
		JSONRPC:      rpc.JSONRPCVersion,
		ID:           id,
		Method:       method,
		Params:       rawParams,
		SessionToken: tok,
	}
	payload, err := rpc.MarshalMessage(req)
	if err != nil {
		return err
	}

	ch := make(chan rpc.RpcResponse, 1)
	c.pendingMu.Lock()
	c.pending[id] = ch
	c.pendingMu.Unlock()

	c.writeMu.Lock()
	_, wErr := c.rwc.Write(append(payload, '\n'))
	c.writeMu.Unlock()
	if wErr != nil {
		c.pendingMu.Lock()
		delete(c.pending, id)
		c.pendingMu.Unlock()
		return wErr
	}

	select {
	case resp, ok := <-ch:
		if !ok {
			if c.readErr != nil {
				return c.readErr
			}
			return io.EOF
		}
		if resp.Error != nil {
			return fmt.Errorf("rpc error (%d): %s", resp.Error.Code, resp.Error.Message)
		}
		if out != nil {
			return rpc.DecodeStrict(resp.Result, out)
		}
		return nil
	case <-ctx.Done():
		c.pendingMu.Lock()
		delete(c.pending, id)
		c.pendingMu.Unlock()
		return ctx.Err()
	case <-c.done:
		if c.readErr != nil {
			return c.readErr
		}
		return io.EOF
	}
}

// Hello performs the initial IPC handshake and stores the returned sessionToken.
func (c *Client) Hello(ctx context.Context, req rpc.HelloRequest) (rpc.HelloResponse, error) {
	var resp rpc.HelloResponse
	if err := c.Call(ctx, rpc.MethodHello, req, &resp); err != nil {
		return rpc.HelloResponse{}, err
	}
	c.seqMu.Lock()
	c.sessionTok = resp.SessionToken
	c.seqMu.Unlock()
	return resp, nil
}

// StateSnapshot fetches the authoritative StateSnapshot and synchronizes LastSeq.
func (c *Client) StateSnapshot(ctx context.Context) (rpc.StateSnapshot, error) {
	var snap rpc.StateSnapshot
	if err := c.Call(ctx, rpc.MethodStateSnapshot, rpc.EmptyParams{}, &snap); err != nil {
		return rpc.StateSnapshot{}, err
	}
	c.seqMu.Lock()
	if snap.Seq > c.lastSeq {
		c.lastSeq = snap.Seq
	}
	c.seqMu.Unlock()
	return snap, nil
}

// SubscriptionList fetches the list of configured subscriptions and server entries.
func (c *Client) SubscriptionList(ctx context.Context) (rpc.SubscriptionListResponse, error) {
	var resp rpc.SubscriptionListResponse
	if err := c.Call(ctx, rpc.MethodSubscriptionList, rpc.EmptyParams{}, &resp); err != nil {
		return rpc.SubscriptionListResponse{}, err
	}
	return resp, nil
}

// Connect initiates connection / scenario playback.
func (c *Client) Connect(ctx context.Context, req rpc.ConnectRequest) (rpc.ConnectResponse, error) {
	var resp rpc.ConnectResponse
	if err := c.Call(ctx, rpc.MethodConnect, req, &resp); err != nil {
		return rpc.ConnectResponse{}, err
	}
	return resp, nil
}

// Disconnect stops playback and transitions the engine to Idle.
func (c *Client) Disconnect(ctx context.Context) (rpc.DisconnectResponse, error) {
	var resp rpc.DisconnectResponse
	if err := c.Call(ctx, rpc.MethodDisconnect, rpc.EmptyParams{}, &resp); err != nil {
		return rpc.DisconnectResponse{}, err
	}
	return resp, nil
}
