//go:build windows

package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/diag"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/discord"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/ipc"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/recovery"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/runner"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/service"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/zapret"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/netwatch"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
	"github.com/gungnir-vpn/gungnir-vpn/engine/update"
	"github.com/gungnir-vpn/gungnir-vpn/engine/watchdog"
)

const daemonVersion = "0.2.0"

// DaemonConfig holds runtime configuration for the Gungnir Windows privileged daemon.
type DaemonConfig struct {
	PipeName                    string
	DataDir                     string
	ExportDir                   string
	XrayBinPath                 string
	ZapretDir                   string
	ZapretExecutable            string
	ZapretHTTPClient            *http.Client
	ZapretReleaseResolver       zapret.ReleaseResolver
	ZapretStrategyProber        zapret.StrategyProber
	ZapretTargetsProber         zapret.TargetsProber
	ZapretArgsBuilder           zapret.ArgsBuilder
	ZapretAllowInsecureTestURLs bool
	ForceConsole                bool
	DiscordAppDataDirs          []string
	RecoveryRunner              recovery.CommandRunner
	InterfaceExists             recovery.InterfaceChecker
	DiagProbes                  diag.StepProbes
	UpdateChecker               rpc.UpdateChecker
	UpdateMetadataURL           string
	UpdateHTTPClient            *http.Client
	UpdateAllowInsecureTestURLs bool
}

