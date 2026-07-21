package store

import (
	"fmt"
	"strings"

	"github.com/static-site-builder/hugo-generator-api/internal/schema"
)

// PagePayload is a Page record ready for Hugo markdown generation.
type PagePayload struct {
	ID          int64
	Slug        string
	Body        string
	FrontMatter map[string]any
}

// PayloadFromRecord converts a ListRecords/GetRecord row (fm_* columns) into a PagePayload.
func PayloadFromRecord(def *schema.PageSchema, row map[string]any) (*PagePayload, error) {
	if def == nil {
		return nil, fmt.Errorf("schema is nil")
	}
	if row == nil {
		return nil, fmt.Errorf("record row is nil")
	}

	id, err := coerceInt64(row["id"])
	if err != nil {
		return nil, fmt.Errorf("record id: %w", err)
	}

	slug := ""
	if v, ok := row["slug"]; ok && v != nil {
		slug = fmt.Sprintf("%v", v)
	}

	body := ""
	if v, ok := row["body"]; ok && v != nil {
		body = fmt.Sprintf("%v", v)
	}

	fm := make(map[string]any, len(def.Fields))
	for _, f := range def.Fields {
		col := fieldColumnName(f.Name)
		raw, ok := row[col]
		if !ok || raw == nil {
			continue
		}
		coerced, err := coerceDBValue(f, raw)
		if err != nil {
			return nil, fmt.Errorf("field %q: %w", f.Name, err)
		}
		fm[f.Name] = coerced
	}

	return &PagePayload{
		ID:          id,
		Slug:        slug,
		Body:        body,
		FrontMatter: fm,
	}, nil
}

func coerceDBValue(f schema.FieldDef, v any) (any, error) {
	switch strings.ToLower(strings.TrimSpace(f.Type)) {
	case "bool":
		switch t := v.(type) {
		case bool:
			return t, nil
		case int64:
			return t != 0, nil
		case int:
			return t != 0, nil
		case float64:
			return t != 0, nil
		case string:
			return strings.EqualFold(t, "true") || t == "1", nil
		default:
			return nil, fmt.Errorf("expected bool-compatible value, got %T", v)
		}
	case "int":
		return coerceInt64(v)
	case "ref":
		// Already decoded by decodeRefFields when loaded via ListRecords/GetRecord.
		return v, nil
	default:
		// string, date — stored as TEXT
		switch t := v.(type) {
		case string:
			return t, nil
		default:
			return fmt.Sprintf("%v", v), nil
		}
	}
}

func coerceInt64(v any) (int64, error) {
	switch t := v.(type) {
	case int64:
		return t, nil
	case int:
		return int64(t), nil
	case float64:
		return int64(t), nil
	case nil:
		return 0, fmt.Errorf("missing")
	default:
		return 0, fmt.Errorf("expected integer, got %T", v)
	}
}
