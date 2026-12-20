//go:build windows

package zapret

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/runner"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
	"github.com/gungnir-vpn/gungnir-vpn/engine/watchdog"
)

const (
	stateFileName            = "zapret_state.json"
	backupDirSuffix          = ".prev"
	defaultWinwsStopTimeout  = 4 * time.Second
	defaultWinwsStartupGrace = 200 * time.Millisecond
	defaultProbeWinwsWarmup  = 800 * time.Millisecond
	defaultProbeWinwsSettle  = 150 * time.Millisecond
	maxWinwsOutputBytes      = 16 * 1024
)

// StrategyProbeResult captures the outcome of probing a single Zapret strategy.
type StrategyProbeResult struct {
	Passed    bool
	Score     int
	Detail    string
	LatencyMs int64
}

// StrategyProber evaluates whether a candidate strategy ID unblocks target traffic.
type StrategyProber func(ctx context.Context, strategyID string, args []string) (StrategyProbeResult, error)

// ArgsBuilder optionally overrides winws.exe command-line construction (used in tests).
type ArgsBuilder func(zapretDir, strategyID string, gameFilter enginev1.ZapretGameFilterMode, ipsetMode enginev1.ZapretIpsetMode) ([]string, error)

// Config configures the Windows Zapret Manager.
type Config struct {
	DataDir               string
	ZapretDir             string
	ExecutablePath        string // optional override for bin/winws.exe (used in tests)
	Job                   *runner.JobObject
	Bus                   *rpc.EventBus
	DirectProber          watchdog.DirectProber
	TargetsProber         TargetsProber
	HTTPClient            *http.Client
	ReleaseResolver       ReleaseResolver
	StrategyProber        StrategyProber
	ArgsBuilder           ArgsBuilder
	AllowInsecureTestURLs bool
	StopOnFirstPass       bool
	StartupGracePeriod    time.Duration
	ProbeSettleDelay      time.Duration
	ReserveTTL            time.Duration
	HealthConfirmations   int
	ConfirmRetryDelay     time.Duration
	QuarantineBackoff     []time.Duration
	OnManifestUpdate      func(allowedIDs []string)
	OnWatchdogUpdate      func()
	Now                   func() time.Time
}

type persistedState struct {
	Installed         bool                     `json:"installed"`
	Version           string                   `json:"version"`
	PreviousVersion   string                   `json:"previous_version"`
	RollbackAvailable bool                     `json:"rollback_available"`
	ActiveStrategyID  string                   `json:"active_strategy_id"`
	GameFilterMode    int32                    `json:"game_filter_mode"`
	IpsetMode         int32                    `json:"ipset_mode"`
	LastError         string                   `json:"last_error"`
	InstalledSHA256   string                   `json:"installed_sha256"`
	ManualMode        bool                     `json:"manual_mode,omitempty"`
	Reserves          []persistedReserve       `json:"reserves,omitempty"`
	ReserveTTLMs      int64                    `json:"reserve_ttl_ms,omitempty"`
	ReserveUpdatedMs  int64                    `json:"reserve_updated_ms,omitempty"`
	ReserveReason     int32                    `json:"reserve_reason,omitempty"`
	LastAutoProbeMs   int64                    `json:"last_auto_probe_ms,omitempty"`
	LastHealthCheckMs int64                    `json:"last_health_check_ms,omitempty"`
	LastHealthPassed  *bool                    `json:"last_health_passed,omitempty"`
	Quarantine        []persistedQuarantine    `json:"quarantine,omitempty"`
	LastSwitch        *persistedHistoryRecord  `json:"last_switch,omitempty"`
	History           []persistedHistoryRecord `json:"history,omitempty"`
	LastReason        string                   `json:"last_reason,omitempty"`
}

// Manager coordinates Flowseal Zapret installation/updates/rollback, strategy
// configuration, C-HYBRID-LISTS exclusion sync, winws.exe process lifecycle
// bound to the daemon Windows Job Object, and cancellable auto-probing.
type Manager struct {
	cfg             Config
	releaseResolver ReleaseResolver

	opMu          sync.Mutex // serializes InstallOrUpdate and Rollback filesystem rotations
	mu            sync.Mutex
	catalog       *StrategyCatalog
	diskSig       string
	state         persistedState
	hybridTunCIDR string
	running       bool
	stopping bool
	cmd      *exec.Cmd
	ownedJob *runner.JobObject
	waitDone chan struct{}
	lastPID          int
	lastArgs         []string
	onWatchdogUpdate func()

	netEpoch         atomic.Uint64
	configGen        atomic.Uint64
	monitoring       bool // guarded by probeMu; true only during a Zapret/Hybrid session
	pausedMonitoring bool // guarded by probeMu; true when paused by Offline/Suspended
	reservePending   bool // guarded by probeMu; interrupted preparation or network reset
	resettingNetwork bool // guarded by probeMu
	probeMu          sync.Mutex
	probeWG    sync.WaitGroup
	opSeq      uint64
	activeOpID string
	activeStop context.CancelFunc
	activeDone chan struct{}
	closed     bool

	// Guarded by probeMu. Probing temporarily changes ActiveStrategyID.
	configProbeDone chan struct{}
	configProbeID   string
}

var _ orchestrator.ZapretHooks = (*Manager)(nil)

