//go:build windows

package enginesim

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"runtime"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
	"unsafe"
)

const (
	pipeAccessDuplex       = 0x00000003
	fileFlagOverlapped     = 0x40000000
	pipeTypeByte           = 0x00000000
	pipeReadModeByte       = 0x00000000
	pipeWait               = 0x00000000
	pipeUnlimitedInstances = 255
	pipeBufSize            = 65536

	errPipeConnected    syscall.Errno = 535
	errPipeBusy         syscall.Errno = 231
	errBrokenPipe       syscall.Errno = 109
	errNoData           syscall.Errno = 232
	errPipeNotConnected syscall.Errno = 233
	errOperationAborted syscall.Errno = 995
	errFileNotFound     syscall.Errno = 2

	waitObject0 = 0x00000000
	waitTimeout = 0x00000102
)

var (
	kernel32                = syscall.NewLazyDLL("kernel32.dll")
	procCreateNamedPipeW    = kernel32.NewProc("CreateNamedPipeW")
	procConnectNamedPipe    = kernel32.NewProc("ConnectNamedPipe")
	procDisconnectNamedPipe = kernel32.NewProc("DisconnectNamedPipe")
	procWaitNamedPipeW      = kernel32.NewProc("WaitNamedPipeW")
	procCreateEventW        = kernel32.NewProc("CreateEventW")
	procSetEvent            = kernel32.NewProc("SetEvent")
	procResetEvent          = kernel32.NewProc("ResetEvent")
	procGetOverlappedResult = kernel32.NewProc("GetOverlappedResult")
	procCancelIoEx          = kernel32.NewProc("CancelIoEx")
	procWaitForMultipleObjs = kernel32.NewProc("WaitForMultipleObjects")
)

func pipeSupported() bool { return true }

type pipeAddr string

func (a pipeAddr) Network() string { return "pipe" }
func (a pipeAddr) String() string  { return string(a) }

type pipeListener struct {
	name       string
	closeEvent syscall.Handle
	closed     atomic.Bool
	closeOnce  sync.Once
	acceptMu   sync.Mutex
}

func listenNamedPipe(name string) (net.Listener, error) {
	ev, err := createManualResetEvent()
	if err != nil {
		return nil, fmt.Errorf("pipe: CreateEventW: %w", err)
	}
	// Verify we can create the initial pipe instance immediately so invalid names fail fast.
	h, err := createPipeInstance(name)
	if err != nil {
		_ = syscall.CloseHandle(ev)
		return nil, fmt.Errorf("pipe: CreateNamedPipeW(%q): %w", name, err)
	}
	_ = syscall.CloseHandle(h)

	return &pipeListener{
		name:       name,
		closeEvent: ev,
	}, nil
}

func (l *pipeListener) Addr() net.Addr { return pipeAddr(l.name) }

func (l *pipeListener) Close() error {
	l.closeOnce.Do(func() {
		l.closed.Store(true)
		_, _, _ = procSetEvent.Call(uintptr(l.closeEvent))
		l.acceptMu.Lock()
		_ = syscall.CloseHandle(l.closeEvent)
		l.acceptMu.Unlock()
	})
	return nil
}

