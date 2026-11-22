package netwatch

import (
	"bytes"
	"context"
	"crypto/sha256"
	"crypto/tls"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"math"
	"math/rand/v2"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

const (
	// DefaultDoHDelay is the Happy Eyeballs stagger delay before launching
	// parallel DoH resolution + direct-IP fetch (ADR-008: 800ms).
	DefaultDoHDelay = 800 * time.Millisecond

	// DefaultJitterFraction is the +-10% jitter applied to Profile-Update-Interval.
	DefaultJitterFraction = 0.10

	// DefaultMaxSubscriptionBytes caps fetched subscription payloads at 16 MiB.
	DefaultMaxSubscriptionBytes int64 = 16 * 1024 * 1024

	// DefaultUpdateIntervalHours is used when no positive interval is configured.
	DefaultUpdateIntervalHours int64 = 24
)

// DefaultDoHEndpoints lists IP-addressed RFC 8484 DoH resolvers independent of system DNS.
var DefaultDoHEndpoints = []string{"https://1.1.1.1/dns-query", "https://8.8.8.8/dns-query", "https://9.9.9.9/dns-query"}

// FetchRoute identifies which network path won the subscription fetch.
type FetchRoute string

const (
	RouteVPN    FetchRoute = "vpn"
	RouteDirect FetchRoute = "direct"
	RouteDoH    FetchRoute = "doh"
)

// DoHResolver resolves a hostname into IP addresses via DNS-over-HTTPS.
type DoHResolver interface {
	Resolve(ctx context.Context, host string) ([]netip.Addr, error)
}

// HTTPDoHResolver implements RFC 8484 DNS wire-format queries (A & AAAA)
// over HTTPS POST against IP-based DoH endpoints.
type HTTPDoHResolver struct {
	Endpoints []string
	Client    *http.Client
}

// NewHTTPDoHResolver creates an HTTPDoHResolver with DefaultDoHEndpoints when endpoints is empty.
func NewHTTPDoHResolver(endpoints []string, client *http.Client) *HTTPDoHResolver {
	var eps []string
	for _, ep := range endpoints {
		if t := strings.TrimSpace(ep); t != "" {
			eps = append(eps, t)
		}
	}
	if len(eps) == 0 {
		eps = append([]string(nil), DefaultDoHEndpoints...)
	}
	if client == nil {
		client = &http.Client{Timeout: 4 * time.Second}
	}
	return &HTTPDoHResolver{Endpoints: eps, Client: client}
}

// Resolve resolves host using A and AAAA DNS wire queries over DoH.
func (r *HTTPDoHResolver) Resolve(ctx context.Context, host string) ([]netip.Addr, error) {
	host = strings.TrimSpace(strings.TrimSuffix(host, "."))
	if host == "" {
		return nil, errors.New("doh resolve: empty host")
	}
	if addr, err := netip.ParseAddr(host); err == nil {
		return []netip.Addr{addr.Unmap()}, nil
	}
	var errs []error
	for _, endpoint := range r.Endpoints {
		if addrs, err := r.queryEndpoint(ctx, endpoint, host); err == nil && len(addrs) > 0 {
			return addrs, nil
		} else if err != nil {
			errs = append(errs, err)
		}
	}
	if len(errs) == 0 {
		return nil, fmt.Errorf("doh resolve %q: no records found", host)
	}
	return nil, errors.Join(errs...)
}

func (r *HTTPDoHResolver) queryEndpoint(ctx context.Context, endpoint, host string) ([]netip.Addr, error) {
	type qres struct {
		addrs []netip.Addr
		err   error
	}
	chA, chAAAA := make(chan qres, 1), make(chan qres, 1)
	go func() { a, e := r.queryType(ctx, endpoint, host, 1); chA <- qres{a, e} }()
	go func() { a, e := r.queryType(ctx, endpoint, host, 28); chAAAA <- qres{a, e} }()
	resA, resAAAA := <-chA, <-chAAAA

	seen := make(map[netip.Addr]struct{})
	var out []netip.Addr
	for _, list := range [][]netip.Addr{resA.addrs, resAAAA.addrs} {
		for _, a := range list {
			if _, ok := seen[a]; !ok {
				seen[a] = struct{}{}
				out = append(out, a)
			}
		}
	}
	if len(out) > 0 {
		return out, nil
	}
	return nil, errors.Join(resA.err, resAAAA.err)
}

func (r *HTTPDoHResolver) queryType(ctx context.Context, endpoint, host string, qtype uint16) ([]netip.Addr, error) {
	wireReq, err := buildDNSQuery(host, qtype)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(wireReq))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/dns-message")
	req.Header.Set("Accept", "application/dns-message")
	client := r.Client
	if client == nil {
		client = &http.Client{Timeout: 4 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("doh %s status %d", endpoint, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	if err != nil {
		return nil, err
	}
	return parseDNSResponse(body)
}

func buildDNSQuery(host string, qtype uint16) ([]byte, error) {
	var qname bytes.Buffer
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > 63 {
			return nil, fmt.Errorf("invalid dns label %q", label)
		}
		qname.WriteByte(byte(len(label)))
		qname.WriteString(label)
	}
	qname.WriteByte(0)
	if qname.Len() > 255 {
		return nil, fmt.Errorf("dns name too long: %d", qname.Len())
	}
	pkt := make([]byte, 12+qname.Len()+4)
	binary.BigEndian.PutUint16(pkt[2:4], 0x0100) // RD=1, ID=0 per RFC 8484 §4.1
	binary.BigEndian.PutUint16(pkt[4:6], 1)
	copy(pkt[12:], qname.Bytes())
	off := 12 + qname.Len()
	binary.BigEndian.PutUint16(pkt[off:off+2], qtype)
	binary.BigEndian.PutUint16(pkt[off+2:off+4], 1)
	return pkt, nil
}

func parseDNSResponse(pkt []byte) ([]netip.Addr, error) {
	if len(pkt) < 12 {
		return nil, errors.New("dns response truncated header")
	}
	if rcode := pkt[3] & 0x0F; rcode != 0 {
		return nil, fmt.Errorf("dns rcode %d", rcode)
	}
	qdCount, anCount := int(binary.BigEndian.Uint16(pkt[4:6])), int(binary.BigEndian.Uint16(pkt[6:8]))
	off := 12
	var err error
	for range qdCount {
		if off, err = skipDNSName(pkt, off); err != nil || off+4 > len(pkt) {
			return nil, errors.New("dns response malformed question")
		}
		off += 4
	}
	var addrs []netip.Addr
	for range anCount {
		if off, err = skipDNSName(pkt, off); err != nil || off+10 > len(pkt) {
			return nil, errors.New("dns response malformed answer")
		}
		rtype, rclass := binary.BigEndian.Uint16(pkt[off:off+2]), binary.BigEndian.Uint16(pkt[off+2:off+4])
		rdlen := int(binary.BigEndian.Uint16(pkt[off+8 : off+10]))
		off += 10
		if off+rdlen > len(pkt) {
			return nil, errors.New("dns response truncated rdata")
		}
		if rclass == 1 && rtype == 1 && rdlen == 4 {
			addrs = append(addrs, netip.AddrFrom4([4]byte(pkt[off:off+4])))
		} else if rclass == 1 && rtype == 28 && rdlen == 16 {
			addrs = append(addrs, netip.AddrFrom16([16]byte(pkt[off:off+16])))
		}
		off += rdlen
	}
	return addrs, nil
}

func skipDNSName(pkt []byte, off int) (int, error) {
	for range len(pkt) {
		if off >= len(pkt) {
			return 0, errors.New("dns name out of bounds")
		}
		b := pkt[off]
		if b == 0 {
			return off + 1, nil
		}
		if b&0xC0 == 0xC0 && off+1 < len(pkt) {
			return off + 2, nil
		}
		if b&0xC0 != 0 {
			return 0, errors.New("dns invalid label")
		}
		off += 1 + int(b)
	}
	return 0, errors.New("dns name too long")
}

// HTTPError represents a non-accepted HTTP status received during fetch.
type HTTPError struct {
	StatusCode int
	Header     http.Header
	Body       []byte
}

func (e *HTTPError) Error() string { return fmt.Sprintf("http status %d", e.StatusCode) }

// FetchRequest configures a subscription fetch attempt.
type FetchRequest struct {
	URL                                        string
	ConnectionState                            rpc.ConnectionState
	Headers                                    http.Header
	ETag, LastModified, PreviousBodySHA256     string
}

// FetchResult holds the outcome of a successful or 304/404-HWID fetch.
type FetchResult struct {
	StatusCode                 int
	NotModified, BodyUnchanged bool
	Body                       []byte
	BodySHA256                 string
	Headers                    http.Header
	ETag, LastModified         string
	ServerDate                 *time.Time
	Route                      FetchRoute
	ResolvedIP                 string
	FallbackUsed               bool
}

// FetcherConfig configures a Happy Eyeballs SubscriptionFetcher.
type FetcherConfig struct {
	DirectClient, VPNClient *http.Client
	DoHBaseTransport        *http.Transport
	DoHResolver             DoHResolver
	DoHDelay                time.Duration
	MaxBodyBytes            int64
	AllowInsecureHTTP       bool
	RandFloat64             func() float64
}

// SubscriptionFetcher implements ADR-008 Happy Eyeballs subscription fetching:
// VPN-first when ConnectedVerified (with direct+DoH fallback), or parallel
// direct + 800ms staggered DoH race with ETag/Last-Modified caching headers.
type SubscriptionFetcher struct {
	directClient, vpnClient *http.Client
	dohBaseTransport        *http.Transport
	dohResolver             DoHResolver
	dohDelay                time.Duration
	maxBodyBytes            int64
	allowInsecureHTTP       bool
	randFloat64             func() float64
}

// NewSubscriptionFetcher creates a SubscriptionFetcher with ADR-008 defaults.
func NewSubscriptionFetcher(cfg FetcherConfig) *SubscriptionFetcher {
	if cfg.DirectClient == nil {
		cfg.DirectClient = &http.Client{Timeout: 10 * time.Second}
	}
	if cfg.DoHDelay <= 0 {
		cfg.DoHDelay = DefaultDoHDelay
	}
	if cfg.MaxBodyBytes <= 0 {
		cfg.MaxBodyBytes = DefaultMaxSubscriptionBytes
	}
	if cfg.DoHResolver == nil {
		cfg.DoHResolver = NewHTTPDoHResolver(nil, nil)
	}
	if cfg.RandFloat64 == nil {
		cfg.RandFloat64 = rand.Float64
	}
	return &SubscriptionFetcher{
		directClient: cfg.DirectClient, vpnClient: cfg.VPNClient, dohBaseTransport: cfg.DoHBaseTransport,
		dohResolver: cfg.DoHResolver, dohDelay: cfg.DoHDelay, maxBodyBytes: cfg.MaxBodyBytes,
		allowInsecureHTTP: cfg.AllowInsecureHTTP, randFloat64: cfg.RandFloat64,
	}
}

// ValidateSubscriptionURL checks that rawURL is a valid https:// URL without embedded userinfo.
func ValidateSubscriptionURL(rawURL string, allowHTTP bool) (*url.URL, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" {
		return nil, errors.New("empty subscription url")
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return nil, err
	}
	if scheme := strings.ToLower(u.Scheme); scheme != "https" && !(allowHTTP && scheme == "http") {
		return nil, fmt.Errorf("unsupported url scheme %q", u.Scheme)
	}
	if u.User != nil {
		return nil, errors.New("subscription url must not contain userinfo")
	}
	if u.Host == "" || u.Hostname() == "" {
		return nil, errors.New("subscription url must contain host")
	}
	return u, nil
}

// Fetch downloads the subscription using VPN-first when ConnectedVerified, or
// the direct + 800ms parallel DoH Happy Eyeballs race otherwise.
func (f *SubscriptionFetcher) Fetch(ctx context.Context, req FetchRequest) (*FetchResult, error) {
	origURL, err := ValidateSubscriptionURL(req.URL, f.allowInsecureHTTP)
	if err != nil {
		return nil, err
	}
	var vpnErr error
	if req.ConnectionState == rpc.ConnectionStateConnectedVerified && f.vpnClient != nil {
		res, err := f.doSingleFetch(ctx, f.vpnClient, req, origURL, origURL.String(), "", RouteVPN)
		if err == nil {
			return res, nil
		}
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}
		vpnErr = err
	}
	res, raceErr := f.fetchHappyEyeballs(ctx, req, origURL)
	if raceErr != nil {
		return nil, errors.Join(vpnErr, raceErr)
	}
	if vpnErr != nil {
		res.FallbackUsed = true
	}
	return res, nil
}

