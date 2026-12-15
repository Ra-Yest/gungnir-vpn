package watchdog

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
)

func TestParseThresholdsJSON_PartialAndFull(t *testing.T) {
	t.Run("empty_object_uses_defaults", func(t *testing.T) {
		got, err := ParseThresholdsJSON([]byte(`{}`))
		if err != nil {
			t.Fatalf("ParseThresholdsJSON({}): %v", err)
		}
		want := DefaultThresholdsConfig()
		if got != want {
			t.Fatalf("got %+v, want %+v", got, want)
		}
	})

	t.Run("partial_normal_and_partial_eco", func(t *testing.T) {
		raw := []byte(`{
			"normal": {
				"poll_interval_ms": 500,
				"no_downlink_window_ms": 4000,
				"confirmations_required": 1,
				"canary_interval_ms": 20000
			},
			"eco": {
				"canary_interval_ms": 90000,
				"stall_min_bytes": 10240,
				"stall_max_bytes": 24576
			}
		}`)
		got, err := ParseThresholdsJSON(raw)
		if err != nil {
			t.Fatalf("ParseThresholdsJSON partial: %v", err)
		}
		if got.Normal.PollInterval != 500*time.Millisecond {
			t.Fatalf("normal poll_interval: got %s, want 500ms", got.Normal.PollInterval)
		}
		if got.Normal.NoDownlinkWindow != 4*time.Second {
			t.Fatalf("normal no_downlink_window: got %s, want 4s", got.Normal.NoDownlinkWindow)
		}
		if got.Normal.ConfirmationsRequired != 1 {
			t.Fatalf("normal confirmations_required: got %d, want 1", got.Normal.ConfirmationsRequired)
		}
		if got.Normal.CanaryInterval != 20*time.Second {
			t.Fatalf("normal canary_interval: got %s, want 20s", got.Normal.CanaryInterval)
		}
		// Unspecified normal fields stay at defaults.
		if got.Normal.MinUplinkBytes != DefaultMinUplinkBytes || got.Normal.SoftStartWindow != DefaultSoftStartWindow {
			t.Fatalf("unexpected normal defaults drift: %+v", got.Normal)
		}

		// Eco keeps its own defaults except overridden fields.
		if got.Eco.PollInterval != defaultPollIntervalEco {
			t.Fatalf("eco poll_interval: got %s, want %s", got.Eco.PollInterval, defaultPollIntervalEco)
		}
		if got.Eco.CanaryInterval != 90*time.Second || got.Eco.StallMinBytes != 10240 || got.Eco.StallMaxBytes != 24576 {
			t.Fatalf("unexpected eco partial values: %+v", got.Eco)
		}
	})
}

func TestParseThresholdsJSON_StrictValidationRejectsInvalidInputs(t *testing.T) {
	cases := []struct {
		name string
		raw  string
	}{
		{"empty_string", ""},
		{"whitespace_only", "   \n\t "},
		{"top_level_null", "null"},
		{"top_level_array", "[]"},
		{"top_level_number", "123"},
		{"trailing_garbage", "{} trailing"},
		{"second_json_value", "{}{}"},
		{"profile_null", `{"normal": null}`},
		{"profile_array", `{"eco": []}`},
		{"unknown_top_level_key", `{"turbo": {}}`},
		{"duplicate_top_level_key", `{"normal": {}, "normal": {}}`},
		{"unknown_profile_field", `{"normal": {"bogus_ms": 1000}}`},
		{"duplicate_profile_field", `{"normal": {"poll_interval_ms": 500, "poll_interval_ms": 600}}`},
		{"type_string", `{"normal": {"poll_interval_ms": "1000"}}`},
		{"type_float_fraction", `{"normal": {"poll_interval_ms": 1000.5}}`},
		{"type_float_whole", `{"normal": {"poll_interval_ms": 1000.0}}`},
		{"type_scientific", `{"normal": {"poll_interval_ms": 1e3}}`},
		{"type_bool", `{"normal": {"poll_interval_ms": true}}`},
		{"type_null", `{"normal": {"poll_interval_ms": null}}`},
		{"type_object", `{"normal": {"poll_interval_ms": {}}}`},
		{"range_poll_too_low", `{"normal": {"poll_interval_ms": 50}}`},
		{"range_poll_too_high", `{"normal": {"poll_interval_ms": 70000}}`},
		{"range_no_downlink_too_low", `{"normal": {"no_downlink_window_ms": 500}}`},
		{"range_no_downlink_too_high", `{"normal": {"no_downlink_window_ms": 130000}}`},
		{"range_soft_start_window_too_low", `{"normal": {"soft_start_window_ms": 500}}`},
		{"range_soft_start_window_too_high", `{"normal": {"soft_start_window_ms": 200000}}`},
		{"range_min_uplink_zero", `{"normal": {"min_uplink_bytes": 0}}`},
		{"range_min_uplink_negative", `{"normal": {"min_uplink_bytes": -10}}`},
		{"range_min_uplink_too_high", `{"normal": {"min_uplink_bytes": 20000000}}`},
		{"range_stall_min_zero", `{"normal": {"stall_min_bytes": 0}}`},
		{"range_stall_max_too_high", `{"normal": {"stall_max_bytes": 2000000}}`},
		{"range_stall_epoch_too_low", `{"normal": {"stall_max_epoch_age_ms": 500}}`},
		{"range_stall_epoch_too_high", `{"normal": {"stall_max_epoch_age_ms": 700000}}`},
		{"range_confirmations_zero", `{"normal": {"confirmations_required": 0}}`},
		{"range_confirmations_too_high", `{"normal": {"confirmations_required": 21}}`},
		{"range_soft_start_confirmations_too_high", `{"normal": {"soft_start_confirmations": 21}}`},
		{"range_canary_too_low", `{"normal": {"canary_interval_ms": 4000}}`},
		{"range_canary_too_high", `{"normal": {"canary_interval_ms": 700000}}`},
		{"range_net_changed_too_low", `{"normal": {"net_changed_soft_start_ms": 500}}`},
		{"range_net_changed_too_high", `{"normal": {"net_changed_soft_start_ms": 200000}}`},
		{"rel_stall_min_gt_max", `{"normal": {"stall_min_bytes": 25000}}`},
		{"rel_soft_start_window_lt_no_downlink", `{"normal": {"no_downlink_window_ms": 20000}}`},
		{"rel_soft_start_conf_lt_conf", `{"normal": {"confirmations_required": 4}}`},
		{"rel_stall_epoch_le_no_downlink", `{"normal": {"no_downlink_window_ms": 60000, "soft_start_window_ms": 60000, "net_changed_soft_start_ms": 60000, "stall_max_epoch_age_ms": 60000}}`},
		{"rel_no_downlink_lt_poll", `{"eco": {"poll_interval_ms": 10000}}`},
		{"rel_canary_le_poll", `{"eco": {"poll_interval_ms": 5000, "canary_interval_ms": 5000}}`},
		{"rel_net_changed_lt_soft_start_window", `{"normal": {"net_changed_soft_start_ms": 10000}}`},
		{"valid_normal_invalid_eco_rejects_whole", `{"normal": {"no_downlink_window_ms": 3000}, "eco": {"confirmations_required": 99}}`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseThresholdsJSON([]byte(tc.raw)); err == nil {
				t.Fatalf("expected error for %s (%s), got nil", tc.name, tc.raw)
			}
		})
	}
}

