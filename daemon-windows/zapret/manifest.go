//go:build windows

// Package zapret implements the Windows Zapret (Flowseal/zapret-discord-youtube
// v1.10.4+ / v2.0.0+) backend for Gungnir VPN: SHA-256 verified downloader with
// Zone.Identifier removal and atomic backup/rollback preserving lists/*-user.txt,
// dynamic strategy discovery from installed general*.bat profiles, 3-mode GameFilter
// (Off / RTMP-safe 1024-1934,1936-65535 / Full 1024-65535), ipset modes,
// C-HYBRID-LISTS coordination, Windows Job Object binding for winws*.exe, and
// cancellable strategy auto-probe streaming StepProgress events over IPC.
package zapret

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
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
	// WinwsRelPath is the canonical relative path to winws.exe inside an installed Flowseal v1 bundle.
	WinwsRelPath = "bin/winws.exe"
	// Winws2RelPath is the canonical relative path to winws2.exe inside an installed Flowseal v2 bundle.
	Winws2RelPath = "bin/winws2.exe"

	// GameFilterRTMPSafeRange excludes RTMP port 1935 to prevent OBS/streaming breakage.
	GameFilterRTMPSafeRange = "1024-1934,1936-65535"
	// GameFilterFullRange covers the full unprivileged UDP/TCP port range.
	GameFilterFullRange = "1024-65535"
)

var (
	// ErrInvalidStrategy is returned when a strategy ID is malformed or absent from the catalog.
	ErrInvalidStrategy = errors.New("zapret: strategy_id is not in Flowseal catalog")
	// ErrEmptyCatalog is returned when no valid Flowseal strategy profiles exist in ZapretDir.
	ErrEmptyCatalog   = errors.New("zapret: strategy catalog is empty")
	strategyIDPattern = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)
)

// StrategySpec describes one dynamically discovered Flowseal strategy and its validated daemon-side CLI profile.
type StrategySpec struct {
	ID                        string            `json:"id"`
	DisplayName               string            `json:"display_name"`
	Description               string            `json:"description"`
	Recommended               bool              `json:"recommended"`
	SourceFile                string            `json:"source_file,omitempty"`
	IsV2                      bool              `json:"is_v2,omitempty"`
	ParsedFromBat             bool              `json:"parsed_from_bat,omitempty"`
	HasYoutubeWSPlaceholders  bool              `json:"has_youtube_ws_placeholders,omitempty"`
	GlobalArgs                []string          `json:"global_args,omitempty"`
	Templates                 [][]string        `json:"templates,omitempty"`
	Sections                  []StrategySection `json:"sections,omitempty"`
	DesyncArgs                []string          `json:"desync_args,omitempty"`
	LuaDesyncArgs             []string          `json:"lua_desync_args,omitempty"`
	YoutubeLuaDesyncArgs      []string          `json:"youtube_lua_desync_args,omitempty"`
	GooglevideoLuaDesyncArgs  []string          `json:"googlevideo_lua_desync_args,omitempty"`
	DiscordMediaLuaDesyncArgs []string          `json:"discord_media_lua_desync_args,omitempty"`
	QuicLuaDesyncArgs         []string          `json:"quic_lua_desync_args,omitempty"`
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

// NewStrategyCatalog constructs an immutable StrategyCatalog strictly from specs
// (empty catalog when specs is empty; never injects static strategies).
func NewStrategyCatalog(specs []StrategySpec) *StrategyCatalog {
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
		cp.GlobalArgs = append([]string(nil), s.GlobalArgs...)
		if len(s.Templates) > 0 {
			cp.Templates = make([][]string, len(s.Templates))
			for i, tpl := range s.Templates {
				cp.Templates[i] = append([]string(nil), tpl...)
			}
		}
		if len(s.Sections) > 0 {
			cp.Sections = make([]StrategySection, len(s.Sections))
			for i, sec := range s.Sections {
				secCopy := sec
				secCopy.Tokens = append([]string(nil), sec.Tokens...)
				cp.Sections[i] = secCopy
			}
		}
		cp.DesyncArgs = append([]string(nil), s.DesyncArgs...)
		cp.LuaDesyncArgs = append([]string(nil), s.LuaDesyncArgs...)
		cp.YoutubeLuaDesyncArgs = append([]string(nil), s.YoutubeLuaDesyncArgs...)
		cp.GooglevideoLuaDesyncArgs = append([]string(nil), s.GooglevideoLuaDesyncArgs...)
		cp.DiscordMediaLuaDesyncArgs = append([]string(nil), s.DiscordMediaLuaDesyncArgs...)
		cp.QuicLuaDesyncArgs = append([]string(nil), s.QuicLuaDesyncArgs...)
		byID[id] = cp
		ordered = append(ordered, cp)
	}
	return &StrategyCatalog{
		ordered: ordered,
		byID:    byID,
	}
}

