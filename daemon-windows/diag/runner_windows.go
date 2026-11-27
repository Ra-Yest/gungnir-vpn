//go:build windows

package diag

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/netwatch"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
	"github.com/gungnir-vpn/gungnir-vpn/engine/watchdog"
	"google.golang.org/protobuf/encoding/protojson"
)

const (
	defaultLogRingCap      = 256
	defaultStepTimeout     = 5 * time.Second
	defaultExportSubdir    = "diagnostics"
	defaultDiagDNSProbe    = "www.gstatic.com"
	diagStepCount   uint32 = 6
)

// DiagnosticStepSpec defines the canonical 6-step "Что-то не так?" pipeline order:
// Network -> DNS -> Subscription -> Server -> Tunnel -> Leaks.
type DiagnosticStepSpec struct {
	ID    string
	Title string
}

// CanonicalDiagnosticSteps lists the 6 diagnostic steps in fixed specification order.
var CanonicalDiagnosticSteps = []DiagnosticStepSpec{
	{ID: "network", Title: "Сеть"},
	{ID: "dns", Title: "DNS"},
	{ID: "subscription", Title: "Подписка"},
	{ID: "server", Title: "Сервер"},
	{ID: "tunnel", Title: "Туннель"},
	{ID: "leaks", Title: "Утечки"},
}

// StepOutcome captures the result of a single diagnostic step.
type StepOutcome struct {
	StepID     string              `json:"step_id"`
	Title      string              `json:"title"`
	Status     enginev1.StepStatus `json:"status"`
	Detail     string              `json:"detail"`
	ReasonCode enginev1.ReasonCode `json:"reason_code"`
	ElapsedMs  int64               `json:"elapsed_ms"`
}

// StepProbes provides mockable hooks for the 6 diagnostic checks.
// Nil hooks use real daemon subsystems (DirectProber, DoHResolver, Actor, Store, SelfTest).
type StepProbes struct {
	CheckNetwork      func(ctx context.Context) StepOutcome
	CheckDNS          func(ctx context.Context) StepOutcome
	CheckSubscription func(ctx context.Context) StepOutcome
	CheckServer       func(ctx context.Context) StepOutcome
	CheckTunnel       func(ctx context.Context) StepOutcome
	CheckLeaks        func(ctx context.Context) StepOutcome
}

// LogRing is a thread-safe bounded ring buffer that captures daemon log lines for
// masked ExportDiagnostics(include_logs=true).
type LogRing struct {
	mu    sync.Mutex
	cap   int
	lines []string
}

// NewLogRing constructs a LogRing with maxLines capacity.
func NewLogRing(maxLines int) *LogRing {
	if maxLines <= 0 {
		maxLines = defaultLogRingCap
	}
	return &LogRing{cap: maxLines}
}

// Add appends a single log entry into the ring buffer.
func (l *LogRing) Add(line string) {
	if l == nil {
		return
	}
	trimmed := strings.TrimRight(line, "\r\n")
	if trimmed == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if len(l.lines) >= l.cap {
		copy(l.lines, l.lines[1:])
		l.lines[len(l.lines)-1] = trimmed
		return
	}
	l.lines = append(l.lines, trimmed)
}

// Write implements io.Writer so LogRing can be attached to standard logger output.
func (l *LogRing) Write(p []byte) (int, error) {
	for _, line := range strings.Split(string(p), "\n") {
		l.Add(line)
	}
	return len(p), nil
}

