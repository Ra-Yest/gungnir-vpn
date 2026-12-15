package watchdog

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"sync"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
	"github.com/gungnir-vpn/gungnir-vpn/engine/store"
)

const (
	Phase2NormalBytes      = 64 * 1024 // 64 KiB Normal
	Phase2EcoBytes         = 16 * 1024 // 16 KiB Economy
	Stall16KBMinBytes      = 14 * 1024 // 14 KiB
	Stall16KBMaxBytes      = 22 * 1024 // 22 KiB
	MaxLocationBodyBytes   = 64 * 1024 // <= 64 KiB
	defaultPhase2Timeout   = 6 * time.Second
	defaultHeadTimeout     = 4 * time.Second
	defaultLocationTimeout = 5 * time.Second
	defaultDirectTimeout   = 4 * time.Second
	defaultProbeUserAgent  = "GungnirVPN-Watchdog/1.0"
)

var DefaultPhase2URLs = []string{
	"https://speed.cloudflare.com/__down?bytes=65536",
	"https://ajax.googleapis.com/ajax/libs/jquery/3.7.1/jquery.min.js",
	"https://cdn.jsdelivr.net/npm/jquery@3.7.1/dist/jquery.min.js",
}

const (
	DefaultHeadURL     = "https://www.gstatic.com/generate_204"
	DefaultLocationURL = "https://1.1.1.1/cdn-cgi/trace"
)

var DefaultDirectProbeURLs = []string{
	"https://1.1.1.1/cdn-cgi/trace",
	"https://8.8.8.8/dns-query",
}

// ProbeEndpoint identifies the local Xray SOCKS5 probe-inbound listener and credentials.
type ProbeEndpoint struct {
	Host string
	Port int
	Auth patcher.ProbeAuth
}

func (e ProbeEndpoint) Address() string {
	host := strings.TrimSpace(e.Host)
	if host == "" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, strconv.Itoa(e.Port))
}

// Phase2Target describes a single Phase 2 probe execution.
type Phase2Target struct {
	EntryID              string
	Endpoint             ProbeEndpoint
	Profile              enginev1.WatchdogPowerProfile
	Timeout              time.Duration
	URLs                 []string
	ProviderURL          string
	LocationURL          string
	SuppressResultSignal bool
}

// URLProbeResult captures the outcome of a single Phase 2 download attempt.
type URLProbeResult struct {
	URL           string
	Passed        bool
	BytesRead     int64
	Stall16KB     bool
	LatencyMs     int32
	FirstByteWall time.Time
	Err           error
}

// Phase2Result summarizes the majority Phase 2 verification download and optional location lookup.
type Phase2Result struct {
	Passed      bool
	ReasonCode  enginev1.ReasonCode
	Detail      string
	TargetBytes int64
	PassedCount int
	TotalCount  int
	StallCount  int
	LatencyMs   int32
	FirstByteAt time.Time
	ExitIP      string
	CountryCode string
	URLResults  []URLProbeResult
}

// GeoResult holds exit IP and ISO country code extracted from locationUrl.
type GeoResult struct {
	EntryID     string
	ExitIP      string
	CountryCode string
	UpdatedAt   time.Time
}

// GeoCacheUpdater persists Phase 2 exit geolocation into SQLite (satisfied by *store.SubscriptionStore).
type GeoCacheUpdater interface {
	UpsertGeoCache(ctx context.Context, entry store.GeoCacheEntry) error
}

// DirectProber checks whether the host's direct ISP internet connection is alive,
// bypassing the VPN tunnel (e.g., bound to the physical interface on Windows).
type DirectProber interface {
	ProbeDirectInternet(ctx context.Context) (bool, error)
}

// DirectProberFunc adapts a function to DirectProber.
type DirectProberFunc func(ctx context.Context) (bool, error)

func (f DirectProberFunc) ProbeDirectInternet(ctx context.Context) (bool, error) { return f(ctx) }

// HTTPDirectProber probes 2 neutral domains directly via an optional physical-interface dialer.
type HTTPDirectProber struct {
	URLs         []string
	Timeout      time.Duration
	DirectDialer func(ctx context.Context, network, addr string) (net.Conn, error)
	Client       *http.Client
	UserAgent    string
}

