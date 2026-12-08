package orchestrator

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/encoding/protowire"
)

type decodedRoutingRule struct {
	OutboundTag string
	BalancerTag string
	InboundTags []string
	Protocols   []string
	Networks    []uint64
	Processes   []string
	DomainRules []decodedDomainRule
	IPRules     []decodedIPRule
	PortRanges  [][2]uint64
}

type decodedDomainRule struct {
	GeositeFile  string
	GeositeCode  string
	GeositeAttrs string
	CustomType   uint64
	CustomValue  string
}

type decodedIPRule struct {
	GeoIPFile    string
	GeoIPCode    string
	GeoIPReverse bool
	CIDRIP       netip.Addr
	CIDRBits     uint64
}

func decodeRoutingRuleWire(t *testing.T, b []byte) decodedRoutingRule {
	t.Helper()
	var out decodedRoutingRule
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			t.Fatalf("ConsumeTag(RoutingRule): %v", protowire.ParseError(n))
		}
		b = b[n:]
		switch num {
		case 1: // tag
			if typ != protowire.BytesType {
				t.Fatalf("field 1 wire type = %v, want BytesType", typ)
			}
			s, m := protowire.ConsumeString(b)
			if m < 0 {
				t.Fatalf("ConsumeString(tag): %v", protowire.ParseError(m))
			}
			out.OutboundTag = s
			b = b[m:]
		case 2: // domain (repeated DomainRule)
			if typ != protowire.BytesType {
				t.Fatalf("field 2 wire type = %v, want BytesType", typ)
			}
			raw, m := protowire.ConsumeBytes(b)
			if m < 0 {
				t.Fatalf("ConsumeBytes(domain): %v", protowire.ParseError(m))
			}
			out.DomainRules = append(out.DomainRules, decodeDomainRuleWire(t, raw))
			b = b[m:]
		case 8: // inbound_tag
			if typ != protowire.BytesType {
				t.Fatalf("field 8 wire type = %v, want BytesType", typ)
			}
			s, m := protowire.ConsumeString(b)
			if m < 0 {
				t.Fatalf("ConsumeString(inbound_tag): %v", protowire.ParseError(m))
			}
			out.InboundTags = append(out.InboundTags, s)
			b = b[m:]
		case 9: // protocol
			if typ != protowire.BytesType {
				t.Fatalf("field 9 wire type = %v, want BytesType", typ)
			}
			s, m := protowire.ConsumeString(b)
			if m < 0 {
				t.Fatalf("ConsumeString(protocol): %v", protowire.ParseError(m))
			}
			out.Protocols = append(out.Protocols, s)
			b = b[m:]
		case 10: // ip (repeated IPRule)
			if typ != protowire.BytesType {
				t.Fatalf("field 10 wire type = %v, want BytesType", typ)
			}
			raw, m := protowire.ConsumeBytes(b)
			if m < 0 {
				t.Fatalf("ConsumeBytes(ip): %v", protowire.ParseError(m))
			}
			out.IPRules = append(out.IPRules, decodeIPRuleWire(t, raw))
			b = b[m:]
		case 12: // balancing_tag
			if typ != protowire.BytesType {
				t.Fatalf("field 12 wire type = %v, want BytesType", typ)
			}
			s, m := protowire.ConsumeString(b)
			if m < 0 {
				t.Fatalf("ConsumeString(balancing_tag): %v", protowire.ParseError(m))
			}
			out.BalancerTag = s
			b = b[m:]
		case 13: // networks
			if typ != protowire.VarintType {
				t.Fatalf("field 13 wire type = %v, want VarintType", typ)
			}
			v, m := protowire.ConsumeVarint(b)
			if m < 0 {
				t.Fatalf("ConsumeVarint(networks): %v", protowire.ParseError(m))
			}
			out.Networks = append(out.Networks, v)
			b = b[m:]
		case 14: // port_list
			if typ != protowire.BytesType {
				t.Fatalf("field 14 wire type = %v, want BytesType", typ)
			}
			raw, m := protowire.ConsumeBytes(b)
			if m < 0 {
				t.Fatalf("ConsumeBytes(port_list): %v", protowire.ParseError(m))
			}
			out.PortRanges = decodePortListWire(t, raw)
			b = b[m:]
		case 21: // process
			if typ != protowire.BytesType {
				t.Fatalf("field 21 wire type = %v, want BytesType", typ)
			}
			s, m := protowire.ConsumeString(b)
			if m < 0 {
				t.Fatalf("ConsumeString(process): %v", protowire.ParseError(m))
			}
			out.Processes = append(out.Processes, s)
			b = b[m:]
		default:
			t.Fatalf("unexpected RoutingRule wire field %d (type %v)", num, typ)
		}
	}
	return out
}