// NewManager initializes a Zapret Manager, loading persisted state and any
// installed Flowseal manifest from disk.
func NewManager(cfg Config) (*Manager, error) {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if strings.TrimSpace(cfg.DataDir) == "" {
		if strings.TrimSpace(cfg.ZapretDir) != "" {
			cfg.DataDir = filepath.Dir(cfg.ZapretDir)
		} else {
			cfg.DataDir = filepath.Join(os.TempDir(), "gungnir-vpn")
		}
	}
	if strings.TrimSpace(cfg.ZapretDir) == "" {
		cfg.ZapretDir = filepath.Join(cfg.DataDir, "zapret")
	}
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, fmt.Errorf("zapret: create data dir: %w", err)
	}
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = &http.Client{Timeout: downloadTimeout}
	}
	resolver := cfg.ReleaseResolver
	if resolver == nil {
		resolver = NewGitHubReleaseResolver(cfg.HTTPClient, "")
	}

	// Clean up any stale temporary directory left by an interrupted rollback on previous startup.
	_ = os.RemoveAll(cfg.ZapretDir + ".rollback-tmp")

	m := &Manager{
		cfg:             cfg,
		releaseResolver: resolver,
		catalog:         loadManifestForDir(cfg.ZapretDir, cfg.ExecutablePath),
		diskSig:         computeZapretDirSignature(cfg.ZapretDir),
		onWatchdogUpdate: cfg.OnWatchdogUpdate,
		state: persistedState{
			GameFilterMode: int32(enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_OFF),
			IpsetMode:      int32(enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_LIST),
		},
	}

	m.loadState()
	m.reconcileDiskState()
	m.notifyManifestUpdate()
	return m, nil
}

// SyncCatalog refreshes the in-memory strategy catalog and state if files inside
// ZapretDir changed on disk, synchronizing status, active selection, and IPC validator.
func (m *Manager) SyncCatalog() {
	m.syncCatalogIfNeeded()
}

func (m *Manager) syncCatalogIfNeeded() {
	if !m.opMu.TryLock() {
		return
	}
	defer m.opMu.Unlock()

	curSig := computeZapretDirSignature(m.cfg.ZapretDir)

	m.mu.Lock()
	if curSig == m.diskSig {
		m.mu.Unlock()
		return
	}
	newCatalog := loadManifestForDir(m.cfg.ZapretDir, m.cfg.ExecutablePath)
	m.catalog = newCatalog
	m.diskSig = curSig
	prevActive := m.state.ActiveStrategyID
	prevInstalled := m.state.Installed
	prevVersion := m.state.Version
	m.reconcileDiskStateLocked()
	m.pruneStateAgainstCatalogLocked()
	if m.state.ActiveStrategyID != prevActive || m.state.Installed != prevInstalled || m.state.Version != prevVersion {
		if m.state.Installed || pathExists(m.stateFilePath()) {
			_ = m.saveStateLocked()
		}
	}
	allowedIDs := m.catalog.IDs()
	onUpdate := m.cfg.OnManifestUpdate
	m.mu.Unlock()

	if onUpdate != nil {
		onUpdate(allowedIDs)
	}
}

// ZapretDir returns the managed Flowseal Zapret installation directory.
func (m *Manager) ZapretDir() string {
	return m.cfg.ZapretDir
}

// AllowedStrategyIDs returns the current catalog strategy IDs allowed by zero-trust IPC validation.
func (m *Manager) AllowedStrategyIDs() []string {
	m.syncCatalogIfNeeded()
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.catalog.IDs()
}

// SetOnManifestUpdate registers or replaces the callback invoked whenever the
// Zapret strategy manifest changes (e.g. InstallOrUpdate or Rollback).
func (m *Manager) SetOnManifestUpdate(fn func(allowedIDs []string)) {
	m.mu.Lock()
	m.cfg.OnManifestUpdate = fn
	ids := m.catalog.IDs()
	m.mu.Unlock()
	if fn != nil {
		fn(ids)
	}
}

// LastPID returns the PID of the most recently launched winws.exe process (used in tests).
func (m *Manager) LastPID() int {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.lastPID
}

// LastArgs returns a copy of the CLI arguments passed to the most recent winws.exe launch.
func (m *Manager) LastArgs() []string {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]string(nil), m.lastArgs...)
}

// IsRunning reports whether winws.exe is currently active.
func (m *Manager) IsRunning() bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.running
}

// Close cancels any active auto-probe and stops winws.exe cleanly.
func (m *Manager) Close() error {
	m.probeMu.Lock()
	m.closed = true
	m.monitoring = false
	m.pausedMonitoring = false
	stop := m.activeStop
	done := m.activeDone
	m.activeStop = nil
	m.activeOpID = ""
	m.activeDone = nil
	m.probeMu.Unlock()

	if stop != nil {
		stop()
	}
	if done != nil {
		<-done
	}
	m.probeWG.Wait()
	return m.Stop(context.Background())
}

// Status implements orchestrator.ZapretHooks.
func (m *Manager) Status(_ context.Context) *enginev1.ZapretStatus {
	m.syncCatalogIfNeeded()
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.buildStatusLocked()
}