// LoadManifestFromDir dynamically discovers installed Flowseal general*.bat strategies
// in zapretDir (or manifest.json if no .bat files exist) while guaranteeing zero raw
// CLI injection and zero fallback to any static catalog.
func LoadManifestFromDir(zapretDir string) *StrategyCatalog {
	return loadManifestForDir(zapretDir, "")
}

func loadManifestForDir(zapretDir, overrideExePath string) *StrategyCatalog {
	if strings.TrimSpace(zapretDir) == "" {
		return NewStrategyCatalog(nil)
	}

	batSpecs, _ := discoverStrategyBats(zapretDir, overrideExePath)
	doc := readManifestJSONMetadata(zapretDir)

	if len(batSpecs) > 0 {
		if len(doc) > 0 {
			for i := range batSpecs {
				if meta, ok := doc[batSpecs[i].ID]; ok {
					if dn := strings.TrimSpace(meta.DisplayName); dn != "" {
						batSpecs[i].DisplayName = dn
					}
					if desc := strings.TrimSpace(meta.Description); desc != "" {
						batSpecs[i].Description = desc
					}
					if meta.Recommended {
						batSpecs[i].Recommended = true
					}
				}
			}
		}
		return NewStrategyCatalog(batSpecs)
	}

	if len(doc) == 0 {
		return NewStrategyCatalog(nil)
	}
	return loadFilteredManifestDoc(zapretDir)
}

func readManifestJSONMetadata(zapretDir string) map[string]StrategySpec {
	p := filepath.Join(zapretDir, ManifestFileName)
	data, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	var doc struct {
		Strategies []StrategySpec `json:"strategies"`
	}
	if err := json.Unmarshal(data, &doc); err != nil || len(doc.Strategies) == 0 {
		return nil
	}
	out := make(map[string]StrategySpec, len(doc.Strategies))
	for _, s := range doc.Strategies {
		id := strings.TrimSpace(s.ID)
		if !isSafeStrategyID(id) {
			continue
		}
		if _, dup := out[id]; !dup {
			out[id] = s
		}
	}
	return out
}

func loadFilteredManifestDoc(zapretDir string) *StrategyCatalog {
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
	var sanitized []StrategySpec
	for _, s := range doc.Strategies {
		id := strings.TrimSpace(s.ID)
		if !isSafeStrategyID(id) {
			continue
		}
		// Never trust arbitrary CLI args from disk: allow only safe --dpi-desync-* / --lua-desync-*
		// flag prefixes without shell metacharacters, with zero fallback to a static catalog.
		s.ID = id
		s.GlobalArgs = nil
		s.Templates = nil
		s.Sections = nil
		s.ParsedFromBat = false
		s.DesyncArgs = filterSafeDesyncArgs(s.DesyncArgs)
		s.LuaDesyncArgs = filterSafeLuaDesyncArgs(s.LuaDesyncArgs)
		s.YoutubeLuaDesyncArgs = filterSafeLuaDesyncArgs(s.YoutubeLuaDesyncArgs)
		s.GooglevideoLuaDesyncArgs = filterSafeLuaDesyncArgs(s.GooglevideoLuaDesyncArgs)
		s.DiscordMediaLuaDesyncArgs = filterSafeLuaDesyncArgs(s.DiscordMediaLuaDesyncArgs)
		s.QuicLuaDesyncArgs = filterSafeLuaDesyncArgs(s.QuicLuaDesyncArgs)
		sanitized = append(sanitized, s)
	}
	return NewStrategyCatalog(sanitized)
}

