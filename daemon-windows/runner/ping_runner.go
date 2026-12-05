//go:build windows

package runner

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/watchdog"
)

const (
	pingStartupWaitTimeout = 1500 * time.Millisecond
	pingStartupPollStep    = 20 * time.Millisecond
	pingUserAgent          = "GungnirVPN-Ping/1.0"
)

// PingRunnerConfig configures real PingBatch probing via temporary xray.exe SOCKS5 instances.
type PingRunnerConfig struct {
	ExecutablePath string
	WorkDir        string
	Job            *JobObject
	Adapter        libxray.Adapter
	IsCoreRunning  func() bool
}

// PingRunner executes libxray.PingBatchRequest batches by spawning a temporary
// xray.exe instance (bound to the daemon Windows Job Object) with one local
// SOCKS5 inbound per candidate outbound, probing each via HTTP GET and measuring RTT.
type PingRunner struct {
	cfg PingRunnerConfig
}

// NewPingRunner constructs a PingRunner.
func NewPingRunner(cfg PingRunnerConfig) *PingRunner {
	if cfg.Adapter == nil {
		cfg.Adapter = libxray.NewNativeAdapter()
	}
	return &PingRunner{cfg: cfg}
}

// PingBatch probes up to 5 probeConfig JSON payloads concurrently through xray.exe.
func (r *PingRunner) PingBatch(ctx context.Context, req libxray.PingBatchRequest) ([]libxray.PingResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if r.cfg.IsCoreRunning != nil && r.cfg.IsCoreRunning() {
		return nil, libxray.ErrXrayRunning
	}

	exePath := strings.TrimSpace(r.cfg.ExecutablePath)
	if exePath == "" {
		return failedPingResults(len(req.Configs), "xray executable path is empty"), nil
	}
	if _, err := os.Stat(exePath); err != nil {
		return failedPingResults(len(req.Configs), fmt.Sprintf("xray executable unavailable: %v", err)), nil
	}

	results, err := r.runBatchProcess(ctx, exePath, req)
	if err == nil {
		return results, nil
	}
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if len(req.Configs) <= 1 {
		return failedPingResults(len(req.Configs), err.Error()), nil
	}

	// If one malformed config prevented the combined xray.exe batch from starting,
	// isolate each config individually so valid nodes still get real RTT measurements.
	out := make([]libxray.PingResult, len(req.Configs))
	for i, cfg := range req.Configs {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		singleReq := libxray.PingBatchRequest{
			Configs: []string{cfg},
			URL:     req.URL,
			Timeout: req.Timeout,
		}
		singleRes, sErr := r.runBatchProcess(ctx, exePath, singleReq)
		if sErr != nil {
			if ctx.Err() != nil {
				return nil, ctx.Err()
			}
			out[i] = libxray.PingResult{
				Success: false,
				DelayMs: -1,
				Code:    10000,
				Error:   sErr.Error(),
			}
			continue
		}
		out[i] = singleRes[0]
	}
	return out, nil
}

type pingEndpointSpec struct {
	port int
	user string
	pass string
}

