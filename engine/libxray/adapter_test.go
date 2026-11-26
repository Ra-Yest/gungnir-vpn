package libxray

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"
)

// Compile-time interface satisfaction checks.
var (
	_ Adapter = (*NativeAdapter)(nil)
	_ Adapter = (*FakeAdapter)(nil)
)

func TestStrict12MethodContract(t *testing.T) {
	iface := reflect.TypeOf((*Adapter)(nil)).Elem()
	if got := iface.NumMethod(); got != 12 {
		t.Fatalf("Adapter must expose strictly 12 methods, got %d", got)
	}

	expected := map[string]bool{
		"GetFreePorts":                true,
		"DecodeSubscriptionText":      true,
		"ConvertShareLinksToXrayJson": true,
		"ConvertXrayJsonToShareLinks": true,
		"GenerateAgeKeyPair":          true,
		"CountGeoData":                true,
		"PingBatch":                   true,
		"TestXray":                    true,
		"RunXray":                     true,
		"StopXray":                    true,
		"XrayVersion":                 true,
		"GetXrayState":                true,
	}
	forbidden := []string{"Metrics", "metrics", "SetTunFd", "QueryStats", "queryStats"}

	for i := 0; i < iface.NumMethod(); i++ {
		name := iface.Method(i).Name
		if !expected[name] {
			t.Errorf("unexpected method on Adapter: %s", name)
		}
		delete(expected, name)
	}
	for missing := range expected {
		t.Errorf("missing required method on Adapter: %s", missing)
	}
	for _, f := range forbidden {
		if _, ok := iface.MethodByName(f); ok {
			t.Errorf("forbidden method %s must not exist on Adapter", f)
		}
	}
}