type fetchOutcome struct {
	res *FetchResult
	err error
}

func (f *SubscriptionFetcher) fetchHappyEyeballs(ctx context.Context, req FetchRequest, origURL *url.URL) (*FetchResult, error) {
	raceCtx, raceCancel := context.WithCancel(ctx)
	defer raceCancel()

	directCh, dohCh := make(chan fetchOutcome, 1), make(chan fetchOutcome, 1)
	go func() {
		r, e := f.doSingleFetch(raceCtx, f.directClient, req, origURL, origURL.String(), "", RouteDirect)
		directCh <- fetchOutcome{r, e}
	}()
	var dohOnce sync.Once
	startDoH := func() {
		dohOnce.Do(func() {
			go func() { r, e := f.fetchViaDoH(raceCtx, req, origURL); dohCh <- fetchOutcome{r, e} }()
		})
	}
	timer := time.NewTimer(f.dohDelay)
	defer timer.Stop()

	var directDone, dohStarted, dohDone bool
	var directErr, dohErr error
	for {
		var activeTimer <-chan time.Time
		if !dohStarted {
			activeTimer = timer.C
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case out := <-directCh:
			directDone, directCh = true, nil
			if out.err == nil {
				raceCancel()
				return out.res, nil
			}
			directErr = out.err
			if !dohStarted {
				timer.Stop()
				dohStarted = true
				startDoH()
			} else if dohDone {
				return nil, errors.Join(directErr, dohErr)
			}
		case <-activeTimer:
			dohStarted = true
			startDoH()
		case out := <-dohCh:
			dohDone, dohCh = true, nil
			if out.err == nil {
				raceCancel()
				return out.res, nil
			}
			dohErr = out.err
			if directDone {
				return nil, errors.Join(directErr, dohErr)
			}
		}
	}
}

