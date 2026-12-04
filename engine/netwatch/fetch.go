package netwatch

import (
	"context"
	"crypto/rand"
	"crypto/tls"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
)

const (
	// DefaultDoHDelay is the Happy Eyeballs 800ms stagger before launching the DoH leg (TDD v3.5 ADR-008).
	DefaultDoHDelay = 800 * time.Millisecond
	// DefaultFetchTimeout bounds a subscription fetch attempt.
	DefaultFetchTimeout = 15 * time.Second
	// DefaultRefreshJitterRatio is the +-10% refresh jitter (TDD v3.5 Section 8.2).
	DefaultRefreshJitterRatio = 0.10
	maxSubscriptionBodyBytes  = libxray.MaxEnvelopeBytes
)

// FetchPath identifies which transport leg succeeded during Fetch.
type FetchPath string

const (
	FetchPathProbe  FetchPath = "probe"
	FetchPathDirect FetchPath = "direct"
	FetchPathDoH    FetchPath = "doh"
)

// ProbeProxyConfig points to the active Xray local SOCKS5 probe-inbound.
type ProbeProxyConfig struct {
	Address  string
	Username string
	Password string
}

// FetcherConfig customizes Happy Eyeballs timing, transports, and DoH resolution.
type FetcherConfig struct {
	DoHDelay      time.Duration
	Timeout       time.Duration
	ProbeTimeout  time.Duration
	DoHResolver   DoHResolver
	DirectDialer  func(ctx context.Context, network, addr string) (net.Conn, error)
	DirectClient  *http.Client
	DoHClient     *http.Client
	ProbeClient   *http.Client
	UserAgent     string
	TLSConfigHook func(serverName string) *tls.Config
	Now           func() time.Time
}

// FetchRequest specifies a subscription HTTP GET request with optional conditional
// cache headers, HWID headers, and active-tunnel probe-inbound routing.
type FetchRequest struct {
	URL            string
	ETag           string
	LastModified   string
	UserAgent      string
	HWID           string
	DeviceOS       string
	VerOS          string
	DeviceModel    string
	TunnelVerified bool
	ProbeProxy     *ProbeProxyConfig
}

// FetchResult holds the HTTP response metadata, body, and Happy Eyeballs path telemetry.
type FetchResult struct {
	StatusCode   int
	NotModified  bool
	ETag         string
	LastModified string
	Headers      http.Header
	Body         []byte
	Path         FetchPath
	DoHUsed      bool
	ResolvedIP   string
	Elapsed      time.Duration
}

// Fetcher implements Happy Eyeballs subscription fetching per TDD v3.5 ADR-008:
//   - Connected{verified:true}: probe-inbound first, with direct Happy Eyeballs fallback
//   - Disconnected: direct request vs built-in Go DoH with direct IP URL after 800ms
//   - Conditional GET via If-None-Match / If-Modified-Since
type Fetcher struct {
	cfg FetcherConfig
	doh DoHResolver
}