// Lines returns a copy of buffered log lines in chronological order.
func (l *LogRing) Lines() []string {
	if l == nil {
		return nil
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	return append([]string(nil), l.lines...)
}

// RunnerConfig configures the diagnostics runner and ExportDiagnostics bundle writer.
type RunnerConfig struct {
	Actor        *orchestrator.Actor
	Store        *store.Store
	SubStore     *store.SubscriptionStore
	Vault        *store.Vault
	DirectProber watchdog.DirectProber
	DoHResolver  netwatch.DoHResolver
	Adapter      libxray.Adapter
	Bus          *rpc.EventBus
	XrayBinPath  string
	WintunPath   string
	WorkDir      string
	ExportDir    string
	LogBuffer    *LogRing
	Probes       StepProbes
	Now          func() time.Time
}

// Runner executes the cancellable 6-step diagnostics workflow and writes
// secret-masked diagnostic export bundles.
type Runner struct {
	cfg RunnerConfig

	mu          sync.Mutex
	wg          sync.WaitGroup
	opSeq       uint64
	activeOpID  string
	activeStop  context.CancelFunc
	activeDone  chan struct{}
	lastResults []StepOutcome
	closed      bool
}

// NewRunner constructs a Runner with defaults for omitted dependencies.
func NewRunner(cfg RunnerConfig) *Runner {
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Adapter == nil {
		cfg.Adapter = libxray.NewNativeAdapter()
	}
	if cfg.DoHResolver == nil {
		cfg.DoHResolver = netwatch.NewBuiltinDoHResolver(nil, nil)
	}
	if strings.TrimSpace(cfg.ExportDir) == "" {
		if strings.TrimSpace(cfg.WorkDir) != "" {
			cfg.ExportDir = filepath.Join(filepath.Dir(cfg.WorkDir), defaultExportSubdir)
		} else {
			cfg.ExportDir = filepath.Join(os.TempDir(), "gungnir-vpn", defaultExportSubdir)
		}
	}
	if cfg.LogBuffer == nil {
		cfg.LogBuffer = NewLogRing(defaultLogRingCap)
	}
	return &Runner{cfg: cfg}
}

// Close cancels any running diagnostics operation and waits for its worker to exit.
func (r *Runner) Close() {
	r.mu.Lock()
	r.closed = true
	stop := r.activeStop
	done := r.activeDone
	r.activeStop = nil
	r.activeOpID = ""
	r.activeDone = nil
	r.mu.Unlock()

	if stop != nil {
		stop()
	}
	if done != nil {
		<-done
	}
	r.wg.Wait()
}

// StartDiagnostics starts the cancellable 6-step diagnostics sequence and returns
// its operation_id immediately while streaming StepProgressEvents over the EventBus.
func (r *Runner) StartDiagnostics(ctx context.Context) (*enginev1.StartDiagnosticsResponse, error) {
	for {
		if ctx != nil && ctx.Err() != nil {
			return nil, ctx.Err()
		}

		r.mu.Lock()
		if r.closed {
			r.mu.Unlock()
			return nil, errors.New("diag: runner closed")
		}
		prevStop := r.activeStop
		prevDone := r.activeDone
		if prevStop == nil && prevDone == nil {
			r.opSeq++
			opID := fmt.Sprintf("diag-%d-%d", r.cfg.Now().UnixNano(), r.opSeq)
			opCtx, cancel := context.WithCancel(context.Background())
			done := make(chan struct{})
			r.activeOpID = opID
			r.activeStop = cancel
			r.activeDone = done
			r.wg.Add(1)
			go func() {
				defer r.wg.Done()
				r.runSteps(opCtx, opID, done)
			}()
			r.mu.Unlock()

			return &enginev1.StartDiagnosticsResponse{
				OperationId: opID,
				TotalSteps:  diagStepCount,
			}, nil
		}
		r.mu.Unlock()

		if prevStop != nil {
			prevStop()
		}
		if prevDone != nil {
			if ctx != nil {
				select {
				case <-prevDone:
				case <-ctx.Done():
					return nil, ctx.Err()
				}
			} else {
				<-prevDone
			}
		}
	}
}

// CancelStepOperation cancels an active diagnostics operation matching operationID
// (or any active diagnostics operation when operationID is empty).
func (r *Runner) CancelStepOperation(_ context.Context, operationID string) (*enginev1.CancelStepOperationResponse, error) {
	targetID := strings.TrimSpace(operationID)
	r.mu.Lock()
	if r.activeStop == nil || (targetID != "" && r.activeOpID != targetID) {
		r.mu.Unlock()
		return &enginev1.CancelStepOperationResponse{Cancelled: false}, nil
	}
	stop := r.activeStop
	done := r.activeDone
	r.activeStop = nil
	r.mu.Unlock()

	stop()
	if done != nil {
		<-done
	}
	return &enginev1.CancelStepOperationResponse{Cancelled: true}, nil
}

func (r *Runner) runSteps(ctx context.Context, opID string, done chan struct{}) {
	defer close(done)
	defer func() {
		r.mu.Lock()
		if r.activeOpID == opID {
			r.activeOpID = ""
			r.activeStop = nil
			r.activeDone = nil
		}
		r.mu.Unlock()
	}()

	results := make([]StepOutcome, 0, len(CanonicalDiagnosticSteps))
	for idx, spec := range CanonicalDiagnosticSteps {
		if ctx.Err() != nil {
			r.publishStep(StepProgressParams{
				OpID:       opID,
				StepIndex:  uint32(idx + 1),
				StepID:     spec.ID,
				Title:      spec.Title,
				Status:     enginev1.StepStatus_STEP_STATUS_CANCELLED,
				Detail:     "diagnostics cancelled",
				Finished:   true,
				Cancelled:  true,
				ReasonCode: enginev1.ReasonCode_REASON_CODE_UNSPECIFIED,
			})
			return
		}

		r.publishStep(StepProgressParams{
			OpID:      opID,
			StepIndex: uint32(idx + 1),
			StepID:    spec.ID,
			Title:     spec.Title,
			Status:    enginev1.StepStatus_STEP_STATUS_RUNNING,
			Detail:    "running " + spec.ID + " check",
		})

		started := r.cfg.Now()
		stepCtx, stepCancel := context.WithTimeout(ctx, defaultStepTimeout)
		outcome := r.executeStep(stepCtx, spec)
		stepCancel()
		if outcome.ElapsedMs == 0 {
			outcome.ElapsedMs = max(int64(1), r.cfg.Now().Sub(started).Milliseconds())
		}
		outcome.StepID = spec.ID
		outcome.Title = spec.Title
		outcome.Detail = MaskSecrets(outcome.Detail)

		if ctx.Err() != nil {
			r.publishStep(StepProgressParams{
				OpID:       opID,
				StepIndex:  uint32(idx + 1),
				StepID:     spec.ID,
				Title:      spec.Title,
				Status:     enginev1.StepStatus_STEP_STATUS_CANCELLED,
				Detail:     "diagnostics cancelled",
				ElapsedMs:  outcome.ElapsedMs,
				Finished:   true,
				Cancelled:  true,
				ReasonCode: enginev1.ReasonCode_REASON_CODE_UNSPECIFIED,
			})
			return
		}

		results = append(results, outcome)
		r.publishStep(StepProgressParams{
			OpID:       opID,
			StepIndex:  uint32(idx + 1),
			StepID:     spec.ID,
			Title:      spec.Title,
			Status:     outcome.Status,
			Detail:     outcome.Detail,
			ElapsedMs:  outcome.ElapsedMs,
			Finished:   idx == len(CanonicalDiagnosticSteps)-1,
			ReasonCode: outcome.ReasonCode,
		})
	}

	r.mu.Lock()
	r.lastResults = results
	r.mu.Unlock()
}

// StepProgressParams holds fields for publishing a StepProgressEvent.
type StepProgressParams struct {
	OpID       string
	StepIndex  uint32
	StepID     string
	Title      string
	Status     enginev1.StepStatus
	Detail     string
	ElapsedMs  int64
	Finished   bool
	Cancelled  bool
	ReasonCode enginev1.ReasonCode
}

func (r *Runner) publishStep(p StepProgressParams) {
	if r.cfg.Bus == nil {
		return
	}
	r.cfg.Bus.Publish(&enginev1.EngineEvent{
		TimestampUnixMs: r.cfg.Now().UnixMilli(),
		Payload: &enginev1.EngineEvent_StepProgress{
			StepProgress: &enginev1.StepProgressEvent{
				OperationId: p.OpID,
				TaskKind:    enginev1.StepTaskKind_STEP_TASK_KIND_DIAGNOSTICS,
				StepIndex:   p.StepIndex,
				TotalSteps:  diagStepCount,
				StepId:      p.StepID,
				Title:       p.Title,
				Status:      p.Status,
				Detail:      MaskSecrets(p.Detail),
				ElapsedMs:   p.ElapsedMs,
				Finished:    p.Finished,
				Cancelled:   p.Cancelled,
				ReasonCode:  p.ReasonCode,
			},
		},
	})
}

func (r *Runner) executeStep(ctx context.Context, spec DiagnosticStepSpec) StepOutcome {
	switch spec.ID {
	case "network":
		if r.cfg.Probes.CheckNetwork != nil {
			return r.cfg.Probes.CheckNetwork(ctx)
		}
		return r.defaultCheckNetwork(ctx)
	case "dns":
		if r.cfg.Probes.CheckDNS != nil {
			return r.cfg.Probes.CheckDNS(ctx)
		}
		return r.defaultCheckDNS(ctx)
	case "subscription":
		if r.cfg.Probes.CheckSubscription != nil {
			return r.cfg.Probes.CheckSubscription(ctx)
		}
		return r.defaultCheckSubscription(ctx)
	case "server":
		if r.cfg.Probes.CheckServer != nil {
			return r.cfg.Probes.CheckServer(ctx)
		}
		return r.defaultCheckServer(ctx)
	case "tunnel":
		if r.cfg.Probes.CheckTunnel != nil {
			return r.cfg.Probes.CheckTunnel(ctx)
		}
		return r.defaultCheckTunnel(ctx)
	case "leaks":
		if r.cfg.Probes.CheckLeaks != nil {
			return r.cfg.Probes.CheckLeaks(ctx)
		}
		return r.defaultCheckLeaks(ctx)
	default:
		return StepOutcome{Status: enginev1.StepStatus_STEP_STATUS_FAILED, Detail: "unknown step"}
	}
}

func (r *Runner) defaultCheckNetwork(ctx context.Context) StepOutcome {
	if r.cfg.DirectProber != nil {
		ok, err := r.cfg.DirectProber.ProbeDirectInternet(ctx)
		if err == nil && ok {
			return StepOutcome{
				Status: enginev1.StepStatus_STEP_STATUS_PASSED,
				Detail: "direct internet reachability confirmed",
			}
		}
		if err != nil {
			return StepOutcome{
				Status:     enginev1.StepStatus_STEP_STATUS_FAILED,
				Detail:     fmt.Sprintf("direct network check failed: %v", err),
				ReasonCode: enginev1.ReasonCode_REASON_CODE_NET_DOWN,
			}
		}
		return StepOutcome{
			Status:     enginev1.StepStatus_STEP_STATUS_FAILED,
			Detail:     "direct internet reachability probe returned false",
			ReasonCode: enginev1.ReasonCode_REASON_CODE_NET_DOWN,
		}
	}
	ifaces, err := net.Interfaces()
	if err != nil {
		return StepOutcome{
			Status:     enginev1.StepStatus_STEP_STATUS_FAILED,
			Detail:     fmt.Sprintf("interface enumeration failed: %v", err),
			ReasonCode: enginev1.ReasonCode_REASON_CODE_NET_DOWN,
		}
	}
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp != 0 && iface.Flags&net.FlagLoopback == 0 {
			return StepOutcome{
				Status: enginev1.StepStatus_STEP_STATUS_PASSED,
				Detail: fmt.Sprintf("active network interface %q detected", iface.Name),
			}
		}
	}
	return StepOutcome{
		Status:     enginev1.StepStatus_STEP_STATUS_FAILED,
		Detail:     "no active non-loopback network interface found",
		ReasonCode: enginev1.ReasonCode_REASON_CODE_NET_DOWN,
	}
}