func (l *pipeListener) Accept() (net.Conn, error) {
	l.acceptMu.Lock()
	defer l.acceptMu.Unlock()

	if l.closed.Load() {
		return nil, net.ErrClosed
	}

	h, err := createPipeInstance(l.name)
	if err != nil {
		return nil, fmt.Errorf("pipe: CreateNamedPipeW: %w", err)
	}
	acceptEv, err := createManualResetEvent()
	if err != nil {
		_ = syscall.CloseHandle(h)
		return nil, fmt.Errorf("pipe: CreateEventW: %w", err)
	}
	defer syscall.CloseHandle(acceptEv)

	var ov syscall.Overlapped
	ov.HEvent = acceptEv

	r1, _, e1 := procConnectNamedPipe.Call(uintptr(h), uintptr(unsafe.Pointer(&ov)))
	if r1 == 0 {
		switch e1 {
		case errPipeConnected:
			// Client connected before ConnectNamedPipe was called.
		case syscall.ERROR_IO_PENDING:
			handles := [2]syscall.Handle{acceptEv, l.closeEvent}
			res, _, waitErr := procWaitForMultipleObjs.Call(
				2,
				uintptr(unsafe.Pointer(&handles[0])),
				0,
				uintptr(syscall.INFINITE),
			)
			runtime.KeepAlive(&handles)
			switch res {
			case waitObject0:
				var transferred uint32
				r2, _, e2 := procGetOverlappedResult.Call(
					uintptr(h),
					uintptr(unsafe.Pointer(&ov)),
					uintptr(unsafe.Pointer(&transferred)),
					1,
				)
				runtime.KeepAlive(&ov)
				if r2 == 0 {
					_ = syscall.CloseHandle(h)
					if l.closed.Load() {
						return nil, net.ErrClosed
					}
					return nil, e2
				}
			case waitObject0 + 1:
				_, _, _ = procCancelIoEx.Call(uintptr(h), uintptr(unsafe.Pointer(&ov)))
				var transferred uint32
				_, _, _ = procGetOverlappedResult.Call(
					uintptr(h),
					uintptr(unsafe.Pointer(&ov)),
					uintptr(unsafe.Pointer(&transferred)),
					1,
				)
				runtime.KeepAlive(&ov)
				_ = syscall.CloseHandle(h)
				return nil, net.ErrClosed
			default:
				_, _, _ = procCancelIoEx.Call(uintptr(h), uintptr(unsafe.Pointer(&ov)))
				_ = syscall.CloseHandle(h)
				return nil, waitErr
			}
		default:
			_ = syscall.CloseHandle(h)
			return nil, e1
		}
	}

	conn, err := newPipeConn(h, l.name, true)
	if err != nil {
		_, _, _ = procDisconnectNamedPipe.Call(uintptr(h))
		_ = syscall.CloseHandle(h)
		return nil, err
	}
	return conn, nil
}

func dialNamedPipe(ctx context.Context, name string) (net.Conn, error) {
	utf16Name, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return nil, err
	}

	for {
		h, err := syscall.CreateFile(
			utf16Name,
			syscall.GENERIC_READ|syscall.GENERIC_WRITE,
			0,
			nil,
			syscall.OPEN_EXISTING,
			fileFlagOverlapped,
			0,
		)
		if err == nil {
			conn, cerr := newPipeConn(h, name, false)
			if cerr != nil {
				_ = syscall.CloseHandle(h)
				return nil, cerr
			}
			return conn, nil
		}

		if !errors.Is(err, errPipeBusy) && !errors.Is(err, errFileNotFound) {
			return nil, fmt.Errorf("pipe: CreateFile(%q): %w", name, err)
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		if errors.Is(err, errPipeBusy) {
			_, _, _ = procWaitNamedPipeW.Call(uintptr(unsafe.Pointer(utf16Name)), 50)
		} else {
			timer := time.NewTimer(25 * time.Millisecond)
			select {
			case <-ctx.Done():
				timer.Stop()
				return nil, ctx.Err()
			case <-timer.C:
			}
		}
	}
}

func createPipeInstance(name string) (syscall.Handle, error) {
	utf16Name, err := syscall.UTF16PtrFromString(name)
	if err != nil {
		return syscall.InvalidHandle, err
	}
	r1, _, e1 := procCreateNamedPipeW.Call(
		uintptr(unsafe.Pointer(utf16Name)),
		pipeAccessDuplex|fileFlagOverlapped,
		pipeTypeByte|pipeReadModeByte|pipeWait,
		pipeUnlimitedInstances,
		pipeBufSize,
		pipeBufSize,
		0,
		0,
	)
	h := syscall.Handle(r1)
	if h == syscall.InvalidHandle {
		return syscall.InvalidHandle, e1
	}
	return h, nil
}

