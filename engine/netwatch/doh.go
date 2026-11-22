package netwatch

import (
	"bytes"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"strings"
	"time"
)

const (
	defaultDoHTimeout   = 4 * time.Second
	dnsHeaderLen        = 12
	dnsTypeA            = uint16(1)
	dnsTypeAAAA         = uint16(28)
	dnsClassIN          = uint16(1)
	dnsFlagRD           = uint16(0x0100) // RD=1, ID=0 per RFC 8484 §4.1
	dnsCompressionMask  = byte(0xC0)
	dnsMaxLabelLen      = 63
	dnsMaxNameLen       = 255
	dnsMaxResponseBytes = 64 * 1024
)

// DefaultDoHEndpoints lists IP-addressed RFC 8484 DoH resolvers independent of system DNS.
var DefaultDoHEndpoints = []string{"https://1.1.1.1/dns-query", "https://8.8.8.8/dns-query", "https://9.9.9.9/dns-query"}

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
		client = &http.Client{Timeout: defaultDoHTimeout}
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
	go func() { a, e := r.queryType(ctx, endpoint, host, dnsTypeA); chA <- qres{a, e} }()
	go func() { a, e := r.queryType(ctx, endpoint, host, dnsTypeAAAA); chAAAA <- qres{a, e} }()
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
		client = &http.Client{Timeout: defaultDoHTimeout}
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("doh %s status %d", endpoint, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, dnsMaxResponseBytes))
	if err != nil {
		return nil, err
	}
	return parseDNSResponse(body)
}

func buildDNSQuery(host string, qtype uint16) ([]byte, error) {
	var qname bytes.Buffer
	for _, label := range strings.Split(host, ".") {
		if len(label) == 0 || len(label) > dnsMaxLabelLen {
			return nil, fmt.Errorf("invalid dns label %q", label)
		}
		qname.WriteByte(byte(len(label)))
		qname.WriteString(label)
	}
	qname.WriteByte(0)
	if qname.Len() > dnsMaxNameLen {
		return nil, fmt.Errorf("dns name too long: %d", qname.Len())
	}
	pkt := make([]byte, dnsHeaderLen+qname.Len()+4)
	binary.BigEndian.PutUint16(pkt[2:4], dnsFlagRD)
	binary.BigEndian.PutUint16(pkt[4:6], 1)
	copy(pkt[dnsHeaderLen:], qname.Bytes())
	off := dnsHeaderLen + qname.Len()
	binary.BigEndian.PutUint16(pkt[off:off+2], qtype)
	binary.BigEndian.PutUint16(pkt[off+2:off+4], dnsClassIN)
	return pkt, nil
}

func parseDNSResponse(pkt []byte) ([]netip.Addr, error) {
	if len(pkt) < dnsHeaderLen {
		return nil, errors.New("dns response truncated header")
	}
	if rcode := pkt[3] & 0x0F; rcode != 0 {
		return nil, fmt.Errorf("dns rcode %d", rcode)
	}
	qdCount, anCount := int(binary.BigEndian.Uint16(pkt[4:6])), int(binary.BigEndian.Uint16(pkt[6:8]))
	off := dnsHeaderLen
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
		if rclass == dnsClassIN && rtype == dnsTypeA && rdlen == 4 {
			addrs = append(addrs, netip.AddrFrom4([4]byte(pkt[off:off+4])))
		} else if rclass == dnsClassIN && rtype == dnsTypeAAAA && rdlen == 16 {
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
		if b&dnsCompressionMask == dnsCompressionMask && off+1 < len(pkt) {
			return off + 2, nil
		}
		if b&dnsCompressionMask != 0 {
			return 0, errors.New("dns invalid label")
		}
		off += 1 + int(b)
	}
	return 0, errors.New("dns name too long")
}
