package watchdog

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
)

const (
	// DefaultThresholdsFileName is the external watchdog thresholds filename inside daemon DataDir.
	DefaultThresholdsFileName = "thresholds.json"
	// MaxThresholdsFileBytes limits the size of thresholds.json to guard against oversized inputs.
	MaxThresholdsFileBytes = 64 * 1024

	minPollIntervalMs        int64 = 100
	maxPollIntervalMs        int64 = 60_000
	minNoDownlinkWindowMs    int64 = 1_000
	maxNoDownlinkWindowMs    int64 = 120_000
	minSoftStartWindowMs     int64 = 1_000
	maxSoftStartWindowMs     int64 = 180_000
	minUplinkThresholdBytes  int64 = 1
	maxUplinkThresholdBytes  int64 = 10 * 1024 * 1024
	minStallThresholdBytes   int64 = 1
	maxStallThresholdBytes   int64 = 1024 * 1024
	minStallMaxEpochAgeMs    int64 = 1_000
	maxStallMaxEpochAgeMs    int64 = 600_000
	minConfirmationsCount    int64 = 1
	maxConfirmationsCount    int64 = 20
	minCanaryIntervalMs      int64 = 5_000
	maxCanaryIntervalMs      int64 = 600_000
	minNetChangedSoftStartMs int64 = 1_000
	maxNetChangedSoftStartMs int64 = 180_000
)

// ProfileThresholds holds resolved watchdog intervals and detector thresholds for a single profile.
type ProfileThresholds struct {
	PollInterval           time.Duration
	NoDownlinkWindow       time.Duration
	SoftStartWindow        time.Duration
	MinUplinkBytes         uint64
	StallMinBytes          uint64
	StallMaxBytes          uint64
	StallMaxEpochAge       time.Duration
	ConfirmationsRequired  int
	SoftStartConfirmations int
	CanaryInterval         time.Duration
	NetChangedSoftStart    time.Duration
}

// ThresholdsConfig holds resolved normal and eco profiles loaded from thresholds.json.
type ThresholdsConfig struct {
	Normal ProfileThresholds
	Eco    ProfileThresholds
}

// DefaultProfileThresholds returns canonical defaults for normal (isEco=false) or eco (isEco=true).
func DefaultProfileThresholds(isEco bool) ProfileThresholds {
	poll := defaultPollIntervalNormal
	canary := DefaultCanaryIntervalNormal
	if isEco {
		poll = defaultPollIntervalEco
		canary = DefaultCanaryIntervalEco
	}
	return ProfileThresholds{
		PollInterval:           poll,
		NoDownlinkWindow:       DefaultNoDownlinkWindow,
		SoftStartWindow:        DefaultSoftStartWindow,
		MinUplinkBytes:         DefaultMinUplinkBytes,
		StallMinBytes:          uint64(Stall16KBMinBytes),
		StallMaxBytes:          uint64(Stall16KBMaxBytes),
		StallMaxEpochAge:       DefaultStallMaxEpochAge,
		ConfirmationsRequired:  DefaultConfirmationsRequired,
		SoftStartConfirmations: DefaultSoftStartConfirmations,
		CanaryInterval:         canary,
		NetChangedSoftStart:    DefaultNetChangedSoftStart,
	}
}

// DefaultThresholdsConfig returns the default normal and eco watchdog profiles.
func DefaultThresholdsConfig() ThresholdsConfig {
	return ThresholdsConfig{
		Normal: DefaultProfileThresholds(false),
		Eco:    DefaultProfileThresholds(true),
	}
}

