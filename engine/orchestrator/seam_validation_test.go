package orchestrator_test

import (
	"context"
	"errors"
	"testing"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/libxray"
	"github.com/gungnir-vpn/gungnir-vpn/engine/orchestrator"
)

func TestUnknownProtobufEnumsNormalizedAcrossConnectSetSettingsAndSQLite(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()
	entryA, _ := seedTwoServers(t, ss, fake)

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}

	badSettings := &enginev1.Settings{
		DefaultMode:     enginev1.ConnectionMode(99),
		WatchdogProfile: enginev1.WatchdogPowerProfile(88),
		Ipv6Policy:      enginev1.Ipv6Policy(77),
		Mtu:             1420,
		Rules: &enginev1.RulesConfig{
			Mode:      enginev1.RulesMode(66),
			AppPolicy: enginev1.AppRoutingPolicy(55),
			DomainRules: []*enginev1.DomainRule{
				{Pattern: "domain:example.org", Action: enginev1.DomainRuleAction(44)},
			},
		},
	}

	saved, _, err := actor.SetSettings(context.Background(), badSettings)
	if err != nil {
		t.Fatalf("SetSettings: %v", err)
	}
	assertNormalizedSettings := func(got *enginev1.Settings) {
		t.Helper()
		if got.GetDefaultMode() != enginev1.ConnectionMode_CONNECTION_MODE_VPN {
			t.Fatalf("expected DefaultMode normalized to VPN, got %v", got.GetDefaultMode())
		}
		if got.GetWatchdogProfile() != enginev1.WatchdogPowerProfile_WATCHDOG_POWER_PROFILE_UNSPECIFIED {
			t.Fatalf("expected WatchdogProfile normalized to UNSPECIFIED, got %v", got.GetWatchdogProfile())
		}
		if got.GetIpv6Policy() != enginev1.Ipv6Policy_IPV6_POLICY_UNSPECIFIED {
			t.Fatalf("expected Ipv6Policy normalized to UNSPECIFIED, got %v", got.GetIpv6Policy())
		}
		if got.GetRules().GetMode() != enginev1.RulesMode_RULES_MODE_UNSPECIFIED {
			t.Fatalf("expected Rules.Mode normalized to UNSPECIFIED, got %v", got.GetRules().GetMode())
		}
		if got.GetRules().GetAppPolicy() != enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_UNSPECIFIED {
			t.Fatalf("expected Rules.AppPolicy normalized to UNSPECIFIED, got %v", got.GetRules().GetAppPolicy())
		}
		if len(got.GetRules().GetDomainRules()) != 1 ||
			got.GetRules().GetDomainRules()[0].GetAction() != enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_UNSPECIFIED {
			t.Fatalf("expected DomainRule.Action normalized to UNSPECIFIED, got %+v", got.GetRules().GetDomainRules())
		}
	}
	assertNormalizedSettings(saved)

	gotSettings, err := actor.GetSettings(context.Background())
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	assertNormalizedSettings(gotSettings)

	// Connect with an unknown ConnectionMode must normalize to safe default (VPN) in EngineStatus and SQLite.
	stConn, err := actor.Connect(context.Background(), &enginev1.ConnectRequest{
		Mode:    enginev1.ConnectionMode(99),
		EntryId: entryA,
	})
	if err != nil {
		t.Fatalf("Connect with unknown mode: %v", err)
	}
	if stConn.GetMode() != enginev1.ConnectionMode_CONNECTION_MODE_VPN {
		t.Fatalf("expected EngineStatus.Mode normalized to VPN, got %v", stConn.GetMode())
	}
	verified := waitForState(t, actor, enginev1.ConnectionState_CONNECTION_STATE_CONNECTED_VERIFIED, 2*time.Second)
	if verified.GetMode() != enginev1.ConnectionMode_CONNECTION_MODE_VPN {
		t.Fatalf("expected verified EngineStatus.Mode == VPN, got %v", verified.GetMode())
	}
	_ = actor.Close()

	// Re-open actor over the same SQLite store to verify persisted session_state has normalized enums.
	var storedMode int32
	if err := st.DB().QueryRow(`SELECT active_mode FROM session_state WHERE id = 1`).Scan(&storedMode); err != nil {
		t.Fatalf("query session_state: %v", err)
	}
	if storedMode != int32(enginev1.ConnectionMode_CONNECTION_MODE_VPN) {
		t.Fatalf("expected persisted active_mode == VPN (%d), got %d", enginev1.ConnectionMode_CONNECTION_MODE_VPN, storedMode)
	}

	reloaded, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
	)
	if err != nil {
		t.Fatalf("reload NewActor: %v", err)
	}
	defer func() { _ = reloaded.Close() }()

	reloadedSettings, err := reloaded.GetSettings(context.Background())
	if err != nil {
		t.Fatalf("reloaded GetSettings: %v", err)
	}
	assertNormalizedSettings(reloadedSettings)

	reloadedStatus, err := reloaded.Status(context.Background())
	if err != nil {
		t.Fatalf("reloaded Status: %v", err)
	}
	if reloadedStatus.GetMode() != enginev1.ConnectionMode_CONNECTION_MODE_VPN {
		t.Fatalf("expected reloaded status mode VPN, got %v", reloadedStatus.GetMode())
	}
}

