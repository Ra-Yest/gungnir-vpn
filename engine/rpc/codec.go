package rpc

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/url"
	"strings"
)

var (
	ErrMessageTooLarge = errors.New("rpc: message exceeds 256 KiB limit")
	ErrForbiddenField  = errors.New("rpc: forbidden field 'rawJson' in IPC payload")
	ErrInvalidJSONRPC  = errors.New("rpc: invalid JSON-RPC 2.0 envelope")
	ErrUnknownMethod   = errors.New("rpc: unknown RPC method")
	ErrUnknownEvent    = errors.New("rpc: unknown IPC event type")
	ErrInvalidPayload  = errors.New("rpc: invalid payload")
	ErrInvalidURL      = errors.New("rpc: external URL must use https:// scheme")
)

// CheckMessageSize enforces the 256 KiB IPC message limit (ADR-006 / TDD Rule 3).
func CheckMessageSize(data []byte) error {
	if len(data) > MaxMessageBytes {
		return fmt.Errorf("%w: %d > %d", ErrMessageTooLarge, len(data), MaxMessageBytes)
	}
	return nil
}

// CheckNoForbiddenFields rejects any JSON tree containing a "rawJson" property (ADR-006 / TDD Rule 3).
func CheckNoForbiddenFields(data []byte) error {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil
	}
	var root any
	if err := json.Unmarshal(trimmed, &root); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidPayload, err)
	}
	return scanForbiddenKeys(root)
}

func scanForbiddenKeys(node any) error {
	switch v := node.(type) {
	case map[string]any:
		for key, child := range v {
			if strings.EqualFold(key, "rawJson") {
				return ErrForbiddenField
			}
			if err := scanForbiddenKeys(child); err != nil {
				return err
			}
		}
	case []any:
		for _, elem := range v {
			if err := scanForbiddenKeys(elem); err != nil {
				return err
			}
		}
	}
	return nil
}

// MarshalMessage serializes v to JSON while enforcing the 256 KiB limit and no-rawJson invariant.
func MarshalMessage(v any) ([]byte, error) {
	data, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	if err := CheckMessageSize(data); err != nil {
		return nil, err
	}
	if err := CheckNoForbiddenFields(data); err != nil {
		return nil, err
	}
	return data, nil
}

// DecodeStrict unmarshals a single JSON object into dst rejecting unknown fields and trailing data.
func DecodeStrict(data []byte, dst any) error {
	if err := CheckMessageSize(data); err != nil {
		return err
	}
	if err := CheckNoForbiddenFields(data); err != nil {
		return err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidPayload, err)
	}
	if err := dec.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		return fmt.Errorf("%w: trailing tokens after JSON value", ErrInvalidPayload)
	}
	return nil
}

// ParseRequest parses and validates an incoming JSON-RPC 2.0 request against engine.schema.json constraints.
func ParseRequest(data []byte) (RpcRequest, error) {
	var req RpcRequest
	if err := DecodeStrict(data, &req); err != nil {
		return RpcRequest{}, err
	}
	if req.JSONRPC != JSONRPCVersion {
		return RpcRequest{}, fmt.Errorf("%w: jsonrpc must be %q", ErrInvalidJSONRPC, JSONRPCVersion)
	}
	if req.ID == "" || len(req.ID) > 128 {
		return RpcRequest{}, fmt.Errorf("%w: id must be 1..128 bytes", ErrInvalidJSONRPC)
	}
	if !IsValidMethod(req.Method) {
		return RpcRequest{}, fmt.Errorf("%w: %q", ErrUnknownMethod, req.Method)
	}
	if len(req.SessionToken) > 256 {
		return RpcRequest{}, fmt.Errorf("%w: sessionToken exceeds 256 bytes", ErrInvalidJSONRPC)
	}
	if len(req.Params) > 0 && bytes.TrimSpace(req.Params)[0] != '{' {
		return RpcRequest{}, fmt.Errorf("%w: params must be a JSON object", ErrInvalidPayload)
	}
	return req, nil
}

// DecodeParams decodes request params strictly into T (treats absent params as `{}`).
func DecodeParams[T any](req RpcRequest) (T, error) {
	var out T
	raw := bytes.TrimSpace(req.Params)
	if len(raw) == 0 {
		raw = []byte("{}")
	}
	if err := DecodeStrict(raw, &out); err != nil {
		return out, err
	}
	return out, nil
}

// EncodeResponse encodes a JSON-RPC 2.0 success response with size and rawJson guards.
func EncodeResponse(id string, result any) ([]byte, error) {
	if id == "" || len(id) > 128 {
		return nil, fmt.Errorf("%w: id must be 1..128 bytes", ErrInvalidJSONRPC)
	}
	rawResult, err := MarshalMessage(result)
	if err != nil {
		return nil, err
	}
	resp := RpcResponse{
		JSONRPC: JSONRPCVersion,
		ID:      id,
		Result:  rawResult,
	}
	return MarshalMessage(resp)
}

// EncodeError encodes a JSON-RPC 2.0 error response with size and rawJson guards.
func EncodeError(id string, code int64, message string, reasonCode *string, details string) ([]byte, error) {
	if id == "" || len(id) > 128 {
		return nil, fmt.Errorf("%w: id must be 1..128 bytes", ErrInvalidJSONRPC)
	}
	resp := RpcResponse{
		JSONRPC: JSONRPCVersion,
		ID:      id,
		Error: &RpcError{
			Code:       code,
			Message:    message,
			ReasonCode: reasonCode,
			Details:    details,
		},
	}
	return MarshalMessage(resp)
}

// EncodeEvent encodes a monotonic seq EventEnvelope with size and rawJson guards.
func EncodeEvent(seq int64, eventType EventType, payload any) ([]byte, error) {
	if seq < 1 {
		return nil, fmt.Errorf("%w: event seq must be >= 1", ErrInvalidPayload)
	}
	if !eventType.IsValid() {
		return nil, fmt.Errorf("%w: %q", ErrUnknownEvent, eventType)
	}
	rawPayload, err := MarshalMessage(payload)
	if err != nil {
		return nil, err
	}
	env := EventEnvelope{
		Seq:     seq,
		Type:    eventType,
		Payload: rawPayload,
	}
	return MarshalMessage(env)
}

// ParseEvent parses and validates an EventEnvelope with monotonic seq >= 1 and known EventType.
func ParseEvent(data []byte) (EventEnvelope, error) {
	var env EventEnvelope
	if err := DecodeStrict(data, &env); err != nil {
		return EventEnvelope{}, err
	}
	if env.Seq < 1 {
		return EventEnvelope{}, fmt.Errorf("%w: event seq must be >= 1", ErrInvalidPayload)
	}
	if !env.Type.IsValid() {
		return EventEnvelope{}, fmt.Errorf("%w: %q", ErrUnknownEvent, env.Type)
	}
	if len(env.Payload) == 0 || bytes.TrimSpace(env.Payload)[0] != '{' {
		return EventEnvelope{}, fmt.Errorf("%w: event payload must be a JSON object", ErrInvalidPayload)
	}
	return env, nil
}

// ValidateExternalHTTPSURL enforces strict https:// scheme validation for Happ external links (TDD Delta §3.2).
func ValidateExternalHTTPSURL(raw string) error {
	trimmed := strings.TrimSpace(raw)
	if trimmed == "" || strings.HasPrefix(trimmed, `\\`) {
		return ErrInvalidURL
	}
	u, err := url.Parse(trimmed)
	if err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidURL, err)
	}
	if !strings.EqualFold(u.Scheme, "https") || u.Host == "" {
		return ErrInvalidURL
	}
	return nil
}
