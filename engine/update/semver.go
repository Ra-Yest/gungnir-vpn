// Package update implements GitHub Releases version checking, semver comparison,
// downgrade rejection, and SHA-256 verified installer download per TDD v3.5 ADR-007.
package update

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

var (
	// ErrInvalidSemver indicates a version string is not valid Semantic Versioning 2.0.0.
	ErrInvalidSemver = errors.New("update: invalid semantic version")
	// ErrDowngradeVersion indicates a candidate release is older than the installed version.
	ErrDowngradeVersion = errors.New("update: downgrade version rejected")
	// ErrAlreadyUpToDate indicates a candidate release matches the installed version.
	ErrAlreadyUpToDate = errors.New("update: already running latest version")
)

// Semver represents a parsed Semantic Versioning 2.0.0 version.
type Semver struct {
	Major      int
	Minor      int
	Patch      int
	PreRelease string
	Build      string
}

// ParseSemver parses a version string such as "1.0.0", "v1.2.3", or "v1.2.3-beta.1+build.4".
func ParseSemver(raw string) (Semver, error) {
	s := strings.TrimSpace(raw)
	if s == "" {
		return Semver{}, fmt.Errorf("%w: empty version", ErrInvalidSemver)
	}
	if strings.HasPrefix(s, "v") || strings.HasPrefix(s, "V") {
		s = s[1:]
	}
	if s == "" {
		return Semver{}, fmt.Errorf("%w: %q", ErrInvalidSemver, raw)
	}

	var build string
	if idx := strings.IndexByte(s, '+'); idx >= 0 {
		build = s[idx+1:]
		if build == "" {
			return Semver{}, fmt.Errorf("%w: empty build metadata in %q", ErrInvalidSemver, raw)
		}
		s = s[:idx]
	}

	var pre string
	if idx := strings.IndexByte(s, '-'); idx >= 0 {
		pre = s[idx+1:]
		if pre == "" {
			return Semver{}, fmt.Errorf("%w: empty pre-release in %q", ErrInvalidSemver, raw)
		}
		s = s[:idx]
	}

	parts := strings.Split(s, ".")
	if len(parts) != 3 {
		return Semver{}, fmt.Errorf("%w: expected MAJOR.MINOR.PATCH in %q", ErrInvalidSemver, raw)
	}

	major, err := parseCoreNumber(parts[0])
	if err != nil {
		return Semver{}, fmt.Errorf("%w: invalid major in %q: %v", ErrInvalidSemver, raw, err)
	}
	minor, err := parseCoreNumber(parts[1])
	if err != nil {
		return Semver{}, fmt.Errorf("%w: invalid minor in %q: %v", ErrInvalidSemver, raw, err)
	}
	patch, err := parseCoreNumber(parts[2])
	if err != nil {
		return Semver{}, fmt.Errorf("%w: invalid patch in %q: %v", ErrInvalidSemver, raw, err)
	}

	if pre != "" {
		if err := validatePreRelease(pre); err != nil {
			return Semver{}, fmt.Errorf("%w: invalid pre-release in %q: %v", ErrInvalidSemver, raw, err)
		}
	}
	if build != "" {
		if err := validateBuildMeta(build); err != nil {
			return Semver{}, fmt.Errorf("%w: invalid build metadata in %q: %v", ErrInvalidSemver, raw, err)
		}
	}

	return Semver{
		Major:      major,
		Minor:      minor,
		Patch:      patch,
		PreRelease: pre,
		Build:      build,
	}, nil
}

// String returns the canonical semver string without leading 'v' or build metadata.
func (v Semver) String() string {
	base := fmt.Sprintf("%d.%d.%d", v.Major, v.Minor, v.Patch)
	if v.PreRelease != "" {
		return base + "-" + v.PreRelease
	}
	return base
}