// Validate checks single-field bounds and cross-field relationships on a ProfileThresholds.
func (p ProfileThresholds) Validate() error {
	if err := checkIntRange("poll_interval_ms", p.PollInterval.Milliseconds(), minPollIntervalMs, maxPollIntervalMs); err != nil {
		return err
	}
	if err := checkIntRange("no_downlink_window_ms", p.NoDownlinkWindow.Milliseconds(), minNoDownlinkWindowMs, maxNoDownlinkWindowMs); err != nil {
		return err
	}
	if err := checkIntRange("soft_start_window_ms", p.SoftStartWindow.Milliseconds(), minSoftStartWindowMs, maxSoftStartWindowMs); err != nil {
		return err
	}
	if p.MinUplinkBytes < uint64(minUplinkThresholdBytes) || p.MinUplinkBytes > uint64(maxUplinkThresholdBytes) {
		return fmt.Errorf("min_uplink_bytes out of range [%d,%d]", minUplinkThresholdBytes, maxUplinkThresholdBytes)
	}
	if p.StallMinBytes < uint64(minStallThresholdBytes) || p.StallMinBytes > uint64(maxStallThresholdBytes) {
		return fmt.Errorf("stall_min_bytes out of range [%d,%d]", minStallThresholdBytes, maxStallThresholdBytes)
	}
	if p.StallMaxBytes < uint64(minStallThresholdBytes) || p.StallMaxBytes > uint64(maxStallThresholdBytes) {
		return fmt.Errorf("stall_max_bytes out of range [%d,%d]", minStallThresholdBytes, maxStallThresholdBytes)
	}
	if err := checkIntRange("stall_max_epoch_age_ms", p.StallMaxEpochAge.Milliseconds(), minStallMaxEpochAgeMs, maxStallMaxEpochAgeMs); err != nil {
		return err
	}
	if err := checkIntRange("confirmations_required", int64(p.ConfirmationsRequired), minConfirmationsCount, maxConfirmationsCount); err != nil {
		return err
	}
	if err := checkIntRange("soft_start_confirmations", int64(p.SoftStartConfirmations), minConfirmationsCount, maxConfirmationsCount); err != nil {
		return err
	}
	if err := checkIntRange("canary_interval_ms", p.CanaryInterval.Milliseconds(), minCanaryIntervalMs, maxCanaryIntervalMs); err != nil {
		return err
	}
	if err := checkIntRange("net_changed_soft_start_ms", p.NetChangedSoftStart.Milliseconds(), minNetChangedSoftStartMs, maxNetChangedSoftStartMs); err != nil {
		return err
	}

	if p.StallMinBytes > p.StallMaxBytes {
		return errors.New("relationship constraint: stall_min_bytes must be <= stall_max_bytes")
	}
	if p.SoftStartWindow < p.NoDownlinkWindow {
		return errors.New("relationship constraint: soft_start_window_ms must be >= no_downlink_window_ms")
	}
	if p.SoftStartConfirmations < p.ConfirmationsRequired {
		return errors.New("relationship constraint: soft_start_confirmations must be >= confirmations_required")
	}
	if p.NoDownlinkWindow < p.PollInterval {
		return errors.New("relationship constraint: no_downlink_window_ms must be >= poll_interval_ms")
	}
	if p.StallMaxEpochAge <= minStallEpochBudget(p.PollInterval, p.NoDownlinkWindow, p.ConfirmationsRequired) {
		return errors.New("relationship constraint: stall_max_epoch_age_ms must exceed (ceil(no_downlink_window_ms / poll_interval_ms) + confirmations_required) * poll_interval_ms")
	}
	if p.StallMaxEpochAge <= minStallEpochBudget(p.PollInterval, p.SoftStartWindow, p.SoftStartConfirmations) {
		return errors.New("relationship constraint: stall_max_epoch_age_ms must exceed (ceil(soft_start_window_ms / poll_interval_ms) + soft_start_confirmations) * poll_interval_ms")
	}
	if p.CanaryInterval <= p.PollInterval {
		return errors.New("relationship constraint: canary_interval_ms must be > poll_interval_ms")
	}
	if p.NetChangedSoftStart < p.SoftStartWindow {
		return errors.New("relationship constraint: net_changed_soft_start_ms must be >= soft_start_window_ms")
	}
	return nil
}

// minStallEpochBudget returns the minimum epoch age needed on a poll-aligned grid
// (baseline at t=0, earliest downlink at t=poll, 1st confirmation at
// poll+ceil(window/poll)*poll, and subsequent confirmations each poll thereafter)
// to reach confirmations for counter-based 16 KiB stall detection.
func minStallEpochBudget(poll, window time.Duration, confirmations int) time.Duration {
	if poll <= 0 || window <= 0 || confirmations <= 0 {
		return 0
	}
	windowSteps := (window + poll - 1) / poll
	return (windowSteps + time.Duration(confirmations)) * poll
}