func TestLoadThresholdsFile_SizeLimitMissingAndDir(t *testing.T) {
	dir := t.TempDir()

	if _, err := LoadThresholdsFile(filepath.Join(dir, "missing.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected os.ErrNotExist for missing file, got %v", err)
	}
	if _, err := LoadThresholdsFile(dir); err == nil {
		t.Fatal("expected error when thresholds path is a directory")
	}

	exactPath := filepath.Join(dir, "exact.json")
	exactPayload := append([]byte("{}"), bytes.Repeat([]byte(" "), MaxThresholdsFileBytes-2)...)
	if err := os.WriteFile(exactPath, exactPayload, 0o600); err != nil {
		t.Fatalf("write exact-limit file: %v", err)
	}
	if _, err := LoadThresholdsFile(exactPath); err != nil {
		t.Fatalf("expected file of exactly MaxThresholdsFileBytes (%d) to load, got %v", MaxThresholdsFileBytes, err)
	}
	if _, err := ParseThresholdsJSON(exactPayload); err != nil {
		t.Fatalf("expected payload of exactly MaxThresholdsFileBytes (%d) to parse, got %v", MaxThresholdsFileBytes, err)
	}

	overByOnePath := filepath.Join(dir, "over_by_one.json")
	overByOnePayload := append([]byte("{}"), bytes.Repeat([]byte(" "), MaxThresholdsFileBytes-1)...)
	if err := os.WriteFile(overByOnePath, overByOnePayload, 0o600); err != nil {
		t.Fatalf("write over-by-one file: %v", err)
	}
	if _, err := LoadThresholdsFile(overByOnePath); err == nil {
		t.Fatal("expected error for thresholds file of MaxThresholdsFileBytes+1")
	}
	if _, err := ParseThresholdsJSON(overByOnePayload); err == nil {
		t.Fatal("expected error for thresholds payload of MaxThresholdsFileBytes+1")
	}

	bigPath := filepath.Join(dir, "big.json")
	padding := bytes.Repeat([]byte(" "), MaxThresholdsFileBytes)
	bigPayload := append([]byte("{}"), padding...)
	if err := os.WriteFile(bigPath, bigPayload, 0o600); err != nil {
		t.Fatalf("write oversized file: %v", err)
	}
	if _, err := LoadThresholdsFile(bigPath); err == nil {
		t.Fatal("expected error for thresholds file exceeding MaxThresholdsFileBytes")
	}
}

