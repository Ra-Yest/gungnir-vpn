// Package vpnctl provides a Protobuf Named Pipe client and CLI implementation
// for controlling Gungnir VPN daemon or engine-sim.
package vpnctl

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"
	"sync/atomic"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
	enginesim "github.com/gungnir-vpn/gungnir-vpn/engine-sim"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
)

// DialFunc opens a bidirectional stream to a Named Pipe endpoint.
type DialFunc func(ctx context.Context, pipeName string) (io.ReadWriteCloser, error)

// RPCError wraps an ErrorCode returned by the remote EngineEnvelope.
type RPCError struct {
	RequestID string
	Err       *enginev1.RpcError
}

func (e *RPCError) Error() string {
	if e == nil || e.Err == nil {
		return "vpnctl: unknown rpc error"
	}
	return fmt.Sprintf("vpnctl: rpc error [%s] %s (request_id=%s)", e.Err.GetCode().String(), e.Err.GetMessage(), e.RequestID)
}

// Client speaks length-prefixed binary Protobuf RPC over a Named Pipe.
type Client struct {
	rw    io.ReadWriteCloser
	seqID atomic.Uint64
}

// NewClient wraps an open bidirectional stream.
func NewClient(rw io.ReadWriteCloser) (*Client, error) {
	if rw == nil {
		return nil, errors.New("vpnctl: connection is nil")
	}
	return &Client{rw: rw}, nil
}

// Dial connects to pipeName using enginesim.DialPipe.
func Dial(ctx context.Context, pipeName string) (*Client, error) {
	rw, err := enginesim.DialPipe(ctx, pipeName)
	if err != nil {
		return nil, err
	}
	return NewClient(rw)
}

// Close closes the underlying pipe connection.
func (c *Client) Close() error {
	if c == nil || c.rw == nil {
		return nil
	}
	return c.rw.Close()
}

// Call sends req inside an EngineEnvelope and validates the matching response request_id.
func (c *Client) Call(ctx context.Context, req *enginev1.EngineRequest) (*enginev1.EngineResponse, error) {
	if c == nil || c.rw == nil {
		return nil, errors.New("vpnctl: client not connected")
	}
	if req == nil {
		return nil, errors.New("vpnctl: request is nil")
	}
	if ctx == nil {
		ctx = context.Background()
	}

	reqID := fmt.Sprintf("vpnctl-%d", c.seqID.Add(1))
	stopWatch := context.AfterFunc(ctx, func() {
		_ = c.rw.Close()
	})
	defer stopWatch()

	env := &enginev1.EngineEnvelope{
		RequestId: reqID,
		Body:      &enginev1.EngineEnvelope_Request{Request: req},
	}
	if err := rpc.WriteEnvelope(c.rw, env); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		return nil, err
	}

	for {
		respEnv, err := rpc.ReadEnvelope(c.rw)
		if err != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			return nil, err
		}
		if respEnv.GetEvent() != nil {
			continue
		}
		if respEnv.GetRequestId() != reqID {
			return nil, fmt.Errorf("vpnctl: response request_id mismatch: got %q, want %q", respEnv.GetRequestId(), reqID)
		}
		resp := respEnv.GetResponse()
		if resp == nil {
			return nil, errors.New("vpnctl: empty response body")
		}
		if rpcErr := resp.GetError(); rpcErr != nil {
			return nil, &RPCError{RequestID: respEnv.GetRequestId(), Err: rpcErr}
		}
		return resp, nil
	}
}

// Connect invokes ConnectRequest.
func (c *Client) Connect(ctx context.Context, mode enginev1.ConnectionMode, entryID, targetTag string) (*enginev1.ConnectResponse, error) {
	resp, err := c.Call(ctx, &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_Connect{
			Connect: &enginev1.ConnectRequest{
				Mode:      mode,
				EntryId:   entryID,
				TargetTag: targetTag,
			},
		},
	})
	if err != nil {
		return nil, err
	}
	return resp.GetConnect(), nil
}

// Disconnect invokes DisconnectRequest.
func (c *Client) Disconnect(ctx context.Context) (*enginev1.DisconnectResponse, error) {
	resp, err := c.Call(ctx, &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_Disconnect{
			Disconnect: &enginev1.DisconnectRequest{},
		},
	})
	if err != nil {
		return nil, err
	}
	return resp.GetDisconnect(), nil
}

