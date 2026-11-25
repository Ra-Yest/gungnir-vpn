package subscription

import (
	"errors"
	"fmt"
	"math"
	"net/http"
	"strconv"
	"strings"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
)

const (
	secondsPerHour int64 = 3600
	secondsPerDay  int64 = 86400
	renewWindowSec int64 = 3 * secondsPerDay
)

var (
	ErrInvalidHTTPDate = errors.New("subscription: invalid HTTP Date header")
	ErrInvalidUserinfo = errors.New("subscription: invalid Subscription-Userinfo header")
)

// ParseHTTPDate parses an HTTP Date header (RFC1123, RFC850, ANSI C) into Unix seconds.
func ParseHTTPDate(headerVal string) (int64, error) {
	trimmed := strings.TrimSpace(headerVal)
	if trimmed == "" {
		return 0, fmt.Errorf("%w: empty value", ErrInvalidHTTPDate)
	}
	t, err := http.ParseTime(trimmed)
	if err != nil {
		return 0, fmt.Errorf("%w: %v", ErrInvalidHTTPDate, err)
	}
	return t.Unix(), nil
}

// ParseUserinfo parses a Happ/panel Subscription-Userinfo header such as:
// "upload=1073741824; download=4294967296; total=10737418240; expire=1795647600".
func ParseUserinfo(raw string) (Userinfo, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return Userinfo{}, nil
	}
	var out Userinfo
	for _, part := range strings.Split(trimmed, ";") {
		kv := strings.TrimSpace(part)
		if kv == "" {
			continue
		}
		eq := strings.IndexByte(kv, '=')
		if eq <= 0 {
			return Userinfo{}, fmt.Errorf("%w: malformed token %q", ErrInvalidUserinfo, kv)
		}
		key := strings.ToLower(strings.TrimSpace(kv[:eq]))
		valStr := strings.TrimSpace(kv[eq+1:])
		if valStr == "" {
			return Userinfo{}, fmt.Errorf("%w: empty value for %q", ErrInvalidUserinfo, key)
		}
		switch key {
		case "upload", "download", "total":
			v, err := strconv.ParseUint(valStr, 10, 64)
			if err != nil {
				return Userinfo{}, fmt.Errorf("%w: %s: %v", ErrInvalidUserinfo, key, err)
			}
			if key == "upload" {
				out.UploadBytes = v
			} else if key == "download" {
				out.DownloadBytes = v
			} else {
				out.TotalBytes = v
			}
			out.Present = true
		case "expire":
			v, err := strconv.ParseInt(valStr, 10, 64)
			if err != nil || v < 0 {
				return Userinfo{}, fmt.Errorf("%w: expire %q", ErrInvalidUserinfo, valStr)
			}
			out.ExpireUnix = v
			out.Present = true
		}
	}
	return out, nil
}

// ComputeExpiry computes expiry and quota status strictly from serverNowUnix
// (from the HTTP Date header), ignoring local device clocks.
//
// Invariants (C-SUB-EXPIRY-VAL):
//   - is_expired == (expire > 0 && serverNowUnix >= expire)
//   - When 0 < (expire - serverNowUnix) < 86400, is_expired MUST be false.
//   - When total == 0, is_unlimited is true, is_quota_exceeded is false, usage_percent is 0.
func ComputeExpiry(userinfo Userinfo, serverNowUnix int64, subExpire bool, subExpireButtonLink string) ExpiryStatus {
	status := ExpiryStatus{ServerNowUnix: serverNowUnix, ExpireUnix: userinfo.ExpireUnix}

	if userinfo.ExpireUnix > 0 && serverNowUnix > 0 {
		if serverNowUnix >= userinfo.ExpireUnix {
			status.IsExpired = true
		} else {
			rem := userinfo.ExpireUnix - serverNowUnix
			status.RemainingSeconds = rem
			status.DaysRemaining = int32(rem / secondsPerDay)
			status.HoursRemaining = int32((rem % secondsPerDay) / secondsPerHour)
		}
	}

	if userinfo.TotalBytes == 0 {
		status.IsUnlimited = true
	} else {
		used := saturatingAddUint64(userinfo.UploadBytes, userinfo.DownloadBytes)
		status.IsQuotaExceeded = used >= userinfo.TotalBytes
		status.UsagePercent = safeUsagePercent(used, userinfo.TotalBytes)
	}

	if subExpire || strings.TrimSpace(subExpireButtonLink) != "" {
		withinRenewWindow := userinfo.ExpireUnix > 0 && serverNowUnix > 0 && status.RemainingSeconds <= renewWindowSec
		status.ShowRenewButton = status.IsExpired || status.IsQuotaExceeded || withinRenewWindow
	}

	switch {
	case status.IsExpired:
		status.TargetReason = enginev1.ReasonCode_REASON_CODE_SUB_EXPIRED
	case status.IsQuotaExceeded:
		status.TargetReason = enginev1.ReasonCode_REASON_CODE_SUB_QUOTA
	default:
		status.TargetReason = enginev1.ReasonCode_REASON_CODE_UNSPECIFIED
	}
	return status
}

func saturatingAddUint64(a, b uint64) uint64 {
	if a > math.MaxUint64-b {
		return math.MaxUint64
	}
	return a + b
}

func safeUsagePercent(used, total uint64) uint32 {
	if total == 0 {
		return 0
	}
	if used >= total {
		return 100
	}
	if pct := uint64((float64(used) / float64(total)) * 100.0); pct <= 100 {
		return uint32(pct)
	}
	return 100
}
