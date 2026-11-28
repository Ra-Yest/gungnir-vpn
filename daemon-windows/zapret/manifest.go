//go:build windows

// Package zapret implements the Windows Zapret (Flowseal/zapret-discord-youtube
// v1.10.4+) backend for Gungnir VPN: SHA-256 verified downloader with Zone.Identifier
// removal and atomic backup/rollback preserving lists/*-user.txt, manifest-only
// strategy selection (general, ALT..ALT13, FAKE TLS AUTO), 3-mode GameFilter
// (Off / RTMP-safe 1024-1934,1936-65535 / Full 1024-65535), ipset modes,
// C-HYBRID-LISTS coordination, Windows Job Object binding for winws.exe, and
// cancellable strategy auto-probe streaming StepProgress events over IPC.
package zapret

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
)

const (
	// DefaultRepo is the canonical upstream Flowseal Zapret repository.
	DefaultRepo = "Flowseal/zapret-discord-youtube"
	// DefaultVersion is the minimum pinned Flowseal Zapret release version.
	DefaultVersion = "v1.10.4"
	// DefaultStrategyID is the default balanced strategy from the Flowseal manifest.
	DefaultStrategyID = "general-alt"
	// ManifestFileName is the optional JSON strategy manifest stored inside the Zapret directory.
	ManifestFileName = "manifest.json"
	// WinwsRelPath is the canonical relative path to winws.exe inside an installed Flowseal bundle.
	WinwsRelPath = "bin/winws.exe"

	// GameFilterRTMPSafeRange excludes RTMP port 1935 to prevent OBS/streaming breakage.
	GameFilterRTMPSafeRange = "1024-1934,1936-65535"
	// GameFilterFullRange covers the full unprivileged UDP/TCP port range.
	GameFilterFullRange = "1024-65535"
)

var (
	// ErrInvalidStrategy is returned when a strategy ID is malformed or absent from the manifest.
	ErrInvalidStrategy = errors.New("zapret: strategy_id is not in Flowseal manifest")
	strategyIDPattern  = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)
)

// StrategySpec describes one manifest-defined Flowseal strategy and its safe daemon-side CLI template.
type StrategySpec struct {
	ID          string   `json:"id"`
	DisplayName string   `json:"display_name"`
	Description string   `json:"description"`
	Recommended bool     `json:"recommended"`
	DesyncArgs  []string `json:"desync_args,omitempty"`
}

