package zapret

import (
	"bufio"
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gungnir-vpn/gungnir-vpn/daemon-windows/runner"
)

const (
	defaultTargetRequestTimeout = 4 * time.Second
	defaultTargetReadLimitBytes = 32 * 1024
)

// ProbeTarget describes a single HTTPS endpoint checked by TargetsProber.
type ProbeTarget struct {
	Name     string
	URL      string
	Category string // "youtube", "discord", or "other"
}

// TargetsProber evaluates whether the currently active Zapret process unblocks
// real DPI targets (YouTube, Discord, etc.) from zapretDir.
type TargetsProber interface {
	ProbeTargets(ctx context.Context, zapretDir string) (StrategyProbeResult, error)
}

// TargetsProberFunc adapts a function to TargetsProber.
type TargetsProberFunc func(ctx context.Context, zapretDir string) (StrategyProbeResult, error)

// ProbeTargets invokes the wrapped function.
func (f TargetsProberFunc) ProbeTargets(ctx context.Context, zapretDir string) (StrategyProbeResult, error) {
	return f(ctx, zapretDir)
}

// TargetsProberConfig configures NewPhysicalTargetsProber.
type TargetsProberConfig struct {
	Targets           []ProbeTarget
	DialContext       func(ctx context.Context, network, addr string) (net.Conn, error)
	TLSConfig         *tls.Config
	RequestTimeout    time.Duration
	MaxReadBytes      int64
	SkipInterfaceBind bool
}

var defaultProbeTargets = []ProbeTarget{
	{Name: "YouTubeWeb", URL: "https://www.youtube.com", Category: "youtube"},
	{Name: "YouTubeShort", URL: "https://youtu.be", Category: "youtube"},
	{Name: "YouTubeImg", URL: "https://i.ytimg.com", Category: "youtube"},
	{Name: "YouTubeVideoRedirect", URL: "https://redirector.googlevideo.com", Category: "youtube"},
	{Name: "DiscordMain", URL: "https://discord.com", Category: "discord"},
	{Name: "DiscordGateway", URL: "https://gateway.discord.gg", Category: "discord"},
	{Name: "DiscordCDN", URL: "https://cdn.discordapp.com", Category: "discord"},
	{Name: "DiscordUpdates", URL: "https://updates.discord.com", Category: "discord"},
}

// LoadProbeTargets parses `<zapretDir>/utils/targets.txt` (`KeyName = "https://..."`)
// safely, skipping non-HTTPS and `PING:` lines, and falls back to canonical
// YouTube and Discord targets if none are available.
func LoadProbeTargets(zapretDir string) []ProbeTarget {
	if strings.TrimSpace(zapretDir) == "" {
		return cloneProbeTargets(defaultProbeTargets)
	}
	path := filepath.Join(zapretDir, "utils", "targets.txt")
	f, err := os.Open(path)
	if err != nil {
		return cloneProbeTargets(defaultProbeTargets)
	}
	defer f.Close()

	var parsed []ProbeTarget
	scanner := bufio.NewScanner(f)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || strings.HasPrefix(line, ";") {
			continue
		}
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		name := strings.TrimSpace(line[:eq])
		rawVal := strings.TrimSpace(line[eq+1:])
		if name == "" || rawVal == "" {
			continue
		}
		rawVal = strings.Trim(rawVal, `"'`)
		if strings.HasPrefix(strings.ToUpper(rawVal), "PING:") {
			continue
		}
		u, err := url.Parse(rawVal)
		if err != nil || !strings.EqualFold(u.Scheme, "https") || u.Host == "" {
			continue
		}
		cat := classifyTargetCategory(name, u.Host)
		if cat == "other" {
			// Skip unrelated CDN/utility checks (e.g., Cloudflare/Google main) when
			// selecting YouTube/Discord bypass strategies unless needed elsewhere.
			continue
		}
		parsed = append(parsed, ProbeTarget{
			Name:     name,
			URL:      u.String(),
			Category: cat,
		})
	}

	if len(parsed) == 0 {
		return cloneProbeTargets(defaultProbeTargets)
	}
	return ensureCoreCategories(parsed)
}