func decodeDomainRuleWire(t *testing.T, b []byte) decodedDomainRule {
	t.Helper()
	var dr decodedDomainRule
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 {
			t.Fatalf("ConsumeTag(DomainRule): %v", protowire.ParseError(n))
		}
		b = b[n:]
		raw, m := protowire.ConsumeBytes(b)
		if m < 0 || typ != protowire.BytesType {
			t.Fatalf("DomainRule field %d invalid", num)
		}
		b = b[m:]
		switch num {
		case 1: // GeoSiteRule
			for len(raw) > 0 {
				fn, ft, k := protowire.ConsumeTag(raw)
				if k < 0 || ft != protowire.BytesType {
					t.Fatalf("GeoSiteRule tag invalid")
				}
				raw = raw[k:]
				s, sm := protowire.ConsumeString(raw)
				if sm < 0 {
					t.Fatalf("GeoSiteRule string invalid")
				}
				raw = raw[sm:]
				switch fn {
				case 1:
					dr.GeositeFile = s
				case 2:
					dr.GeositeCode = s
				case 3:
					dr.GeositeAttrs = s
				}
			}
		case 2: // custom Domain
			for len(raw) > 0 {
				fn, ft, k := protowire.ConsumeTag(raw)
				if k < 0 {
					t.Fatalf("Domain tag invalid")
				}
				raw = raw[k:]
				switch fn {
				case 1:
					v, vm := protowire.ConsumeVarint(raw)
					if vm < 0 || ft != protowire.VarintType {
						t.Fatalf("Domain.type invalid")
					}
					dr.CustomType = v
					raw = raw[vm:]
				case 2:
					s, sm := protowire.ConsumeString(raw)
					if sm < 0 || ft != protowire.BytesType {
						t.Fatalf("Domain.value invalid")
					}
					dr.CustomValue = s
					raw = raw[sm:]
				default:
					t.Fatalf("unexpected Domain field %d", fn)
				}
			}
		default:
			t.Fatalf("unexpected DomainRule field %d", num)
		}
	}
	return dr
}

func decodeIPRuleWire(t *testing.T, b []byte) decodedIPRule {
	t.Helper()
	var ir decodedIPRule
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 || typ != protowire.BytesType {
			t.Fatalf("IPRule tag invalid")
		}
		b = b[n:]
		raw, m := protowire.ConsumeBytes(b)
		if m < 0 {
			t.Fatalf("IPRule bytes invalid")
		}
		b = b[m:]
		switch num {
		case 1: // GeoIPRule
			for len(raw) > 0 {
				fn, ft, k := protowire.ConsumeTag(raw)
				if k < 0 {
					t.Fatalf("GeoIPRule tag invalid")
				}
				raw = raw[k:]
				switch fn {
				case 1, 2:
					s, sm := protowire.ConsumeString(raw)
					if sm < 0 || ft != protowire.BytesType {
						t.Fatalf("GeoIPRule string invalid")
					}
					raw = raw[sm:]
					if fn == 1 {
						ir.GeoIPFile = s
					} else {
						ir.GeoIPCode = s
					}
				case 3:
					v, vm := protowire.ConsumeVarint(raw)
					if vm < 0 || ft != protowire.VarintType {
						t.Fatalf("GeoIPRule reverse_match invalid")
					}
					ir.GeoIPReverse = v != 0
					raw = raw[vm:]
				}
			}
		case 2: // CIDRRule
			for len(raw) > 0 {
				fn, ft, k := protowire.ConsumeTag(raw)
				if k < 0 {
					t.Fatalf("CIDRRule tag invalid")
				}
				raw = raw[k:]
				if fn == 1 && ft == protowire.BytesType {
					cidrBytes, cm := protowire.ConsumeBytes(raw)
					if cm < 0 {
						t.Fatalf("CIDR bytes invalid")
					}
					raw = raw[cm:]
					for len(cidrBytes) > 0 {
						cn, ct, ck := protowire.ConsumeTag(cidrBytes)
						if ck < 0 {
							t.Fatalf("CIDR tag invalid")
						}
						cidrBytes = cidrBytes[ck:]
						switch cn {
						case 1:
							ipSlice, im := protowire.ConsumeBytes(cidrBytes)
							if im < 0 || ct != protowire.BytesType {
								t.Fatalf("CIDR.ip invalid")
							}
							addr, ok := netip.AddrFromSlice(ipSlice)
							if !ok {
								t.Fatalf("invalid CIDR ip slice %x", ipSlice)
							}
							ir.CIDRIP = addr
							cidrBytes = cidrBytes[im:]
						case 2:
							bits, bm := protowire.ConsumeVarint(cidrBytes)
							if bm < 0 || ct != protowire.VarintType {
								t.Fatalf("CIDR.prefix invalid")
							}
							ir.CIDRBits = bits
							cidrBytes = cidrBytes[bm:]
						}
					}
				} else {
					t.Fatalf("unexpected CIDRRule field %d", fn)
				}
			}
		default:
			t.Fatalf("unexpected IPRule field %d", num)
		}
	}
	return ir
}

