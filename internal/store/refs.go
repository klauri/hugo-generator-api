package store

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/static-site-builder/hugo-generator-api/internal/schema"
)

// ValidateReferenceFields checks that ref field values point at existing rows in the target schema’s current data table.
func (s *Store) ValidateReferenceFields(ctx context.Context, def *schema.PageSchema, fm map[string]any) error {
	for _, f := range def.Fields {
		if !strings.EqualFold(f.Type, "ref") {
			continue
		}
		v, ok := fm[f.Name]
		if !ok || v == nil {
			continue
		}
		ids, err := schema.RefIDsForValidation(f, v)
		if err != nil {
			return fmt.Errorf("field %q: %w", f.Name, err)
		}
		if len(ids) == 0 {
			continue
		}
		target := strings.TrimSpace(f.RefPageType)
		meta, err := s.GetSchemaWithStorage(ctx, target)
		if err != nil {
			return fmt.Errorf("field %q: unknown ref_page_type %q: %w", f.Name, target, err)
		}
		if meta.DataTable == "" {
			return fmt.Errorf("field %q: target schema %q has no data table", f.Name, target)
		}
		if err := s.ensureRecordIDsExist(ctx, meta.DataTable, ids); err != nil {
			return fmt.Errorf("field %q: %w", f.Name, err)
		}
	}
	return nil
}

func (s *Store) ensureRecordIDsExist(ctx context.Context, table string, ids []int64) error {
	if err := validateIdentifier(table); err != nil {
		return err
	}
	if len(ids) == 0 {
		return nil
	}
	ph := placeholders(len(ids))
	args := make([]any, len(ids))
	for i, id := range ids {
		args[i] = id
	}
	q := fmt.Sprintf(`SELECT COUNT(*) FROM %s WHERE id IN (%s)`, quoteIdent(table), ph)
	var n int
	if err := s.db.QueryRowContext(ctx, q, args...).Scan(&n); err != nil {
		return err
	}
	if n != len(ids) {
		return fmt.Errorf("one or more referenced record ids do not exist in table %s", table)
	}
	return nil
}

func decodeRefFields(def *schema.PageSchema, row map[string]any) {
	for _, f := range def.Fields {
		if !strings.EqualFold(f.Type, "ref") {
			continue
		}
		col := fieldColumnName(f.Name)
		raw, ok := row[col]
		if !ok || raw == nil {
			continue
		}
		s, ok := raw.(string)
		if !ok {
			continue
		}
		if !f.RefMany {
			var id int64
			if err := json.Unmarshal([]byte(s), &id); err != nil {
				var x float64
				if err2 := json.Unmarshal([]byte(s), &x); err2 == nil {
					row[col] = int64(x)
					continue
				}
				var str string
				if err3 := json.Unmarshal([]byte(s), &str); err3 == nil {
					row[col] = str
				}
				continue
			}
			row[col] = id
			continue
		}
		// Try numeric array first, then string array.
		var ids []int64
		if err := json.Unmarshal([]byte(s), &ids); err == nil {
			row[col] = ids
			continue
		}
		var strs []string
		if err := json.Unmarshal([]byte(s), &strs); err == nil {
			row[col] = strs
		}
	}
}
