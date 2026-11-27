//go:build !windows

package enginesim

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
)

// ErrListenerClosed is returned by Accept after the PipeListener has closed.
var ErrListenerClosed = errors.New("engine-sim: pipe listener closed")

// PipeListener accepts client connections on a local IPC endpoint.
type PipeListener interface {
	Accept(ctx context.Context) (io.ReadWriteCloser, error)
	Close() error
	Addr() string
}

type unixPipeListener struct {
	addr string
	sock string
	ln   net.Listener
}

func pipeSocketPath(pipeName string) string {
	sum := sha256.Sum256([]byte(pipeName))
	return filepath.Join(os.TempDir(), "gungnir-sim-"+hex.EncodeToString(sum[:8])+".sock")
}

// ListenPipe creates a Unix domain socket listener mapped from pipeName.
func ListenPipe(pipeName string) (PipeListener, error) {
	if pipeName == "" {
		return nil, errors.New("engine-sim: pipe name is required")
	}
	sock := pipeSocketPath(pipeName)
	_ = os.Remove(sock)
	ln, err := net.Listen("unix", sock)
	if err != nil {
		return nil, fmt.Errorf("engine-sim: listen unix %s: %w", sock, err)
	}
	return &unixPipeListener{addr: pipeName, sock: sock, ln: ln}, nil
}

func (l *unixPipeListener) Addr() string {
	return l.addr
}

func (l *unixPipeListener) Close() error {
	err := l.ln.Close()
	_ = os.Remove(l.sock)
	return err
}

func (l *unixPipeListener) Accept(ctx context.Context) (io.ReadWriteCloser, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	stop := context.AfterFunc(ctx, func() { _ = l.ln.Close() })
	defer stop()
	conn, err := l.ln.Accept()
	if err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		if errors.Is(err, net.ErrClosed) {
			return nil, ErrListenerClosed
		}
		return nil, err
	}
	return conn, nil
}

// DialPipe dials a local IPC endpoint mapped from pipeName.
func DialPipe(ctx context.Context, pipeName string) (io.ReadWriteCloser, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if pipeName == "" {
		return nil, errors.New("engine-sim: pipe name is required")
	}
	var d net.Dialer
	return d.DialContext(ctx, "unix", pipeSocketPath(pipeName))
}
