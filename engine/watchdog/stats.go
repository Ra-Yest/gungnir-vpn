package watchdog

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"google.golang.org/protobuf/encoding/protowire"
)

const (
	defaultStatsTimeout  = 2 * time.Second
	maxExpvarBodyBytes   = 2 << 20
	maxGRPCResponseBytes = 256 << 10
	grpcGetStatsPath     = "/xray.app.stats.command.StatsService/GetStats"
	defaultDirectStatTag = "direct"
)

// StatsBackend identifies which telemetry source produced a CounterSnapshot.
type StatsBackend string

const (
	StatsBackendExpvar StatsBackend = "expvar"
	StatsBackendGRPC   StatsBackend = "grpc"
)

// TrafficCounters holds cumulative uplink and downlink byte counters for an outbound tag.
type TrafficCounters struct {
	Uplink   uint64 `json:"uplink"`
	Downlink uint64 `json:"downlink"`
}

// CounterSnapshot holds cumulative outbound counters polled from Xray.
type CounterSnapshot struct {
	ActiveTag string                     `json:"active_tag"`
	Active    TrafficCounters            `json:"active"`
	Direct    TrafficCounters            `json:"direct"`
	Backend   StatsBackend               `json:"backend"`
	Nodes     map[string]TrafficCounters `json:"-"`
}

// StatsSource polls cumulative outbound traffic counters for activeTag (and optional directTag).
type StatsSource interface {
	PollOutbound(ctx context.Context, activeTag, directTag string) (CounterSnapshot, error)
}

// ExpvarStatsClient polls Xray's /debug/vars endpoint (stats.outbound.<tag>).
type ExpvarStatsClient struct {
	Endpoint string
	Client   *http.Client
	PoolTags []string
}

// NewExpvarStatsClient builds an ExpvarStatsClient for 127.0.0.1:<metricsPort>/debug/vars.
func NewExpvarStatsClient(metricsPort int, client *http.Client) *ExpvarStatsClient {
	if client == nil {
		client = &http.Client{Timeout: defaultStatsTimeout}
	}
	endpoint := ""
	if metricsPort > 0 {
		endpoint = fmt.Sprintf("http://127.0.0.1:%d/debug/vars", metricsPort)
	}
	return &ExpvarStatsClient{Endpoint: endpoint, Client: client}
}

// PollOutbound fetches /debug/vars and extracts stats.outbound.<activeTag> and stats.outbound.<directTag>.
func (c *ExpvarStatsClient) PollOutbound(ctx context.Context, activeTag, directTag string) (CounterSnapshot, error) {
	if strings.TrimSpace(c.Endpoint) == "" {
		return CounterSnapshot{}, errors.New("watchdog/stats: empty /debug/vars endpoint")
	}
	if strings.TrimSpace(activeTag) == "" {
		return CounterSnapshot{}, errors.New("watchdog/stats: empty active outbound tag")
	}
	if directTag == "" {
		directTag = defaultDirectStatTag
	}
	client := c.Client
	if client == nil {
		client = &http.Client{Timeout: defaultStatsTimeout}
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.Endpoint, nil)
	if err != nil {
		return CounterSnapshot{}, fmt.Errorf("watchdog/stats: build /debug/vars request: %w", err)
	}
	resp, err := client.Do(req)
	if err != nil {
		return CounterSnapshot{}, fmt.Errorf("watchdog/stats: GET /debug/vars: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return CounterSnapshot{}, fmt.Errorf("watchdog/stats: /debug/vars HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxExpvarBodyBytes+1))
	if err != nil {
		return CounterSnapshot{}, fmt.Errorf("watchdog/stats: read /debug/vars: %w", err)
	}
	if len(body) > maxExpvarBodyBytes {
		return CounterSnapshot{}, errors.New("watchdog/stats: /debug/vars response exceeds 2 MiB")
	}
	return parseExpvarStats(body, activeTag, directTag, c.PoolTags)
}

// ParseExpvarStats parses Xray /debug/vars JSON and extracts stats.outbound.<activeTag>
// and stats.outbound.<directTag>.
func ParseExpvarStats(raw []byte, activeTag, directTag string) (CounterSnapshot, error) {
	return parseExpvarStats(raw, activeTag, directTag, nil)
}

