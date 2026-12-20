package orchestrator_test

import (
	"context"
	"encoding/json"
	"fmt"
	"sync/atomic"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
)

func TestSystemProxyTransportDrift(t *testing.T) {
	const proxy = enginev1.TransportMode_TRANSPORT_MODE_SYSTEM_PROXY
	const tun = enginev1.TransportMode_TRANSPORT_MODE_TUN
	for _, tc := range []struct{ from, to enginev1.TransportMode }{{proxy, tun}, {tun, proxy}} {
		t.Run(tc.from.String(), func(t *testing.T) {
			ctx := context.Background()
			st, ss, vault := openTestActorStore(t)
			fake := libxray.NewFakeAdapter()
			entry, _ := seedTwoServers(t, ss, fake)
			routing := &fakeRoutingClient{}
			release := make(chan struct{})
			var initial atomic.Bool
			a, err := orchestrator.NewActor(orchestrator.WithStore(st), orchestrator.WithSubscriptionStore(ss),
				orchestrator.WithVault(vault), orchestrator.WithLibXray(fake), orchestrator.WithRoutingClient(routing),
				orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(ctx context.Context, _ orchestrator.Phase2Params) orchestrator.Phase2Outcome {
					if !initial.Swap(true) {
						return orchestrator.Phase2Outcome{Passed: true, FirstByteAt: time.Now()}
					}
					select {
					case <-release:
					case <-ctx.Done():
					}
					return orchestrator.Phase2Outcome{Passed: true, FirstByteAt: time.Now()}
				})))
			if err != nil {
				t.Fatal(err)
			}
			defer a.Close()
			s := orchestrator.DefaultSettings()
			apply := func(mode enginev1.TransportMode) {
				t.Helper()
				s.TransportMode = mode
				if _, _, err := a.SetSettings(ctx, s); err != nil {
					t.Fatal(err)
				}
			}
			apply(tc.from)
			if _, err := a.Connect(ctx, &enginev1.ConnectRequest{EntryId: entry}); err != nil {
				t.Fatal(err)
			}
			const verified = enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED
			waitForState(t, a, verified, 3*time.Second)
			s.Rules.DomainRules = []*enginev1.DomainRule{{Pattern: "domain:initial.example", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT}}
			apply(tc.from)
			waitForState(t, a, enginev1.ConnectionState_CONNECTION_STATE_VERIFYING, 3*time.Second)
			apply(tc.to)
			close(release)
			before := waitForState(t, a, verified, 3*time.Second)
			runs := countCalls(fake.Calls(), "runXray")
			s.Rules.DomainRules = []*enginev1.DomainRule{{Pattern: "domain:example.org", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT}}
			apply(tc.to)
			after := waitForState(t, a, verified, 3*time.Second)
			if routing.addRuleCalls != 1 || countCalls(fake.Calls(), "runXray") != runs+1 ||
				(before.SystemProxyAddress != "") != (tc.from == proxy) || (after.SystemProxyAddress != "") != (tc.to == proxy) {
				t.Fatal("transport drift must replace the active listener before applying rules")
			}
		})
	}
}

func TestSystemProxyLifecycle(t *testing.T) {
	ctx := context.Background()
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	entry, _ := seedTwoServers(t, ss, fake)
	runner := &capturingCoreRunner{}
	a, err := orchestrator.NewActor(orchestrator.WithStore(st), orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault), orchestrator.WithLibXray(fake), orchestrator.WithCoreRunner(runner),
		orchestrator.WithPhase2Verifier(orchestrator.Phase2VerifierFunc(func(context.Context, orchestrator.Phase2Params) orchestrator.Phase2Outcome {
			return orchestrator.Phase2Outcome{Passed: true, FirstByteAt: time.Now()}
		})))
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	var latest atomic.Pointer[enginev1.EngineStatus]
	defer a.AddListener(func(ev *enginev1.EngineEvent) {
		if status := ev.GetStateChanged().GetStatus(); status != nil {
			latest.Store(status)
		}
	})()
	s := orchestrator.DefaultSettings()
	key := func() string { return orchestrator.ComputePrewarmKey(nil, s, s.DefaultMode, "") }
	tunKey := key()
	for _, mode := range []enginev1.TransportMode{0, enginev1.TransportMode_TRANSPORT_MODE_SYSTEM_PROXY, enginev1.TransportMode_TRANSPORT_MODE_TUN} {
		s.TransportMode = mode
		proxy := mode == enginev1.TransportMode_TRANSPORT_MODE_SYSTEM_PROXY
		if (key() == tunKey) == proxy {
			t.Fatalf("wrong prewarm key for %v", mode)
		}
		if _, _, err := a.SetSettings(ctx, s); err != nil {
			t.Fatal(err)
		}
		if _, err := a.Connect(ctx, &enginev1.ConnectRequest{EntryId: entry, Mode: s.DefaultMode}); err != nil {
			t.Fatal(err)
		}
		status := waitForState(t, a, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 3*time.Second)
		cfg := runner.lastStartCfg()
		want := ""
		if proxy {
			var config struct {
				Inbounds []struct {
					Port     int
					Protocol string
				}
			}
			if err := json.Unmarshal([]byte(cfg.ConfigJSON), &config); err != nil {
				t.Fatal(err)
			}
			for _, in := range config.Inbounds {
				if in.Protocol == "http" && in.Port != cfg.ProbePort {
					want = fmt.Sprintf("127.0.0.1:%d", in.Port)
				}
			}
			if want == "" || cfg.RequireSystemDNSFallback {
				t.Fatal("incorrect proxy start config")
			}
		}
		if status.SystemProxyAddress != want || latest.Load().GetSystemProxyAddress() != want {
			t.Fatalf("wrong address for %v", mode)
		}
		stopped, err := a.Disconnect(ctx)
		if err != nil || stopped.GetSystemProxyAddress() != "" || latest.Load().GetSystemProxyAddress() != "" {
			t.Fatalf("disconnect did not clear address: %v", err)
		}
	}
}