// CanonicalStrategies returns the built-in Flowseal v1.10.4+ manifest catalog
// (general, ALT..ALT13, FAKE TLS AUTO, MGTS, Simple Fake).
func CanonicalStrategies() []StrategySpec {
	return []StrategySpec{
		{
			ID:          "general",
			DisplayName: "General",
			Description: "Базовая стратегия Flowseal для обхода DPI",
			DesyncArgs:  []string{"--dpi-desync=fake,multisplit", "--dpi-desync-repeats=6", "--dpi-desync-fooling=ts"},
		},
		{
			ID:          "general-alt",
			DisplayName: "ALT",
			Description: "Сбалансированная стратегия для большинства провайдеров",
			Recommended: true,
			DesyncArgs:  []string{"--dpi-desync=fake,fakedsplit", "--dpi-desync-repeats=6", "--dpi-desync-fooling=ts"},
		},
		{
			ID:          "general-alt2",
			DisplayName: "ALT2",
			Description: "Альтернативный профиль с multidisorder для HTTP/TLS",
			DesyncArgs:  []string{"--dpi-desync=multisplit", "--dpi-desync-split-seqovl=652", "--dpi-desync-split-pos=2"},
		},
		{
			ID:          "general-alt3",
			DisplayName: "ALT3",
			Description: "Профиль с hostfakesplit для строгой фильтрации SNI",
			DesyncArgs:  []string{"--dpi-desync=hostfakesplit", "--dpi-desync-repeats=4", "--dpi-desync-fooling=ts,md5sig"},
		},
		{
			ID:          "general-alt4",
			DisplayName: "ALT4",
			Description: "Комбинированный fake + multisplit для TLS/QUIC",
			DesyncArgs:  []string{"--dpi-desync=fake,multisplit", "--dpi-desync-split-pos=1,midsld", "--dpi-desync-fooling=badseq"},
		},
		{
			ID:          "general-alt5",
			DisplayName: "ALT5",
			Description: "Профиль с syndata и fake-пакетами",
			DesyncArgs:  []string{"--dpi-desync=syndata,multidisorder", "--dpi-desync-repeats=6", "--dpi-desync-fooling=badseq"},
		},
		{
			ID:          "general-alt6",
			DisplayName: "ALT6",
			Description: "Облегчённый профиль с коротким TTL/split",
			DesyncArgs:  []string{"--dpi-desync=multisplit", "--dpi-desync-split-seqovl=681", "--dpi-desync-split-pos=1"},
		},
		{
			ID:          "general-alt7",
			DisplayName: "ALT7",
			Description: "Профиль ALT7 с расширенным TLS fake-шаблоном",
			DesyncArgs:  []string{"--dpi-desync=fake", "--dpi-desync-repeats=8", "--dpi-desync-fooling=badseq"},
		},
		{
			ID:          "general-alt8",
			DisplayName: "ALT8",
			Description: "Профиль ALT8 для ТСПУ с фрагментацией ClientHello",
			DesyncArgs:  []string{"--dpi-desync=fake,multidisorder", "--dpi-desync-split-pos=1,sniext+1", "--dpi-desync-fooling=ts"},
		},
		{
			ID:          "general-alt9",
			DisplayName: "ALT9",
			Description: "Профиль ALT9 с hostfakesplit и badseq",
			DesyncArgs:  []string{"--dpi-desync=hostfakesplit", "--dpi-desync-repeats=6", "--dpi-desync-fooling=badseq"},
		},
		{
			ID:          "general-alt10",
			DisplayName: "ALT10",
			Description: "Профиль ALT10 с двойным split по midsld",
			DesyncArgs:  []string{"--dpi-desync=multisplit", "--dpi-desync-split-pos=2,midsld", "--dpi-desync-split-seqovl=308"},
		},
		{
			ID:          "general-alt11",
			DisplayName: "ALT11",
			Description: "Профиль ALT11 для нестабильных мобильных и проводных сетей",
			DesyncArgs:  []string{"--dpi-desync=fake,multisplit", "--dpi-desync-repeats=8", "--dpi-desync-fooling=md5sig,ts"},
		},
		{
			ID:          "general-alt12",
			DisplayName: "ALT12",
			Description: "Профиль ALT12 с агрессивной десинхронизацией QUIC/TLS",
			DesyncArgs:  []string{"--dpi-desync=fake,fakedsplit", "--dpi-desync-repeats=10", "--dpi-desync-fooling=ts,badseq"},
		},
		{
			ID:          "general-alt13",
			DisplayName: "ALT13",
			Description: "Профиль ALT13 (Flowseal v1.10.4+) для усиленного DPI",
			DesyncArgs:  []string{"--dpi-desync=fake,hostfakesplit", "--dpi-desync-repeats=8", "--dpi-desync-fooling=ts,badseq"},
		},
		{
			ID:          "general-fake-tls-auto",
			DisplayName: "FAKE TLS AUTO",
			Description: "Автоматический fake TLS ClientHello для обхода DPI",
			DesyncArgs:  []string{"--dpi-desync=fake", "--dpi-desync-repeats=6", "--dpi-desync-fooling=ts", "--dpi-desync-autottl=2"},
		},
		{
			ID:          "general-mgts",
			DisplayName: "MGTS",
			Description: "Специализированный профиль для сетей МГТС/МТС",
			DesyncArgs:  []string{"--dpi-desync=fake,multisplit", "--dpi-desync-repeats=8", "--dpi-desync-fooling=badseq"},
		},
		{
			ID:          "general-simple-fake",
			DisplayName: "Simple Fake",
			Description: "Минималистичный профиль fake-пакетов",
			DesyncArgs:  []string{"--dpi-desync=fake", "--dpi-desync-repeats=4", "--dpi-desync-fooling=ts"},
		},
	}
}