func parseExpvarStats(raw []byte, activeTag, directTag string, tags []string) (CounterSnapshot, error) {
	if strings.TrimSpace(activeTag) == "" {
		return CounterSnapshot{}, errors.New("watchdog/stats: empty active outbound tag")
	}
	if directTag == "" {
		directTag = defaultDirectStatTag
	}
	var doc struct {
		Stats *struct {
			Outbound map[string]map[string]json.RawMessage `json:"outbound"`
		} `json:"stats"`
	}
	if err := json.Unmarshal(raw, &doc); err != nil {
		return CounterSnapshot{}, fmt.Errorf("watchdog/stats: decode /debug/vars json: %w", err)
	}
	if doc.Stats == nil || doc.Stats.Outbound == nil {
		return CounterSnapshot{}, errors.New("watchdog/stats: /debug/vars missing stats.outbound object")
	}
	snap, err := collectCounters(activeTag, tags, StatsBackendExpvar, func(tag string) (TrafficCounters, error) {
		fields := doc.Stats.Outbound[tag]
		if len(fields) == 0 {
			return TrafficCounters{}, errors.New("watchdog/stats: missing outbound counters")
		}
		return parseTagCounters(fields)
	})
	if err != nil {
		return CounterSnapshot{}, err
	}
	snap.Direct, err = parseTagCounters(doc.Stats.Outbound[directTag])
	return snap, err
}

// Keep the logical routing tag separate from Xray's per-outbound counters.
func collectCounters(active string, tags []string, backend StatsBackend, read func(string) (TrafficCounters, error)) (CounterSnapshot, error) {
	snap := CounterSnapshot{ActiveTag: active, Backend: backend}
	if len(tags) == 0 {
		var err error
		snap.Active, err = read(active)
		return snap, err
	}
	snap.Nodes = make(map[string]TrafficCounters, len(tags))
	for _, tag := range tags {
		if _, seen := snap.Nodes[tag]; seen {
			continue
		}
		c, err := read(tag)
		if err != nil {
			return CounterSnapshot{}, err
		}
		snap.Nodes[tag] = c
		snap.Active.Uplink += c.Uplink
		snap.Active.Downlink += c.Downlink
	}
	return snap, nil
}

func parseTagCounters(fields map[string]json.RawMessage) (TrafficCounters, error) {
	if len(fields) == 0 {
		return TrafficCounters{}, nil
	}
	up, err := parseCounterField(fields["uplink"])
	if err != nil {
		return TrafficCounters{}, fmt.Errorf("uplink: %w", err)
	}
	down, err := parseCounterField(fields["downlink"])
	if err != nil {
		return TrafficCounters{}, fmt.Errorf("downlink: %w", err)
	}
	return TrafficCounters{Uplink: up, Downlink: down}, nil
}

func parseCounterField(raw json.RawMessage) (uint64, error) {
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 || bytes.Equal(trimmed, []byte("null")) {
		return 0, errors.New("missing counter value")
	}
	if v, err := strconv.ParseUint(string(trimmed), 10, 64); err == nil {
		return v, nil
	}
	var f float64
	if err := json.Unmarshal(trimmed, &f); err != nil {
		return 0, fmt.Errorf("invalid numeric counter %q", string(trimmed))
	}
	if f < 0 {
		return 0, fmt.Errorf("negative counter value %v", f)
	}
	return uint64(f), nil
}

// GRPCStatsClient implements a pure-Go gRPC-over-h2c unary client for Xray's
// xray.app.stats.command.StatsService/GetStats API on 127.0.0.1:<apiPort>.
type GRPCStatsClient struct {
	BaseURL  string
	Client   *http.Client
	PoolTags []string
}

// NewGRPCStatsClient builds a gRPC StatsService fallback client targeting 127.0.0.1:<apiPort>.
func NewGRPCStatsClient(apiPort int, client *http.Client) *GRPCStatsClient {
	if client == nil {
		protocols := new(http.Protocols)
		protocols.SetUnencryptedHTTP2(true)
		client = &http.Client{Transport: &http.Transport{Protocols: protocols}, Timeout: defaultStatsTimeout}
	}
	baseURL := ""
	if apiPort > 0 {
		baseURL = fmt.Sprintf("http://127.0.0.1:%d", apiPort)
	}
	return &GRPCStatsClient{BaseURL: baseURL, Client: client}
}