func TestWatchdog_ExternalThresholdsBehavior_NormalAndEcoAndReload(t *testing.T) {
	dir := t.TempDir()
	thPath := filepath.Join(dir, DefaultThresholdsFileName)

	// Custom thresholds:
	// - normal: 3s no_downlink_window, 200B min_uplink, 10KB..12KB stall, 15s max epoch age, 1 confirmation, 10s canary.
	// - eco: 5s no_downlink_window, 3 confirmations, 15s canary, 12s soft_start_window, 4 soft_start_confirmations, 20s net_changed_soft_start.
	initialJSON := `{
		"normal": {
			"poll_interval_ms": 200,
			"no_downlink_window_ms": 3000,
			"soft_start_window_ms": 6000,
			"min_uplink_bytes": 200,
			"stall_min_bytes": 10240,
			"stall_max_bytes": 12288,
			"stall_max_epoch_age_ms": 15000,
			"confirmations_required": 1,
			"soft_start_confirmations": 2,
			"canary_interval_ms": 10000,
			"net_changed_soft_start_ms": 10000
		},
		"eco": {
			"poll_interval_ms": 400,
			"no_downlink_window_ms": 5000,
			"soft_start_window_ms": 12000,
			"min_uplink_bytes": 500,
			"confirmations_required": 3,
			"soft_start_confirmations": 4,
			"canary_interval_ms": 15000,
			"net_changed_soft_start_ms": 20000
		}
	}`
	if err := os.WriteFile(thPath, []byte(initialJSON), 0o600); err != nil {
		t.Fatalf("write thresholds.json: %v", err)
	}

	clk := NewSyntheticClock(time.Time{})
	var headCalls atomic.Int32
	wd := New(Config{
		Clock:          clk,
		ThresholdsPath: thPath,
		Prober: &stubProber{
			headFn: func(_ context.Context, _ ProbeEndpoint, _ string) error {
				headCalls.Add(1)
				return errors.New("head failed")
			},
		},
		DirectProber: DirectProberFunc(func(context.Context) (bool, error) {
			return true, nil
		}),
	})
	defer func() { _ = wd.Close() }()

	// 1. Normal profile (including AUTO mapping to normal):
	//    11 KiB downlink falls inside custom [10 KiB, 12 KiB], 250 B > 200 B min_uplink,
	//    3s window triggers on 1 confirmation -> NODE_STALL_16KB at t=4s!
	stats := &fakeStatsSource{}
	if err := wd.StartSession(context.Background(), SessionConfig{
		EntryID:       "entry-normal",
		OutboundTag:   "proxy-1",
		Ports:         patcher.AllocatedPorts{ProbePort: 19201},
		Profile:       enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_AUTO,
		StatsOverride: stats,
		DisableLoop:   true,
	}); err != nil {
		t.Fatalf("StartSession(normal): %v", err)
	}

	stats.set(0, 0)
	if _, err := wd.Step(context.Background()); err != nil {
		t.Fatalf("baseline Step: %v", err)
	}
	clk.Advance(1 * time.Second)
	stats.set(100, 11*1024)
	if dec, err := wd.Step(context.Background()); err != nil || dec.Action != ActionNone {
		t.Fatalf("t=1s expected ActionNone, got %+v err=%v", dec, err)
	}
	clk.Advance(3 * time.Second) // t=4s: 3s window has uplink delta 250 > 200, downlink 11KiB in [10KiB, 12KiB], conf=1
	stats.set(350, 11*1024)
	decStall, err := wd.Step(context.Background())
	if err != nil {
		t.Fatalf("t=4s Step: %v", err)
	}
	if decStall.Action != ActionEmitDegraded || decStall.ReasonCode != enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB {
		t.Fatalf("expected custom NODE_STALL_16KB at 3s window & 1 confirmation, got %+v", decStall)
	}

	// Custom canary_interval_ms=10000ms in normal profile:
	// Reset traffic at t=5s, idle canary must fire at t=15s (not 45s).
	clk.Set(5 * time.Second)
	stats.set(500, 30000)
	if _, err := wd.Step(context.Background()); err != nil {
		t.Fatalf("t=5s Step: %v", err)
	}
	clk.Set(14 * time.Second)
	if dec, _ := wd.Step(context.Background()); dec.Action != ActionNone {
		t.Fatalf("expected no canary at 9s idle, got %+v", dec)
	}
	beforeCanary := headCalls.Load()
	clk.Set(15 * time.Second)
	if _, err := wd.Step(context.Background()); err != nil {
		t.Fatalf("t=15s Step: %v", err)
	}
	if headCalls.Load() != beforeCanary+1 {
		t.Fatalf("expected custom 10s normal canary probe at t=15s, headCalls=%d->%d", beforeCanary, headCalls.Load())
	}

	// 2. Eco profile: 5s no_downlink_window, 3 confirmations, 15s canary, 20s net_changed_soft_start.
	if err := wd.StartSession(context.Background(), SessionConfig{
		EntryID:       "entry-eco",
		OutboundTag:   "proxy-1",
		Ports:         patcher.AllocatedPorts{ProbePort: 19201},
		Profile:       enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO,
		StatsOverride: stats,
		DisableLoop:   true,
	}); err != nil {
		t.Fatalf("StartSession(eco): %v", err)
	}

	baseT := clk.Now()
	stats.set(0, 0)
	_, _ = wd.Step(context.Background())
	clk.Set(baseT + 1*time.Second)
	stats.set(100, 65536)
	_, _ = wd.Step(context.Background())

	// At +4s (3s since t+1s), eco 5s window must NOT trigger yet.
	clk.Set(baseT + 4*time.Second)
	stats.set(1000, 65536)
	beforeProbe := headCalls.Load()
	if dec, _ := wd.Step(context.Background()); dec.Action != ActionNone || headCalls.Load() != beforeProbe {
		t.Fatalf("eco must not probe before 5s window, got %+v", dec)
	}

	// Require 3 confirmations at +6s, +7s, +8s.
	for i, sec := range []time.Duration{6, 7, 8} {
		clk.Set(baseT + sec*time.Second)
		stats.set(uint64(2000+i*1000), 65536)
		dec, err := wd.Step(context.Background())
		if err != nil {
			t.Fatalf("eco step %d: %v", i+1, err)
		}
		if i < 2 {
			if dec.Action != ActionNone || dec.Confirmations != i+1 {
				t.Fatalf("eco step %d expected pending %d/3, got %+v", i+1, i+1, dec)
			}
		} else if dec.Action != ActionEmitDegraded || dec.ReasonCode != enginev1.ReasonCode_REASON_CODE_DEAD_PIPE || dec.Confirmations != 3 {
			t.Fatalf("eco step 3 expected DEAD_PIPE (3/3), got %+v", dec)
		}
	}

	// Verify NotifyNetChanged(0) uses custom eco net_changed_soft_start_ms=20s (not 30s default).
	wd.NotifyNetChanged(0)
	ncAt := clk.Now()
	clk.Set(ncAt + 19*time.Second)
	stats.set(10000, 65536)
	if dec, _ := wd.Step(context.Background()); !dec.InSoftStart {
		t.Fatalf("expected still in custom 20s soft-start at +19s, got %+v", dec)
	}
	clk.Set(ncAt + 20*time.Second)
	stats.set(11000, 65536)
	if dec, _ := wd.Step(context.Background()); dec.InSoftStart {
		t.Fatalf("expected custom 20s soft-start to expire at +20s, got %+v", dec)
	}

	// 3. Edit thresholds.json and verify StartSession re-reads it dynamically.
	updatedJSON := `{
		"normal": {
			"no_downlink_window_ms": 2000,
			"confirmations_required": 1
		}
	}`
	if err := os.WriteFile(thPath, []byte(updatedJSON), 0o600); err != nil {
		t.Fatalf("rewrite thresholds.json: %v", err)
	}
	if err := wd.StartSession(context.Background(), SessionConfig{
		EntryID:       "entry-reloaded",
		OutboundTag:   "proxy-1",
		Ports:         patcher.AllocatedPorts{ProbePort: 19201},
		Profile:       enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL,
		StatsOverride: stats,
		DisableLoop:   true,
	}); err != nil {
		t.Fatalf("StartSession(reloaded): %v", err)
	}
	rBase := clk.Now()
	stats.set(0, 0)
	_, _ = wd.Step(context.Background())
	clk.Set(rBase + 1*time.Second)
	stats.set(100, 65536)
	_, _ = wd.Step(context.Background())
	clk.Set(rBase + 3*time.Second) // 2s window since rBase+1s
	stats.set(3000, 65536)
	decReloaded, err := wd.Step(context.Background())
	if err != nil {
		t.Fatalf("reloaded Step: %v", err)
	}
	if decReloaded.Action != ActionEmitDegraded || decReloaded.ReasonCode != enginev1.ReasonCode_REASON_CODE_DEAD_PIPE {
		t.Fatalf("expected reloaded 2s window + 1 confirmation DEAD_PIPE, got %+v", decReloaded)
	}
}

