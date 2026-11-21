package subscription

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

// HTTPErrorOutcome describes the mapped Attention/Error reason for a non-2xx
// subscription fetch response, including any Remnawave v3.0+ HWID metadata.
type HTTPErrorOutcome struct {
	StatusCode int
	ReasonCode rpc.ReasonCode
	HWIDInfo   *rpc.HwidDeviceInfo
	Metadata   HappMetadata
}

// InspectHTTPError inspects HTTP status and headers per Remnawave v3.0+ rules.
// On HTTP 404, x-hwid-* headers map to HWID_LIMIT or SUB_STUB before SUB_FETCH_FAIL.
func InspectHTTPError(statusCode int, headers http.Header) HTTPErrorOutcome {
	outcome := HTTPErrorOutcome{StatusCode: statusCode, ReasonCode: rpc.ReasonSubFetchFail, Metadata: ParseHappHeaders(headers)}
	if statusCode != http.StatusNotFound || headers == nil {
		return outcome
	}
	rawActive := strings.TrimSpace(headers.Get("x-hwid-active"))
	rawNotSupported := strings.TrimSpace(headers.Get("x-hwid-not-supported"))
	rawLimit := strings.TrimSpace(headers.Get("x-hwid-limit"))
	rawMaxReached := strings.TrimSpace(headers.Get("x-hwid-max-devices-reached"))
	if rawActive == "" && rawNotSupported == "" && rawLimit == "" && rawMaxReached == "" {
		return outcome
	}

	maxReached := parseHeaderBool(rawMaxReached)
	var limitPtr *int64
	if parsed, err := strconv.ParseInt(rawLimit, 10, 64); err == nil && rawLimit != "" && parsed >= 0 {
		limitPtr = &parsed
	}
	outcome.HWIDInfo = &rpc.HwidDeviceInfo{HWIDLimit: limitPtr, MaxDevicesReached: maxReached}

	switch {
	case maxReached:
		outcome.ReasonCode = rpc.ReasonHwidLimit
	case parseHeaderBool(rawNotSupported):
		outcome.ReasonCode = rpc.ReasonSubStub
	case parseHeaderBool(rawActive) && limitPtr != nil:
		outcome.ReasonCode = rpc.ReasonHwidLimit
	default:
		outcome.ReasonCode = rpc.ReasonSubStub
	}
	return outcome
}