func createManualResetEvent() (syscall.Handle, error) {
	r1, _, e1 := procCreateEventW.Call(0, 1, 0, 0)
	if r1 == 0 {
		return 0, e1
	}
	return syscall.Handle(r1), nil
}

type pipeConn struct {
	h          syscall.Handle
	name       string
	isServer   bool
	readEvent  syscall.Handle
	writeEvent syscall.Handle
	closeEvent syscall.Handle

	readMu  sync.Mutex
	writeMu sync.Mutex

	deadlineMu    sync.Mutex
	readDeadline  time.Time
	writeDeadline time.Time

	closed    atomic.Bool
	closeOnce sync.Once
}

func newPipeConn(h syscall.Handle, name string, isServer bool) (*pipeConn, error) {
	rev, err := createManualResetEvent()
	if err != nil {
		return nil, err
	}
	wev, err := createManualResetEvent()
	if err != nil {
		_ = syscall.CloseHandle(rev)
		return nil, err
	}
	cev, err := createManualResetEvent()
	if err != nil {
		_ = syscall.CloseHandle(rev)
		_ = syscall.CloseHandle(wev)
		return nil, err
	}
	return &pipeConn{
		h:          h,
		name:       name,
		isServer:   isServer,
		readEvent:  rev,
		writeEvent: wev,
		closeEvent: cev,
	}, nil
}

func (c *pipeConn) LocalAddr() net.Addr  { return pipeAddr(c.name) }
func (c *pipeConn) RemoteAddr() net.Addr { return pipeAddr(c.name) }

func (c *pipeConn) SetDeadline(t time.Time) error {
	c.deadlineMu.Lock()
	c.readDeadline = t
	c.writeDeadline = t
	c.deadlineMu.Unlock()
	return nil
}

func (c *pipeConn) SetReadDeadline(t time.Time) error {
	c.deadlineMu.Lock()
	c.readDeadline = t
	c.deadlineMu.Unlock()
	return nil
}

func (c *pipeConn) SetWriteDeadline(t time.Time) error {
	c.deadlineMu.Lock()
	c.writeDeadline = t
	c.deadlineMu.Unlock()
	return nil
}

func (c *pipeConn) getReadDeadline() time.Time {
	c.deadlineMu.Lock()
	d := c.readDeadline
	c.deadlineMu.Unlock()
	return d
}

func (c *pipeConn) getWriteDeadline() time.Time {
	c.deadlineMu.Lock()
	d := c.writeDeadline
	c.deadlineMu.Unlock()
	return d
}

func (c *pipeConn) Read(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	c.readMu.Lock()
	defer c.readMu.Unlock()

	if c.closed.Load() {
		return 0, net.ErrClosed
	}

	_, _, _ = procResetEvent.Call(uintptr(c.readEvent))
	var ov syscall.Overlapped
	ov.HEvent = c.readEvent

	var n uint32
	err := syscall.ReadFile(c.h, p, &n, &ov)
	if err == nil {
		return int(n), nil
	}
	if !errors.Is(err, syscall.ERROR_IO_PENDING) {
		return 0, c.mapPipeErr(err, true)
	}

	n, werr := c.waitIO(&ov, c.readEvent, c.getReadDeadline())
	runtime.KeepAlive(p)
	runtime.KeepAlive(&ov)
	if werr != nil {
		return 0, c.mapPipeErr(werr, true)
	}
	return int(n), nil
}

func (c *pipeConn) Write(p []byte) (int, error) {
	c.writeMu.Lock()
	defer c.writeMu.Unlock()

	if c.closed.Load() {
		return 0, net.ErrClosed
	}

	total := 0
	for total < len(p) {
		_, _, _ = procResetEvent.Call(uintptr(c.writeEvent))
		var ov syscall.Overlapped
		ov.HEvent = c.writeEvent

		chunk := p[total:]
		var n uint32
		err := syscall.WriteFile(c.h, chunk, &n, &ov)
		if err == nil {
			total += int(n)
			continue
		}
		if !errors.Is(err, syscall.ERROR_IO_PENDING) {
			return total, c.mapPipeErr(err, false)
		}

		n, werr := c.waitIO(&ov, c.writeEvent, c.getWriteDeadline())
		runtime.KeepAlive(chunk)
		runtime.KeepAlive(&ov)
		if werr != nil {
			return total, c.mapPipeErr(werr, false)
		}
		total += int(n)
	}
	return total, nil
}

