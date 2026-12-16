package watchdog

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
)

func TestWatchdog_RuntimeStatus(t *testing.T) {
	tests := []struct {
		name           string
		setupFile      func(t *testing.T, dir string) string
		profile        enginev1.WatchdogPowerProfile
		wantProfile    enginev1.WatchdogPowerProfile
		wantSource     ThresholdsSource
		wantErrNonZero bool
	}{
		{
			name:        "auto_profile_without_thresholds_path_uses_builtin_normal",
			profile:     enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_AUTO,
			wantProfile: enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL,
			wantSource:  ThresholdsSourceBuiltin,
		},
		{
			name: "missing_thresholds_file_falls_back_to_builtin",
			setupFile: func(_ *testing.T, dir string) string {
				return filepath.Join(dir, DefaultThresholdsFileName)
			},
			profile:     enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO,
			wantProfile: enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO,
			wantSource:  ThresholdsSourceBuiltin,
		},
		{
			name: "valid_thresholds_file_reports_thresholds_source",
			setupFile: func(t *testing.T, dir string) string {
				t.Helper()
				p := filepath.Join(dir, DefaultThresholdsFileName)
				if err := os.WriteFile(p, []byte(`{"normal":{"poll_interval_ms":1000}}`), 0o600); err != nil {
					t.Fatalf("write thresholds.json: %v", err)
				}
				return p
			},
			profile:     enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL,
			wantProfile: enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL,
			wantSource:  ThresholdsSourceFile,
		},
		{
			name: "invalid_thresholds_file_reports_error_source_without_leaking_dir_path",
			setupFile: func(t *testing.T, dir string) string {
				t.Helper()
				p := filepath.Join(dir, DefaultThresholdsFileName)
				if err := os.WriteFile(p, []byte(`{"normal":{"poll_interval_ms":1}}`), 0o600); err != nil {
					t.Fatalf("write invalid thresholds.json: %v", err)
				}
				return p
			},
			profile:        enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO,
			wantProfile:    enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO,
			wantSource:     ThresholdsSourceError,
			wantErrNonZero: true,
		},
		{
			name: "directory_as_thresholds_path_sanitizes_os_path",
			setupFile: func(t *testing.T, dir string) string {
				t.Helper()
				p := filepath.Join(dir, DefaultThresholdsFileName)
				if err := os.Mkdir(p, 0o700); err != nil {
					t.Fatalf("mkdir thresholds.json: %v", err)
				}
				return p
			},
			profile:        enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL,
			wantProfile:    enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL,
			wantSource:     ThresholdsSourceError,
			wantErrNonZero: true,
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			var thPath string
			if tc.setupFile != nil {
				thPath = tc.setupFile(t, dir)
			}

			wd := New(Config{
				Clock:          NewSyntheticClock(time.Time{}),
				ThresholdsPath: thPath,
			})
			defer func() { _ = wd.Close() }()

			if rt := wd.RuntimeStatus(); rt.Active || rt.ThresholdsSource != ThresholdsSourceUnspecified || rt.EffectiveProfile != enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_UNSPECIFIED {
				t.Fatalf("expected inactive empty RuntimeStatus before StartSession, got %+v", rt)
			}

			if err := wd.StartSession(context.Background(), SessionConfig{
				EntryID:     "entry-1",
				OutboundTag: "proxy-1",
				Ports:       patcher.AllocatedPorts{ProbePort: 18080},
				Profile:     tc.profile,
				DisableLoop: true,
			}); err != nil {
				t.Fatalf("StartSession: %v", err)
			}

			rt := wd.RuntimeStatus()
			if !rt.Active {
				t.Fatal("expected Active=true after StartSession")
			}
			if rt.EffectiveProfile != tc.wantProfile {
				t.Fatalf("EffectiveProfile=%v, want %v", rt.EffectiveProfile, tc.wantProfile)
			}
			if rt.ThresholdsSource != tc.wantSource {
				t.Fatalf("ThresholdsSource=%v, want %v", rt.ThresholdsSource, tc.wantSource)
			}
			if tc.wantErrNonZero {
				if rt.ThresholdsError == "" {
					t.Fatal("expected non-empty ThresholdsError")
				}
				if strings.Contains(rt.ThresholdsError, dir) {
					t.Fatalf("ThresholdsError leaked temp dir path %q: %q", dir, rt.ThresholdsError)
				}
			} else if rt.ThresholdsError != "" {
				t.Fatalf("expected empty ThresholdsError, got %q", rt.ThresholdsError)
			}

			wd.StopSession()
			if after := wd.RuntimeStatus(); after.Active || after.ThresholdsSource != ThresholdsSourceUnspecified || after.ThresholdsError != "" {
				t.Fatalf("expected clean RuntimeStatus after StopSession, got %+v", after)
			}
		})
	}
}
