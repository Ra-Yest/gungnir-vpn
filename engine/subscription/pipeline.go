package subscription

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"unicode/utf8"

	"encoding/json"

	"github.com/Ra-Yest/gungnir-vpn/engine/libxray"
	"github.com/Ra-Yest/gungnir-vpn/engine/rpc"
)

// HTTP404Error indicates the subscription server returned HTTP 404, carrying
// Remnawave v3.0+ x-hwid-* inspection results (HWID_LIMIT / SUB_STUB / SUB_FETCH_FAIL).
type HTTP404Error struct {
	Inspection HTTP404Inspection
}

func (e *HTTP404Error) Error() string {
	return fmt.Sprintf("subscription http 404: %s (%s)", e.Inspection.ReasonCode, e.Inspection.State)
}

// HTTPStatusError indicates an unexpected non-2xx HTTP status other than 404.
type HTTPStatusError struct {
	StatusCode int
}

func (e *HTTPStatusError) Error() string {
	return fmt.Sprintf("subscription http status %d", e.StatusCode)
}

// ParseOptions configures the subscription parsing pipeline.
type ParseOptions struct {
	SubscriptionID string
	SourceURL      string
	StatusCode     int
	Headers        http.Header
	Body           []byte
	AgeSecretKey   string
	Device         DeviceHeaders
	Adapter        libxray.Adapter
	NowUnix        int64
}

// ParsedSubscription is the complete result of decoding, metadata extraction,
// entry classification, and routing rule hash deduplication.
type ParsedSubscription struct {
	Subscription   rpc.Subscription
	Metadata       HappMetadata
	Entries        []ParsedEntry
	RoutingRules   []DedupedRoutingRule
	RuleIndex      map[string]json.RawMessage
	IsAgeEncrypted bool
	BodySHA256     string
}

