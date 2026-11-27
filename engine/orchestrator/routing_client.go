package orchestrator

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"strconv"
	"strings"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"google.golang.org/protobuf/encoding/protowire"
)

const (
	defaultRoutingRPCTimeout = 1500 * time.Millisecond
	maxRoutingGRPCRespBytes  = 256 << 10

	grpcGetBalancerInfoPath        = "/xray.app.router.command.RoutingService/GetBalancerInfo"
	grpcOverrideBalancerTargetPath = "/xray.app.router.command.RoutingService/OverrideBalancerTarget"
	grpcAddRulePath                = "/xray.app.router.command.RoutingService/AddRule"
	grpcTestRoutePath              = "/xray.app.router.command.RoutingService/TestRoute"
)

// BalancerInfo describes Xray's active override and principle target state for a balancer.
type BalancerInfo struct {
	Tag              string
	OverrideTarget   string
	PrincipleTargets []string
}

// RoutingClient interacts with Xray's gRPC RoutingService on 127.0.0.1:<apiPort>.
type RoutingClient interface {
	GetBalancerInfo(ctx context.Context, apiPort int, balancerTag string) (*BalancerInfo, error)
	OverrideBalancerTarget(ctx context.Context, apiPort int, balancerTag, target string) error
	AddRule(ctx context.Context, apiPort int, rules []map[string]any, shouldAppend bool) error
	TestRoute(ctx context.Context, apiPort int, req *enginev1.TestRouteRequest) (string, error)
}

// GRPCRoutingClient implements RoutingClient over pure-Go HTTP/2 cleartext (h2c) gRPC.
type GRPCRoutingClient struct {
	Client  *http.Client
	Timeout time.Duration
}

// NewGRPCRoutingClient creates a pure-Go gRPC-over-h2c RoutingService client.
func NewGRPCRoutingClient(client *http.Client) *GRPCRoutingClient {
	if client == nil {
		protocols := new(http.Protocols)
		protocols.SetUnencryptedHTTP2(true)
		client = &http.Client{
			Transport: &http.Transport{
				Protocols:   protocols,
				DialContext: (&net.Dialer{Timeout: 300 * time.Millisecond}).DialContext,
			},
			Timeout: defaultRoutingRPCTimeout,
		}
	}
	return &GRPCRoutingClient{
		Client:  client,
		Timeout: defaultRoutingRPCTimeout,
	}
}

// GetBalancerInfo queries RoutingService.GetBalancerInfo for balancerTag.
func (c *GRPCRoutingClient) GetBalancerInfo(ctx context.Context, apiPort int, balancerTag string) (*BalancerInfo, error) {
	if strings.TrimSpace(balancerTag) == "" {
		return nil, fmt.Errorf("%w: balancerTag is required", ErrInvalidArgument)
	}
	reqBytes := encodeStringField1(balancerTag)
	respBytes, err := c.unaryCall(ctx, apiPort, grpcGetBalancerInfoPath, reqBytes)
	if err != nil {
		return nil, err
	}
	info, err := decodeGetBalancerInfoResponse(respBytes)
	if err != nil {
		return nil, err
	}
	info.Tag = balancerTag
	return info, nil
}

// OverrideBalancerTarget calls RoutingService.OverrideBalancerTarget.
// Passing an empty target clears any active manual override and returns control to the balancer pool.
func (c *GRPCRoutingClient) OverrideBalancerTarget(ctx context.Context, apiPort int, balancerTag, target string) error {
	if strings.TrimSpace(balancerTag) == "" {
		return fmt.Errorf("%w: balancerTag is required", ErrInvalidArgument)
	}
	var payload []byte
	payload = protowire.AppendTag(payload, 1, protowire.BytesType)
	payload = protowire.AppendString(payload, balancerTag)
	if target != "" {
		payload = protowire.AppendTag(payload, 2, protowire.BytesType)
		payload = protowire.AppendString(payload, target)
	}
	_, err := c.unaryCall(ctx, apiPort, grpcOverrideBalancerTargetPath, payload)
	return err
}