func (f *SubscriptionFetcher) fetchViaDoH(ctx context.Context, req FetchRequest, origURL *url.URL) (*FetchResult, error) {
	hostname := origURL.Hostname()
	addrs, err := f.dohResolver.Resolve(ctx, hostname)
	if err != nil {
		return nil, err
	}
	if len(addrs) == 0 {
		return nil, fmt.Errorf("doh resolve %q: empty result", hostname)
	}
	var errs []error
	for _, addr := range addrs {
		ip := addr.Unmap()
		targetURL := rewriteURLHostWithIP(origURL, ip)
		dohClient, cleanup := f.clientForDoHIP(origURL, targetURL.Host)
		res, err := f.doSingleFetch(ctx, dohClient, req, origURL, targetURL.String(), ip.String(), RouteDoH)
		cleanup()
		if err == nil {
			res.FallbackUsed = true
			return res, nil
		}
		errs = append(errs, err)
		if ctx.Err() != nil {
			break
		}
	}
	return nil, errors.Join(errs...)
}

type dohRoundTripper struct {
	targetHost        string
	ipTransport       *http.Transport
	redirectTransport *http.Transport
}

func (d dohRoundTripper) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.URL != nil && strings.EqualFold(r.URL.Host, d.targetHost) {
		return d.ipTransport.RoundTrip(r)
	}
	return d.redirectTransport.RoundTrip(r)
}