func (r *PingRunner) runBatchProcess(ctx context.Context, exePath string, req libxray.PingBatchRequest) ([]libxray.PingResult, error) {
	n := len(req.Configs)
	ports, err := r.cfg.Adapter.GetFreePorts(n, nil)
	if err != nil {
		return nil, fmt.Errorf("ping: allocate ports: %w", err)
	}
	if len(ports) != n {
		return nil, fmt.Errorf("ping: expected %d ports, got %d", n, len(ports))
	}

	specs := make([]pingEndpointSpec, n)
	inbounds := make([]map[string]any, 0, n)
	allOutbounds := make([]any, 0, n*2)
	rules := make([]map[string]any, 0, n)

	for i, rawCfg := range req.Configs {
		user := randomHexToken(8)
		pass := randomHexToken(12)
		specs[i] = pingEndpointSpec{port: ports[i], user: user, pass: pass}

		prefixedOutbounds, targetTag, pErr := rewriteOutboundsForBatch(rawCfg, i)
		if pErr != nil {
			return nil, pErr
		}
		inboundTag := fmt.Sprintf("ping-in-%d", i)
		inbounds = append(inbounds, map[string]any{
			"tag":      inboundTag,
			"listen":   "127.0.0.1",
			"port":     ports[i],
			"protocol": "socks",
			"settings": map[string]any{
				"auth":     "password",
				"accounts": []map[string]string{{"user": user, "pass": pass}},
				"udp":      false,
			},
		})
		allOutbounds = append(allOutbounds, prefixedOutbounds...)
		rules = append(rules, map[string]any{
			"type":        "field",
			"inboundTag":  []string{inboundTag},
			"outboundTag": targetTag,
		})
	}

	combinedCfg := map[string]any{
		"log":       map[string]any{"loglevel": "none"},
		"inbounds":  inbounds,
		"outbounds": allOutbounds,
		"routing": map[string]any{
			"domainStrategy": "AsIs",
			"rules":          rules,
		},
	}
	cfgBytes, err := json.Marshal(combinedCfg)
	if err != nil {
		return nil, fmt.Errorf("ping: marshal combined config: %w", err)
	}

	workDir := strings.TrimSpace(r.cfg.WorkDir)
	if workDir == "" {
		workDir = os.TempDir()
	}
	if err := os.MkdirAll(workDir, 0o700); err != nil {
		return nil, fmt.Errorf("ping: create work dir: %w", err)
	}
	cfgFile, err := os.CreateTemp(workDir, "xray-ping-*.json")
	if err != nil {
		return nil, fmt.Errorf("ping: create temp config: %w", err)
	}
	cfgPath := cfgFile.Name()
	defer func() { _ = os.Remove(cfgPath) }()

	if _, err := cfgFile.Write(cfgBytes); err != nil {
		_ = cfgFile.Close()
		return nil, fmt.Errorf("ping: write temp config: %w", err)
	}
	if err := cfgFile.Close(); err != nil {
		return nil, fmt.Errorf("ping: close temp config: %w", err)
	}

	job := r.cfg.Job
	var ownedJob *JobObject
	if job == nil {
		var jErr error
		ownedJob, jErr = NewJobObject()
		if jErr != nil {
			return nil, jErr
		}
		job = ownedJob
	}
	defer func() {
		if ownedJob != nil {
			_ = ownedJob.Close()
		}
	}()

	cmd := exec.Command(exePath, "run", "-config", cfgPath)
	cmd.Dir = filepath.Dir(exePath)
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true}
	stderrBuf := &ringBuffer{max: maxOutputTailBytes}
	cmd.Stderr = stderrBuf
	cmd.Stdout = stderrBuf

	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("ping: start xray: %w", err)
	}

	waitDone := make(chan error, 1)
	go func() {
		waitDone <- cmd.Wait()
	}()
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		select {
		case <-waitDone:
		case <-time.After(2 * time.Second):
		}
	}()

	if err := job.AssignPID(cmd.Process.Pid); err != nil {
		return nil, fmt.Errorf("ping: assign pid: %w", err)
	}

	if err := waitPortsListening(ctx, specs, waitDone, stderrBuf); err != nil {
		return nil, err
	}

	results := make([]libxray.PingResult, n)
	var wg sync.WaitGroup
	for i, spec := range specs {
		wg.Add(1)
		go func(idx int, ep pingEndpointSpec) {
			defer wg.Done()
			results[idx] = probeViaSOCKS5(ctx, ep, req.URL, req.Timeout)
		}(i, spec)
	}
	wg.Wait()
	return results, nil
}