func chooseFallbackStrategyID(catalog *StrategyCatalog) string {
	if catalog == nil || len(catalog.ordered) == 0 {
		return ""
	}
	if _, ok := catalog.Lookup(DefaultStrategyID); ok {
		return DefaultStrategyID
	}
	if _, ok := catalog.Lookup("general"); ok {
		return "general"
	}
	return catalog.ordered[0].ID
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

// WinwsArgsOptions configures optional mode-specific WinDivert filtering.
type WinwsArgsOptions struct {
	// HybridTunCIDR, when non-empty in Hybrid mode, excludes packets sourced
	// from the local Xray TUN subnet via winws2 --wf-raw-filter so WinDivert
	// does not desync traffic entering utun10 before Xray reads it.
	HybridTunCIDR string
}

// BuildHybridTunRawFilter returns a WinDivert --wf-raw-filter expression that
// excludes packets whose source IP falls within the TUN subnet (e.g. 172.19.0.0/30).
// Returns empty string if tunGatewayCIDR is empty or invalid.
func BuildHybridTunRawFilter(tunGatewayCIDR string) string {
	s := strings.TrimSpace(tunGatewayCIDR)
	if s == "" {
		return ""
	}
	var pfx netip.Prefix
	if parsed, err := netip.ParsePrefix(s); err == nil {
		pfx = parsed
	} else if addr, aErr := netip.ParseAddr(s); aErr == nil {
		unmapped := addr.Unmap()
		pfx = netip.PrefixFrom(unmapped, unmapped.BitLen())
	} else {
		return ""
	}
	if pfx.Addr().Is4In6() {
		unmapped := pfx.Addr().Unmap()
		bits := pfx.Bits() - 96
		if bits < 0 {
			bits = 0
		}
		pfx = netip.PrefixFrom(unmapped, bits)
	}
	pfx = pfx.Masked()
	start := pfx.Addr()
	if start.Is4() {
		if pfx.Bits() == 32 {
			return fmt.Sprintf("(!ip or ip.SrcAddr != %s)", start)
		}
		end := prefixLastAddr(pfx)
		return fmt.Sprintf("(!ip or ip.SrcAddr < %s or ip.SrcAddr > %s)", start, end)
	}
	if start.Is6() {
		if pfx.Bits() == 128 {
			return fmt.Sprintf("(!ipv6 or ipv6.SrcAddr != %s)", start)
		}
		end := prefixLastAddr(pfx)
		return fmt.Sprintf("(!ipv6 or ipv6.SrcAddr < %s or ipv6.SrcAddr > %s)", start, end)
	}
	return ""
}

func prefixLastAddr(pfx netip.Prefix) netip.Addr {
	pfx = pfx.Masked()
	addr := pfx.Addr()
	if addr.Is4() {
		b := addr.As4()
		u := binary.BigEndian.Uint32(b[:])
		hostBits := 32 - pfx.Bits()
		if hostBits > 0 {
			u |= uint32((uint64(1) << hostBits) - 1)
		}
		var out [4]byte
		binary.BigEndian.PutUint32(out[:], u)
		return netip.AddrFrom4(out)
	}
	b := addr.As16()
	hostBits := 128 - pfx.Bits()
	for i := 15; i >= 0 && hostBits > 0; i-- {
		if hostBits >= 8 {
			b[i] = 0xff
			hostBits -= 8
		} else {
			b[i] |= byte((1 << hostBits) - 1)
			hostBits = 0
		}
	}
	return netip.AddrFrom16(b)
}

// BuildWinwsArgs constructs deterministic winws.exe or winws2.exe command-line arguments
// strictly from a validated manifest strategy ID, GameFilter mode, and ipset mode.
func BuildWinwsArgs(
	catalog *StrategyCatalog,
	zapretDir string,
	strategyID string,
	gameFilter enginev1.ZapretGameFilterMode,
	ipsetMode enginev1.ZapretIpsetMode,
) ([]string, error) {
	return BuildWinwsArgsWithOptions(catalog, zapretDir, strategyID, gameFilter, ipsetMode, WinwsArgsOptions{})
}

// BuildWinwsArgsWithOptions constructs deterministic winws.exe or winws2.exe command-line
// arguments with optional Hybrid TUN WinDivert source-subnet exclusion.
func BuildWinwsArgsWithOptions(
	catalog *StrategyCatalog,
	zapretDir string,
	strategyID string,
	gameFilter enginev1.ZapretGameFilterMode,
	ipsetMode enginev1.ZapretIpsetMode,
	opts WinwsArgsOptions,
) ([]string, error) {
	spec, err := resolveStrategySpec(catalog, zapretDir, strategyID)
	if err != nil {
		return nil, err
	}
	if spec.ParsedFromBat || len(spec.Sections) > 0 || len(spec.GlobalArgs) > 0 {
		return buildWinwsArgsFromProfile(spec, zapretDir, gameFilter, ipsetMode, opts)
	}
	if isZapret2Dir(zapretDir) {
		return buildWinws2ArgsWithSpec(spec, zapretDir, gameFilter, ipsetMode, opts)
	}
	return buildWinws1ArgsWithSpec(spec, zapretDir, gameFilter, ipsetMode)
}

func resolveStrategySpec(catalog *StrategyCatalog, zapretDir, strategyID string) (StrategySpec, error) {
	if catalog == nil {
		catalog = LoadManifestFromDir(zapretDir)
	}
	id := strings.TrimSpace(strategyID)
	if !isSafeStrategyID(id) {
		return StrategySpec{}, fmt.Errorf("%w: %q", ErrInvalidStrategy, strategyID)
	}
	spec, ok := catalog.Lookup(id)
	if !ok {
		return StrategySpec{}, fmt.Errorf("%w: %q", ErrInvalidStrategy, id)
	}
	return spec, nil
}

func resolveWinwsExecutable(zapretDir, overrideExePath string) (exePath string, isV2 bool, known bool) {
	if override := strings.TrimSpace(overrideExePath); override != "" {
		switch strings.ToLower(filepath.Base(override)) {
		case "winws2.exe":
			return override, true, true
		case "winws.exe":
			return override, false, true
		}
		if _, v2, k := detectDirWinwsBinary(zapretDir); k {
			return override, v2, true
		}
		return override, false, false
	}
	return detectDirWinwsBinary(zapretDir)
}

func detectDirWinwsBinary(zapretDir string) (exePath string, isV2 bool, known bool) {
	if strings.TrimSpace(zapretDir) == "" {
		return "", false, false
	}
	v2Path := filepath.Join(zapretDir, filepath.FromSlash(Winws2RelPath))
	if info, err := os.Stat(v2Path); err == nil && !info.IsDir() {
		return v2Path, true, true
	}
	v1Path := filepath.Join(zapretDir, filepath.FromSlash(WinwsRelPath))
	if info, err := os.Stat(v1Path); err == nil && !info.IsDir() {
		return v1Path, false, true
	}
	return v2Path, false, false
}

func isZapret2Dir(zapretDir string) bool {
	_, isV2, known := detectDirWinwsBinary(zapretDir)
	return known && isV2
}

type zapretListPaths struct {
	listGeneral      string
	listGoogle       string
	listGeneralUser  string
	listExclude      string
	listExcludeUser  string
	ipsetAll         string
	ipsetExclude     string
	ipsetExcludeUser string
}

func resolveZapretListPaths(zapretDir string) zapretListPaths {
	return zapretListPaths{
		listGeneral:      filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealListGeneralRelPath)),
		listGoogle:       filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealListGoogleRelPath)),
		listGeneralUser:  filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealListGeneralUserRelPath)),
		listExclude:      filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealListExcludeRelPath)),
		listExcludeUser:  filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealListExcludeUserRelPath)),
		ipsetAll:         filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealIPSetAllRelPath)),
		ipsetExclude:     filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealIPSetExcludeRelPath)),
		ipsetExcludeUser: filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealIPSetExcludeUserRelPath)),
	}
}