// ParseSubscription runs the full ADR-002 subscription pipeline:
//  1. Inspect HTTP 404 x-hwid-* headers before failing (Remnawave v3.0+).
//  2. Enforce the 16 MiB envelope limit.
//  3. Parse Happ HTTP headers and leading `#` metadata lines.
//  4. Pre-process body via libXray Adapter.DecodeSubscriptionText (Age X25519 / ML-KEM-768).
//  5. Parse JSON arrays/objects with our non-destructive Go parser; fall back to
//     Adapter.ConvertShareLinksToXrayJSON strictly for URI/base64 share lists.
//  6. Classify entries (stub/pool/single), extract metadata, and deduplicate routing rules by SHA-256.
func ParseSubscription(ctx context.Context, opts ParseOptions) (*ParsedSubscription, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if opts.StatusCode == http.StatusNotFound {
		return nil, &HTTP404Error{
			Inspection: InspectHTTP404(opts.Headers, opts.Device),
		}
	}
	if opts.StatusCode >= 400 {
		return nil, &HTTPStatusError{StatusCode: opts.StatusCode}
	}
	if len(opts.Body) > MaxSubscriptionBytes {
		return nil, ErrSubscriptionTooLarge
	}

	rawSum := sha256.Sum256(opts.Body)
	bodySHA256 := hex.EncodeToString(rawSum[:])

	meta, rest := ParseHappResponse(opts.Headers, string(opts.Body))
	trimmedRest := strings.TrimSpace(strings.TrimPrefix(rest, "\xef\xbb\xbf"))
	if trimmedRest == "" {
		return nil, ErrEmptySubscription
	}

	decoded := trimmedRest
	isAge := looksLikeAgePayload(trimmedRest)
	if opts.Adapter != nil {
		var err error
		decoded, err = opts.Adapter.DecodeSubscriptionText(trimmedRest, opts.AgeSecretKey)
		if err != nil {
			return nil, fmt.Errorf("decode subscription text: %w", err)
		}
		if len(decoded) > MaxSubscriptionBytes {
			return nil, ErrSubscriptionTooLarge
		}
		if decoded != trimmedRest {
			isAge = true
			meta, decoded = ParseHappBody(decoded, meta)
		}
	} else if isAge {
		return nil, ErrAdapterRequired
	}

	payload := strings.TrimSpace(strings.TrimPrefix(decoded, "\xef\xbb\xbf"))
	if payload == "" {
		return nil, ErrEmptySubscription
	}

	subID := strings.TrimSpace(opts.SubscriptionID)
	if subID == "" {
		subID = deriveSubscriptionID(opts.SourceURL, bodySHA256)
	}

	var configJSON string
	if strings.HasPrefix(payload, "[") || strings.HasPrefix(payload, "{") {
		configJSON = payload
	} else {
		if opts.Adapter == nil {
			return nil, ErrAdapterRequired
		}
		converted, err := opts.Adapter.ConvertShareLinksToXrayJSON(payload)
		if err != nil {
			return nil, fmt.Errorf("convert share links: %w", err)
		}
		if len(converted) > MaxSubscriptionBytes {
			return nil, ErrSubscriptionTooLarge
		}
		configJSON = converted
	}

	entries, dedupedRules, ruleIndex, err := parseConfigArrayJSON(configJSON, subID)
	if err != nil {
		return nil, err
	}

	rpcEntries := make([]rpc.ServerEntry, len(entries))
	for i, e := range entries {
		rpcEntries[i] = e.Entry
	}

	var lastUpdated *int64
	if opts.NowUnix > 0 {
		ts := opts.NowUnix
		lastUpdated = &ts
	}

	title := resolveSubscriptionTitle(meta.Title, opts.SourceURL)
	sub := rpc.Subscription{
		ID:                  subID,
		Title:               title,
		UpdateIntervalHours: meta.UpdateIntervalHours,
		LastUpdatedAtUnix:   lastUpdated,
		UserInfo:            meta.UserInfo,
		Announce:            meta.Announce,
		AnnounceHash:        meta.AnnounceHash,
		SubExpireEnabled:    meta.SubExpireEnabled,
		ExpireButtonLink:    meta.ExpireButtonLink,
		SupportURL:          meta.SupportURL,
		ProfileWebPageURL:   meta.ProfileWebPageURL,
		AlwaysHWIDEnabled:   meta.AlwaysHWIDEnabled,
		ProviderAppMode:     meta.ProviderAppMode,
		ProviderAppList:     meta.ProviderAppList,
		AutoconnectEnabled:  meta.AutoconnectEnabled,
		AutoconnectType:     meta.AutoconnectType,
		NoLimitXHTTP:        meta.NoLimitXHTTP,
		RoutingEnabled:      meta.RoutingEnabled,
		ColorProfile:        meta.ColorProfile,
		ProviderID:          meta.ProviderID,
		Entries:             rpcEntries,
	}

	return &ParsedSubscription{
		Subscription:   sub,
		Metadata:       meta,
		Entries:        entries,
		RoutingRules:   dedupedRules,
		RuleIndex:      ruleIndex,
		IsAgeEncrypted: isAge,
		BodySHA256:     bodySHA256,
	}, nil
}

func looksLikeAgePayload(s string) bool {
	return strings.HasPrefix(s, "-----BEGIN AGE ENCRYPTED FILE-----") ||
		strings.HasPrefix(s, "age-encryption.org/v1")
}

func deriveSubscriptionID(sourceURL, bodySHA256 string) string {
	h := sha256.New()
	if strings.TrimSpace(sourceURL) != "" {
		h.Write([]byte(strings.TrimSpace(sourceURL)))
	} else {
		h.Write([]byte(bodySHA256))
	}
	return "sub-" + hex.EncodeToString(h.Sum(nil)[:8])
}

func resolveSubscriptionTitle(rawTitle, sourceURL string) string {
	title := strings.TrimSpace(rawTitle)
	if title == "" && sourceURL != "" {
		if u, err := url.Parse(sourceURL); err == nil && u.Hostname() != "" {
			title = u.Hostname()
		}
	}
	if title == "" {
		title = "Subscription"
	}
	if utf8.RuneCountInString(title) <= MaxTitleRunes {
		return title
	}
	return truncateRunes(title, MaxTitleRunes)
}
