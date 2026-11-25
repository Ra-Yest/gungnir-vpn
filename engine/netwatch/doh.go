package netwatch

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

// DefaultDoHEndpoints use direct IP URLs so DoH resolution works without relying
// on potentially poisoned or stalled system DNS (TDD v3.5 ADR-008).
var DefaultDoHEndpoints = []string{
	"https://1.1.1.1/dns-query",
	"https://8.8.8.8/dns-query",
	"https://9.9.9.9/dns-query",
}

const (
	dnsTypeA     uint16 = 1
	dnsTypeAAAA  uint16 = 28
	dnsClassIN   uint16 = 1
	maxDoHResp          = 64 * 1024
	dohMimeType         = "application/dns-message"
	dohQueryWait        = 4 * time.Second
)

// DoHResolver resolves a hostname to IP addresses using DNS-over-HTTPS.
type DoHResolver interface {
	Resolve(ctx context.Context, host string) ([]netip.Addr, error)
}

// BuiltinDoHResolver is a pure-Go RFC 8484 wire-format DNS-over-HTTPS resolver
// querying direct-IP DoH endpoints.
type BuiltinDoHResolver struct {
	Endpoints []string
	Client    *http.Client
}

// NewBuiltinDoHResolver builds a BuiltinDoHResolver using DefaultDoHEndpoints if empty.
func NewBuiltinDoHResolver(endpoints []string, client *http.Client) *BuiltinDoHResolver {
	eps := append([]string(nil), endpoints...)
	if len(eps) == 0 {
		eps = append([]string(nil), DefaultDoHEndpoints...)
	}
	if client == nil {
		client = &http.Client{Timeout: dohQueryWait}
	}
	return &BuiltinDoHResolver{Endpoints: eps, Client: client}
}

// Resolve resolves host to A and/or AAAA IP addresses via DoH.
func (r *BuiltinDoHResolver) Resolve(ctx context.Context, host string) ([]netip.Addr, error) {
	trimmed := strings.TrimSuffix(strings.TrimSpace(host), ".")
	if trimmed == "" {
		return nil, errors.New("netwatch/doh: empty host")
	}
	if addr, err := netip.ParseAddr(trimmed); err == nil {
		return []netip.Addr{addr.Unmap()}, nil
	}

	var errs []string
	for _, endpoint := range r.Endpoints {
		addrs, err := r.resolveAgainstEndpoint(ctx, endpoint, trimmed)
		if err == nil && len(addrs) > 0 {
			return addrs, nil
		}
		if err != nil {
			errs = append(errs, fmt.Sprintf("%s: %v", endpoint, err))
		}
	}
	if len(errs) == 0 {
		return nil, fmt.Errorf("netwatch/doh: no addresses for %q", trimmed)
	}
	return nil, fmt.Errorf("netwatch/doh: resolve %q failed (%s)", trimmed, strings.Join(errs, "; "))
}

func (r *BuiltinDoHResolver) resolveAgainstEndpoint(ctx context.Context, endpoint, host string) ([]netip.Addr, error) {
	var collected []netip.Addr
	var lastErr error
	for _, qtype := range []uint16{dnsTypeA, dnsTypeAAAA} {
		addrs, err := r.queryOne(ctx, endpoint, host, qtype)
		if err != nil {
			lastErr = err
			continue
		}
		collected = append(collected, addrs...)
	}
	if len(collected) == 0 {
		if lastErr != nil {
			return nil, lastErr
		}
		return nil, errors.New("empty answer")
	}
	return dedupAddrs(collected), nil
}

func (r *BuiltinDoHResolver) queryOne(ctx context.Context, endpoint, host string, qtype uint16) ([]netip.Addr, error) {
	wire, err := encodeDNSQuery(host, qtype)
	if err != nil {
		return nil, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(wire))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", dohMimeType)
	req.Header.Set("Accept", dohMimeType)

	resp, err := r.Client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDoHResp))
	if err != nil {
		return nil, err
	}
	return decodeDNSResponse(body)
}

func dedupAddrs(in []netip.Addr) []netip.Addr {
	seen := make(map[netip.Addr]struct{}, len(in))
	out := make([]netip.Addr, 0, len(in))
	for _, a := range in {
		u := a.Unmap()
		if _, exists := seen[u]; exists {
			continue
		}
		seen[u] = struct{}{}
		out = append(out, u)
	}
	return out
}