func buildWinws1ArgsWithSpec(
	spec StrategySpec,
	zapretDir string,
	gameFilter enginev1.ZapretGameFilterMode,
	ipsetMode enginev1.ZapretIpsetMode,
) ([]string, error) {
	wfTCP := "80,443"
	wfUDP := "443,19294-19344,50000-50100"
	if gfRange := GameFilterPortRange(gameFilter); gfRange != "" {
		wfTCP += "," + gfRange
		wfUDP += "," + gfRange
	}

	lp := resolveZapretListPaths(zapretDir)

	args := []string{
		"--wf-tcp=" + wfTCP,
		"--wf-udp=" + wfUDP,
		"--filter-tcp=80,443",
		"--hostlist=" + lp.listGeneral,
		"--hostlist=" + lp.listGeneralUser,
		"--hostlist-exclude=" + lp.listExclude,
		"--hostlist-exclude=" + lp.listExcludeUser,
		"--ipset-exclude=" + lp.ipsetExclude,
		"--ipset-exclude=" + lp.ipsetExcludeUser,
	}
	args = append(args, spec.DesyncArgs...)

	if pathExists(lp.listGoogle) {
		args = append(args,
			"--new",
			"--filter-tcp=443",
			"--hostlist="+lp.listGoogle,
			"--hostlist-exclude="+lp.listExclude,
			"--hostlist-exclude="+lp.listExcludeUser,
			"--ipset-exclude="+lp.ipsetExclude,
			"--ipset-exclude="+lp.ipsetExcludeUser,
		)
		args = append(args, spec.DesyncArgs...)
	}

	switch ipsetMode {
	case enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_LIST:
		args = append(args,
			"--new",
			"--filter-tcp=443",
			"--ipset="+lp.ipsetAll,
			"--ipset-exclude="+lp.ipsetExclude,
			"--ipset-exclude="+lp.ipsetExcludeUser,
		)
		args = append(args, spec.DesyncArgs...)
	case enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_ALL:
		args = append(args,
			"--new",
			"--filter-tcp=443",
			"--ipset-exclude="+lp.ipsetExclude,
			"--ipset-exclude="+lp.ipsetExcludeUser,
		)
		args = append(args, spec.DesyncArgs...)
	}

	if gfRange := GameFilterPortRange(gameFilter); gfRange != "" {
		args = append(args,
			"--new",
			"--filter-udp="+gfRange,
			"--ipset-exclude="+lp.ipsetExclude,
			"--ipset-exclude="+lp.ipsetExcludeUser,
			"--dpi-desync=fake",
			"--dpi-desync-autottl=2",
			"--dpi-desync-repeats=12",
			"--dpi-desync-any-protocol=1",
		)
	}

	return args, nil
}

