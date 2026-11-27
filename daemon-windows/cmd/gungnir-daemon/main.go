//go:build windows

package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/ipc"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/runner"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/service"
	"github.com/gungnir-vpn/gungnir-vpn/engine/netwatch"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
	"github.com/gungnir-vpn/gungnir-vpn/engine/watchdog"
)

const daemonVersion = "1.0.0"

// DaemonConfig holds runtime configuration for the Gungnir Windows privileged daemon.
type DaemonConfig struct {
	PipeName     string
	DataDir      string
	XrayBinPath  string
	ForceConsole bool
}

// Daemon owns the wired engine subsystems, Windows Job Object, ProcRunner,
// ACL-protected Named Pipe server, and Windows Service lifecycle handler.
type Daemon struct {
	cfg        DaemonConfig
	store      *store.Store
	job        *runner.JobObject
	procRunner *runner.ProcRunner
	wd         *watchdog.Watchdog
	nw         *netwatch.Observer
	actor      *orchestrator.Actor
	rpcServer  *rpc.Server
	pipeServer *ipc.PipeServer
	svcHandler *service.DaemonService

	mu         sync.Mutex
	pipeCancel context.CancelFunc
	pipeDone   chan error
}

// NewDaemon wires all Windows daemon subsystems cleanly without starting background loops yet.
func NewDaemon(ctx context.Context, cfg DaemonConfig) (*Daemon, error) {
	if cfg.PipeName == "" {
		cfg.PipeName = ipc.DefaultPipeName
	}
	if cfg.DataDir == "" {
		cfg.DataDir = defaultDataDir()
	}
	if cfg.XrayBinPath == "" {
		cfg.XrayBinPath = defaultXrayPath()
	}

	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, fmt.Errorf("daemon: create data dir: %w", err)
	}

	dbPath := filepath.Join(cfg.DataDir, "gungnir.db")
	st, err := store.Open(ctx, dbPath)
	if err != nil {
		return nil, fmt.Errorf("daemon: open store: %w", err)
	}

	job, err := runner.NewJobObject()
	if err != nil {
		_ = st.Close()
		return nil, fmt.Errorf("daemon: create job object: %w", err)
	}

	workDir := filepath.Join(cfg.DataDir, "runtime")
	procRunner := runner.NewProcRunner(runner.ProcRunnerConfig{
		ExecutablePath: cfg.XrayBinPath,
		WorkDir:        workDir,
		Job:            job,
	})

	directProber := runner.NewPhysicalDirectProber(runner.DirectProberConfig{})
	subStore, err := store.NewSubscriptionStore(st)
	if err != nil {
		_ = job.Close()
		_ = st.Close()
		return nil, fmt.Errorf("daemon: init subscription store: %w", err)
	}
	wd := watchdog.New(watchdog.Config{
		DirectProber: directProber,
		GeoStore:     subStore,
	})

	nw := netwatch.NewObserver(netwatch.ObserverConfig{})
	vault, err := store.NewVault(st)
	if err != nil {
		_ = wd.Close()
		_ = job.Close()
		_ = st.Close()
		return nil, fmt.Errorf("daemon: init vault: %w", err)
	}

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(subStore),
		orchestrator.WithVault(vault),
		orchestrator.WithCoreRunner(procRunner),
		orchestrator.WithWatchdog(wd),
		orchestrator.WithNetwatch(nw),
		orchestrator.WithDeviceMetadata("Windows", "10+", "Windows-PC"),
	)
	if err != nil {
		_ = wd.Close()
		_ = job.Close()
		_ = st.Close()
		return nil, fmt.Errorf("daemon: init actor: %w", err)
	}

	rpcSrv := rpc.NewServer(actor)
	pipeSrv, err := ipc.NewPipeServer(ipc.PipeServerConfig{
		PipeName:  cfg.PipeName,
		SDDL:      ipc.DefaultPipeSDDL,
		RPCServer: rpcSrv,
		PeerPolicy: ipc.PeerPolicy{
			RequireInteractiveSession: true,
			AllowSameOwnerSessionZero: true,
		},
	})
	if err != nil {
		_ = actor.Close()
		rpcSrv.Close()
		_ = wd.Close()
		_ = job.Close()
		_ = st.Close()
		return nil, fmt.Errorf("daemon: create pipe server: %w", err)
	}

	d := &Daemon{
		cfg:        cfg,
		store:      st,
		job:        job,
		procRunner: procRunner,
		wd:         wd,
		nw:         nw,
		actor:      actor,
		rpcServer:  rpcSrv,
		pipeServer: pipeSrv,
	}

	d.svcHandler = service.NewDaemonService(service.DaemonServiceConfig{
		ServiceName:     service.DefaultServiceName,
		OnStart:         d.startSubsystems,
		OnShutdown:      d.shutdownSubsystems,
		OnPowerEvent:    d.handlePowerEvent,
		ShutdownTimeout: 15 * time.Second,
	})
	return d, nil
}