// encodeDNSQuery serializes a minimal RFC 1035 DNS query packet (QR=0, RD=1, 1 question).
func encodeDNSQuery(host string, qtype uint16) ([]byte, error) {
	var txID [2]byte
	if _, err := rand.Read(txID[:]); err != nil {
		txID = [2]byte{0x13, 0x37}
	}

	var buf bytes.Buffer
	buf.Grow(64)
	// Header: ID, Flags (RD=0x0100), QDCOUNT=1, ANCOUNT=0, NSCOUNT=0, ARCOUNT=0
	buf.Write(txID[:])
	_ = binary.Write(&buf, binary.BigEndian, uint16(0x0100))
	_ = binary.Write(&buf, binary.BigEndian, uint16(1))
	_ = binary.Write(&buf, binary.BigEndian, uint16(0))
	_ = binary.Write(&buf, binary.BigEndian, uint16(0))
	_ = binary.Write(&buf, binary.BigEndian, uint16(0))

	labels := strings.Split(strings.TrimSuffix(host, "."), ".")
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 {
			return nil, fmt.Errorf("netwatch/doh: invalid DNS label %q", label)
		}
		buf.WriteByte(byte(len(label)))
		buf.WriteString(label)
	}
	buf.WriteByte(0)
	_ = binary.Write(&buf, binary.BigEndian, qtype)
	_ = binary.Write(&buf, binary.BigEndian, dnsClassIN)
	return buf.Bytes(), nil
}

// decodeDNSResponse extracts A and AAAA answer records from an RFC 1035 DNS wire response.
func decodeDNSResponse(msg []byte) ([]netip.Addr, error) {
	if len(msg) < 12 {
		return nil, errors.New("netwatch/doh: truncated DNS header")
	}
	flags := binary.BigEndian.Uint16(msg[2:4])
	rcode := flags & 0x000F
	if rcode != 0 {
		return nil, fmt.Errorf("netwatch/doh: DNS RCODE %d", rcode)
	}
	qdCount := int(binary.BigEndian.Uint16(msg[4:6]))
	anCount := int(binary.BigEndian.Uint16(msg[6:8]))

	offset := 12
	for i := 0; i < qdCount; i++ {
		next, err := skipDNSName(msg, offset)
		if err != nil {
			return nil, err
		}
		if next+4 > len(msg) {
			return nil, errors.New("netwatch/doh: truncated question")
		}
		offset = next + 4
	}

	var addrs []netip.Addr
	for i := 0; i < anCount; i++ {
		next, err := skipDNSName(msg, offset)
		if err != nil {
			return nil, err
		}
		if next+10 > len(msg) {
			return nil, errors.New("netwatch/doh: truncated answer header")
		}
		rrType := binary.BigEndian.Uint16(msg[next : next+2])
		rdLen := int(binary.BigEndian.Uint16(msg[next+8 : next+10]))
		rdataStart := next + 10
		rdataEnd := rdataStart + rdLen
		if rdataEnd > len(msg) {
			return nil, errors.New("netwatch/doh: truncated answer rdata")
		}
		switch rrType {
		case dnsTypeA:
			if rdLen == 4 {
				addrs = append(addrs, netip.AddrFrom4([4]byte(msg[rdataStart:rdataEnd])))
			}
		case dnsTypeAAAA:
			if rdLen == 16 {
				addrs = append(addrs, netip.AddrFrom16([16]byte(msg[rdataStart:rdataEnd])).Unmap())
			}
		}
		offset = rdataEnd
	}
	return addrs, nil
}

func skipDNSName(msg []byte, offset int) (int, error) {
	for jumps := 0; jumps < 64; jumps++ {
		if offset >= len(msg) {
			return 0, errors.New("netwatch/doh: DNS name out of bounds")
		}
		l := msg[offset]
		if l == 0 {
			return offset + 1, nil
		}
		if l&0xC0 == 0xC0 {
			if offset+2 > len(msg) {
				return 0, errors.New("netwatch/doh: truncated DNS pointer")
			}
			return offset + 2, nil
		}
		if l&0xC0 != 0 {
			return 0, errors.New("netwatch/doh: invalid DNS label length")
		}
		offset += 1 + int(l)
	}
	return 0, errors.New("netwatch/doh: DNS name too long")
}
