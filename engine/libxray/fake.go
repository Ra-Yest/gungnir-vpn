package libxray

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"sync"
)

const (
	ageArmoredHeader = "-----BEGIN AGE ENCRYPTED FILE-----"
	ageBinaryHeader  = "age-encryption.org/v1"
)

// FakeAdapter is a deterministic in-memory implementation of the 12-method
// libXray v26.11.9 Adapter contract for unit tests without native libXray CGO/gomobile.
type FakeAdapter struct {
	mu sync.Mutex

	Running       bool
	LastRunConfig string
	Version       string
	NextPort      int
	AgeSecrets    map[string]map[string]string // ciphertext -> secretKey -> plaintext

	GetFreePortsFn              func(count int, excludePorts []int) ([]int, error)
	DecodeSubscriptionTextFn    func(text string, secretKey string) (string, error)
	ConvertShareLinksToXrayFn   func(links string) (string, error)
	ConvertXrayToShareLinksFn   func(xrayJSON string) (string, error)
	GenerateAgeKeyPairFn        func() (AgeKeyPair, error)
	CountGeoDataFn              func(datDir string, name string, geoType string) (int, error)
	PingBatchFn                 func(req PingBatchRequest) ([]PingBatchItemResponse, error)
	TestXrayFn                  func(trimmedXrayJSON string) error
	RunXrayFn                   func(xrayJSON string) error
	StopXrayFn                  func() error
}

var _ Adapter = (*FakeAdapter)(nil)

// NewFakeAdapter constructs a FakeAdapter with sensible test defaults.
func NewFakeAdapter() *FakeAdapter {
	return &FakeAdapter{
		Version:    "v26.11.9-fake",
		NextPort:   20000,
		AgeSecrets: make(map[string]map[string]string),
	}
}

// RegisterAgeFixture registers an armored Age ciphertext -> secretKey -> plaintext mapping.
func (f *FakeAdapter) RegisterAgeFixture(ciphertext, secretKey, plaintext string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.AgeSecrets == nil {
		f.AgeSecrets = make(map[string]map[string]string)
	}
	key := strings.TrimSpace(ciphertext)
	if f.AgeSecrets[key] == nil {
		f.AgeSecrets[key] = make(map[string]string)
	}
	f.AgeSecrets[key][strings.TrimSpace(secretKey)] = plaintext
}

