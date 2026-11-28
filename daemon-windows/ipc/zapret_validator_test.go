//go:build windows

package ipc

import (
	"fmt"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
)

func TestValidatorAcceptsAllFlowsealManifestIDsIncludingALT13(t *testing.T) {
	v := NewValidator(nil)

	validIDs := []string{
		"general",
		"general-alt",
		"general-alt2",
		"general-alt7",
		"general-alt10",
		"general-alt13",
		"general-fake-tls-auto",
	}
	for i, id := range validIDs {
		reqID := fmt.Sprintf("req-zapret-ok-%d", i)
		errEnv := v.ValidateEnvelope(&enginev1.EngineEnvelope{
			RequestId: reqID,
			Body: &enginev1.EngineEnvelope_Request{
				Request: &enginev1.EngineRequest{
					Method: &enginev1.EngineRequest_SetZapretConfig{
						SetZapretConfig: &enginev1.SetZapretConfigRequest{
							StrategyId:     id,
							GameFilterMode: enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_RTMP_SAFE,
							IpsetMode:      enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_LIST,
						},
					},
				},
			},
		})
		if errEnv != nil {
			t.Fatalf("expected manifest strategy %q to pass validation, got %+v", id, errEnv)
		}
	}

	badIDs := []string{
		"",
		"--dpi-desync=fake",
		`-wf-tcp=80`,
		`..\..\bin\cmd.exe`,
		"general/alt",
		"unknown-alt99",
	}
	for i, bad := range badIDs {
		reqID := fmt.Sprintf("req-zapret-bad-%d", i)
		errEnv := v.ValidateEnvelope(&enginev1.EngineEnvelope{
			RequestId: reqID,
			Body: &enginev1.EngineEnvelope_Request{
				Request: &enginev1.EngineRequest{
					Method: &enginev1.EngineRequest_SetZapretConfig{
						SetZapretConfig: &enginev1.SetZapretConfigRequest{
							StrategyId: bad,
						},
					},
				},
			},
		})
		if errEnv == nil || errEnv.GetRequestId() != reqID ||
			errEnv.GetResponse().GetError().GetCode() != enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT {
			t.Fatalf("expected %q to fail with INVALID_ARGUMENT preserving %q, got %+v", bad, reqID, errEnv)
		}
	}
}