// GameFilterPortRange returns the %GameFilter% TCP/UDP port range for mode.
func GameFilterPortRange(mode enginev1.ZapretGameFilterMode) string {
	switch mode {
	case enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_RTMP_SAFE:
		return GameFilterRTMPSafeRange
	case enginev1.ZapretGameFilterMode_ZAPRET_GAME_FILTER_MODE_FULL:
		return GameFilterFullRange
	default:
		return ""
	}
}

// StrategyCatalog holds an immutable-on-read set of validated Flowseal manifest strategies.
type StrategyCatalog struct {
	ordered []StrategySpec
	byID    map[string]StrategySpec
}

// NewStrategyCatalog constructs a StrategyCatalog from specs (or CanonicalStrategies if empty).
func NewStrategyCatalog(specs []StrategySpec) *StrategyCatalog {
	if len(specs) == 0 {
		specs = CanonicalStrategies()
	}
	byID := make(map[string]StrategySpec, len(specs))
	ordered := make([]StrategySpec, 0, len(specs))
	for _, s := range specs {
		id := strings.TrimSpace(s.ID)
		if !isSafeStrategyID(id) {
			continue
		}
		if _, dup := byID[id]; dup {
			continue
		}
		cp := s
		cp.ID = id
		cp.DesyncArgs = append([]string(nil), s.DesyncArgs...)
		byID[id] = cp
		ordered = append(ordered, cp)
	}
	return &StrategyCatalog{
		ordered: ordered,
		byID:    byID,
	}
}

// LoadManifestFromDir reads manifest.json from zapretDir if present and merges/overrides
// valid entries while guaranteeing zero raw CLI injection from untrusted files.
func LoadManifestFromDir(zapretDir string) *StrategyCatalog {
	if strings.TrimSpace(zapretDir) == "" {
		return NewStrategyCatalog(nil)
	}
	p := filepath.Join(zapretDir, ManifestFileName)
	data, err := os.ReadFile(p)
	if err != nil {
		return NewStrategyCatalog(nil)
	}
	var doc struct {
		Strategies []StrategySpec `json:"strategies"`
	}
	if err := json.Unmarshal(data, &doc); err != nil || len(doc.Strategies) == 0 {
		return NewStrategyCatalog(nil)
	}
	canonical := NewStrategyCatalog(nil)
	var sanitized []StrategySpec
	for _, s := range doc.Strategies {
		id := strings.TrimSpace(s.ID)
		if !isSafeStrategyID(id) {
			continue
		}
		// Never trust arbitrary CLI args from disk unless they match canonical templates
		// or safe --dpi-desync-* flag prefixes without shell metacharacters.
		s.DesyncArgs = filterSafeDesyncArgs(s.DesyncArgs)
		if base, ok := canonical.Lookup(id); ok {
			if len(s.DesyncArgs) == 0 {
				s.DesyncArgs = base.DesyncArgs
			}
			if s.DisplayName == "" {
				s.DisplayName = base.DisplayName
			}
			if s.Description == "" {
				s.Description = base.Description
			}
		}
		sanitized = append(sanitized, s)
	}
	if len(sanitized) == 0 {
		return canonical
	}
	return NewStrategyCatalog(sanitized)
}

// Lookup returns the StrategySpec for id if present in the manifest.
func (c *StrategyCatalog) Lookup(id string) (StrategySpec, bool) {
	if c == nil {
		return StrategySpec{}, false
	}
	spec, ok := c.byID[strings.TrimSpace(id)]
	return spec, ok
}

// IDs returns all allowed manifest strategy IDs in display order.
func (c *StrategyCatalog) IDs() []string {
	if c == nil {
		return nil
	}
	out := make([]string, len(c.ordered))
	for i, s := range c.ordered {
		out[i] = s.ID
	}
	return out
}