func (f *SubscriptionFetcher) clientForDoHIP(origURL *url.URL, targetHost string) (*http.Client, func()) {
	var baseTransport *http.Transport
	if f.dohBaseTransport != nil {
		baseTransport = f.dohBaseTransport.Clone()
	} else if t, ok := f.directClient.Transport.(*http.Transport); ok && t != nil {
		baseTransport = t.Clone()
	} else {
		baseTransport = http.DefaultTransport.(*http.Transport).Clone()
	}
	baseTransport.DisableKeepAlives = true

	redirectTransport := baseTransport.Clone()
	redirectTransport.DisableKeepAlives = true

	ipTransport := baseTransport
	tlsCfg := &tls.Config{MinVersion: tls.VersionTLS12}
	if ipTransport.TLSClientConfig != nil {
		tlsCfg = ipTransport.TLSClientConfig.Clone()
	}
	if tlsCfg.ServerName == "" {
		tlsCfg.ServerName = origURL.Hostname()
	}
	ipTransport.TLSClientConfig = tlsCfg

	timeout := f.directClient.Timeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	rt := dohRoundTripper{
		targetHost:        targetHost,
		ipTransport:       ipTransport,
		redirectTransport: redirectTransport,
	}
	cleanup := func() {
		ipTransport.CloseIdleConnections()
		redirectTransport.CloseIdleConnections()
	}
	return &http.Client{Transport: rt, Timeout: timeout, CheckRedirect: f.directClient.CheckRedirect}, cleanup
}

