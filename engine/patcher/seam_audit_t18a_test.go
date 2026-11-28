package patcher

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
)

func TestHybridDirectRoutingExtractsDomainsPunycodeAndIPsCIDRs(t *testing.T) {
	zapretDir := t.TempDir()
	listsDir := filepath.Join(zapretDir, "lists")
	if err := os.MkdirAll(listsDir, 0o755); err != nil {
		t.Fatalf("mkdir lists: %v", err)
	}

	if err := os.WriteFile(
		filepath.Join(zapretDir, filepath.FromSlash(FlowsealListGeneralRelPath)),
		[]byte("youtube.com\ndiscord.gg\n"),
		0o644,
	); err != nil {
		t.Fatalf("write base list: %v", err)
	}
	userList := "# User additions\nxn--p1ai\nsub.xn--d1acpjx3f.xn--p1ai\n192.0.2.0/24\n198.51.100.42\n2001:db8::/32\n"
	if err := os.WriteFile(
		filepath.Join(zapretDir, filepath.FromSlash(FlowsealListGeneralUserRelPath)),
		[]byte(userList),
		0o644,
	); err != nil {
		t.Fatalf("write user list: %v", err)
	}

	domains, ips, err := LoadHybridDirectEntries(zapretDir)
	if err != nil {
		t.Fatalf("LoadHybridDirectEntries: %v", err)
	}
	wantDomains := []string{"youtube.com", "discord.gg", "xn--p1ai", "sub.xn--d1acpjx3f.xn--p1ai"}
	if !reflect.DeepEqual(domains, wantDomains) {
		t.Fatalf("domains = %v, want %v", domains, wantDomains)
	}
	wantIPs := []string{"192.0.2.0/24", "198.51.100.42", "2001:db8::/32"}
	if !reflect.DeepEqual(ips, wantIPs) {
		t.Fatalf("ips = %v, want %v", ips, wantIPs)
	}

	fake := libxray.NewFakeAdapter()
	p := New(fake)
	res, err := p.Patch(sampleProviderConfigJSON(), PatchOptions{
		Mode:      enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
		ZapretDir: zapretDir,
	})
	if err != nil {
		t.Fatalf("Patch(HYBRID): %v", err)
	}
	if err := fake.TestXray(context.Background(), string(res.TrimmedTestJSON)); err != nil {
		t.Fatalf("TestXray(HYBRID): %v", err)
	}

	rules := res.Config["routing"].(map[string]any)["rules"].([]any)
	var gotDirectDomains []string
	var gotDirectIPs []string
	for _, item := range rules {
		r := item.(map[string]any)
		if r["outboundTag"] != DefaultDirectTag {
			continue
		}
		if doms, ok := r["domain"].([]any); ok {
			if _, hasIP := r["ip"]; hasIP {
				t.Fatalf("hybrid direct rule must not combine domain and ip in one AND-rule: %#v", r)
			}
			for _, d := range doms {
				gotDirectDomains = append(gotDirectDomains, d.(string))
			}
		}
		if ipSlice, ok := r["ip"].([]any); ok {
			for _, ip := range ipSlice {
				gotDirectIPs = append(gotDirectIPs, ip.(string))
			}
		}
	}
	for _, d := range []string{"domain:youtube.com", "domain:discord.gg", "domain:xn--p1ai", "domain:sub.xn--d1acpjx3f.xn--p1ai"} {
		if !slices.Contains(gotDirectDomains, d) {
			t.Fatalf("missing Hybrid direct domain %q in %v", d, gotDirectDomains)
		}
	}
	for _, ip := range wantIPs {
		if !slices.Contains(gotDirectIPs, ip) {
			t.Fatalf("missing Hybrid direct IP/CIDR %q in %v", ip, gotDirectIPs)
		}
	}

	// Idempotency check with fixed ports & auth.
	res2, err := p.Patch(res.ConfigJSON, PatchOptions{
		Mode:       enginev1.ConnectionMode_CONNECTION_MODE_HYBRID,
		ZapretDir:  zapretDir,
		FixedPorts: &res.Ports,
		ProbeAuth:  &res.ProbeAuth,
	})
	if err != nil {
		t.Fatalf("re-Patch(HYBRID): %v", err)
	}
	if string(res.ConfigJSON) != string(res2.ConfigJSON) {
		t.Fatal("Hybrid IP+domain patch is not idempotent")
	}
}
