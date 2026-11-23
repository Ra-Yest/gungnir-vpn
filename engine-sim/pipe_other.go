//go:build !windows

package enginesim

import (
	"context"
	"errors"
	"net"
)

func pipeSupported() bool { return false }

func listenNamedPipe(string) (net.Listener, error) {
	return nil, errors.New("ipc: Windows named pipes are only supported on Windows")
}

func dialNamedPipe(context.Context, string) (net.Conn, error) {
	return nil, errors.New("ipc: Windows named pipes are only supported on Windows")
}