// PipeServer exposes the ACL-protected Named Pipe server for extensible RPC handler registration.
func (d *Daemon) PipeServer() *ipc.PipeServer {
	return d.pipeServer
}

// ServiceHandler exposes the Windows Service handler so downstream tasks can attach startup hooks.
func (d *Daemon) ServiceHandler() *service.DaemonService {
	return d.svcHandler
}

func (d *Daemon) startSubsystems(ctx context.Context) error {
	if err := d.nw.Start(ctx); err != nil && !errors.Is(err, netwatch.ErrObserverAlreadyRunning) {
		log.Printf("daemon: netwatch start warning: %v", err)
	}
	pipeCtx, pipeCancel := context.WithCancel(context.Background())
	pipeDone := make(chan error, 1)

	d.mu.Lock()
	d.pipeCancel = pipeCancel
	d.pipeDone = pipeDone
	d.mu.Unlock()

	go func() {
		pipeDone <- d.pipeServer.Serve(pipeCtx)
	}()
	return nil
}

func (d *Daemon) shutdownSubsystems(ctx context.Context) error {
	d.mu.Lock()
	cancel := d.pipeCancel
	done := d.pipeDone
	d.pipeCancel = nil
	d.pipeDone = nil
	d.mu.Unlock()

	if cancel != nil {
		cancel()
	}
	_ = d.pipeServer.Close()
	if done != nil {
		select {
		case <-done:
		case <-ctx.Done():
		}
	}

	d.rpcServer.Close()
	_ = d.actor.Close()
	_ = d.procRunner.Stop(ctx)
	_ = d.wd.Close()
	_ = d.nw.Stop()
	_ = d.job.Close()
	return d.store.Close()
}

func (d *Daemon) handlePowerEvent(suspend bool) {
	if d.nw == nil {
		return
	}
	if suspend {
		d.nw.NotifyPowerBroadcast(netwatch.PowerSuspend)
	} else {
		d.nw.NotifyPowerBroadcast(netwatch.PowerResume)
	}
}

func defaultDataDir() string {
	if pd := os.Getenv("ProgramData"); pd != "" {
		return filepath.Join(pd, "Gungnir VPN")
	}
	return filepath.Join(os.TempDir(), "gungnir-vpn")
}

func defaultXrayPath() string {
	if exe, err := os.Executable(); err == nil {
		candidate := filepath.Join(filepath.Dir(exe), "bin", "xray.exe")
		if _, statErr := os.Stat(candidate); statErr == nil {
			return candidate
		}
		return candidate
	}
	if pf := os.Getenv("ProgramFiles"); pf != "" {
		return filepath.Join(pf, "Gungnir VPN", "bin", "xray.exe")
	}
	return filepath.Join("bin", "xray.exe")
}

func main() {
	var (
		pipeName     = flag.String("pipe", ipc.DefaultPipeName, "Windows Named Pipe path")
		dataDir      = flag.String("data-dir", "", "Daemon state and SQLite data directory")
		xrayBin      = flag.String("xray-bin", "", "Path to bin/xray.exe")
		forceConsole = flag.Bool("console", false, "Run in foreground console mode instead of SCM")
		showVersion  = flag.Bool("version", false, "Print daemon version and exit")
	)
	flag.Parse()

	if *showVersion {
		fmt.Printf("gungnir-daemon %s\n", daemonVersion)
		return
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	d, err := NewDaemon(ctx, DaemonConfig{
		PipeName:     *pipeName,
		DataDir:      *dataDir,
		XrayBinPath:  *xrayBin,
		ForceConsole: *forceConsole,
	})
	if err != nil {
		log.Fatalf("daemon init failed: %v", err)
	}

	if err := d.svcHandler.Run(ctx, *forceConsole); err != nil {
		log.Fatalf("daemon exited with error: %v", err)
	}
}