func cloneProbeTargets(in []ProbeTarget) []ProbeTarget {
	out := make([]ProbeTarget, len(in))
	copy(out, in)
	return out
}

func classifyTargetCategory(name, host string) string {
	combined := strings.ToLower(name + " " + host)
	switch {
	case strings.Contains(combined, "youtube") || strings.Contains(combined, "youtu.be") ||
		strings.Contains(combined, "ytimg") || strings.Contains(combined, "googlevideo"):
		return "youtube"
	case strings.Contains(combined, "discord"):
		return "discord"
	default:
		return "other"
	}
}

func ensureCoreCategories(targets []ProbeTarget) []ProbeTarget {
	var hasYT, hasDiscord bool
	for _, t := range targets {
		switch t.Category {
		case "youtube":
			hasYT = true
		case "discord":
			hasDiscord = true
		}
	}
	out := cloneProbeTargets(targets)
	if !hasYT {
		for _, def := range defaultProbeTargets {
			if def.Category == "youtube" {
				out = append(out, def)
			}
		}
	}
	if !hasDiscord {
		for _, def := range defaultProbeTargets {
			if def.Category == "discord" {
				out = append(out, def)
			}
		}
	}
	return out
}

type physicalTargetsProber struct {
	cfg TargetsProberConfig
}

// NewPhysicalTargetsProber creates a TargetsProber that tests HTTPS HEAD
// across YouTube and Discord targets with keep-alives and redirects disabled
// so every strategy step triggers a fresh HTTP/1.1 TLS handshake through
// winws2.exe on the active physical NIC, matching Flowseal curl.exe -I behavior.
func NewPhysicalTargetsProber(cfg TargetsProberConfig) TargetsProber {
	if cfg.RequestTimeout <= 0 {
		cfg.RequestTimeout = defaultTargetRequestTimeout
	}
	if cfg.MaxReadBytes <= 0 {
		cfg.MaxReadBytes = defaultTargetReadLimitBytes
	}
	return &physicalTargetsProber{cfg: cfg}
}

type singleTargetOutcome struct {
	target    ProbeTarget
	ok        bool
	latencyMs int64
	errDetail string
}

