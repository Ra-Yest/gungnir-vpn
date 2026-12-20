//go:build windows

package ipc

import (
	"errors"
	"fmt"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"unicode"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/backup"
	"github.com/gungnir-vpn/gungnir-vpn/engine/rpc"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
)

const (
	// MaxUserListBytes mirrors zapret.MaxUserListBytes so WriteZapretUserList
	// payloads stay within rpc.MaxFrameBytes when read back as lines + raw_text (WIRE-1).
	MaxUserListBytes = 96 * 1024
)

var (
	strategyIDRegex      = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{0,63}$`)
	xrayOnlyListPrefixes = []string{"domain:", "full:", "regexp:", "geosite:"}
)

// Validator enforces zero-trust validation on every incoming Protobuf request from
// the unprivileged UI per TDD v3.5 ADR-005 and C-IPC-WIRE [WIRE-5].
type Validator struct {
	mu                sync.RWMutex
	allowedStrategies map[string]struct{}
	syncStrategies    func()
}

// NewValidator creates a zero-trust Validator seeded strictly with allowedStrategies
// (empty allowlist when nil/empty; no static default strategies).
func NewValidator(allowedStrategies []string) *Validator {
	v := &Validator{}
	v.SetAllowedStrategies(allowedStrategies)
	return v
}

// SetStrategySyncHook registers a callback invoked before validating Zapret
// strategy IDs so disk changes refresh the active allowlist.
func (v *Validator) SetStrategySyncHook(fn func()) {
	v.mu.Lock()
	v.syncStrategies = fn
	v.mu.Unlock()
}

// SetAllowedStrategies replaces the active Flowseal manifest strategy ID allowlist.
func (v *Validator) SetAllowedStrategies(ids []string) {
	next := make(map[string]struct{}, len(ids))
	for _, id := range ids {
		trimmed := strings.TrimSpace(id)
		if trimmed != "" && strategyIDRegex.MatchString(trimmed) {
			next[trimmed] = struct{}{}
		}
	}
	v.mu.Lock()
	v.allowedStrategies = next
	v.mu.Unlock()
}

// ValidateEnvelope validates an incoming EngineEnvelope. If invalid, it returns a
// ready-to-send error EngineEnvelope with ERROR_CODE_INVALID_ARGUMENT and the
// caller's exact request_id preserved. Returns nil when valid.
func (v *Validator) ValidateEnvelope(env *enginev1.EngineEnvelope) *enginev1.EngineEnvelope {
	if env == nil {
		return invalidArgEnvelope("", "nil envelope")
	}
	reqID := env.GetRequestId()
	req := env.GetRequest()
	if req == nil {
		return invalidArgEnvelope(reqID, "missing request body")
	}
	if err := v.ValidateRequest(req); err != nil {
		return invalidArgEnvelope(reqID, err.Error())
	}
	return nil
}

// ValidateRequest validates the typed EngineRequest payload against zero-trust rules.
func (v *Validator) ValidateRequest(req *enginev1.EngineRequest) error {
	if req == nil {
		return errors.New("nil request")
	}

	switch m := req.Method.(type) {
	case nil:
		return errors.New("missing or unknown request method")
	case *enginev1.EngineRequest_SetZapretConfig:
		return v.validateSetZapretConfig(m.SetZapretConfig)
	case *enginev1.EngineRequest_WriteZapretUserList:
		return validateZapretUserList(m.WriteZapretUserList)
	case *enginev1.EngineRequest_SetSettings:
		return validateSettings(m.SetSettings)
	case *enginev1.EngineRequest_AddSubscription:
		return validateAddSubscription(m.AddSubscription)
	case *enginev1.EngineRequest_AddManualServer:
		if m.AddManualServer == nil || len(m.AddManualServer.GetUri()) > 16*1024 || len(m.AddManualServer.GetName()) > 256 || !strings.HasPrefix(m.AddManualServer.GetUri(), "vless://") {
			return errors.New("invalid manual VLESS server")
		}
		if _, err := subscription.ParseVLESSLink(m.AddManualServer.GetUri(), m.AddManualServer.GetName()); err != nil {
			return errors.New("invalid manual VLESS server")
		}
	case *enginev1.EngineRequest_DeleteManualServer:
		return validateIdentifier("server_id", m.DeleteManualServer.GetServerId(), true)
	case *enginev1.EngineRequest_SetActiveSubscription:
		return validateIdentifier("subscription_id", m.SetActiveSubscription.GetSubscriptionId(), true)
	case *enginev1.EngineRequest_ExportSettingsBackup:
		if m.ExportSettingsBackup == nil {
			return errors.New("export_settings_backup request is required")
		}
	case *enginev1.EngineRequest_ImportSettingsBackup:
		if m.ImportSettingsBackup == nil {
			return errors.New("import_settings_backup request is required")
		}
		doc, settings, err := backup.Parse(m.ImportSettingsBackup.GetPayload())
		if err != nil {
			return err
		}
		if err := validateTransportMode(settings.GetTransportMode()); err != nil {
			return err
		}
		if doc.Zapret.StrategyID != "" {
			if err := v.validateSetZapretConfig(&enginev1.SetZapretConfigRequest{StrategyId: doc.Zapret.StrategyID, GameFilterMode: enginev1.ZapretGameFilterMode(doc.Zapret.GameFilterMode), IpsetMode: enginev1.ZapretIpsetMode(doc.Zapret.IpsetMode)}); err != nil {
				return err
			}
		}
	case *enginev1.EngineRequest_Connect:
		return validateConnect(m.Connect)
	case *enginev1.EngineRequest_SelectServer:
		return validateIdentifier("entry_id", m.SelectServer.GetEntryId(), true)
	case *enginev1.EngineRequest_ToggleFavorite:
		return validateIdentifier("entry_id", m.ToggleFavorite.GetEntryId(), true)
	case *enginev1.EngineRequest_DeleteSubscription:
		return validateIdentifier("subscription_id", m.DeleteSubscription.GetSubscriptionId(), false)
	case *enginev1.EngineRequest_RefreshSubscription:
		return validateIdentifier("subscription_id", m.RefreshSubscription.GetSubscriptionId(), false)
	case *enginev1.EngineRequest_ResetHwid:
		return validateIdentifier("subscription_id", m.ResetHwid.GetSubscriptionId(), false)
	case *enginev1.EngineRequest_TestRoute:
		return validateTestRoute(m.TestRoute)
	case *enginev1.EngineRequest_PingServers:
		for _, id := range m.PingServers.GetEntryIds() {
			if err := validateIdentifier("entry_ids", id, true); err != nil {
				return err
			}
		}
	case *enginev1.EngineRequest_CancelPing:
		return validateIdentifier("operation_id", m.CancelPing.GetOperationId(), false)
	case *enginev1.EngineRequest_CancelStepOperation:
		return validateIdentifier("operation_id", m.CancelStepOperation.GetOperationId(), false)
	case *enginev1.EngineRequest_CheckUpdate:
		if m.CheckUpdate == nil {
			return errors.New("check_update request is required")
		}
	case *enginev1.EngineRequest_DownloadUpdate:
		if m.DownloadUpdate == nil {
			return errors.New("download_update request is required")
		}
	}
	return nil
}

func (v *Validator) validateSetZapretConfig(req *enginev1.SetZapretConfigRequest) error {
	if req == nil {
		return errors.New("set_zapret_config request is required")
	}
	id := strings.TrimSpace(req.GetStrategyId())
	if id == "" {
		return errors.New("zapret.strategy_id is required")
	}
	if hasControlChars(id) || containsRawCLIFlags(id) || containsPathTraversal(id) {
		return fmt.Errorf("zapret.strategy_id %q rejected by zero-trust validator", id)
	}
	if !strategyIDRegex.MatchString(id) {
		return fmt.Errorf("zapret.strategy_id %q has invalid format", id)
	}
	v.mu.RLock()
	syncFn := v.syncStrategies
	v.mu.RUnlock()
	if syncFn != nil {
		syncFn()
	}

	v.mu.RLock()
	_, allowed := v.allowedStrategies[id]
	v.mu.RUnlock()
	if !allowed {
		return fmt.Errorf("zapret.strategy_id %q is not in installed Flowseal catalog", id)
	}
	return nil
}

func validateZapretUserList(req *enginev1.WriteZapretUserListRequest) error {
	if req == nil {
		return errors.New("write_zapret_user_list request is required")
	}
	totalBytes := 0
	for i, line := range req.GetLines() {
		if hasControlChars(line) {
			return fmt.Errorf("zapret user list line %d rejected: control characters forbidden", i+1)
		}
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			totalBytes++
			if totalBytes > MaxUserListBytes {
				return fmt.Errorf("zapret user list exceeds maximum allowed size of %d bytes", MaxUserListBytes)
			}
			continue
		}
		totalBytes += len(trimmed) + 1
		if totalBytes > MaxUserListBytes {
			return fmt.Errorf("zapret user list exceeds maximum allowed size of %d bytes", MaxUserListBytes)
		}
		if strings.HasPrefix(trimmed, "#") {
			continue
		}
		if containsRawCLIFlags(trimmed) || containsShellMeta(trimmed) {
			return fmt.Errorf("zapret user list line %d rejected: invalid characters or CLI flags", i+1)
		}
		lower := strings.ToLower(trimmed)
		for _, pfx := range xrayOnlyListPrefixes {
			if strings.HasPrefix(lower, pfx) {
				return fmt.Errorf("zapret user list line %d rejected: unsupported Xray prefix %q", i+1, pfx)
			}
		}
		if err := validateDomainOrCIDRToken(trimmed); err != nil {
			return fmt.Errorf("zapret user list line %d rejected: %w", i+1, err)
		}
	}
	return nil
}

func validateTransportMode(mode enginev1.TransportMode) error {
	if _, ok := enginev1.TransportMode_name[int32(mode)]; !ok {
		return fmt.Errorf("unknown settings.transport_mode %d", mode)
	}
	return nil
}

func validateSettings(req *enginev1.SetSettingsRequest) error {
	if req == nil || req.GetSettings() == nil {
		return errors.New("settings payload is required")
	}
	s := req.GetSettings()
	if err := validateTransportMode(s.GetTransportMode()); err != nil {
		return err
	}
	if mtu := s.GetMtu(); mtu != 0 && (mtu < 576 || mtu > 9000) {
		return fmt.Errorf("settings.mtu %d out of range [576, 9000]", mtu)
	}
	if dns := strings.TrimSpace(s.GetBootstrapDns()); dns != "" {
		if hasControlChars(dns) || containsRawCLIFlags(dns) || containsShellMeta(dns) {
			return errors.New("settings.bootstrap_dns rejected by zero-trust validator")
		}
		if _, err := netip.ParseAddr(dns); err != nil {
			u, uErr := url.Parse(dns)
			if uErr != nil || (u.Scheme != "https" && u.Scheme != "tls") || u.Host == "" {
				return fmt.Errorf("settings.bootstrap_dns %q must be an IP or https/tls URL", dns)
			}
		}
	}
	if rules := s.GetRules(); rules != nil {
		for i, app := range rules.GetAppRules() {
			if err := validateAppPathValue(app); err != nil {
				return fmt.Errorf("settings.rules.app_rules[%d] %q rejected by zero-trust validator: %w", i, strings.TrimSpace(app), err)
			}
		}
		for i, dr := range rules.GetDomainRules() {
			pattern := strings.TrimSpace(dr.GetPattern())
			if pattern == "" {
				return fmt.Errorf("settings.rules.domain_rules[%d] pattern is empty", i)
			}
			if hasControlChars(pattern) || containsRawCLIFlags(pattern) || containsShellMeta(pattern) {
				return fmt.Errorf("settings.rules.domain_rules[%d] %q rejected by zero-trust validator", i, pattern)
			}
			if err := validateDomainOrCIDRToken(pattern); err != nil {
				return fmt.Errorf("settings.rules.domain_rules[%d] %q rejected: %w", i, pattern, err)
			}
		}
	}
	return nil
}

func validateAddSubscription(req *enginev1.AddSubscriptionRequest) error {
	if req == nil {
		return errors.New("add_subscription request is required")
	}
	rawURL := strings.TrimSpace(req.GetUrl())
	if rawURL == "" {
		return errors.New("subscription url is required")
	}
	if hasControlChars(rawURL) || strings.ContainsAny(rawURL, " \t") {
		return errors.New("subscription url contains invalid characters")
	}
	u, err := url.Parse(rawURL)
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Host == "" {
		return errors.New("subscription url must be a valid http/https URL")
	}
	return nil
}

func validateConnect(req *enginev1.ConnectRequest) error {
	if req == nil {
		return nil
	}
	if err := validateIdentifier("entry_id", req.GetEntryId(), false); err != nil {
		return err
	}
	return validateTargetTag(req.GetTargetTag())
}

func validateTargetTag(raw string) error {
	if raw == "" {
		return nil
	}
	if hasControlChars(raw) {
		return errors.New("target_tag rejected: control characters forbidden")
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return errors.New("target_tag must not be whitespace-only")
	}
	if strings.HasPrefix(trimmed, "-") || strings.Contains(trimmed, "..") {
		return errors.New("target_tag rejected by zero-trust validator")
	}
	return nil
}

func validateAppPathValue(raw string) error {
	if hasControlChars(raw) {
		return errors.New("control characters forbidden")
	}
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" {
		return errors.New("value is empty")
	}
	if strings.HasPrefix(trimmed, "-") || strings.Contains(trimmed, "..") || containsShellMeta(trimmed) {
		return errors.New("path traversal, leading dash, or shell metacharacters forbidden")
	}
	return nil
}

func validateTestRoute(req *enginev1.TestRouteRequest) error {
	if req == nil {
		return errors.New("test_route request is required")
	}
	if hasControlChars(req.GetProcessName()) {
		return errors.New("test_route.process_name rejected by zero-trust validator")
	}
	if proc := strings.TrimSpace(req.GetProcessName()); proc != "" {
		if err := validateAppPathValue(proc); err != nil {
			return errors.New("test_route.process_name rejected by zero-trust validator")
		}
	}
	if dom := strings.TrimSpace(req.GetDomain()); dom != "" {
		if hasControlChars(dom) || containsRawCLIFlags(dom) || containsPathTraversal(dom) || containsShellMeta(dom) {
			return errors.New("test_route.domain rejected by zero-trust validator")
		}
	}
	if ipStr := strings.TrimSpace(req.GetIp()); ipStr != "" {
		if _, err := netip.ParseAddr(ipStr); err != nil {
			return fmt.Errorf("test_route.ip %q is not a valid IP address", ipStr)
		}
	}
	return nil
}

func validateIdentifier(field, value string, required bool) error {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		if required {
			return fmt.Errorf("%s is required", field)
		}
		return nil
	}
	if hasControlChars(trimmed) || containsPathTraversal(trimmed) || containsRawCLIFlags(trimmed) {
		return fmt.Errorf("%s rejected by zero-trust validator", field)
	}
	return nil
}

// validateDomainOrCIDRToken rejects '..' and '\' unconditionally and allows '/'
// ONLY when the token parses as a valid IPv4/IPv6 CIDR via netip.ParsePrefix.
func validateDomainOrCIDRToken(token string) error {
	if strings.Contains(token, "..") || strings.ContainsRune(token, '\\') {
		return errors.New("path traversal sequence forbidden")
	}
	if strings.ContainsAny(token, " \t") {
		return errors.New("whitespace forbidden in domain/CIDR entry")
	}
	if strings.ContainsRune(token, '/') {
		if _, err := netip.ParsePrefix(token); err != nil {
			return errors.New("slash is only allowed in valid IPv4/IPv6 CIDR notation")
		}
	}
	return nil
}

func containsPathTraversal(s string) bool {
	return strings.Contains(s, "..") || strings.ContainsAny(s, `/\`)
}

func containsRawCLIFlags(s string) bool {
	trimmed := strings.TrimSpace(s)
	if strings.HasPrefix(trimmed, "-") {
		return true
	}
	if strings.Contains(s, " -") || strings.Contains(s, "\t-") {
		return true
	}
	return false
}

func containsShellMeta(s string) bool {
	return strings.ContainsAny(s, "|&;<>`$\"'")
}

func hasControlChars(s string) bool {
	for _, r := range s {
		if r == 0 || unicode.IsControl(r) {
			return true
		}
	}
	return false
}

func invalidArgEnvelope(requestID, message string) *enginev1.EngineEnvelope {
	return rpc.ErrorEnvelope(
		requestID,
		enginev1.ErrorCode_ERROR_CODE_INVALID_ARGUMENT,
		message,
		enginev1.ReasonCode_REASON_CODE_UNSPECIFIED,
	)
}
