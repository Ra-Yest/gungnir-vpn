package subscription

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

// HTTP404Inspection describes the classified result of inspecting an HTTP 404
// subscription response for Remnawave v3.0+ x-hwid-* headers.
type HTTP404Inspection struct {
	ReasonCode rpc.ReasonCode
	State      rpc.ConnectionState
	HWIDInfo   *rpc.HwidDeviceInfo
	Metadata   HappMetadata
}

// InspectHTTP404 inspects HTTP 404 response headers for Remnawave v3.0+ x-hwid-*
// flags before falling back to SUB_FETCH_FAIL.
//
// DeviceHeaders is used to populate required HwidDeviceInfo fields (deviceModel,
// deviceOs, maskedHwid) for the UI reason card.
func InspectHTTP404(headers http.Header, device DeviceHeaders) HTTP404Inspection {
	meta := ParseHappHeaders(headers)
	res := HTTP404Inspection{
		ReasonCode: rpc.ReasonSubFetchFail,
		State:      rpc.ConnectionStateIdle,
		Metadata:   meta,
	}
	if headers == nil {
		return res
	}

	activeVal, hasActive := headerLookup(headers, "x-hwid-active")
	notSupportedVal, hasNotSupported := headerLookup(headers, "x-hwid-not-supported")
	limitVal, hasLimit := headerLookup(headers, "x-hwid-limit")
	maxReachedVal, hasMaxReached := headerLookup(headers, "x-hwid-max-devices-reached")

	if !hasActive && !hasNotSupported && !hasLimit && !hasMaxReached {
		return res
	}

	active := parseHeaderBool(activeVal)
	notSupported := parseHeaderBool(notSupportedVal)
	maxReached := parseHeaderBool(maxReachedVal)

	var limitPtr *int64
	if hasLimit {
		if parsed, err := strconv.ParseInt(strings.TrimSpace(limitVal), 10, 64); err == nil && parsed >= 0 {
			limitPtr = &parsed
		}
	}

	info := &rpc.HwidDeviceInfo{
		DeviceModel:       device.DeviceModel,
		DeviceOS:          device.DeviceOS,
		MaskedHWID:        MaskHWID(device.HWID),
		HWIDLimit:         limitPtr,
		MaxDevicesReached: maxReached,
	}

	switch {
	case maxReached:
		res.ReasonCode = rpc.ReasonHwidLimit
		res.State = rpc.ConnectionStateAttention
		res.HWIDInfo = info
	case notSupported:
		res.ReasonCode = rpc.ReasonSubStub
		res.State = rpc.ConnectionStateAttention
		res.HWIDInfo = info
	case hasActive && !active:
		res.ReasonCode = rpc.ReasonSubStub
		res.State = rpc.ConnectionStateAttention
		res.HWIDInfo = info
	case active && limitPtr != nil:
		res.ReasonCode = rpc.ReasonHwidLimit
		res.State = rpc.ConnectionStateAttention
		res.HWIDInfo = info
	}

	return res
}

func headerLookup(headers http.Header, key string) (string, bool) {
	if headers == nil {
		return "", false
	}
	if vals := headers.Values(key); len(vals) > 0 {
		return vals[0], true
	}
	for k, vals := range headers {
		if strings.EqualFold(k, key) && len(vals) > 0 {
			return vals[0], true
		}
	}
	return "", false
}