// PollOutbound queries Xray StatsService/GetStats for outbound uplink/downlink counters.
func (c *GRPCStatsClient) PollOutbound(ctx context.Context, activeTag, directTag string) (CounterSnapshot, error) {
	if strings.TrimSpace(c.BaseURL) == "" {
		return CounterSnapshot{}, errors.New("watchdog/stats: empty gRPC StatsService base URL")
	}
	if strings.TrimSpace(activeTag) == "" {
		return CounterSnapshot{}, errors.New("watchdog/stats: empty active outbound tag")
	}
	if directTag == "" {
		directTag = defaultDirectStatTag
	}
	snap, err := collectCounters(activeTag, c.PoolTags, StatsBackendGRPC, func(tag string) (TrafficCounters, error) {
		up, err := c.getStat(ctx, fmt.Sprintf("outbound>>>%s>>>traffic>>>uplink", tag))
		if err != nil {
			return TrafficCounters{}, err
		}
		down, err := c.getStat(ctx, fmt.Sprintf("outbound>>>%s>>>traffic>>>downlink", tag))
		return TrafficCounters{Uplink: up, Downlink: down}, err
	})
	if err != nil {
		return CounterSnapshot{}, err
	}
	var direct TrafficCounters
	if directTag != activeTag {
		if dUp, dErr := c.getStat(ctx, fmt.Sprintf("outbound>>>%s>>>traffic>>>uplink", directTag)); dErr == nil {
			direct.Uplink = dUp
		}
		if dDown, dErr := c.getStat(ctx, fmt.Sprintf("outbound>>>%s>>>traffic>>>downlink", directTag)); dErr == nil {
			direct.Downlink = dDown
		}
	}
	snap.Direct = direct
	return snap, nil
}