func (r *Runner) defaultCheckDNS(ctx context.Context) StepOutcome {
	if r.cfg.DoHResolver != nil {
		addrs, err := r.cfg.DoHResolver.Resolve(ctx, defaultDiagDNSProbe)
		if err == nil && len(addrs) > 0 {
			return StepOutcome{
				Status: enginev1.StepStatus_STEP_STATUS_PASSED,
				Detail: fmt.Sprintf("DoH resolved %s (%d address(es))", defaultDiagDNSProbe, len(addrs)),
			}
		}
	}
	var res net.Resolver
	ips, err := res.LookupHost(ctx, defaultDiagDNSProbe)
	if err == nil && len(ips) > 0 {
		return StepOutcome{
			Status: enginev1.StepStatus_STEP_STATUS_PASSED,
			Detail: fmt.Sprintf("system DNS resolved %s (%d address(es))", defaultDiagDNSProbe, len(ips)),
		}
	}
	return StepOutcome{
		Status:     enginev1.StepStatus_STEP_STATUS_FAILED,
		Detail:     fmt.Sprintf("DNS resolution failed for %s", defaultDiagDNSProbe),
		ReasonCode: enginev1.ReasonCode_REASON_CODE_DNS_FAIL,
	}
}

func (r *Runner) defaultCheckSubscription(ctx context.Context) StepOutcome {
	if r.cfg.Actor == nil {
		return StepOutcome{
			Status: enginev1.StepStatus_STEP_STATUS_WARNING,
			Detail: "actor unavailable; skipping subscription check",
		}
	}
	snap, err := r.cfg.Actor.Snapshot(ctx, &enginev1.GetSnapshotRequest{IncludeServers: true})
	if err != nil {
		return StepOutcome{
			Status:     enginev1.StepStatus_STEP_STATUS_FAILED,
			Detail:     fmt.Sprintf("snapshot failed: %v", err),
			ReasonCode: enginev1.ReasonCode_REASON_CODE_SUB_FETCH_FAIL,
		}
	}
	sub := snap.GetSubscription()
	if sub == nil {
		return StepOutcome{
			Status: enginev1.StepStatus_STEP_STATUS_WARNING,
			Detail: "no subscription configured",
		}
	}
	switch {
	case sub.GetHwid().GetHwidMaxDevicesReached():
		return StepOutcome{
			Status:     enginev1.StepStatus_STEP_STATUS_FAILED,
			Detail:     "subscription HWID device limit reached",
			ReasonCode: enginev1.ReasonCode_REASON_CODE_HWID_LIMIT,
		}
	case sub.GetIsStub() || sub.GetHwid().GetHwidNotSupported():
		return StepOutcome{
			Status:     enginev1.StepStatus_STEP_STATUS_FAILED,
			Detail:     "subscription returned provider stub",
			ReasonCode: enginev1.ReasonCode_REASON_CODE_SUB_STUB,
		}
	case sub.GetIsExpired():
		return StepOutcome{
			Status:     enginev1.StepStatus_STEP_STATUS_FAILED,
			Detail:     "subscription expired",
			ReasonCode: enginev1.ReasonCode_REASON_CODE_SUB_EXPIRED,
		}
	case sub.GetIsQuotaExceeded():
		return StepOutcome{
			Status:     enginev1.StepStatus_STEP_STATUS_FAILED,
			Detail:     "subscription traffic quota exceeded",
			ReasonCode: enginev1.ReasonCode_REASON_CODE_SUB_QUOTA,
		}
	default:
		return StepOutcome{
			Status: enginev1.StepStatus_STEP_STATUS_PASSED,
			Detail: fmt.Sprintf("subscription active (%d server(s))", len(snap.GetServers())),
		}
	}
}

