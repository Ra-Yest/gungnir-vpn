package subscription_test

import (
	"regexp"
	"strings"
	"testing"

	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
)

func TestFormatIPCNodeTagAndServerEntryToProto(t *testing.T) {
	opaqueRe := regexp.MustCompile(`^node:[0-9a-f]{12}$`)

	tests := []struct {
		name         string
		rawTag       string
		useBalancer  bool
		wantSame     bool
		wantEmpty    bool
		forbiddenSub []string
	}{
		{
			name:      "empty_and_whitespace",
			rawTag:    "   ",
			wantEmpty: true,
		},
		{
			name:     "safe_simple_name",
			rawTag:   "node-1",
			wantSame: true,
		},
		{
			name:     "safe_country_dot_digits",
			rawTag:   "node-DE.01",
			wantSame: true,
		},
		{
			name:        "safe_balancer_name",
			rawTag:      "auto-pool",
			useBalancer: true,
			wantSame:    true,
		},
		{
			name:     "already_opaque_id_idempotent",
			rawTag:   "node:0123456789ab",
			wantSame: true,
		},
		{
			name:         "uri_with_secret_in_tag",
			rawTag:       "node-vless://secret-token@proxy.example.invalid:443",
			forbiddenSub: []string{"vless://", "secret-token", "proxy.example.invalid", ":443"},
		},
		{
			name:         "userinfo_and_domain_in_tag",
			rawTag:       "node-user@example.invalid",
			forbiddenSub: []string{"user@", "example.invalid"},
		},
		{
			name:         "scheme_without_slashes",
			rawTag:       "trojan:secret@relay",
			forbiddenSub: []string{"trojan:", "secret"},
		},
		{
			name:         "ipv4_port",
			rawTag:       "node-198.51.100.10:443",
			forbiddenSub: []string{"198.51.100.10", ":443"},
		},
		{
			name:         "ipv6_port",
			rawTag:       "node-[2001:db8::1]:443",
			forbiddenSub: []string{"2001:db8::1", ":443"},
		},
		{
			name:         "uuid_in_tag",
			rawTag:       "node-00000000-0000-4000-8000-000000000201",
			forbiddenSub: []string{"00000000-0000-4000-8000-000000000201"},
		},
		{
			name:         "localhost_and_control_char",
			rawTag:       "localhost\nproxy",
			forbiddenSub: []string{"localhost", "\n"},
		},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got := subscription.FormatIPCNodeTag(tc.rawTag)
			entry := subscription.ServerEntry{
				EntryID:        "entry-1",
				SubscriptionID: "sub-1",
				Remarks:        "DE-1",
				Class:          subscription.ClassSingle,
			}
			if tc.useBalancer {
				entry.Class = subscription.ClassPool
				entry.BalancerTags = []string{tc.rawTag}
			} else if strings.TrimSpace(tc.rawTag) != "" {
				entry.Nodes = []subscription.NodeInfo{{Tag: tc.rawTag}}
			}
			protoSummary := entry.ToProto()

			switch {
			case tc.wantEmpty:
				if got != "" || protoSummary.GetActiveOutboundTag() != "" {
					t.Fatalf("expected empty tag, got format=%q proto=%q", got, protoSummary.GetActiveOutboundTag())
				}
			case tc.wantSame:
				if got != tc.rawTag || protoSummary.GetActiveOutboundTag() != tc.rawTag {
					t.Fatalf("expected safe tag %q preserved, got format=%q proto=%q", tc.rawTag, got, protoSummary.GetActiveOutboundTag())
				}
			default:
				if !opaqueRe.MatchString(got) {
					t.Fatalf("expected opaque node:<12hex>, got %q", got)
				}
				if got != subscription.FormatTimelineNodeID(tc.rawTag) {
					t.Fatalf("FormatIPCNodeTag=%q != FormatTimelineNodeID=%q", got, subscription.FormatTimelineNodeID(tc.rawTag))
				}
				if protoSummary.GetActiveOutboundTag() != got {
					t.Fatalf("ServerEntry.ToProto().ActiveOutboundTag=%q, want %q", protoSummary.GetActiveOutboundTag(), got)
				}
				if subscription.FormatIPCNodeTag(got) != got {
					t.Fatalf("expected FormatIPCNodeTag to be idempotent for %q", got)
				}
				for _, bad := range tc.forbiddenSub {
					if strings.Contains(got, bad) || strings.Contains(protoSummary.GetActiveOutboundTag(), bad) {
						t.Fatalf("redacted tag %q leaked %q", got, bad)
					}
				}
			}
		})
	}
}
