//go:build windows

package zapret

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
)

const maxBatFileBytes = 256 * 1024

var (
	batSafeIDCharsRegex      = regexp.MustCompile(`[^a-z0-9]+`)
	batPortsOrFilterRegex    = regexp.MustCompile(`^[0-9,-]+(?:,%GameFilter(?:TCP|UDP)?%)*$|^%GameFilter(?:TCP|UDP)?%$`)
	batBlobFlagRegex         = regexp.MustCompile(`^--blob=[a-zA-Z0-9_-]+:0x[0-9a-fA-F]+$`)
	batIPCacheFlagRegex      = regexp.MustCompile(`^--ipcache-(?:hostname|lifetime)=[0-9]+$`)
	batSafeLuaFileRegex      = regexp.MustCompile(`^[a-zA-Z0-9._-]+\.lua$`)
	batSafeListFileRegex     = regexp.MustCompile(`^[a-zA-Z0-9._-]+\.txt$`)
	batSafeBinFileRegex      = regexp.MustCompile(`^[a-zA-Z0-9._-]+\.bin$`)
	batSafeLuaRepInitRegex   = regexp.MustCompile(`^--lua-init=[a-zA-Z_][a-zA-Z0-9_]*=string\.rep\(string\.char\([0-9]{1,3}\),[0-9]{1,5}\)$`)
	batTemplateOrImportRegex = regexp.MustCompile(`^--(?:template|import)=[a-zA-Z0-9_-]{1,16}$`)
	batSectionNameRegex      = regexp.MustCompile(`^--name=[a-zA-Z0-9 _.-]{1,64}$`)
	batFilterL7Regex         = regexp.MustCompile(`^--filter-l7=[a-zA-Z0-9_,-]+$`)
	batDomainsRegex          = regexp.MustCompile(`^--hostlist(?:-exclude)?-domains=[a-zA-Z0-9.,_-]+$`)
	batRangeRegex            = regexp.MustCompile(`^--(?:out|in)-range=[a-zA-Z0-9,+-]+$`)
	batPayloadRegex          = regexp.MustCompile(`^--payload=[a-zA-Z0-9_,.-]+$`)
	batLuaDesyncRegex        = regexp.MustCompile(`^--lua-desync=[a-zA-Z0-9_,.:=+-]+$`)
	batDpiDesyncValRegex     = regexp.MustCompile(`^[a-zA-Z0-9_,.:=+-]+$`)
	batDpiDesyncKeyRegex     = regexp.MustCompile(`^--dpi-desync(?:-[a-z0-9-]+)?$`)
	batLocalVersionRegex     = regexp.MustCompile(`(?i)^\s*set\s+"?LOCAL_VERSION=([a-zA-Z0-9._-]+)"?\s*$`)
	batWinwsExeRegex         = regexp.MustCompile(`(?i)(?:^|[\s"\\/%])(winws(2)?\.exe)\b`)
)

// StrategySection represents one --new-delimited section parsed from a Flowseal .bat file.
type StrategySection struct {
	Name            string
	Tokens          []string
	IsGameFilter    bool
	HasIPSetAll     bool
	IsGoogleList    bool
	IsOnlyGoogle    bool
	IsGooglevideo   bool
	IsDiscordMedia  bool
	IsYoutubeLookup bool
}

// DiscoverStrategyBats scans zapretDir for general*.bat files (read-only, non-recursive,
// skipping symlinks and service*.bat) and parses them as data into validated StrategySpecs.
// When a Zapret binary exists in zapretDir (with bin/winws2.exe prioritized over bin/winws.exe),
// only profiles matching that binary are returned.
func DiscoverStrategyBats(zapretDir string) ([]StrategySpec, error) {
	return discoverStrategyBats(zapretDir, "")
}

