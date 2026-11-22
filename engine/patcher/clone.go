package patcher

import (
	"bytes"
	"encoding/json"
	"fmt"
)

// DeepCloneMap returns a deep copy of a generic JSON object tree.
func DeepCloneMap(src map[string]any) map[string]any {
	if src == nil {
		return nil
	}
	out := make(map[string]any, len(src))
	for k, v := range src {
		out[k] = DeepCloneValue(v)
	}
	return out
}

// DeepCloneValue recursively clones generic JSON values (maps, slices, and primitives).
func DeepCloneValue(v any) any {
	switch val := v.(type) {
	case nil:
		return nil
	case map[string]any:
		return DeepCloneMap(val)
	case []any:
		if val == nil {
			return nil
		}
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = DeepCloneValue(item)
		}
		return out
	case []string:
		if val == nil {
			return nil
		}
		out := make([]string, len(val))
		copy(out, val)
		return out
	case []int:
		if val == nil {
			return nil
		}
		out := make([]int, len(val))
		copy(out, val)
		return out
	case []map[string]any:
		if val == nil {
			return nil
		}
		out := make([]map[string]any, len(val))
		for i, item := range val {
			out[i] = DeepCloneMap(item)
		}
		return out
	default:
		return val
	}
}

// CanonicalJSON serializes a generic JSON tree with deterministic sorted map keys.
func CanonicalJSON(v any) ([]byte, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("canonical json marshal: %w", err)
	}
	var normalized any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if err := dec.Decode(&normalized); err != nil {
		return nil, fmt.Errorf("canonical json normalize: %w", err)
	}
	canonical, err := json.Marshal(normalized)
	if err != nil {
		return nil, fmt.Errorf("canonical json remarshal: %w", err)
	}
	return canonical, nil
}

// CanonicalEqual reports whether two generic JSON values serialize identically.
func CanonicalEqual(a, b any) (bool, error) {
	ca, err := CanonicalJSON(a)
	if err != nil {
		return false, err
	}
	cb, err := CanonicalJSON(b)
	if err != nil {
		return false, err
	}
	return bytes.Equal(ca, cb), nil
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func asSlice(v any) []any {
	switch s := v.(type) {
	case []any:
		return s
	case []string:
		if s == nil {
			return nil
		}
		out := make([]any, len(s))
		for i, item := range s {
			out[i] = item
		}
		return out
	case []map[string]any:
		if s == nil {
			return nil
		}
		out := make([]any, len(s))
		for i, item := range s {
			out[i] = item
		}
		return out
	default:
		return nil
	}
}

func asString(v any) string {
	s, _ := v.(string)
	return s
}

func ensureMap(parent map[string]any, key string) map[string]any {
	if existing := asMap(parent[key]); existing != nil {
		return existing
	}
	created := make(map[string]any)
	parent[key] = created
	return created
}