// StartForMode implements orchestrator.ZapretHooks for VPN, Zapret, and Hybrid modes.
func (m *Manager) StartForMode(ctx context.Context, mode enginev1.ConnectionMode, patch *patcher.PatchResult) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	if mode == enginev1.ConnectionMode_CONNECTION_MODE_HYBRID || mode == enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET {
		m.stopMonitoring()
	}
	switch mode {
	case enginev1.ConnectionMode_CONNECTION_MODE_VPN:
		return m.Stop(ctx)
	case enginev1.ConnectionMode_CONNECTION_MODE_HYBRID:
		var rawCfg []byte
		gwCIDR := patcher.DefaultTunGateway
		if patch != nil {
			rawCfg = patch.ConfigJSON
			gwCIDR = ExtractTunGatewayCIDR(patch.Config)
		}
		if _, _, err := WriteHybridExclusions(m.cfg.ZapretDir, rawCfg, gwCIDR); err != nil {
			m.recordLastError(err.Error())
			return err
		}
		m.mu.Lock()
		m.hybridTunCIDR = gwCIDR
		m.mu.Unlock()
		if m.IsRunning() {
			if err := m.stopProcess(ctx); err != nil {
				m.recordLastError(err.Error())
				return err
			}
		}
	case enginev1.ConnectionMode_CONNECTION_MODE_ZAPRET:
		m.mu.Lock()
		wasHybrid := m.hybridTunCIDR != ""
		m.hybridTunCIDR = ""
		m.mu.Unlock()
		if wasHybrid && m.IsRunning() {
			if err := m.stopProcess(ctx); err != nil {
				m.recordLastError(err.Error())
				return err
			}
		}
	default:
		return nil
	}
	newSession := !m.IsRunning()
	if err := m.startWinws(ctx); err != nil {
		return err
	}
	m.probeMu.Lock()
	m.monitoring = true
	m.pausedMonitoring = false
	if newSession {
		m.prepareReservesLocked(ctx)
	}
	m.probeMu.Unlock()
	m.notifyWatchdogUpdate()
	return nil
}

// Called with probeMu on session start, entry into AUTO or reserve invalidation.
func (m *Manager) prepareReservesLocked(ctx context.Context) {
	if m.pausedMonitoring {
		m.reservePending = true
		return
	}
	if m.monitoring && !m.closed && !m.resettingNetwork && m.activeDone == nil && ctx.Err() == nil {
		m.mu.Lock()
		now := m.cfg.Now()
		eligible, _, _ := m.eligibleReservesLocked(now)
		if m.running {
			m.reservePending = false
		}
		if m.running && !m.state.ManualMode && len(eligible) == 0 {
			var candidates []StrategySpec
			for _, spec := range m.catalog.ordered {
				if !m.isQuarantinedLocked(spec.ID, now) {
					candidates = append(candidates, spec)
				}
			}
			if len(candidates) > 1 {
				m.launchProbeLocked(m.catalog, candidates, false)
				m.configProbeDone, m.configProbeID = m.activeDone, m.state.ActiveStrategyID
			}
		}
		m.mu.Unlock()
	}
}

func (m *Manager) stopMonitoring() {
	m.probeMu.Lock()
	m.reservePending = false
	m.monitoring = false
	m.pausedMonitoring = false
	stop, done := m.activeStop, m.activeDone
	if stop != nil {
		stop()
	}
	m.probeMu.Unlock()
	if done != nil {
		<-done
	}
}

// Stop implements orchestrator.ZapretHooks and idempotently terminates winws.exe.
func (m *Manager) Stop(ctx context.Context) error {
	m.stopMonitoring()
	m.mu.Lock()
	m.hybridTunCIDR = ""
	m.mu.Unlock()
	err := m.stopProcess(ctx)
	m.notifyWatchdogUpdate()
	return err
}

func (m *Manager) stopProcess(ctx context.Context) error {
	m.mu.Lock()
	if !m.running || m.cmd == nil {
		m.mu.Unlock()
		return nil
	}
	m.stopping = true
	cmd := m.cmd
	ownedJob := m.ownedJob
	waitDone := m.waitDone
	m.mu.Unlock()

	if ownedJob != nil {
		_ = ownedJob.Close()
	} else if cmd.Process != nil {
		_ = cmd.Process.Kill()
	}

	if ctx == nil {
		ctx = context.Background()
	}
	timer := time.NewTimer(defaultWinwsStopTimeout)
	defer timer.Stop()

	select {
	case <-waitDone:
		return nil
	case <-ctx.Done():
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		<-waitDone
		return ctx.Err()
	case <-timer.C:
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		<-waitDone
		return nil
	}
}

