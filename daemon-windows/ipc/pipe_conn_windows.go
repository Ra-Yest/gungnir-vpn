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

	"golang.org/x/sys/windows"
)

var (
	procWaitNamedPipeW      = kernel32DLL.NewProc("WaitNamedPipeW")
	procCancelSynchronousIo = kernel32DLL.NewProc("CancelSynchronousIo")
)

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