// BuildWinws2Args constructs deterministic Flowseal v2.0.0+ (winws2.exe) command-line
// arguments using Lua anti-DPI profiles strictly from a validated manifest strategy ID.
func BuildWinws2Args(
	catalog *StrategyCatalog,
	zapretDir string,
	strategyID string,
	gameFilter enginev1.ZapretGameFilterMode,
	ipsetMode enginev1.ZapretIpsetMode,
) ([]string, error) {
	return BuildWinws2ArgsWithOptions(catalog, zapretDir, strategyID, gameFilter, ipsetMode, WinwsArgsOptions{})
}

// BuildWinws2ArgsWithOptions constructs deterministic Flowseal v2.0.0+ (winws2.exe)
// command-line arguments with optional Hybrid TUN WinDivert source-subnet exclusion.
func BuildWinws2ArgsWithOptions(
	catalog *StrategyCatalog,
	zapretDir string,
	strategyID string,
	gameFilter enginev1.ZapretGameFilterMode,
	ipsetMode enginev1.ZapretIpsetMode,
	opts WinwsArgsOptions,
) ([]string, error) {
	spec, err := resolveStrategySpec(catalog, zapretDir, strategyID)
	if err != nil {
		return nil, err
	}
	if spec.ParsedFromBat || len(spec.Sections) > 0 || len(spec.GlobalArgs) > 0 {
		return buildWinwsArgsFromProfile(spec, zapretDir, gameFilter, ipsetMode, opts)
	}
	return buildWinws2ArgsWithSpec(spec, zapretDir, gameFilter, ipsetMode, opts)
}