func (f *FakeAdapter) GetFreePorts(count int, excludePorts []int) ([]int, error) {
	if f.GetFreePortsFn != nil {
		return f.GetFreePortsFn(count, excludePorts)
	}
	if count <= 0 {
		return nil, errors.New("getFreePorts: count must be positive")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.NextPort <= 0 {
		f.NextPort = 20000
	}
	excluded := make(map[int]struct{}, len(excludePorts))
	for _, p := range excludePorts {
		excluded[p] = struct{}{}
	}
	ports := make([]int, 0, count)
	for len(ports) < count {
		p := f.NextPort
		f.NextPort++
		if f.NextPort > 60000 {
			f.NextPort = 20000
		}
		if _, skip := excluded[p]; skip {
			continue
		}
		ports = append(ports, p)
	}
	return ports, nil
}

func (f *FakeAdapter) DecodeSubscriptionText(text string, secretKey string) (string, error) {
	if f.DecodeSubscriptionTextFn != nil {
		return f.DecodeSubscriptionTextFn(text, secretKey)
	}
	trimmed := strings.TrimSpace(text)
	if !strings.HasPrefix(trimmed, ageArmoredHeader) && !strings.HasPrefix(trimmed, ageBinaryHeader) {
		// Per libXray contract: non-Age plaintext is returned unchanged.
		return text, nil
	}
	if strings.TrimSpace(secretKey) == "" {
		return "", errors.New("age decryption failed: missing secret key")
	}

	f.mu.Lock()
	byKey := f.AgeSecrets[trimmed]
	f.mu.Unlock()
	if byKey == nil {
		return "", errors.New("age decryption failed: unknown ciphertext")
	}
	plain, ok := byKey[strings.TrimSpace(secretKey)]
	if !ok {
		return "", errors.New("age decryption failed: no identity matched")
	}
	return plain, nil
}

func (f *FakeAdapter) ConvertShareLinksToXrayJSON(links string) (string, error) {
	if f.ConvertShareLinksToXrayFn != nil {
		return f.ConvertShareLinksToXrayFn(links)
	}
	raw := strings.TrimSpace(links)
	if raw == "" {
		return "", errors.New("convertShareLinksToXrayJson: empty input")
	}
	// If input looks like base64 (single token without ://), decode it first.
	if !strings.Contains(raw, "://") {
		decoded, ok := decodeBase64Flexible(raw)
		if !ok {
			return "", errors.New("convertShareLinksToXrayJson: invalid share links or base64")
		}
		raw = decoded
	}

	lines := strings.Split(raw, "\n")
	outbounds := make([]map[string]any, 0, len(lines))
	for i, line := range lines {
		line = strings.TrimSpace(strings.TrimSuffix(line, "\r"))
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		ob, err := parseFakeShareURI(line, i)
		if err != nil {
			continue
		}
		outbounds = append(outbounds, ob)
	}
	if len(outbounds) == 0 {
		return "", errors.New("convertShareLinksToXrayJson: no supported share links found")
	}
	payload, err := json.Marshal(map[string]any{
		"outbounds": outbounds,
	})
	if err != nil {
		return "", err
	}
	return string(payload), nil
}

func (f *FakeAdapter) ConvertXrayJSONToShareLinks(xrayJSON string) (string, error) {
	if f.ConvertXrayToShareLinksFn != nil {
		return f.ConvertXrayToShareLinksFn(xrayJSON)
	}
	if strings.TrimSpace(xrayJSON) == "" {
		return "", errors.New("convertXrayJsonToShareLinks: empty input")
	}
	return "", nil
}

func (f *FakeAdapter) GenerateAgeKeyPair() (AgeKeyPair, error) {
	if f.GenerateAgeKeyPairFn != nil {
		return f.GenerateAgeKeyPairFn()
	}
	return AgeKeyPair{
		PublicKey: "age1masked000000000000000000000000000000000000000000000000",
		SecretKey: "AGE-SECRET-KEY-1MASKED0000000000000000000000000000000000",
	}, nil
}

func (f *FakeAdapter) CountGeoData(datDir string, name string, geoType string) (int, error) {
	if f.CountGeoDataFn != nil {
		return f.CountGeoDataFn(datDir, name, geoType)
	}
	return 0, nil
}

func (f *FakeAdapter) PingBatch(req PingBatchRequest) ([]PingBatchItemResponse, error) {
	if f.PingBatchFn != nil {
		return f.PingBatchFn(req)
	}
	f.mu.Lock()
	running := f.Running
	f.mu.Unlock()
	if running {
		return nil, errors.New("lifecycle-lock: pingBatch rejected while runXray is active")
	}
	if len(req.Configs) > 5 {
		return nil, fmt.Errorf("pingBatch: batch size %d exceeds max 5", len(req.Configs))
	}
	out := make([]PingBatchItemResponse, len(req.Configs))
	for i := range req.Configs {
		out[i] = PingBatchItemResponse{Success: true, Delay: 50 + i*10}
	}
	return out, nil
}

func (f *FakeAdapter) TestXray(trimmedXrayJSON string) error {
	if f.TestXrayFn != nil {
		return f.TestXrayFn(trimmedXrayJSON)
	}
	f.mu.Lock()
	running := f.Running
	f.mu.Unlock()
	if running {
		return errors.New("lifecycle-lock: testXray rejected while runXray is active")
	}
	var obj map[string]any
	if err := json.Unmarshal([]byte(trimmedXrayJSON), &obj); err != nil {
		return fmt.Errorf("testXray: invalid json: %w", err)
	}
	return nil
}

func (f *FakeAdapter) RunXray(xrayJSON string) error {
	if f.RunXrayFn != nil {
		return f.RunXrayFn(xrayJSON)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.Running {
		return errors.New("runXray: already running")
	}
	f.Running = true
	f.LastRunConfig = xrayJSON
	return nil
}

func (f *FakeAdapter) StopXray() error {
	if f.StopXrayFn != nil {
		return f.StopXrayFn()
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.Running = false
	return nil
}

func (f *FakeAdapter) XrayVersion() (string, error) {
	if f.Version == "" {
		return "26.11.9", nil
	}
	return f.Version, nil
}

func (f *FakeAdapter) GetXrayState() (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.Running, nil
}

func decodeBase64Flexible(s string) (string, bool) {
	cleaned := strings.Map(func(r rune) rune {
		switch r {
		case ' ', '\t', '\r', '\n':
			return -1
		default:
			return r
		}
	}, s)
	if cleaned == "" {
		return "", false
	}
	encodings := []*base64.Encoding{
		base64.StdEncoding,
		base64.RawStdEncoding,
		base64.URLEncoding,
		base64.RawURLEncoding,
	}
	for _, enc := range encodings {
		if b, err := enc.DecodeString(cleaned); err == nil && len(b) > 0 {
			return string(b), true
		}
	}
	return "", false
}

func parseFakeShareURI(raw string, idx int) (map[string]any, error) {
	u, err := url.Parse(raw)
	if err != nil || u.Scheme == "" || u.Hostname() == "" {
		return nil, errors.New("invalid share uri")
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "vless", "trojan", "hy2", "hysteria2", "tuic":
	default:
		return nil, fmt.Errorf("unsupported scheme %q", scheme)
	}
	port := 443
	if pStr := u.Port(); pStr != "" {
		p, err := strconv.Atoi(pStr)
		if err != nil || p <= 0 || p > 65535 {
			return nil, errors.New("invalid port")
		}
		port = p
	}
	tag := fmt.Sprintf("proxy-%d", idx)
	if u.Fragment != "" {
		if unescaped, err := url.QueryUnescape(u.Fragment); err == nil && strings.TrimSpace(unescaped) != "" {
			tag = strings.TrimSpace(unescaped)
		} else {
			tag = u.Fragment
		}
	}
	q := u.Query()
	network := q.Get("type")
	if network == "" {
		network = "tcp"
	}
	security := q.Get("security")
	userID := ""
	if u.User != nil {
		userID = u.User.Username()
	}
	stream := map[string]any{
		"network": network,
	}
	if security != "" {
		stream["security"] = security
	}
	if sni := q.Get("sni"); sni != "" {
		switch security {
		case "reality":
			stream["realitySettings"] = map[string]any{
				"serverName": sni,
				"publicKey":  q.Get("pbk"),
				"shortId":    q.Get("sid"),
			}
		default:
			stream["tlsSettings"] = map[string]any{
				"serverName": sni,
			}
		}
	}
	return map[string]any{
		"tag":      tag,
		"protocol": scheme,
		"settings": map[string]any{
			"vnext": []any{
				map[string]any{
					"address": u.Hostname(),
					"port":    port,
					"users": []any{
						map[string]any{
							"id":         userID,
							"encryption": q.Get("encryption"),
						},
					},
				},
			},
		},
		"streamSettings": stream,
	}, nil
}