// AddRule calls RoutingService.AddRule with an encoded xray.app.router.Config TypedMessage.
func (c *GRPCRoutingClient) AddRule(ctx context.Context, apiPort int, rules []map[string]any, shouldAppend bool) error {
	routerCfg := encodeRouterConfig(rules)
	var typedMsg []byte
	typedMsg = protowire.AppendTag(typedMsg, 1, protowire.BytesType)
	typedMsg = protowire.AppendString(typedMsg, "xray.app.router.Config")
	typedMsg = protowire.AppendTag(typedMsg, 2, protowire.BytesType)
	typedMsg = protowire.AppendBytes(typedMsg, routerCfg)

	var req []byte
	req = protowire.AppendTag(req, 1, protowire.BytesType)
	req = protowire.AppendBytes(req, typedMsg)
	if shouldAppend {
		req = protowire.AppendTag(req, 2, protowire.VarintType)
		req = protowire.AppendVarint(req, 1)
	}
	_, err := c.unaryCall(ctx, apiPort, grpcAddRulePath, req)
	return err
}

// TestRoute calls RoutingService.TestRoute and returns the matched outbound tag reported by Xray.
func (c *GRPCRoutingClient) TestRoute(ctx context.Context, apiPort int, req *enginev1.TestRouteRequest) (string, error) {
	if req == nil {
		return "", ErrInvalidArgument
	}
	rcBytes := encodeRoutingContext(req)
	var msg []byte
	msg = protowire.AppendTag(msg, 1, protowire.BytesType)
	msg = protowire.AppendBytes(msg, rcBytes)
	respBytes, err := c.unaryCall(ctx, apiPort, grpcTestRoutePath, msg)
	if err != nil {
		return "", err
	}
	return decodeTestRouteResponse(respBytes)
}