func (r *Runner) defaultCheckServer(ctx context.Context) StepOutcome {
	if r.cfg.Actor == nil {
		return StepOutcome{
			Status: enginev1.StepStatus_STEP_STATUS_WARNING,
			Detail: "actor unavailable; skipping server check",
		}
	}
	res, err := r.cfg.Actor.ListServers(ctx, &enginev1.ListServersRequest{})
	if err != nil {
		return StepOutcome{
			Status:     enginev1.StepStatus_STEP_STATUS_FAILED,
			Detail:     fmt.Sprintf("list servers failed: %v", err),
			ReasonCode: enginev1.ReasonCode_REASON_CODE_SUB_FETCH_FAIL,
		}
	}
	if len(res.GetServers()) == 0 {
		return StepOutcome{
			Status: enginev1.StepStatus_STEP_STATUS_WARNING,
			Detail: "no servers available in subscription",
		}
	}
	activeID := res.GetActiveEntryId()
	if activeID == "" {
		activeID = res.GetServers()[0].GetEntryId()
	}
	return StepOutcome{
		Status: enginev1.StepStatus_STEP_STATUS_PASSED,
		Detail: fmt.Sprintf("%d server(s) available (target=%s)", len(res.GetServers()), activeID),
	}
}

func (r *Runner) defaultCheckTunnel(ctx context.Context) StepOutcome {
	st := RunSelfTest(ctx, SelfTestConfig{
		XrayBinPath:   r.cfg.XrayBinPath,
		WintunDLLPath: r.cfg.WintunPath,
		Adapter:       r.cfg.Adapter,
	})
	if !st.WintunDLLOK {
		return StepOutcome{
			Status:     enginev1.StepStatus_STEP_STATUS_FAILED,
			Detail:     st.WintunDLLError,
			ReasonCode: enginev1.ReasonCode_REASON_CODE_WINTUN_MISSING,
		}
	}
	if !st.XrayBinaryOK {
		return StepOutcome{
			Status:     enginev1.StepStatus_STEP_STATUS_FAILED,
			Detail:     st.XrayBinaryError,
			ReasonCode: enginev1.ReasonCode_REASON_CODE_CORE_CRASH,
		}
	}
	if !st.LoopbackPortsOK {
		return StepOutcome{
			Status:     enginev1.StepStatus_STEP_STATUS_FAILED,
			Detail:     st.LoopbackError,
			ReasonCode: enginev1.ReasonCode_REASON_CODE_TUN_FAIL,
		}
	}
	if r.cfg.Actor != nil {
		if status, err := r.cfg.Actor.Status(ctx); err == nil {
			if status.GetState() == enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED {
				return StepOutcome{
					Status: enginev1.StepStatus_STEP_STATUS_PASSED,
					Detail: "tunnel connected and verified; self-test passed",
				}
			}
			return StepOutcome{
				Status: enginev1.StepStatus_STEP_STATUS_PASSED,
				Detail: fmt.Sprintf("core readiness verified (state=%s)", status.GetState().String()),
			}
		}
	}
	return StepOutcome{
		Status: enginev1.StepStatus_STEP_STATUS_PASSED,
		Detail: "xray.exe, wintun.dll, and loopback ports verified",
	}
}

