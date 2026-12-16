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
//
// Contract for GetBalancerInfo: implementations must verify that any non-empty
// BalancerInfo.Tag in the response matches the requested balancerTag (returning an
// error on mismatch) and may normalize an empty Tag to balancerTag.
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
	if info.Tag != "" && info.Tag != balancerTag {
		return nil, fmt.Errorf("orchestrator/routing: GetBalancerInfo tag mismatch %q != %q", info.Tag, balancerTag)
	}
	if info.Tag == "" {
		info.Tag = balancerTag
	}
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
	respBytes, err := c.unaryCall(ctx, apiPort, grpcOverrideBalancerTargetPath, payload)
	if err != nil {
		return err
	}
	return decodeEmptyResponse(respBytes)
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
	respBytes, err := c.unaryCall(ctx, apiPort, grpcAddRulePath, req)
	if err != nil {
		return err
	}
	return decodeEmptyResponse(respBytes)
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
	if grpcStatus == "" {
		return nil, fmt.Errorf("orchestrator/routing: missing gRPC status for %s", path)
	}
	if grpcStatus != "0" {
		grpcMsg := strings.TrimSpace(resp.Trailer.Get("Grpc-Message"))
		if grpcMsg == "" {
			grpcMsg = strings.TrimSpace(resp.Header.Get("Grpc-Message"))
		}
		if grpcMsg != "" {
			return nil, fmt.Errorf("orchestrator/routing: gRPC status %s: %s", grpcStatus, grpcMsg)
		}
		return nil, fmt.Errorf("orchestrator/routing: gRPC status %s", grpcStatus)
	}
	if len(body) < 5 || body[0] != 0 {
		return nil, errors.New("orchestrator/routing: invalid gRPC frame header")
	}
	msgLen := binary.BigEndian.Uint32(body[1:5])
	if uint64(len(body)-5) < uint64(msgLen) {
		return nil, errors.New("orchestrator/routing: truncated gRPC frame payload")
	}
	if uint64(len(body)-5) != uint64(msgLen) {
		return nil, errors.New("orchestrator/routing: trailing bytes in unary gRPC response")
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

func decodeEmptyResponse(b []byte) error {
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			return fmt.Errorf("orchestrator/routing: decode empty response: %v", protowire.ParseError(n))
		}
		b = b[n:]
		m := protowire.ConsumeFieldValue(num, typ, b)
		if m < 0 {
			return fmt.Errorf("orchestrator/routing: skip empty response field: %v", protowire.ParseError(m))
		}
		b = b[m:]
	}
	return nil
}

func decodeGetBalancerInfoResponse(b []byte) (*BalancerInfo, error) {
	out := &BalancerInfo{}
	var balancerBytes []byte
	hasBalancer := false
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
			hasBalancer = true
		} else {
			m := protowire.ConsumeFieldValue(num, typ, b)
			if m < 0 {
				return nil, fmt.Errorf("orchestrator/routing: skip field: %v", protowire.ParseError(m))
			}
			b = b[m:]
		}
	}
	if !hasBalancer {
		return nil, errors.New("orchestrator/routing: GetBalancerInfoResponse missing balancer")
	}

	for len(balancerBytes) > 0 {
		num, typ, n := protowire.ConsumeTag(balancerBytes)
		if n < 0 {
			return nil, fmt.Errorf("orchestrator/routing: decode BalancerMsg: %v", protowire.ParseError(n))
		}
		balancerBytes = balancerBytes[n:]
		switch {
		case num == 1 && typ == protowire.BytesType:
			s, m := protowire.ConsumeString(balancerBytes)
			if m < 0 {
				return nil, fmt.Errorf("orchestrator/routing: decode BalancerMsg.tag: %v", protowire.ParseError(m))
			}
			balancerBytes = balancerBytes[m:]
			out.Tag = s
		case num == 5 && typ == protowire.BytesType:
			v, m := protowire.ConsumeBytes(balancerBytes)
			if m < 0 {
				return nil, fmt.Errorf("orchestrator/routing: decode OverrideInfo: %v", protowire.ParseError(m))
			}
			balancerBytes = balancerBytes[m:]
			target, err := decodeSingleStringField(v, 2)
			if err != nil {
				return nil, err
			}
			out.OverrideTarget = target
		case num == 6 && typ == protowire.BytesType:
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
		if db := encodeDomainRule(dom); len(db) > 0 {
			out = protowire.AppendTag(out, 2, protowire.BytesType)
			out = protowire.AppendBytes(out, db)
		}
	}
	for _, inTag := range toStringSlice(r["inboundTag"]) {
		out = protowire.AppendTag(out, 8, protowire.BytesType)
		out = protowire.AppendString(out, inTag)
	}
	for _, protoName := range toStringSlice(r["protocol"]) {
		out = protowire.AppendTag(out, 9, protowire.BytesType)
		out = protowire.AppendString(out, protoName)
	}
	for _, rawIP := range toStringSlice(r["ip"]) {
		if cb := encodeIPRule(rawIP); len(cb) > 0 {
			out = protowire.AppendTag(out, 10, protowire.BytesType)
			out = protowire.AppendBytes(out, cb)
		}
	}
	for _, netVal := range parseNetworks(r["network"]) {
		out = protowire.AppendTag(out, 13, protowire.VarintType)
		out = protowire.AppendVarint(out, netVal)
	}
	if portRaw, hasPort := r["port"]; hasPort {
		if pl := encodePortList(portRaw); len(pl) > 0 {
			out = protowire.AppendTag(out, 14, protowire.BytesType)
			out = protowire.AppendBytes(out, pl)
		}
	}
	for _, proc := range toStringSlice(r["process"]) {
		out = protowire.AppendTag(out, 21, protowire.BytesType)
		out = protowire.AppendString(out, proc)
	}
	return out
}

