// Package patcher implements non-destructive Xray JSON config patching over
// generic map/slice trees without rigid configuration structs (ADR-003).
package patcher

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

// Platform identifies the target OS runtime for Xray config patching.
type Platform string

const (
	PlatformWindows Platform = "windows"
	PlatformAndroid Platform = "android"
)

// IsValid reports whether p is a supported target platform.
func (p Platform) IsValid() bool {
	return p == PlatformWindows || p == PlatformAndroid
}

const (
	DefaultTUNName = "utun10"
	DefaultTUNMTU  = int64(1500)

	TunInboundTag         = "tun-in"
	SystemProxyInboundTag = "system-proxy-in"
	ProbeInboundTag       = "probe-in"
	APITag                = "api"
	MetricsTag            = "metrics"

	DefaultDirectTag        = "direct"
	DefaultBlockTag         = "block"
	DefaultDNSTag           = "dns-out"
	DefaultDirectAntiDPITag = "direct-antidpi"

	ReservedPortSocks = 10808
	ReservedPortHTTP  = 10809
)

// ErrLifecycleLocked indicates an operation cannot run while Xray is active.
var ErrLifecycleLocked = errors.New("lifecycle-lock: testXray cannot run while xray is active")

// ConfigInvalidError represents a rejected or malformed Xray configuration,
// carrying rpc.ReasonConfigInvalid for upstream FSM/IPC reporting.
type ConfigInvalidError struct {
	ReasonCode rpc.ReasonCode
	Message    string
	Cause      error
}

// Error implements the error interface.
func (e *ConfigInvalidError) Error() string {
	if e == nil {
		return ""
	}
	if e.Cause != nil {
		return fmt.Sprintf("%s: %s: %v", e.ReasonCode, e.Message, e.Cause)
	}
	return fmt.Sprintf("%s: %s", e.ReasonCode, e.Message)
}

// Unwrap returns the underlying cause error, if any.
func (e *ConfigInvalidError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Cause
}

// Reason returns the canonical IPC reason code.
func (e *ConfigInvalidError) Reason() rpc.ReasonCode {
	if e == nil || e.ReasonCode == "" {
		return rpc.ReasonConfigInvalid
	}
	return e.ReasonCode
}

// NewConfigInvalidError constructs a ConfigInvalidError with rpc.ReasonConfigInvalid.
func NewConfigInvalidError(message string, cause error) *ConfigInvalidError {
	return &ConfigInvalidError{
		ReasonCode: rpc.ReasonConfigInvalid,
		Message:    message,
		Cause:      cause,
	}
}

// IsConfigInvalid reports whether err or any wrapped error is a ConfigInvalidError.
func IsConfigInvalid(err error) bool {
	var target *ConfigInvalidError
	return errors.As(err, &target)
}

// AllocatedPorts holds ephemeral 127.0.0.1 ports requested in a single getFreePorts call.
type AllocatedPorts struct {
	Probe       int `json:"probe"`
	Metrics     int `json:"metrics"`
	API         int `json:"api"`
	SystemProxy int `json:"systemProxy,omitempty"`
}

// ProbeCredentials holds per-session authentication credentials for the local probe SOCKS5 inbound.
type ProbeCredentials struct {
	Username string `json:"username"`
	Password string `json:"password"`
}

// GenerateProbeCredentials creates cryptographically random session credentials for probe-in.
func GenerateProbeCredentials() (ProbeCredentials, error) {
	var buf [24]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return ProbeCredentials{}, fmt.Errorf("generate probe credentials: %w", err)
	}
	return ProbeCredentials{
		Username: "gungnir-" + hex.EncodeToString(buf[:8]),
		Password: hex.EncodeToString(buf[8:]),
	}, nil
}

// UtilityTags records the resolved outbound and inbound tags allocated for utility routing targets.
type UtilityTags struct {
	Direct             string `json:"direct"`
	Block              string `json:"block"`
	DNS                string `json:"dns"`
	DirectAntiDPI      string `json:"directAntiDpi,omitempty"`
	APITag             string `json:"apiTag,omitempty"`
	TunInbound         string `json:"tunInbound,omitempty"`
	SystemProxyInbound string `json:"systemProxyInbound,omitempty"`
}

// Options configures environment, mode, and platform patching for an Xray config.
type Options struct {
	Platform          Platform
	Settings          rpc.Settings
	Mode              rpc.OperationMode
	Transport         rpc.NetworkTransport
	ExcludePorts      []int
	Ports             *AllocatedPorts
	ProbeAuth         *ProbeCredentials
	TunFD             int
	AndroidInterface  string
	RUServicesDomains []string
}

func (o Options) effectivePlatform() (Platform, error) {
	if o.Platform == "" {
		return PlatformWindows, nil
	}
	if !o.Platform.IsValid() {
		return "", NewConfigInvalidError(fmt.Sprintf("unsupported platform %q", o.Platform), nil)
	}
	return o.Platform, nil
}