// ResetError invokes ResetErrorRequest.
func (c *Client) ResetError(ctx context.Context) (*enginev1.ResetErrorResponse, error) {
	resp, err := c.Call(ctx, &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_ResetError{
			ResetError: &enginev1.ResetErrorRequest{},
		},
	})
	if err != nil {
		return nil, err
	}
	return resp.GetResetError(), nil
}

// Snapshot invokes GetSnapshotRequest.
func (c *Client) Snapshot(ctx context.Context, includeServers, includeTimeline bool) (*enginev1.GetSnapshotResponse, error) {
	resp, err := c.Call(ctx, &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_GetSnapshot{
			GetSnapshot: &enginev1.GetSnapshotRequest{
				IncludeServers:  includeServers,
				IncludeTimeline: includeTimeline,
			},
		},
	})
	if err != nil {
		return nil, err
	}
	return resp.GetGetSnapshot(), nil
}

// Servers invokes ListServersRequest.
func (c *Client) Servers(ctx context.Context, subID string, favoritesOnly bool, query string) (*enginev1.ListServersResponse, error) {
	resp, err := c.Call(ctx, &enginev1.EngineRequest{
		Method: &enginev1.EngineRequest_ListServers{
			ListServers: &enginev1.ListServersRequest{
				SubscriptionId: subID,
				FavoritesOnly:  favoritesOnly,
				Query:          query,
			},
		},
	})
	if err != nil {
		return nil, err
	}
	return resp.GetListServers(), nil
}