// ProbeDirectInternet returns true if at least one neutral domain responds directly.
func (p *HTTPDirectProber) ProbeDirectInternet(ctx context.Context) (bool, error) {
	urls := p.URLs
	if len(urls) == 0 {
		urls = DefaultDirectProbeURLs
	}
	timeout := p.Timeout
	if timeout <= 0 {
		timeout = defaultDirectTimeout
	}
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	client := p.Client
	if client == nil {
		dialer := p.DirectDialer
		if dialer == nil {
			d := &net.Dialer{Timeout: timeout}
			dialer = d.DialContext
		}
		tr := &http.Transport{DisableKeepAlives: true, DialContext: dialer}
		defer tr.CloseIdleConnections()
		client = &http.Client{
			Transport: tr,
			CheckRedirect: func(*http.Request, []*http.Request) error {
				return http.ErrUseLastResponse
			},
		}
	}
	ua := p.UserAgent
	if ua == "" {
		ua = defaultProbeUserAgent
	}

	type res struct {
		ok  bool
		err error
	}
	ch := make(chan res, len(urls))
	for _, rawURL := range urls {
		go func(target string) {
			req, err := http.NewRequestWithContext(probeCtx, http.MethodHead, target, nil)
			if err != nil {
				ch <- res{err: err}
				return
			}
			req.Header.Set("User-Agent", ua)
			resp, err := client.Do(req)
			if err != nil {
				ch <- res{err: err}
				return
			}
			_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
			_ = resp.Body.Close()
			if resp.StatusCode >= 200 && resp.StatusCode < 500 {
				ch <- res{ok: true}
				return
			}
			ch <- res{err: fmt.Errorf("direct probe HTTP %d", resp.StatusCode)}
		}(rawURL)
	}
	var lastErr error
	for range urls {
		select {
		case r := <-ch:
			if r.ok {
				cancel()
				return true, nil
			}
			lastErr = r.err
		case <-probeCtx.Done():
			return false, probeCtx.Err()
		}
	}
	return false, lastErr
}

// TunnelProber executes probes strictly through the local Xray probe-inbound proxy.
type TunnelProber interface {
	VerifyPhase2(ctx context.Context, target Phase2Target) Phase2Result
	ProbeHead(ctx context.Context, ep ProbeEndpoint, headURL string) error
	FetchLocation(ctx context.Context, ep ProbeEndpoint, locationURL string) (GeoResult, error)
}

// ProbeClient implements TunnelProber strictly over RFC 1928/1929 SOCKS5 probe-inbound.
type ProbeClient struct {
	Clock       Clock
	DefaultURLs []string
	HeadURL     string
	LocationURL string
	UserAgent   string
	DialProxy   func(ctx context.Context, network, addr string) (net.Conn, error)
}

// NewProbeClient creates a ProbeClient with default neutral URLs and monotonic clock.
func NewProbeClient(clock Clock) *ProbeClient {
	if clock == nil {
		clock = NewRealClock()
	}
	return &ProbeClient{
		Clock:       clock,
		DefaultURLs: append([]string(nil), DefaultPhase2URLs...),
		HeadURL:     DefaultHeadURL,
		LocationURL: DefaultLocationURL,
		UserAgent:   defaultProbeUserAgent,
	}
}

// Phase2TargetBytes returns 16 KiB for Economy profile and 64 KiB otherwise.
func Phase2TargetBytes(profile enginev1.WatchdogPowerProfile) int64 {
	if profile == enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_ECO {
		return Phase2EcoBytes
	}
	return Phase2NormalBytes
}