func waitPortsListening(ctx context.Context, specs []pingEndpointSpec, waitDone <-chan error, stderrBuf *ringBuffer) error {
	deadline := time.Now().Add(pingStartupWaitTimeout)
	for {
		select {
		case wErr := <-waitDone:
			detail := strings.TrimSpace(stderrBuf.String())
			if detail != "" {
				return fmt.Errorf("ping: xray exited early: %s", detail)
			}
			if wErr != nil {
				return fmt.Errorf("ping: xray exited early: %w", wErr)
			}
			return errors.New("ping: xray exited early")
		case <-ctx.Done():
			return ctx.Err()
		default:
		}

		allReady := true
		for _, spec := range specs {
			conn, err := net.DialTimeout("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(spec.port)), 80*time.Millisecond)
			if err != nil {
				allReady = false
				break
			}
			_ = conn.Close()
		}
		if allReady {
			return nil
		}
		if time.Now().After(deadline) {
			return errors.New("ping: timed out waiting for xray SOCKS5 listeners")
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(pingStartupPollStep):
		}
	}
}

func probeViaSOCKS5(ctx context.Context, ep pingEndpointSpec, targetURL string, timeout time.Duration) libxray.PingResult {
	if timeout <= 0 {
		timeout = 4 * time.Second
	}
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	proxyAddr := net.JoinHostPort("127.0.0.1", strconv.Itoa(ep.port))
	tr := &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(dCtx context.Context, network, addr string) (net.Conn, error) {
			return watchdog.DialSOCKS5(dCtx, proxyAddr, ep.user, ep.pass, network, addr, nil)
		},
	}
	defer tr.CloseIdleConnections()
	client := &http.Client{Transport: tr}

	req, err := http.NewRequestWithContext(probeCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return libxray.PingResult{Success: false, DelayMs: -1, Code: 10000, Error: err.Error()}
	}
	req.Header.Set("User-Agent", pingUserAgent)
	req.Header.Set("Cache-Control", "no-cache")

	started := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return libxray.PingResult{Success: false, DelayMs: -1, Code: 10000, Error: err.Error()}
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
	_ = resp.Body.Close()

	delayMs := time.Since(started).Milliseconds()
	if delayMs <= 0 {
		delayMs = 1
	}
	if resp.StatusCode >= 200 && resp.StatusCode < 400 {
		return libxray.PingResult{
			Success: true,
			DelayMs: delayMs,
			Code:    resp.StatusCode,
		}
	}
	return libxray.PingResult{
		Success: false,
		DelayMs: -1,
		Code:    10000,
		Error:   fmt.Sprintf("HTTP %d", resp.StatusCode),
	}
}

func rewriteOutboundsForBatch(rawJSON string, batchIdx int) ([]any, string, error) {
	var doc map[string]any
	if err := json.Unmarshal([]byte(rawJSON), &doc); err != nil {
		return nil, "", fmt.Errorf("ping: parse config[%d]: %w", batchIdx, err)
	}
	rawOutbounds, ok := doc["outbounds"].([]any)
	if !ok || len(rawOutbounds) == 0 {
		return nil, "", fmt.Errorf("ping: config[%d] missing outbounds", batchIdx)
	}

	prefix := fmt.Sprintf("p%d-", batchIdx)
	tagMap := make(map[string]string, len(rawOutbounds))
	outbounds := make([]map[string]any, 0, len(rawOutbounds))
	for j, item := range rawOutbounds {
		ob, ok := item.(map[string]any)
		if !ok {
			return nil, "", fmt.Errorf("ping: config[%d].outbounds[%d] is not an object", batchIdx, j)
		}
		origTag, _ := ob["tag"].(string)
		origTag = strings.TrimSpace(origTag)
		var newTag string
		if origTag != "" {
			newTag = prefix + origTag
			tagMap[origTag] = newTag
		} else {
			newTag = fmt.Sprintf("%sob-%d", prefix, j)
		}
		ob["tag"] = newTag
		outbounds = append(outbounds, ob)
	}

	for _, ob := range outbounds {
		if ss, ok := ob["streamSettings"].(map[string]any); ok {
			if ssMap, ok := ss["sockopt"].(map[string]any); ok {
				if dp, ok := ssMap["dialerProxy"].(string); ok {
					if mapped, exists := tagMap[strings.TrimSpace(dp)]; exists {
						ssMap["dialerProxy"] = mapped
					}
				}
			}
		}
		if ps, ok := ob["proxySettings"].(map[string]any); ok {
			if pt, ok := ps["tag"].(string); ok {
				if mapped, exists := tagMap[strings.TrimSpace(pt)]; exists {
					ps["tag"] = mapped
				}
			}
		}
	}

	targetTag, _ := outbounds[0]["tag"].(string)
	result := make([]any, len(outbounds))
	for j, ob := range outbounds {
		result[j] = ob
	}
	return result, targetTag, nil
}

func failedPingResults(count int, errMsg string) []libxray.PingResult {
	out := make([]libxray.PingResult, count)
	for i := range out {
		out[i] = libxray.PingResult{
			Success: false,
			DelayMs: -1,
			Code:    10000,
			Error:   errMsg,
		}
	}
	return out
}

func randomHexToken(numBytes int) string {
	b := make([]byte, numBytes)
	if _, err := rand.Read(b); err != nil {
		return strconv.FormatInt(time.Now().UnixNano(), 16)
	}
	return hex.EncodeToString(b)
}
