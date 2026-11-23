package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	enginesim "github.com/Ra-Yest/gungnir-vpn/engine-sim"
	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

func main() {
	os.Exit(Run(context.Background(), os.Args[1:], os.Stdout, os.Stderr))
}

// Run executes the vpnctl MVP CLI against an engine or engine-sim IPC endpoint.
func Run(ctx context.Context, args []string, stdout, stderr io.Writer) int {
	defaultAddr := os.Getenv("GUNGNIR_IPC_ADDR")
	if strings.TrimSpace(defaultAddr) == "" {
		defaultAddr = enginesim.DefaultIPCAddr()
	}

	addr, timeout, subArgs, showHelp, err := extractGlobalFlags(args, defaultAddr, 5*time.Second)
	if err != nil {
		fmt.Fprintf(stderr, "vpnctl: %v\n", err)
		return 2
	}
	if showHelp || len(subArgs) == 0 {
		printUsage(stdout)
		if showHelp {
			return 0
		}
		return 2
	}

	subcmd := subArgs[0]
	rest := subArgs[1:]

	switch subcmd {
	case "connect":
		return runConnect(ctx, addr, timeout, rest, stdout, stderr)
	case "disconnect":
		return runDisconnect(ctx, addr, timeout, rest, stdout, stderr)
	case "status":
		return runStatus(ctx, addr, timeout, rest, stdout, stderr)
	case "servers":
		return runServers(ctx, addr, timeout, rest, stdout, stderr)
	case "help", "-h", "--help":
		printUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "vpnctl: unknown command %q\n", subcmd)
		printUsage(stderr)
		return 2
	}
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage: vpnctl [--addr <endpoint>] [--timeout <duration>] <command> [options]")
	fmt.Fprintln(w, "Commands:")
	fmt.Fprintln(w, "  connect     [--mode vpn|zapret|hybrid] [--subscription <id>] [--entry <id>] [--json]")
	fmt.Fprintln(w, "  disconnect  [--json]")
	fmt.Fprintln(w, "  status      [--json]")
	fmt.Fprintln(w, "  servers     [--json]")
}

func extractGlobalFlags(args []string, defaultAddr string, defaultTimeout time.Duration) (string, time.Duration, []string, bool, error) {
	addr := defaultAddr
	timeout := defaultTimeout
	rest := make([]string, 0, len(args))

	for i := 0; i < len(args); i++ {
		arg := args[i]
		switch {
		case arg == "-h" || arg == "--help":
			if len(rest) == 0 {
				return addr, timeout, nil, true, nil
			}
			rest = append(rest, arg)
		case arg == "-addr" || arg == "--addr":
			if i+1 >= len(args) {
				return "", 0, nil, false, errors.New("flag --addr requires a value")
			}
			addr = args[i+1]
			i++
		case strings.HasPrefix(arg, "-addr="):
			addr = strings.TrimPrefix(arg, "-addr=")
		case strings.HasPrefix(arg, "--addr="):
			addr = strings.TrimPrefix(arg, "--addr=")
		case arg == "-timeout" || arg == "--timeout":
			if i+1 >= len(args) {
				return "", 0, nil, false, errors.New("flag --timeout requires a value")
			}
			d, err := time.ParseDuration(args[i+1])
			if err != nil {
				return "", 0, nil, false, fmt.Errorf("invalid --timeout %q: %w", args[i+1], err)
			}
			timeout = d
			i++
		case strings.HasPrefix(arg, "-timeout="):
			d, err := time.ParseDuration(strings.TrimPrefix(arg, "-timeout="))
			if err != nil {
				return "", 0, nil, false, err
			}
			timeout = d
		case strings.HasPrefix(arg, "--timeout="):
			d, err := time.ParseDuration(strings.TrimPrefix(arg, "--timeout="))
			if err != nil {
				return "", 0, nil, false, err
			}
			timeout = d
		default:
			rest = append(rest, arg)
		}
	}
	return addr, timeout, rest, false, nil
}

func dialAndHandshake(ctx context.Context, addr string, timeout time.Duration) (*enginesim.Client, context.CancelFunc, error) {
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	client, err := enginesim.Dial(callCtx, addr)
	if err != nil {
		cancel()
		return nil, nil, err
	}
	if _, err := client.Hello(callCtx, rpc.HelloRequest{
		ClientVersion: "vpnctl/0.1.0",
		Platform:      "cli",
		Protocol:      rpc.ProtocolVersion,
	}); err != nil {
		_ = client.Close()
		cancel()
		return nil, nil, err
	}
	return client, cancel, nil
}

