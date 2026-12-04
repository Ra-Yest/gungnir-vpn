//go:build windows

package zapret

import (
	"errors"
	"fmt"
	"net/netip"
	"os"
	"path/filepath"
	"strings"
	"unicode"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
	"google.golang.org/protobuf/proto"
)

// MaxUserListBytes caps lists/list-general-user.txt so ReadZapretUserListResponse
// (which serializes both lines and raw_text) always fits comfortably inside
// rpc.MaxFrameBytes (256 KiB) per C-IPC-WIRE [WIRE-1].
const MaxUserListBytes = 96 * 1024

var (
	// ErrBaseListReadOnly is returned if an operation attempts to modify a read-only
	// Flowseal base list file (C-HYBRID-LISTS [HYB-1]).
	ErrBaseListReadOnly = errors.New("zapret: base Flowseal list files are read-only")
	// ErrInvalidUserListLine is returned when a user list entry violates zero-trust validation.
	ErrInvalidUserListLine = errors.New("zapret: invalid user list entry")
	// ErrUserListTooLarge is returned when a user list exceeds MaxUserListBytes or the IPC frame budget.
	ErrUserListTooLarge = errors.New("zapret: user list exceeds maximum allowed size")

	xrayOnlyListPrefixes = []string{"domain:", "full:", "regexp:", "geosite:"}
)

var writableUserListRelPaths = []string{
	patcher.FlowsealListGeneralUserRelPath,
	patcher.FlowsealListExcludeUserRelPath,
	patcher.FlowsealIPSetExcludeUserRelPath,
}

// ReadUserList reads lists/list-general-user.txt from zapretDir without modifying
// any base Flowseal files. Missing files return an empty slice cleanly.
// Files exceeding MaxUserListBytes or the IPC frame limit return ErrUserListTooLarge.
func ReadUserList(zapretDir string) ([]string, string, error) {
	if strings.TrimSpace(zapretDir) == "" {
		return nil, "", errors.New("zapret: zapret directory is empty")
	}
	target, err := resolveWritableListPath(zapretDir, patcher.FlowsealListGeneralUserRelPath)
	if err != nil {
		return nil, "", err
	}
	info, err := os.Stat(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []string{}, "", nil
		}
		return nil, "", fmt.Errorf("zapret: stat user list: %w", err)
	}
	if info.Size() > MaxUserListBytes {
		return nil, "", fmt.Errorf("%w: file size %d exceeds %d bytes", ErrUserListTooLarge, info.Size(), MaxUserListBytes)
	}
	data, err := os.ReadFile(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return []string{}, "", nil
		}
		return nil, "", fmt.Errorf("zapret: read user list: %w", err)
	}
	if len(data) > MaxUserListBytes {
		return nil, "", fmt.Errorf("%w: file size %d exceeds %d bytes", ErrUserListTooLarge, len(data), MaxUserListBytes)
	}
	raw := strings.ReplaceAll(string(data), "\r\n", "\n")
	raw = strings.TrimSuffix(raw, "\n")
	if raw == "" {
		return []string{}, "", nil
	}
	lines := strings.Split(raw, "\n")
	if frameSize := proto.Size(&enginev1.ReadZapretUserListResponse{Lines: lines, RawText: raw}); uint32(frameSize) > rpc.MaxFrameBytes-1024 {
		return nil, "", fmt.Errorf("%w: serialized response (%d bytes) exceeds IPC frame budget", ErrUserListTooLarge, frameSize)
	}
	return lines, raw, nil
}

// WriteUserList validates lines against zero-trust rules and writes them
// atomically to lists/list-general-user.txt.
func WriteUserList(zapretDir string, lines []string) (uint32, error) {
	if strings.TrimSpace(zapretDir) == "" {
		return 0, errors.New("zapret: zapret directory is empty")
	}
	cleaned, err := ValidateAndSanitizeUserListLines(lines)
	if err != nil {
		return 0, err
	}
	if err := writeWritableListAtomically(zapretDir, patcher.FlowsealListGeneralUserRelPath, cleaned); err != nil {
		return 0, err
	}
	return uint32(len(cleaned)), nil
}

