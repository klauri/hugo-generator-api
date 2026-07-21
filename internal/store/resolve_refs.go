package store

import (
	"context"
	"fmt"
	"strconv"
	"strings"

	"github.com/static-site-builder/hugo-generator-api/internal/schema"
)

// ResolveFrontMatterRefs replaces numeric ref field values with target Page slugs
// so generated Hugo front matter matches what themes expect (e.g. departments: [programs]).
// Values that are already strings (slugs) are left unchanged.
func (s *Store) ResolveFrontMatterRefs(ctx context.Context, def *schema.PageSchema, fm map[string]any) (map[string]any, error) {
	if def == nil {
		return nil, fmt.Errorf("schema is nil")
	}
	out := make(map[string]any, len(fm))
	for k, v := range fm {
		out[k] = v
	}

	// Cache id→slug maps per target page_type within this call.
	caches := map[string]map[int64]string{}

	for _, f := range def.Fields {
		if !strings.EqualFold(f.Type, "ref") {
			continue
		}
		raw, ok := out[f.Name]
		if !ok || raw == nil {
			continue
		}
		target := strings.TrimSpace(f.RefPageType)
		if target == "" {
			return nil, fmt.Errorf("field %q: ref_page_type is required", f.Name)
		}
		idMap, ok := caches[target]
		if !ok {
			m, err := s.mapIDToSlug(ctx, target)
			if err != nil {
				return nil, fmt.Errorf("field %q: %w", f.Name, err)
			}
			idMap = m
			caches[target] = idMap
		}
		resolved, err := resolveRefValue(f, raw, idMap)
		if err != nil {
			return nil, fmt.Errorf("field %q: %w", f.Name, err)
		}
		out[f.Name] = resolved
	}
	return out, nil
}

func (s *Store) mapIDToSlug(ctx context.Context, pageType string) (map[int64]string, error) {
	rows, err := s.ListRecords(ctx, pageType, 0)
	if err != nil {
		return nil, err
	}
	out := make(map[int64]string, len(rows))
	for _, row := range rows {
		id, err := coerceInt64(row["id"])
		if err != nil {
			continue
		}
		slug := ""
		if v, ok := row["slug"]; ok && v != nil {
			slug = strings.TrimSpace(fmt.Sprintf("%v", v))
		}
		if slug == "" {
			// Fall back to title, then numeric id string.
			if title, ok := row[fieldColumnName("title")]; ok && title != nil {
				slug = strings.TrimSpace(fmt.Sprintf("%v", title))
			}
		}
		if slug == "" {
			slug = strconv.FormatInt(id, 10)
		}
		out[id] = slug
	}
	return out, nil
}

func resolveRefValue(f schema.FieldDef, raw any, idMap map[int64]string) (any, error) {
	if f.RefMany {
		return resolveRefMany(raw, idMap)
	}
	if s, ok := raw.(string); ok {
		return s, nil
	}
	id, err := coerceIntLikeLocal(raw)
	if err != nil {
		return nil, err
	}
	slug, ok := idMap[id]
	if !ok {
		return nil, fmt.Errorf("referenced id %d not found", id)
	}
	return slug, nil
}

func resolveRefMany(raw any, idMap map[int64]string) (any, error) {
	switch t := raw.(type) {
	case []string:
		return append([]string(nil), t...), nil
	case []int64:
		return slugsForIDs(t, idMap)
	case []int:
		ids := make([]int64, len(t))
		for i, x := range t {
			ids[i] = int64(x)
		}
		return slugsForIDs(ids, idMap)
	case []any:
		if len(t) == 0 {
			return []string{}, nil
		}
		// All strings already → keep
		allStr := true
		for _, x := range t {
			if _, ok := x.(string); !ok {
				allStr = false
				break
			}
		}
		if allStr {
			out := make([]string, len(t))
			for i, x := range t {
				out[i] = x.(string)
			}
			return out, nil
		}
		ids := make([]int64, 0, len(t))
		for i, x := range t {
			id, err := coerceIntLikeLocal(x)
			if err != nil {
				return nil, fmt.Errorf("element %d: %w", i, err)
			}
			ids = append(ids, id)
		}
		return slugsForIDs(ids, idMap)
	case nil:
		return nil, nil
	default:
		return nil, fmt.Errorf("expected array or string for ref, got %T", raw)
	}
}

func slugsForIDs(ids []int64, idMap map[int64]string) ([]string, error) {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		slug, ok := idMap[id]
		if !ok {
			return nil, fmt.Errorf("referenced id %d not found", id)
		}
		out = append(out, slug)
	}
	return out, nil
}

func coerceIntLikeLocal(v any) (int64, error) {
	switch t := v.(type) {
	case int:
		return int64(t), nil
	case int64:
		return t, nil
	case float64:
		return int64(t), nil
	case string:
		return strconv.ParseInt(strings.TrimSpace(t), 10, 64)
	default:
		return 0, fmt.Errorf("expected numeric id, got %T", v)
	}
}