// VerifyPhase2 downloads 64 KiB (Normal) or 16 KiB (Economy) across the configured
// neutral URLs (+ optional provider URL) strictly through the local probe-inbound proxy.
func (c *ProbeClient) VerifyPhase2(ctx context.Context, target Phase2Target) Phase2Result {
	targetBytes := Phase2TargetBytes(target.Profile)
	if target.Endpoint.Port <= 0 || target.Endpoint.Port > 65535 {
		return Phase2Result{ReasonCode: enginev1.ReasonCode_REASON_CODE_CONFIG_INVALID, Detail: "invalid probe-inbound port", TargetBytes: targetBytes}
	}
	urls := buildPhase2URLList(target.URLs, target.ProviderURL, c.DefaultURLs)
	if len(urls) == 0 {
		return Phase2Result{ReasonCode: enginev1.ReasonCode_REASON_CODE_CONFIG_INVALID, Detail: "no phase 2 probe URLs configured", TargetBytes: targetBytes}
	}
	timeout := target.Timeout
	if timeout <= 0 {
		timeout = defaultPhase2Timeout
	}
	probeCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if c.DialProxy == nil {
		waitCap := min(1500*time.Millisecond, timeout/3)
		waitEndpointReady(probeCtx, target.Endpoint.Address(), waitCap)
	}

	client, cleanup := c.newProxyHTTPClient(target.Endpoint)
	defer cleanup()

	results := make([]URLProbeResult, len(urls))
	var wg sync.WaitGroup
	for i, rawURL := range urls {
		wg.Add(1)
		go func(idx int, u string) {
			defer wg.Done()
			results[idx] = c.downloadOne(probeCtx, client, u, targetBytes)
		}(i, rawURL)
	}
	wg.Wait()

	required := len(urls)/2 + 1
	var passedCount, stallCount, timeoutCount int
	var bestLatency int32
	var earliestFirstByte time.Time
	for _, r := range results {
		if r.Passed {
			passedCount++
			if bestLatency == 0 || (r.LatencyMs > 0 && r.LatencyMs < bestLatency) {
				bestLatency = r.LatencyMs
			}
			if !r.FirstByteWall.IsZero() && (earliestFirstByte.IsZero() || r.FirstByteWall.Before(earliestFirstByte)) {
				earliestFirstByte = r.FirstByteWall
			}
			continue
		}
		if r.Stall16KB {
			stallCount++
		}
		if errors.Is(r.Err, context.DeadlineExceeded) {
			timeoutCount++
		}
	}

	out := Phase2Result{
		Passed:      passedCount >= required,
		TargetBytes: targetBytes,
		PassedCount: passedCount,
		TotalCount:  len(urls),
		StallCount:  stallCount,
		LatencyMs:   bestLatency,
		FirstByteAt: earliestFirstByte,
		URLResults:  results,
	}
	switch {
	case out.Passed:
		out.Detail = fmt.Sprintf("phase 2 passed (%d/%d URLs, %d bytes)", passedCount, len(urls), targetBytes)
	case stallCount > 0:
		out.ReasonCode = enginev1.ReasonCode_REASON_CODE_NODE_STALL_16KB
		out.Detail = fmt.Sprintf("phase 2 stalled in 14-22 KiB range (%d/%d URLs stalled)", stallCount, len(urls))
	case timeoutCount > 0 || errors.Is(probeCtx.Err(), context.DeadlineExceeded):
		out.ReasonCode = enginev1.ReasonCode_REASON_CODE_NODE_TIMEOUT
		out.Detail = fmt.Sprintf("phase 2 timed out (%d/%d passed)", passedCount, len(urls))
	default:
		out.ReasonCode = enginev1.ReasonCode_REASON_CODE_DEAD_PIPE
		out.Detail = fmt.Sprintf("phase 2 failed (%d/%d passed)", passedCount, len(urls))
	}
	if !out.Passed {
		for _, r := range results {
			if !r.Passed {
				log.Printf("watchdog/phase2: entry=%s url=%s bytes=%d err=%v", target.EntryID, r.URL, r.BytesRead, r.Err)
			}
		}
	}
	return out
}

func waitEndpointReady(ctx context.Context, addr string, maxWait time.Duration) {
	if maxWait <= 0 || addr == "" {
		return
	}
	deadline := time.Now().Add(maxWait)
	for {
		dialer := net.Dialer{Timeout: 80 * time.Millisecond}
		conn, err := dialer.DialContext(ctx, "tcp", addr)
		if err == nil {
			_ = conn.Close()
			return
		}
		if ctx.Err() != nil || !time.Now().Before(deadline) {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(25 * time.Millisecond):
		}
	}
}