func (r *Runner) defaultCheckLeaks(ctx context.Context) StepOutcome {
	if r.cfg.Actor == nil {
		return StepOutcome{
			Status: enginev1.StepStatus_STEP_STATUS_WARNING,
			Detail: "actor unavailable; skipping leak posture check",
		}
	}
	settings, err := r.cfg.Actor.GetSettings(ctx)
	if err != nil {
		return StepOutcome{
			Status: enginev1.StepStatus_STEP_STATUS_WARNING,
			Detail: fmt.Sprintf("unable to read settings: %v", err),
		}
	}
	status, _ := r.cfg.Actor.Status(ctx)
	ipv6Policy := settings.GetIpv6Policy()
	if ipv6Policy == enginev1.Ipv6Policy_IPV6_POLICY_DIRECT {
		return StepOutcome{
			Status: enginev1.StepStatus_STEP_STATUS_WARNING,
			Detail: "IPv6 policy is set to DIRECT; IPv6 traffic bypasses tunnel",
		}
	}
	if status != nil && status.GetExitIp() != "" {
		return StepOutcome{
			Status: enginev1.StepStatus_STEP_STATUS_PASSED,
			Detail: fmt.Sprintf("exit geolocation=%s (%s), ipv6_policy=%s", status.GetExitIp(), status.GetExitCountryCode(), ipv6Policy.String()),
		}
	}
	return StepOutcome{
		Status: enginev1.StepStatus_STEP_STATUS_PASSED,
		Detail: fmt.Sprintf("leak protection configured (ipv6_policy=%s)", ipv6Policy.String()),
	}
}