func discoverStrategyBats(zapretDir, overrideExePath string) ([]StrategySpec, error) {
	dir := strings.TrimSpace(zapretDir)
	if dir == "" {
		return nil, nil
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("zapret: read dir %s: %w", dir, err)
	}

	var batNames []string
	for _, ent := range entries {
		if ent.IsDir() || ent.Type()&os.ModeSymlink != 0 {
			continue
		}
		name := ent.Name()
		lower := strings.ToLower(name)
		if strings.HasPrefix(lower, "general") && strings.HasSuffix(lower, ".bat") {
			batNames = append(batNames, name)
		}
	}
	if len(batNames) == 0 {
		return nil, nil
	}

	sort.Slice(batNames, func(i, j int) bool {
		return compareBatNamesNatural(batNames[i], batNames[j])
	})

	_, useV2, knownBin := resolveWinwsExecutable(dir, overrideExePath)

	specs := make([]StrategySpec, 0, len(batNames))
	seenIDs := make(map[string]struct{}, len(batNames))
	for _, name := range batNames {
		fullPath := filepath.Join(dir, name)
		info, statErr := os.Lstat(fullPath)
		if statErr != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Size() > maxBatFileBytes {
			continue
		}
		data, rErr := os.ReadFile(fullPath)
		if rErr != nil {
			continue
		}
		spec, ok := parseFlowsealBat(name, data)
		if !ok {
			continue
		}
		if knownBin && spec.IsV2 != useV2 {
			continue
		}
		if _, dup := seenIDs[spec.ID]; dup {
			continue
		}
		seenIDs[spec.ID] = struct{}{}
		specs = append(specs, spec)
	}
	return specs, nil
}

func parseFlowsealBat(fileName string, content []byte) (StrategySpec, bool) {
	stem := fileName[:len(fileName)-len(".bat")]
	id := strategyIDFromBatStem(stem)
	if !isSafeStrategyID(id) {
		return StrategySpec{}, false
	}
	displayName := displayNameFromBatStem(stem)

	text := strings.ReplaceAll(string(content), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	lines := strings.Split(text, "\n")

	notRecommended := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		upper := strings.ToUpper(trimmed)
		if strings.HasPrefix(trimmed, "::") || strings.HasPrefix(upper, "REM ") {
			if strings.Contains(upper, "NOT RECOMMENDED") {
				notRecommended = true
			}
			continue
		}
		if strings.HasPrefix(upper, "START ") || strings.Contains(strings.ToLower(trimmed), "winws2.exe") || strings.Contains(strings.ToLower(trimmed), "winws.exe") {
			break
		}
	}

	isV2, cmdTail, ok := extractWinwsCommandTail(lines)
	if !ok {
		return StrategySpec{}, false
	}
	tokens, ok := tokenizeBatchArgs(cmdTail)
	if !ok || len(tokens) == 0 {
		return StrategySpec{}, false
	}

	spec := StrategySpec{
		ID:            id,
		DisplayName:   displayName,
		Description:   describeBatStrategy(id, displayName, notRecommended),
		Recommended:   id == DefaultStrategyID,
		SourceFile:    fileName,
		IsV2:          isV2,
		ParsedFromBat: true,
	}

	if !populateAndValidateBatTokens(&spec, tokens) {
		return StrategySpec{}, false
	}
	return spec, true
}

func extractWinwsCommandTail(lines []string) (isV2 bool, tail string, ok bool) {
	var parts []string
	capturing := false

	for _, rawLine := range lines {
		trimmed := strings.TrimSpace(rawLine)
		if !capturing {
			if trimmed == "" || strings.HasPrefix(trimmed, "::") {
				continue
			}
			upper := strings.ToUpper(trimmed)
			if strings.HasPrefix(upper, "REM ") || strings.HasPrefix(upper, "@ECHO") ||
				strings.HasPrefix(upper, "CHCP ") || strings.HasPrefix(upper, "CALL ") ||
				strings.HasPrefix(upper, "CD ") || strings.HasPrefix(upper, "SET ") ||
				strings.HasPrefix(upper, "ECHO") {
				continue
			}

			loc := batWinwsExeRegex.FindStringSubmatchIndex(trimmed)
			if loc == nil {
				continue
			}
			isV2 = loc[4] >= 0

			after := trimmed[loc[3]:]
			if strings.HasPrefix(after, `"`) {
				after = after[1:]
			}
			// Must be at start of arguments (space/tab or end of line).
			if after != "" && after[0] != ' ' && after[0] != '\t' && after[0] != '^' {
				return false, "", false
			}
			capturing = true
			trimmed = strings.TrimSpace(after)
			if trimmed == "" {
				continue
			}
		}

		if trimmed == "" {
			continue
		}
		if strings.HasPrefix(trimmed, "::") || strings.HasPrefix(strings.ToUpper(trimmed), "REM ") {
			return false, "", false
		}

		cont := strings.HasSuffix(trimmed, "^")
		if cont {
			trimmed = strings.TrimSpace(trimmed[:len(trimmed)-1])
		}
		if trimmed != "" {
			parts = append(parts, trimmed)
		}
		if !cont {
			return isV2, strings.Join(parts, " "), len(parts) > 0
		}
	}

	// If file ended cleanly after a continuation line with collected args, accept it.
	if capturing && len(parts) > 0 {
		return isV2, strings.Join(parts, " "), true
	}
	return false, "", false
}