func TestWatchdog_ExternalThresholds_PollIntervalAndFallbackAndTestOverrides(t *testing.T) {
	t.Run("poll_interval_ms_drives_live_loop", func(t *testing.T) {
		dir := t.TempDir()
		thPath := filepath.Join(dir, DefaultThresholdsFileName)
		if err := os.WriteFile(thPath, []byte(`{"normal":{"poll_interval_ms":100}}`), 0o600); err != nil {
			t.Fatalf("write thresholds.json: %v", err)
		}

		wd := New(Config{
			Clock:          NewRealClock(),
			ThresholdsPath: thPath,
		})
		defer func() { _ = wd.Close() }()

		src := &trackingStatsSource{
			notifyAt: 4,
			notifyCh: make(chan struct{}),
		}
		if err := wd.StartSession(context.Background(), SessionConfig{
			EntryID:       "entry-live-poll",
			OutboundTag:   "proxy",
			Ports:         patcher.AllocatedPorts{ProbePort: 19202},
			Profile:       enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL,
			StatsOverride: src,
		}); err != nil {
			t.Fatalf("StartSession: %v", err)
		}

		// With 100ms poll_interval_ms (vs 1000ms default), 4 polls complete well under 800ms.
		select {
		case <-src.notifyCh:
		case <-time.After(800 * time.Millisecond):
			t.Fatalf("expected >=4 polls under 800ms with poll_interval_ms=100, got %d", src.polls.Load())
		}
	})

	t.Run("invalid_eco_triggers_whole_file_fallback_for_normal", func(t *testing.T) {
		dir := t.TempDir()
		thPath := filepath.Join(dir, DefaultThresholdsFileName)
		// Valid normal (2s window, 1 confirmation) paired with invalid eco -> must fall back completely to 9s/2 confirmations.
		badCombo := `{
			"normal": {"no_downlink_window_ms": 2000, "confirmations_required": 1},
			"eco": {"unknown_field": 123}
		}`
		if err := os.WriteFile(thPath, []byte(badCombo), 0o600); err != nil {
			t.Fatalf("write thresholds.json: %v", err)
		}

		clk := NewSyntheticClock(time.Time{})
		wd := New(Config{
			Clock:          clk,
			ThresholdsPath: thPath,
			Prober:         &stubProber{headFn: func(context.Context, ProbeEndpoint, string) error { return errors.New("head fail") }},
			DirectProber:   DirectProberFunc(func(context.Context) (bool, error) { return true, nil }),
		})
		defer func() { _ = wd.Close() }()

		stats := &fakeStatsSource{}
		if err := wd.StartSession(context.Background(), SessionConfig{
			EntryID:       "entry-fallback",
			OutboundTag:   "proxy",
			Ports:         patcher.AllocatedPorts{ProbePort: 19203},
			Profile:       enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL,
			StatsOverride: stats,
			DisableLoop:   true,
		}); err != nil {
			t.Fatalf("StartSession: %v", err)
		}
		stats.set(0, 0)
		_, _ = wd.Step(context.Background())
		clk.Set(1 * time.Second)
		stats.set(500, 65536)
		_, _ = wd.Step(context.Background())

		// At t=3s (2s after t=1s), fallback default 9s window must NOT trigger.
		clk.Set(3 * time.Second)
		stats.set(5000, 65536)
		if dec, _ := wd.Step(context.Background()); dec.Action != ActionNone {
			t.Fatalf("expected default 9s fallback at t=3s, got %+v", dec)
		}
	})

	t.Run("test_overrides_win_over_thresholds_file", func(t *testing.T) {
		dir := t.TempDir()
		thPath := filepath.Join(dir, DefaultThresholdsFileName)
		if err := os.WriteFile(thPath, []byte(`{
			"normal": {
				"poll_interval_ms": 2000,
				"no_downlink_window_ms": 10000,
				"confirmations_required": 5,
				"soft_start_confirmations": 6
			}
		}`), 0o600); err != nil {
			t.Fatalf("write thresholds.json: %v", err)
		}

		clk := NewSyntheticClock(time.Time{})
		wd := New(Config{
			Clock:          clk,
			ThresholdsPath: thPath,
			PollInterval:   5 * time.Millisecond,
			DetectorConfig: DetectorConfig{
				NoDownlinkWindow:      2 * time.Second,
				ConfirmationsRequired: 1,
			},
			Prober:       &stubProber{headFn: func(context.Context, ProbeEndpoint, string) error { return errors.New("head fail") }},
			DirectProber: DirectProberFunc(func(context.Context) (bool, error) { return true, nil }),
		})
		defer func() { _ = wd.Close() }()

		stats := &fakeStatsSource{}
		if err := wd.StartSession(context.Background(), SessionConfig{
			EntryID:       "entry-override",
			OutboundTag:   "proxy",
			Ports:         patcher.AllocatedPorts{ProbePort: 19204},
			StatsOverride: stats,
			DisableLoop:   true,
		}); err != nil {
			t.Fatalf("StartSession: %v", err)
		}

		stats.set(0, 0)
		_, _ = wd.Step(context.Background())
		clk.Set(1 * time.Second)
		stats.set(100, 65536)
		_, _ = wd.Step(context.Background())

		// Config.DetectorConfig override (2s, 1 confirmation) wins over thresholds.json (10s, 5 confirmations).
		clk.Set(3 * time.Second)
		stats.set(4000, 65536)
		dec, err := wd.Step(context.Background())
		if err != nil {
			t.Fatalf("Step: %v", err)
		}
		if dec.Action != ActionEmitDegraded || dec.ReasonCode != enginev1.ReasonCode_REASON_CODE_DEAD_PIPE {
			t.Fatalf("expected Config.DetectorConfig override to win, got %+v", dec)
		}
	})
}