// ExportedTimings exposes all 6 TDD v3.5 Section 8.1 session phase timing markers
// without omitempty so every marker key is always present in ExportDiagnostics output.
type ExportedTimings struct {
	TUIFirstFrame      string `json:"t_ui_first_frame"`
	TCoreSpawn         string `json:"t_core_spawn"`
	TCoreReady         string `json:"t_core_ready"`
	TFirstByte         string `json:"t_first_byte"`
	TVerified          string `json:"t_verified"`
	TSwitchDone        string `json:"t_switch_done"`
	CoreSpawnToReadyMs int64  `json:"core_spawn_to_ready_ms"`
	SpawnToFirstByteMs int64  `json:"spawn_to_first_byte_ms"`
	SpawnToVerifiedMs  int64  `json:"spawn_to_verified_ms"`
}

type exportedBundle struct {
	SchemaVersion  int             `json:"schema_version"`
	GeneratedAt    string          `json:"generated_at"`
	SecretsMasked  bool            `json:"secrets_masked"`
	SessionTimings ExportedTimings `json:"session_timings"`
	Snapshot       json.RawMessage `json:"snapshot,omitempty"`
	SelfTest       SelfTestReport  `json:"self_test"`
	Diagnostics    []StepOutcome   `json:"diagnostics_steps,omitempty"`
	Logs           []string        `json:"logs,omitempty"`
}