// ValidateAndSanitizeUserListLines enforces zero-trust validation matching ipc.Validator
// while preserving comments, domains (including IDN punycode xn--*), and valid IPv4/IPv6
// addresses/CIDRs, rejecting Xray-only prefixes and oversized payloads.
func ValidateAndSanitizeUserListLines(lines []string) ([]string, error) {
	cleaned := make([]string, 0, len(lines))
	totalBytes := 0
	for i, line := range lines {
		if hasControlRunes(line) {
			return nil, fmt.Errorf("%w: line %d contains control characters", ErrInvalidUserListLine, i+1)
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			totalBytes++
			if totalBytes > MaxUserListBytes {
				return nil, fmt.Errorf("%w: payload exceeds %d bytes", ErrUserListTooLarge, MaxUserListBytes)
			}
			continue
		}
		totalBytes += len(trimmed) + 1
		if totalBytes > MaxUserListBytes {
			return nil, fmt.Errorf("%w: payload exceeds %d bytes", ErrUserListTooLarge, MaxUserListBytes)
		}
		if strings.HasPrefix(trimmed, "#") {
			cleaned = append(cleaned, trimmed)
			continue
		}
		if strings.HasPrefix(trimmed, "-") ||
			strings.Contains(trimmed, " -") || strings.Contains(trimmed, "\t-") ||
			strings.ContainsAny(trimmed, "|&;<>`$\"'") {
			return nil, fmt.Errorf("%w: line %d contains forbidden CLI flags or shell characters", ErrInvalidUserListLine, i+1)
		}
		if strings.Contains(trimmed, "..") || strings.ContainsRune(trimmed, '\\') {
			return nil, fmt.Errorf("%w: line %d contains path traversal", ErrInvalidUserListLine, i+1)
		}
		if strings.ContainsAny(trimmed, " \t") {
			return nil, fmt.Errorf("%w: line %d contains whitespace", ErrInvalidUserListLine, i+1)
		}
		lower := strings.ToLower(trimmed)
		for _, pfx := range xrayOnlyListPrefixes {
			if strings.HasPrefix(lower, pfx) {
				return nil, fmt.Errorf("%w: line %d uses unsupported Xray prefix %q", ErrInvalidUserListLine, i+1, pfx)
			}
		}
		if strings.ContainsRune(trimmed, '/') {
			pfx, err := netip.ParsePrefix(trimmed)
			if err != nil {
				return nil, fmt.Errorf("%w: line %d slash only allowed in valid CIDR: %v", ErrInvalidUserListLine, i+1, err)
			}
			cleaned = append(cleaned, pfx.Masked().String())
			continue
		}
		if norm, ok := patcher.NormalizeFlowsealDomainLine(trimmed); ok {
			cleaned = append(cleaned, norm)
			continue
		}
		if addr, err := netip.ParseAddr(trimmed); err == nil {
			cleaned = append(cleaned, addr.Unmap().String())
			continue
		}
		return nil, fmt.Errorf("%w: line %d is not a valid domain, IP, or CIDR", ErrInvalidUserListLine, i+1)
	}
	return cleaned, nil
}

// WriteHybridExclusions extracts active proxy node IPs/CIDRs, TUN gateway subnet,
// and server SNIs/hostnames via patcher.ExtractHybridExclusions (C-HYBRID-LISTS [HYB-2])
// and writes strictly to lists/ipset-exclude-user.txt and lists/list-exclude-user.txt
// without modifying any base Flowseal files ([HYB-1]).
func WriteHybridExclusions(zapretDir string, rawConfig []byte, tunGatewayCIDR string) (ipExclusions []string, domainExclusions []string, err error) {
	if strings.TrimSpace(zapretDir) == "" {
		return nil, nil, errors.New("zapret: zapret directory is empty")
	}
	if strings.TrimSpace(tunGatewayCIDR) == "" {
		tunGatewayCIDR = patcher.DefaultTunGateway
	}

	if len(rawConfig) > 0 {
		ipExclusions, domainExclusions, err = patcher.ExtractHybridExclusions(rawConfig, tunGatewayCIDR)
		if err != nil {
			return nil, nil, fmt.Errorf("zapret: extract hybrid exclusions: %w", err)
		}
	} else {
		ipExclusions = patcher.FilterFlowsealIPSetLines([]string{tunGatewayCIDR})
		domainExclusions = nil
	}

	if err := writeWritableListAtomically(zapretDir, patcher.FlowsealIPSetExcludeUserRelPath, ipExclusions); err != nil {
		return nil, nil, err
	}
	if err := writeWritableListAtomically(zapretDir, patcher.FlowsealListExcludeUserRelPath, domainExclusions); err != nil {
		return nil, nil, err
	}
	return ipExclusions, domainExclusions, nil
}