func (c *ProbeClient) downloadOne(ctx context.Context, client *http.Client, targetURL string, targetBytes int64) URLProbeResult {
	started := c.clockNow()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return URLProbeResult{URL: targetURL, Err: err}
	}
	req.Header.Set("User-Agent", c.userAgent())
	req.Header.Set("Cache-Control", "no-cache")

	resp, err := client.Do(req)
	if err != nil {
		return URLProbeResult{URL: targetURL, Err: err}
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return URLProbeResult{URL: targetURL, Err: fmt.Errorf("watchdog/probe: HTTP %d", resp.StatusCode)}
	}

	buf := make([]byte, 8192)
	var total int64
	var firstByteWall time.Time
	var readErr error
	for total < targetBytes {
		want := min(int64(len(buf)), targetBytes-total)
		n, err := resp.Body.Read(buf[:want])
		if n > 0 {
			if firstByteWall.IsZero() {
				firstByteWall = c.wallNow()
			}
			total += int64(n)
		}
		if err != nil {
			if errors.Is(err, io.EOF) && total < targetBytes {
				readErr = io.ErrUnexpectedEOF
			} else if !errors.Is(err, io.EOF) {
				readErr = err
			}
			break
		}
	}
	latencyMs := int32((c.clockNow() - started).Milliseconds())
	if latencyMs <= 0 && total > 0 {
		latencyMs = 1
	}
	if total >= targetBytes && readErr == nil {
		return URLProbeResult{URL: targetURL, Passed: true, BytesRead: total, LatencyMs: latencyMs, FirstByteWall: firstByteWall}
	}
	return URLProbeResult{
		URL: targetURL, BytesRead: total, Stall16KB: total >= Stall16KBMinBytes && total <= Stall16KBMaxBytes,
		LatencyMs: latencyMs, FirstByteWall: firstByteWall, Err: readErr,
	}
}

// ProbeHead executes a lightweight HTTP HEAD strictly through the local probe-inbound SOCKS5 proxy.
func (c *ProbeClient) ProbeHead(ctx context.Context, ep ProbeEndpoint, headURL string) error {
	if ep.Port <= 0 || ep.Port > 65535 {
		return errors.New("watchdog/probe: invalid probe-inbound port")
	}
	targetURL := strings.TrimSpace(headURL)
	if targetURL == "" {
		targetURL = c.HeadURL
	}
	if targetURL == "" {
		targetURL = DefaultHeadURL
	}
	probeCtx, cancel := context.WithTimeout(ctx, defaultHeadTimeout)
	defer cancel()
	client, cleanup := c.newProxyHTTPClient(ep)
	defer cleanup()

	req, err := http.NewRequestWithContext(probeCtx, http.MethodHead, targetURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", c.userAgent())
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 1024))
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 500 {
		return fmt.Errorf("watchdog/probe: HEAD HTTP %d", resp.StatusCode)
	}
	return nil
}

