// Package subscription implements Remnawave v3.0+ HWID generation/validation,
// HTTP 404 x-hwid-* inspection, and Happ metadata parsing.
package subscription

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"net/http"
	"regexp"
	"strings"
)

var hwidPattern = regexp.MustCompile(`^[a-zA-Z0-9=-]{10,64}$`)

// ValidateHWID reports whether hwid strictly matches /^[a-zA-Z0-9=-]{10,64}$/.
func ValidateHWID(hwid string) bool { return hwidPattern.MatchString(hwid) }

// DeriveHWID deterministically derives a valid X-HWID from non-empty seeds,
// or generates a random 32-char hex HWID via crypto/rand when no seed is given.
func DeriveHWID(seeds ...string) string {
	h, hasSeed := sha256.New(), false
	for _, s := range seeds {
		if t := strings.TrimSpace(s); t != "" {
			hasSeed = true
			h.Write([]byte(t))
			h.Write([]byte{0})
		}
	}
	if !hasSeed {
		var buf [16]byte
		if _, err := rand.Read(buf[:]); err == nil {
			return hex.EncodeToString(buf[:])
		}
		h.Write([]byte("gungnir-fallback-hwid"))
	}
	return hex.EncodeToString(h.Sum(nil)[:24])
}

// MaskHWID returns a privacy-safe representation of hwid for logs and UI IPC.
func MaskHWID(hwid string) string {
	if len(hwid) <= 8 {
		return "****"
	}
	return hwid[:4] + "****" + hwid[len(hwid)-4:]
}

// DeviceHeaders holds Remnawave v3.0+ device identification headers.
type DeviceHeaders struct{ HWID, DeviceOS, VerOS, DeviceModel string }

// ApplyTo populates h with valid X-HWID and non-empty device headers.
func (d DeviceHeaders) ApplyTo(h http.Header) {
	if h == nil {
		return
	}
	if ValidateHWID(d.HWID) {
		h.Set("X-HWID", d.HWID)
	}
	for k, v := range map[string]string{"X-Device-OS": d.DeviceOS, "X-Ver-OS": d.VerOS, "X-Device-Model": d.DeviceModel} {
		if t := strings.TrimSpace(v); t != "" {
			h.Set(k, t)
		}
	}
}
