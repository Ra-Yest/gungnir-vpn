//go:build windows

package runner

import (
	"context"
	"net/http"
	"os"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
)

// TestHelperEarlyCrashProcess acts as a fake xray.exe that immediately writes
// a diagnostic error to -error-file and exits non-zero during startup.
func TestHelperEarlyCrashProcess(t *testing.T) {
	if os.Getenv("GO_WANT_EARLY_CRASH_HELPER") != "1" {
		return
	}
	var errFile string
	for i := 0; i < len(os.Args); i++ {
		if os.Args[i] == "--" && i+2 < len(os.Args) {
			errFile = os.Args[i+2]
			break
		}
	}
	msg := os.Getenv("EARLY_CRASH_MESSAGE")
	if errFile != "" && msg != "" {
		_ = os.WriteFile(errFile, []byte(msg), 0o600)
	}
	os.Exit(2)
}

func TestActorWithProcRunnerEarlyCrashReachesFaultWithErrorFileReasonCode(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatalf("os.Executable: %v", err)
	}

	cases := []struct {
		name       string
		errFileMsg string
		wantReason enginev1.ReasonCode
	}{
		{
			name:       "WintunMissing",
			errFileMsg: "failed to load wintun.dll: module not found",
			wantReason: enginev1.ReasonCode_REASON_CODE_WINTUN_MISSING,
		},
		{
			name:       "ConfigInvalid",
			errFileMsg: "failed to load config: invalid json syntax",
			wantReason: enginev1.ReasonCode_REASON_CODE_CONFIG_INVALID,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			st, err := store.Open(ctx, ":memory:")
			if err != nil {
				t.Fatalf("store.Open: %v", err)
			}
			defer func() { _ = st.Close() }()

			ss, err := store.NewSubscriptionStore(st)
			if err != nil {
				t.Fatalf("NewSubscriptionStore: %v", err)
			}

			adapter := libxray.NewFakeAdapter()
			const srvJSON = `{"remarks":"DE #1","outbounds":[{"tag":"proxy-de","protocol":"vless","settings":{"vnext":[{"address":"de.example.invalid","port":443,"users":[{"id":"00000000-0000-4000-8000-000000000002"}]}]}}]}`
			parsed, err := subscription.NewParser(adapter).Parse(ctx, subscription.ParseInput{
				SubscriptionID:        "sub-early-crash",
				StatusCode:            200,
				Headers:               http.Header{"Profile-Title": {"EarlyCrashTest"}},
				Body:                  []byte("[" + srvJSON + "]"),
				FallbackServerNowUnix: 1795608000,
			})
			if err != nil {
				t.Fatalf("Parse: %v", err)
			}
			if err := ss.SaveSubscription(ctx, store.StoredSubscription{
				ID:           "sub-early-crash",
				URLSecretRef: "sub:sub-early-crash",
				XHWID:        "WIN-11223344-5566=7788-ABCDEF12",
			}, parsed); err != nil {
				t.Fatalf("SaveSubscription: %v", err)
			}
			entryID := parsed.Entries[0].EntryID

			pr := NewProcRunner(ProcRunnerConfig{
				ExecutablePath:     exe,
				WorkDir:            t.TempDir(),
				StopTimeout:        3 * time.Second,
				StartupGracePeriod: 3 * time.Second,
				ArgsBuilder: func(cfg orchestrator.CoreStartConfig, configPath, errorFilePath string) []string {
					_ = BuildXrayArgs(cfg, configPath, errorFilePath)
					return []string{"-test.run=^TestHelperEarlyCrashProcess$", "--", configPath, errorFilePath}
				},
			})

			// Inject helper env vars via a thin CoreRunner wrapper around ProcRunner.
			envRunner := &envInjectingRunner{
				inner: pr,
				env: map[string]string{
					"GO_WANT_EARLY_CRASH_HELPER": "1",
					"EARLY_CRASH_MESSAGE":        tc.errFileMsg,
				},
			}

			timers := orchestrator.DefaultTimers()
			timers.ConsecutiveStartFailuresForFault = 3

			actor, err := orchestrator.NewActor(
				orchestrator.WithStore(st),
				orchestrator.WithSubscriptionStore(ss),
				orchestrator.WithLibXray(adapter),
				orchestrator.WithCoreRunner(envRunner),
				orchestrator.WithTimers(timers),
			)
			if err != nil {
				t.Fatalf("NewActor: %v", err)
			}
			defer func() { _ = actor.Close() }()

			connCtx, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()

			_, _ = actor.Connect(connCtx, &enginev1.ConnectRequest{
				Mode:    enginev1.ConnectionMode_CONNECTION_MODE_VPN,
				EntryId: entryID,
			})

			deadline := time.Now().Add(12 * time.Second)
			var finalStatus *enginev1.EngineStatus
			for time.Now().Before(deadline) {
				finalStatus, err = actor.Status(ctx)
				if err == nil && finalStatus.GetState() == enginev1.ConnectionState_CONNECTION_STATE_FAULT {
					break
				}
				time.Sleep(20 * time.Millisecond)
			}
			if finalStatus == nil || finalStatus.GetState() != enginev1.ConnectionState_CONNECTION_STATE_FAULT {
				t.Fatalf("expected CONNECTION_STATE_FAULT (TR-21), got %+v", finalStatus)
			}
			if finalStatus.GetReasonCode() != tc.wantReason {
				t.Fatalf("expected Fault ReasonCode %v from -error-file, got %v (detail=%q)",
					tc.wantReason, finalStatus.GetReasonCode(), finalStatus.GetDetail())
			}

			entries, err := actor.Timeline(ctx, 20, 0)
			if err != nil {
				t.Fatalf("Timeline: %v", err)
			}
			var foundTR21 bool
			for _, e := range entries {
				if e.GetTransitionId() == "TR-21" &&
					e.GetFromState() == enginev1.ConnectionState_CONNECTION_STATE_STARTING &&
					e.GetToState() == enginev1.ConnectionState_CONNECTION_STATE_FAULT &&
					e.GetReasonCode() == tc.wantReason {
					foundTR21 = true
					break
				}
			}
			if !foundTR21 {
				t.Fatalf("expected TR-21 Starting->Fault with reason %v in timeline, got %+v", tc.wantReason, entries)
			}
		})
	}
}

type envInjectingRunner struct {
	inner orchestrator.CoreRunner
	env   map[string]string
}

func (r *envInjectingRunner) Start(ctx context.Context, cfg orchestrator.CoreStartConfig) error {
	merged := make(map[string]string, len(cfg.Env)+len(r.env))
	for k, v := range cfg.Env {
		merged[k] = v
	}
	for k, v := range r.env {
		merged[k] = v
	}
	cfg.Env = merged
	return r.inner.Start(ctx, cfg)
}

func (r *envInjectingRunner) Stop(ctx context.Context) error {
	return r.inner.Stop(ctx)
}

func (r *envInjectingRunner) IsRunning() bool {
	return r.inner.IsRunning()
}

func (r *envInjectingRunner) Exited() <-chan orchestrator.CoreExitInfo {
	return r.inner.Exited()
}