// FetchLocation performs HTTP GET to locationUrl (<=64 KiB) strictly through the local probe-inbound proxy.
func (c *ProbeClient) FetchLocation(ctx context.Context, ep ProbeEndpoint, locationURL string) (GeoResult, error) {
	if ep.Port <= 0 || ep.Port > 65535 {
		return GeoResult{}, errors.New("watchdog/probe: invalid probe-inbound port")
	}
	targetURL := strings.TrimSpace(locationURL)
	if targetURL == "" {
		targetURL = c.LocationURL
	}
	if targetURL == "" {
		targetURL = DefaultLocationURL
	}
	locCtx, cancel := context.WithTimeout(ctx, defaultLocationTimeout)
	defer cancel()
	client, cleanup := c.newProxyHTTPClient(ep)
	defer cleanup()

	req, err := http.NewRequestWithContext(locCtx, http.MethodGet, targetURL, nil)
	if err != nil {
		return GeoResult{}, err
	}
	req.Header.Set("User-Agent", c.userAgent())
	resp, err := client.Do(req)
	if err != nil {
		return GeoResult{}, err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return GeoResult{}, fmt.Errorf("watchdog/location: HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, MaxLocationBodyBytes+1))
	if err != nil {
		return GeoResult{}, fmt.Errorf("watchdog/location: read body: %w", err)
	}
	if len(body) > MaxLocationBodyBytes {
		return GeoResult{}, fmt.Errorf("watchdog/location: response exceeds %d bytes", MaxLocationBodyBytes)
	}
	exitIP, countryCode, err := ParseLocationResponse(body)
	if err != nil {
		return GeoResult{}, err
	}
	return GeoResult{ExitIP: exitIP, CountryCode: countryCode, UpdatedAt: c.wallNow()}, nil
}

// ParseLocationResponse extracts a validated exit IP and 2-letter ISO country code.
func ParseLocationResponse(body []byte) (exitIP string, countryCode string, err error) {
	trimmed := strings.TrimSpace(string(body))
	if trimmed == "" {
		return "", "", errors.New("watchdog/location: empty response body")
	}
	if strings.HasPrefix(trimmed, "{") {
		var m map[string]any
		if err := json.Unmarshal([]byte(trimmed), &m); err != nil {
			return "", "", fmt.Errorf("watchdog/location: malformed json: %w", err)
		}
		exitIP = firstNonEmptyString(m, "exitIp", "exit_ip", "ip", "query")
		countryCode = firstNonEmptyString(m, "countryCode", "country_code", "country", "loc")
	} else {
		for _, line := range strings.Split(trimmed, "\n") {
			k, v, ok := strings.Cut(strings.TrimSpace(line), "=")
			if !ok {
				continue
			}
			switch strings.ToLower(strings.TrimSpace(k)) {
			case "ip", "exitip", "exit_ip":
				if exitIP == "" {
					exitIP = strings.TrimSpace(v)
				}
			case "loc", "country", "countrycode", "country_code":
				if countryCode == "" {
					countryCode = strings.TrimSpace(v)
				}
			}
		}
	}
	if exitIP == "" {
		return "", "", errors.New("watchdog/location: missing exit IP")
	}
	parsedIP, err := netip.ParseAddr(exitIP)
	if err != nil {
		return "", "", fmt.Errorf("watchdog/location: invalid exit IP %q: %w", exitIP, err)
	}
	exitIP = parsedIP.Unmap().String()
	countryCode = strings.ToUpper(strings.TrimSpace(countryCode))
	if len(countryCode) != 2 || countryCode[0] < 'A' || countryCode[0] > 'Z' || countryCode[1] < 'A' || countryCode[1] > 'Z' {
		countryCode = ""
	}
	return exitIP, countryCode, nil
}

func firstNonEmptyString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if s, ok := m[k].(string); ok && strings.TrimSpace(s) != "" {
			return strings.TrimSpace(s)
		}
	}
	return ""
}

func buildPhase2URLList(override []string, providerURL string, defaults []string) []string {
	base := override
	if len(base) == 0 {
		base = defaults
	}
	seen := make(map[string]struct{}, len(base)+1)
	out := make([]string, 0, len(base)+1)
	for _, u := range append(append([]string(nil), base...), providerURL) {
		if u = strings.TrimSpace(u); u != "" {
			if _, dup := seen[u]; !dup {
				seen[u] = struct{}{}
				out = append(out, u)
			}
		}
	}
	return out
}

func (c *ProbeClient) newProxyHTTPClient(ep ProbeEndpoint) (*http.Client, func()) {
	proxyAddr := ep.Address()
	tr := &http.Transport{
		DisableKeepAlives: true,
		DialContext: func(dCtx context.Context, network, addr string) (net.Conn, error) {
			return dialSOCKS5(dCtx, proxyAddr, ep.Auth.Username, ep.Auth.Password, network, addr, c.DialProxy)
		},
	}
	return &http.Client{Transport: tr}, tr.CloseIdleConnections
}

func (c *ProbeClient) clockNow() time.Duration {
	if c.Clock != nil {
		return c.Clock.Now()
	}
	return 0
}

func (c *ProbeClient) wallNow() time.Time {
	if c.Clock != nil {
		return c.Clock.WallNow()
	}
	return time.Now()
}

func (c *ProbeClient) userAgent() string {
	if c.UserAgent != "" {
		return c.UserAgent
	}
	return defaultProbeUserAgent
}

// DialSOCKS5 connects to targetAddr through a SOCKS5 proxy (RFC 1928 + RFC 1929).
func DialSOCKS5(ctx context.Context, proxyAddr, username, password, network, targetAddr string, dialProxy func(context.Context, string, string) (net.Conn, error)) (net.Conn, error) {
	return dialSOCKS5(ctx, proxyAddr, username, password, network, targetAddr, dialProxy)
}

