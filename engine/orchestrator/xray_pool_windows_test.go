package orchestrator_test

import (
	"context"
	"fmt"
	"io"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
	"github.com/gungnir-vpn/gungnir-vpn/engine/watchdog"
)

// Exercise the bundled binary's wire format and actual data path without a
// TUN, external network, provider credentials or a system proxy.
func TestPoolRoutingAndCountersWithRealXray(t *testing.T) {
	bin := filepath.Join("..", "..", "bin", "xray.exe")
	if _, err := os.Stat(bin); os.IsNotExist(err) {
		t.Skip("bundled bin/xray.exe missing")
	} else if err != nil {
		t.Fatal(err)
	}
	const payload = "pool loopback response"
	origin := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		_, _ = io.WriteString(w, payload)
	}))
	defer origin.Close()

	ports, err := libxray.NewNativeAdapter().GetFreePorts(3, []int{10808, 10809})
	if err != nil {
		t.Fatal(err)
	}
	api, metrics, probe := ports[0], ports[1], ports[2]
	cfg := fmt.Sprintf(`{
		"api":{"tag":"api","listen":"127.0.0.1:%d","services":["RoutingService","StatsService"]},
		"metrics":{"tag":"metrics","listen":"127.0.0.1:%d"},
		"stats":{},
		"policy":{"system":{"statsOutboundUplink":true,"statsOutboundDownlink":true}},
		"inbounds":[{"tag":"probe","listen":"127.0.0.1","port":%d,"protocol":"socks"}],
		"outbounds":[{"tag":"direct","protocol":"freedom"},
			{"tag":"node-a","protocol":"freedom"},{"tag":"node-b","protocol":"freedom"}],
		"routing":{
			"balancers":[{"tag":"pool","selector":["node-"]}],
			"rules":[{"inboundTag":["api"],"outboundTag":"api"},
				{"inboundTag":["probe"],"balancerTag":"pool"}]
		}
	}`, api, metrics, probe)
	ctx, cancel := context.WithTimeout(t.Context(), 15*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "run", "-c", "stdin:")
	cmd.Stdin = strings.NewReader(cfg)
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		cancel()
		_ = cmd.Wait()
	}()

	routing := orchestrator.NewGRPCRoutingClient(nil)
	for {
		if _, err := routing.GetBalancerInfo(ctx, api, "pool"); err == nil {
			break
		} else if ctx.Err() != nil {
			t.Fatalf("Xray RoutingService unavailable: %v", err)
		}
		time.Sleep(25 * time.Millisecond)
	}
	nodes := []string{"node-a", "node-b"}
	expvar := watchdog.NewExpvarStatsClient(metrics, nil)
	expvar.PoolTags = nodes
	grpc := watchdog.NewGRPCStatsClient(api, nil)
	grpc.PoolTags = nodes
	proxy := fmt.Sprintf("127.0.0.1:%d", probe)
	client := &http.Client{Transport: &http.Transport{
		DisableKeepAlives: true, // each override applies to new connections
		DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
			return watchdog.DialSOCKS5(ctx, proxy, "", "", network, addr, nil)
		},
	}}
	var prev watchdog.CounterSnapshot
	for _, target := range []string{"node-b", "node-a", ""} {
		if err := routing.OverrideBalancerTarget(ctx, api, "pool", target); err != nil {
			t.Fatal(err)
		}
		info, err := routing.GetBalancerInfo(ctx, api, "pool")
		if err != nil {
			t.Fatal(err)
		}
		slices.Sort(info.PrincipleTargets)
		if info.OverrideTarget != target || !slices.Equal(info.PrincipleTargets, nodes) {
			t.Fatalf("GetBalancerInfo after override %q: %+v", target, info)
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, origin.URL, nil)
		if err != nil {
			t.Fatal(err)
		}
		resp, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		body, err := io.ReadAll(resp.Body)
		resp.Body.Close()
		if err != nil || string(body) != payload {
			t.Fatalf("loopback response %q: %v", body, err)
		}
		snap, err := expvar.PollOutbound(ctx, "pool", "direct")
		if err != nil {
			t.Fatal(err)
		}
		other, err := grpc.PollOutbound(ctx, "pool", "direct")
		if err != nil || other.Active != snap.Active || !maps.Equal(other.Nodes, snap.Nodes) {
			t.Fatalf("gRPC %+v, expvar %+v, error %v", other, snap, err)
		}
		a, b := snap.Nodes[nodes[0]], snap.Nodes[nodes[1]]
		if snap.Active.Uplink != a.Uplink+b.Uplink || snap.Active.Downlink != a.Downlink+b.Downlink ||
			snap.Active.Uplink <= prev.Active.Uplink || snap.Active.Downlink <= prev.Active.Downlink {
			t.Fatalf("pool counters after override %q: %+v -> %+v", target, prev, snap)
		}
		if target != "" {
			for _, node := range nodes {
				before, after := prev.Nodes[node], snap.Nodes[node]
				if node == target && (after.Uplink <= before.Uplink || after.Downlink <= before.Downlink) ||
					node != target && after != before {
					t.Fatalf("override %q: unexpected traffic on %q: %+v -> %+v", target, node, before, after)
				}
			}
		}
		prev = snap
	}
}