func parseNetworks(v any) []uint64 {
	var out []uint64
	for _, item := range toStringSlice(v) {
		for _, part := range strings.Split(item, ",") {
			switch strings.ToLower(strings.TrimSpace(part)) {
			case "tcp":
				out = append(out, 2)
			case "udp":
				out = append(out, 3)
			case "unix":
				out = append(out, 4)
			}
		}
	}
	return out
}

// encodeDomainRule encodes a domain pattern into xray.common.geodata.DomainRule
// (field 1 = GeoSiteRule for geosite:, field 2 = custom Domain otherwise).
func encodeDomainRule(raw string) []byte {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return nil
	}
	if strings.HasPrefix(strings.ToLower(trimmed), "geosite:") {
		spec := trimmed[len("geosite:"):]
		code, attrs, _ := strings.Cut(spec, "@")
		var gs []byte
		gs = protowire.AppendTag(gs, 1, protowire.BytesType)
		gs = protowire.AppendString(gs, "geosite.dat")
		gs = protowire.AppendTag(gs, 2, protowire.BytesType)
		gs = protowire.AppendString(gs, code)
		if attrs != "" {
			gs = protowire.AppendTag(gs, 3, protowire.BytesType)
			gs = protowire.AppendString(gs, attrs)
		}
		var rule []byte
		rule = protowire.AppendTag(rule, 1, protowire.BytesType)
		rule = protowire.AppendBytes(rule, gs)
		return rule
	}
	dom := encodeDomainPattern(trimmed)
	if len(dom) == 0 {
		return nil
	}
	var rule []byte
	rule = protowire.AppendTag(rule, 2, protowire.BytesType)
	rule = protowire.AppendBytes(rule, dom)
	return rule
}

func encodeDomainPattern(raw string) []byte {
	trimmed := strings.TrimSpace(raw)
	var typ uint64 = 0 // Substr/Plain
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

// encodeIPRule encodes an IP/CIDR or geoip: entry into xray.common.geodata.IPRule
// (field 1 = GeoIPRule, field 2 = custom CIDRRule).
func encodeIPRule(raw string) []byte {
	trimmed := strings.TrimSpace(raw)
	if strings.HasPrefix(strings.ToLower(trimmed), "geoip:") {
		cc := strings.TrimSpace(trimmed[len("geoip:"):])
		reverseMatch := false
		if strings.HasPrefix(cc, "!") {
			reverseMatch = true
			cc = strings.TrimPrefix(cc, "!")
		}
		var geoip []byte
		geoip = protowire.AppendTag(geoip, 1, protowire.BytesType)
		geoip = protowire.AppendString(geoip, "geoip.dat")
		geoip = protowire.AppendTag(geoip, 2, protowire.BytesType)
		geoip = protowire.AppendString(geoip, cc)
		if reverseMatch {
			geoip = protowire.AppendTag(geoip, 3, protowire.VarintType)
			geoip = protowire.AppendVarint(geoip, 1)
		}
		var rule []byte
		rule = protowire.AppendTag(rule, 1, protowire.BytesType)
		rule = protowire.AppendBytes(rule, geoip)
		return rule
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
	cidr = protowire.AppendBytes(cidr, pfx.Addr().Unmap().AsSlice())
	cidr = protowire.AppendTag(cidr, 2, protowire.VarintType)
	cidr = protowire.AppendVarint(cidr, uint64(pfx.Bits()))

	var cidrRule []byte
	cidrRule = protowire.AppendTag(cidrRule, 1, protowire.BytesType)
	cidrRule = protowire.AppendBytes(cidrRule, cidr)

	var ipRule []byte
	ipRule = protowire.AppendTag(ipRule, 2, protowire.BytesType)
	ipRule = protowire.AppendBytes(ipRule, cidrRule)
	return ipRule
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

func strMapVal(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, _ := m[key].(string)
	return v
}
