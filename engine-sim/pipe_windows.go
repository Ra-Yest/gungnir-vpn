//go:build windows

package enginesim

import (
	"context"
	"errors"
	"fmt"
	"io"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"

	"golang.org/x/sys/windows"
)

const (
	pipeBufferBytes   = 64 * 1024
	pipeDefaultWaitMs = 500
)

var (
	kernel32DLL      = syscall.NewLazyDLL("kernel32.dll")
	procWaitNamedPip = kernel32DLL.NewProc("WaitNamedPipeW")

	// ErrListenerClosed is returned by Accept after the PipeListener has closed.
	ErrListenerClosed = errors.New("engine-sim: pipe listener closed")
)

// PipeListener accepts client connections on a Windows Named Pipe.
type PipeListener interface {
	Accept(ctx context.Context) (io.ReadWriteCloser, error)
	Close() error
	Addr() string
}

type winPipeListener struct {
	pipeName string
	pipeUTF  *uint16

	mu        sync.Mutex
	opMu      sync.RWMutex
	closeOnce sync.Once
	closed    bool
	pending   windows.Handle
	closeEvt  windows.Handle
}

// ListenPipe creates the initial Windows Named Pipe server instance so clients
// can immediately connect as soon as ListenPipe returns.
func ListenPipe(pipeName string) (PipeListener, error) {
	if pipeName == "" {
		return nil, errors.New("engine-sim: pipe name is required")
	}
	u16, err := windows.UTF16PtrFromString(pipeName)
	if err != nil {
		return nil, fmt.Errorf("engine-sim: invalid pipe name %q: %w", pipeName, err)
	}
	closeEvt, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		return nil, fmt.Errorf("engine-sim: create listener event: %w", err)
	}
	firstHandle, err := createServerPipeInstance(u16)
	if err != nil {
		_ = windows.CloseHandle(closeEvt)
		return nil, fmt.Errorf("engine-sim: CreateNamedPipe(%s): %w", pipeName, err)
	}
	return &winPipeListener{
		pipeName: pipeName,
		pipeUTF:  u16,
		closeEvt: closeEvt,
		pending:  firstHandle,
	}, nil
}

func createServerPipeInstance(pipeUTF *uint16) (windows.Handle, error) {
	return windows.CreateNamedPipe(
		pipeUTF,
		windows.PIPE_ACCESS_DUPLEX|windows.FILE_FLAG_OVERLAPPED,
		windows.PIPE_TYPE_BYTE|windows.PIPE_READMODE_BYTE|windows.PIPE_WAIT|windows.PIPE_REJECT_REMOTE_CLIENTS,
		windows.PIPE_UNLIMITED_INSTANCES,
		pipeBufferBytes,
		pipeBufferBytes,
		pipeDefaultWaitMs,
		nil,
	)
}

func (l *winPipeListener) Addr() string {
	return l.pipeName
}

func (l *winPipeListener) Close() error {
	l.closeOnce.Do(func() {
		l.mu.Lock()
		l.closed = true
		pending := l.pending
		l.pending = 0
		closeEvt := l.closeEvt
		l.mu.Unlock()

		if closeEvt != 0 {
			_ = windows.SetEvent(closeEvt)
		}
		if pending != 0 {
			_ = windows.CancelIoEx(pending, nil)
			_ = windows.CloseHandle(pending)
		}

		// Wait for all in-flight Accept calls (WaitForMultipleObjects on closeEvt)
		// to return before closing the event handle.
		l.opMu.Lock()
		l.closeEvt = 0
		l.opMu.Unlock()

		if closeEvt != 0 {
			_ = windows.CloseHandle(closeEvt)
		}
	})
	return nil
}