func TestConvertShareLinksToXrayJson_RealFixture(t *testing.T) {
	rawB64, err := os.ReadFile(filepath.Join("..", "..", "testdata", "fixtures", "real-sub-01-b64.txt"))
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}

	adapter := NewNativeAdapter()
	decoded, err := adapter.DecodeSubscriptionText(string(rawB64), "")
	if err != nil {
		t.Fatalf("DecodeSubscriptionText: %v", err)
	}

	xrayJSON, err := adapter.ConvertShareLinksToXrayJson(decoded)
	if err != nil {
		t.Fatalf("ConvertShareLinksToXrayJson: %v", err)
	}

	// Idempotency: calling ConvertShareLinksToXrayJson again produces identical JSON.
	xrayJSON2, err := adapter.ConvertShareLinksToXrayJson(decoded)
	if err != nil {
		t.Fatalf("repeat ConvertShareLinksToXrayJson: %v", err)
	}
	if xrayJSON != xrayJSON2 {
		t.Fatalf("ConvertShareLinksToXrayJson is not deterministic across repeat calls")
	}

	var doc struct {
		Outbounds []struct {
			Tag      string `json:"tag"`
			Protocol string `json:"protocol"`
			Remarks  string `json:"remarks"`
			Settings struct {
				Vnext []struct {
					Address string `json:"address"`
					Port    int    `json:"port"`
					Users   []struct {
						ID         string `json:"id"`
						Encryption string `json:"encryption"`
						Flow       string `json:"flow"`
					} `json:"users"`
				} `json:"vnext"`
			} `json:"settings"`
			StreamSettings struct {
				Network         string `json:"network"`
				Security        string `json:"security"`
				RealitySettings *struct {
					ServerName  string `json:"serverName"`
					Fingerprint string `json:"fingerprint"`
					PublicKey   string `json:"publicKey"`
					ShortID     string `json:"shortId"`
				} `json:"realitySettings"`
				TLSSettings *struct {
					ServerName  string   `json:"serverName"`
					Fingerprint string   `json:"fingerprint"`
					ALPN        []string `json:"alpn"`
				} `json:"tlsSettings"`
				WSSettings *struct {
					Path    string            `json:"path"`
					Host    string            `json:"host"`
					Headers map[string]string `json:"headers"`
				} `json:"wsSettings"`
				XHTTPSettings *struct {
					Path string `json:"path"`
					Mode string `json:"mode"`
				} `json:"xhttpSettings"`
				GRPCSettings *struct {
					ServiceName string `json:"serviceName"`
					Mode        string `json:"mode"`
				} `json:"grpcSettings"`
				Finalmask *struct {
					TCP []struct {
						Type     string            `json:"type"`
						Settings map[string]string `json:"settings"`
					} `json:"tcp"`
				} `json:"finalmask"`
			} `json:"streamSettings"`
		} `json:"outbounds"`
	}
	if err := json.Unmarshal([]byte(xrayJSON), &doc); err != nil {
		t.Fatalf("unmarshal converted xray json: %v", err)
	}

	if got := len(doc.Outbounds); got != 36 {
		t.Fatalf("expected 36 outbounds, got %d", got)
	}

	transports := map[string]int{}
	securities := map[string]int{}
	finalmaskTCPCount := 0
	for _, ob := range doc.Outbounds {
		if ob.Protocol != "vless" {
			t.Errorf("expected vless protocol, got %q", ob.Protocol)
		}
		transports[ob.StreamSettings.Network]++
		securities[ob.StreamSettings.Security]++
		if ob.StreamSettings.Finalmask != nil && len(ob.StreamSettings.Finalmask.TCP) > 0 {
			finalmaskTCPCount++
		}
	}

	if transports["tcp"] != 30 || transports["ws"] != 3 || transports["xhttp"] != 1 || transports["grpc"] != 2 {
		t.Fatalf("unexpected transport counts: %+v", transports)
	}
	if securities["reality"] != 32 || securities["tls"] != 4 {
		t.Fatalf("unexpected security counts: %+v", securities)
	}
	if finalmaskTCPCount != 29 {
		t.Fatalf("expected 29 finalmask.tcp entries, got %d", finalmaskTCPCount)
	}

	// Line 1: reality + tcp + flow + fm + remarks
	ob1 := doc.Outbounds[0]
	if ob1.Remarks != "🇪🇺Авто-выбор | WI-FI/LTE" {
		t.Errorf("line 1 remarks = %q", ob1.Remarks)
	}
	if ob1.Settings.Vnext[0].Address != "node-01.example.invalid" || ob1.Settings.Vnext[0].Port != 6443 {
		t.Errorf("line 1 endpoint = %s:%d", ob1.Settings.Vnext[0].Address, ob1.Settings.Vnext[0].Port)
	}
	if ob1.Settings.Vnext[0].Users[0].Flow != "xtls-rprx-vision" {
		t.Errorf("line 1 flow = %q", ob1.Settings.Vnext[0].Users[0].Flow)
	}
	if ob1.StreamSettings.RealitySettings == nil || ob1.StreamSettings.RealitySettings.ServerName != "firstvds.ru" {
		t.Errorf("line 1 realitySettings = %+v", ob1.StreamSettings.RealitySettings)
	}
	if ob1.StreamSettings.Finalmask == nil || ob1.StreamSettings.Finalmask.TCP[0].Settings["packets"] != "tlshello" {
		t.Errorf("line 1 finalmask = %+v", ob1.StreamSettings.Finalmask)
	}

	// Line 3 (index 2): trimmed leading/trailing whitespace in remarks
	ob3 := doc.Outbounds[2]
	if ob3.Remarks != "🇩🇪Germany #1 | WI-FI" {
		t.Errorf("line 3 trimmed remarks = %q", ob3.Remarks)
	}

	// Line 30 (index 29): ws + tls + alpn
	ob30 := doc.Outbounds[29]
	if ob30.StreamSettings.Network != "ws" || ob30.StreamSettings.Security != "tls" {
		t.Errorf("line 30 network/security = %s/%s", ob30.StreamSettings.Network, ob30.StreamSettings.Security)
	}
	if ob30.StreamSettings.WSSettings == nil || ob30.StreamSettings.WSSettings.Path != "/api/pay/0Jc2EeAszM" {
		t.Errorf("line 30 wsSettings = %+v", ob30.StreamSettings.WSSettings)
	}
	if ob30.StreamSettings.TLSSettings == nil || len(ob30.StreamSettings.TLSSettings.ALPN) != 1 || ob30.StreamSettings.TLSSettings.ALPN[0] != "http/1.1" {
		t.Errorf("line 30 tlsSettings = %+v", ob30.StreamSettings.TLSSettings)
	}

	// Line 34 (index 33): xhttp + reality
	ob34 := doc.Outbounds[33]
	if ob34.StreamSettings.Network != "xhttp" || ob34.StreamSettings.XHTTPSettings == nil {
		t.Fatalf("line 34 missing xhttpSettings")
	}
	if ob34.StreamSettings.XHTTPSettings.Path != "/api/v2/sync" || ob34.StreamSettings.XHTTPSettings.Mode != "stream-one" {
		t.Errorf("line 34 xhttpSettings = %+v", ob34.StreamSettings.XHTTPSettings)
	}

	// Line 35 (index 34): grpc + reality
	ob35 := doc.Outbounds[34]
	if ob35.StreamSettings.Network != "grpc" || ob35.StreamSettings.GRPCSettings == nil {
		t.Fatalf("line 35 missing grpcSettings")
	}
	if ob35.StreamSettings.GRPCSettings.ServiceName != "api5afb6e9da3" || ob35.StreamSettings.GRPCSettings.Mode != "gun" {
		t.Errorf("line 35 grpcSettings = %+v", ob35.StreamSettings.GRPCSettings)
	}

	// Line 36 (index 35): grpc + tls + alpn h2
	ob36 := doc.Outbounds[35]
	if ob36.StreamSettings.GRPCSettings == nil || ob36.StreamSettings.GRPCSettings.ServiceName != "api60798ef94d" {
		t.Errorf("line 36 grpcSettings = %+v", ob36.StreamSettings.GRPCSettings)
	}
	if ob36.StreamSettings.TLSSettings == nil || len(ob36.StreamSettings.TLSSettings.ALPN) != 1 || ob36.StreamSettings.TLSSettings.ALPN[0] != "h2" {
		t.Errorf("line 36 tlsSettings = %+v", ob36.StreamSettings.TLSSettings)
	}

	// Round-trip back to share links and re-convert
	roundTripLinks, err := adapter.ConvertXrayJsonToShareLinks(xrayJSON)
	if err != nil {
		t.Fatalf("ConvertXrayJsonToShareLinks: %v", err)
	}
	if got := len(strings.Split(roundTripLinks, "\n")); got != 36 {
		t.Fatalf("expected 36 round-trip share links, got %d", got)
	}
}