// SetConfig updates the active strategy ID (strictly validated against the catalog),
// GameFilter mode, and ipset mode, persisting them and restarting winws*.exe if active.
func (m *Manager) SetConfig(ctx context.Context, req *enginev1.SetZapretConfigRequest) (*enginev1.ZapretStatus, error) {
	if req == nil {
		return nil, errors.New("zapret: set_zapret_config request is required")
	}

	m.syncCatalogIfNeeded()
	stratID := strings.TrimSpace(req.GetStrategyId())
	if !isSafeStrategyID(stratID) {
		return nil, fmt.Errorf("%w: %q", ErrInvalidStrategy, req.GetStrategyId())
	}

	m.mu.Lock()
	if _, ok := m.catalog.Lookup(stratID); !ok {
		m.mu.Unlock()
		return nil, fmt.Errorf("%w: %q", ErrInvalidStrategy, stratID)
	}
	m.mu.Unlock()

	// A retry must not cancel the very preparation its first call started.
	if req.GetSelectionMode() == enginev1.ZapretSelectionMode_ZAPRET_SELECTION_MODE_AUTO {
		m.probeMu.Lock()
		if !m.closed && (ctx == nil || ctx.Err() == nil) && m.activeDone != nil &&
			m.activeDone == m.configProbeDone && stratID == m.configProbeID {
			m.mu.Lock()
			gf, im := req.GetGameFilterMode(), req.GetIpsetMode()
			if !m.state.ManualMode && (gf == 0 || int32(gf) == m.state.GameFilterMode) && (im == 0 || int32(im) == m.state.IpsetMode) {
				status := m.buildStatusLocked()
				m.mu.Unlock()
				m.probeMu.Unlock()
				return status, nil
			}
			m.mu.Unlock()
		}
		m.probeMu.Unlock()
	}

	// Cancel any active watchdog check/selection and hold the slot until manual config/restart finishes.
	release, err := m.cancelAndClaimProbeSlot(ctx, true)
	if err != nil {
		return nil, err
	}

	m.mu.Lock()
	if _, ok := m.catalog.Lookup(stratID); !ok {
		m.mu.Unlock()
		release()
		return nil, fmt.Errorf("%w: %q", ErrInvalidStrategy, stratID)
	}

	wasManual := m.state.ManualMode
	prevStrat := m.state.ActiveStrategyID
	prevGF := enginev1.ZapretGameFilterMode(m.state.GameFilterMode)
	prevIM := enginev1.ZapretIpsetMode(m.state.IpsetMode)

	m.state.ActiveStrategyID = stratID
	if gf := req.GetGameFilterMode(); gf != enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_UNSPECIFIED {
		if _, ok := enginev1.ZapretGameFilterMode_name[int32(gf)]; ok {
			m.state.GameFilterMode = int32(gf)
		}
	}
	if im := req.GetIpsetMode(); im != enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_UNSPECIFIED {
		if _, ok := enginev1.ZapretIpsetMode_name[int32(im)]; ok {
			m.state.IpsetMode = int32(im)
		}
	}
	nextGF := enginev1.ZapretGameFilterMode(m.state.GameFilterMode)
	nextIM := enginev1.ZapretIpsetMode(m.state.IpsetMode)

	switch req.GetSelectionMode() {
	case enginev1.ZapretSelectionMode_ZAPRET_SELECTION_MODE_MANUAL:
		m.state.ManualMode = true
	case enginev1.ZapretSelectionMode_ZAPRET_SELECTION_MODE_AUTO:
		m.state.ManualMode = false
	default:
		if stratID != prevStrat || (nextGF == prevGF && nextIM == prevIM) {
			m.state.ManualMode = true
		}
	}

	filtersChanged := nextGF != prevGF || nextIM != prevIM
	prepare := !m.state.ManualMode && (wasManual || filtersChanged)
	if filtersChanged {
		m.invalidateReservesLocked(enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_NOT_READY)
	} else if stratID != prevStrat {
		m.removeReserveLocked(stratID)
	}
	if m.state.ManualMode {
		m.clearQuarantineLocked(stratID)
	}
	if stratID != prevStrat || req.GetSelectionMode() == enginev1.ZapretSelectionMode_ZAPRET_SELECTION_MODE_MANUAL || (nextGF == prevGF && nextIM == prevIM) {
		m.appendHistoryLocked(enginev1.ZapretWatchdogEventKind_ZAPRET_WATCHDOG_EVENT_KIND_MANUAL_SELECTED, prevStrat, stratID, "manual_set_config", 0, m.cfg.Now())
	}

	m.state.LastError = ""
	m.configGen.Add(1)
	_ = m.saveStateLocked()
	wasRunning := m.running
	status := m.buildStatusLocked()
	m.mu.Unlock()

	if wasRunning {
		if err := m.restartWinws(ctx); err != nil {
			release()
			m.notifyWatchdogUpdate()
			return nil, err
		}
		if prepare {
			// Transfer our claim before a watchdog can take it. release closes
			// the old done channel without clearing the replacement claim.
			m.probeMu.Lock()
			m.activeDone = nil
			m.prepareReservesLocked(ctx)
			m.probeMu.Unlock()
		}
		release()
		m.notifyWatchdogUpdate()
		return m.Status(ctx), nil
	}
	release()
	m.notifyWatchdogUpdate()
	return status, nil
}