func (l *winPipeListener) Accept(ctx context.Context) (io.ReadWriteCloser, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	l.opMu.RLock()
	defer l.opMu.RUnlock()

	l.mu.Lock()
	if l.closed || l.closeEvt == 0 {
		l.mu.Unlock()
		return nil, ErrListenerClosed
	}
	h := l.pending
	l.pending = 0
	closeEvt := l.closeEvt
	l.mu.Unlock()

	if h == 0 {
		var err error
		h, err = createServerPipeInstance(l.pipeUTF)
		if err != nil {
			return nil, fmt.Errorf("engine-sim: CreateNamedPipe(%s): %w", l.pipeName, err)
		}
	}

	ovEvt, err := windows.CreateEvent(nil, 1, 0, nil)
	if err != nil {
		_ = windows.CloseHandle(h)
		return nil, fmt.Errorf("engine-sim: create accept event: %w", err)
	}
	defer func() { _ = windows.CloseHandle(ovEvt) }()

	ov := &windows.Overlapped{HEvent: ovEvt}
	var pinner runtime.Pinner
	pinner.Pin(ov)
	defer pinner.Unpin()
	err = windows.ConnectNamedPipe(h, ov)
	switch {
	case err == nil, errors.Is(err, windows.ERROR_PIPE_CONNECTED):
		l.mu.Lock()
		isClosed := l.closed
		l.mu.Unlock()
		if isClosed {
			_ = windows.CloseHandle(h)
			return nil, ErrListenerClosed
		}
		l.replenishPendingInstance()
		return newWinPipeConn(h, true)
	case errors.Is(err, windows.ERROR_IO_PENDING):
		stopWatch := context.AfterFunc(ctx, func() {
			_ = windows.CancelIoEx(h, ov)
		})
		waitHandles := []windows.Handle{ovEvt, closeEvt}
		waitRes, waitErr := windows.WaitForMultipleObjects(waitHandles, false, windows.INFINITE)
		stopWatch()

		if waitErr != nil || waitRes != windows.WAIT_OBJECT_0 {
			_ = windows.CancelIoEx(h, ov)
			var ignored uint32
			_ = windows.GetOverlappedResult(h, ov, &ignored, true)
			_ = windows.CloseHandle(h)
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			l.mu.Lock()
			isClosed := l.closed
			l.mu.Unlock()
			if isClosed {
				return nil, ErrListenerClosed
			}
			if waitErr != nil {
				return nil, waitErr
			}
			return nil, ErrListenerClosed
		}

		var transferred uint32
		if ovErr := windows.GetOverlappedResult(h, ov, &transferred, true); ovErr != nil {
			_ = windows.CloseHandle(h)
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			if errors.Is(ovErr, windows.ERROR_OPERATION_ABORTED) {
				return nil, ErrListenerClosed
			}
			return nil, ovErr
		}
		l.replenishPendingInstance()
		return newWinPipeConn(h, true)
	default:
		_ = windows.CloseHandle(h)
		return nil, err
	}
}

func (l *winPipeListener) replenishPendingInstance() {
	l.mu.Lock()
	closed := l.closed
	hasPending := l.pending != 0
	l.mu.Unlock()
	if closed || hasPending {
		return
	}
	nextHandle, err := createServerPipeInstance(l.pipeUTF)
	if err != nil {
		return
	}
	l.mu.Lock()
	if l.closed || l.pending != 0 {
		l.mu.Unlock()
		_ = windows.CloseHandle(nextHandle)
		return
	}
	l.pending = nextHandle
	l.mu.Unlock()
}

// DialPipe connects to a Windows Named Pipe using overlapped I/O.
func DialPipe(ctx context.Context, pipeName string) (io.ReadWriteCloser, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if pipeName == "" {
		return nil, errors.New("engine-sim: pipe name is required")
	}
	u16, err := windows.UTF16PtrFromString(pipeName)
	if err != nil {
		return nil, fmt.Errorf("engine-sim: invalid pipe name %q: %w", pipeName, err)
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
			waitNamedPipe(u16, 100)
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(10 * time.Millisecond):
				continue
			}
		}
		return nil, fmt.Errorf("engine-sim: dial pipe %s: %w", pipeName, err)
	}
}

func waitNamedPipe(pipeUTF *uint16, timeoutMs uint32) {
	_, _, _ = procWaitNamedPip.Call(
		uintptr(unsafe.Pointer(pipeUTF)),
		uintptr(timeoutMs),
	)
}