func TestLifecycleLock(t *testing.T) {
	adapters := []struct {
		name    string
		adapter Adapter
	}{
		{name: "native", adapter: NewNativeAdapter()},
		{name: "fake", adapter: NewFakeAdapter()},
	}

	validCfg := `{"outbounds":[{"tag":"proxy","protocol":"freedom"}]}`
	pingReq := PingBatchRequest{
		Configs: []string{validCfg},
		URL:     "https://www.gstatic.com/generate_204",
		Timeout: 2 * time.Second,
	}

	for _, tc := range adapters {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			if tc.adapter.GetXrayState() != StateStopped {
				t.Fatalf("initial state must be stopped, got %s", tc.adapter.GetXrayState())
			}
			if err := tc.adapter.TestXray(ctx, validCfg); err != nil {
				t.Fatalf("TestXray while stopped failed: %v", err)
			}

			if err := tc.adapter.RunXray(ctx, validCfg, map[string]string{"xray.tun.fd": "10"}); err != nil {
				t.Fatalf("RunXray failed: %v", err)
			}
			if tc.adapter.GetXrayState() != StateRunning {
				t.Fatalf("state after RunXray must be running, got %s", tc.adapter.GetXrayState())
			}

			// Duplicate RunXray must fail.
			if err := tc.adapter.RunXray(ctx, validCfg, nil); !errors.Is(err, ErrXrayAlreadyRunning) {
				t.Fatalf("expected ErrXrayAlreadyRunning, got %v", err)
			}

			// Lifecycle-lock rejects TestXray and PingBatch.
			if err := tc.adapter.TestXray(ctx, validCfg); !errors.Is(err, ErrXrayRunning) {
				t.Fatalf("TestXray while running: expected ErrXrayRunning, got %v", err)
			}
			if _, err := tc.adapter.PingBatch(ctx, pingReq); !errors.Is(err, ErrXrayRunning) {
				t.Fatalf("PingBatch while running: expected ErrXrayRunning, got %v", err)
			}

			// StopXray releases lifecycle-lock and is idempotent.
			if err := tc.adapter.StopXray(); err != nil {
				t.Fatalf("StopXray failed: %v", err)
			}
			if err := tc.adapter.StopXray(); err != nil {
				t.Fatalf("repeat StopXray idempotency failed: %v", err)
			}
			if tc.adapter.GetXrayState() != StateStopped {
				t.Fatalf("state after StopXray must be stopped, got %s", tc.adapter.GetXrayState())
			}

			// TestXray and PingBatch re-enabled after StopXray.
			if err := tc.adapter.TestXray(ctx, validCfg); err != nil {
				t.Fatalf("TestXray after StopXray failed: %v", err)
			}
			if _, err := tc.adapter.PingBatch(ctx, pingReq); err != nil {
				t.Fatalf("PingBatch after StopXray failed: %v", err)
			}
		})
	}
}