// LoadThresholdsFile reads and strictly validates thresholds.json from path.
// It opens without following symlinks/reparse points, enforces MaxThresholdsFileBytes
// before full parsing, and rejects directories/non-regular files.
func LoadThresholdsFile(path string) (ThresholdsConfig, error) {
	if strings.TrimSpace(path) == "" {
		return ThresholdsConfig{}, errors.New("watchdog: empty thresholds path")
	}
	f, size, err := openThresholdsRegularFile(path)
	if err != nil {
		return ThresholdsConfig{}, err
	}
	defer f.Close()

	if size < 0 || size > MaxThresholdsFileBytes {
		return ThresholdsConfig{}, fmt.Errorf("watchdog: thresholds file exceeds %d bytes", MaxThresholdsFileBytes)
	}

	data, err := io.ReadAll(io.LimitReader(f, MaxThresholdsFileBytes+1))
	if err != nil {
		return ThresholdsConfig{}, err
	}
	if len(data) > MaxThresholdsFileBytes {
		return ThresholdsConfig{}, fmt.Errorf("watchdog: thresholds file exceeds %d bytes", MaxThresholdsFileBytes)
	}
	return ParseThresholdsJSON(data)
}

// ParseThresholdsJSON strictly decodes and validates partial normal/eco threshold profiles.
// On any syntax, type, unknown-field, duplicate-key, range, or relationship error, it returns an error.
func ParseThresholdsJSON(data []byte) (ThresholdsConfig, error) {
	if len(data) > MaxThresholdsFileBytes {
		return ThresholdsConfig{}, fmt.Errorf("watchdog: thresholds payload exceeds %d bytes", MaxThresholdsFileBytes)
	}
	if len(bytes.TrimSpace(data)) == 0 {
		return ThresholdsConfig{}, errors.New("watchdog: empty thresholds json")
	}

	cfg := DefaultThresholdsConfig()
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()

	if err := decodeStrictJSONObject(dec, "root", func(key string) error {
		switch key {
		case "normal":
			if err := decodeProfileThresholds(dec, "normal", &cfg.Normal); err != nil {
				return err
			}
			return nil
		case "eco":
			if err := decodeProfileThresholds(dec, "eco", &cfg.Eco); err != nil {
				return err
			}
			return nil
		default:
			return fmt.Errorf("unknown top-level profile at byte offset %d", dec.InputOffset())
		}
	}); err != nil {
		return ThresholdsConfig{}, err
	}

	if tok, err := dec.Token(); err != io.EOF {
		if err != nil {
			return ThresholdsConfig{}, sanitizeDecodeError(dec, "trailing content", err)
		}
		return ThresholdsConfig{}, fmt.Errorf("unexpected trailing JSON token (%T) at byte offset %d", tok, dec.InputOffset())
	}

	if err := cfg.Normal.Validate(); err != nil {
		return ThresholdsConfig{}, fmt.Errorf("normal: %w", err)
	}
	if err := cfg.Eco.Validate(); err != nil {
		return ThresholdsConfig{}, fmt.Errorf("eco: %w", err)
	}
	return cfg, nil
}