// ExtractTunGatewayCIDR reads tun.settings.gateway from a patched Xray config map,
// falling back to patcher.DefaultTunGateway when unavailable.
func ExtractTunGatewayCIDR(cfg map[string]any) string {
	if cfg == nil {
		return patcher.DefaultTunGateway
	}
	inbounds, _ := cfg["inbounds"].([]any)
	for _, item := range inbounds {
		inb, ok := item.(map[string]any)
		if !ok {
			continue
		}
		tag, _ := inb["tag"].(string)
		proto, _ := inb["protocol"].(string)
		if strings.EqualFold(tag, patcher.DefaultTunTag) || strings.EqualFold(proto, "tun") {
			if settings, ok := inb["settings"].(map[string]any); ok {
				switch v := settings["gateway"].(type) {
				case string:
					if s := strings.TrimSpace(v); s != "" {
						return s
					}
				case []string:
					for _, item := range v {
						if s := strings.TrimSpace(item); s != "" {
							return s
						}
					}
				case []any:
					for _, item := range v {
						if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
							return strings.TrimSpace(s)
						}
					}
				}
			}
		}
	}
	return patcher.DefaultTunGateway
}

// preserveUserLists copies all existing lists/*-user.txt files from srcRoot to dstRoot.
func preserveUserLists(srcRoot, dstRoot string) error {
	if strings.TrimSpace(srcRoot) == "" || strings.TrimSpace(dstRoot) == "" {
		return nil
	}
	srcListsDir := filepath.Join(srcRoot, "lists")
	entries, err := os.ReadDir(srcListsDir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return fmt.Errorf("zapret: read existing lists dir: %w", err)
	}

	seen := make(map[string]struct{}, len(writableUserListRelPaths))
	for _, rel := range writableUserListRelPaths {
		name := filepath.Base(filepath.FromSlash(rel))
		seen[strings.ToLower(name)] = struct{}{}
	}
	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		name := ent.Name()
		lower := strings.ToLower(name)
		if strings.HasSuffix(lower, "-user.txt") {
			seen[lower] = struct{}{}
		}
	}

	dstListsDir := filepath.Join(dstRoot, "lists")
	if err := os.MkdirAll(dstListsDir, 0o755); err != nil {
		return fmt.Errorf("zapret: create staging lists dir: %w", err)
	}

	for _, ent := range entries {
		if ent.IsDir() {
			continue
		}
		lower := strings.ToLower(ent.Name())
		if _, keep := seen[lower]; !keep {
			continue
		}
		srcFile := filepath.Join(srcListsDir, ent.Name())
		data, err := os.ReadFile(srcFile)
		if err != nil {
			return fmt.Errorf("zapret: read user list %s: %w", ent.Name(), err)
		}
		dstFile := filepath.Join(dstListsDir, ent.Name())
		if err := atomicWriteBytes(dstFile, data, 0o644); err != nil {
			return fmt.Errorf("zapret: preserve user list %s: %w", ent.Name(), err)
		}
	}
	return nil
}

// ensureWritableUserListsExist creates empty lists/*-user.txt files if missing
// without altering any existing user or base Flowseal list files.
func ensureWritableUserListsExist(zapretDir string) error {
	if strings.TrimSpace(zapretDir) == "" {
		return nil
	}
	for _, rel := range writableUserListRelPaths {
		target, err := resolveWritableListPath(zapretDir, rel)
		if err != nil {
			return err
		}
		if _, err := os.Stat(target); err == nil {
			continue
		} else if !errors.Is(err, os.ErrNotExist) {
			return fmt.Errorf("zapret: stat user list %s: %w", rel, err)
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return fmt.Errorf("zapret: create lists dir: %w", err)
		}
		if err := atomicWriteBytes(target, nil, 0o644); err != nil {
			return fmt.Errorf("zapret: create empty user list %s: %w", rel, err)
		}
	}
	return nil
}

func resolveWritableListPath(zapretDir, relPath string) (string, error) {
	if patcher.IsBaseFlowsealList(relPath) || !patcher.IsWritableFlowsealList(relPath) {
		return "", fmt.Errorf("%w: %s", ErrBaseListReadOnly, relPath)
	}
	norm := patcher.NormalizeFlowsealRelPath(relPath)
	return filepath.Join(zapretDir, filepath.FromSlash(norm)), nil
}

func writeWritableListAtomically(zapretDir, relPath string, lines []string) error {
	target, err := resolveWritableListPath(zapretDir, relPath)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return fmt.Errorf("zapret: create lists dir: %w", err)
	}
	var content string
	if len(lines) > 0 {
		content = strings.Join(lines, "\n") + "\n"
	}
	return atomicWriteBytes(target, []byte(content), 0o644)
}

func atomicWriteBytes(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func hasControlRunes(s string) bool {
	for _, r := range s {
		if r == 0 || unicode.IsControl(r) {
			return true
		}
	}
	return false
}