func (f *SubscriptionFetcher) wrapRedirectCheck(client *http.Client, origURL *url.URL, route FetchRoute, targetHost string) *http.Client {
	c := *client
	origCheckRedirect := c.CheckRedirect
	c.CheckRedirect = func(redirectReq *http.Request, via []*http.Request) error {
		if _, err := ValidateSubscriptionURL(redirectReq.URL.String(), f.allowInsecureHTTP); err != nil {
			return err
		}
		if route == RouteDoH && targetHost != "" && strings.EqualFold(redirectReq.URL.Host, targetHost) {
			redirectReq.Host = origURL.Host
		}
		if origCheckRedirect != nil {
			return origCheckRedirect(redirectReq, via)
		}
		if len(via) >= 10 {
			return errors.New("stopped after 10 redirects")
		}
		return nil
	}
	return &c
}

func (f *SubscriptionFetcher) doSingleFetch(
	ctx context.Context, client *http.Client, req FetchRequest,
	origURL *url.URL, targetURL, resolvedIP string, route FetchRoute,
) (*FetchResult, error) {
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodGet, targetURL, nil)
	if err != nil {
		return nil, err
	}
	for k, vals := range req.Headers {
		for _, v := range vals {
			httpReq.Header.Add(k, v)
		}
	}
	if req.ETag != "" {
		httpReq.Header.Set("If-None-Match", req.ETag)
	}
	if req.LastModified != "" {
		httpReq.Header.Set("If-Modified-Since", req.LastModified)
	}
	targetHost := ""
	if resolvedIP != "" {
		httpReq.Host = origURL.Host
		targetHost = httpReq.URL.Host
	}
	checkedClient := f.wrapRedirectCheck(client, origURL, route, targetHost)
	resp, err := checkedClient.Do(httpReq)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	body, err := io.ReadAll(io.LimitReader(resp.Body, f.maxBodyBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(body)) > f.maxBodyBytes {
		return nil, fmt.Errorf("subscription payload exceeds %d bytes", f.maxBodyBytes)
	}
	res := &FetchResult{
		StatusCode: resp.StatusCode, Headers: resp.Header.Clone(),
		ETag: strings.TrimSpace(resp.Header.Get("ETag")), LastModified: strings.TrimSpace(resp.Header.Get("Last-Modified")),
		Route: route, ResolvedIP: resolvedIP,
	}
	if t, err := http.ParseTime(strings.TrimSpace(resp.Header.Get("Date"))); err == nil {
		res.ServerDate = &t
	}
	switch {
	case resp.StatusCode == http.StatusNotModified:
		res.NotModified, res.BodyUnchanged, res.BodySHA256 = true, true, req.PreviousBodySHA256
		return res, nil
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		sum := sha256.Sum256(body)
		shaHex := hex.EncodeToString(sum[:])
		res.Body, res.BodySHA256 = body, shaHex
		res.BodyUnchanged = req.PreviousBodySHA256 != "" && strings.EqualFold(req.PreviousBodySHA256, shaHex)
		return res, nil
	case resp.StatusCode == http.StatusNotFound && hasRemnawaveHWIDHeader(resp.Header):
		res.Body = body
		return res, nil
	default:
		return nil, &HTTPError{StatusCode: resp.StatusCode, Header: resp.Header.Clone(), Body: body}
	}
}