func decodeProfileThresholds(dec *json.Decoder, profileName string, dst *ProfileThresholds) error {
	return decodeStrictJSONObject(dec, profileName, func(field string) error {
		switch field {
		case "poll_interval_ms":
			v, err := decodeStrictRangedInt64(dec, profileName, field, minPollIntervalMs, maxPollIntervalMs)
			if err != nil {
				return err
			}
			dst.PollInterval = time.Duration(v) * time.Millisecond
		case "no_downlink_window_ms":
			v, err := decodeStrictRangedInt64(dec, profileName, field, minNoDownlinkWindowMs, maxNoDownlinkWindowMs)
			if err != nil {
				return err
			}
			dst.NoDownlinkWindow = time.Duration(v) * time.Millisecond
		case "soft_start_window_ms":
			v, err := decodeStrictRangedInt64(dec, profileName, field, minSoftStartWindowMs, maxSoftStartWindowMs)
			if err != nil {
				return err
			}
			dst.SoftStartWindow = time.Duration(v) * time.Millisecond
		case "min_uplink_bytes":
			v, err := decodeStrictRangedInt64(dec, profileName, field, minUplinkThresholdBytes, maxUplinkThresholdBytes)
			if err != nil {
				return err
			}
			dst.MinUplinkBytes = uint64(v)
		case "stall_min_bytes":
			v, err := decodeStrictRangedInt64(dec, profileName, field, minStallThresholdBytes, maxStallThresholdBytes)
			if err != nil {
				return err
			}
			dst.StallMinBytes = uint64(v)
		case "stall_max_bytes":
			v, err := decodeStrictRangedInt64(dec, profileName, field, minStallThresholdBytes, maxStallThresholdBytes)
			if err != nil {
				return err
			}
			dst.StallMaxBytes = uint64(v)
		case "stall_max_epoch_age_ms":
			v, err := decodeStrictRangedInt64(dec, profileName, field, minStallMaxEpochAgeMs, maxStallMaxEpochAgeMs)
			if err != nil {
				return err
			}
			dst.StallMaxEpochAge = time.Duration(v) * time.Millisecond
		case "confirmations_required":
			v, err := decodeStrictRangedInt64(dec, profileName, field, minConfirmationsCount, maxConfirmationsCount)
			if err != nil {
				return err
			}
			dst.ConfirmationsRequired = int(v)
		case "soft_start_confirmations":
			v, err := decodeStrictRangedInt64(dec, profileName, field, minConfirmationsCount, maxConfirmationsCount)
			if err != nil {
				return err
			}
			dst.SoftStartConfirmations = int(v)
		case "canary_interval_ms":
			v, err := decodeStrictRangedInt64(dec, profileName, field, minCanaryIntervalMs, maxCanaryIntervalMs)
			if err != nil {
				return err
			}
			dst.CanaryInterval = time.Duration(v) * time.Millisecond
		case "net_changed_soft_start_ms":
			v, err := decodeStrictRangedInt64(dec, profileName, field, minNetChangedSoftStartMs, maxNetChangedSoftStartMs)
			if err != nil {
				return err
			}
			dst.NetChangedSoftStart = time.Duration(v) * time.Millisecond
		default:
			return fmt.Errorf("%s: unknown field at byte offset %d", profileName, dec.InputOffset())
		}
		return nil
	})
}

func decodeStrictJSONObject(dec *json.Decoder, label string, onField func(key string) error) error {
	if err := expectDelim(dec, label, '{'); err != nil {
		return err
	}
	seen := make(map[string]struct{})
	for dec.More() {
		tok, err := dec.Token()
		if err != nil {
			return sanitizeDecodeError(dec, label, err)
		}
		key, ok := tok.(string)
		if !ok {
			return fmt.Errorf("%s: expected object key, got %T at byte offset %d", label, tok, dec.InputOffset())
		}
		if _, dup := seen[key]; dup {
			if isKnownThresholdsKey(label, key) {
				return fmt.Errorf("%s: duplicate key %q at byte offset %d", label, key, dec.InputOffset())
			}
			return fmt.Errorf("%s: duplicate key at byte offset %d", label, dec.InputOffset())
		}
		seen[key] = struct{}{}
		if err := onField(key); err != nil {
			return err
		}
	}
	return expectDelim(dec, label, '}')
}

func expectDelim(dec *json.Decoder, label string, want json.Delim) error {
	tok, err := dec.Token()
	if err != nil {
		return sanitizeDecodeError(dec, label, err)
	}
	d, ok := tok.(json.Delim)
	if !ok || d != want {
		return fmt.Errorf("%s: expected JSON object delimiter %q, got %T at byte offset %d", label, want, tok, dec.InputOffset())
	}
	return nil
}