func TestParseThresholdsJSON_SanitizesErrorsAgainstLogInjection(t *testing.T) {
	const marker = "MARKER_SECRET"
	cases := []struct {
		name           string
		raw            string
		numericMarkers []string
	}{
		{name: "trailing_string_with_escaped_newline", raw: `{}"MARKER_SECRET\nFAKE_LOG_LINE"`},
		{name: "unknown_top_level_key_with_newline", raw: `{"MARKER_SECRET\nFAKE_LOG_LINE": {}}`},
		{name: "unknown_profile_field_with_newline", raw: `{"normal": {"MARKER_SECRET\nFAKE_LOG_LINE": 100}}`},
		{name: "string_value_with_newline", raw: `{"normal": {"poll_interval_ms": "MARKER_SECRET\nFAKE_LOG_LINE"}}`},
		{name: "oversized_integer_token", raw: `{"normal": {"poll_interval_ms": 999999999999999999999999999}}`, numericMarkers: []string{"999999999999999999999999999"}},
		{name: "int64_range_numeric_marker", raw: `{"normal": {"poll_interval_ms": 1234567890123456}}`, numericMarkers: []string{"1234567890123456"}},
		{name: "uint64_range_numeric_marker", raw: `{"normal": {"min_uplink_bytes": 987654321}}`, numericMarkers: []string{"987654321"}},
		{name: "rel_stall_min_gt_max_markers", raw: `{"normal": {"stall_min_bytes": 25432, "stall_max_bytes": 24321}}`, numericMarkers: []string{"25432", "24321"}},
		{name: "rel_no_downlink_lt_poll_markers", raw: `{"normal": {"poll_interval_ms": 15432, "no_downlink_window_ms": 12345}}`, numericMarkers: []string{"15432", "12345"}},
		{name: "rel_soft_start_lt_no_downlink_markers", raw: `{"normal": {"no_downlink_window_ms": 12345, "soft_start_window_ms": 11234}}`, numericMarkers: []string{"12345", "11234"}},
		{name: "rel_soft_start_conf_lt_conf_markers", raw: `{"normal": {"confirmations_required": 17, "soft_start_confirmations": 13}}`, numericMarkers: []string{"17", "13"}},
		{name: "rel_stall_epoch_le_no_downlink_markers", raw: `{"normal": {"no_downlink_window_ms": 12345, "stall_max_epoch_age_ms": 11234}}`, numericMarkers: []string{"12345", "11234"}},
		{name: "rel_stall_epoch_normal_budget_markers", raw: `{"eco": {"poll_interval_ms": 3123, "no_downlink_window_ms": 9123, "confirmations_required": 2, "stall_max_epoch_age_ms": 15123}}`, numericMarkers: []string{"3123", "9123", "15123"}},
		{name: "rel_stall_epoch_soft_budget_markers", raw: `{"normal": {"poll_interval_ms": 2123, "no_downlink_window_ms": 3123, "soft_start_window_ms": 11123, "confirmations_required": 1, "soft_start_confirmations": 3, "stall_max_epoch_age_ms": 18123}}`, numericMarkers: []string{"2123", "3123", "11123", "18123"}},
		{name: "rel_canary_le_poll_markers", raw: `{"normal": {"poll_interval_ms": 15432, "canary_interval_ms": 14321}}`, numericMarkers: []string{"15432", "14321"}},
		{name: "rel_net_changed_lt_soft_start_markers", raw: `{"normal": {"soft_start_window_ms": 23456, "net_changed_soft_start_ms": 22345}}`, numericMarkers: []string{"23456", "22345"}},
		{name: "syntax_error_with_raw_text", raw: `{MARKER_SECRET\nFAKE_LOG_LINE`},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseThresholdsJSON([]byte(tc.raw))
			if err == nil {
				t.Fatalf("expected error for %s, got nil", tc.name)
			}
			msg := err.Error()
			if strings.Contains(msg, marker) || strings.Contains(msg, "FAKE_LOG_LINE") {
				t.Fatalf("error leaked arbitrary input %q: %q", tc.raw, msg)
			}
			for _, num := range tc.numericMarkers {
				if strings.Contains(msg, num) {
					t.Fatalf("error leaked numeric marker %q from %q: %q", num, tc.raw, msg)
				}
			}
			if strings.ContainsAny(msg, "\r\n") {
				t.Fatalf("error contains raw newline/CR: %q", msg)
			}
		})
	}

	t.Run("watchdog_start_session_log_is_single_line_without_marker", func(t *testing.T) {
		logPayloads := []struct {
			name      string
			raw       string
			forbidden []string
		}{
			{
				name:      "escaped_newline_marker",
				raw:       `{}"MARKER_SECRET\nFAKE_LOG_LINE"`,
				forbidden: []string{marker, "FAKE_LOG_LINE"},
			},
			{
				name:      "int64_numeric_marker",
				raw:       `{"normal":{"poll_interval_ms":1234567890123456}}`,
				forbidden: []string{"1234567890123456"},
			},
			{
				name:      "relationship_numeric_markers",
				raw:       `{"normal":{"poll_interval_ms":15432,"no_downlink_window_ms":12345}}`,
				forbidden: []string{"15432", "12345"},
			},
		}

		for _, lp := range logPayloads {
			t.Run(lp.name, func(t *testing.T) {
				dir := filepath.Join(t.TempDir(), "build12345")
				if err := os.MkdirAll(dir, 0o700); err != nil {
					t.Fatalf("mkdir build12345: %v", err)
				}
				thPath := filepath.Join(dir, DefaultThresholdsFileName)
				if err := os.WriteFile(thPath, []byte(lp.raw), 0o600); err != nil {
					t.Fatalf("write thresholds.json: %v", err)
				}

				var logBuf bytes.Buffer
				origOut := log.Writer()
				origFlags := log.Flags()
				log.SetOutput(&logBuf)
				log.SetFlags(0)
				defer func() {
					log.SetOutput(origOut)
					log.SetFlags(origFlags)
				}()

				wd := New(Config{
					Clock:          NewSyntheticClock(time.Time{}),
					ThresholdsPath: thPath,
				})
				defer func() { _ = wd.Close() }()

				if err := wd.StartSession(context.Background(), SessionConfig{
					EntryID:       "entry-log-sanitize",
					OutboundTag:   "proxy",
					Ports:         patcher.AllocatedPorts{ProbePort: 19210},
					StatsOverride: &fakeStatsSource{},
					DisableLoop:   true,
				}); err != nil {
					t.Fatalf("StartSession: %v", err)
				}

				logged := strings.TrimSuffix(logBuf.String(), "\n")
				if logged == "" {
					t.Fatal("expected warning log for invalid thresholds.json")
				}
				if strings.ContainsAny(logged, "\r\n") {
					t.Fatalf("log output contains injected newline: %q", logged)
				}
				expectedPrefix := fmt.Sprintf("watchdog: ignoring invalid thresholds file %q, using defaults: ", thPath)
				errPart, ok := strings.CutPrefix(logged, expectedPrefix)
				if !ok {
					t.Fatalf("expected log prefix %q, got %q", expectedPrefix, logged)
				}
				if errPart == "" {
					t.Fatalf("expected non-empty error detail after prefix in %q", logged)
				}
				for _, f := range lp.forbidden {
					if strings.Contains(errPart, f) {
						t.Fatalf("log output leaked forbidden marker %q: %q", f, logged)
					}
				}
			})
		}
	})
}

func isSymlinkPrivilegeError(err error) bool {
	if runtime.GOOS != "windows" {
		return false
	}
	const errorPrivilegeNotHeld syscall.Errno = 1314
	var errno syscall.Errno
	return errors.As(err, &errno) && errno == errorPrivilegeNotHeld
}

func TestIsSymlinkPrivilegeError(t *testing.T) {
	privErr := &os.LinkError{Op: "symlink", Old: "a", New: "b", Err: syscall.Errno(1314)}
	if runtime.GOOS == "windows" {
		if !isSymlinkPrivilegeError(privErr) {
			t.Fatalf("expected ERROR_PRIVILEGE_NOT_HELD to be recognized on Windows")
		}
	} else if isSymlinkPrivilegeError(privErr) {
		t.Fatalf("expected false on non-Windows")
	}

	otherErr := &os.LinkError{Op: "symlink", Old: "a", New: "b", Err: os.ErrExist}
	if isSymlinkPrivilegeError(otherErr) {
		t.Fatalf("expected non-privilege error not to match ERROR_PRIVILEGE_NOT_HELD")
	}
}