func rewriteURLHostWithIP(orig *url.URL, ip netip.Addr) *url.URL {
	cloned := *orig
	if port := orig.Port(); port != "" {
		cloned.Host = net.JoinHostPort(ip.String(), port)
	} else if ip.Is6() {
		cloned.Host = "[" + ip.String() + "]"
	} else {
		cloned.Host = ip.String()
	}
	return &cloned
}

func hasRemnawaveHWIDHeader(h http.Header) bool {
	for k := range h {
		if strings.HasPrefix(strings.ToLower(k), "x-hwid-") {
			return true
		}
	}
	return false
}

// ApplyUpdateJitter applies +-10% jitter to base using u in [0.0, 1.0].
func ApplyUpdateJitter(base time.Duration, u float64) time.Duration {
	if base <= 0 {
		return 0
	}
	if math.IsNaN(u) || u < 0 {
		u = 0
	} else if u > 1 {
		u = 1
	}
	return time.Duration(math.Round(float64(base) * ((1.0 - DefaultJitterFraction) + 2.0*DefaultJitterFraction*u)))
}

// ComputeUpdateInterval calculates the next subscription refresh interval from
// Profile-Update-Interval (or optional user override) with +-10% jitter.
func ComputeUpdateInterval(intervalHours int64, overrideHours *int64, randFloat64 func() float64) time.Duration {
	hours := intervalHours
	if overrideHours != nil && *overrideHours > 0 {
		hours = *overrideHours
	}
	if hours <= 0 {
		hours = DefaultUpdateIntervalHours
	}
	if randFloat64 == nil {
		randFloat64 = rand.Float64
	}
	return ApplyUpdateJitter(time.Duration(hours)*time.Hour, randFloat64())
}

// BackoffDelay computes bounded exponential backoff for failed subscription refreshes.
func BackoffDelay(attempt int, base, maxDelay time.Duration) time.Duration {
	if base <= 0 {
		base = time.Minute
	}
	maxDelay = max(maxDelay, base)
	d := base
	for range min(max(attempt, 0), 30) {
		if d > maxDelay/2 {
			return maxDelay
		}
		d *= 2
	}
	return min(d, maxDelay)
}

// ParseRetryAfter parses an integer seconds Retry-After header if present.
func ParseRetryAfter(h http.Header) (time.Duration, bool) {
	if h == nil {
		return 0, false
	}
	if secs, err := strconv.ParseInt(strings.TrimSpace(h.Get("Retry-After")), 10, 64); err == nil && secs >= 0 {
		return time.Duration(secs) * time.Second, true
	}
	return 0, false
}