func decodeStrictRangedInt64(dec *json.Decoder, profileName, field string, minVal, maxVal int64) (int64, error) {
	tok, err := dec.Token()
	if err != nil {
		return 0, sanitizeDecodeError(dec, profileName+"."+field, err)
	}
	num, ok := tok.(json.Number)
	if !ok {
		return 0, fmt.Errorf("%s.%s: expected integer, got %T at byte offset %d", profileName, field, tok, dec.InputOffset())
	}
	v, err := strconv.ParseInt(num.String(), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("%s.%s: invalid integer at byte offset %d", profileName, field, dec.InputOffset())
	}
	if err := checkIntRange(profileName+"."+field, v, minVal, maxVal); err != nil {
		return 0, fmt.Errorf("%w at byte offset %d", err, dec.InputOffset())
	}
	return v, nil
}

func sanitizeDecodeError(dec *json.Decoder, context string, err error) error {
	var se *json.SyntaxError
	if errors.As(err, &se) {
		return fmt.Errorf("%s: syntax error at byte offset %d", context, se.Offset)
	}
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("%s: unexpected EOF at byte offset %d", context, dec.InputOffset())
	}
	return fmt.Errorf("%s: decode error at byte offset %d", context, dec.InputOffset())
}

func isKnownThresholdsKey(label, key string) bool {
	if label == "root" {
		return key == "normal" || key == "eco"
	}
	switch key {
	case "poll_interval_ms",
		"no_downlink_window_ms",
		"soft_start_window_ms",
		"min_uplink_bytes",
		"stall_min_bytes",
		"stall_max_bytes",
		"stall_max_epoch_age_ms",
		"confirmations_required",
		"soft_start_confirmations",
		"canary_interval_ms",
		"net_changed_soft_start_ms":
		return true
	default:
		return false
	}
}

func checkIntRange(field string, v, minVal, maxVal int64) error {
	if v < minVal || v > maxVal {
		return fmt.Errorf("%s out of range [%d,%d]", field, minVal, maxVal)
	}
	return nil
}

func (p ProfileThresholds) applyToDetectorConfig(dst DetectorConfig) DetectorConfig {
	dst.NoDownlinkWindow = p.NoDownlinkWindow
	dst.SoftStartWindow = p.SoftStartWindow
	dst.MinUplinkBytes = p.MinUplinkBytes
	dst.StallMinBytes = p.StallMinBytes
	dst.StallMaxBytes = p.StallMaxBytes
	dst.StallMaxEpochAge = p.StallMaxEpochAge
	dst.ConfirmationsRequired = p.ConfirmationsRequired
	dst.SoftStartConfirmations = p.SoftStartConfirmations
	dst.NetChangedSoftStart = p.NetChangedSoftStart
	return dst
}

func applyDetectorConfigOverrides(dst, override DetectorConfig) DetectorConfig {
	if override.NoDownlinkWindow > 0 {
		dst.NoDownlinkWindow = override.NoDownlinkWindow
	}
	if override.SoftStartWindow > 0 {
		dst.SoftStartWindow = override.SoftStartWindow
	}
	if override.MinUplinkBytes > 0 {
		dst.MinUplinkBytes = override.MinUplinkBytes
	}
	if override.StallMinBytes > 0 {
		dst.StallMinBytes = override.StallMinBytes
	}
	if override.StallMaxBytes > 0 {
		dst.StallMaxBytes = override.StallMaxBytes
	}
	if override.StallMaxEpochAge > 0 {
		dst.StallMaxEpochAge = override.StallMaxEpochAge
	}
	if override.ConfirmationsRequired > 0 {
		dst.ConfirmationsRequired = override.ConfirmationsRequired
	}
	if override.SoftStartConfirmations > 0 {
		dst.SoftStartConfirmations = override.SoftStartConfirmations
	}
	if override.CanaryIntervalNormal > 0 {
		dst.CanaryIntervalNormal = override.CanaryIntervalNormal
	}
	if override.CanaryIntervalEco > 0 {
		dst.CanaryIntervalEco = override.CanaryIntervalEco
	}
	if override.NetChangedSoftStart > 0 {
		dst.NetChangedSoftStart = override.NetChangedSoftStart
	}
	return dst
}

func isEcoProfile(profile enginev1.WatchdogPowerProfile) bool {
	return profile == enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO
}