// Daemon owns the wired engine subsystems, Windows Job Object, ProcRunner,
// ACL-protected Named Pipe server, recovery/diagnostics/Discord/Zapret modules,
// and Windows Service lifecycle handler.
type Daemon struct {
	cfg            DaemonConfig
	store          *store.Store
	job            *runner.JobObject
	procRunner     *runner.ProcRunner
	wd             *watchdog.Watchdog
	nw             *netwatch.Observer
	actor          *orchestrator.Actor
	rpcServer      *rpc.Server
	pipeServer     *ipc.PipeServer
	svcHandler     *service.DaemonService
	recoveryMgr    *recovery.Manager
	diagRunner     *diag.Runner
	discordCleaner *discord.Cleaner
	zapretMgr      *zapret.Manager
	updateChecker  rpc.UpdateChecker
	logRing        *diag.LogRing
	logWriter      *diag.MaskedLogWriter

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
	if cfg.ExportDir == "" {
		cfg.ExportDir = filepath.Join(cfg.DataDir, "diagnostics")
	}
	if cfg.ZapretDir == "" {
		cfg.ZapretDir = filepath.Join(cfg.DataDir, "zapret")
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
		DirectProber:   directProber,
		GeoStore:       subStore,
		ThresholdsPath: filepath.Join(cfg.DataDir, watchdog.DefaultThresholdsFileName),
	})

	nw := netwatch.NewObserver(netwatch.ObserverConfig{})
	vault, err := store.NewVault(st)
	if err != nil {
		_ = wd.Close()
		_ = job.Close()
		_ = st.Close()
		return nil, fmt.Errorf("daemon: init vault: %w", err)
	}

	targetsProber := cfg.ZapretTargetsProber
	if targetsProber == nil {
		targetsProber = zapret.NewPhysicalTargetsProber(zapret.TargetsProberConfig{})
	}
	bus := rpc.NewEventBus(0, time.Now)
	zapretMgr, err := zapret.NewManager(zapret.Config{
		DataDir:               cfg.DataDir,
		ZapretDir:             cfg.ZapretDir,
		ExecutablePath:        cfg.ZapretExecutable,
		Job:                   job,
		Bus:                   bus,
		DirectProber:          directProber,
		TargetsProber:         targetsProber,
		HTTPClient:            cfg.ZapretHTTPClient,
		ReleaseResolver:       cfg.ZapretReleaseResolver,
		StrategyProber:        cfg.ZapretStrategyProber,
		ArgsBuilder:           cfg.ZapretArgsBuilder,
		AllowInsecureTestURLs: cfg.ZapretAllowInsecureTestURLs,
	})
	if err != nil {
		_ = wd.Close()
		_ = job.Close()
		_ = st.Close()
		return nil, fmt.Errorf("daemon: init zapret manager: %w", err)
	}

	adapter := libxray.NewNativeAdapter()
	pingRunner := runner.NewPingRunner(runner.PingRunnerConfig{
		ExecutablePath: cfg.XrayBinPath,
		WorkDir:        workDir,
		Job:            job,
		Adapter:        adapter,
		IsCoreRunning:  procRunner.IsRunning,
	})
	adapter.SetPingHandler(pingRunner.PingBatch)

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(subStore),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(adapter),
		orchestrator.WithCoreRunner(procRunner),
		orchestrator.WithWatchdog(wd),
		orchestrator.WithNetwatch(nw),
		orchestrator.WithZapretHooks(zapretMgr),
		orchestrator.WithZapretDir(cfg.ZapretDir),
		orchestrator.WithDeviceMetadata("Windows", "10+", "Windows-PC"),
	)
	if err != nil {
		_ = zapretMgr.Close()
		_ = wd.Close()
		_ = job.Close()
		_ = st.Close()
		return nil, fmt.Errorf("daemon: init actor: %w", err)
	}

	updChecker := cfg.UpdateChecker
	if updChecker == nil {
		var uErr error
		updChecker, uErr = update.NewChecker(update.CheckerConfig{
			CurrentVersion:        daemonVersion,
			MetadataURL:           cfg.UpdateMetadataURL,
			HTTPClient:            cfg.UpdateHTTPClient,
			AllowInsecureTestURLs: cfg.UpdateAllowInsecureTestURLs,
		})
		if uErr != nil {
			_ = actor.Close()
			_ = zapretMgr.Close()
			_ = wd.Close()
			_ = job.Close()
			_ = st.Close()
			return nil, fmt.Errorf("daemon: init update checker: %w", uErr)
		}
	}

	rpcSrv := rpc.NewServer(
		actor,
		rpc.WithEngineVersion(daemonVersion),
		rpc.WithLibXray(adapter),
		rpc.WithEventBus(bus),
		rpc.WithUpdateChecker(updChecker),
		rpc.WithUpdateDownloadDir(filepath.Join(cfg.DataDir, "updates")),
	)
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
		_ = zapretMgr.Close()
		_ = wd.Close()
		_ = job.Close()
		_ = st.Close()
		return nil, fmt.Errorf("daemon: create pipe server: %w", err)
	}
	zapretMgr.SetOnManifestUpdate(pipeSrv.Validator().SetAllowedStrategies)
	pipeSrv.Validator().SetStrategySyncHook(zapretMgr.SyncCatalog)

	logRing := diag.NewLogRing(256)
	logPath := filepath.Join(cfg.DataDir, "logs", "gungnir-daemon.log")
	logWriter := diag.NewMaskedLogWriter(logPath, logRing, os.Stderr, 0)
	recoveryMgr := recovery.NewManager(recovery.Config{
		StateDir:        cfg.DataDir,
		AdapterName:     patcher.DefaultTunName,
		Runner:          cfg.RecoveryRunner,
		InterfaceExists: cfg.InterfaceExists,
	})
	discordCleaner := discord.NewCleaner(discord.Config{
		AppDataDirs: cfg.DiscordAppDataDirs,
	})
	diagRunner := diag.NewRunner(diag.RunnerConfig{
		Actor:        actor,
		Store:        st,
		SubStore:     subStore,
		Vault:        vault,
		DirectProber: directProber,
		Adapter:      adapter,
		Bus:          rpcSrv.Bus(),
		XrayBinPath:  cfg.XrayBinPath,
		WorkDir:      workDir,
		ExportDir:    cfg.ExportDir,
		LogFilePath:  logPath,
		LogBuffer:    logRing,
		Probes:       cfg.DiagProbes,
	})

	d := &Daemon{
		cfg:            cfg,
		store:          st,
		job:            job,
		procRunner:     procRunner,
		wd:             wd,
		nw:             nw,
		actor:          actor,
		rpcServer:      rpcSrv,
		pipeServer:     pipeSrv,
		recoveryMgr:    recoveryMgr,
		diagRunner:     diagRunner,
		discordCleaner: discordCleaner,
		zapretMgr:      zapretMgr,
		updateChecker:  updChecker,
		logRing:        logRing,
		logWriter:      logWriter,
	}

	d.registerOperationalHandlers()

	d.svcHandler = service.NewDaemonService(service.DaemonServiceConfig{
		ServiceName:      service.DefaultServiceName,
		RecoveryStateDir: cfg.DataDir,
		RecoveryHook:     recoveryMgr.StartupCleanup,
		OnStart:          d.startSubsystems,
		OnShutdown:       d.shutdownSubsystems,
		OnPowerEvent:     d.handlePowerEvent,
		ShutdownTimeout:  15 * time.Second,
	})
	return d, nil
}