func runConnect(ctx context.Context, addr string, timeout time.Duration, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("connect", flag.ContinueOnError)
	fs.SetOutput(stderr)
	mode := fs.String("mode", "", "Operation mode: vpn, zapret, or hybrid")
	subID := fs.String("subscription", "", "Subscription ID")
	entryID := fs.String("entry", "", "Server entry ID")
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	req := rpc.ConnectRequest{
		SubscriptionID: *subID,
		EntryID:        *entryID,
	}
	if *mode != "" {
		m := rpc.OperationMode(*mode)
		if !m.IsValid() {
			fmt.Fprintf(stderr, "vpnctl connect: invalid mode %q\n", *mode)
			return 2
		}
		req.Mode = m
	}

	client, cancel, err := dialAndHandshake(ctx, addr, timeout)
	if err != nil {
		fmt.Fprintf(stderr, "vpnctl connect: %v\n", err)
		return 1
	}
	defer cancel()
	defer client.Close()

	callCtx, callCancel := context.WithTimeout(ctx, timeout)
	defer callCancel()
	resp, err := client.Connect(callCtx, req)
	if err != nil {
		fmt.Fprintf(stderr, "vpnctl connect: %v\n", err)
		return 1
	}

	if *asJSON {
		return writeJSONLine(stdout, stderr, resp)
	}
	fmt.Fprintf(stdout, "state=%s mode=%s\n", resp.State, resp.Mode)
	return 0
}

func runDisconnect(ctx context.Context, addr string, timeout time.Duration, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("disconnect", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	client, cancel, err := dialAndHandshake(ctx, addr, timeout)
	if err != nil {
		fmt.Fprintf(stderr, "vpnctl disconnect: %v\n", err)
		return 1
	}
	defer cancel()
	defer client.Close()

	callCtx, callCancel := context.WithTimeout(ctx, timeout)
	defer callCancel()
	resp, err := client.Disconnect(callCtx)
	if err != nil {
		fmt.Fprintf(stderr, "vpnctl disconnect: %v\n", err)
		return 1
	}

	if *asJSON {
		return writeJSONLine(stdout, stderr, resp)
	}
	fmt.Fprintf(stdout, "state=%s\n", resp.State)
	return 0
}

func runStatus(ctx context.Context, addr string, timeout time.Duration, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("status", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "Output StateSnapshot JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	client, cancel, err := dialAndHandshake(ctx, addr, timeout)
	if err != nil {
		fmt.Fprintf(stderr, "vpnctl status: %v\n", err)
		return 1
	}
	defer cancel()
	defer client.Close()

	callCtx, callCancel := context.WithTimeout(ctx, timeout)
	defer callCancel()
	snap, err := client.StateSnapshot(callCtx)
	if err != nil {
		fmt.Fprintf(stderr, "vpnctl status: %v\n", err)
		return 1
	}

	if *asJSON {
		return writeJSONLine(stdout, stderr, snap)
	}
	reason := "-"
	if snap.ReasonCode != nil {
		reason = *snap.ReasonCode
	}
	entry := "-"
	if snap.ActiveEntryID != nil {
		entry = *snap.ActiveEntryID
	}
	fmt.Fprintf(stdout, "seq=%d state=%s mode=%s entry=%s reason=%s\n", snap.Seq, snap.State, snap.Mode, entry, reason)
	return 0
}

func runServers(ctx context.Context, addr string, timeout time.Duration, args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("servers", flag.ContinueOnError)
	fs.SetOutput(stderr)
	asJSON := fs.Bool("json", false, "Output JSON")
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	client, cancel, err := dialAndHandshake(ctx, addr, timeout)
	if err != nil {
		fmt.Fprintf(stderr, "vpnctl servers: %v\n", err)
		return 1
	}
	defer cancel()
	defer client.Close()

	callCtx, callCancel := context.WithTimeout(ctx, timeout)
	defer callCancel()
	list, err := client.SubscriptionList(callCtx)
	if err != nil {
		fmt.Fprintf(stderr, "vpnctl servers: %v\n", err)
		return 1
	}

	if *asJSON {
		return writeJSONLine(stdout, stderr, list)
	}
	for _, sub := range list.Subscriptions {
		activeMark := ""
		if list.ActiveSubscriptionID != nil && *list.ActiveSubscriptionID == sub.ID {
			activeMark = " *"
		}
		fmt.Fprintf(stdout, "[%s] %s%s\n", sub.ID, sub.Title, activeMark)
		for _, entry := range sub.Entries {
			lat := "-"
			if entry.LatencyMs != nil {
				lat = fmt.Sprintf("%dms", *entry.LatencyMs)
			}
			fmt.Fprintf(stdout, "  - %s (%s) %s [%s]\n", entry.ID, entry.Kind, entry.Remarks, lat)
		}
	}
	return 0
}

func writeJSONLine(stdout, stderr io.Writer, v any) int {
	b, err := json.Marshal(v)
	if err != nil {
		fmt.Fprintf(stderr, "vpnctl: encode json: %v\n", err)
		return 1
	}
	fmt.Fprintln(stdout, string(b))
	return 0
}