func TestWatchdog_PreservesRelativeThresholdsPathWhitespace(t *testing.T) {
	root := t.TempDir()
	t.Chdir(root)

	if err := os.MkdirAll("state", 0o700); err != nil {
		t.Fatalf("mkdir state: %v", err)
	}
	if err := os.MkdirAll(" state", 0o700); err != nil {
		t.Fatalf("mkdir leading-space state: %v", err)
	}

	stateThresholds := filepath.Join("state", DefaultThresholdsFileName)
	spacedThresholds := filepath.Join(" state", DefaultThresholdsFileName)

	// Neighbor "state" sets 2s window + 1 confirmation.
	if err := os.WriteFile(stateThresholds, []byte(`{
		"normal": {
			"no_downlink_window_ms": 2000,
			"confirmations_required": 1
		}
	}`), 0o600); err != nil {
		t.Fatalf("write state/thresholds.json: %v", err)
	}

	// 1. Watchdog pointing to " state/thresholds.json" (missing) must NOT read "state/thresholds.json".
	clk := NewSyntheticClock(time.Time{})
	wdMissing := New(Config{
		Clock:          clk,
		ThresholdsPath: spacedThresholds,
		Prober:         &stubProber{headFn: func(context.Context, ProbeEndpoint, string) error { return errors.New("head fail") }},
		DirectProber:   DirectProberFunc(func(context.Context) (bool, error) { return true, nil }),
	})
	defer func() { _ = wdMissing.Close() }()

	stats := &fakeStatsSource{}
	if err := wdMissing.StartSession(context.Background(), SessionConfig{
		EntryID:       "entry-spaced-missing",
		OutboundTag:   "proxy",
		Ports:         patcher.AllocatedPorts{ProbePort: 19215},
		StatsOverride: stats,
		DisableLoop:   true,
	}); err != nil {
		t.Fatalf("StartSession(missing spaced): %v", err)
	}
	stats.set(0, 0)
	_, _ = wdMissing.Step(context.Background())
	clk.Set(1 * time.Second)
	stats.set(500, 65536)
	_, _ = wdMissing.Step(context.Background())
	clk.Set(3 * time.Second) // 2s since t=1s: would trigger if neighbor "state/thresholds.json" were read.
	stats.set(5000, 65536)
	if dec, err := wdMissing.Step(context.Background()); err != nil || dec.Action != ActionNone {
		t.Fatalf("expected default 9s fallback when \" state/thresholds.json\" is absent, got dec=%+v err=%v", dec, err)
	}

	// 2. Write distinct thresholds into " state/thresholds.json" (4s window + 1 confirmation) and verify isolation.
	if err := os.WriteFile(spacedThresholds, []byte(`{
		"normal": {
			"no_downlink_window_ms": 4000,
			"confirmations_required": 1
		}
	}`), 0o600); err != nil {
		t.Fatalf("write spaced thresholds.json: %v", err)
	}

	clkSpaced := NewSyntheticClock(time.Time{})
	wdSpaced := New(Config{
		Clock:          clkSpaced,
		ThresholdsPath: spacedThresholds,
		Prober:         &stubProber{headFn: func(context.Context, ProbeEndpoint, string) error { return errors.New("head fail") }},
		DirectProber:   DirectProberFunc(func(context.Context) (bool, error) { return true, nil }),
	})
	defer func() { _ = wdSpaced.Close() }()

	statsSpaced := &fakeStatsSource{}
	if err := wdSpaced.StartSession(context.Background(), SessionConfig{
		EntryID:       "entry-spaced-present",
		OutboundTag:   "proxy",
		Ports:         patcher.AllocatedPorts{ProbePort: 19216},
		StatsOverride: statsSpaced,
		DisableLoop:   true,
	}); err != nil {
		t.Fatalf("StartSession(present spaced): %v", err)
	}
	statsSpaced.set(0, 0)
	_, _ = wdSpaced.Step(context.Background())
	clkSpaced.Set(1 * time.Second)
	statsSpaced.set(500, 65536)
	_, _ = wdSpaced.Step(context.Background())
	clkSpaced.Set(3 * time.Second) // 2s elapsed: must NOT trigger 4s spaced config.
	statsSpaced.set(3000, 65536)
	if dec, err := wdSpaced.Step(context.Background()); err != nil || dec.Action != ActionNone {
		t.Fatalf("expected 4s \" state\" thresholds not to trigger at 2s, got dec=%+v err=%v", dec, err)
	}
	clkSpaced.Set(5 * time.Second) // 4s elapsed: must trigger 4s spaced config.
	statsSpaced.set(6000, 65536)
	if dec, err := wdSpaced.Step(context.Background()); err != nil || dec.Action != ActionEmitDegraded {
		t.Fatalf("expected 4s \" state\" thresholds to trigger DEAD_PIPE at 4s, got dec=%+v err=%v", dec, err)
	}
}

func TestLoadThresholdsFile_RejectsSymlinkToValidExternalJSON(t *testing.T) {
	outsideDir := t.TempDir()
	outsideFile := filepath.Join(outsideDir, "external.json")
	if err := os.WriteFile(outsideFile, []byte(`{
		"normal": {
			"poll_interval_ms": 100,
			"no_downlink_window_ms": 2000,
			"confirmations_required": 1
		}
	}`), 0o600); err != nil {
		t.Fatalf("write external thresholds: %v", err)
	}

	dataDir := t.TempDir()
	linkPath := filepath.Join(dataDir, DefaultThresholdsFileName)
	if err := os.Symlink(outsideFile, linkPath); err != nil {
		if isSymlinkPrivilegeError(err) {
			t.Skipf("skipping symlink test: Windows SeCreateSymbolicLinkPrivilege not held (%v)", err)
		}
		t.Fatalf("os.Symlink: %v", err)
	}

	_, err := LoadThresholdsFile(linkPath)
	if err == nil {
		t.Fatal("expected LoadThresholdsFile to reject symlink to external JSON")
	}
	if errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected non-ErrNotExist rejection for symlink, got %v", err)
	}

	clk := NewSyntheticClock(time.Time{})
	wd := New(Config{
		Clock:          clk,
		ThresholdsPath: linkPath,
		Prober:         &stubProber{headFn: func(context.Context, ProbeEndpoint, string) error { return errors.New("head fail") }},
		DirectProber:   DirectProberFunc(func(context.Context) (bool, error) { return true, nil }),
	})
	defer func() { _ = wd.Close() }()

	stats := &fakeStatsSource{}
	if err := wd.StartSession(context.Background(), SessionConfig{
		EntryID:       "entry-symlink-fallback",
		OutboundTag:   "proxy",
		Ports:         patcher.AllocatedPorts{ProbePort: 19211},
		Profile:       enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL,
		StatsOverride: stats,
		DisableLoop:   true,
	}); err != nil {
		t.Fatalf("StartSession: %v", err)
	}

	stats.set(0, 0)
	_, _ = wd.Step(context.Background())
	clk.Set(1 * time.Second)
	stats.set(500, 65536)
	_, _ = wd.Step(context.Background())

	// External symlinked JSON sets 2s window / 1 conf; fallback defaults (9s / 2 conf) must NOT trigger at t=3s.
	clk.Set(3 * time.Second)
	stats.set(5000, 65536)
	if dec, err := wd.Step(context.Background()); err != nil || dec.Action != ActionNone {
		t.Fatalf("expected fallback to default 9s window on symlinked thresholds.json, got dec=%+v err=%v", dec, err)
	}
}