// InstallOrUpdate downloads Flowseal/zapret-discord-youtube v1.10.4+ with explicit consent,
// verifies SHA-256, strips Zone.Identifier, preserves lists/*-user.txt, and keeps an atomic
// backup for rollback.
func (m *Manager) InstallOrUpdate(ctx context.Context, opts InstallOptions) (*enginev1.ZapretStatus, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if !opts.ConsentGranted {
		return nil, ErrConsentRequired
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	m.opMu.Lock()
	defer m.opMu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	asset, err := m.releaseResolver(ctx)
	if err != nil {
		m.recordLastError(err.Error())
		return nil, err
	}

	m.mu.Lock()
	alreadyInstalled := m.state.Installed
	currentVersion := m.state.Version
	currentSHA := m.state.InstalledSHA256
	m.mu.Unlock()

	if !opts.Force && alreadyInstalled && currentVersion == asset.Version &&
		currentSHA != "" && strings.EqualFold(currentSHA, parseSHA256String(asset.SHA256)) {
		if _, statErr := os.Stat(m.winwsExecutablePath()); statErr == nil {
			return m.Status(ctx), nil
		}
	}

	tempRoot, err := os.MkdirTemp(m.cfg.DataDir, "zapret-stage-*")
	if err != nil {
		return nil, fmt.Errorf("zapret: create staging root: %w", err)
	}
	defer func() { _ = os.RemoveAll(tempRoot) }()

	archivePath, verifiedHex, err := downloadAndVerifyArchive(
		ctx,
		m.cfg.HTTPClient,
		asset,
		filepath.Join(tempRoot, "dl"),
		m.cfg.AllowInsecureTestURLs,
	)
	if err != nil {
		m.recordLastError(err.Error())
		return nil, err
	}

	stagingDir := filepath.Join(tempRoot, "pkg")
	if err := extractZapretArchive(archivePath, stagingDir); err != nil {
		m.recordLastError(err.Error())
		return nil, err
	}

	release, err := m.cancelAndClaimProbeSlot(ctx, true)
	if err != nil {
		return nil, err
	}
	var releaseOnce sync.Once
	releaseSlot := func() { releaseOnce.Do(release) }
	defer releaseSlot()

	// Serialize the snapshot and directory swap with WriteUserList.
	if err := preserveUserLists(m.cfg.ZapretDir, stagingDir); err != nil {
		m.recordLastError(err.Error())
		return nil, err
	}

	wasRunning := m.IsRunning()
	if wasRunning {
		if err := m.stopProcess(ctx); err != nil {
			return nil, err
		}
	}

	backupDir := m.backupDirPath()
	prevBackupTmp := filepath.Join(tempRoot, "old-backup")
	hasCurrent := pathExists(m.cfg.ZapretDir)
	hadBackup := pathExists(backupDir)

	if hadBackup {
		if err := os.Rename(backupDir, prevBackupTmp); err != nil {
			m.recordLastError(err.Error())
			return nil, fmt.Errorf("zapret: rotate old backup: %w", err)
		}
	}
	if hasCurrent {
		if err := os.Rename(m.cfg.ZapretDir, backupDir); err != nil {
			if hadBackup {
				_ = os.Rename(prevBackupTmp, backupDir)
			}
			m.recordLastError(err.Error())
			return nil, fmt.Errorf("zapret: move current install to backup: %w", err)
		}
	}
	if err := os.Rename(stagingDir, m.cfg.ZapretDir); err != nil {
		if hasCurrent {
			_ = os.Rename(backupDir, m.cfg.ZapretDir)
		}
		if hadBackup {
			_ = os.Rename(prevBackupTmp, backupDir)
		}
		m.recordLastError(err.Error())
		return nil, fmt.Errorf("zapret: activate staged install: %w", err)
	}

	newCatalog := loadManifestForDir(m.cfg.ZapretDir, m.cfg.ExecutablePath)
	newSig := computeZapretDirSignature(m.cfg.ZapretDir)

	m.mu.Lock()
	if hasCurrent {
		m.state.PreviousVersion = currentVersion
		m.state.RollbackAvailable = pathExists(backupDir)
	} else {
		m.state.PreviousVersion = ""
		m.state.RollbackAvailable = false
	}
	m.state.Installed = true
	m.state.Version = asset.Version
	m.state.InstalledSHA256 = verifiedHex
	m.state.LastError = ""
	m.catalog = newCatalog
	m.diskSig = newSig
	m.state.Quarantine = nil
	m.invalidateReservesLocked(enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_NOT_READY)
	m.reconcileActiveStrategyLocked()
	m.configGen.Add(1)
	_ = m.saveStateLocked()
	allowedIDs := m.catalog.IDs()
	status := m.buildStatusLocked()
	onUpdate := m.cfg.OnManifestUpdate
	m.mu.Unlock()

	if onUpdate != nil {
		onUpdate(allowedIDs)
	}
	if wasRunning {
		if err := m.startWinws(ctx); err == nil {
			status = m.Status(ctx)
		}
	}
	releaseSlot()
	m.notifyWatchdogUpdate()
	return status, nil
}

// Rollback atomically restores the previous Zapret installation backup while
// preserving all current lists/*-user.txt files.
func (m *Manager) Rollback(ctx context.Context) (*enginev1.ZapretStatus, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	m.opMu.Lock()
	defer m.opMu.Unlock()
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	backupDir := m.backupDirPath()
	m.mu.Lock()
	canRollback := m.state.RollbackAvailable && m.state.PreviousVersion != "" && pathExists(backupDir)
	prevVersion := m.state.PreviousVersion
	m.mu.Unlock()

	if !canRollback {
		return nil, ErrNoBackupAvailable
	}

	release, err := m.cancelAndClaimProbeSlot(ctx, true)
	if err != nil {
		return nil, err
	}
	var releaseOnce sync.Once
	releaseSlot := func() { releaseOnce.Do(release) }
	defer releaseSlot()

	wasRunning := m.IsRunning()
	if wasRunning {
		if err := m.stopProcess(ctx); err != nil {
			return nil, err
		}
	}

	// Preserve any user list edits made under the current version before restoring backup.
	if err := preserveUserLists(m.cfg.ZapretDir, backupDir); err != nil {
		m.recordLastError(err.Error())
		return nil, err
	}

	failedTmp := m.cfg.ZapretDir + ".rollback-tmp"
	_ = os.RemoveAll(failedTmp)

	hasCurrent := pathExists(m.cfg.ZapretDir)
	if hasCurrent {
		if err := os.Rename(m.cfg.ZapretDir, failedTmp); err != nil {
			m.recordLastError(err.Error())
			return nil, fmt.Errorf("zapret: move current version aside for rollback: %w", err)
		}
	}
	if err := os.Rename(backupDir, m.cfg.ZapretDir); err != nil {
		if hasCurrent {
			_ = os.Rename(failedTmp, m.cfg.ZapretDir)
		}
		m.recordLastError(err.Error())
		return nil, fmt.Errorf("zapret: restore backup directory: %w", err)
	}
	_ = os.RemoveAll(failedTmp)

	restoredCatalog := loadManifestForDir(m.cfg.ZapretDir, m.cfg.ExecutablePath)
	restoredSig := computeZapretDirSignature(m.cfg.ZapretDir)

	m.mu.Lock()
	m.state.Installed = true
	m.state.Version = prevVersion
	m.state.PreviousVersion = ""
	m.state.RollbackAvailable = false
	m.state.InstalledSHA256 = ""
	m.state.LastError = ""
	m.catalog = restoredCatalog
	m.diskSig = restoredSig
	m.state.Quarantine = nil
	m.invalidateReservesLocked(enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_NOT_READY)
	m.reconcileActiveStrategyLocked()
	m.configGen.Add(1)
	_ = m.saveStateLocked()
	allowedIDs := m.catalog.IDs()
	status := m.buildStatusLocked()
	onUpdate := m.cfg.OnManifestUpdate
	m.mu.Unlock()

	if onUpdate != nil {
		onUpdate(allowedIDs)
	}
	if wasRunning {
		if err := m.startWinws(ctx); err == nil {
			status = m.Status(ctx)
		}
	}
	releaseSlot()
	m.notifyWatchdogUpdate()
	return status, nil
}

// ReadUserList returns the lines and raw text of lists/list-general-user.txt.
func (m *Manager) ReadUserList(_ context.Context) (*enginev1.ReadZapretUserListResponse, error) {
	lines, raw, err := ReadUserList(m.cfg.ZapretDir)
	if err != nil {
		return nil, err
	}
	return &enginev1.ReadZapretUserListResponse{
		Lines:   lines,
		RawText: raw,
	}, nil
}

// WriteUserList validates and atomically writes lists/list-general-user.txt.
// If winws.exe is currently running, it restarts winws.exe with the updated list
// while preserving the active strategy, GameFilter mode, and ipset mode.
func (m *Manager) WriteUserList(ctx context.Context, lines []string) (*enginev1.WriteZapretUserListResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if strings.TrimSpace(m.cfg.ZapretDir) == "" {
		return nil, errors.New("zapret: zapret directory is empty")
	}
	cleaned, err := ValidateAndSanitizeUserListLines(lines)
	if err != nil {
		return nil, err
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	release, err := m.cancelAndClaimProbeSlot(ctx, true)
	if err != nil {
		return nil, err
	}
	if err := writeWritableListAtomically(m.cfg.ZapretDir, patcher.FlowsealListGeneralUserRelPath, cleaned); err != nil {
		release()
		return nil, err
	}
	count := uint32(len(cleaned))
	m.mu.Lock()
	m.invalidateReservesLocked(enginev1.ZapretReserveUnavailableReason_ZAPRET_RESERVE_UNAVAILABLE_REASON_NOT_READY)
	m.configGen.Add(1)
	_ = m.saveStateLocked()
	wasRunning := m.running
	m.mu.Unlock()
	if wasRunning {
		if err := m.restartWinws(ctx); err != nil {
			release()
			m.notifyWatchdogUpdate()
			return nil, err
		}
	}
	release()
	m.notifyWatchdogUpdate()
	return &enginev1.WriteZapretUserListResponse{
		LineCount: count,
	}, nil
}

func (m *Manager) restartWinws(ctx context.Context) error {
	if err := m.stopProcess(ctx); err != nil {
		m.recordLastError(err.Error())
		return err
	}
	if err := m.startWinws(ctx); err != nil {
		m.recordLastError(err.Error())
		return err
	}
	return nil
}

func (m *Manager) buildWinwsArgs(
	catalog *StrategyCatalog,
	dir string,
	strat string,
	gf enginev1.ZapretGameFilterMode,
	im enginev1.ZapretIpsetMode,
	hybridTunCIDR string,
) ([]string, error) {
	if m.cfg.ArgsBuilder != nil {
		return m.cfg.ArgsBuilder(dir, strat, gf, im)
	}
	return BuildWinwsArgsWithOptions(catalog, dir, strat, gf, im, WinwsArgsOptions{
		HybridTunCIDR: hybridTunCIDR,
	})
}

func (m *Manager) startWinws(ctx context.Context) error {
	return m.startWinwsForStrategy(ctx, "", nil)
}

func (m *Manager) startWinwsForStrategy(ctx context.Context, strategyOverride string, shouldContinue func() bool) error {
	if ctx == nil {
		ctx = context.Background()
	}
	override := strings.TrimSpace(strategyOverride)
	m.syncCatalogIfNeeded()
	exePath := m.winwsExecutablePath()
	if _, err := os.Stat(exePath); err != nil {
		return fmt.Errorf("zapret: winws executable missing at %s: %w", exePath, err)
	}

	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		if override != "" {
			return errors.New("zapret: cannot start candidate while winws is already running")
		}
		return nil
	}
	strategyID := m.state.ActiveStrategyID
	if override != "" {
		strategyID = override
	}
	gameFilter := enginev1.ZapretGameFilterMode(m.state.GameFilterMode)
	ipsetMode := enginev1.ZapretIpsetMode(m.state.IpsetMode)
	catalog := m.catalog
	hybridTunCIDR := m.hybridTunCIDR
	m.mu.Unlock()

	if catalog == nil || len(catalog.ordered) == 0 || strings.TrimSpace(strategyID) == "" {
		m.recordLastError(ErrEmptyCatalog.Error())
		return ErrEmptyCatalog
	}

	// Ensure writable *-user.txt files exist so winws/winws2 never fails on a missing list file.
	if err := ensureWritableUserListsExist(m.cfg.ZapretDir); err != nil {
		m.recordLastError(err.Error())
		return err
	}

	args, err := m.buildWinwsArgs(catalog, m.cfg.ZapretDir, strategyID, gameFilter, ipsetMode, hybridTunCIDR)
	if err != nil {
		return err
	}

	if shouldContinue != nil && !shouldContinue() {
		return context.Canceled
	}

	cmd, ownedJob, outputBuf, err := m.launchBoundProcess(ctx, exePath, args)
	if err != nil {
		m.recordLastError(err.Error())
		return err
	}

	cleanupCmd := func() {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		if ownedJob != nil {
			_ = ownedJob.Close()
		}
	}

	if shouldContinue != nil && !shouldContinue() {
		cleanupCmd()
		return context.Canceled
	}

	waitDone := make(chan struct{})
	m.mu.Lock()
	if m.running {
		m.mu.Unlock()
		cleanupCmd()
		if override != "" {
			return errors.New("zapret: cannot start candidate while winws is already running")
		}
		return nil
	}
	if ctx.Err() != nil {
		m.mu.Unlock()
		cleanupCmd()
		return ctx.Err()
	}
	m.running = true
	m.stopping = false
	m.cmd = cmd
	m.ownedJob = ownedJob
	m.waitDone = waitDone
	m.lastPID = cmd.Process.Pid
	m.lastArgs = append([]string(nil), args...)
	m.state.LastError = ""
	m.mu.Unlock()

	go m.watchProcess(cmd, ownedJob, outputBuf, waitDone)

	if grace := m.startupGracePeriod(); grace > 0 {
		timer := time.NewTimer(grace)
		defer timer.Stop()
		select {
		case <-waitDone:
			m.mu.Lock()
			intentional := m.stopping
			msg := m.state.LastError
			m.mu.Unlock()
			if intentional {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				return context.Canceled
			}
			if msg == "" {
				msg = formatWinwsExitDetail(cmd, nil, outputBuf)
				m.recordLastError(msg)
			}
			return errors.New(msg)
		case <-ctx.Done():
			// Stop only the launched process; do not call Stop() which clears monitoring and deadlocks on activeDone.
			_ = m.stopProcess(context.Background())
			return ctx.Err()
		case <-timer.C:
		}
	}
	return nil
}

func (m *Manager) startupGracePeriod() time.Duration {
	if m.cfg.StartupGracePeriod < 0 {
		return 0
	}
	if m.cfg.StartupGracePeriod > 0 {
		return m.cfg.StartupGracePeriod
	}
	return defaultWinwsStartupGrace
}

func (m *Manager) launchBoundProcess(ctx context.Context, exePath string, args []string) (*exec.Cmd, *runner.JobObject, *cappedOutputBuffer, error) {
	if ctx != nil && ctx.Err() != nil {
		return nil, nil, nil, ctx.Err()
	}
	job := m.cfg.Job
	var ownedJob *runner.JobObject
	if job == nil {
		var jErr error
		ownedJob, jErr = runner.NewJobObject()
		if jErr != nil {
			return nil, nil, nil, jErr
		}
		job = ownedJob
	}

	workDir := strings.TrimSpace(m.cfg.ZapretDir)
	if workDir == "" {
		workDir = filepath.Dir(exePath)
	}
	outputBuf := &cappedOutputBuffer{max: maxWinwsOutputBytes}
	cmd := exec.Command(exePath, args...)
	cmd.Dir = workDir
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	cmd.Stdout = outputBuf
	cmd.Stderr = outputBuf

	if err := cmd.Start(); err != nil {
		if ownedJob != nil {
			_ = ownedJob.Close()
		}
		return nil, nil, nil, fmt.Errorf("zapret: start %s: %w", exePath, err)
	}

	if err := job.AssignCommand(cmd); err != nil {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		if ownedJob != nil {
			_ = ownedJob.Close()
		}
		return nil, nil, nil, fmt.Errorf("zapret: assign winws pid %d to job object: %w", cmd.Process.Pid, err)
	}
	return cmd, ownedJob, outputBuf, nil
}

func (m *Manager) watchProcess(cmd *exec.Cmd, ownedJob *runner.JobObject, outputBuf *cappedOutputBuffer, waitDone chan struct{}) {
	defer close(waitDone)
	waitErr := cmd.Wait()

	m.mu.Lock()
	intentional := m.stopping
	if m.cmd == cmd {
		m.running = false
		m.cmd = nil
		m.ownedJob = nil
		if !intentional {
			m.state.LastError = formatWinwsExitDetail(cmd, waitErr, outputBuf)
			_ = m.saveStateLocked()
		}
	}
	m.mu.Unlock()

	if ownedJob != nil {
		_ = ownedJob.Close()
	}
}

func formatWinwsExitDetail(cmd *exec.Cmd, waitErr error, outputBuf *cappedOutputBuffer) string {
	exitCode := 0
	if cmd != nil && cmd.ProcessState != nil {
		exitCode = cmd.ProcessState.ExitCode()
	}
	detail := ""
	if outputBuf != nil {
		detail = strings.TrimSpace(outputBuf.String())
	}
	switch {
	case detail != "" && waitErr != nil:
		return fmt.Sprintf("zapret: winws exited unexpectedly (code %d): %s (%v)", exitCode, detail, waitErr)
	case detail != "":
		return fmt.Sprintf("zapret: winws exited unexpectedly (code %d): %s", exitCode, detail)
	case waitErr != nil:
		return fmt.Sprintf("zapret: winws exited unexpectedly (code %d): %v", exitCode, waitErr)
	default:
		return fmt.Sprintf("zapret: winws exited unexpectedly (code %d)", exitCode)
	}
}

type cappedOutputBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
	max int
}