func TestGetFreePorts(t *testing.T) {
	adapters := []struct {
		name    string
		adapter Adapter
	}{
		{name: "native", adapter: NewNativeAdapter()},
		{name: "fake", adapter: NewFakeAdapter()},
	}

	for _, tc := range adapters {
		t.Run(tc.name, func(t *testing.T) {
			initial, err := tc.adapter.GetFreePorts(2, nil)
			if err != nil {
				t.Fatalf("GetFreePorts: %v", err)
			}
			if len(initial) != 2 || initial[0] == initial[1] {
				t.Fatalf("expected 2 distinct ports, got %v", initial)
			}

			exclude := []int{initial[0], initial[1], 20000, 20001, 20002}
			ports, err := tc.adapter.GetFreePorts(5, exclude)
			if err != nil {
				t.Fatalf("GetFreePorts with excludePorts: %v", err)
			}
			if len(ports) != 5 {
				t.Fatalf("expected 5 ports, got %d", len(ports))
			}

			excludedSet := map[int]bool{
				ReservedPortSOCKS: true,
				ReservedPortHTTP:  true,
			}
			for _, p := range exclude {
				excludedSet[p] = true
			}
			seen := map[int]bool{}
			for _, p := range ports {
				if p <= 0 || p > 65535 {
					t.Errorf("invalid port %d", p)
				}
				if excludedSet[p] {
					t.Errorf("allocated excluded/reserved port %d", p)
				}
				if seen[p] {
					t.Errorf("duplicate port %d", p)
				}
				seen[p] = true
			}

			if _, err := tc.adapter.GetFreePorts(-1, nil); !errors.Is(err, ErrInvalidInput) {
				t.Errorf("expected ErrInvalidInput for negative count, got %v", err)
			}
		})
	}
}

func TestNegativeAndUtilityMethods(t *testing.T) {
	a := NewNativeAdapter()
	ctx := context.Background()

	if ver, err := a.XrayVersion(); err != nil || ver != XrayCoreVersion {
		t.Errorf("XrayVersion = (%q, %v), want %q", ver, err, XrayCoreVersion)
	}

	kp, err := a.GenerateAgeKeyPair()
	if err != nil {
		t.Fatalf("GenerateAgeKeyPair: %v", err)
	}
	if !strings.HasPrefix(kp.PublicKey, "age1") || !strings.HasPrefix(kp.PrivateKey, "AGE-SECRET-KEY-1") {
		t.Errorf("unexpected age keypair format: %+v", kp)
	}

	if _, err := a.DecodeSubscriptionText("-----BEGIN AGE ENCRYPTED FILE-----\n...", ""); !errors.Is(err, ErrAgeNotSupported) {
		t.Errorf("expected ErrAgeNotSupported, got %v", err)
	}
	if _, err := a.DecodeSubscriptionText("   ", ""); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput for empty text, got %v", err)
	}
	if _, err := a.ConvertShareLinksToXrayJson("http://invalid.example"); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput for non-vless scheme, got %v", err)
	}
	if _, err := a.ConvertXrayJsonToShareLinks("{}"); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput for empty outbounds, got %v", err)
	}
	if err := a.TestXray(ctx, "{not-json"); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput for bad JSON, got %v", err)
	}

	// PingBatch rejects > 5 configs
	tooMany := PingBatchRequest{
		Configs: []string{`{}`, `{}`, `{}`, `{}`, `{}`, `{}`},
		URL:     "https://www.gstatic.com/generate_204",
		Timeout: time.Second,
	}
	if _, err := a.PingBatch(ctx, tooMany); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput for >5 configs, got %v", err)
	}

	// CountGeoData on existing temp file and missing file
	tmpDir := t.TempDir()
	geoPath := filepath.Join(tmpDir, "geosite.dat")
	if err := os.WriteFile(geoPath, []byte("geodata"), 0o600); err != nil {
		t.Fatal(err)
	}
	gotGeo, err := a.CountGeoData(tmpDir, "geosite.dat")
	if err != nil || !gotGeo.Exists || gotGeo.SizeBytes != 7 {
		t.Errorf("CountGeoData existing = (%+v, %v)", gotGeo, err)
	}
	missingGeo, err := a.CountGeoData(tmpDir, "missing.dat")
	if err != nil || missingGeo.Exists {
		t.Errorf("CountGeoData missing = (%+v, %v)", missingGeo, err)
	}
}

