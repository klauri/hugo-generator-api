package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/static-site-builder/hugo-generator-api/internal/schema"
)

// InsertRecord validates front matter, inserts a row into the current version table for pageType, and returns the new id.
func (s *Store) InsertRecord(ctx context.Context, pageType string, slug *string, frontMatter map[string]any, body string) (int64, error) {
	def, err := s.GetSchema(ctx, pageType)
	if err != nil {
		return 0, err
	}
	item, err := s.GetSchemaWithStorage(ctx, pageType)
	if err != nil {
		return 0, err
	}
	if item.DataTable == "" {
		return 0, fmt.Errorf("no data table for page_type %q; re-save the schema", pageType)
	}
	if err := validateIdentifier(item.DataTable); err != nil {
		return 0, err
	}

	fm, err := def.ValidatePayload(frontMatter)
	if err != nil {
		return 0, err
	}
	if err := s.ValidateReferenceFields(ctx, def, fm); err != nil {
		return 0, err
	}

	var slugVal any
	if slug != nil {
		slugVal = *slug
	} else {
		slugVal = nil
	}

	now := time.Now().UTC().Format(time.RFC3339)
	cols := []string{`slug`, `body`, `created_at`}
	args := []any{slugVal, body, now}
	for _, f := range def.Fields {
		cols = append(cols, fieldColumnName(f.Name))
		v, ok := fm[f.Name]
		if !ok {
			v = nil
		}
		rv, err := recordDBValue(f, v)
		if err != nil {
			return 0, err
		}
		args = append(args, rv)
	}

	placeholders := placeholders(len(args))
	query := fmt.Sprintf(
		`INSERT INTO %s (%s) VALUES (%s)`,
		quoteIdent(item.DataTable),
		joinQuotedidents(cols),
		placeholders,
	)

	res, err := s.db.ExecContext(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	id, err := res.LastInsertId()
	if err != nil {
		return 0, err
	}
	return id, nil
}

func recordDBValue(f schema.FieldDef, v any) (any, error) {
	if v == nil {
		return nil, nil
	}
	switch strings.ToLower(strings.TrimSpace(f.Type)) {
	case "ref":
		b, err := json.Marshal(v)
		if err != nil {
			return nil, err
		}
		return string(b), nil
	case "bool":
		switch t := v.(type) {
		case bool:
			if t {
				return 1, nil
			}
			return 0, nil
		default:
			return v, nil
		}
	default:
		return v, nil
	}
}

func joinQuotedidents(cols []string) string {
	parts := make([]string, len(cols))
	for i, c := range cols {
		parts[i] = quoteIdent(c)
	}
	out := ""
	for i, p := range parts {
		if i > 0 {
			out += ", "
		}
		out += p
	}
	return out
}

func placeholders(n int) string {
	s := ""
	for i := 0; i < n; i++ {
		if i > 0 {
			s += ", "
		}
		s += "?"
	}
	return s
}

// ListRecords returns rows from the data table for pageType. Use version > 0 to read a historical table from the registry.
func (s *Store) ListRecords(ctx context.Context, pageType string, version int) ([]map[string]any, error) {
	def, err := s.GetSchema(ctx, pageType)
	if err != nil {
		return nil, err
	}
	tbl, err := s.resolveDataTable(ctx, pageType, version)
	if err != nil {
		return nil, err
	}
	if err := validateIdentifier(tbl); err != nil {
		return nil, err
	}
	q := fmt.Sprintf(`SELECT * FROM %s ORDER BY id`, quoteIdent(tbl))
	rows, err := s.db.QueryContext(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	var out []map[string]any
	for rows.Next() {
		raw := make([]any, len(cols))
		ptrs := make([]any, len(cols))
		for i := range raw {
			ptrs[i] = &raw[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		row := make(map[string]any, len(cols))
		for i, c := range cols {
			row[c] = scanAny(raw[i])
		}
		decodeRefFields(def, row)
		out = append(out, row)
	}
	return out, rows.Err()
}

func scanAny(v any) any {
	if v == nil {
		return nil
	}
	switch t := v.(type) {
	case []byte:
		return string(t)
	default:
		return t
	}
}

func (s *Store) resolveDataTable(ctx context.Context, pageType string, version int) (string, error) {
	if version <= 0 {
		item, err := s.GetSchemaWithStorage(ctx, pageType)
		if err != nil {
			return "", err
		}
		if item.DataTable == "" {
			return "", fmt.Errorf("no data table for page_type %q", pageType)
		}
		return item.DataTable, nil
	}
	var tbl string
	err := s.db.QueryRowContext(ctx,
		`SELECT sqlite_table FROM schema_table_registry WHERE page_type = ? AND version = ?`,
		pageType, version,
	).Scan(&tbl)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", fmt.Errorf("unknown version %d for page_type %q", version, pageType)
		}
		return "", err
	}
	return tbl, nil
}

// MapSlugToID returns a slug→id mapping for all records in the current version table of pageType.
func (s *Store) MapSlugToID(ctx context.Context, pageType string) (map[string]int64, error) {
	tbl, err := s.resolveDataTable(ctx, pageType, 0)
	if err != nil {
		return nil, err
	}
	if err := validateIdentifier(tbl); err != nil {
		return nil, err
	}
	rows, err := s.db.QueryContext(ctx,
		fmt.Sprintf(`SELECT id, slug FROM %s WHERE slug IS NOT NULL AND slug != ''`, quoteIdent(tbl)),
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]int64)
	for rows.Next() {
		var id int64
		var slug string
		if err := rows.Scan(&id, &slug); err != nil {
			return nil, err
		}
		out[slug] = id
	}
	return out, rows.Err()
}

// RegistryEntry describes one versioned physical table.
type RegistryEntry struct {
	PageType    string `json:"page_type"`
	Version     int    `json:"version"`
	SQLiteTable string `json:"sqlite_table"`
	Fingerprint string `json:"structure_fingerprint"`
	CreatedAt   string `json:"created_at"`
}

// ListRegistry returns all version → table mappings for a page type.
func (s *Store) ListRegistry(ctx context.Context, pageType string) ([]RegistryEntry, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT page_type, version, sqlite_table, structure_fingerprint, created_at
		 FROM schema_table_registry WHERE page_type = ? ORDER BY version`,
		pageType,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []RegistryEntry
	for rows.Next() {
		var e RegistryEntry
		if err := rows.Scan(&e.PageType, &e.Version, &e.SQLiteTable, &e.Fingerprint, &e.CreatedAt); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

// GetRecord fetches one row by id from the current or specified version table.
func (s *Store) GetRecord(ctx context.Context, pageType string, version int, id int64) (map[string]any, error) {
	def, err := s.GetSchema(ctx, pageType)
	if err != nil {
		return nil, err
	}
	tbl, err := s.resolveDataTable(ctx, pageType, version)
	if err != nil {
		return nil, err
	}
	if err := validateIdentifier(tbl); err != nil {
		return nil, err
	}
	cols, err := rowColumns(ctx, s.db, tbl)
	if err != nil {
		return nil, err
	}
	q := fmt.Sprintf(`SELECT * FROM %s WHERE id = ?`, quoteIdent(tbl))
	row := s.db.QueryRowContext(ctx, q, id)
	raw := make([]any, len(cols))
	ptrs := make([]any, len(cols))
	for i := range raw {
		ptrs[i] = &raw[i]
	}
	if err := row.Scan(ptrs...); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("record %d not found", id)
		}
		return nil, err
	}
	out := make(map[string]any, len(cols))
	for i, c := range cols {
		out[c] = scanAny(raw[i])
	}
	decodeRefFields(def, out)
	return out, nil
}

func rowColumns(ctx context.Context, db *sql.DB, table string) ([]string, error) {
	// Validate table name is identifier-safe (callers use resolveDataTable).
	rows, err := db.QueryContext(ctx, fmt.Sprintf(`PRAGMA table_info(%s)`, quoteIdent(table)))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var cols []string
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		cols = append(cols, name)
	}
	return cols, rows.Err()
}