// ExportDiagnostics builds a secret-masked diagnostics bundle containing the protojson
// snapshot, all 6 SessionTiming markers, self-test report, recent diagnostics, and optional
// logs, verifies zero secret leaks, and writes it to ExportDir.
func (r *Runner) ExportDiagnostics(ctx context.Context, req *enginev1.ExportDiagnosticsRequest) (*enginev1.ExportDiagnosticsResponse, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	now := r.cfg.Now()
	extraSecrets := r.collectRedactionSecrets(ctx)

	var snapshotRaw json.RawMessage
	var timings orchestrator.SessionTiming
	if r.cfg.Actor != nil {
		if snap, err := r.cfg.Actor.Snapshot(ctx, &enginev1.GetSnapshotRequest{
			IncludeServers:  true,
			IncludeTimeline: true,
		}); err == nil && snap != nil {
			if marshaled, mErr := (protojson.MarshalOptions{UseProtoNames: true}).Marshal(snap); mErr == nil {
				maskedSnap := MaskSecrets(string(marshaled), extraSecrets...)
				snapshotRaw = json.RawMessage(maskedSnap)
			}
		}
		if t, err := r.cfg.Actor.SessionTimings(ctx); err == nil {
			timings = t
		}
	}

	selfTest := RunSelfTest(ctx, SelfTestConfig{
		XrayBinPath:   r.cfg.XrayBinPath,
		WintunDLLPath: r.cfg.WintunPath,
		Adapter:       r.cfg.Adapter,
	})

	r.mu.Lock()
	lastSteps := append([]StepOutcome(nil), r.lastResults...)
	r.mu.Unlock()
	for i := range lastSteps {
		lastSteps[i].Detail = MaskSecrets(lastSteps[i].Detail, extraSecrets...)
	}

	var maskedLogs []string
	if req != nil && req.GetIncludeLogs() {
		rawLines := r.gatherRawLogs()
		maskedLogs = make([]string, 0, len(rawLines))
		for _, line := range rawLines {
			maskedLogs = append(maskedLogs, MaskSecrets(line, extraSecrets...))
		}
	}

	bundle := exportedBundle{
		SchemaVersion:  1,
		GeneratedAt:    now.UTC().Format(time.RFC3339Nano),
		SecretsMasked:  true,
		SessionTimings: formatTimings(timings),
		Snapshot:       snapshotRaw,
		SelfTest:       selfTest,
		Diagnostics:    lastSteps,
		Logs:           maskedLogs,
	}

	encoded, err := json.MarshalIndent(bundle, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("diag: marshal export bundle: %w", err)
	}

	finalPayload := MaskSecrets(string(encoded), extraSecrets...)
	if rule, leaked := HasPotentialSecretLeak(finalPayload); leaked {
		return nil, fmt.Errorf("diag: export aborted due to unmasked secret pattern (%s)", rule)
	}

	if err := os.MkdirAll(r.cfg.ExportDir, 0o700); err != nil {
		return nil, fmt.Errorf("diag: create export dir: %w", err)
	}
	outPath := filepath.Join(r.cfg.ExportDir, fmt.Sprintf("gungnir-diagnostics-%d.json", now.UnixNano()))
	if err := os.WriteFile(outPath, []byte(finalPayload+"\n"), 0o600); err != nil {
		return nil, fmt.Errorf("diag: write export bundle: %w", err)
	}

	return &enginev1.ExportDiagnosticsResponse{
		OutputPath:    outPath,
		SizeBytes:     uint64(len(finalPayload) + 1),
		SecretsMasked: true,
	}, nil
}

// HandleStartDiagnostics serves the StartDiagnostics Protobuf RPC.
func (r *Runner) HandleStartDiagnostics(ctx context.Context, _ *enginev1.EngineRequest) *enginev1.EngineResponse {
	res, err := r.StartDiagnostics(ctx)
	if err != nil {
		return diagErrorResp(enginev1.ErrorCode_ERROR_CODE_INTERNAL, err.Error())
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_StartDiagnostics{
			StartDiagnostics: res,
		},
	}
}

// HandleCancelStepOperation serves the CancelStepOperation Protobuf RPC.
func (r *Runner) HandleCancelStepOperation(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	res, err := r.CancelStepOperation(ctx, req.GetCancelStepOperation().GetOperationId())
	if err != nil {
		return diagErrorResp(enginev1.ErrorCode_ERROR_CODE_INTERNAL, err.Error())
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_CancelStepOperation{
			CancelStepOperation: res,
		},
	}
}