func TestSetSettingsRejectsTraversalEmptyAndCLIFlags(t *testing.T) {
	st, ss, vault := openTestActorStore(t)
	fake := libxray.NewFakeAdapter()

	actor, err := orchestrator.NewActor(
		orchestrator.WithStore(st),
		orchestrator.WithSubscriptionStore(ss),
		orchestrator.WithVault(vault),
		orchestrator.WithLibXray(fake),
	)
	if err != nil {
		t.Fatalf("NewActor: %v", err)
	}
	defer func() { _ = actor.Close() }()

	// Baseline valid settings with legitimate app_rules and domain_rules.
	valid := orchestrator.DefaultSettings()
	valid.Mtu = 1440
	valid.Rules.AppPolicy = enginev1.AppRoutingPolicy_APP_ROUTING_POLICY_ALL_EXCEPT_SELECTED
	valid.Rules.AppRules = []string{"steam.exe", `C:\Games\Launcher\launcher.exe`}
	valid.Rules.DomainRules = []*enginev1.DomainRule{
		{Pattern: "domain:example.com", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT},
	}
	if _, _, err := actor.SetSettings(context.Background(), valid); err != nil {
		t.Fatalf("valid SetSettings failed: %v", err)
	}

	invalidCases := []struct {
		name string
		edit func(*enginev1.Settings)
	}{
		{
			name: "empty_app_rule",
			edit: func(s *enginev1.Settings) { s.Rules.AppRules = []string{""} },
		},
		{
			name: "whitespace_app_rule",
			edit: func(s *enginev1.Settings) { s.Rules.AppRules = []string{"   \t "} },
		},
		{
			name: "cli_flag_app_rule",
			edit: func(s *enginev1.Settings) { s.Rules.AppRules = []string{"--dpi-desync=fake --wf-tcp=443"} },
		},
		{
			name: "single_dash_cli_flag_app_rule",
			edit: func(s *enginev1.Settings) { s.Rules.AppRules = []string{" -set-dns=true"} },
		},
		{
			name: "windows_path_traversal_app_rule",
			edit: func(s *enginev1.Settings) { s.Rules.AppRules = []string{`..\..\Windows\System32\cmd.exe`} },
		},
		{
			name: "posix_path_traversal_app_rule",
			edit: func(s *enginev1.Settings) { s.Rules.AppRules = []string{"../bin/sh"} },
		},
		{
			name: "empty_domain_rule",
			edit: func(s *enginev1.Settings) {
				s.Rules.DomainRules = []*enginev1.DomainRule{{Pattern: "  ", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT}}
			},
		},
		{
			name: "cli_flag_domain_rule",
			edit: func(s *enginev1.Settings) {
				s.Rules.DomainRules = []*enginev1.DomainRule{{Pattern: "--config=/etc/passwd", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_BLOCK}}
			},
		},
		{
			name: "path_traversal_domain_rule",
			edit: func(s *enginev1.Settings) {
				s.Rules.DomainRules = []*enginev1.DomainRule{{Pattern: "../secret", Action: enginev1.DomainRuleAction_DOMAIN_RULE_ACTION_DIRECT}}
			},
		},
	}

	for _, tc := range invalidCases {
		t.Run(tc.name, func(t *testing.T) {
			candidate := orchestrator.DefaultSettings()
			candidate.Mtu = 1300
			tc.edit(candidate)
			_, _, err := actor.SetSettings(context.Background(), candidate)
			if !errors.Is(err, orchestrator.ErrInvalidArgument) {
				t.Fatalf("expected ErrInvalidArgument for %s, got %v", tc.name, err)
			}
		})
	}

	// Persisted valid settings must remain untouched after rejected requests.
	cur, err := actor.GetSettings(context.Background())
	if err != nil {
		t.Fatalf("GetSettings: %v", err)
	}
	if cur.GetMtu() != 1440 || len(cur.GetRules().GetAppRules()) != 2 {
		t.Fatalf("expected valid settings preserved after rejections, got %+v", cur)
	}
}
