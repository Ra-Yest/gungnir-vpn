package subscription

import (
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"fmt"
	"net/http"
	"strings"
)

const (
	// MinHWIDLength is the minimum length accepted by Remnawave v3.0+ (/^[a-zA-Z0-9=-]{10,64}$/).
	MinHWIDLength = 10
	// MaxHWIDLength is the maximum length accepted by Remnawave v3.0+ (/^[a-zA-Z0-9=-]{10,64}$/).
	MaxHWIDLength = 64
	// DefaultHWIDLength is the default length for generated X-HWID values.
	DefaultHWIDLength = 32
)

const hwidAlphabet = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789-"

// DeviceHeaders holds the Remnawave v3.0+ device identification headers sent on subscription requests.
type DeviceHeaders struct {
	HWID        string
	DeviceOS    string
	VerOS       string
	DeviceModel string
}

// HTTPHeaders returns an http.Header containing the populated X-* device headers.
func (d DeviceHeaders) HTTPHeaders() http.Header {
	h := make(http.Header)
	if d.HWID != "" {
		h.Set("X-HWID", d.HWID)
	}
	if d.DeviceOS != "" {
		h.Set("X-Device-OS", d.DeviceOS)
	}
	if d.VerOS != "" {
		h.Set("X-Ver-OS", d.VerOS)
	}
	if d.DeviceModel != "" {
		h.Set("X-Device-Model", d.DeviceModel)
	}
	return h
}

// Validate checks that HWID conforms to /^[a-zA-Z0-9=-]{10,64}$/.
func (d DeviceHeaders) Validate() error {
	if !IsValidHWID(d.HWID) {
		return fmt.Errorf("invalid X-HWID: must match /^[a-zA-Z0-9=-]{10,64}$/")
	}
	return nil
}

// IsValidHWID reports whether s matches /^[a-zA-Z0-9=-]{10,64}$/.
func IsValidHWID(s string) bool {
	if len(s) < MinHWIDLength || len(s) > MaxHWIDLength {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		isLower := c >= 'a' && c <= 'z'
		isUpper := c >= 'A' && c <= 'Z'
		isDigit := c >= '0' && c <= '9'
		isPunct := c == '=' || c == '-'
		if !isLower && !isUpper && !isDigit && !isPunct {
			return false
		}
	}
	return true
}

// GenerateHWID generates a cryptographically random X-HWID matching /^[a-zA-Z0-9=-]{10,64}$/.
func GenerateHWID() (string, error) {
	buf := make([]byte, DefaultHWIDLength)
	if _, err := rand.Read(buf); err != nil {
		return "", fmt.Errorf("generate hwid: %w", err)
	}
	out := make([]byte, DefaultHWIDLength)
	for i, b := range buf {
		out[i] = hwidAlphabet[int(b)%len(hwidAlphabet)]
	}
	return string(out), nil
}

// DeriveHWID deterministically derives a valid X-HWID from a non-empty device seed.
func DeriveHWID(seed string) (string, error) {
	seed = strings.TrimSpace(seed)
	if seed == "" {
		return "", errors.New("derive hwid: empty seed")
	}
	sum := sha256.Sum256([]byte(seed))
	out := make([]byte, DefaultHWIDLength)
	for i := 0; i < DefaultHWIDLength; i++ {
		out[i] = hwidAlphabet[int(sum[i])%len(hwidAlphabet)]
	}
	return string(out), nil
}

// MaskHWID masks an HWID for safe display in UI and logs, preserving enough
// characters for support identification while hiding most of short values.
func MaskHWID(hwid string) string {
	n := len(hwid)
	switch {
	case n == 0:
		return ""
	case n <= 4:
		return strings.Repeat("*", n)
	case n <= 8:
		return hwid[:1] + "****" + hwid[n-1:]
	case n <= 12:
		return hwid[:2] + "****" + hwid[n-2:]
	default:
		return hwid[:4] + "****" + hwid[n-4:]
	}
}