func tokenizeBatchArgs(raw string) ([]string, bool) {
	var tokens []string
	var cur strings.Builder
	inToken := false
	inQuote := false

	for i := 0; i < len(raw); i++ {
		ch := raw[i]
		if ch == 0 || ch == '\r' || ch == '\n' {
			return nil, false
		}
		if ch == '"' {
			inQuote = !inQuote
			inToken = true
			continue
		}
		if !inQuote && (ch == ' ' || ch == '\t') {
			if inToken {
				tokens = append(tokens, cur.String())
				cur.Reset()
				inToken = false
			}
			continue
		}
		// Zero-trust: reject any shell metacharacters, command separators, or traversal.
		if strings.ContainsRune("&;<>|`$'", rune(ch)) {
			return nil, false
		}
		cur.WriteByte(ch)
		inToken = true
	}
	if inQuote {
		return nil, false
	}
	if inToken {
		tokens = append(tokens, cur.String())
	}
	return tokens, len(tokens) > 0
}

func populateAndValidateBatTokens(spec *StrategySpec, tokens []string) bool {
	// Split tokens by "--new".
	var blocks [][]string
	var cur []string
	for _, tok := range tokens {
		if tok == "--new" {
			blocks = append(blocks, cur)
			cur = nil
			continue
		}
		cur = append(cur, tok)
	}
	if len(cur) > 0 {
		blocks = append(blocks, cur)
	}
	if len(blocks) == 0 {
		return false
	}

	for bIdx, block := range blocks {
		if len(block) == 0 {
			continue
		}
		if bIdx == 0 && !blockStartsWithSectionOrTemplate(block) {
			// Global arguments block; block[0] contains globals followed either by
			// --template=... (v2) or directly by the first traffic section --filter-* (v1).
			globalPart, restPart := splitGlobalsAndInlineSection(block)
			for _, tok := range globalPart {
				if tok == "%YoutubeWSOptions%" {
					spec.HasYoutubeWSPlaceholders = true
					continue
				}
				if !isValidGlobalBatToken(tok, spec.IsV2) {
					return false
				}
				spec.GlobalArgs = append(spec.GlobalArgs, tok)
			}
			if len(restPart) > 0 {
				normRest, ok := validateSectionTokens(restPart, spec.IsV2)
				if !ok {
					return false
				}
				if strings.HasPrefix(normRest[0], "--template=") {
					spec.Templates = append(spec.Templates, normRest)
				} else {
					sec := classifyStrategySection(normRest)
					spec.Sections = append(spec.Sections, sec)
					collectLegacyArgsFromSection(spec, sec)
				}
			}
			continue
		}

		// Subsequent blocks (or first block if it starts with --template= or --name=):
		// Strip leading %YoutubeWSProfile% placeholder if present.
		var filtered []string
		for _, tok := range block {
			if tok == "%YoutubeWSProfile%" {
				spec.HasYoutubeWSPlaceholders = true
				continue
			}
			filtered = append(filtered, tok)
		}
		if len(filtered) == 0 {
			continue
		}
		if strings.HasPrefix(filtered[0], "--template=") {
			normTpl, ok := validateSectionTokens(filtered, spec.IsV2)
			if !ok {
				return false
			}
			spec.Templates = append(spec.Templates, normTpl)
			continue
		}

		normTokens, ok := validateSectionTokens(filtered, spec.IsV2)
		if !ok {
			return false
		}
		sec := classifyStrategySection(normTokens)
		spec.Sections = append(spec.Sections, sec)
		collectLegacyArgsFromSection(spec, sec)
	}

	return len(spec.Sections) > 0
}