func (b *cappedOutputBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.buf.Len() < b.max {
		rem := b.max - b.buf.Len()
		if len(p) > rem {
			_, _ = b.buf.Write(p[:rem])
		} else {
			_, _ = b.buf.Write(p)
		}
	}
	return len(p), nil
}

func (b *cappedOutputBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}

func (m *Manager) winwsExecutablePath() string {
	exePath, _, _ := resolveWinwsExecutable(m.cfg.ZapretDir, m.cfg.ExecutablePath)
	return exePath
}

func (m *Manager) backupDirPath() string {
	return m.cfg.ZapretDir + backupDirSuffix
}

func (m *Manager) stateFilePath() string {
	return filepath.Join(m.cfg.DataDir, stateFileName)
}

func (m *Manager) loadState() {
	data, err := os.ReadFile(m.stateFilePath())
	if err != nil {
		return
	}
	var st persistedState
	if err := json.Unmarshal(data, &st); err != nil {
		return
	}
	if _, ok := m.catalog.Lookup(st.ActiveStrategyID); ok {
		m.state.ActiveStrategyID = st.ActiveStrategyID
	}
	m.state.Installed = st.Installed
	m.state.Version = st.Version
	m.state.PreviousVersion = st.PreviousVersion
	m.state.RollbackAvailable = st.RollbackAvailable
	m.state.GameFilterMode = st.GameFilterMode
	m.state.IpsetMode = st.IpsetMode
	m.state.LastError = st.LastError
	m.state.InstalledSHA256 = st.InstalledSHA256
	m.state.ManualMode = st.ManualMode
	m.state.Reserves = append([]persistedReserve(nil), st.Reserves...)
	m.state.ReserveTTLMs = st.ReserveTTLMs
	m.state.ReserveUpdatedMs = st.ReserveUpdatedMs
	m.state.ReserveReason = st.ReserveReason
	m.state.LastAutoProbeMs = st.LastAutoProbeMs
	m.state.LastHealthCheckMs = st.LastHealthCheckMs
	if st.LastHealthPassed != nil {
		v := *st.LastHealthPassed
		m.state.LastHealthPassed = &v
	}
	m.state.Quarantine = append([]persistedQuarantine(nil), st.Quarantine...)
	if st.LastSwitch != nil {
		cp := *st.LastSwitch
		m.state.LastSwitch = &cp
	}
	m.state.History = append([]persistedHistoryRecord(nil), st.History...)
	m.state.LastReason = st.LastReason
}