func (p *physicalTargetsProber) ProbeTargets(ctx context.Context, zapretDir string) (StrategyProbeResult, error) {
	targets := p.cfg.Targets
	if len(targets) == 0 {
		targets = LoadProbeTargets(zapretDir)
	}
	if len(targets) == 0 {
		return StrategyProbeResult{Passed: false, Detail: "no probe targets configured"}, nil
	}

	dialContext := p.cfg.DialContext
	if dialContext == nil {
		var ifIndex uint32
		if !p.cfg.SkipInterfaceBind {
			idx, err := runner.ActivePhysicalInterfaceIndex(ctx)
			if err == nil && idx != 0 {
				ifIndex = idx
			}
		}
		dialer := &net.Dialer{
			Timeout:   p.cfg.RequestTimeout,
			KeepAlive: -1,
		}
		if ifIndex != 0 {
			dialer.Control = func(network, address string, rawConn syscall.RawConn) error {
				return runner.BindSocketToInterface(network, rawConn, ifIndex)
			}
		}
		dialContext = dialer.DialContext
	}

	var tlsCfg *tls.Config
	if p.cfg.TLSConfig != nil {
		tlsCfg = p.cfg.TLSConfig.Clone()
	} else {
		tlsCfg = &tls.Config{}
	}
	if len(tlsCfg.NextProtos) == 0 {
		tlsCfg.NextProtos = []string{"http/1.1"}
	}

	transport := &http.Transport{
		Proxy:                 nil,
		DialContext:           dialContext,
		DisableKeepAlives:     true,
		ForceAttemptHTTP2:     false,
		TLSNextProto:          make(map[string]func(string, *tls.Conn) http.RoundTripper),
		TLSHandshakeTimeout:   p.cfg.RequestTimeout,
		ResponseHeaderTimeout: p.cfg.RequestTimeout,
		TLSClientConfig:       tlsCfg,
	}
	defer transport.CloseIdleConnections()

	client := &http.Client{
		Transport: transport,
		Timeout:   p.cfg.RequestTimeout,
		CheckRedirect: func(_ *http.Request, _ []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	outcomes := make([]singleTargetOutcome, len(targets))
	var wg sync.WaitGroup
	for i, t := range targets {
		wg.Add(1)
		go func(idx int, target ProbeTarget) {
			defer wg.Done()
			outcomes[idx] = p.probeOne(ctx, client, target)
		}(i, t)
	}
	wg.Wait()

	var (
		ytTotal, ytPassed           int
		discordTotal, discordPassed int
		otherTotal, otherPassed     int
		totalPassed                 int
		latencySum                  int64
		failures                    []string
	)
	for _, out := range outcomes {
		switch out.target.Category {
		case "youtube":
			ytTotal++
			if out.ok {
				ytPassed++
			}
		case "discord":
			discordTotal++
			if out.ok {
				discordPassed++
			}
		default:
			otherTotal++
			if out.ok {
				otherPassed++
			}
		}
		if out.ok {
			totalPassed++
			latencySum += out.latencyMs
		} else {
			failures = append(failures, formatTargetFailure(out))
		}
	}

	ytOK := ytTotal == 0 || ytPassed >= 1
	discordOK := discordTotal == 0 || discordPassed >= 1
	otherOK := otherTotal == 0 || otherPassed >= 1 || ytTotal > 0 || discordTotal > 0
	passed := totalPassed > 0 && ytOK && discordOK && otherOK

	var avgLatency int64 = 1
	if totalPassed > 0 {
		avgLatency = max(int64(1), latencySum/int64(totalPassed))
	}

	detail := fmt.Sprintf("yt %d/%d, discord %d/%d (%d/%d passed)", ytPassed, ytTotal, discordPassed, discordTotal, totalPassed, len(targets))
	if len(failures) > 0 {
		const maxShownFailures = 4
		shown := failures
		suffix := ""
		if len(failures) > maxShownFailures {
			shown = failures[:maxShownFailures]
			suffix = fmt.Sprintf(" (+%d more)", len(failures)-maxShownFailures)
		}
		detail += "; failed: " + strings.Join(shown, ", ") + suffix
	}

	return StrategyProbeResult{
		Passed:    passed,
		Score:     totalPassed,
		Detail:    detail,
		LatencyMs: avgLatency,
	}, nil
}

func formatTargetFailure(out singleTargetOutcome) string {
	host := ""
	if u, err := url.Parse(out.target.URL); err == nil {
		host = u.Hostname()
	}
	label := strings.TrimSpace(out.target.Name)
	switch {
	case label != "" && host != "" && !strings.EqualFold(label, host):
		label = fmt.Sprintf("%s (%s)", label, host)
	case label == "" && host != "":
		label = host
	case label == "":
		label = "unknown"
	}
	reason := strings.TrimSpace(out.errDetail)
	if reason == "" {
		reason = "failed"
	}
	return fmt.Sprintf("%s: %s", label, reason)
}

func (p *physicalTargetsProber) probeOne(ctx context.Context, client *http.Client, target ProbeTarget) singleTargetOutcome {
	reqCtx, cancel := context.WithTimeout(ctx, p.cfg.RequestTimeout)
	defer cancel()

	req, err := http.NewRequestWithContext(reqCtx, http.MethodHead, target.URL, nil)
	if err != nil {
		return singleTargetOutcome{target: target, errDetail: err.Error()}
	}
	req.Close = true
	req.Header.Set("Connection", "close")
	req.Header.Set("User-Agent", "Mozilla/5.0 (Windows NT 10.0; Win64; x64)")

	started := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		var urlErr *url.Error
		if errors.As(err, &urlErr) && urlErr.Err != nil {
			err = urlErr.Err
		}
		return singleTargetOutcome{target: target, errDetail: err.Error()}
	}
	defer resp.Body.Close()

	elapsed := max(int64(1), time.Since(started).Milliseconds())
	if resp.StatusCode >= 500 {
		return singleTargetOutcome{
			target:    target,
			latencyMs: elapsed,
			errDetail: fmt.Sprintf("HTTP %d", resp.StatusCode),
		}
	}
	return singleTargetOutcome{
		target:    target,
		ok:        true,
		latencyMs: elapsed,
	}
}