func (c *GRPCRoutingClient) unaryCall(ctx context.Context, apiPort int, path string, payload []byte) ([]byte, error) {
	if apiPort <= 0 || apiPort > 65535 {
		return nil, fmt.Errorf("orchestrator/routing: invalid api port %d", apiPort)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	timeout := c.Timeout
	if timeout <= 0 {
		timeout = defaultRoutingRPCTimeout
	}
	callCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	frame := make([]byte, 5+len(payload))
	binary.BigEndian.PutUint32(frame[1:5], uint32(len(payload)))
	copy(frame[5:], payload)

	url := fmt.Sprintf("http://127.0.0.1:%d%s", apiPort, path)
	httpReq, err := http.NewRequestWithContext(callCtx, http.MethodPost, url, bytes.NewReader(frame))
	if err != nil {
		return nil, fmt.Errorf("orchestrator/routing: build request: %w", err)
	}
	httpReq.Header.Set("Content-Type", "application/grpc")
	httpReq.Header.Set("TE", "trailers")

	client := c.Client
	if client == nil {
		client = NewGRPCRoutingClient(nil).Client
	}
	resp, err := client.Do(httpReq)
	if err != nil {
		return nil, fmt.Errorf("orchestrator/routing: call %s: %w", path, err)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("orchestrator/routing: %s HTTP %d", path, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxRoutingGRPCRespBytes+1))
	if err != nil {
		return nil, fmt.Errorf("orchestrator/routing: read %s body: %w", path, err)
	}
	if len(body) > maxRoutingGRPCRespBytes {
		return nil, errors.New("orchestrator/routing: gRPC response exceeds 256 KiB")
	}

	grpcStatus := strings.TrimSpace(resp.Trailer.Get("Grpc-Status"))
	if grpcStatus == "" {
		grpcStatus = strings.TrimSpace(resp.Header.Get("Grpc-Status"))
	}
	if grpcStatus != "" && grpcStatus != "0" {
		grpcMsg := strings.TrimSpace(resp.Trailer.Get("Grpc-Message"))
		if grpcMsg == "" {
			grpcMsg = strings.TrimSpace(resp.Header.Get("Grpc-Message"))
		}
		if grpcMsg != "" {
			return nil, fmt.Errorf("orchestrator/routing: gRPC status %s: %s", grpcStatus, grpcMsg)
		}
		return nil, fmt.Errorf("orchestrator/routing: gRPC status %s", grpcStatus)
	}
	if len(body) == 0 {
		return nil, nil
	}
	if len(body) < 5 || body[0] != 0 {
		return nil, errors.New("orchestrator/routing: invalid gRPC frame header")
	}
	msgLen := binary.BigEndian.Uint32(body[1:5])
	if uint64(len(body)-5) < uint64(msgLen) {
		return nil, errors.New("orchestrator/routing: truncated gRPC frame payload")
	}
	return body[5 : 5+int(msgLen)], nil
}

func encodeStringField1(s string) []byte {
	var b []byte
	if s != "" {
		b = protowire.AppendTag(b, 1, protowire.BytesType)
		b = protowire.AppendString(b, s)
	}
	return b
}

func decodeGetBalancerInfoResponse(b []byte) (*BalancerInfo, error) {
	out := &BalancerInfo{}
	var balancerBytes []byte
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return nil, fmt.Errorf("orchestrator/routing: decode GetBalancerInfoResponse: %v", protowire.ParseError(n))
		}
		b = b[n:]
		if num == 1 && typ == protowire.BytesType {
			v, m := protowire.ConsumeBytes(b)
			if m < 0 {
				return nil, fmt.Errorf("orchestrator/routing: decode balancer field: %v", protowire.ParseError(m))
			}
			balancerBytes, b = v, b[m:]
		} else {
			m := protowire.ConsumeFieldValue(num, typ, b)
			if m < 0 {
				return nil, fmt.Errorf("orchestrator/routing: skip field: %v", protowire.ParseError(m))
			}
			b = b[m:]
		}
	}

	for len(balancerBytes) > 0 {
		num, typ, n := protowire.ConsumeTag(balancerBytes)
		if n < 0 {
			return nil, fmt.Errorf("orchestrator/routing: decode BalancerMsg: %v", protowire.ParseError(n))
		}
		balancerBytes = balancerBytes[n:]
		switch {
		case num == 1 && typ == protowire.BytesType:
			v, m := protowire.ConsumeBytes(balancerBytes)
			if m < 0 {
				return nil, fmt.Errorf("orchestrator/routing: decode OverrideInfo: %v", protowire.ParseError(m))
			}
			balancerBytes = balancerBytes[m:]
			target, err := decodeSingleStringField(v, 1)
			if err != nil {
				return nil, err
			}
			out.OverrideTarget = target
		case num == 2 && typ == protowire.BytesType:
			v, m := protowire.ConsumeBytes(balancerBytes)
			if m < 0 {
				return nil, fmt.Errorf("orchestrator/routing: decode PrincipleTargetInfo: %v", protowire.ParseError(m))
			}
			balancerBytes = balancerBytes[m:]
			tags, err := decodeRepeatedStringField(v, 1)
			if err != nil {
				return nil, err
			}
			out.PrincipleTargets = append(out.PrincipleTargets, tags...)
		default:
			m := protowire.ConsumeFieldValue(num, typ, balancerBytes)
			if m < 0 {
				return nil, fmt.Errorf("orchestrator/routing: skip BalancerMsg field: %v", protowire.ParseError(m))
			}
			balancerBytes = balancerBytes[m:]
		}
	}
	return out, nil
}

func decodeSingleStringField(b []byte, targetNum protowire.Number) (string, error) {
	var val string
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return "", fmt.Errorf("orchestrator/routing: invalid tag: %v", protowire.ParseError(n))
		}
		b = b[n:]
		if num == targetNum && typ == protowire.BytesType {
			s, m := protowire.ConsumeString(b)
			if m < 0 {
				return "", fmt.Errorf("orchestrator/routing: invalid string field: %v", protowire.ParseError(m))
			}
			val, b = s, b[m:]
		} else {
			m := protowire.ConsumeFieldValue(num, typ, b)
			if m < 0 {
				return "", fmt.Errorf("orchestrator/routing: skip string sub-field: %v", protowire.ParseError(m))
			}
			b = b[m:]
		}
	}
	return val, nil
}