func buildWinws2ArgsWithSpec(
	spec StrategySpec,
	zapretDir string,
	gameFilter enginev1.ZapretGameFilterMode,
	ipsetMode enginev1.ZapretIpsetMode,
	opts WinwsArgsOptions,
) ([]string, error) {

	wfTCP := "80,443,2053,2083,2087,2096,8443"
	wfUDP := "443,19294-19344,50000-50100"
	if gfRange := GameFilterPortRange(gameFilter); gfRange != "" {
		wfTCP += "," + gfRange
		wfUDP += "," + gfRange
	}

	lp := resolveZapretListPaths(zapretDir)
	luaDir := filepath.Join(zapretDir, "lua")

	luaArgs := spec.LuaDesyncArgs
	if len(luaArgs) == 0 {
		luaArgs = []string{
			"--payload=tls_client_hello,http_req",
			"--lua-desync=multisplit:pos=1:seqovl=568:seqovl_pattern=tls_4pda",
		}
	}
	youtubeArgs := spec.YoutubeLuaDesyncArgs
	if len(youtubeArgs) == 0 {
		youtubeArgs = luaArgs
	}
	discordMediaArgs := spec.DiscordMediaLuaDesyncArgs
	if len(discordMediaArgs) == 0 {
		discordMediaArgs = luaArgs
	}
	quicArgs := spec.QuicLuaDesyncArgs
	if len(quicArgs) == 0 {
		quicArgs = []string{
			"--payload=quic_initial",
			"--lua-desync=fake:blob=quic_google:repeats=6",
		}
	}

	wsCompensateLua := filepath.Join(luaDir, "wssize-compensate.lua")
	wsRetryLua := filepath.Join(luaDir, "wssize-retry.lua")
	hasYoutubeWS := pathExists(wsCompensateLua) && pathExists(wsRetryLua)
	hasListGoogle := pathExists(lp.listGoogle)
	// Never let GooglevideoWS intercept tls_client_hello ahead of strategy-specific
	// GooglevideoLuaDesyncArgs or list-google.txt (which already covers googlevideo.com).
	// Also wssize_first_retry drops the cold first connection with TCP RST, which would
	// break single-shot HEAD probes. Use GooglevideoWS only as a trailing fallback when
	// neither GooglevideoLuaDesyncArgs nor list-google.txt is present.
	useYoutubeWSFallback := hasYoutubeWS && len(spec.GooglevideoLuaDesyncArgs) == 0 && !hasListGoogle

	quicUpgradeLua := filepath.Join(luaDir, "quic-upgrade.lua")
	hasQuicUpgrade := pathExists(quicUpgradeLua)
	needQuicUpgrade := false
	for _, a := range quicArgs {
		if strings.Contains(a, "quic_upgrade") {
			needQuicUpgrade = true
			break
		}
	}
	if needQuicUpgrade && !hasQuicUpgrade {
		var filteredQuic []string
		for _, a := range quicArgs {
			if !strings.Contains(a, "quic_upgrade") {
				filteredQuic = append(filteredQuic, a)
			}
		}
		if len(filteredQuic) > 0 {
			quicArgs = filteredQuic
		}
	}

	args := []string{
		"--wf-tcp-out=" + wfTCP,
		"--wf-udp-out=" + wfUDP,
	}
	if rawFilter := BuildHybridTunRawFilter(opts.HybridTunCIDR); rawFilter != "" {
		args = append(args, "--wf-raw-filter="+rawFilter)
	}
	if useYoutubeWSFallback {
		args = append(args,
			"--wf-tcp-empty=1",
			"--ipcache-hostname=1",
		)
	}
	args = append(args,
		"--blob=zero4:0x00000000",
		"--lua-init=@"+filepath.Join(luaDir, "blobs.lua"),
		"--lua-init=@"+filepath.Join(luaDir, "zapret-lib.lua"),
		"--lua-init=@"+filepath.Join(luaDir, "zapret-antidpi.lua"),
	)
	if useYoutubeWSFallback {
		args = append(args,
			"--lua-init=@"+wsCompensateLua,
			"--lua-init=@"+wsRetryLua,
		)
	}
	if needQuicUpgrade && hasQuicUpgrade {
		args = append(args, "--lua-init=@"+quicUpgradeLua)
	}
	args = append(args,
		"--template=i",
		"--ipset-exclude="+lp.ipsetExclude,
		"--ipset-exclude="+lp.ipsetExcludeUser,
		"--new",
		"--template=h",
		"--hostlist-exclude="+lp.listExclude,
		"--hostlist-exclude="+lp.listExcludeUser,
		"--import=i",
	)
	args = append(args,
		"--new",
		"--filter-udp=443",
		"--hostlist="+lp.listGeneral,
		"--hostlist="+lp.listGeneralUser,
	)
	if hasListGoogle {
		args = append(args, "--hostlist="+lp.listGoogle)
	}
	args = append(args, "--import=h")
	args = append(args, quicArgs...)

	args = append(args,
		"--new",
		"--filter-udp=19294-19344,50000-50100",
		"--filter-l7=discord,stun",
		"--payload=discord_ip_discovery,stun",
		"--lua-desync=fake:blob=ACTIVE_DISCORD:repeats=6",
		"--new",
		"--filter-tcp=2053,2083,2087,2096,8443",
		"--hostlist-domains=discord.media",
	)
	args = append(args, discordMediaArgs...)

	if len(spec.GooglevideoLuaDesyncArgs) > 0 {
		args = append(args,
			"--new",
			"--filter-tcp=443",
			"--hostlist-domains=googlevideo.com",
			"--import=h",
		)
		args = append(args, spec.GooglevideoLuaDesyncArgs...)
	}

	if hasListGoogle {
		args = append(args,
			"--new",
			"--filter-tcp=443",
			"--hostlist="+lp.listGoogle,
			"--import=h",
		)
		args = append(args, youtubeArgs...)
	} else if useYoutubeWSFallback {
		args = append(args,
			"--new",
			"--name=GooglevideoWS",
			"--filter-tcp=443",
			"--hostlist-domains=googlevideo.com",
			"--import=h",
			"--payload=all",
			"--in-range=-s1",
			"--lua-desync=wssize_first_retry",
			"--lua-desync=wssize_compensate",
			"--in-range=x",
			"--lua-desync=wssize:wsize=1:scale=1",
		)
		args = append(args, youtubeArgs...)
	}

	args = append(args,
		"--new",
		"--filter-tcp=80,443",
		"--hostlist="+lp.listGeneral,
		"--hostlist="+lp.listGeneralUser,
		"--import=h",
	)
	args = append(args, luaArgs...)

	switch ipsetMode {
	case enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_LIST:
		args = append(args,
			"--new",
			"--filter-tcp=80,443,8443",
			"--ipset="+lp.ipsetAll,
			"--import=h",
		)
		args = append(args, luaArgs...)
	case enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_ALL:
		args = append(args,
			"--new",
			"--filter-tcp=80,443,8443",
			"--import=h",
		)
		args = append(args, luaArgs...)
	}

	if gfRange := GameFilterPortRange(gameFilter); gfRange != "" {
		args = append(args,
			"--new",
			"--filter-udp="+gfRange,
			"--import=i",
			"--out-range=-n3",
			"--payload=all",
			"--lua-desync=fake:blob=ACTIVE_GAME:repeats=12:payload=all",
		)
	}

	return args, nil
}

