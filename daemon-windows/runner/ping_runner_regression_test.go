//go:build windows

package runner

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
)

func TestPingRunnerRewritesOutboundsAndRespectsCoreLock(t *testing.T) {
	// 1. Rewriting outbounds prefixes tags and updates dialerProxy/proxySettings references.
	raw := `{
	  "outbounds": [
	    {"tag": "main-vless", "protocol": "vless", "streamSettings": {"sockopt": {"dialerProxy": "dialer-relay"}}},
	    {"tag": "dialer-relay", "protocol": "socks", "proxySettings": {"tag": "base-out"}},
	    {"tag": "base-out", "protocol": "freedom"}
	  ]
	}`
	outbounds, target, err := rewriteOutboundsForBatch(raw, 2)
	if err != nil {
		t.Fatalf("rewriteOutboundsForBatch: %v", err)
	}
	if target != "p2-main-vless" || len(outbounds) != 3 {
		t.Fatalf("unexpected rewrite result: target=%q len=%d", target, len(outbounds))
	}
	encoded, _ := json.Marshal(outbounds)
	text := string(encoded)
	if !strings.Contains(text, `"dialerProxy":"p2-dialer-relay"`) {
		t.Fatalf("expected prefixed dialerProxy in %s", text)
	}
	if !strings.Contains(text, `"tag":"p2-base-out"`) {
		t.Fatalf("expected prefixed proxySettings.tag in %s", text)
	}

	// 2. Active core runner rejects PingBatch with ErrXrayRunning.
	pr := NewPingRunner(PingRunnerConfig{
		IsCoreRunning: func() bool { return true },
	})
	_, err = pr.PingBatch(context.Background(), libxray.PingBatchRequest{
		Configs: []string{raw},
		URL:     "https://www.gstatic.com/generate_204",
		Timeout: time.Second,
	})
	if !errors.Is(err, libxray.ErrXrayRunning) {
		t.Fatalf("expected ErrXrayRunning when core active, got %v", err)
	}
}

func TestPingRunnerProbeViaSOCKS5MeasuresRTT(t *testing.T) {
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(15 * time.Millisecond)
		w.WriteHeader(http.StatusNoContent)
	}))
	defer targetSrv.Close()

	// Minimal RFC 1928/1929 SOCKS5 proxy forwarding CONNECT to targetSrv.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen socks5: %v", err)
	}
	defer func() { _ = ln.Close() }()

	const wantUser, wantPass = "u1", "p1"
	go func() {
		for {
			c, aErr := ln.Accept()
			if aErr != nil {
				return
			}
			go serveTestSOCKS5(c, wantUser, wantPass)
		}
	}()

	port := ln.Addr().(*net.TCPAddr).Port
	res := probeViaSOCKS5(context.Background(), pingEndpointSpec{
		port: port,
		user: wantUser,
		pass: wantPass,
	}, targetSrv.URL, 3*time.Second)

	if !res.Success || res.Code != http.StatusNoContent || res.DelayMs <= 0 {
		t.Fatalf("expected successful SOCKS5 ping with positive RTT, got %+v", res)
	}

	badAuth := probeViaSOCKS5(context.Background(), pingEndpointSpec{
		port: port,
		user: wantUser,
		pass: "wrong",
	}, targetSrv.URL, 2*time.Second)
	if badAuth.Success || badAuth.Code != 10000 || badAuth.DelayMs != -1 {
		t.Fatalf("expected failed ping on rejected auth, got %+v", badAuth)
	}
}

func serveTestSOCKS5(c net.Conn, wantUser, wantPass string) {
	defer func() { _ = c.Close() }()
	var hdr [2]byte
	if _, err := io.ReadFull(c, hdr[:]); err != nil {
		return
	}
	methods := make([]byte, hdr[1])
	if _, err := io.ReadFull(c, methods); err != nil {
		return
	}
	_, _ = c.Write([]byte{0x05, 0x02}) // username/password auth

	var authHdr [2]byte
	if _, err := io.ReadFull(c, authHdr[:]); err != nil {
		return
	}
	uBuf := make([]byte, authHdr[1])
	if _, err := io.ReadFull(c, uBuf); err != nil {
		return
	}
	var pLen [1]byte
	if _, err := io.ReadFull(c, pLen[:]); err != nil {
		return
	}
	pBuf := make([]byte, pLen[0])
	if _, err := io.ReadFull(c, pBuf); err != nil {
		return
	}
	if string(uBuf) != wantUser || string(pBuf) != wantPass {
		_, _ = c.Write([]byte{0x01, 0x01})
		return
	}
	_, _ = c.Write([]byte{0x01, 0x00})

	var req [4]byte
	if _, err := io.ReadFull(c, req[:]); err != nil {
		return
	}
	var host string
	switch req[3] {
	case 0x01:
		var ip [4]byte
		_, _ = io.ReadFull(c, ip[:])
		host = net.IP(ip[:]).String()
	case 0x03:
		var l [1]byte
		_, _ = io.ReadFull(c, l[:])
		d := make([]byte, l[0])
		_, _ = io.ReadFull(c, d)
		host = string(d)
	default:
		return
	}
	var portBuf [2]byte
	_, _ = io.ReadFull(c, portBuf[:])
	port := int(portBuf[0])<<8 | int(portBuf[1])

	up, err := net.DialTimeout("tcp", net.JoinHostPort(host, strconv.Itoa(port)), 2*time.Second)
	if err != nil {
		_, _ = c.Write([]byte{0x05, 0x05, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	defer func() { _ = up.Close() }()
	_, _ = c.Write([]byte{0x05, 0x00, 0x00, 0x01, 0, 0, 0, 0, 0, 0})

	done := make(chan struct{}, 2)
	go func() { _, _ = io.Copy(up, c); done <- struct{}{} }()
	go func() { _, _ = io.Copy(c, up); done <- struct{}{} }()
	<-done
}