func TestConcurrencyRaceSafety(t *testing.T) {
	fake := NewFakeAdapter()
	native := NewNativeAdapter()
	cfg := `{"outbounds":[{"tag":"proxy","protocol":"freedom"}]}`
	ctx := context.Background()

	for _, adapter := range []Adapter{fake, native} {
		var wg sync.WaitGroup
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func(id int) {
				defer wg.Done()
				for j := 0; j < 20; j++ {
					switch (id + j) % 5 {
					case 0:
						_ = adapter.RunXray(ctx, cfg, nil)
					case 1:
						_ = adapter.StopXray()
					case 2:
						_ = adapter.TestXray(ctx, cfg)
					case 3:
						_, _ = adapter.PingBatch(ctx, PingBatchRequest{
							Configs: []string{cfg},
							URL:     "https://www.gstatic.com/generate_204",
							Timeout: time.Second,
						})
					case 4:
						_ = adapter.GetXrayState()
						_, _ = adapter.GetFreePorts(1, nil)
					}
				}
			}(i)
		}
		wg.Wait()
		_ = adapter.StopXray()
	}
}

func TestFakeAdapterPingBatchValidationParity(t *testing.T) {
	fake := NewFakeAdapter()
	validCfg := `{"outbounds":[{"tag":"proxy","protocol":"freedom"}]}`
	ctx := context.Background()

	cancelledCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, err := fake.PingBatch(cancelledCtx, PingBatchRequest{
		Configs: []string{validCfg},
		URL:     "https://www.gstatic.com/generate_204",
		Timeout: time.Second,
	}); !errors.Is(err, context.Canceled) {
		t.Errorf("expected context.Canceled, got %v", err)
	}

	if _, err := fake.PingBatch(ctx, PingBatchRequest{
		Configs: []string{validCfg},
		URL:     "   ",
		Timeout: time.Second,
	}); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput for empty URL, got %v", err)
	}

	if _, err := fake.PingBatch(ctx, PingBatchRequest{
		Configs: []string{validCfg},
		URL:     "https://www.gstatic.com/generate_204",
		Timeout: 0,
	}); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput for non-positive Timeout, got %v", err)
	}

	if _, err := fake.PingBatch(ctx, PingBatchRequest{
		Configs: []string{"{bad-json"},
		URL:     "https://www.gstatic.com/generate_204",
		Timeout: time.Second,
	}); !errors.Is(err, ErrInvalidInput) {
		t.Errorf("expected ErrInvalidInput for invalid JSON config, got %v", err)
	}

	oversized := strings.Repeat(" ", MaxEnvelopeBytes+1)
	if _, err := fake.PingBatch(ctx, PingBatchRequest{
		Configs: []string{oversized},
		URL:     "https://www.gstatic.com/generate_204",
		Timeout: time.Second,
	}); !errors.Is(err, ErrEnvelopeTooLarge) {
		t.Errorf("expected ErrEnvelopeTooLarge, got %v", err)
	}
}

