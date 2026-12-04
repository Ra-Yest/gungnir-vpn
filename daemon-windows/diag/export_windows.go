//go:build windows

package diag

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strings"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
	"google.golang.org/protobuf/encoding/protojson"
)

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

// HandleExportDiagnostics serves the ExportDiagnostics Protobuf RPC.
func (r *Runner) HandleExportDiagnostics(ctx context.Context, req *enginev1.EngineRequest) *enginev1.EngineResponse {
	res, err := r.ExportDiagnostics(ctx, req.GetExportDiagnostics())
	if err != nil {
		log.Printf("diag: export failed: %v", err)
		code := enginev1.ErrorCode_ERROR_CODE_INTERNAL
		if errors.Is(err, context.Canceled) {
			code = enginev1.ErrorCode_ERROR_CODE_CANCELLED
		}
		return rpc.ErrorResponse(code, err.Error(), enginev1.ReasonCode_REASON_CODE_UNSPECIFIED)
	}
	log.Printf("diag: export written path=%s size=%dB", res.GetOutputPath(), res.GetSizeBytes())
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

	// Collect secret_ref and x_hwid values first and close rows BEFORE calling
	// Vault.GetSecret, because Store opens SQLite with SetMaxOpenConns(1).
	// Querying Vault while rows is still open deadlocks database/sql.
	var refs []string
	rows, err := r.cfg.Store.DB().QueryContext(ctx, `SELECT url_secret_ref, x_hwid FROM subscriptions`)
	if err == nil {
		for rows.Next() {
			var ref, hwid string
			if scanErr := rows.Scan(&ref, &hwid); scanErr == nil {
				if strings.TrimSpace(hwid) != "" {
					secrets = append(secrets, hwid)
				}
				if strings.TrimSpace(ref) != "" {
					refs = append(refs, ref)
				}
			}
		}
		_ = rows.Close()
	}

	if r.cfg.Vault != nil {
		for _, ref := range refs {
			if rawURL, vErr := r.cfg.Vault.GetSecret(ctx, ref); vErr == nil && len(rawURL) > 0 {
				secrets = append(secrets, string(rawURL))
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
	if logPath := strings.TrimSpace(r.cfg.LogFilePath); logPath != "" && len(lines) == 0 {
		if data, err := os.ReadFile(logPath); err == nil {
			rawLines := strings.Split(strings.TrimSpace(string(data)), "\n")
			if len(rawLines) > defaultLogRingCap {
				rawLines = rawLines[len(rawLines)-defaultLogRingCap:]
			}
			for _, ln := range rawLines {
				if trimmed := strings.TrimSpace(ln); trimmed != "" {
					lines = append(lines, trimmed)
				}
			}
		}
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