func (c *pipeConn) waitIO(ov *syscall.Overlapped, ioEvent syscall.Handle, deadline time.Time) (uint32, error) {
	timeoutMs := uint32(syscall.INFINITE)
	if !deadline.IsZero() {
		rem := time.Until(deadline)
		if rem <= 0 {
			_, _, _ = procCancelIoEx.Call(uintptr(c.h), uintptr(unsafe.Pointer(ov)))
			var n uint32
			_, _, _ = procGetOverlappedResult.Call(uintptr(c.h), uintptr(unsafe.Pointer(ov)), uintptr(unsafe.Pointer(&n)), 1)
			return 0, os.ErrDeadlineExceeded
		}
		ms := rem.Milliseconds()
		if ms < 1 {
			ms = 1
		}
		timeoutMs = uint32(ms)
	}

	handles := [2]syscall.Handle{ioEvent, c.closeEvent}
	res, _, waitErr := procWaitForMultipleObjs.Call(
		2,
		uintptr(unsafe.Pointer(&handles[0])),
		0,
		uintptr(timeoutMs),
	)
	runtime.KeepAlive(&handles)

	switch res {
	case waitObject0:
		var n uint32
		r1, _, e1 := procGetOverlappedResult.Call(uintptr(c.h), uintptr(unsafe.Pointer(ov)), uintptr(unsafe.Pointer(&n)), 1)
		if r1 == 0 {
			return 0, e1
		}
		return n, nil
	case waitObject0 + 1:
		_, _, _ = procCancelIoEx.Call(uintptr(c.h), uintptr(unsafe.Pointer(ov)))
		var n uint32
		_, _, _ = procGetOverlappedResult.Call(uintptr(c.h), uintptr(unsafe.Pointer(ov)), uintptr(unsafe.Pointer(&n)), 1)
		return 0, net.ErrClosed
	case waitTimeout:
		_, _, _ = procCancelIoEx.Call(uintptr(c.h), uintptr(unsafe.Pointer(ov)))
		var n uint32
		r1, _, e1 := procGetOverlappedResult.Call(uintptr(c.h), uintptr(unsafe.Pointer(ov)), uintptr(unsafe.Pointer(&n)), 1)
		if r1 != 0 {
			return n, nil
		}
		if errors.Is(e1, errOperationAborted) {
			return 0, os.ErrDeadlineExceeded
		}
		return 0, os.ErrDeadlineExceeded
	default:
		return 0, waitErr
	}
}

func (c *pipeConn) mapPipeErr(err error, isRead bool) error {
	if errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(err, net.ErrClosed) {
		return err
	}
	if c.closed.Load() || errors.Is(err, errOperationAborted) {
		return net.ErrClosed
	}
	if errors.Is(err, errBrokenPipe) || errors.Is(err, errNoData) || errors.Is(err, errPipeNotConnected) {
		if isRead {
			return io.EOF
		}
		return io.ErrClosedPipe
	}
	return err
}

func (c *pipeConn) Close() error {
	c.closeOnce.Do(func() {
		c.closed.Store(true)
		_, _, _ = procSetEvent.Call(uintptr(c.closeEvent))
		_, _, _ = procCancelIoEx.Call(uintptr(c.h), 0)

		c.readMu.Lock()
		c.writeMu.Lock()
		if c.isServer {
			_, _, _ = procDisconnectNamedPipe.Call(uintptr(c.h))
		}
		_ = syscall.CloseHandle(c.h)
		_ = syscall.CloseHandle(c.readEvent)
		_ = syscall.CloseHandle(c.writeEvent)
		_ = syscall.CloseHandle(c.closeEvent)
		c.writeMu.Unlock()
		c.readMu.Unlock()
	})
	return nil
}
