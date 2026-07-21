package schema

import (
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
)

func (f *FieldDef) coerceRefValue(v any) (any, error) {
	if f.RefMany {
		return coerceRefMany(v)
	}
	// Accept string slugs as-is; numeric IDs are also accepted.
	if s, ok := v.(string); ok {
		if _, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err != nil {
			return s, nil
		}
	}
	return coerceIntLike(v)
}

func coerceRefMany(v any) (any, error) {
	switch t := v.(type) {
	case nil:
		return nil, fmt.Errorf("expected non-nil array for ref_many")
	case []any:
		if len(t) == 0 {
			return []any{}, nil
		}
		// If any element is a non-numeric string, treat entire array as string slugs.
		hasStrings := false
		for _, x := range t {
			if s, ok := x.(string); ok {
				if _, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64); err != nil {
					hasStrings = true
					break
				}
			}
		}
		if hasStrings {
			out := make([]string, 0, len(t))
			for _, x := range t {
				out = append(out, fmt.Sprintf("%v", x))
			}
			return out, nil
		}
		out := make([]int64, 0, len(t))
		for i, x := range t {
			id, err := coerceIntLike(x)
			if err != nil {
				return nil, fmt.Errorf("element %d: %w", i, err)
			}
			out = append(out, id)
		}
		return out, nil
	case []int64:
		return append([]int64(nil), t...), nil
	case []string:
		return append([]string(nil), t...), nil
	case []int:
		out := make([]int64, len(t))
		for i, x := range t {
			out[i] = int64(x)
		}
		return out, nil
	case []float64:
		out := make([]int64, len(t))
		for i, x := range t {
			out[i] = int64(x)
		}
		return out, nil
	case json.RawMessage:
		var arr []any
		if err := json.Unmarshal(t, &arr); err != nil {
			return nil, err
		}
		return coerceRefMany(arr)
	case string:
		s := strings.TrimSpace(t)
		if s == "" {
			return []any{}, nil
		}
		var arr []any
		if err := json.Unmarshal([]byte(s), &arr); err != nil {
			return nil, fmt.Errorf("ref_many: expected JSON array: %w", err)
		}
		return coerceRefMany(arr)
	default:
		return nil, fmt.Errorf("ref_many: expected array, got %T", v)
	}
}

// RefIDsForValidation returns deduplicated numeric ids after CoerceValue for ref fields.
// String slug values are not validated against the target table (returns nil).
func RefIDsForValidation(f FieldDef, v any) ([]int64, error) {
	if !strings.EqualFold(f.Type, "ref") {
		return nil, nil
	}
	if !f.RefMany {
		if _, ok := v.(string); ok {
			return nil, nil
		}
		id, err := coerceIntLike(v)
		if err != nil {
			return nil, err
		}
		return []int64{id}, nil
	}
	switch ids := v.(type) {
	case []int64:
		return uniqInt64(ids), nil
	case []string:
		return nil, nil
	default:
		return nil, nil
	}
}

func uniqInt64(ids []int64) []int64 {
	if len(ids) <= 1 {
		return ids
	}
	seen := make(map[int64]struct{}, len(ids))
	out := make([]int64, 0, len(ids))
	for _, id := range ids {
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		out = append(out, id)
	}
	return out
}

func coerceIntLike(v any) (int64, error) {
	switch t := v.(type) {
	case int:
		return int64(t), nil
	case int64:
		return t, nil
	case float64:
		return int64(t), nil
	case json.Number:
		return t.Int64()
	case string:
		return strconv.ParseInt(strings.TrimSpace(t), 10, 64)
	default:
		return 0, fmt.Errorf("expected numeric id, got %T", v)
	}
}