func blockStartsWithSectionOrTemplate(block []string) bool {
	for _, tok := range block {
		if tok == "%YoutubeWSProfile%" {
			continue
		}
		return isSectionOrTemplateStart(tok)
	}
	return false
}

func splitGlobalsAndInlineSection(block []string) (globals []string, rest []string) {
	for i, tok := range block {
		if isSectionOrTemplateStart(tok) {
			return block[:i], block[i:]
		}
	}
	return block, nil
}

func isSectionOrTemplateStart(tok string) bool {
	return strings.HasPrefix(tok, "--template=") ||
		strings.HasPrefix(tok, "--name=") ||
		strings.HasPrefix(tok, "--filter-tcp=") ||
		strings.HasPrefix(tok, "--filter-udp=") ||
		strings.HasPrefix(tok, "--filter-l7=")
}

func isValidGlobalBatToken(tok string, isV2 bool) bool {
	if strings.Contains(tok, "..") {
		return false
	}
	if isV2 {
		if strings.HasPrefix(tok, "--wf-tcp-out=") || strings.HasPrefix(tok, "--wf-udp-out=") {
			val := tok[strings.IndexByte(tok, '=')+1:]
			return batPortsOrFilterRegex.MatchString(val)
		}
		if batBlobFlagRegex.MatchString(tok) || batIPCacheFlagRegex.MatchString(tok) {
			return true
		}
		if strings.HasPrefix(tok, "--lua-init=@") {
			_, ok := normalizeSafeRelToken(tok[len("--lua-init=@"):], "%LUA%", "lua/", batSafeLuaFileRegex)
			return ok
		}
		return batSafeLuaRepInitRegex.MatchString(tok)
	}

	// Flowseal v1 globals
	if strings.HasPrefix(tok, "--wf-tcp=") || strings.HasPrefix(tok, "--wf-udp=") {
		val := tok[strings.IndexByte(tok, '=')+1:]
		return batPortsOrFilterRegex.MatchString(val)
	}
	return false
}

func validateSectionTokens(tokens []string, isV2 bool) ([]string, bool) {
	if len(tokens) == 0 {
		return nil, false
	}
	out := make([]string, 0, len(tokens))
	for _, tok := range tokens {
		if strings.Contains(tok, "..") || strings.ContainsRune(tok, '\\') {
			return nil, false
		}
		switch {
		case batTemplateOrImportRegex.MatchString(tok):
			out = append(out, tok)
		case batSectionNameRegex.MatchString(tok):
			out = append(out, tok)
		case strings.HasPrefix(tok, "--filter-tcp=") || strings.HasPrefix(tok, "--filter-udp="):
			val := tok[strings.IndexByte(tok, '=')+1:]
			if !batPortsOrFilterRegex.MatchString(val) {
				return nil, false
			}
			out = append(out, tok)
		case batFilterL7Regex.MatchString(tok):
			out = append(out, tok)
		case batDomainsRegex.MatchString(tok):
			out = append(out, tok)
		case batRangeRegex.MatchString(tok):
			out = append(out, tok)
		case batPayloadRegex.MatchString(tok):
			out = append(out, tok)
		case strings.HasPrefix(tok, "--hostlist="):
			name, ok := normalizeSafeRelToken(tok[len("--hostlist="):], "%LISTS%", "lists/", batSafeListFileRegex)
			if !ok {
				return nil, false
			}
			out = append(out, "--hostlist=%LISTS%"+name)
		case strings.HasPrefix(tok, "--hostlist-exclude="):
			name, ok := normalizeSafeRelToken(tok[len("--hostlist-exclude="):], "%LISTS%", "lists/", batSafeListFileRegex)
			if !ok {
				return nil, false
			}
			out = append(out, "--hostlist-exclude=%LISTS%"+name)
		case strings.HasPrefix(tok, "--ipset="):
			name, ok := normalizeSafeRelToken(tok[len("--ipset="):], "%LISTS%", "lists/", batSafeListFileRegex)
			if !ok {
				return nil, false
			}
			out = append(out, "--ipset=%LISTS%"+name)
		case strings.HasPrefix(tok, "--ipset-exclude="):
			name, ok := normalizeSafeRelToken(tok[len("--ipset-exclude="):], "%LISTS%", "lists/", batSafeListFileRegex)
			if !ok {
				return nil, false
			}
			out = append(out, "--ipset-exclude=%LISTS%"+name)
		case isV2 && batLuaDesyncRegex.MatchString(tok):
			out = append(out, tok)
		case !isV2 && strings.HasPrefix(tok, "--dpi-desync"):
			eq := strings.IndexByte(tok, '=')
			if eq <= 0 {
				return nil, false
			}
			key := tok[:eq]
			val := tok[eq+1:]
			if !batDpiDesyncKeyRegex.MatchString(key) {
				return nil, false
			}
			if strings.HasPrefix(val, "%BIN%") || strings.HasPrefix(val, "bin/") {
				binFile, ok := normalizeSafeRelToken(val, "%BIN%", "bin/", batSafeBinFileRegex)
				if !ok {
					return nil, false
				}
				out = append(out, key+"=%BIN%"+binFile)
			} else if batDpiDesyncValRegex.MatchString(val) {
				out = append(out, tok)
			} else {
				return nil, false
			}
		default:
			return nil, false
		}
	}
	return out, true
}