func decodePortListWire(t *testing.T, b []byte) [][2]uint64 {
	t.Helper()
	var ranges [][2]uint64
	for len(b) > 0 {
		num, typ, n := protowire.ConsumeTag(b)
		if n < 0 || num != 1 || typ != protowire.BytesType {
			t.Fatalf("PortList tag invalid: num=%d typ=%v", num, typ)
		}
		b = b[n:]
		prBytes, m := protowire.ConsumeBytes(b)
		if m < 0 {
			t.Fatalf("PortRange bytes invalid")
		}
		b = b[m:]
		var lo, hi uint64
		for len(prBytes) > 0 {
			fn, ft, k := protowire.ConsumeTag(prBytes)
			if k < 0 || ft != protowire.VarintType {
				t.Fatalf("PortRange field invalid")
			}
			prBytes = prBytes[k:]
			v, vm := protowire.ConsumeVarint(prBytes)
			if vm < 0 {
				t.Fatalf("PortRange varint invalid")
			}
			prBytes = prBytes[vm:]
			if fn == 1 {
				lo = v
			} else if fn == 2 {
				hi = v
			}
		}
		ranges = append(ranges, [2]uint64{lo, hi})
	}
	return ranges
}

func decodeAddRuleRequestRulesWire(t *testing.T, grpcPayload []byte) []decodedRoutingRule {
	t.Helper()
	var typedMsgBytes []byte
	for len(grpcPayload) > 0 {
		num, typ, n := protowire.ConsumeTag(grpcPayload)
		if n < 0 {
			t.Fatalf("AddRuleRequest tag invalid")
		}
		grpcPayload = grpcPayload[n:]
		if num == 1 && typ == protowire.BytesType {
			v, m := protowire.ConsumeBytes(grpcPayload)
			if m < 0 {
				t.Fatalf("AddRuleRequest.config invalid")
			}
			typedMsgBytes = v
			grpcPayload = grpcPayload[m:]
		} else {
			m := protowire.ConsumeFieldValue(num, typ, grpcPayload)
			grpcPayload = grpcPayload[m:]
		}
	}

	var typeURL string
	var cfgBytes []byte
	for len(typedMsgBytes) > 0 {
		num, typ, n := protowire.ConsumeTag(typedMsgBytes)
		if n < 0 {
			t.Fatalf("TypedMessage tag invalid")
		}
		typedMsgBytes = typedMsgBytes[n:]
		switch num {
		case 1:
			s, m := protowire.ConsumeString(typedMsgBytes)
			if m < 0 || typ != protowire.BytesType {
				t.Fatalf("TypedMessage.type invalid")
			}
			typeURL = s
			typedMsgBytes = typedMsgBytes[m:]
		case 2:
			v, m := protowire.ConsumeBytes(typedMsgBytes)
			if m < 0 || typ != protowire.BytesType {
				t.Fatalf("TypedMessage.value invalid")
			}
			cfgBytes = v
			typedMsgBytes = typedMsgBytes[m:]
		}
	}
	if typeURL != "xray.app.router.Config" {
		t.Fatalf("TypedMessage.type = %q, want xray.app.router.Config", typeURL)
	}

	var out []decodedRoutingRule
	for len(cfgBytes) > 0 {
		num, typ, n := protowire.ConsumeTag(cfgBytes)
		if n < 0 {
			t.Fatalf("router.Config tag invalid")
		}
		cfgBytes = cfgBytes[n:]
		if num == 2 && typ == protowire.BytesType {
			ruleBytes, m := protowire.ConsumeBytes(cfgBytes)
			if m < 0 {
				t.Fatalf("router.Config.rule invalid")
			}
			out = append(out, decodeRoutingRuleWire(t, ruleBytes))
			cfgBytes = cfgBytes[m:]
		} else {
			m := protowire.ConsumeFieldValue(num, typ, cfgBytes)
			cfgBytes = cfgBytes[m:]
		}
	}
	return out
}

