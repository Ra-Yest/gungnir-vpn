package patcher

import (
	"bytes"
	"reflect"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
)

func TestSystemProxyTransport(t *testing.T) {
	p := New(nil)
	raw := []byte(`{"dns":{"servers":["localhost"]},"outbounds":[{"tag":"proxy","protocol":"socks","settings":{"servers":[{"address":"192.0.2.1","port":8888}]}},{"tag":"direct","protocol":"freedom"}],"routing":{"rules":[{"type":"field","domain":["domain:example.org"],"outboundTag":"direct"}]}}`)
	for _, tc := range []struct {
		mode     enginev1.TransportMode
		protocol string
	}{
		{0, "tun"},
		{enginev1.TransportMode_TRANSPORT_MODE_TUN, "tun"},
		{enginev1.TransportMode_TRANSPORT_MODE_SYSTEM_PROXY, "http"},
	} {
		t.Run(tc.mode.String(), func(t *testing.T) {
			opts := PatchOptions{TransportMode: tc.mode}
			r, err := p.Patch(raw, opts)
			if err != nil {
				t.Fatal(err)
			}
			cfg := r.Config
			ins := cfg["inbounds"].([]any)
			main := ins[0].(map[string]any)
			probe := ins[1].(map[string]any)
			if len(ins) != 2 || main["protocol"] != tc.protocol || probe["port"] != r.Ports.ProbePort ||
				probe["listen"] != "127.0.0.1" || cfg["metrics"] == nil || cfg["dns"].(map[string]any)["tag"] != "dns-in" {
				t.Fatal("invalid listeners or DNS")
			}
			rules := cfg["routing"].(map[string]any)["rules"].([]any)
			outs := cfg["outbounds"].([]any)
			if !isAPIGuardRule(rules[0].(map[string]any)) || outs[0].(map[string]any)["tag"] != "proxy" ||
				outs[1].(map[string]any)["tag"] != "direct" || !bytes.Contains(r.ConfigJSON, []byte("domain:example.org")) {
				t.Fatal("routing or outbound order changed")
			}
			proxy := tc.protocol == "http"
			for _, token := range []string{`"autoSystemWfpBlockLeak"`, `"inboundTag":["tun"]`} {
				if bytes.Contains(r.ConfigJSON, []byte(token)) == proxy {
					t.Errorf("unexpected presence of %s", token)
				}
			}
			if proxy {
				if main["listen"] != "127.0.0.1" || main["port"] != r.Ports.SystemProxyPort ||
					len(main["settings"].(map[string]any)) != 0 || r.RequireSystemDNSFallback {
					t.Fatal("invalid system proxy")
				}
				fresh, err := p.Patch(r.ConfigJSON, PatchOptions{TransportMode: tc.mode, ExcludePorts: []int{r.Ports.SystemProxyPort}})
				if err != nil {
					t.Fatal(err)
				}
				normalized := StripEphemeralFields(cfg)
				http := normalized["inbounds"].([]any)[0].(map[string]any)
				if fresh.Ports.SystemProxyPort == r.Ports.SystemProxyPort || len(http["settings"].(map[string]any)) != 0 ||
					!reflect.DeepEqual(normalized, StripEphemeralFields(fresh.Config)) {
					t.Fatal("HTTP listener normalization failed across port changes")
				}
				verifyWithRealXray(t, "system-proxy.json", r.ConfigJSON)
			}
			opts.FixedPorts, opts.ProbeAuth = &r.Ports, &r.ProbeAuth
			again, err := p.Patch(r.ConfigJSON, opts)
			if err != nil || !bytes.Equal(again.ConfigJSON, r.ConfigJSON) {
				t.Fatalf("repatch failed or changed config: %v", err)
			}
		})
	}
}