func (d *Daemon) registerOperationalHandlers() {
	invalidateAfter := func(fn rpc.HandlerFunc) rpc.HandlerFunc {
		return func(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
			resp := fn(ctx, req)
			if resp != nil && resp.GetError() == nil && d.actor != nil {
				d.actor.InvalidatePrewarm()
			}
			return resp
		}
	}

	d.pipeServer.RegisterHandler(rpc.MethodStartDiagnostics, d.diagRunner.HandleStartDiagnostics)
	d.pipeServer.RegisterHandler(rpc.MethodCancelStepOperation, d.handleCancelStepOperation)
	d.pipeServer.RegisterHandler(rpc.MethodExportDiagnostics, d.diagRunner.HandleExportDiagnostics)
	d.pipeServer.RegisterHandler(rpc.MethodClearDiscordCache, d.discordCleaner.HandleClearDiscordCache)
	d.pipeServer.RegisterHandler(rpc.MethodGetZapretStatus, d.zapretMgr.HandleGetZapretStatus)
	d.pipeServer.RegisterHandler(rpc.MethodSetZapretConfig, d.zapretMgr.HandleSetZapretConfig)
	d.pipeServer.RegisterHandler(rpc.MethodInstallOrUpdateZap, invalidateAfter(d.zapretMgr.HandleInstallOrUpdateZapret))
	d.pipeServer.RegisterHandler(rpc.MethodRollbackZapret, invalidateAfter(d.zapretMgr.HandleRollbackZapret))
	d.pipeServer.RegisterHandler(rpc.MethodReadZapretUserList, d.zapretMgr.HandleReadZapretUserList)
	d.pipeServer.RegisterHandler(rpc.MethodWriteZapretUserList, invalidateAfter(d.zapretMgr.HandleWriteZapretUserList))
	d.pipeServer.RegisterHandler(rpc.MethodStartZapretAutoProbe, d.zapretMgr.HandleStartZapretAutoProbe)
	d.pipeServer.RegisterHandler(rpc.MethodResetNetwork, func(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
		return d.recoveryMgr.HandleResetNetwork(ctx, req, func(stopCtx context.Context) error {
			status, err := d.actor.Status(stopCtx)
			if err == nil && status.GetState() != enginev1.ConnectionState_CONNECTION_STATE_IDLE {
				_, err = d.actor.Disconnect(stopCtx)
				return err
			}
			return nil
		})
	})
}

