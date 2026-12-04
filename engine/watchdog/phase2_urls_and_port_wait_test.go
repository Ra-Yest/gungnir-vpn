package watchdog

import (
	"bytes"
	"context"
	"net"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
)

func TestDefaultPhase2URLsAreDistinctAndHealthy(t *testing.T) {
	if len(DefaultPhase2URLs) < 3 {
		t.Fatalf("expected at least 3 DefaultPhase2URLs, got %d", len(DefaultPhase2URLs))
	}
	seen := make(map[string]bool, len(DefaultPhase2URLs))
	for _, u := range DefaultPhase2URLs {
		if !strings.HasPrefix(u, "https://") {
			t.Fatalf("expected https URL in DefaultPhase2URLs, got %q", u)
		}
		if strings.Contains(u, "cachefly.cachefly.net/100kb.test") || strings.Contains(u, "googlelogo_color_272x92dp.png") {
			t.Fatalf("broken/undersized Phase 2 URL must not be in DefaultPhase2URLs: %q", u)
		}
		if seen[u] {
			t.Fatalf("duplicate URL in DefaultPhase2URLs: %q", u)
		}
		seen[u] = true
	}
}

func TestVerifyPhase2WaitsForDelayedProbePortReadiness(t *testing.T) {
	// Reserve an ephemeral port, close it, and reopen the SOCKS5 proxy on that
	// same port after 250ms to simulate xray.exe TUN/WFP startup lag.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("reserve port: %v", err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	_ = ln.Close()

	auth := patcher.ProbeAuth{Username: "p-delayed", Password: "pw"}
	payload := bytes.Repeat([]byte("P"), Phase2NormalBytes)
	srv1 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		_, _ = w.Write(payload)
	}))
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Length", strconv.Itoa(len(payload)))
		_, _ = w.Write(payload)
	}))
	srv3 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv1.Close()
	defer srv2.Close()
	defer srv3.Close()

	startedCh := make(chan struct{})
	var p *testSOCKS5Proxy
	go func() {
		time.Sleep(250 * time.Millisecond)
		l, lErr := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
		if lErr != nil {
			return
		}
		p = &testSOCKS5Proxy{ln: l, port: port, user: auth.Username, pass: auth.Password}
		close(startedCh)
		for {
			conn, aErr := l.Accept()
			if aErr != nil {
				return
			}
			p.wg.Add(1)
			go func(c net.Conn) {
				defer p.wg.Done()
				defer c.Close()
				p.handleConn(c)
			}(conn)
		}
	}()
	defer func() {
		<-startedCh
		if p != nil && p.ln != nil {
			_ = p.ln.Close()
			p.wg.Wait()
		}
	}()

	wd := New(Config{Clock: NewRealClock()})
	defer wd.Close()

	res := wd.VerifyPhase2(context.Background(), Phase2Target{
		EntryID:  "entry-delayed-probe",
		Endpoint: ProbeEndpoint{Host: "127.0.0.1", Port: port, Auth: auth},
		Profile:  enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_NORMAL,
		Timeout:  5 * time.Second,
		URLs:     []string{srv1.URL, srv2.URL, srv3.URL},
	})
	<-startedCh
	if !res.Passed || res.PassedCount != 2 {
		t.Fatalf("expected VerifyPhase2 to wait for delayed ProbePort and pass 2/3, got %+v", res)
	}
}
