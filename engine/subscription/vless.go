package subscription

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strconv"
	"strings"
)

// ParseVLESSLink converts a standard VLESS share link into a single Xray entry.
// Errors deliberately omit the input, which contains a credential.
func ParseVLESSLink(link, name string) (ServerEntry, error) {
	u, err := url.Parse(strings.TrimSpace(link))
	if err != nil || u == nil || !strings.EqualFold(u.Scheme, "vless") || u.User == nil {
		return ServerEntry{}, errors.New("invalid VLESS link")
	}
	id := u.User.Username()
	if !validUUID(id) || u.User.String() != id {
		return ServerEntry{}, errors.New("invalid VLESS UUID")
	}
	host := u.Hostname()
	port, err := strconv.Atoi(u.Port())
	if err != nil || port < 1 || port > 65535 || host == "" || strings.ContainsAny(host, " \r\n\t") {
		return ServerEntry{}, errors.New("invalid VLESS host or port")
	}
	q := u.Query()
	if enc := q.Get("encryption"); enc != "" && enc != "none" {
		return ServerEntry{}, errors.New("unsupported VLESS encryption")
	}
	security := q.Get("security")
	if security == "" {
		security = "none"
	}
	if security != "none" && security != "tls" && security != "reality" {
		return ServerEntry{}, errors.New("unsupported VLESS security")
	}
	transport := q.Get("type")
	if transport == "" || transport == "raw" {
		transport = "tcp"
	}
	if transport != "tcp" && transport != "ws" && transport != "grpc" && transport != "xhttp" {
		return ServerEntry{}, errors.New("unsupported VLESS transport")
	}
	if security == "reality" && q.Get("pbk") == "" {
		return ServerEntry{}, errors.New("Reality public key is required")
	}
	if net.ParseIP(host) == nil && strings.Contains(host, ":") {
		return ServerEntry{}, errors.New("invalid VLESS host")
	}
	flow := q.Get("flow")
	settings := map[string]any{"vnext": []any{map[string]any{"address": host, "port": port, "users": []any{map[string]any{"id": id, "encryption": "none", "flow": flow}}}}}
	stream := map[string]any{"network": transport, "security": security}
	if security == "tls" {
		tls := map[string]any{"serverName": q.Get("sni"), "fingerprint": q.Get("fp")}
		if alpn := q.Get("alpn"); alpn != "" {
			tls["alpn"] = strings.Split(alpn, ",")
		}
		stream["tlsSettings"] = tls
	}
	if security == "reality" {
		stream["realitySettings"] = map[string]any{"serverName": q.Get("sni"), "fingerprint": q.Get("fp"), "publicKey": q.Get("pbk"), "shortId": q.Get("sid"), "spiderX": q.Get("spx")}
	}
	switch transport {
	case "ws":
		stream["wsSettings"] = map[string]any{"path": q.Get("path"), "headers": map[string]any{"Host": q.Get("host")}}
	case "grpc":
		stream["grpcSettings"] = map[string]any{"serviceName": q.Get("serviceName")}
	case "xhttp":
		stream["xhttpSettings"] = map[string]any{"path": q.Get("path"), "host": q.Get("host")}
	}
	remark := strings.TrimSpace(name)
	if remark == "" {
		remark, _ = url.QueryUnescape(u.Fragment)
	}
	if remark == "" {
		remark = host
	}
	// Remarks are persisted as plaintext metadata. Never copy credentials from
	// a supplied name or URI fragment into the SQLite row.
	for _, secret := range []string{id, q.Get("pbk"), q.Get("sid")} {
		if secret != "" && strings.Contains(remark, secret) {
			return ServerEntry{}, errors.New("VLESS remark contains credential")
		}
	}
	if len(remark) > 256 {
		return ServerEntry{}, errors.New("VLESS remark is too long")
	}
	sum := sha256.Sum256([]byte(link))
	entryID := "manual-" + hex.EncodeToString(sum[:12])
	config := map[string]any{"remarks": remark, "outbounds": []any{map[string]any{"tag": "proxy", "protocol": "vless", "settings": settings, "streamSettings": stream}}}
	raw, err := json.Marshal(config)
	if err != nil {
		return ServerEntry{}, fmt.Errorf("marshal VLESS config: %w", err)
	}
	return ServerEntry{EntryID: entryID, SubscriptionID: "manual", Remarks: remark, Class: ClassSingle, RawJSON: raw, Nodes: []NodeInfo{{Tag: "proxy", Protocol: "vless", Address: host, Port: port, Transport: transport, Security: security, SNI: q.Get("sni"), Flow: flow, Fingerprint: q.Get("fp"), WSPath: q.Get("path"), WSHost: q.Get("host"), GRPCServiceName: q.Get("serviceName"), XHTTPPath: q.Get("path")}}}, nil
}

func validUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i, c := range s {
		if i == 8 || i == 13 || i == 18 || i == 23 {
			if c != '-' {
				return false
			}
			continue
		}
		if !strings.ContainsRune("0123456789abcdefABCDEF", c) {
			return false
		}
	}
	return true
}