func TestWatchdog_PartialDetectorConfigOverridePreservesLegacyNormalization(t *testing.T) {
	badFileDir := t.TempDir()
	badPath := filepath.Join(badFileDir, DefaultThresholdsFileName)
	if err := os.WriteFile(badPath, []byte(`{"normal": {"unknown": 1}}`), 0o600); err != nil {
		t.Fatalf("write bad thresholds: %v", err)
	}

	cases := []struct {
		name                   string
		thresholdsPath         string
		confirmationsRequired  int
		wantSoftConfirmations  int
	}{
		{
			name:                  "no_file_confirmations_1_gives_soft_start_2",
			thresholdsPath:        "",
			confirmationsRequired: 1,
			wantSoftConfirmations: 2,
		},
		{
			name:                  "no_file_confirmations_3_gives_soft_start_4",
			thresholdsPath:        "",
			confirmationsRequired: 3,
			wantSoftConfirmations: 4,
		},
		{
			name:                  "rejected_file_confirmations_1_gives_soft_start_2",
			thresholdsPath:        badPath,
			confirmationsRequired: 1,
			wantSoftConfirmations: 2,
		},
		{
			name:                  "rejected_file_confirmations_3_gives_soft_start_4",
			thresholdsPath:        badPath,
			confirmationsRequired: 3,
			wantSoftConfirmations: 4,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clk := NewSyntheticClock(time.Time{})
			wd := New(Config{
				Clock:          clk,
				ThresholdsPath: tc.thresholdsPath,
				DetectorConfig: DetectorConfig{
					ConfirmationsRequired: tc.confirmationsRequired,
				},
				Prober:       &stubProber{headFn: func(context.Context, ProbeEndpoint, string) error { return errors.New("head fail") }},
				DirectProber: DirectProberFunc(func(context.Context) (bool, error) { return true, nil }),
			})
			defer func() { _ = wd.Close() }()

			detCfg, _ := wd.resolveSessionConfig(SessionConfig{Profile: enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL})
			if detCfg.ConfirmationsRequired != tc.confirmationsRequired {
				t.Fatalf("ConfirmationsRequired: got %d, want %d", detCfg.ConfirmationsRequired, tc.confirmationsRequired)
			}
			if detCfg.SoftStartConfirmations != tc.wantSoftConfirmations {
				t.Fatalf("SoftStartConfirmations: got %d, want %d", detCfg.SoftStartConfirmations, tc.wantSoftConfirmations)
			}

			stats := &fakeStatsSource{}
			if err := wd.StartSession(context.Background(), SessionConfig{
				EntryID:       "entry-partial-compat",
				OutboundTag:   "proxy",
				Ports:         patcher.AllocatedPorts{ProbePort: 19212},
				SoftStart:     30 * time.Second,
				StatsOverride: stats,
				DisableLoop:   true,
			}); err != nil {
				t.Fatalf("StartSession: %v", err)
			}

			stats.set(0, 0)
			_, _ = wd.Step(context.Background())
			clk.Set(1 * time.Second)
			stats.set(500, 65536)
			_, _ = wd.Step(context.Background())

			// Drive soft-start dead-pipe checks past SoftStartWindow (15s) and verify exact confirmation count.
			for conf := 1; conf <= tc.wantSoftConfirmations; conf++ {
				clk.Set(time.Duration(16+conf) * time.Second)
				stats.set(uint64(3000+conf*2000), 65536)
				dec, err := wd.Step(context.Background())
				if err != nil {
					t.Fatalf("Step conf %d: %v", conf, err)
				}
				if conf < tc.wantSoftConfirmations {
					if dec.Action != ActionNone || dec.Confirmations != conf {
						t.Fatalf("conf %d/%d: expected pending ActionNone, got %+v", conf, tc.wantSoftConfirmations, dec)
					}
				} else {
					if dec.Action != ActionEmitDegraded || dec.ReasonCode != enginev1.ReasonCode_REASON_CODE_DEAD_PIPE || dec.Confirmations != tc.wantSoftConfirmations {
						t.Fatalf("conf %d/%d: expected DEAD_PIPE, got %+v", conf, tc.wantSoftConfirmations, dec)
					}
				}
			}
		})
	}
}

func TestParseThresholdsJSON_StallEpochBudget(t *testing.T) {
	cases := []struct {
		name    string
		raw     string
		wantErr bool
	}{
		{
			name:    "eco_finding_regression_10s_rejected",
			raw:     `{"eco":{"stall_max_epoch_age_ms":10000}}`,
			wantErr: true,
		},
		{
			name:    "eco_normal_budget_without_baseline_12s_rejected",
			raw:     `{"eco":{"soft_start_window_ms":9000,"soft_start_confirmations":2,"net_changed_soft_start_ms":9000,"stall_max_epoch_age_ms":12000}}`,
			wantErr: true,
		},
		{
			name:    "eco_normal_budget_strict_equality_15s_rejected",
			raw:     `{"eco":{"soft_start_window_ms":9000,"soft_start_confirmations":2,"net_changed_soft_start_ms":9000,"stall_max_epoch_age_ms":15000}}`,
			wantErr: true,
		},
		{
			name:    "eco_normal_budget_15001ms_accepted",
			raw:     `{"eco":{"soft_start_window_ms":9000,"soft_start_confirmations":2,"net_changed_soft_start_ms":9000,"stall_max_epoch_age_ms":15001}}`,
			wantErr: false,
		},
		{
			name:    "non_multiple_window_rounds_up_poll_grid_18s_rejected",
			raw:     `{"eco":{"poll_interval_ms":3000,"no_downlink_window_ms":10000,"soft_start_window_ms":10000,"soft_start_confirmations":2,"net_changed_soft_start_ms":10000,"stall_max_epoch_age_ms":18000}}`,
			wantErr: true,
		},
		{
			name:    "non_multiple_window_rounds_up_poll_grid_18001ms_accepted",
			raw:     `{"eco":{"poll_interval_ms":3000,"no_downlink_window_ms":10000,"soft_start_window_ms":10000,"soft_start_confirmations":2,"net_changed_soft_start_ms":10000,"stall_max_epoch_age_ms":18001}}`,
			wantErr: false,
		},
		{
			name:    "eco_soft_start_budget_rejects_normal_only_15001ms",
			raw:     `{"eco":{"stall_max_epoch_age_ms":15001}}`,
			wantErr: true,
		},
		{
			name:    "eco_soft_start_budget_strict_equality_24s_rejected",
			raw:     `{"eco":{"stall_max_epoch_age_ms":24000}}`,
			wantErr: true,
		},
		{
			name:    "eco_soft_start_budget_24001ms_accepted",
			raw:     `{"eco":{"stall_max_epoch_age_ms":24001}}`,
			wantErr: false,
		},
		{
			name:    "normal_soft_start_budget_strict_equality_18s_rejected",
			raw:     `{"normal":{"stall_max_epoch_age_ms":18000}}`,
			wantErr: true,
		},
		{
			name:    "normal_soft_start_budget_18001ms_accepted",
			raw:     `{"normal":{"stall_max_epoch_age_ms":18001}}`,
			wantErr: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := ParseThresholdsJSON([]byte(tc.raw))
			if tc.wantErr && err == nil {
				t.Fatalf("expected error for %s (%s), got nil", tc.name, tc.raw)
			}
			if !tc.wantErr && err != nil {
				t.Fatalf("expected %s (%s) to be valid, got %v", tc.name, tc.raw, err)
			}
		})
	}
}