func TestRunXrayCannotEnterRunningWhilePingBatchInFlight(t *testing.T) {
	validCfg := `{"outbounds":[{"tag":"proxy","protocol":"freedom"}]}`
	pingReq := PingBatchRequest{
		Configs: []string{validCfg},
		URL:     "https://www.gstatic.com/generate_204",
		Timeout: time.Second,
	}

	runGateTest := func(t *testing.T, name string, setup func(onEnter func(context.Context)) Adapter) {
		t.Helper()
		t.Run(name+"_gate", func(t *testing.T) {
			entered := make(chan struct{})
			release := make(chan struct{})
			var once sync.Once
			adapter := setup(func(ctx context.Context) {
				once.Do(func() { close(entered) })
				select {
				case <-release:
				case <-ctx.Done():
				}
			})

			pingErrCh := make(chan error, 1)
			go func() {
				_, err := adapter.PingBatch(context.Background(), pingReq)
				pingErrCh <- err
			}()

			<-entered

			// While PingBatch is in-flight, RunXray with a short deadline must NOT enter StateRunning.
			shortCtx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
			defer cancel()
			if err := adapter.RunXray(shortCtx, validCfg, nil); !errors.Is(err, context.DeadlineExceeded) {
				close(release)
				t.Fatalf("expected RunXray to wait and hit context.DeadlineExceeded while PingBatch in-flight, got %v", err)
			}
			if got := adapter.GetXrayState(); got != StateStopped {
				close(release)
				t.Fatalf("state transitioned to %s while PingBatch was in-flight", got)
			}

			// A RunXray waiting on background ctx must wait until PingBatch finishes, then transition.
			runErrCh := make(chan error, 1)
			go func() {
				runErrCh <- adapter.RunXray(context.Background(), validCfg, nil)
			}()
			time.Sleep(20 * time.Millisecond)
			if got := adapter.GetXrayState(); got != StateStopped {
				close(release)
				t.Fatalf("state became %s before PingBatch completed", got)
			}

			close(release)
			if err := <-pingErrCh; err != nil {
				t.Fatalf("PingBatch failed: %v", err)
			}
			if err := <-runErrCh; err != nil {
				t.Fatalf("RunXray after PingBatch failed: %v", err)
			}
			if got := adapter.GetXrayState(); got != StateRunning {
				t.Fatalf("expected StateRunning after RunXray completed, got %s", got)
			}
			_ = adapter.StopXray()
		})
	}

	runGateTest(t, "native", func(onEnter func(context.Context)) Adapter {
		n := NewNativeAdapter()
		n.pingHandler = func(ctx context.Context, req PingBatchRequest) ([]PingResult, error) {
			onEnter(ctx)
			return []PingResult{{Success: true, DelayMs: 10}}, nil
		}
		return n
	})
	runGateTest(t, "fake", func(onEnter func(context.Context)) Adapter {
		f := NewFakeAdapter()
		f.PingBatchFn = func(ctx context.Context, req PingBatchRequest) ([]PingResult, error) {
			onEnter(ctx)
			return []PingResult{{Success: true, DelayMs: 10}}, nil
		}
		return f
	})

	// Stress race check: verify PingBatch never observes StateRunning while executing.
	for _, tc := range []struct {
		name  string
		build func(onStep func()) Adapter
	}{
		{
			name: "native_stress",
			build: func(onStep func()) Adapter {
				n := NewNativeAdapter()
				n.pingHandler = func(ctx context.Context, req PingBatchRequest) ([]PingResult, error) {
					onStep()
					time.Sleep(2 * time.Millisecond)
					onStep()
					return []PingResult{{Success: true, DelayMs: 15}}, nil
				}
				return n
			},
		},
		{
			name: "fake_stress",
			build: func(onStep func()) Adapter {
				f := NewFakeAdapter()
				f.PingBatchFn = func(ctx context.Context, req PingBatchRequest) ([]PingResult, error) {
					onStep()
					time.Sleep(2 * time.Millisecond)
					onStep()
					return []PingResult{{Success: true, DelayMs: 15}}, nil
				}
				return f
			},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var adapter Adapter
			adapter = tc.build(func() {
				if adapter.GetXrayState() == StateRunning {
					t.Errorf("RunXray entered StateRunning concurrently with in-flight PingBatch")
				}
			})

			var wg sync.WaitGroup
			for i := 0; i < 6; i++ {
				wg.Add(1)
				go func(id int) {
					defer wg.Done()
					for j := 0; j < 20; j++ {
						if (id+j)%2 == 0 {
							_, _ = adapter.PingBatch(context.Background(), pingReq)
						} else {
							_ = adapter.RunXray(context.Background(), validCfg, nil)
							_ = adapter.StopXray()
						}
					}
				}(i)
			}
			wg.Wait()
			_ = adapter.StopXray()
		})
	}
}