// RunCLI executes the vpnctl command-line interface and returns a process exit code.
func RunCLI(ctx context.Context, args []string, stdout, stderr io.Writer, dialFn DialFunc) int {
	if dialFn == nil {
		dialFn = enginesim.DialPipe
	}
	if ctx == nil {
		ctx = context.Background()
	}

	globalFS := flag.NewFlagSet("vpnctl", flag.ContinueOnError)
	globalFS.SetOutput(stderr)
	pipeName := globalFS.String("pipe", rpc.DefaultPipeName, "Windows Named Pipe path")
	timeout := globalFS.Duration("timeout", 5*time.Second, "RPC timeout")
	if err := globalFS.Parse(args); err != nil {
		return 2
	}
	rest := globalFS.Args()
	if len(rest) == 0 {
		fmt.Fprintln(stderr, "usage: vpnctl [--pipe <path>] [--timeout <dur>] <connect|disconnect|status|servers|reset-error> [flags]")
		return 2
	}

	subcmd := rest[0]
	subArgs := rest[1:]

	callCtx, cancel := context.WithTimeout(ctx, *timeout)
	defer cancel()

	dialAndCall := func(fn func(*Client) int) int {
		rw, err := dialFn(callCtx, *pipeName)
		if err != nil {
			fmt.Fprintf(stderr, "vpnctl: connect %s: %v\n", *pipeName, err)
			return 1
		}
		cli, err := NewClient(rw)
		if err != nil {
			_ = rw.Close()
			fmt.Fprintf(stderr, "vpnctl: %v\n", err)
			return 1
		}
		defer func() { _ = cli.Close() }()
		return fn(cli)
	}

	switch subcmd {
	case "connect":
		fs := flag.NewFlagSet("connect", flag.ContinueOnError)
		fs.SetOutput(stderr)
		modeStr := fs.String("mode", "", "Connection mode: vpn, zapret, hybrid")
		entryID := fs.String("entry", "", "Server entry ID")
		tag := fs.String("tag", "", "Target outbound tag")
		asJSON := fs.Bool("json", false, "Emit protojson output")
		if err := fs.Parse(subArgs); err != nil {
			return 2
		}
		mode, err := parseCLIMode(*modeStr)
		if err != nil {
			fmt.Fprintf(stderr, "vpnctl: %v\n", err)
			return 2
		}
		return dialAndCall(func(cli *Client) int {
			res, err := cli.Connect(callCtx, mode, *entryID, *tag)
			if err != nil {
				fmt.Fprintf(stderr, "vpnctl: %v\n", err)
				return 1
			}
			if *asJSON {
				return printProtoJSON(stdout, stderr, res.GetStatus())
			}
			st := res.GetStatus()
			fmt.Fprintf(stdout, "state=%s mode=%s entry=%s\n", st.GetState().String(), st.GetMode().String(), st.GetActiveEntryId())
			return 0
		})

	case "disconnect":
		fs := flag.NewFlagSet("disconnect", flag.ContinueOnError)
		fs.SetOutput(stderr)
		asJSON := fs.Bool("json", false, "Emit protojson output")
		if err := fs.Parse(subArgs); err != nil {
			return 2
		}
		return dialAndCall(func(cli *Client) int {
			res, err := cli.Disconnect(callCtx)
			if err != nil {
				fmt.Fprintf(stderr, "vpnctl: %v\n", err)
				return 1
			}
			if *asJSON {
				return printProtoJSON(stdout, stderr, res.GetStatus())
			}
			fmt.Fprintf(stdout, "state=%s\n", res.GetStatus().GetState().String())
			return 0
		})

	case "reset-error":
		fs := flag.NewFlagSet("reset-error", flag.ContinueOnError)
		fs.SetOutput(stderr)
		asJSON := fs.Bool("json", false, "Emit protojson output")
		if err := fs.Parse(subArgs); err != nil {
			return 2
		}
		return dialAndCall(func(cli *Client) int {
			res, err := cli.ResetError(callCtx)
			if err != nil {
				fmt.Fprintf(stderr, "vpnctl: %v\n", err)
				return 1
			}
			if *asJSON {
				return printProtoJSON(stdout, stderr, res.GetStatus())
			}
			fmt.Fprintf(stdout, "state=%s\n", res.GetStatus().GetState().String())
			return 0
		})

	case "status":
		fs := flag.NewFlagSet("status", flag.ContinueOnError)
		fs.SetOutput(stderr)
		asJSON := fs.Bool("json", false, "Emit protojson output")
		fullSnapshot := fs.Bool("snapshot", false, "Emit full GetSnapshotResponse instead of EngineStatus")
		if err := fs.Parse(subArgs); err != nil {
			return 2
		}
		return dialAndCall(func(cli *Client) int {
			snap, err := cli.Snapshot(callCtx, false, false)
			if err != nil {
				fmt.Fprintf(stderr, "vpnctl: %v\n", err)
				return 1
			}
			if *asJSON {
				if *fullSnapshot {
					return printProtoJSON(stdout, stderr, snap)
				}
				return printProtoJSON(stdout, stderr, snap.GetStatus())
			}
			st := snap.GetStatus()
			fmt.Fprintf(stdout, "state=%s mode=%s reason=%s entry=%s exit_ip=%s\n",
				st.GetState().String(),
				st.GetMode().String(),
				st.GetReasonCode().String(),
				st.GetActiveEntryId(),
				st.GetExitIp(),
			)
			return 0
		})

	case "servers":
		fs := flag.NewFlagSet("servers", flag.ContinueOnError)
		fs.SetOutput(stderr)
		subID := fs.String("subscription", "", "Filter by subscription ID")
		favOnly := fs.Bool("favorites", false, "Show favorites only")
		query := fs.String("query", "", "Filter query")
		asJSON := fs.Bool("json", false, "Emit protojson output")
		if err := fs.Parse(subArgs); err != nil {
			return 2
		}
		return dialAndCall(func(cli *Client) int {
			res, err := cli.Servers(callCtx, *subID, *favOnly, *query)
			if err != nil {
				fmt.Fprintf(stderr, "vpnctl: %v\n", err)
				return 1
			}
			if *asJSON {
				return printProtoJSON(stdout, stderr, res)
			}
			for _, srv := range res.GetServers() {
				marker := " "
				if srv.GetEntryId() == res.GetActiveEntryId() {
					marker = "*"
				}
				fmt.Fprintf(stdout, "%s %s\t%s\t%s\t%dms\n", marker, srv.GetEntryId(), srv.GetCountryCode(), srv.GetRemarks(), srv.GetLatencyMs())
			}
			return 0
		})

	default:
		fmt.Fprintf(stderr, "vpnctl: unknown subcommand %q\n", subcmd)
		return 2
	}
}

func parseCLIMode(raw string) (enginev1.ConnectionMode, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "":
		return enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED, nil
	case "vpn":
		return enginev1.ConnectionMode_CONNECTION_MODE_VPN, nil
	case "zapret":
		return enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET, nil
	case "hybrid":
		return enginev1.ConnectionMode_CONNECTION_MODE_HYBRID, nil
	default:
		return enginev1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED, fmt.Errorf("invalid mode %q (expected vpn, zapret, or hybrid)", raw)
	}
}

func printProtoJSON(stdout, stderr io.Writer, msg proto.Message) int {
	if msg == nil {
		fmt.Fprintln(stdout, "{}")
		return 0
	}
	b, err := (protojson.MarshalOptions{UseProtoNames: true}).Marshal(msg)
	if err != nil {
		fmt.Fprintf(stderr, "vpnctl: marshal protojson: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, string(b))
	return 0
}