func (m *Manager) reconcileDiskState() {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.reconcileDiskStateLocked()
}

func (m *Manager) reconcileDiskStateLocked() {
	_, winwsErr := os.Stat(m.winwsExecutablePath())
	m.state.Installed = winwsErr == nil
	if !m.state.Installed {
		m.state.Version = ""
	} else if m.state.Version == "" {
		if ver := readLocalVersionFromServiceBat(m.cfg.ZapretDir); ver != "" {
			m.state.Version = ver
		} else {
			m.state.Version = DefaultVersion
		}
	}
	if m.state.RollbackAvailable && (!pathExists(m.backupDirPath()) || m.state.PreviousVersion == "") {
		m.state.RollbackAvailable = false
		m.state.PreviousVersion = ""
	}
	if m.state.GameFilterMode == 0 {
		m.state.GameFilterMode = int32(enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_OFF)
	}
	if m.state.IpsetMode == 0 {
		m.state.IpsetMode = int32(enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_LIST)
	}
	m.reconcileActiveStrategyLocked()
	m.pruneStateAgainstCatalogLocked()
}

func (m *Manager) reconcileActiveStrategyLocked() {
	if m.catalog == nil || len(m.catalog.ordered) == 0 {
		m.state.ActiveStrategyID = ""
		return
	}
	if _, ok := m.catalog.Lookup(m.state.ActiveStrategyID); !ok {
		m.state.ActiveStrategyID = chooseFallbackStrategyID(m.catalog)
	}
}