func buildWinwsArgsFromProfile(
	spec StrategySpec,
	zapretDir string,
	gameFilter enginev1.ZapretGameFilterMode,
	ipsetMode enginev1.ZapretIpsetMode,
	opts WinwsArgsOptions,
) ([]string, error) {
	gfRange := GameFilterPortRange(gameFilter)
	lp := resolveZapretListPaths(zapretDir)
	hasListGoogle := pathExists(lp.listGoogle)

	luaDir := filepath.Join(zapretDir, "lua")
	wsCompensateLua := filepath.Join(luaDir, "wssize-compensate.lua")
	wsRetryLua := filepath.Join(luaDir, "wssize-retry.lua")
	hasYoutubeWS := spec.IsV2 && pathExists(wsCompensateLua) && pathExists(wsRetryLua)
	hasQuicUpgrade := spec.IsV2 && pathExists(filepath.Join(luaDir, "quic-upgrade.lua"))

	hasGooglevideo := false
	hasIPCacheHostname := false
	for _, sec := range spec.Sections {
		if sec.IsGooglevideo {
			hasGooglevideo = true
			break
		}
	}
	for _, tok := range spec.GlobalArgs {
		if strings.HasPrefix(tok, "--ipcache-hostname=") {
			hasIPCacheHostname = true
			break
		}
	}
	useYoutubeWSFallback := spec.IsV2 && spec.HasYoutubeWSPlaceholders && hasYoutubeWS && !hasGooglevideo && !hasListGoogle

	var args []string
	insertedRawFilter := false
	rawFilter := ""
	if spec.IsV2 {
		rawFilter = BuildHybridTunRawFilter(opts.HybridTunCIDR)
	}

	for _, tok := range spec.GlobalArgs {
		switch {
		case strings.HasPrefix(tok, "--wf-tcp-out=") || strings.HasPrefix(tok, "--wf-tcp="):
			args = append(args, resolveGameFilterPortArg(tok, gfRange))
		case strings.HasPrefix(tok, "--wf-udp-out=") || strings.HasPrefix(tok, "--wf-udp="):
			args = append(args, resolveGameFilterPortArg(tok, gfRange))
			if rawFilter != "" {
				args = append(args, "--wf-raw-filter="+rawFilter)
				insertedRawFilter = true
			}
			if useYoutubeWSFallback {
				args = append(args, "--wf-tcp-empty=1")
				if !hasIPCacheHostname {
					args = append(args, "--ipcache-hostname=1")
				}
			}
		case strings.HasPrefix(tok, "--lua-init=@%LUA%"):
			fileName := strings.TrimPrefix(tok, "--lua-init=@%LUA%")
			if strings.EqualFold(fileName, "quic-upgrade.lua") && !hasQuicUpgrade {
				continue
			}
			args = append(args, "--lua-init=@"+filepath.Join(luaDir, fileName))
		default:
			args = append(args, tok)
		}
	}
	if rawFilter != "" && !insertedRawFilter {
		args = append(args, "--wf-raw-filter="+rawFilter)
	}
	if useYoutubeWSFallback {
		args = append(args,
			"--lua-init=@"+wsCompensateLua,
			"--lua-init=@"+wsRetryLua,
		)
	}

	for _, tpl := range spec.Templates {
		resolvedTpl := resolveProfileBlockTokens(tpl, zapretDir, gfRange, ipsetMode, hasListGoogle, hasQuicUpgrade)
		resolvedTpl = ensureWritableListExclusionsInBlock(resolvedTpl, zapretDir)
		if len(resolvedTpl) == 0 {
			continue
		}
		args = append(args, resolvedTpl...)
		args = append(args, "--new")
	}

	emittedTraffic := false
	emittedYoutubeWS := false
	appendSection := func(secArgs []string) {
		if len(secArgs) == 0 {
			return
		}
		if emittedTraffic {
			args = append(args, "--new")
		}
		args = append(args, secArgs...)
		emittedTraffic = true
	}

	for _, sec := range spec.Sections {
		if sec.IsGameFilter && gfRange == "" {
			continue
		}
		if !sec.IsGameFilter && sec.HasIPSetAll && ipsetMode == enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_OFF {
			continue
		}
		if sec.IsOnlyGoogle && !hasListGoogle {
			continue
		}
		resolved := resolveProfileBlockTokens(sec.Tokens, zapretDir, gfRange, ipsetMode, hasListGoogle, hasQuicUpgrade)
		resolved = ensureWritableListExclusionsInBlock(resolved, zapretDir)
		appendSection(resolved)

		if useYoutubeWSFallback && !emittedYoutubeWS && sec.IsDiscordMedia {
			appendSection(buildGooglevideoWSSection(spec))
			emittedYoutubeWS = true
		}
	}
	if useYoutubeWSFallback && !emittedYoutubeWS {
		appendSection(buildGooglevideoWSSection(spec))
	}

	return args, nil
}