func decodeRepeatedStringField(b []byte, targetNum protowire.Number) ([]string, error) {
	var vals []string
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return nil, fmt.Errorf("orchestrator/routing: invalid repeated tag: %v", protowire.ParseError(n))
		}
		b = b[n:]
		if num == targetNum && typ == protowire.BytesType {
			s, m := protowire.ConsumeString(b)
			if m < 0 {
				return nil, fmt.Errorf("orchestrator/routing: invalid repeated string: %v", protowire.ParseError(m))
			}
			vals = append(vals, s)
			b = b[m:]
		} else {
			m := protowire.ConsumeFieldValue(num, typ, b)
			if m < 0 {
				return nil, fmt.Errorf("orchestrator/routing: skip repeated field: %v", protowire.ParseError(m))
			}
			b = b[m:]
		}
	}
	return vals, nil
}

func encodeRouterConfig(rules []map[string]any) []byte {
	var out []byte
	for _, r := range rules {
		rb := encodeRoutingRule(r)
		if len(rb) == 0 {
			continue
		}
		out = protowire.AppendTag(out, 2, protowire.BytesType)
		out = protowire.AppendBytes(out, rb)
	}
	return out
}

func encodeRoutingRule(r map[string]any) []byte {
	if r == nil {
		return nil
	}
	var out []byte
	if tag, _ := r["outboundTag"].(string); tag != "" {
		out = protowire.AppendTag(out, 1, protowire.BytesType)
		out = protowire.AppendString(out, tag)
	} else if bTag, _ := r["balancerTag"].(string); bTag != "" {
		out = protowire.AppendTag(out, 12, protowire.BytesType)
		out = protowire.AppendString(out, bTag)
	}

	for _, dom := range toStringSlice(r["domain"]) {
		db := encodeDomainPattern(dom)
		out = protowire.AppendTag(out, 2, protowire.BytesType)
		out = protowire.AppendBytes(out, db)
	}
	for _, rawIP := range toStringSlice(r["ip"]) {
		if cb := encodeCIDROrGeoIP(rawIP); len(cb) > 0 {
			out = protowire.AppendTag(out, 10, protowire.BytesType)
			out = protowire.AppendBytes(out, cb)
		}
	}
	for _, inTag := range toStringSlice(r["inboundTag"]) {
		out = protowire.AppendTag(out, 9, protowire.BytesType)
		out = protowire.AppendString(out, inTag)
	}
	for _, protoName := range toStringSlice(r["protocol"]) {
		out = protowire.AppendTag(out, 15, protowire.BytesType)
		out = protowire.AppendString(out, protoName)
	}
	if portRaw, hasPort := r["port"]; hasPort {
		if pl := encodePortList(portRaw); len(pl) > 0 {
			out = protowire.AppendTag(out, 14, protowire.BytesType)
			out = protowire.AppendBytes(out, pl)
		}
	}
	for _, proc := range toStringSlice(r["process"]) {
		out = protowire.AppendTag(out, 18, protowire.BytesType)
		out = protowire.AppendString(out, proc)
	}
	return out
}

func encodeDomainPattern(raw string) []byte {
	trimmed := strings.TrimSpace(raw)
	var typ uint64 = 0 // Plain
	val := trimmed
	switch {
	case strings.HasPrefix(trimmed, "regexp:"):
		typ = 1
		val = strings.TrimPrefix(trimmed, "regexp:")
	case strings.HasPrefix(trimmed, "domain:"):
		typ = 2
		val = strings.TrimPrefix(trimmed, "domain:")
	case strings.HasPrefix(trimmed, "full:"):
		typ = 3
		val = strings.TrimPrefix(trimmed, "full:")
	case strings.HasPrefix(trimmed, "keyword:"):
		typ = 0
		val = strings.TrimPrefix(trimmed, "keyword:")
	}
	var b []byte
	if typ != 0 {
		b = protowire.AppendTag(b, 1, protowire.VarintType)
		b = protowire.AppendVarint(b, typ)
	}
	if val != "" {
		b = protowire.AppendTag(b, 2, protowire.BytesType)
		b = protowire.AppendString(b, val)
	}
	return b
}

