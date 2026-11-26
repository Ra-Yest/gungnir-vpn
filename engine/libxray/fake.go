package libxray

import (
	"context"
	"fmt"
	"sync"
)

// FakeAdapter is a deterministic, thread-safe in-memory implementation of Adapter
// for downstream unit tests in engine/subscription, engine/patcher, engine/orchestrator,
// and engine/watchdog.
type FakeAdapter struct {
	mu           sync.Mutex
	state        XrayState
	pings        pingGuard
	nextPort     int
	lastRunCfg   string
	lastRunEnv   map[string]string
	lastTestCfg  string
	calls        []string
	PingBatchFn  func(ctx context.Context, req PingBatchRequest) ([]PingResult, error)
	TestXrayErr  error
	RunXrayErr   error
	StopXrayErr  error
	GeoDataStore map[string]GeoDataCount

	native *NativeAdapter
}

// NewFakeAdapter creates a deterministic FakeAdapter starting in StateStopped.
func NewFakeAdapter() *FakeAdapter {
	return &FakeAdapter{
		state:        StateStopped,
		nextPort:     20000,
		GeoDataStore: make(map[string]GeoDataCount),
		native:       NewNativeAdapter(),
	}
}

func (f *FakeAdapter) record(method string) {
	f.calls = append(f.calls, method)
}

func (f *FakeAdapter) recordCall(method string) {
	f.mu.Lock()
	f.calls = append(f.calls, method)
	f.mu.Unlock()
}

// Calls returns a copy of recorded method names in invocation order.
func (f *FakeAdapter) Calls() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := make([]string, len(f.calls))
	copy(out, f.calls)
	return out
}

// LastRunConfig returns the most recent configJSON passed to RunXray.
func (f *FakeAdapter) LastRunConfig() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastRunCfg
}

// LastTestConfig returns the most recent configJSON passed to TestXray.
func (f *FakeAdapter) LastTestConfig() string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lastTestCfg
}

// GetFreePorts returns deterministic ephemeral ports starting from 20000,
// honoring excludePorts and never returning 10808 or 10809.
func (f *FakeAdapter) GetFreePorts(count int, excludePorts []int) ([]int, error) {
	if count < 0 {
		return nil, fmt.Errorf("%w: count must be non-negative", ErrInvalidInput)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record("getFreePorts")

	excluded := buildExcludedSet(excludePorts)

	ports := make([]int, 0, count)
	for len(ports) < count {
		p := f.nextPort
		f.nextPort++
		if f.nextPort > 60000 {
			f.nextPort = 20000
		}
		if _, blocked := excluded[p]; blocked {
			continue
		}
		excluded[p] = struct{}{}
		ports = append(ports, p)
	}
	return ports, nil
}

// DecodeSubscriptionText delegates to the pure-Go decoder.
func (f *FakeAdapter) DecodeSubscriptionText(text string, agePrivateKey string) (string, error) {
	f.recordCall("decodeSubscriptionText")
	return f.native.DecodeSubscriptionText(text, agePrivateKey)
}

// ConvertShareLinksToXrayJson delegates to the pure-Go converter.
func (f *FakeAdapter) ConvertShareLinksToXrayJson(shareLinks string) (string, error) {
	f.recordCall("convertShareLinksToXrayJson")
	return f.native.ConvertShareLinksToXrayJson(shareLinks)
}

// ConvertXrayJsonToShareLinks delegates to the pure-Go converter.
func (f *FakeAdapter) ConvertXrayJsonToShareLinks(xrayJson string) (string, error) {
	f.recordCall("convertXrayJsonToShareLinks")
	return f.native.ConvertXrayJsonToShareLinks(xrayJson)
}

// GenerateAgeKeyPair returns a deterministic valid-format Age keypair.
func (f *FakeAdapter) GenerateAgeKeyPair() (AgeKeyPair, error) {
	f.recordCall("generateAgeKeyPair")
	return f.native.GenerateAgeKeyPair()
}

// CountGeoData returns pre-seeded GeoDataStore entries or falls back to filesystem stat.
func (f *FakeAdapter) CountGeoData(geoDir string, name string) (GeoDataCount, error) {
	f.mu.Lock()
	f.record("countGeoData")
	if entry, ok := f.GeoDataStore[name]; ok {
		f.mu.Unlock()
		return entry, nil
	}
	f.mu.Unlock()
	return f.native.CountGeoData(geoDir, name)
}

// PingBatch enforces lifecycle-lock and returns deterministic results (or calls PingBatchFn).
func (f *FakeAdapter) PingBatch(ctx context.Context, req PingBatchRequest) ([]PingResult, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	f.mu.Lock()
	f.record("pingBatch")
	if f.state == StateRunning || f.pings.pending > 0 {
		f.mu.Unlock()
		return nil, ErrXrayRunning
	}
	if err := validatePingBatchRequest(req); err != nil {
		f.mu.Unlock()
		return nil, err
	}
	f.pings.enter()
	fn := f.PingBatchFn
	f.mu.Unlock()

	defer func() {
		f.mu.Lock()
		f.pings.leave()
		f.mu.Unlock()
	}()

	if fn != nil {
		return fn(ctx, req)
	}
	out := make([]PingResult, len(req.Configs))
	for i := range req.Configs {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		out[i] = PingResult{
			Success: true,
			DelayMs: int64(25 + i*10),
		}
	}
	return out, nil
}

// TestXray enforces lifecycle-lock and validates configJSON.
func (f *FakeAdapter) TestXray(ctx context.Context, configJSON string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record("testXray")

	if f.state == StateRunning {
		return ErrXrayRunning
	}
	f.lastTestCfg = configJSON
	if f.TestXrayErr != nil {
		return f.TestXrayErr
	}
	return validateXrayConfigJSON(configJSON)
}

// RunXray transitions FakeAdapter to StateRunning.
func (f *FakeAdapter) RunXray(ctx context.Context, configJSON string, env map[string]string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := validateXrayConfigJSON(configJSON); err != nil {
		return err
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record("runXray")

	if err := f.pings.waitAndClaimRun(ctx, &f.mu, &f.state); err != nil {
		return err
	}
	if f.RunXrayErr != nil {
		return f.RunXrayErr
	}
	f.state = StateRunning
	f.lastRunCfg = configJSON
	if len(env) > 0 {
		f.lastRunEnv = make(map[string]string, len(env))
		for k, v := range env {
			f.lastRunEnv[k] = v
		}
	} else {
		f.lastRunEnv = nil
	}
	return nil
}

// StopXray transitions FakeAdapter to StateStopped and releases lifecycle-lock.
func (f *FakeAdapter) StopXray() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record("stopXray")
	if f.StopXrayErr != nil {
		return f.StopXrayErr
	}
	f.state = StateStopped
	f.lastRunEnv = nil
	return nil
}

// XrayVersion returns the pinned Xray-core version string.
func (f *FakeAdapter) XrayVersion() (string, error) {
	f.recordCall("xrayVersion")
	return XrayCoreVersion, nil
}

// GetXrayState returns the current FakeAdapter lifecycle state.
func (f *FakeAdapter) GetXrayState() XrayState {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.record("getXrayState")
	return f.state
}