func normalizeSafeRelToken(raw, varPrefix, dirPrefix string, fileRegex *regexp.Regexp) (string, bool) {
	if strings.Contains(raw, "..") || strings.ContainsAny(raw, `\/:`) {
		// Allow only forward-slash dirPrefix like "lists/foo.txt" or "%LISTS%foo.txt".
		if strings.HasPrefix(strings.ToLower(raw), dirPrefix) {
			rest := raw[len(dirPrefix):]
			if !strings.ContainsAny(rest, `/\:%`) && fileRegex.MatchString(rest) {
				return rest, true
			}
		}
		return "", false
	}
	if strings.HasPrefix(strings.ToUpper(raw), strings.ToUpper(varPrefix)) {
		rest := raw[len(varPrefix):]
		if !strings.ContainsAny(rest, `/\:%`) && fileRegex.MatchString(rest) {
			return rest, true
		}
		return "", false
	}
	return "", false
}

func classifyStrategySection(tokens []string) StrategySection {
	sec := StrategySection{Tokens: tokens}
	var hostlistCount int
	var ipsetCount int
	for _, tok := range tokens {
		switch {
		case strings.HasPrefix(tok, "--name="):
			sec.Name = tok[len("--name="):]
		case strings.Contains(tok, "%GameFilter"):
			sec.IsGameFilter = true
		case tok == "--ipset=%LISTS%ipset-all.txt":
			sec.HasIPSetAll = true
			ipsetCount++
		case strings.HasPrefix(tok, "--ipset="):
			ipsetCount++
		case tok == "--hostlist=%LISTS%list-google.txt":
			sec.IsGoogleList = true
			hostlistCount++
		case strings.HasPrefix(tok, "--hostlist="):
			hostlistCount++
		case tok == "--hostlist-domains=googlevideo.com":
			sec.IsGooglevideo = true
		case tok == "--hostlist-domains=discord.media":
			sec.IsDiscordMedia = true
		}
	}
	sec.IsOnlyGoogle = sec.IsGoogleList && hostlistCount == 1 && ipsetCount == 0
	sec.IsYoutubeLookup = sec.IsOnlyGoogle || strings.EqualFold(sec.Name, "Youtube")
	return sec
}