type winPipeConn struct {
	handle   windows.Handle
	isServer bool

	closed    atomic.Bool
	closeOnce sync.Once
	opMu      sync.RWMutex
	closeEvt  windows.Handle

	readMu  sync.Mutex
	readEvt windows.Handle
	readOv  *windows.Overlapped
	readN   *uint32
	readBuf []byte

	writeMu  sync.Mutex
	writeEvt windows.Handle
	writeOv  *windows.Overlapped
	writeN   *uint32
	writeBuf []byte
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
		closeEvt: closeEvt,
		readEvt:  readEvt,
		readOv:   new(windows.Overlapped),
		readN:    new(uint32),
		readBuf:  make([]byte, pipeBufferBytes),
		writeEvt: writeEvt,
		writeOv:  new(windows.Overlapped),
		writeN:   new(uint32),
		writeBuf: make([]byte, pipeBufferBytes),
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

	chunk := len(p)
	if chunk > len(c.readBuf) {
		chunk = len(c.readBuf)
	}
	var pinner runtime.Pinner
	pinner.Pin(c.readOv)
	pinner.Pin(c.readN)
	pinner.Pin(&c.readBuf[0])
	defer pinner.Unpin()

	_ = windows.ResetEvent(c.readEvt)
	*c.readOv = windows.Overlapped{HEvent: c.readEvt}
	*c.readN = 0
	err := windows.ReadFile(c.handle, c.readBuf[:chunk], c.readN, c.readOv)
	if err == nil {
		n := int(*c.readN)
		if n == 0 {
			return 0, io.EOF
		}
		copy(p[:n], c.readBuf[:n])
		return n, nil
	}
	if errors.Is(err, windows.ERROR_BROKEN_PIPE) || errors.Is(err, windows.ERROR_NO_DATA) || errors.Is(err, windows.ERROR_HANDLE_EOF) {
		return 0, io.EOF
	}
	if !errors.Is(err, windows.ERROR_IO_PENDING) {
		return 0, err
	}

	waitRes, waitErr := windows.WaitForMultipleObjects([]windows.Handle{c.readEvt, c.closeEvt}, false, windows.INFINITE)
	if waitErr != nil || waitRes != windows.WAIT_OBJECT_0 {
		_ = windows.CancelIoEx(c.handle, c.readOv)
		var done uint32
		_ = windows.GetOverlappedResult(c.handle, c.readOv, &done, true)
		if c.closed.Load() {
			return 0, io.EOF
		}
		if waitErr != nil {
			return 0, waitErr
		}
		return 0, io.EOF
	}

	if ovErr := windows.GetOverlappedResult(c.handle, c.readOv, c.readN, true); ovErr != nil {
		if errors.Is(ovErr, windows.ERROR_BROKEN_PIPE) || errors.Is(ovErr, windows.ERROR_NO_DATA) || errors.Is(ovErr, windows.ERROR_HANDLE_EOF) || errors.Is(ovErr, windows.ERROR_OPERATION_ABORTED) {
			return 0, io.EOF
		}
		return 0, ovErr
	}
	n := int(*c.readN)
	if n == 0 {
		return 0, io.EOF
	}
	copy(p[:n], c.readBuf[:n])
	return n, nil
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

	var pinner runtime.Pinner
	pinner.Pin(c.writeOv)
	pinner.Pin(c.writeN)
	pinner.Pin(&c.writeBuf[0])
	defer pinner.Unpin()

	total := 0
	for total < len(p) {
		if c.closed.Load() {
			return total, io.ErrClosedPipe
		}
		chunk := len(p) - total
		if chunk > len(c.writeBuf) {
			chunk = len(c.writeBuf)
		}
		copy(c.writeBuf[:chunk], p[total:total+chunk])

		_ = windows.ResetEvent(c.writeEvt)
		*c.writeOv = windows.Overlapped{HEvent: c.writeEvt}
		*c.writeN = 0
		err := windows.WriteFile(c.handle, c.writeBuf[:chunk], c.writeN, c.writeOv)
		if err == nil {
			n := int(*c.writeN)
			if n == 0 {
				return total, io.ErrShortWrite
			}
			total += n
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
			_ = windows.CancelIoEx(c.handle, c.writeOv)
			var done uint32
			_ = windows.GetOverlappedResult(c.handle, c.writeOv, &done, true)
			if c.closed.Load() {
				return total, io.ErrClosedPipe
			}
			if waitErr != nil {
				return total, waitErr
			}
			return total, io.ErrClosedPipe
		}

		if ovErr := windows.GetOverlappedResult(c.handle, c.writeOv, c.writeN, true); ovErr != nil {
			if errors.Is(ovErr, windows.ERROR_BROKEN_PIPE) || errors.Is(ovErr, windows.ERROR_NO_DATA) || errors.Is(ovErr, windows.ERROR_OPERATION_ABORTED) {
				return total, io.ErrClosedPipe
			}
			return total, ovErr
		}
		n := int(*c.writeN)
		if n == 0 {
			return total, io.ErrShortWrite
		}
		total += n
	}
	return total, nil
}

func (c *winPipeConn) Close() error {
	var closeErr error
	c.closeOnce.Do(func() {
		c.closed.Store(true)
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