// ProtoStrategies returns the catalog serialized as Protobuf ZapretStrategy messages.
func (c *StrategyCatalog) ProtoStrategies() []*enginev1.ZapretStrategy {
	if c == nil {
		return nil
	}
	out := make([]*enginev1.ZapretStrategy, len(c.ordered))
	for i, s := range c.ordered {
		out[i] = &enginev1.ZapretStrategy{
			Id:          s.ID,
			DisplayName: s.DisplayName,
			Description: s.Description,
			Recommended: s.Recommended,
		}
	}
	return out
}

// BuildWinwsArgs constructs deterministic winws.exe command-line arguments strictly
// from a validated manifest strategy ID, GameFilter mode, and ipset mode.
func BuildWinwsArgs(
	catalog *StrategyCatalog,
	zapretDir string,
	strategyID string,
	gameFilter enginev1.ZapretGameFilterMode,
	ipsetMode enginev1.ZapretIpsetMode,
) ([]string, error) {
	if catalog == nil {
		catalog = NewStrategyCatalog(nil)
	}
	id := strings.TrimSpace(strategyID)
	if !isSafeStrategyID(id) {
		return nil, fmt.Errorf("%w: %q", ErrInvalidStrategy, strategyID)
	}
	spec, ok := catalog.Lookup(id)
	if !ok {
		return nil, fmt.Errorf("%w: %q", ErrInvalidStrategy, id)
	}

	wfTCP := "80,443"
	wfUDP := "443,19294-19344,50000-50100"
	if gfRange := GameFilterPortRange(gameFilter); gfRange != "" {
		wfTCP += "," + gfRange
		wfUDP += "," + gfRange
	}

	listGeneral := filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealListGeneralRelPath))
	listGeneralUser := filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealListGeneralUserRelPath))
	listExclude := filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealListExcludeRelPath))
	listExcludeUser := filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealListExcludeUserRelPath))
	ipsetAll := filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealIPSetAllRelPath))
	ipsetExclude := filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealIPSetExcludeRelPath))
	ipsetExcludeUser := filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealIPSetExcludeUserRelPath))

	args := []string{
		"--wf-tcp=" + wfTCP,
		"--wf-udp=" + wfUDP,
		"--filter-tcp=80,443",
		"--hostlist=" + listGeneral,
		"--hostlist=" + listGeneralUser,
		"--hostlist-exclude=" + listExclude,
		"--hostlist-exclude=" + listExcludeUser,
		"--ipset-exclude=" + ipsetExclude,
		"--ipset-exclude=" + ipsetExcludeUser,
	}
	args = append(args, spec.DesyncArgs...)

	switch ipsetMode {
	case enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_LIST:
		args = append(args,
			"--new",
			"--filter-tcp=443",
			"--ipset="+ipsetAll,
			"--ipset-exclude="+ipsetExclude,
			"--ipset-exclude="+ipsetExcludeUser,
		)
		args = append(args, spec.DesyncArgs...)
	case enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_ALL:
		args = append(args,
			"--new",
			"--filter-tcp=443",
			"--ipset-exclude="+ipsetExclude,
			"--ipset-exclude="+ipsetExcludeUser,
		)
		args = append(args, spec.DesyncArgs...)
	}

	if gfRange := GameFilterPortRange(gameFilter); gfRange != "" {
		args = append(args,
			"--new",
			"--filter-udp="+gfRange,
			"--ipset-exclude="+ipsetExclude,
			"--ipset-exclude="+ipsetExcludeUser,
			"--dpi-desync=fake",
			"--dpi-desync-autottl=2",
			"--dpi-desync-repeats=12",
			"--dpi-desync-any-protocol=1",
		)
	}

	return args, nil
}

func isSafeStrategyID(id string) bool {
	if id == "" || strings.HasPrefix(id, "-") || strings.Contains(id, "..") || strings.ContainsAny(id, `/\`) {
		return false
	}
	return strategyIDPattern.MatchString(id)
}

func filterSafeDesyncArgs(args []string) []string {
	var out []string
	for _, a := range args {
		t := strings.TrimSpace(a)
		if strings.HasPrefix(t, "--dpi-desync") && !strings.ContainsAny(t, " \t\r\n\x00|&;<>`$\"'") {
			out = append(out, t)
		}
	}
	return out
}
