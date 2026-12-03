package subscription

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
)

var (
	// hwidRegex enforces TDD v3.5 ADR-002 / Rule 11: /^[a-zA-Z0-9=-]{10,64}$/.
	hwidRegex      = regexp.MustCompile(`^[a-zA-Z0-9=-]{10,64}$`)
	ErrInvalidHWID = errors.New("subscription: X-HWID must match ^[a-zA-Z0-9=-]{10,64}$")
)

// ValidateHWID verifies that hwid matches /^[a-zA-Z0-9=-]{10,64}$/.
func ValidateHWID(hwid string) bool {
	return hwidRegex.MatchString(hwid)
}

// GenerateHWID generates a random Windows-prefixed HWID matching /^[a-zA-Z0-9=-]{10,64}$/.
func GenerateHWID() (string, error) {
	var raw [16]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("subscription: generate hwid entropy: %w", err)
	}
	h := hex.EncodeToString(raw[:])
	candidate := fmt.Sprintf("WIN-%s-%s-%s", h[0:8], h[8:16], strings.ToUpper(h[16:24]))
	if !ValidateHWID(candidate) {
		return "", ErrInvalidHWID
	}
	return candidate, nil
}

// MaskHWID redacts the middle portion of an X-HWID for UI display and diagnostics.
func MaskHWID(hwid string) string {
	if len(hwid) <= 8 {
		return strings.Repeat("*", len(hwid))
	}
	return hwid[:4] + "****" + hwid[len(hwid)-4:]
}

// BuildHWIDHeaders builds the Remnawave/Happ device identification HTTP headers.
func BuildHWIDHeaders(hwid, deviceOS, verOS, deviceModel string) (http.Header, error) {
	if !ValidateHWID(hwid) {
		return nil, ErrInvalidHWID
	}
	h := make(http.Header)
	h.Set("X-HWID", hwid)
	for k, v := range map[string]string{"X-Device-OS": deviceOS, "X-Ver-OS": verOS, "X-Device-Model": deviceModel} {
		if trimmed := strings.TrimSpace(v); trimmed != "" {
			h.Set(k, trimmed)
		}
	}
	return h, nil
}

// AssessHTTPResponse evaluates HTTP status and Remnawave v3.0+ x-hwid-* headers
// BEFORE falling back to generic SUB_FETCH_FAIL (TDD v3.5 Rule 11).
func AssessHTTPResponse(statusCode int, headers http.Header, _ []byte) HwidHeaderAssessment {
	a := HwidHeaderAssessment{StatusCode: statusCode}
	if headers != nil {
		lowerHeaders := make(map[string]string, len(headers))
		overlayHTTPHeaders(headers, lowerHeaders)

		a.HwidActive = parseHeaderBool(lowerHeaders["x-hwid-active"])
		a.HwidMaxDevicesReached = parseHeaderBool(lowerHeaders["x-hwid-max-devices-reached"])
		a.HwidNotSupported = parseHeaderBool(lowerHeaders["x-hwid-not-supported"])
		if limStr := strings.TrimSpace(lowerHeaders["x-hwid-limit"]); limStr != "" {
			if lim, err := strconv.ParseUint(limStr, 10, 32); err == nil {
				a.HwidLimit = uint32(lim)
			}
		}
	}

	if statusCode == http.StatusNotFound {
		switch {
		case a.HwidMaxDevicesReached:
			a.TargetState = enginev1.ConnectionState_CONNECTION_STATE_ATTENTION
			a.ReasonCode = enginev1.ReasonCode_REASON_CODE_HWID_LIMIT
			a.IsAttention = true
		case a.HwidNotSupported:
			a.TargetState = enginev1.ConnectionState_CONNECTION_STATE_ATTENTION
			a.ReasonCode = enginev1.ReasonCode_REASON_CODE_SUB_STUB
			a.IsAttention = true
		case a.HwidActive:
			a.TargetState = enginev1.ConnectionState_CONNECTION_STATE_ATTENTION
			a.ReasonCode = enginev1.ReasonCode_REASON_CODE_HWID_LIMIT
			a.IsAttention = true
		default:
			a.ReasonCode = enginev1.ReasonCode_REASON_CODE_SUB_FETCH_FAIL
		}
		return a
	}

	if statusCode < 200 || statusCode >= 300 {
		a.ReasonCode = enginev1.ReasonCode_REASON_CODE_SUB_FETCH_FAIL
		return a
	}

	switch {
	case a.HwidMaxDevicesReached:
		a.TargetState = enginev1.ConnectionState_CONNECTION_STATE_ATTENTION
		a.ReasonCode = enginev1.ReasonCode_REASON_CODE_HWID_LIMIT
		a.IsAttention = true
	case a.HwidNotSupported:
		a.TargetState = enginev1.ConnectionState_CONNECTION_STATE_ATTENTION
		a.ReasonCode = enginev1.ReasonCode_REASON_CODE_SUB_STUB
		a.IsAttention = true
	}
	return a
}

func parseHeaderBool(raw string) bool {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "1", "true", "yes", "on":
		return true
	default:
		return false
	}
}
