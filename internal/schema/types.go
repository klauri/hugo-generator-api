package schema

import (
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// PageSchema describes expected front matter and where generated markdown is written
// for a Hugo content page. It is loaded from JSON and stored in SQLite as JSON.
type PageSchema struct {
	PageType      string     `json:"page_type"`
	Description   string     `json:"description,omitempty"`
	ContentSubdir string     `json:"content_subdir"` // relative to site content/, e.g. "blog"
	IndexFile     bool       `json:"index_file"`     // true -> _index.md; false -> {slug}.md
	Fields        []FieldDef `json:"fields"`
}

type FieldDef struct {
	Name     string          `json:"name"`
	Type     string          `json:"type"` // string, date, bool, int, ref
	Required bool            `json:"required"`
	Default  json.RawMessage `json:"default,omitempty"`
	// Ref fields: reference row id(s) in another schema’s current data table (see ref_page_type).
	RefPageType string `json:"ref_page_type,omitempty"`
	RefMany     bool   `json:"ref_many,omitempty"`
}

func (p *PageSchema) ValidateDefinition() error {
	if strings.TrimSpace(p.PageType) == "" {
		return fmt.Errorf("page_type is required")
	}
	if strings.TrimSpace(p.ContentSubdir) == "" {
		return fmt.Errorf("content_subdir is required")
	}
	if strings.Contains(p.ContentSubdir, "..") || strings.HasPrefix(p.ContentSubdir, "/") || strings.HasPrefix(p.ContentSubdir, "\\") {
		return fmt.Errorf("content_subdir must be a relative path segment without '..'")
	}
	seen := make(map[string]struct{})
	for _, f := range p.Fields {
		if strings.TrimSpace(f.Name) == "" {
			return fmt.Errorf("field name cannot be empty")
		}
		key := strings.ToLower(strings.TrimSpace(f.Name))
		if _, ok := seen[key]; ok {
			return fmt.Errorf("duplicate field name %q", f.Name)
		}
		seen[key] = struct{}{}
		switch strings.ToLower(f.Type) {
		case "string", "date", "bool", "int", "ref":
		default:
			return fmt.Errorf("field %q: unknown type %q", f.Name, f.Type)
		}
		if strings.EqualFold(f.Type, "ref") && strings.TrimSpace(f.RefPageType) == "" {
			return fmt.Errorf("field %q: ref_page_type is required for type ref", f.Name)
		}
	}
	return nil
}

// ValidatePayload checks front_matter values against the schema and returns a normalized map.
func (p *PageSchema) ValidatePayload(frontMatter map[string]any) (map[string]any, error) {
	out := make(map[string]any)
	for k, v := range frontMatter {
		out[k] = v
	}
	for _, f := range p.Fields {
		name := f.Name
		raw, ok := out[name]
		if !ok || raw == nil {
			if len(f.Default) > 0 {
				var def any
				if err := json.Unmarshal(f.Default, &def); err != nil {
					return nil, fmt.Errorf("field %q: invalid default in schema: %w", name, err)
				}
				coerced, err := f.CoerceValue(def)
				if err != nil {
					return nil, fmt.Errorf("field %q default: %w", name, err)
				}
				out[name] = coerced
				continue
			}
			if f.Required {
				return nil, fmt.Errorf("missing required field %q", name)
			}
			continue
		}
		coerced, err := f.CoerceValue(raw)
		if err != nil {
			return nil, fmt.Errorf("field %q: %w", name, err)
		}
		out[name] = coerced
	}
	return out, nil
}

// CoerceValue normalizes a JSON/API value to the field’s logical Go type.
func (f *FieldDef) CoerceValue(v any) (any, error) {
	switch strings.ToLower(strings.TrimSpace(f.Type)) {
	case "string":
		switch t := v.(type) {
		case string:
			return t, nil
		case float64:
			return fmt.Sprintf("%.0f", t), nil
		default:
			return fmt.Sprintf("%v", v), nil
		}
	case "int":
		switch t := v.(type) {
		case int:
			return t, nil
		case int64:
			return int(t), nil
		case float64:
			return int(t), nil
		default:
			return nil, fmt.Errorf("expected number, got %T", v)
		}
	case "bool":
		switch t := v.(type) {
		case bool:
			return t, nil
		case string:
			return strings.EqualFold(t, "true"), nil
		default:
			return nil, fmt.Errorf("expected bool, got %T", v)
		}
	case "date":
		switch t := v.(type) {
		case string:
			tt, err := time.Parse("2006-01-02", strings.TrimSpace(t))
			if err != nil {
				return nil, fmt.Errorf("expected date YYYY-MM-DD: %w", err)
			}
			return tt.Format("2006-01-02"), nil
		default:
			return nil, fmt.Errorf("expected date string, got %T", v)
		}
	case "ref":
		return f.coerceRefValue(v)
	default:
		return nil, fmt.Errorf("unknown type %q", f.Type)
	}
}
