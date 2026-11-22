package patcher

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/Ra-Yest/gungnir-vpn/engine/libxray"
)

func TestApplyEnvironment_StripsUntrustedLogPaths(t *testing.T) {
	cfg := map[string]any{
		"log": map[string]any{
			"loglevel": "debug",
			"dnsLog":   true,
			"access":   `C:\Windows\System32\evil-access.log`,
			"error":    "/var/log/xray/error.log",
		},
		"outbounds": []any{
			map[string]any{"tag": "proxy-1", "protocol": "vless"},
		},
	}

	ports := AllocatedPorts{Probe: 26001, Metrics: 26002, API: 26003}
	creds := ProbeCredentials{Username: "u-sec", Password: "p-sec"}

	if _, err := ApplyEnvironment(cfg, Options{Platform: PlatformWindows}, ports, creds); err != nil {
		t.Fatalf("ApplyEnvironment failed: %v", err)
	}

	logCfg := asMap(cfg["log"])
	if logCfg == nil {
		t.Fatal("expected log config map after ApplyEnvironment")
	}
	if logCfg["loglevel"] != "warning" || logCfg["dnsLog"] != false {
		t.Fatalf("unexpected log config: %+v", logCfg)
	}
	if _, hasAccess := logCfg["access"]; hasAccess {
		t.Fatalf("expected log.access to be stripped, got %+v", logCfg)
	}
	if _, hasError := logCfg["error"]; hasError {
		t.Fatalf("expected log.error to be stripped, got %+v", logCfg)
	}

	trimmed, err := BuildTestXrayCopy(cfg)
	if err != nil {
		t.Fatalf("BuildTestXrayCopy failed: %v", err)
	}
	trimmedLog := asMap(trimmed["log"])
	if trimmedLog == nil {
		t.Fatal("expected log config map in BuildTestXrayCopy output")
	}
	if _, hasAccess := trimmedLog["access"]; hasAccess {
		t.Fatalf("expected log.access absent from BuildTestXrayCopy, got %+v", trimmedLog)
	}
	if _, hasError := trimmedLog["error"]; hasError {
		t.Fatalf("expected log.error absent from BuildTestXrayCopy, got %+v", trimmedLog)
	}

	fake := libxray.NewFakeAdapter()
	var sentJSON string
	fake.TestXrayFn = func(trimmedJSON string) error {
		sentJSON = trimmedJSON
		return nil
	}
	if err := RunTestXray(fake, cfg); err != nil {
		t.Fatalf("RunTestXray failed: %v", err)
	}
	var sent map[string]any
	if err := json.Unmarshal([]byte(sentJSON), &sent); err != nil {
		t.Fatalf("unmarshal sent testXray json: %v", err)
	}
	sentLog := asMap(sent["log"])
	if _, hasAccess := sentLog["access"]; hasAccess {
		t.Fatalf("expected log.access absent from RunTestXray payload, got %+v", sentLog)
	}
	if _, hasError := sentLog["error"]; hasError {
		t.Fatalf("expected log.error absent from RunTestXray payload, got %+v", sentLog)
	}
}

func TestBuildTestXrayCopy_RejectsNonObjectRouting(t *testing.T) {
	cases := []struct {
		name    string
		routing any
	}{
		{name: "string", routing: "bad"},
		{name: "number", routing: 123},
		{name: "array", routing: []any{"rule"}},
		{name: "bool", routing: true},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cfg := map[string]any{
				"routing": tc.routing,
			}
			_, err := BuildTestXrayCopy(cfg)
			if !IsConfigInvalid(err) {
				t.Fatalf("expected ConfigInvalidError, got %v", err)
			}
			if !strings.Contains(err.Error(), "routing must be an object") {
				t.Fatalf("expected 'routing must be an object' error, got %v", err)
			}

			fake := libxray.NewFakeAdapter()
			called := false
			fake.TestXrayFn = func(string) error {
				called = true
				return nil
			}
			err = RunTestXray(fake, cfg)
			if !IsConfigInvalid(err) {
				t.Fatalf("expected RunTestXray ConfigInvalidError, got %v", err)
			}
			if called {
				t.Fatal("adapter.TestXray must not be called when routing is not an object")
			}
		})
	}

	// Nil routing must remain allowed.
	trimmed, err := BuildTestXrayCopy(map[string]any{"routing": nil})
	if err != nil {
		t.Fatalf("expected nil routing to be accepted, got %v", err)
	}
	if trimmed["routing"] != nil {
		t.Fatalf("expected nil routing preserved as nil, got %#v", trimmed["routing"])
	}
}