func resolveGameFilterPortArg(tok, gfRange string) string {
	eq := strings.IndexByte(tok, '=')
	if eq < 0 {
		return tok
	}
	key := tok[:eq+1]
	val := tok[eq+1:]
	val = strings.ReplaceAll(val, "%GameFilterTCP%", gfRange)
	val = strings.ReplaceAll(val, "%GameFilterUDP%", gfRange)
	val = strings.ReplaceAll(val, "%GameFilter%", gfRange)

	parts := strings.Split(val, ",")
	cleaned := make([]string, 0, len(parts))
	for _, p := range parts {
		if p != "" {
			cleaned = append(cleaned, p)
		}
	}
	return key + strings.Join(cleaned, ",")
}

func resolveProfileBlockTokens(
	tokens []string,
	zapretDir string,
	gfRange string,
	ipsetMode enginev1.ZapretIpsetMode,
	hasListGoogle bool,
	hasQuicUpgrade bool,
) []string {
	out := make([]string, 0, len(tokens))
	listsDir := filepath.Join(zapretDir, "lists")
	binDir := filepath.Join(zapretDir, "bin")

	for _, tok := range tokens {
		switch {
		case strings.HasPrefix(tok, "--filter-tcp=") || strings.HasPrefix(tok, "--filter-udp="):
			out = append(out, resolveGameFilterPortArg(tok, gfRange))
		case strings.HasPrefix(tok, "--hostlist=%LISTS%"):
			fileName := strings.TrimPrefix(tok, "--hostlist=%LISTS%")
			if strings.EqualFold(fileName, "list-google.txt") && !hasListGoogle {
				continue
			}
			out = append(out, "--hostlist="+filepath.Join(listsDir, fileName))
		case strings.HasPrefix(tok, "--hostlist-exclude=%LISTS%"):
			fileName := strings.TrimPrefix(tok, "--hostlist-exclude=%LISTS%")
			out = append(out, "--hostlist-exclude="+filepath.Join(listsDir, fileName))
		case strings.HasPrefix(tok, "--ipset=%LISTS%"):
			fileName := strings.TrimPrefix(tok, "--ipset=%LISTS%")
			if strings.EqualFold(fileName, "ipset-all.txt") {
				if ipsetMode != enginev1.ZapretIpsetMode_ZAPRET_IPSET_MODE_LIST {
					continue
				}
			}
			out = append(out, "--ipset="+filepath.Join(listsDir, fileName))
		case strings.HasPrefix(tok, "--ipset-exclude=%LISTS%"):
			fileName := strings.TrimPrefix(tok, "--ipset-exclude=%LISTS%")
			out = append(out, "--ipset-exclude="+filepath.Join(listsDir, fileName))
		case tok == "--lua-desync=quic_upgrade":
			if !hasQuicUpgrade {
				continue
			}
			out = append(out, tok)
		case strings.HasPrefix(tok, "--dpi-desync") && strings.Contains(tok, "=%BIN%"):
			eq := strings.IndexByte(tok, '=')
			fileName := strings.TrimPrefix(tok[eq+1:], "%BIN%")
			out = append(out, tok[:eq+1]+filepath.Join(binDir, fileName))
		default:
			out = append(out, tok)
		}
	}
	return out
}

func buildGooglevideoWSSection(spec StrategySpec) []string {
	youtubeArgs := spec.YoutubeLuaDesyncArgs
	if len(youtubeArgs) == 0 {
		youtubeArgs = spec.LuaDesyncArgs
	}
	if len(youtubeArgs) == 0 {
		youtubeArgs = []string{
			"--payload=tls_client_hello",
			"--lua-desync=multidisorder:pos=1,midsld-1:ip_id=zero",
		}
	}
	out := []string{
		"--name=GooglevideoWS",
		"--filter-tcp=443",
		"--hostlist-domains=googlevideo.com",
		"--import=h",
		"--payload=all",
		"--in-range=-s1",
		"--lua-desync=wssize_first_retry",
		"--lua-desync=wssize_compensate",
		"--in-range=x",
		"--lua-desync=wssize:wsize=1:scale=1",
	}
	return append(out, youtubeArgs...)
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

func filterSafeLuaDesyncArgs(args []string) []string {
	var out []string
	for _, a := range args {
		t := strings.TrimSpace(a)
		if (strings.HasPrefix(t, "--lua-desync=") || strings.HasPrefix(t, "--payload=")) &&
			!strings.ContainsAny(t, " \t\r\n\x00|&;<>`$\"'") {
			out = append(out, t)
		}
	}
	return out
}
