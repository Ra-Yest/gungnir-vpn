package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"

	enginesim "github.com/Ra-Yest/gungnir-vpn/engine-sim"
)

type stdioReadWriteCloser struct {
	r io.Reader
	w io.Writer
}

func (s stdioReadWriteCloser) Read(p []byte) (int, error)  { return s.r.Read(p) }
func (s stdioReadWriteCloser) Write(p []byte) (int, error) { return s.w.Write(p) }
func (s stdioReadWriteCloser) Close() error                { return nil }

func main() {
	os.Exit(run(os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

func run(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("engine-sim", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var (
		scenarioFlag  = fs.String("scenario", "happy-path", "Scenario name or path to YAML file")
		scenariosDir  = fs.String("scenarios-dir", "", "Directory containing scenario YAML files")
		listenAddr    = fs.String("listen", enginesim.DefaultIPCAddr(), "Listen endpoint (tcp://host:port, pipe://\\\\.\\pipe\\name, or stdio)")
		autoplay      = fs.Bool("autoplay", false, "Start replaying scenario steps immediately on startup")
		timeScale     = fs.Float64("time-scale", 1.0, "Scenario playback delay multiplier (0 for instant)")
		requireToken  = fs.Bool("require-token", false, "Require sessionToken from hello on subsequent RPC calls")
		listScenarios = fs.Bool("list", false, "List available scenarios and exit")
	)
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}

	if *listScenarios {
		dir, err := resolveScenariosDir(*scenariosDir)
		if err != nil {
			fmt.Fprintf(stderr, "engine-sim: %v\n", err)
			return 1
		}
		all, err := enginesim.LoadAllScenarios(dir)
		if err != nil {
			fmt.Fprintf(stderr, "engine-sim: %v\n", err)
			return 1
		}
		for _, name := range enginesim.SortedScenarioNames(all) {
			fmt.Fprintln(stdout, name)
		}
		return 0
	}

	sc, err := loadRequestedScenario(*scenarioFlag, *scenariosDir)
	if err != nil {
		fmt.Fprintf(stderr, "engine-sim: %v\n", err)
		return 1
	}

	scheme, _, err := enginesim.ParseListenAddr(*listenAddr)
	if err != nil {
		fmt.Fprintf(stderr, "engine-sim: %v\n", err)
		return 1
	}

	sim, err := enginesim.NewSimulator(
		sc,
		enginesim.WithTimeScale(*timeScale),
		enginesim.WithRequireSessionToken(*requireToken),
	)
	if err != nil {
		fmt.Fprintf(stderr, "engine-sim: %v\n", err)
		return 1
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	defer sim.StopPlayback()
	if *autoplay {
		sim.StartPlayback()
	}

	fmt.Fprintf(stderr, "engine-sim: scenario=%s listen=%s\n", sc.Name, *listenAddr)

	var rw io.ReadWriteCloser
	if scheme == "stdio" {
		rw = stdioReadWriteCloser{r: stdin, w: stdout}
	}
	if err := enginesim.ListenAndServe(ctx, sim, *listenAddr, rw); err != nil {
		fmt.Fprintf(stderr, "engine-sim: %v\n", err)
		return 1
	}
	return 0
}

func resolveScenariosDir(explicit string) (string, error) {
	if strings.TrimSpace(explicit) != "" {
		return explicit, nil
	}
	candidates := []string{
		"scenarios",
		filepath.Join("engine-sim", "scenarios"),
	}
	if exe, err := os.Executable(); err == nil {
		exeDir := filepath.Dir(exe)
		candidates = append(candidates,
			filepath.Join(exeDir, "scenarios"),
			filepath.Join(exeDir, "..", "..", "scenarios"),
		)
	}
	for _, cand := range candidates {
		if info, err := os.Stat(cand); err == nil && info.IsDir() {
			return cand, nil
		}
	}
	return "", errors.New("could not locate scenarios directory; pass -scenarios-dir")
}

func loadRequestedScenario(target, explicitDir string) (*enginesim.Scenario, error) {
	trimmed := strings.TrimSpace(target)
	if trimmed == "" {
		return nil, errors.New("scenario must not be empty")
	}
	lower := strings.ToLower(trimmed)
	if strings.HasSuffix(lower, ".yaml") || strings.HasSuffix(lower, ".yml") || strings.ContainsAny(trimmed, `/\`) {
		return enginesim.LoadScenarioFile(trimmed)
	}
	dir, err := resolveScenariosDir(explicitDir)
	if err != nil {
		return nil, err
	}
	all, err := enginesim.LoadAllScenarios(dir)
	if err != nil {
		return nil, err
	}
	sc, ok := all[trimmed]
	if !ok {
		return nil, fmt.Errorf("unknown scenario %q (available: %s)", trimmed, strings.Join(enginesim.SortedScenarioNames(all), ", "))
	}
	return sc, nil
}