func (c *GRPCStatsClient) getStat(ctx context.Context, name string) (uint64, error) {
	payload := encodeGetStatsRequest(name, false)
	frame := make([]byte, 5+len(payload))
	binary.BigEndian.PutUint32(frame[1:5], uint32(len(payload)))
	copy(frame[5:], payload)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+grpcGetStatsPath, bytes.NewReader(frame))
	if err != nil {
		return 0, fmt.Errorf("watchdog/stats: build gRPC GetStats request: %w", err)
	}
	req.Header.Set("Content-Type", "application/grpc")
	req.Header.Set("TE", "trailers")

	client := c.Client
	if client == nil {
		client = NewGRPCStatsClient(0, nil).Client
	}
	resp, err := client.Do(req)
	if err != nil {
		return 0, fmt.Errorf("watchdog/stats: gRPC GetStats %q: %w", name, err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return 0, fmt.Errorf("watchdog/stats: gRPC GetStats HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxGRPCResponseBytes+1))
	if err != nil {
		return 0, fmt.Errorf("watchdog/stats: read gRPC GetStats body: %w", err)
	}
	if len(body) > maxGRPCResponseBytes {
		return 0, errors.New("watchdog/stats: gRPC GetStats response too large")
	}

	grpcStatus := strings.TrimSpace(resp.Trailer.Get("Grpc-Status"))
	if grpcStatus == "" {
		grpcStatus = strings.TrimSpace(resp.Header.Get("Grpc-Status"))
	}
	if grpcStatus == "" {
		return 0, fmt.Errorf("watchdog/stats: missing gRPC status for %q", name)
	}
	if grpcStatus != "0" {
		return 0, fmt.Errorf("watchdog/stats: gRPC status %s", grpcStatus)
	}
	if len(body) < 5 || body[0] != 0 {
		return 0, errors.New("watchdog/stats: invalid gRPC frame header")
	}
	msgLen := binary.BigEndian.Uint32(body[1:5])
	if uint64(len(body)-5) < uint64(msgLen) {
		return 0, errors.New("watchdog/stats: truncated gRPC frame payload")
	}
	if uint64(len(body)-5) != uint64(msgLen) {
		return 0, errors.New("watchdog/stats: trailing bytes in unary gRPC response")
	}
	val, err := decodeGetStatsResponse(body[5:5+int(msgLen)], name)
	if err != nil || val < 0 {
		if err != nil {
			return 0, err
		}
		return 0, fmt.Errorf("watchdog/stats: negative gRPC counter %d", val)
	}
	return uint64(val), nil
}

func encodeGetStatsRequest(name string, reset bool) []byte {
	var b []byte
	if name != "" {
		b = protowire.AppendTag(b, 1, protowire.BytesType)
		b = protowire.AppendString(b, name)
	}
	if reset {
		b = protowire.AppendTag(b, 2, protowire.VarintType)
		b = protowire.AppendVarint(b, 1)
	}
	return b
}

func decodeGetStatsResponse(b []byte, expectedName string) (int64, error) {
	var statMsg []byte
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return 0, fmt.Errorf("watchdog/stats: invalid GetStatsResponse: %v", protowire.ParseError(n))
		}
		b = b[n:]
		if num == 1 && typ == protowire.BytesType {
			v, m := protowire.ConsumeBytes(b)
			if m < 0 {
				return 0, fmt.Errorf("watchdog/stats: invalid stat field: %v", protowire.ParseError(m))
			}
			statMsg, b = v, b[m:]
		} else {
			m := protowire.ConsumeFieldValue(num, typ, b)
			if m < 0 {
				return 0, fmt.Errorf("watchdog/stats: skip field: %v", protowire.ParseError(m))
			}
			b = b[m:]
		}
	}
	if len(statMsg) == 0 {
		return 0, errors.New("watchdog/stats: missing gRPC stat")
	}
	var statName string
	var value int64
	for len(statMsg) > 0 {
		num, typ, n := protowire.ConsumeTag(statMsg)
		if n < 0 {
			return 0, fmt.Errorf("watchdog/stats: invalid Stat tag: %v", protowire.ParseError(n))
		}
		statMsg = statMsg[n:]
		switch {
		case num == 1 && typ == protowire.BytesType:
			s, m := protowire.ConsumeString(statMsg)
			if m < 0 {
				return 0, fmt.Errorf("watchdog/stats: invalid Stat.name: %v", protowire.ParseError(m))
			}
			statName, statMsg = s, statMsg[m:]
		case num == 2 && typ == protowire.VarintType:
			v, m := protowire.ConsumeVarint(statMsg)
			if m < 0 {
				return 0, fmt.Errorf("watchdog/stats: invalid Stat.value: %v", protowire.ParseError(m))
			}
			value, statMsg = int64(v), statMsg[m:]
		default:
			m := protowire.ConsumeFieldValue(num, typ, statMsg)
			if m < 0 {
				return 0, fmt.Errorf("watchdog/stats: skip Stat field: %v", protowire.ParseError(m))
			}
			statMsg = statMsg[m:]
		}
	}
	if expectedName != "" && statName != expectedName {
		return 0, fmt.Errorf("watchdog/stats: gRPC Stat.name %q does not match requested %q", statName, expectedName)
	}
	return value, nil
}

// FallbackStatsSource polls Primary (/debug/vars) first and falls back to Fallback (gRPC StatsService).
type FallbackStatsSource struct {
	Primary  StatsSource
	Fallback StatsSource
}

// PollOutbound attempts Primary first, falling back to Fallback on error.
func (s *FallbackStatsSource) PollOutbound(ctx context.Context, activeTag, directTag string) (CounterSnapshot, error) {
	var primaryErr error
	if s.Primary != nil {
		if snap, err := s.Primary.PollOutbound(ctx, activeTag, directTag); err == nil {
			return snap, nil
		} else {
			primaryErr = err
		}
	}
	if s.Fallback != nil {
		snap, err := s.Fallback.PollOutbound(ctx, activeTag, directTag)
		if err == nil {
			return snap, nil
		}
		if primaryErr != nil {
			return CounterSnapshot{}, fmt.Errorf("watchdog/stats: primary (%v); fallback (%w)", primaryErr, err)
		}
		return CounterSnapshot{}, err
	}
	if primaryErr != nil {
		return CounterSnapshot{}, primaryErr
	}
	return CounterSnapshot{}, errors.New("watchdog/stats: no stats source configured")
}