func encodeCIDROrGeoIP(raw string) []byte {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(strings.ToLower(trimmed), "geoip:") {
		cc := strings.TrimPrefix(strings.ToLower(trimmed), "geoip:")
		var b []byte
		b = protowire.AppendTag(b, 1, protowire.BytesType)
		b = protowire.AppendString(b, cc)
		return b
	}
	var pfx netip.Prefix
	if p, err := netip.ParsePrefix(trimmed); err == nil {
		pfx = p
	} else if addr, err := netip.ParseAddr(trimmed); err == nil {
		addr = addr.Unmap()
		pfx = netip.PrefixFrom(addr, addr.BitLen())
	} else {
		return nil
	}
	var cidr []byte
	cidr = protowire.AppendTag(cidr, 1, protowire.BytesType)
	cidr = protowire.AppendBytes(cidr, pfx.Addr().AsSlice())
	cidr = protowire.AppendTag(cidr, 2, protowire.VarintType)
	cidr = protowire.AppendVarint(cidr, uint64(pfx.Bits()))

	var geoip []byte
	geoip = protowire.AppendTag(geoip, 2, protowire.BytesType)
	geoip = protowire.AppendBytes(geoip, cidr)
	return geoip
}

func encodePortList(v any) []byte {
	var ranges [][2]uint32
	switch val := v.(type) {
	case float64:
		p := uint32(val)
		ranges = append(ranges, [2]uint32{p, p})
	case int:
		p := uint32(val)
		ranges = append(ranges, [2]uint32{p, p})
	case string:
		for _, part := range strings.Split(val, ",") {
			p := strings.TrimSpace(part)
			if loStr, hiStr, ok := strings.Cut(p, "-"); ok {
				lo, err1 := strconv.ParseUint(strings.TrimSpace(loStr), 10, 16)
				hi, err2 := strconv.ParseUint(strings.TrimSpace(hiStr), 10, 16)
				if err1 == nil && err2 == nil {
					ranges = append(ranges, [2]uint32{uint32(lo), uint32(hi)})
				}
			} else if n, err := strconv.ParseUint(p, 10, 16); err == nil {
				ranges = append(ranges, [2]uint32{uint32(n), uint32(n)})
			}
		}
	}
	var out []byte
	for _, rg := range ranges {
		var pr []byte
		pr = protowire.AppendTag(pr, 1, protowire.VarintType)
		pr = protowire.AppendVarint(pr, uint64(rg[0]))
		pr = protowire.AppendTag(pr, 2, protowire.VarintType)
		pr = protowire.AppendVarint(pr, uint64(rg[1]))
		out = protowire.AppendTag(out, 1, protowire.BytesType)
		out = protowire.AppendBytes(out, pr)
	}
	return out
}

func encodeRoutingContext(req *enginev1.TestRouteRequest) []byte {
	var b []byte
	if req.GetIp() != "" {
		if addr, err := netip.ParseAddr(strings.TrimSpace(req.GetIp())); err == nil {
			b = protowire.AppendTag(b, 4, protowire.BytesType)
			b = protowire.AppendBytes(b, addr.Unmap().AsSlice())
		}
	}
	if req.GetPort() > 0 {
		b = protowire.AppendTag(b, 5, protowire.VarintType)
		b = protowire.AppendVarint(b, uint64(req.GetPort()))
	}
	if req.GetDomain() != "" {
		b = protowire.AppendTag(b, 6, protowire.BytesType)
		b = protowire.AppendString(b, strings.TrimSpace(req.GetDomain()))
	}
	if req.GetProtocol() != "" {
		b = protowire.AppendTag(b, 7, protowire.BytesType)
		b = protowire.AppendString(b, strings.TrimSpace(req.GetProtocol()))
	}
	return b
}

func decodeTestRouteResponse(b []byte) (string, error) {
	return decodeSingleStringField(b, 11)
}

const (
	balancerPreferredCost = 0.25
	balancerPenaltyCost   = 1e18
)