// CompareSemver compares two parsed Semver values per SemVer 2.0.0 precedence rules.
// Returns -1 if a < b, 0 if a == b, and +1 if a > b.
func CompareSemver(a, b Semver) int {
	if a.Major != b.Major {
		return cmpInt(a.Major, b.Major)
	}
	if a.Minor != b.Minor {
		return cmpInt(a.Minor, b.Minor)
	}
	if a.Patch != b.Patch {
		return cmpInt(a.Patch, b.Patch)
	}
	if a.PreRelease == b.PreRelease {
		return 0
	}
	if a.PreRelease == "" {
		return 1
	}
	if b.PreRelease == "" {
		return -1
	}
	return comparePreRelease(a.PreRelease, b.PreRelease)
}

// CompareVersions parses and compares two semver strings.
func CompareVersions(a, b string) (int, error) {
	va, err := ParseSemver(a)
	if err != nil {
		return 0, err
	}
	vb, err := ParseSemver(b)
	if err != nil {
		return 0, err
	}
	return CompareSemver(va, vb), nil
}

// ValidateUpgrade verifies that candidate is strictly newer than current, rejecting
// downgrades (ErrDowngradeVersion) and identical versions (ErrAlreadyUpToDate).
func ValidateUpgrade(current, candidate string) error {
	cur, err := ParseSemver(current)
	if err != nil {
		return fmt.Errorf("current version: %w", err)
	}
	cand, err := ParseSemver(candidate)
	if err != nil {
		return fmt.Errorf("candidate version: %w", err)
	}
	switch CompareSemver(cand, cur) {
	case -1:
		return fmt.Errorf("%w: %s < %s", ErrDowngradeVersion, cand.String(), cur.String())
	case 0:
		return fmt.Errorf("%w: %s", ErrAlreadyUpToDate, cur.String())
	default:
		return nil
	}
}

func parseCoreNumber(part string) (int, error) {
	if part == "" {
		return 0, errors.New("empty numeric component")
	}
	if len(part) > 1 && part[0] == '0' {
		return 0, errors.New("leading zero forbidden")
	}
	for i := 0; i < len(part); i++ {
		if part[i] < '0' || part[i] > '9' {
			return 0, errors.New("non-digit character")
		}
	}
	n, err := strconv.Atoi(part)
	if err != nil || n < 0 {
		return 0, errors.New("numeric overflow")
	}
	return n, nil
}

func validatePreRelease(pre string) error {
	ids := strings.Split(pre, ".")
	for _, id := range ids {
		if id == "" {
			return errors.New("empty identifier")
		}
		allDigits := true
		for i := 0; i < len(id); i++ {
			c := id[i]
			if !isSemverIdentChar(c) {
				return errors.New("invalid identifier character")
			}
			if c < '0' || c > '9' {
				allDigits = false
			}
		}
		if allDigits && len(id) > 1 && id[0] == '0' {
			return errors.New("leading zero in numeric identifier")
		}
	}
	return nil
}

func validateBuildMeta(build string) error {
	ids := strings.Split(build, ".")
	for _, id := range ids {
		if id == "" {
			return errors.New("empty identifier")
		}
		for i := 0; i < len(id); i++ {
			if !isSemverIdentChar(id[i]) {
				return errors.New("invalid identifier character")
			}
		}
	}
	return nil
}

func isSemverIdentChar(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || c == '-'
}

func comparePreRelease(a, b string) int {
	pa := strings.Split(a, ".")
	pb := strings.Split(b, ".")
	limit := len(pa)
	if len(pb) < limit {
		limit = len(pb)
	}
	for i := 0; i < limit; i++ {
		if pa[i] == pb[i] {
			continue
		}
		na, aNum := parsePreNumeric(pa[i])
		nb, bNum := parsePreNumeric(pb[i])
		switch {
		case aNum && bNum:
			return cmpInt(na, nb)
		case aNum && !bNum:
			return -1
		case !aNum && bNum:
			return 1
		default:
			if pa[i] < pb[i] {
				return -1
			}
			return 1
		}
	}
	return cmpInt(len(pa), len(pb))
}

func parsePreNumeric(s string) (int, bool) {
	if s == "" {
		return 0, false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return 0, false
		}
	}
	n, err := strconv.Atoi(s)
	if err != nil {
		return 0, false
	}
	return n, true
}

func cmpInt(a, b int) int {
	if a < b {
		return -1
	}
	if a > b {
		return 1
	}
	return 0
}