func collectLegacyArgsFromSection(spec *StrategySpec, sec StrategySection) {
	if !spec.IsV2 {
		if len(spec.DesyncArgs) == 0 && !sec.IsGameFilter && !sec.IsGoogleList {
			for _, tok := range sec.Tokens {
				if strings.HasPrefix(tok, "--dpi-desync") {
					spec.DesyncArgs = append(spec.DesyncArgs, tok)
				}
			}
		}
		return
	}

	var actions []string
	for _, tok := range sec.Tokens {
		if strings.HasPrefix(tok, "--payload=") || strings.HasPrefix(tok, "--lua-desync=") {
			actions = append(actions, tok)
		}
	}
	if len(actions) == 0 {
		return
	}
	switch {
	case sec.IsGooglevideo:
		spec.GooglevideoLuaDesyncArgs = actions
	case sec.IsYoutubeLookup:
		spec.YoutubeLuaDesyncArgs = actions
	case sec.IsDiscordMedia:
		spec.DiscordMediaLuaDesyncArgs = actions
	case strings.EqualFold(sec.Name, "Domain Quic"):
		spec.QuicLuaDesyncArgs = actions
	case strings.EqualFold(sec.Name, "Domain TLS"):
		spec.LuaDesyncArgs = actions
	}
}

func strategyIDFromBatStem(stem string) string {
	lower := strings.ToLower(strings.TrimSpace(stem))
	slug := batSafeIDCharsRegex.ReplaceAllString(lower, "-")
	slug = strings.Trim(slug, "-")
	if len(slug) > 64 {
		slug = strings.TrimRight(slug[:64], "-")
	}
	return slug
}

func displayNameFromBatStem(stem string) string {
	trimmed := strings.TrimSpace(stem)
	if strings.EqualFold(trimmed, "general") {
		return "General"
	}
	lower := strings.ToLower(trimmed)
	if strings.HasPrefix(lower, "general (") && strings.HasSuffix(trimmed, ")") {
		inner := strings.TrimSpace(trimmed[len("general (") : len(trimmed)-1])
		if inner != "" {
			return inner
		}
	}
	return trimmed
}

func describeBatStrategy(id, displayName string, notRecommended bool) string {
	switch id {
	case "general":
		return "Базовая стратегия Flowseal для обхода DPI"
	case "general-alt":
		return "Сбалансированная стратегия для большинства провайдеров"
	default:
		if notRecommended {
			return fmt.Sprintf("Профиль Flowseal %s (экспериментальный / не рекомендуется по умолчанию)", displayName)
		}
		return fmt.Sprintf("Профиль Flowseal %s", displayName)
	}
}

func compareBatNamesNatural(a, b string) bool {
	sa := strings.TrimSuffix(a, filepath.Ext(a))
	sb := strings.TrimSuffix(b, filepath.Ext(b))
	ka := normalizeBatSortKey(sa)
	kb := normalizeBatSortKey(sb)
	return naturalLess(ka, kb)
}

func normalizeBatSortKey(stem string) string {
	lower := strings.ToLower(strings.TrimSpace(stem))
	if lower == "general" {
		return ""
	}
	if strings.HasPrefix(lower, "general (") && strings.HasSuffix(lower, ")") {
		return strings.TrimSpace(lower[len("general (") : len(lower)-1])
	}
	return lower
}

func naturalLess(a, b string) bool {
	ia, ib := 0, 0
	for ia < len(a) && ib < len(b) {
		ca, cb := a[ia], b[ib]
		da := ca >= '0' && ca <= '9'
		db := cb >= '0' && cb <= '9'
		if da && db {
			ja := ia
			for ja < len(a) && a[ja] >= '0' && a[ja] <= '9' {
				ja++
			}
			jb := ib
			for jb < len(b) && b[jb] >= '0' && b[jb] <= '9' {
				jb++
			}
			na, _ := strconv.Atoi(a[ia:ja])
			nb, _ := strconv.Atoi(b[ib:jb])
			if na != nb {
				return na < nb
			}
			if ja-ia != jb-ib {
				return (ja - ia) < (jb - ib)
			}
			ia, ib = ja, jb
			continue
		}
		if ca != cb {
			return ca < cb
		}
		ia++
		ib++
	}
	return len(a) < len(b)
}

