// Package libxray defines the strict 12-method adapter contract for XTLS/libXray v26.11.9 (apiVersion 3).
// Real libXray bindings are isolated behind the `libxray` build tag so core unit tests stay fast and pure-Go.
package libxray

// PingBatchItem describes one lightweight probeConfig sent to pingBatch (max 5 per batch).
type PingBatchItem struct {
	XrayJSON    string `json:"xrayJson"`
	OutboundTag string `json:"outboundTag"`
}

// PingBatchRequest mirrors libXray v26.11.9 pingBatch input (locationUrl removed in v26.11.9).
type PingBatchRequest struct {
	Configs []PingBatchItem `json:"configs"`
	URL     string          `json:"url"`
	Timeout int             `json:"timeout"`
}

// PingBatchItemResponse mirrors libXray v26.11.9 pingBatch output (delay 10000/11000 = failure).
type PingBatchItemResponse struct {
	Success bool   `json:"success"`
	Delay   int    `json:"delay"`
	Error   string `json:"error,omitempty"`
}

// AgeKeyPair holds a generated Age X25519 / post-quantum key pair.
type AgeKeyPair struct {
	PublicKey string `json:"publicKey"`
	SecretKey string `json:"secretKey"`
}

// Adapter exposes strictly the 12 canonical libXray v26.11.9 Invoke methods (TDD §5.1).
type Adapter interface {
	GetFreePorts(count int, excludePorts []int) ([]int, error)
	DecodeSubscriptionText(text string, secretKey string) (string, error)
	ConvertShareLinksToXrayJSON(links string) (string, error)
	ConvertXrayJSONToShareLinks(xrayJSON string) (string, error)
	GenerateAgeKeyPair() (AgeKeyPair, error)
	CountGeoData(datDir string, name string, geoType string) (int, error)
	PingBatch(req PingBatchRequest) ([]PingBatchItemResponse, error)
	TestXray(trimmedXrayJSON string) error
	RunXray(xrayJSON string) error
	StopXray() error
	XrayVersion() (string, error)
	GetXrayState() (bool, error)
}