func dialSOCKS5(ctx context.Context, proxyAddr, username, password, network, targetAddr string, dialProxy func(context.Context, string, string) (net.Conn, error)) (net.Conn, error) {
	if !strings.HasPrefix(strings.ToLower(network), "tcp") {
		return nil, fmt.Errorf("watchdog/socks5: unsupported network %q", network)
	}
	host, portStr, err := net.SplitHostPort(targetAddr)
	if err != nil {
		return nil, fmt.Errorf("watchdog/socks5: split host port: %w", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return nil, fmt.Errorf("watchdog/socks5: invalid target port %q", portStr)
	}
	if dialProxy == nil {
		var d net.Dialer
		dialProxy = d.DialContext
	}
	conn, err := dialProxy(ctx, "tcp", proxyAddr)
	if err != nil {
		return nil, fmt.Errorf("watchdog/socks5: dial proxy: %w", err)
	}
	if deadline, ok := ctx.Deadline(); ok {
		_ = conn.SetDeadline(deadline)
		defer func() { _ = conn.SetDeadline(time.Time{}) }()
	}
	closeOnErr := true
	defer func() {
		if closeOnErr {
			_ = conn.Close()
		}
	}()

	greeting := []byte{0x05, 0x01, 0x00}
	if username != "" || password != "" {
		greeting = []byte{0x05, 0x02, 0x00, 0x02}
	}
	if _, err := conn.Write(greeting); err != nil {
		return nil, err
	}
	var methodResp [2]byte
	if _, err := io.ReadFull(conn, methodResp[:]); err != nil || methodResp[0] != 0x05 {
		if err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("watchdog/socks5: unexpected version %d", methodResp[0])
	}
	switch methodResp[1] {
	case 0x00:
	case 0x02:
		if len(username) > 255 || len(password) > 255 {
			return nil, errors.New("watchdog/socks5: credentials exceed 255 bytes")
		}
		authReq := append(append([]byte{0x01, byte(len(username))}, username...), byte(len(password)))
		authReq = append(authReq, password...)
		if _, err := conn.Write(authReq); err != nil {
			return nil, err
		}
		var authResp [2]byte
		if _, err := io.ReadFull(conn, authResp[:]); err != nil {
			return nil, err
		}
		if authResp[1] != 0x00 {
			return nil, errors.New("watchdog/socks5: username/password auth rejected")
		}
	default:
		return nil, fmt.Errorf("watchdog/socks5: no acceptable auth method (0x%02x)", methodResp[1])
	}

	reqPkt := make([]byte, 0, 7+len(host))
	reqPkt = append(reqPkt, 0x05, 0x01, 0x00)
	if addr, err := netip.ParseAddr(host); err == nil {
		u := addr.Unmap()
		if u.Is4() {
			b4 := u.As4()
			reqPkt = append(append(reqPkt, 0x01), b4[:]...)
		} else {
			b16 := u.As16()
			reqPkt = append(append(reqPkt, 0x04), b16[:]...)
		}
	} else {
		if len(host) > 255 {
			return nil, errors.New("watchdog/socks5: domain exceeds 255 bytes")
		}
		reqPkt = append(append(reqPkt, 0x03, byte(len(host))), host...)
	}
	reqPkt = append(reqPkt, byte(port>>8), byte(port))
	if _, err := conn.Write(reqPkt); err != nil {
		return nil, err
	}
	var hdr [4]byte
	if _, err := io.ReadFull(conn, hdr[:]); err != nil {
		return nil, err
	}
	if hdr[0] != 0x05 || hdr[1] != 0x00 {
		return nil, fmt.Errorf("watchdog/socks5: CONNECT failed (0x%02x)", hdr[1])
	}
	var skipLen int
	switch hdr[3] {
	case 0x01:
		skipLen = 6
	case 0x04:
		skipLen = 18
	case 0x03:
		var dLen [1]byte
		if _, err := io.ReadFull(conn, dLen[:]); err != nil {
			return nil, err
		}
		skipLen = int(dLen[0]) + 2
	default:
		return nil, fmt.Errorf("watchdog/socks5: unknown ATYP 0x%02x", hdr[3])
	}
	if _, err := io.ReadFull(conn, make([]byte, skipLen)); err != nil {
		return nil, err
	}
	closeOnErr = false
	return conn, nil
}
