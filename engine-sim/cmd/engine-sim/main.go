package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
	enginesim "github.com/gungnir-vpn/gungnir-vpn/engine-sim"
)

func runMain(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("engine-sim", flag.ContinueOnError)
	fs.SetOutput(stderr)

	pipeName := fs.String("pipe", rpc.DefaultPipeName, "Windows Named Pipe path")
	scenarioName := fs.String("scenario", "happy-path", "Scenario name or YAML file path")
	stepScale := fs.Float64("step-scale", 1.0, "Multiplier for YAML step delays (0 for instant)")
	autoReplay := fs.Bool("auto-replay", false, "Automatically trigger Connect on startup")

	if err := fs.Parse(args); err != nil {
		return 2
	}

	sc, err := enginesim.LoadScenario(*scenarioName)
	if err != nil {
		fmt.Fprintf(stderr, "engine-sim: %v\n", err)
		return 1
	}

	sim, err := enginesim.NewSimulator(sc, enginesim.WithStepScale(*stepScale))
	if err != nil {
		fmt.Fprintf(stderr, "engine-sim: %v\n", err)
		return 1
	}
	defer sim.Close()

	if *autoReplay {
		_ = sim.HandleEnvelope(context.Background(), &enginev1.EngineEnvelope{
			RequestId: "sim-auto-connect",
			Body: &enginev1.EngineEnvelope_Request{
				Request: &enginev1.EngineRequest{
					Method: &enginev1.EngineRequest_Connect{
						Connect: &enginev1.ConnectRequest{},
					},
				},
			},
		})
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	if err := sim.ListenAndServe(ctx, *pipeName, func(addr string) {
		fmt.Fprintf(stdout, "READY %s\n", addr)
	}); err != nil {
		fmt.Fprintf(stderr, "engine-sim: serve error: %v\n", err)
		return 1
	}
	return 0
}

func main() {
	os.Exit(runMain(os.Args[1:], os.Stdout, os.Stderr))
}