func (m *Manager) saveStateLocked() error {
	b, err := json.MarshalIndent(m.state, "", "  ")
	if err != nil {
		return err
	}
	return atomicWriteBytes(m.stateFilePath(), append(b, '\n'), 0o600)
}

func (m *Manager) recordLastError(msg string) {
	m.mu.Lock()
	m.state.LastError = msg
	_ = m.saveStateLocked()
	m.mu.Unlock()
}

func (m *Manager) notifyManifestUpdate() {
	m.mu.Lock()
	onUpdate := m.cfg.OnManifestUpdate
	ids := m.catalog.IDs()
	m.mu.Unlock()
	if onUpdate != nil {
		onUpdate(ids)
	}
}

func (m *Manager) buildStatusLocked() *enginev1.ZapretStatus {
	return &enginev1.ZapretStatus{
		Installed:         m.state.Installed,
		Version:           m.state.Version,
		PreviousVersion:   m.state.PreviousVersion,
		RollbackAvailable: m.state.RollbackAvailable,
		Running:           m.running,
		ActiveStrategyId:  m.state.ActiveStrategyID,
		Strategies:        m.catalog.ProtoStrategies(),
		GameFilterMode:    enginev1.ZapretGameFilterMode(m.state.GameFilterMode),
		IpsetMode:         enginev1.ZapretIpsetMode(m.state.IpsetMode),
		LastError:         m.state.LastError,
	}
}

func pathExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