func TestWatchdog_StallEpochBudgetMatchesPollingGrid(t *testing.T) {
	runGrid := func(t *testing.T, thresholdsJSON string, softStart time.Duration, expectEmitAt time.Duration, expectConf int) {
		t.Helper()
		dir := t.TempDir()
		thPath := filepath.Join(dir, DefaultThresholdsFileName)
		if err := os.WriteFile(thPath, []byte(thresholdsJSON), 0o600); err != nil {
			t.Fatalf("write thresholds.json: %v", err)
		}

		clk := NewSyntheticClock(time.Time{})
		wd := New(Config{
			Clock:          clk,
			ThresholdsPath: thPath,
			Prober:         &stubProber{headFn: func(context.Context, ProbeEndpoint, string) error { return errors.New("head fail") }},
			DirectProber:   DirectProberFunc(func(context.Context) (bool, error) { return true, nil }),
		})
		defer func() { _ = wd.Close() }()

		stats := &fakeStatsSource{}
		if err := wd.StartSession(context.Background(), SessionConfig{
			EntryID:       "entry-grid",
			OutboundTag:   "proxy",
			Ports:         patcher.AllocatedPorts{ProbePort: 19220},
			Profile:       enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO,
			SoftStart:     softStart,
			StatsOverride: stats,
			DisableLoop:   true,
		}); err != nil {
			t.Fatalf("StartSession: %v", err)
		}

		// t=0s: baseline captured with zero counters.
		stats.set(0, 0)
		if dec, err := wd.Step(context.Background()); err != nil || dec.Action != ActionNone {
			t.Fatalf("t=0 baseline: dec=%+v err=%v", dec, err)
		}

		// Poll every 3s: at t=3s, receive 16 KiB downlink + initial uplink, then stall.
		for elapsed := 3 * time.Second; elapsed <= expectEmitAt; elapsed += 3 * time.Second {
			clk.Set(elapsed)
			stats.set(uint64(elapsed/time.Second)*600, 16384)
			dec, err := wd.Step(context.Background())
			if err != nil {
				t.Fatalf("Step at %s: %v", elapsed, err)
			}
			if elapsed < expectEmitAt {
				if dec.Action != ActionNone {
					t.Fatalf("at %s expected ActionNone before %s, got %+v", elapsed, expectEmitAt, dec)
				}
			} else {
				if dec.Action != ActionEmitDegraded || dec.ReasonCode != enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB || dec.Confirmations != expectConf {
					t.Fatalf("at %s expected NODE_STALL_16KB (%d/%d), got %+v", elapsed, expectConf, expectConf, dec)
				}
			}
		}
	}

	t.Run("eco_normal_minimal_budget_15001ms_triggers_at_15s", func(t *testing.T) {
		runGrid(t, `{
			"eco": {
				"soft_start_window_ms": 9000,
				"soft_start_confirmations": 2,
				"net_changed_soft_start_ms": 9000,
				"stall_max_epoch_age_ms": 15001
			}
		}`, 0, 15*time.Second, 2)
	})

	t.Run("eco_soft_start_minimal_budget_24001ms_triggers_at_24s", func(t *testing.T) {
		runGrid(t, `{"eco":{"stall_max_epoch_age_ms":24001}}`, 30*time.Second, 24*time.Second, 3)
	})

	t.Run("detector_strict_equality_misses_final_confirmation", func(t *testing.T) {
		for _, tc := range []struct {
			name        string
			softStart   time.Duration
			maxEpochAge time.Duration
			totalTime   time.Duration
		}{
			{
				name:        "normal_15s_equality_misses_second_confirmation",
				maxEpochAge: 15 * time.Second,
				totalTime:   15 * time.Second,
			},
			{
				name:        "soft_start_24s_equality_misses_third_confirmation",
				softStart:   30 * time.Second,
				maxEpochAge: 24 * time.Second,
				totalTime:   24 * time.Second,
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				cfg := DefaultDetectorConfig(enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO)
				cfg.StallMaxEpochAge = tc.maxEpochAge
				det := NewDetector(cfg, 0)
				if tc.softStart > 0 {
					det.NotifyNetChanged(0, tc.softStart)
				}
				det.EvaluateSample(0, CounterSnapshot{ActiveTag: "proxy"})
				var last Decision
				for elapsed := 3 * time.Second; elapsed <= tc.totalTime; elapsed += 3 * time.Second {
					last = det.EvaluateSample(elapsed, CounterSnapshot{
						ActiveTag: "proxy",
						Active:    TrafficCounters{Uplink: uint64(elapsed/time.Second) * 600, Downlink: 16384},
					})
				}
				if last.Action == ActionEmitDegraded && last.ReasonCode == enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB {
					t.Fatalf("expected strict epochAge < %s to skip final NODE_STALL_16KB at %s, got %+v", tc.maxEpochAge, tc.totalTime, last)
				}
				if last.Action != ActionProbeDeadPipe {
					t.Fatalf("expected fallback to ActionProbeDeadPipe at strict boundary %s, got %+v", tc.totalTime, last)
				}
			})
		}
	})
}