func (d *Daemon) handleCancelStepOperation(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	opID := ""
	if cReq := req.GetCancelStepOperation(); cReq != nil {
		opID = cReq.GetOperationId()
	}
	diagRes, diagErr := d.diagRunner.CancelStepOperation(ctx, opID)
	zapRes, zapErr := d.zapretMgr.CancelAutoProbe(ctx, opID)
	if diagErr != nil && zapErr != nil {
		return rpc.ErrorResponse(enginev1.ErrorCode_ERROR_CODE_INTERNAL, diagErr.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	cancelled := (diagRes != nil && diagRes.GetCancelled()) || (zapRes != nil && zapRes.GetCancelled())
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_CancelStepOperation{
			CancelStepOperation: &enginev1.CancelStepOperationResponse{
				Cancelled: cancelled,
			},
		},
	}
}

// PipeServer exposes the ACL-protected Named Pipe server for extensible RPC handler registration.
func (d *Daemon) PipeServer() *ipc.PipeServer {
	return d.pipeServer
}

// Ready returns a channel that is closed once the daemon's Named Pipe server is accepting connections.
func (d *Daemon) Ready() <-chan struct{} {
	return d.pipeServer.Ready()
}

// ServiceHandler exposes the Windows Service handler so downstream tasks can attach startup hooks.
func (d *Daemon) ServiceHandler() *service.DaemonService {
	return d.svcHandler
}

// Actor exposes the wired orchestrator actor.
func (d *Daemon) Actor() *orchestrator.Actor {
	return d.actor
}

// RecoveryManager exposes the crash recovery and ResetNetwork manager.
func (d *Daemon) RecoveryManager() *recovery.Manager {
	return d.recoveryMgr
}

// DiagRunner exposes the 6-step diagnostics and ExportDiagnostics runner.
func (d *Daemon) DiagRunner() *diag.Runner {
	return d.diagRunner
}

// DiscordCleaner exposes the 4-branch Discord cache cleaner.
func (d *Daemon) DiscordCleaner() *discord.Cleaner {
	return d.discordCleaner
}

// ZapretManager exposes the Windows Flowseal Zapret backend manager.
func (d *Daemon) ZapretManager() *zapret.Manager {
	return d.zapretMgr
}

// UpdateChecker exposes the GitHub Releases update checker wired into CheckUpdate RPC.
func (d *Daemon) UpdateChecker() rpc.UpdateChecker {
	return d.updateChecker
}

// LogRing exposes the daemon bounded log ring buffer.
func (d *Daemon) LogRing() *diag.LogRing {
	return d.logRing
}

// LogFilePath returns the path to the persistent masked daemon log file.
func (d *Daemon) LogFilePath() string {
	if d.logWriter == nil {
		return ""
	}
	return d.logWriter.Path()
}

func (d *Daemon) startSubsystems(ctx context.Context) error {
	log.Printf("daemon: starting subsystems (pipe=%s dataDir=%s exportDir=%s)", d.cfg.PipeName, d.cfg.DataDir, d.cfg.ExportDir)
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
	log.Printf("daemon: shutting down subsystems")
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

	d.diagRunner.Close()
	d.rpcServer.Close()
	_ = d.actor.Close()
	_ = d.procRunner.Stop(ctx)
	_ = d.zapretMgr.Close()
	_ = d.wd.Close()
	_ = d.nw.Stop()
	_ = d.job.Close()
	_ = d.recoveryMgr.MarkCleanShutdown()
	err := d.store.Close()
	if d.logWriter != nil {
		_ = d.logWriter.Close()
	}
	return err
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
		selfTest     = flag.Bool("self-test", false, "Verify xray.exe, wintun.dll placement, and loopback port availability and exit")
		showVersion  = flag.Bool("version", false, "Print daemon version and exit")
	)
	flag.Parse()

	if *showVersion {
		fmt.Printf("gungnir-daemon %s\n", daemonVersion)
		return
	}

	if *selfTest {
		xrayPath := *xrayBin
		if xrayPath == "" {
			xrayPath = defaultXrayPath()
		}
		report := diag.RunSelfTest(context.Background(), diag.SelfTestConfig{
			XrayBinPath: xrayPath,
		})
		enc, _ := json.MarshalIndent(report, "", "  ")
		fmt.Println(string(enc))
		if !report.OK {
			os.Exit(1)
		}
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
	log.SetOutput(d.logWriter)
	log.Printf("daemon: initialized version=%s logFile=%s", daemonVersion, d.LogFilePath())

	if err := d.svcHandler.Run(ctx, *forceConsole); err != nil {
		log.Fatalf("daemon exited with error: %v", err)
	}
}