// HandleExportDiagnostics serves the ExportDiagnostics Protobuf RPC.
func (r *Runner) HandleExportDiagnostics(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	res, err := r.ExportDiagnostics(ctx, req.GetExportDiagnostics())
	if err != nil {
		code := enginev1.ErrorCode_ERROR_CODE_INTERNAL
		if errors.Is(err, context.Canceled) {
			code = enginev1.ErrorCode_ERROR_CODE_CANCELLED
		}
		return diagErrorResp(code, err.Error())
	}
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_ExportDiagnostics{
			ExportDiagnostics: res,
		},
	}
}

func (r *Runner) collectRedactionSecrets(ctx context.Context) []string {
	var secrets []string
	if r.cfg.Store == nil {
		return secrets
	}
	rows, err := r.cfg.Store.DB().QueryContext(ctx, `SELECT url_secret_ref, x_hwid FROM subscriptions`)
	if err == nil {
		defer func() { _ = rows.Close() }()
		for rows.Next() {
			var ref, hwid string
			if scanErr := rows.Scan(&ref, &hwid); scanErr == nil {
				if strings.TrimSpace(hwid) != "" {
					secrets = append(secrets, hwid)
				}
				if r.cfg.Vault != nil && strings.TrimSpace(ref) != "" {
					if rawURL, vErr := r.cfg.Vault.GetSecret(ctx, ref); vErr == nil && len(rawURL) > 0 {
						secrets = append(secrets, string(rawURL))
					}
				}
			}
		}
	}
	return secrets
}

func (r *Runner) gatherRawLogs() []string {
	var lines []string
	if r.cfg.LogBuffer != nil {
		lines = append(lines, r.cfg.LogBuffer.Lines()...)
	}
	workDir := strings.TrimSpace(r.cfg.WorkDir)
	if workDir == "" {
		return lines
	}
	matches, err := filepath.Glob(filepath.Join(workDir, "xray-error-*.log"))
	if err != nil {
		return lines
	}
	for _, p := range matches {
		data, rErr := os.ReadFile(p)
		if rErr != nil {
			continue
		}
		for _, ln := range strings.Split(strings.TrimSpace(string(data)), "\n") {
			if trimmed := strings.TrimSpace(ln); trimmed != "" {
				lines = append(lines, fmt.Sprintf("[%s] %s", filepath.Base(p), trimmed))
			}
		}
	}
	return lines
}

func formatTimings(t orchestrator.SessionTiming) ExportedTimings {
	out := ExportedTimings{
		TUIFirstFrame: formatTimeMarker(t.TUIFirstFrame),
		TCoreSpawn:    formatTimeMarker(t.TCoreSpawn),
		TCoreReady:    formatTimeMarker(t.TCoreReady),
		TFirstByte:    formatTimeMarker(t.TFirstByte),
		TVerified:     formatTimeMarker(t.TVerified),
		TSwitchDone:   formatTimeMarker(t.TSwitchDone),
	}
	if !t.TCoreSpawn.IsZero() && !t.TCoreReady.IsZero() {
		out.CoreSpawnToReadyMs = t.TCoreReady.Sub(t.TCoreSpawn).Milliseconds()
	}
	if !t.TCoreSpawn.IsZero() && !t.TFirstByte.IsZero() {
		out.SpawnToFirstByteMs = t.TFirstByte.Sub(t.TCoreSpawn).Milliseconds()
	}
	if !t.TCoreSpawn.IsZero() && !t.TVerified.IsZero() {
		out.SpawnToVerifiedMs = t.TVerified.Sub(t.TCoreSpawn).Milliseconds()
	}
	return out
}

func formatTimeMarker(ts time.Time) string {
	if ts.IsZero() {
		return ""
	}
	return ts.UTC().Format(time.RFC3339Nano)
}

func diagErrorResp(code enginev1.ErrorCode, msg string) *enginev1.EngineResponse {
	return &enginev1.EngineResponse{
		Result: &enginev1.EngineResponse_Error{
			Error: &enginev1.RpcError{
				Code:    code,
				Message: msg,
			},
		},
	}
}
