package orchestrator

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sync"
	"time"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/patcher"
	"google.golang.org/protobuf/proto"
)

const (
	// PatcherVersion participates in the prewarm cache key per TDD v3.5 Section 8.2.
	PatcherVersion = "v3.5.0"
	maxPrewarmSize = 128
)

// SessionTiming records session phase timing markers per TDD v3.5 Section 8.1.
type SessionTiming struct {
	TUIFirstFrame time.Time `json:"t_ui_first_frame,omitempty"`
	TCoreSpawn    time.Time `json:"t_core_spawn,omitempty"`
	TCoreReady    time.Time `json:"t_core_ready,omitempty"`
	TFirstByte    time.Time `json:"t_first_byte,omitempty"`
	TVerified     time.Time `json:"t_verified,omitempty"`
	TSwitchDone   time.Time `json:"t_switch_done,omitempty"`
}

// PrewarmedArtifact holds a cached PatchResult and ProbeConfig keyed by
// SHA-256(patcherVersion, mode, settings, targetTag, rawJson).
type PrewarmedArtifact struct {
	Key         string
	EntryID     string
	Mode        enginev1.ConnectionMode
	PatchResult *patcher.PatchResult
	ProbeConfig *patcher.ProbeConfig
	TrimmedOK   bool
	CreatedAt   time.Time
}

// PrewarmCache caches patched configs and probeConfigs by content/settings hash.
type PrewarmCache struct {
	mu      sync.RWMutex
	byKey   map[string]*PrewarmedArtifact
	byEntry map[string]string
	order   []string
}

// NewPrewarmCache creates a bounded in-memory prewarm cache.
func NewPrewarmCache() *PrewarmCache {
	return &PrewarmCache{
		byKey:   make(map[string]*PrewarmedArtifact),
		byEntry: make(map[string]string),
	}
}

func systemProxyEnabled(s *enginev1.Settings) bool {
	return s.GetTransportMode() == enginev1.TransportMode_TRANSPORT_MODE_SYSTEM_PROXY
}

// ComputePrewarmKey derives a deterministic SHA-256 cache key from
// (rawJSON, settings, mode, targetTag, ipv6Policy, PatcherVersion).
func ComputePrewarmKey(
	rawJSON []byte,
	settings *enginev1.Settings,
	mode enginev1.ConnectionMode,
	targetTag string,
) string {
	h := sha256.New()
	h.Write([]byte(PatcherVersion))
	h.Write([]byte{0})
	h.Write([]byte(mode.String()))
	h.Write([]byte{0})
	h.Write([]byte(targetTag))
	h.Write([]byte{0})
	ipv6Policy := settings.GetIpv6Policy()
	if ipv6Policy == enginev1.Ipv6Policy_IPV6_POLICY_UNSPECIFIED {
		ipv6Policy = enginev1.Ipv6Policy_IPV6_POLICY_BLOCK
	}
	h.Write([]byte(ipv6Policy.String()))
	h.Write([]byte{0})
	// Canonicalize explicit TUN to the legacy wire default before hashing.
	if settings.GetTransportMode() == enginev1.TransportMode_TRANSPORT_MODE_TUN {
		settings = proto.Clone(settings).(*enginev1.Settings)
		settings.TransportMode = enginev1.TransportMode_TRANSPORT_MODE_UNSPECIFIED
	}
	if settings != nil {
		b, err := (proto.MarshalOptions{Deterministic: true}).Marshal(settings)
		if err == nil {
			h.Write(b)
		}
	}
	h.Write([]byte{0})
	var compact []byte
	if len(rawJSON) > 0 && json.Valid(rawJSON) {
		var tmp any
		if err := json.Unmarshal(rawJSON, &tmp); err == nil {
			compact, _ = json.Marshal(tmp)
		}
	}
	if len(compact) > 0 {
		h.Write(compact)
	} else {
		h.Write(rawJSON)
	}
	return hex.EncodeToString(h.Sum(nil))
}

// Put stores a prewarmed artifact by key and indexes it by entryID.
func (c *PrewarmCache) Put(art *PrewarmedArtifact) {
	if c == nil || art == nil || art.Key == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()

	if _, exists := c.byKey[art.Key]; !exists {
		if len(c.order) >= maxPrewarmSize {
			oldest := c.order[0]
			c.order = c.order[1:]
			delete(c.byKey, oldest)
		}
		c.order = append(c.order, art.Key)
	}
	c.byKey[art.Key] = art
	if art.EntryID != "" {
		c.byEntry[art.EntryID] = art.Key
	}
}

// Get returns a cached artifact by its exact hash key.
func (c *PrewarmCache) Get(key string) (*PrewarmedArtifact, bool) {
	if c == nil || key == "" {
		return nil, false
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	art, ok := c.byKey[key]
	return art, ok
}

// MarkTested marks a prewarmed artifact as having passed trimmed testXray.
func (c *PrewarmCache) MarkTested(key string) {
	if c == nil || key == "" {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if art, ok := c.byKey[key]; ok {
		art.TrimmedOK = true
	}
}

// Clear removes all cached entries from the prewarm cache.
func (c *PrewarmCache) Clear() {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	clear(c.byKey)
	clear(c.byEntry)
	c.order = nil
}

// Len returns the number of cached entries.
func (c *PrewarmCache) Len() int {
	if c == nil {
		return 0
	}
	c.mu.RLock()
	defer c.mu.RUnlock()
	return len(c.byKey)
}