func readLocalVersionFromServiceBat(zapretDir string) string {
	dir := strings.TrimSpace(zapretDir)
	if dir == "" {
		return ""
	}
	p := filepath.Join(dir, "service.bat")
	info, err := os.Lstat(p)
	if err != nil || info.IsDir() || info.Mode()&os.ModeSymlink != 0 || info.Size() > maxBatFileBytes {
		return ""
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return ""
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	for _, line := range strings.Split(text, "\n") {
		if m := batLocalVersionRegex.FindStringSubmatch(line); len(m) == 2 {
			return strings.TrimSpace(m[1])
		}
	}
	return ""
}

func computeZapretDirSignature(zapretDir string) string {
	dir := strings.TrimSpace(zapretDir)
	if dir == "" {
		return "empty"
	}
	h := sha256.New()
	for _, binRel := range []string{WinwsRelPath, Winws2RelPath} {
		p := filepath.Join(dir, filepath.FromSlash(binRel))
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			_, _ = fmt.Fprintf(h, "bin:%s:%d:%d\n", binRel, info.Size(), info.ModTime().UnixNano())
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		_, _ = fmt.Fprintf(h, "err:%v\n", errors.Is(err, os.ErrNotExist))
		return hex.EncodeToString(h.Sum(nil))
	}
	var names []string
	byName := make(map[string]os.DirEntry)
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		lower := strings.ToLower(ent.Name())
		if (strings.HasPrefix(lower, "general") && strings.HasSuffix(lower, ".bat")) ||
			lower == ManifestFileName ||
			lower == "service.bat" {
			names = append(names, ent.Name())
			byName[ent.Name()] = ent
		}
	}
	sort.Strings(names)
	for _, name := range names {
		p := filepath.Join(dir, name)
		info, iErr := byName[name].Info()
		if iErr != nil {
			_, _ = fmt.Fprintf(h, "file:%s:err\n", name)
			continue
		}
		_, _ = fmt.Fprintf(h, "file:%s:%d:%d", name, info.Size(), info.ModTime().UnixNano())
		if info.Size() <= maxBatFileBytes {
			if data, rErr := os.ReadFile(p); rErr == nil {
				sum := sha256.Sum256(data)
				_, _ = fmt.Fprintf(h, ":%x", sum)
			}
		}
		_, _ = fmt.Fprintln(h)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func ensureWritableListExclusionsInBlock(tokens []string, zapretDir string) []string {
	var hasGeneral, hasGeneralUser bool
	var hasListExcl, hasListExclUser bool
	var hasIPSetExcl, hasIPSetExclUser bool
	for _, t := range tokens {
		switch {
		case strings.Contains(t, patcher.FlowsealListGeneralRelPath) || strings.HasSuffix(t, "list-general.txt"):
			hasGeneral = true
		case strings.Contains(t, patcher.FlowsealListGeneralUserRelPath) || strings.HasSuffix(t, "list-general-user.txt"):
			hasGeneralUser = true
		case strings.Contains(t, patcher.FlowsealListExcludeRelPath) || strings.HasSuffix(t, "list-exclude.txt"):
			hasListExcl = true
		case strings.Contains(t, patcher.FlowsealListExcludeUserRelPath) || strings.HasSuffix(t, "list-exclude-user.txt"):
			hasListExclUser = true
		case strings.Contains(t, patcher.FlowsealIPSetExcludeRelPath) || strings.HasSuffix(t, "ipset-exclude.txt"):
			hasIPSetExcl = true
		case strings.Contains(t, patcher.FlowsealIPSetExcludeUserRelPath) || strings.HasSuffix(t, "ipset-exclude-user.txt"):
			hasIPSetExclUser = true
		}
	}

	out := make([]string, 0, len(tokens)+3)
	out = append(out, tokens...)
	if hasGeneral && !hasGeneralUser {
		out = append(out, "--hostlist="+filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealListGeneralUserRelPath)))
	}
	if hasListExcl && !hasListExclUser {
		out = append(out, "--hostlist-exclude="+filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealListExcludeUserRelPath)))
	}
	if hasIPSetExcl && !hasIPSetExclUser {
		out = append(out, "--ipset-exclude="+filepath.Join(zapretDir, filepath.FromSlash(patcher.FlowsealIPSetExcludeUserRelPath)))
	}
	return out
}