func TestEncodeRoutingRuleWireFieldsAndAddRuleRoundTrip(t *testing.T) {
	rule := map[string]any{
		"outboundTag": "direct",
		"inboundTag":  []any{"tun"},
		"protocol":    []any{"http", "tls"},
		"network":     "tcp,udp",
		"port":        "53,443",
		"domain":      []any{"domain:example.com", "full:exact.example", "geosite:cn"},
		"ip":          []any{"10.20.0.0/16", "1.1.1.1", "geoip:private"},
		"process":     []any{"C:/Program Files/Steam/steam.exe", "C:/Games/Launcher/"},
	}

	wire := encodeRoutingRule(rule)
	dec := decodeRoutingRuleWire(t, wire)

	if dec.OutboundTag != "direct" {
		t.Fatalf("OutboundTag = %q, want direct", dec.OutboundTag)
	}
	if !reflect.DeepEqual(dec.InboundTags, []string{"tun"}) {
		t.Fatalf("InboundTags (field 8) = %v, want [tun]", dec.InboundTags)
	}
	if !reflect.DeepEqual(dec.Protocols, []string{"http", "tls"}) {
		t.Fatalf("Protocols (field 9) = %v, want [http tls]", dec.Protocols)
	}
	if !reflect.DeepEqual(dec.Networks, []uint64{2, 3}) {
		t.Fatalf("Networks (field 13) = %v, want [2 3]", dec.Networks)
	}
	if !reflect.DeepEqual(dec.PortRanges, [][2]uint64{{53, 53}, {443, 443}}) {
		t.Fatalf("PortRanges (field 14) = %v, want [[53 53] [443 443]]", dec.PortRanges)
	}
	if !reflect.DeepEqual(dec.Processes, []string{"C:/Program Files/Steam/steam.exe", "C:/Games/Launcher/"}) {
		t.Fatalf("Processes (field 21) = %v", dec.Processes)
	}
	if len(dec.DomainRules) != 3 ||
		dec.DomainRules[0] != (decodedDomainRule{CustomType: 2, CustomValue: "example.com"}) ||
		dec.DomainRules[1] != (decodedDomainRule{CustomType: 3, CustomValue: "exact.example"}) ||
		dec.DomainRules[2] != (decodedDomainRule{GeositeFile: "geosite.dat", GeositeCode: "cn"}) {
		t.Fatalf("DomainRules (field 2) = %+v", dec.DomainRules)
	}
	if len(dec.IPRules) != 3 ||
		dec.IPRules[0].CIDRIP != netip.MustParseAddr("10.20.0.0") || dec.IPRules[0].CIDRBits != 16 ||
		dec.IPRules[1].CIDRIP != netip.MustParseAddr("1.1.1.1") || dec.IPRules[1].CIDRBits != 32 ||
		dec.IPRules[2].GeoIPFile != "geoip.dat" || dec.IPRules[2].GeoIPCode != "private" {
		t.Fatalf("IPRules (field 10) = %+v", dec.IPRules)
	}

	// Verify AddRule sends the exact wire payload over HTTP/2 gRPC.
	var captured []byte
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if len(body) >= 5 {
			captured = append([]byte(nil), body[5:]...)
		}
		respFrame := make([]byte, 5)
		w.Header().Set("Content-Type", "application/grpc")
		w.Header().Set("Grpc-Status", "0")
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(respFrame)
	}))
	protocols := new(http.Protocols)
	protocols.SetUnencryptedHTTP2(true)
	srv.Config.Protocols = protocols
	srv.Start()
	defer srv.Close()

	u, _ := url.Parse(srv.URL)
	port, _ := strconv.Atoi(u.Port())
	client := NewGRPCRoutingClient(nil)
	if err := client.AddRule(context.Background(), port, []map[string]any{rule}, false); err != nil {
		t.Fatalf("AddRule failed: %v", err)
	}
	gotRules := decodeAddRuleRequestRulesWire(t, captured)
	if len(gotRules) != 1 || !reflect.DeepEqual(gotRules[0], dec) {
		t.Fatalf("AddRule wire mismatch:\ngot:  %+v\nwant: %+v", gotRules, dec)
	}
}