// NewFetcher constructs a Happy Eyeballs subscription Fetcher.
func NewFetcher(cfg FetcherConfig) *Fetcher {
	if cfg.DoHDelay <= 0 {
		cfg.DoHDelay = DefaultDoHDelay
	}
	if cfg.Timeout <= 0 {
		cfg.Timeout = DefaultFetchTimeout
	}
	if cfg.ProbeTimeout <= 0 {
		cfg.ProbeTimeout = min(cfg.Timeout/2, 5*time.Second)
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.UserAgent == "" {
		cfg.UserAgent = "GungnirVPN/1.0"
	}
	if cfg.DirectDialer == nil {
		d := &net.Dialer{Timeout: 8 * time.Second}
		cfg.DirectDialer = d.DialContext
	}
	doh := cfg.DoHResolver
	if doh == nil {
		doh = NewBuiltinDoHResolver(nil, nil)
	}
	return &Fetcher{cfg: cfg, doh: doh}
}

// Fetch executes the subscription GET according to tunnel verification state and Happy Eyeballs rules.
func (f *Fetcher) Fetch(ctx context.Context, req FetchRequest) (*FetchResult, error) {
	started := f.cfg.Now()
	parsedURL, err := validateSubscriptionURL(req.URL)
	if err != nil {
		return nil, err
	}
	ua := strings.TrimSpace(req.UserAgent)
	if ua == "" {
		ua = f.cfg.UserAgent
	}
	headers, err := buildRequestHeaders(req, ua)
	if err != nil {
		return nil, err
	}

	fetchCtx, cancel := context.WithTimeout(ctx, f.cfg.Timeout)
	defer cancel()

	// When Connected{verified:true}, route through the local Xray probe-inbound first,
	// falling back to direct Happy Eyeballs if the probe leg fails.
	if req.TunnelVerified && (f.cfg.ProbeClient != nil || (req.ProbeProxy != nil && strings.TrimSpace(req.ProbeProxy.Address) != "")) {
		probeRes, probeErr := f.fetchViaProbe(fetchCtx, parsedURL, headers, req, started)
		if probeErr == nil {
			return probeRes, nil
		}
	}

	return f.fetchHappyEyeballs(fetchCtx, parsedURL, headers, req, started)
}

func (f *Fetcher) fetchViaProbe(ctx context.Context, parsedURL *url.URL, headers http.Header, req FetchRequest, started time.Time) (*FetchResult, error) {
	probeCtx, probeCancel := context.WithTimeout(ctx, f.cfg.ProbeTimeout)
	defer probeCancel()

	client := f.cfg.ProbeClient
	if client == nil {
		proxy := req.ProbeProxy
		tr := &http.Transport{
			DialContext: func(dCtx context.Context, network, addr string) (net.Conn, error) {
				return dialSOCKS5(dCtx, proxy.Address, proxy.Username, proxy.Password, network, addr)
			},
		}
		defer tr.CloseIdleConnections()
		client = &http.Client{Transport: tr}
	}
	res, err := executeHTTPGet(probeCtx, client, parsedURL.String(), "", headers, req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 500 {
		return nil, fmt.Errorf("netwatch/fetch: probe returned HTTP %d", res.StatusCode)
	}
	res.Path = FetchPathProbe
	res.Elapsed = f.cfg.Now().Sub(started)
	return res, nil
}

type legOutcome struct {
	res *FetchResult
	err error
}

func (f *Fetcher) fetchHappyEyeballs(ctx context.Context, parsedURL *url.URL, headers http.Header, req FetchRequest, started time.Time) (*FetchResult, error) {
	raceCtx, raceCancel := context.WithCancel(ctx)
	defer raceCancel()

	directCh := make(chan legOutcome, 1)
	dohCh := make(chan legOutcome, 1)

	go func() {
		client, cleanup := f.directHTTPClient()
		defer cleanup()
		res, err := executeHTTPGet(raceCtx, client, parsedURL.String(), "", headers, req)
		if err == nil && res.StatusCode >= 500 {
			err = fmt.Errorf("netwatch/fetch: direct returned HTTP %d", res.StatusCode)
		}
		if err == nil {
			res.Path = FetchPathDirect
		}
		directCh <- legOutcome{res: res, err: err}
	}()

	dohTimer := time.NewTimer(f.cfg.DoHDelay)
	defer dohTimer.Stop()

	var directDone, dohStarted, dohDone bool
	var directErr, dohErr error

	startDoH := func() {
		if dohStarted {
			return
		}
		dohStarted = true
		go func() {
			res, err := f.runDoHLeg(raceCtx, parsedURL, headers, req)
			dohCh <- legOutcome{res: res, err: err}
		}()
	}

	for {
		select {
		case out := <-directCh:
			directDone = true
			if out.err == nil {
				raceCancel()
				out.res.Elapsed = f.cfg.Now().Sub(started)
				return out.res, nil
			}
			directErr = out.err
			if !dohStarted {
				if !dohTimer.Stop() {
					select {
					case <-dohTimer.C:
					default:
					}
				}
				startDoH()
			} else if dohDone {
				return nil, combineFetchErrors(directErr, dohErr)
			}

		case <-dohTimer.C:
			if !directDone {
				startDoH()
			}

		case out := <-dohCh:
			dohDone = true
			if out.err == nil {
				raceCancel()
				out.res.Elapsed = f.cfg.Now().Sub(started)
				return out.res, nil
			}
			dohErr = out.err
			if directDone {
				return nil, combineFetchErrors(directErr, dohErr)
			}

		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
}

func (f *Fetcher) runDoHLeg(ctx context.Context, parsedURL *url.URL, headers http.Header, req FetchRequest) (*FetchResult, error) {
	hostname := parsedURL.Hostname()
	var resolvedIP string

	targetURL := *parsedURL
	if addr, err := netip.ParseAddr(hostname); err == nil {
		resolvedIP = addr.Unmap().String()
	} else {
		addrs, err := f.doh.Resolve(ctx, hostname)
		if err != nil {
			return nil, err
		}
		if len(addrs) == 0 {
			return nil, fmt.Errorf("netwatch/doh: no IP returned for %q", hostname)
		}
		chosen := pickPreferredIP(addrs)
		resolvedIP = chosen.String()
		if port := parsedURL.Port(); port != "" {
			targetURL.Host = net.JoinHostPort(resolvedIP, port)
		} else {
			targetURL.Host = formatURLHost(chosen)
		}
	}

	client, cleanup := f.dohHTTPClient(hostname)
	defer cleanup()
	res, err := executeHTTPGet(ctx, client, targetURL.String(), parsedURL.Host, headers, req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode >= 500 {
		return nil, fmt.Errorf("netwatch/fetch: doh leg returned HTTP %d", res.StatusCode)
	}
	res.Path = FetchPathDoH
	res.DoHUsed = true
	res.ResolvedIP = resolvedIP
	return res, nil
}

func (f *Fetcher) directHTTPClient() (*http.Client, func()) {
	if f.cfg.DirectClient != nil {
		return f.cfg.DirectClient, func() {}
	}
	tr := &http.Transport{
		DialContext: f.cfg.DirectDialer,
	}
	if f.cfg.TLSConfigHook != nil {
		tr.TLSClientConfig = f.cfg.TLSConfigHook("")
	}
	return &http.Client{Transport: tr}, tr.CloseIdleConnections
}

func (f *Fetcher) dohHTTPClient(serverName string) (*http.Client, func()) {
	if f.cfg.DoHClient != nil {
		return f.cfg.DoHClient, func() {}
	}
	var tlsCfg *tls.Config
	if f.cfg.TLSConfigHook != nil {
		tlsCfg = f.cfg.TLSConfigHook(serverName)
	} else if serverName != "" {
		tlsCfg = &tls.Config{ServerName: serverName, MinVersion: tls.VersionTLS12}
	}
	tr := &http.Transport{
		DialContext:     f.cfg.DirectDialer,
		TLSClientConfig: tlsCfg,
	}
	return &http.Client{Transport: tr}, tr.CloseIdleConnections
}

func executeHTTPGet(ctx context.Context, client *http.Client, targetURL, hostOverride string, headers http.Header, origReq FetchRequest) (*FetchResult, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	for k, vals := range headers {
		for _, v := range vals {
			httpReq.Header.Add(k, v)
		}
	}
	if hostOverride != "" {
		httpReq.Host = hostOverride
	}

	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, maxSubscriptionBodyBytes+1))
	if err != nil {
		return nil, err
	}
	if len(body) > maxSubscriptionBodyBytes {
		return nil, libxray.ErrEnvelopeTooLarge
	}

	etag := strings.TrimSpace(resp.Header.Get("ETag"))
	if etag == "" && resp.StatusCode == http.StatusNotModified {
		etag = origReq.ETag
	}
	lastMod := strings.TrimSpace(resp.Header.Get("Last-Modified"))
	if lastMod == "" && resp.StatusCode == http.StatusNotModified {
		lastMod = origReq.LastModified
	}

	return &FetchResult{
		StatusCode:   resp.StatusCode,
		NotModified:  resp.StatusCode == http.StatusNotModified,
		ETag:         etag,
		LastModified: lastMod,
		Headers:      resp.Header.Clone(),
		Body:         body,
	}, nil
}

func validateSubscriptionURL(raw string) (*url.URL, error) {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil, errors.New("netwatch/fetch: empty subscription URL")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, fmt.Errorf("netwatch/fetch: invalid URL: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	if (scheme != "http" && scheme != "https") || u.Hostname() == "" {
		return nil, fmt.Errorf("netwatch/fetch: unsupported subscription URL scheme or host")
	}
	return u, nil
}

func buildRequestHeaders(req FetchRequest, userAgent string) (http.Header, error) {
	h := make(http.Header)
	h.Set("User-Agent", userAgent)
	if etag := strings.TrimSpace(req.ETag); etag != "" {
		h.Set("If-None-Match", etag)
	}
	if lm := strings.TrimSpace(req.LastModified); lm != "" {
		h.Set("If-Modified-Since", lm)
	}
	if strings.TrimSpace(req.HWID) != "" {
		hwidHeaders, err := subscription.BuildHWIDHeaders(req.HWID, req.DeviceOS, req.VerOS, req.DeviceModel)
		if err != nil {
			return nil, err
		}
		for k, vals := range hwidHeaders {
			for _, v := range vals {
				h.Set(k, v)
			}
		}
	}
	return h, nil
}

func pickPreferredIP(addrs []netip.Addr) netip.Addr {
	for _, a := range addrs {
		if a.Is4() {
			return a
		}
	}
	return addrs[0]
}

func formatURLHost(addr netip.Addr) string {
	if addr.Is6() {
		return "[" + addr.String() + "]"
	}
	return addr.String()
}

func combineFetchErrors(directErr, dohErr error) error {
	return fmt.Errorf("netwatch/fetch: direct (%v); doh (%v)", directErr, dohErr)
}

// ApplyJitter applies +-ratio jitter (e.g. 0.10 for +-10%) to base duration.
// If randUnit is nil, a cryptographically random [0, 1) value is sampled.
func ApplyJitter(base time.Duration, ratio float64, randUnit func() float64) time.Duration {
	if base <= 0 || ratio <= 0 {
		return base
	}
	if ratio > 0.9 {
		ratio = 0.9
	}
	u := 0.5
	if randUnit != nil {
		u = randUnit()
	} else {
		u = cryptoRandFloat64()
	}
	if u < 0 {
		u = 0
	} else if u >= 1 {
		u = 0.999999
	}
	factor := 1.0 + (2.0*u-1.0)*ratio
	return time.Duration(float64(base) * factor)
}

// NextRefreshInterval computes the next subscription auto-refresh interval with +-10% jitter.
func NextRefreshInterval(intervalHours uint32, randUnit func() float64) time.Duration {
	if intervalHours == 0 {
		intervalHours = 12
	}
	return ApplyJitter(time.Duration(intervalHours)*time.Hour, DefaultRefreshJitterRatio, randUnit)
}

func cryptoRandFloat64() float64 {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return 0.5
	}
	v := binary.BigEndian.Uint64(b[:]) >> 11
	return float64(v) / float64(uint64(1)<<53)
}

// dialSOCKS5 connects to targetAddr through a SOCKS5 proxy (RFC 1928 + RFC 1929).
func dialSOCKS5(ctx context.Context, proxyAddr, username, password, network, targetAddr string) (net.Conn, error) {
	if !strings.HasPrefix(strings.ToLower(network), "tcp") {
		return nil, fmt.Errorf("netwatch/socks5: unsupported network %q", network)
	}
	host, portStr, err := net.SplitHostPort(targetAddr)
	if err != nil {
		return nil, fmt.Errorf("netwatch/socks5: split host port: %w", err)
	}
	port, err := strconv.Atoi(portStr)
	if err != nil || port < 1 || port > 65535 {
		return nil, fmt.Errorf("netwatch/socks5: invalid target port %q", portStr)
	}

	var d net.Dialer
	conn, err := d.DialContext(ctx, "tcp", proxyAddr)
	if err != nil {
		return nil, fmt.Errorf("netwatch/socks5: dial proxy: %w", err)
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

	// Method negotiation: offer no-auth (0x00) and username/password (0x02) when credentials exist.
	greeting := []byte{0x05, 0x01, 0x00}
	if username != "" || password != "" {
		greeting = []byte{0x05, 0x02, 0x00, 0x02}
	}
	if _, err := conn.Write(greeting); err != nil {
		return nil, err
	}
	var methodResp [2]byte
	if _, err := io.ReadFull(conn, methodResp[:]); err != nil {
		return nil, err
	}
	if methodResp[0] != 0x05 {
		return nil, fmt.Errorf("netwatch/socks5: unexpected version %d", methodResp[0])
	}
	switch methodResp[1] {
	case 0x00:
	case 0x02:
		if len(username) > 255 || len(password) > 255 {
			return nil, errors.New("netwatch/socks5: credentials exceed 255 bytes")
		}
		authReq := make([]byte, 0, 3+len(username)+len(password))
		authReq = append(authReq, 0x01, byte(len(username)))
		authReq = append(authReq, username...)
		authReq = append(authReq, byte(len(password)))
		authReq = append(authReq, password...)
		if _, err := conn.Write(authReq); err != nil {
			return nil, err
		}
		var authResp [2]byte
		if _, err := io.ReadFull(conn, authResp[:]); err != nil {
			return nil, err
		}
		if authResp[1] != 0x00 {
			return nil, errors.New("netwatch/socks5: username/password auth rejected")
		}
	default:
		return nil, fmt.Errorf("netwatch/socks5: no acceptable auth method (0x%02x)", methodResp[1])
	}

	reqPkt := make([]byte, 0, 7+len(host))
	reqPkt = append(reqPkt, 0x05, 0x01, 0x00)
	if addr, err := netip.ParseAddr(host); err == nil {
		u := addr.Unmap()
		if u.Is4() {
			b4 := u.As4()
			reqPkt = append(reqPkt, 0x01)
			reqPkt = append(reqPkt, b4[:]...)
		} else {
			b16 := u.As16()
			reqPkt = append(reqPkt, 0x04)
			reqPkt = append(reqPkt, b16[:]...)
		}
	} else {
		if len(host) > 255 {
			return nil, errors.New("netwatch/socks5: domain exceeds 255 bytes")
		}
		reqPkt = append(reqPkt, 0x03, byte(len(host)))
		reqPkt = append(reqPkt, host...)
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
		return nil, fmt.Errorf("netwatch/socks5: CONNECT failed with status 0x%02x", hdr[1])
	}
	var skipLen int
	switch hdr[3] {
	case 0x01:
		skipLen = 4 + 2
	case 0x04:
		skipLen = 16 + 2
	case 0x03:
		var domLen [1]byte
		if _, err := io.ReadFull(conn, domLen[:]); err != nil {
			return nil, err
		}
		skipLen = int(domLen[0]) + 2
	default:
		return nil, fmt.Errorf("netwatch/socks5: unknown ATYP 0x%02x", hdr[3])
	}
	discard := make([]byte, skipLen)
	if _, err := io.ReadFull(conn, discard); err != nil {
		return nil, err
	}

	closeOnErr = false
	return conn, nil
}