// ApplyNetworkBalancerCosts updates lte-* and wifi-* balancer cost weights in cfg
// per TDD v3.5 ADR-004 and TR-18 without dropping any nodes from the balancer.
// Returns true if cfg was modified.
func ApplyNetworkBalancerCosts(cfg map[string]any, transport enginev1.NetworkTransportType) bool {
	if cfg == nil {
		return false
	}
	if transport != enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR &&
		transport != enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_WIFI &&
		transport != enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_ETHERNET {
		return false
	}
	routing, ok := cfg["routing"].(map[string]any)
	if !ok {
		return false
	}
	balancers, ok := routing["balancers"].([]any)
	if !ok || len(balancers) == 0 {
		return false
	}

	wifiCost := balancerPreferredCost
	lteCost := balancerPenaltyCost
	if transport == enginev1.NetworkTransportType_NETWORK_TRANSPORT_TYPE_CELLULAR {
		lteCost = balancerPreferredCost
		wifiCost = balancerPenaltyCost
	}

	hasLte, hasWifi := detectTransportPrefixTags(cfg)
	var changed bool
	for _, item := range balancers {
		bm, ok := item.(map[string]any)
		if !ok {
			continue
		}
		bHasLte, bHasWifi := hasLte, hasWifi
		for _, sel := range toStringSlice(bm["selector"]) {
			ls := strings.ToLower(strings.TrimSpace(sel))
			if strings.HasPrefix(ls, "lte-") {
				bHasLte = true
			}
			if strings.HasPrefix(ls, "wifi-") {
				bHasWifi = true
			}
		}
		if !bHasLte && !bHasWifi {
			continue
		}

		strategy, _ := bm["strategy"].(map[string]any)
		if strategy == nil {
			strategy = map[string]any{"type": "leastPing"}
			bm["strategy"] = strategy
			changed = true
		} else if strings.TrimSpace(strMapVal(strategy, "type")) == "" {
			strategy["type"] = "leastPing"
			changed = true
		}
		settings, _ := strategy["settings"].(map[string]any)
		if settings == nil {
			settings = make(map[string]any)
			strategy["settings"] = settings
			changed = true
		}

		var newCosts []any
		var preserved []any
		if existingCosts, ok := settings["costs"].([]any); ok {
			for _, c := range existingCosts {
				cm, ok := c.(map[string]any)
				if !ok {
					continue
				}
				m := strings.ToLower(strings.TrimSpace(strMapVal(cm, "match")))
				if m == "wifi-" || m == "lte-" {
					continue
				}
				preserved = append(preserved, cm)
			}
		}
		newCosts = append(newCosts, preserved...)
		if bHasWifi {
			newCosts = append(newCosts, map[string]any{
				"regexp": false,
				"match":  "wifi-",
				"value":  wifiCost,
			})
		}
		if bHasLte {
			newCosts = append(newCosts, map[string]any{
				"regexp": false,
				"match":  "lte-",
				"value":  lteCost,
			})
		}

		if !costsEqual(settings["costs"], newCosts) {
			settings["costs"] = newCosts
			changed = true
		}
	}
	return changed
}

func detectTransportPrefixTags(cfg map[string]any) (hasLte, hasWifi bool) {
	obs, _ := cfg["outbounds"].([]any)
	for _, item := range obs {
		ob, ok := item.(map[string]any)
		if !ok {
			continue
		}
		tag := strings.ToLower(strings.TrimSpace(strMapVal(ob, "tag")))
		if strings.HasPrefix(tag, "lte-") {
			hasLte = true
		}
		if strings.HasPrefix(tag, "wifi-") {
			hasWifi = true
		}
	}
	return hasLte, hasWifi
}

func costsEqual(existing any, desired []any) bool {
	curSlice, ok := existing.([]any)
	if !ok || len(curSlice) != len(desired) {
		return false
	}
	for i := range curSlice {
		cm, ok1 := curSlice[i].(map[string]any)
		dm, ok2 := desired[i].(map[string]any)
		if !ok1 || !ok2 {
			return false
		}
		if strMapVal(cm, "match") != strMapVal(dm, "match") {
			return false
		}
		cv, okC := cm["value"].(float64)
		dv, okD := dm["value"].(float64)
		if !okC || !okD || cv != dv {
			return false
		}
		cr, _ := cm["regexp"].(bool)
		dr, _ := dm["regexp"].(bool)
		if cr != dr {
			return false
		}
	}
	return true
}

func strMapVal(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, _ := m[key].(string)
	return v
}
