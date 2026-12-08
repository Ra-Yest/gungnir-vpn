// Package backup defines the bounded, strict settings backup wire format.
package backup

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/url"
	"regexp"
	"strings"

	enginev1 "github.com/gungnir-vpn/gungnir-vpn/api/gen/go/engine/v1"
	"github.com/gungnir-vpn/gungnir-vpn/engine/subscription"
	"google.golang.org/protobuf/encoding/protojson"
)

// Leave space for the Protobuf envelope and response framing.
const MaxPayloadBytes = 240 * 1024

type Subscription struct {
	Title string `json:"title"`
	URL   string `json:"url"`
}
type ManualServer struct {
	Name string `json:"name"`
	URI  string `json:"uri"`
}
type Zapret struct {
	StrategyID     string `json:"strategy_id"`
	GameFilterMode int32  `json:"game_filter_mode"`
	IpsetMode      int32  `json:"ipset_mode"`
}
type Document struct {
	SchemaVersion int             `json:"schema_version"`
	Settings      json.RawMessage `json:"settings"`
	Favorites     []string        `json:"favorites"`
	Zapret        Zapret          `json:"zapret"`
	Subscriptions []Subscription  `json:"subscriptions,omitempty"`
	ManualServers []ManualServer  `json:"manual_servers,omitempty"`
}

var favoriteID = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._:-]{0,127}$`)

func Parse(payload []byte) (*Document, *enginev1.Settings, error) {
	if len(payload) == 0 || len(payload) > MaxPayloadBytes {
		return nil, nil, errors.New("backup payload size is invalid")
	}
	var d Document
	dec := json.NewDecoder(bytes.NewReader(payload))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&d); err != nil {
		return nil, nil, errors.New("invalid backup JSON")
	}
	var extra any
	if err := dec.Decode(&extra); err != io.EOF {
		return nil, nil, errors.New("trailing backup JSON")
	}
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(payload, &fields); err != nil {
		return nil, nil, errors.New("invalid backup JSON object")
	}
	for _, key := range []string{"schema_version", "settings", "favorites", "zapret"} {
		raw, ok := fields[key]
		if !ok || bytes.Equal(raw, []byte("null")) {
			return nil, nil, errors.New("incomplete backup")
		}
	}
	if d.SchemaVersion != 1 || len(d.Settings) == 0 || d.Favorites == nil {
		return nil, nil, errors.New("unsupported or incomplete backup")
	}
	settings := new(enginev1.Settings)
	if err := (protojson.UnmarshalOptions{DiscardUnknown: false}).Unmarshal(d.Settings, settings); err != nil {
		return nil, nil, errors.New("invalid backup settings")
	}
	if len(d.Favorites) > 4096 || len(d.Subscriptions) > 256 || len(d.ManualServers) > 4096 {
		return nil, nil, errors.New("backup item limit exceeded")
	}
	for _, id := range d.Favorites {
		if !favoriteID.MatchString(id) {
			return nil, nil, errors.New("invalid backup favorite")
		}
	}
	for _, s := range d.Subscriptions {
		if s.URL == "" || len(s.URL) > 8192 || len(s.Title) > 256 {
			return nil, nil, errors.New("invalid backup subscription")
		}
		u, err := url.Parse(strings.TrimSpace(s.URL))
		if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			return nil, nil, errors.New("invalid backup subscription URL")
		}
	}
	for _, m := range d.ManualServers {
		if m.URI == "" || len(m.URI) > 16384 || len(m.Name) > 256 {
			return nil, nil, errors.New("invalid backup manual server")
		}
		if _, err := subscription.ParseVLESSLink(m.URI, m.Name); err != nil {
			return nil, nil, errors.New("invalid backup manual server")
		}
	}
	return &d, settings, nil
}

func Encode(d Document) ([]byte, error) {
	payload, err := json.Marshal(d)
	if err != nil {
		return nil, err
	}
	if len(payload) > MaxPayloadBytes {
		return nil, errors.New("backup exceeds IPC limit")
	}
	return payload, nil
}