func TestGRPCAddRuleAcceptedByRealXrayBinary(t *testing.T) {
	xrayPath := filepath.Clean(filepath.Join("..", "..", "bin", "xray.exe"))
	if _, err := os.Stat(xrayPath); err != nil {
		t.Skipf("xray.exe not present at %s: %v", xrayPath, err)
	}

	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	apiPort := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	ln2, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen socks: %v", err)
	}
	socksPort := ln2.Addr().(*net.TCPAddr).Port
	_ = ln2.Close()

	cfg := map[string]any{
		"log": map[string]any{"loglevel": "warning"},
		"api": map[string]any{
			"tag":      "api",
			"listen":   "127.0.0.1:" + strconv.Itoa(apiPort),
			"services": []any{"RoutingService"},
		},
		"inbounds": []any{
			map[string]any{
				"tag":      "socks-in",
				"listen":   "127.0.0.1",
				"port":     socksPort,
				"protocol": "socks",
			},
		},
		"outbounds": []any{
			map[string]any{"tag": "proxy", "protocol": "freedom"},
			map[string]any{"tag": "direct", "protocol": "freedom"},
			map[string]any{"tag": "dns-out", "protocol": "dns"},
			map[string]any{"tag": "block", "protocol": "blackhole"},
		},
		"routing": map[string]any{
			"domainStrategy": "AsIs",
			"rules": []any{
				map[string]any{"type": "field", "inboundTag": []any{"api"}, "outboundTag": "api"},
			},
		},
	}
	cfgBytes, _ := json.Marshal(cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, xrayPath, "run", "-c", "stdin:")
	cmd.Stdin = strings.NewReader(string(cfgBytes))
	if err := cmd.Start(); err != nil {
		t.Fatalf("start xray.exe: %v", err)
	}
	defer func() {
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()

	client := NewGRPCRoutingClient(nil)
	deadline := time.Now().Add(4 * time.Second)
	for time.Now().Before(deadline) {
		conn, dErr := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(apiPort), 100*time.Millisecond)
		if dErr == nil {
			_ = conn.Close()
			break
		}
		time.Sleep(50 * time.Millisecond)
	}

	rules := []map[string]any{
		{"inboundTag": []any{"api"}, "outboundTag": "api"},
		{"inboundTag": []any{"socks-in"}, "port": "53", "network": "udp", "outboundTag": "dns-out"},
		{"protocol": []any{"http", "tls"}, "network": "tcp", "domain": []any{"domain:example.com"}, "outboundTag": "direct"},
		{"ip": []any{"10.20.0.0/16", "1.1.1.1"}, "outboundTag": "block"},
		{"process": []any{"C:/Program Files/Steam/steam.exe", "C:/Games/Launcher/"}, "outboundTag": "direct"},
	}
	if err := client.AddRule(ctx, apiPort, rules, false); err != nil {
		t.Fatalf("real xray.exe rejected AddRule wire payload: %v", err)
	}
}
