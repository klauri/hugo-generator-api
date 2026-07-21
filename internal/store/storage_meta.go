package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/static-site-builder/hugo-generator-api/internal/schema"
)

// SchemaListItem is a stored schema plus versioning / table metadata.
type SchemaListItem struct {
	Schema      schema.PageSchema `json:"schema"`
	Version     int               `json:"version"`
	DataTable   string            `json:"data_table,omitempty"`
	Fingerprint string            `json:"structure_fingerprint,omitempty"`
}

// UpsertSchemaResult describes what happened after saving a schema definition.
type UpsertSchemaResult struct {
	PageType          string `json:"page_type"`
	Version           int    `json:"version"`
	DataTable         string `json:"data_table"`
	NewVersionCreated bool   `json:"new_version_created"`
}

type pageSchemaRow struct {
	jsonDef     string
	version     int
	currentTbl  sql.NullString
	fingerprint sql.NullString
}

func (s *Store) readPageSchemaRow(ctx context.Context, pageType string) (pageSchemaRow, error) {
	var r pageSchemaRow
	err := s.db.QueryRowContext(ctx,
		`SELECT json_definition,
			COALESCE(current_version, 1),
			current_table,
			structure_fingerprint
		 FROM page_schemas WHERE page_type = ?`,
		pageType,
	).Scan(&r.jsonDef, &r.version, &r.currentTbl, &r.fingerprint)
	return r, err
}

// UpsertSchema saves the JSON definition and ensures a versioned SQLite data table exists.
// When the field structure (name/type/required) changes, version is incremented and a new table is created.
func (s *Store) UpsertSchema(ctx context.Context, def *schema.PageSchema) (*UpsertSchemaResult, error) {
	if err := def.ValidateDefinition(); err != nil {
		return nil, err
	}
	newFP := schema.FieldStructureFingerprint(def.Fields)
	b, err := json.Marshal(def)
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC().Format(time.RFC3339)

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	var res UpsertSchemaResult
	res.PageType = def.PageType

	row, err := readPageSchemaRowTx(ctx, tx, def.PageType)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return nil, err
	}

	if errors.Is(err, sql.ErrNoRows) {
		ver := 1
		tbl := dataTableName(def.PageType, ver)
		if err := createDataTableTx(ctx, tx, tbl, def); err != nil {
			return nil, err
		}
		if err := insertRegistryTx(ctx, tx, def.PageType, ver, tbl, newFP, now); err != nil {
			return nil, err
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO page_schemas (page_type, json_definition, updated_at, current_version, current_table, structure_fingerprint)
			 VALUES (?, ?, ?, ?, ?, ?)`,
			def.PageType, string(b), now, ver, tbl, newFP,
		); err != nil {
			return nil, err
		}
		res.Version, res.DataTable = ver, tbl
		res.NewVersionCreated = true
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		return &res, nil
	}

	oldFP := ""
	if row.fingerprint.Valid {
		oldFP = row.fingerprint.String
	}
	oldTbl := ""
	if row.currentTbl.Valid {
		oldTbl = row.currentTbl.String
	}

	needsNewTable := oldTbl == "" || oldFP == "" || oldFP != newFP
	if !needsNewTable {
		if _, err := tx.ExecContext(ctx,
			`UPDATE page_schemas SET json_definition = ?, updated_at = ? WHERE page_type = ?`,
			string(b), now, def.PageType,
		); err != nil {
			return nil, err
		}
		if err := tx.Commit(); err != nil {
			return nil, err
		}
		res.Version = row.version
		res.DataTable = oldTbl
		res.NewVersionCreated = false
		return &res, nil
	}

	newVer := row.version + 1
	if oldTbl == "" {
		newVer = 1
	}
	tbl := dataTableName(def.PageType, newVer)
	if err := createDataTableTx(ctx, tx, tbl, def); err != nil {
		return nil, err
	}
	if err := insertRegistryTx(ctx, tx, def.PageType, newVer, tbl, newFP, now); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx,
		`UPDATE page_schemas SET json_definition = ?, updated_at = ?, current_version = ?, current_table = ?, structure_fingerprint = ?
		 WHERE page_type = ?`,
		string(b), now, newVer, tbl, newFP, def.PageType,
	); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	res.Version, res.DataTable = newVer, tbl
	res.NewVersionCreated = true
	return &res, nil
}

func readPageSchemaRowTx(ctx context.Context, tx *sql.Tx, pageType string) (pageSchemaRow, error) {
	var r pageSchemaRow
	err := tx.QueryRowContext(ctx,
		`SELECT json_definition,
			COALESCE(current_version, 1),
			current_table,
			structure_fingerprint
		 FROM page_schemas WHERE page_type = ?`,
		pageType,
	).Scan(&r.jsonDef, &r.version, &r.currentTbl, &r.fingerprint)
	return r, err
}

func insertRegistryTx(ctx context.Context, tx *sql.Tx, pageType string, ver int, tbl, fp, created string) error {
	_, err := tx.ExecContext(ctx,
		`INSERT INTO schema_table_registry (page_type, version, sqlite_table, structure_fingerprint, created_at)
		 VALUES (?, ?, ?, ?, ?)
		 ON CONFLICT(page_type, version) DO UPDATE SET
		   sqlite_table = excluded.sqlite_table,
		   structure_fingerprint = excluded.structure_fingerprint`,
		pageType, ver, tbl, fp, created,
	)
	return err
}

// GetSchemaWithStorage returns the JSON schema and storage metadata.
func (s *Store) GetSchemaWithStorage(ctx context.Context, pageType string) (*SchemaListItem, error) {
	row, err := s.readPageSchemaRow(ctx, pageType)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("unknown page_type %q", pageType)
		}
		return nil, err
	}
	var def schema.PageSchema
	if err := json.Unmarshal([]byte(row.jsonDef), &def); err != nil {
		return nil, err
	}
	fp := ""
	if row.fingerprint.Valid {
		fp = row.fingerprint.String
	}
	tbl := ""
	if row.currentTbl.Valid {
		tbl = row.currentTbl.String
	}
	return &SchemaListItem{
		Schema:      def,
		Version:     row.version,
		DataTable:   tbl,
		Fingerprint: fp,
	}, nil
}

// ListSchemaItems lists all schemas with storage metadata.
func (s *Store) ListSchemaItems(ctx context.Context) ([]SchemaListItem, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT json_definition,
			COALESCE(current_version, 1),
			current_table,
			structure_fingerprint
		 FROM page_schemas ORDER BY page_type`,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []SchemaListItem
	for rows.Next() {
		var raw string
		var ver int
		var tbl, fp sql.NullString
		if err := rows.Scan(&raw, &ver, &tbl, &fp); err != nil {
			return nil, err
		}
		var def schema.PageSchema
		if err := json.Unmarshal([]byte(raw), &def); err != nil {
			return nil, err
		}
		item := SchemaListItem{Schema: def, Version: ver}
		if tbl.Valid {
			item.DataTable = tbl.String
		}
		if fp.Valid {
			item.Fingerprint = fp.String
		}
		out = append(out, item)
	}
	return out, rows.Err()
}

// DeleteSchemaResult describes the outcome of removing a schema.
type DeleteSchemaResult struct {
	PageType      string   `json:"page_type"`
	Mode          string   `json:"mode"`
	TablesDropped []string `json:"tables_dropped,omitempty"`
	TablesKept    []string `json:"tables_kept,omitempty"`
}

// DeleteSchema removes a schema definition. When purge is true, all versioned
// data tables are dropped; when false ("archive"), only the metadata rows are
// removed and the data tables are left intact for manual inspection.
func (s *Store) DeleteSchema(ctx context.Context, pageType string, purge bool) (*DeleteSchemaResult, error) {
	_, err := s.readPageSchemaRow(ctx, pageType)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("unknown page_type %q", pageType)
		}
		return nil, err
	}

	referrers, err := s.findIncomingRefs(ctx, pageType)
	if err != nil {
		return nil, err
	}
	if len(referrers) > 0 {
		return nil, fmt.Errorf("cannot delete %q: referenced by schema(s) %s", pageType, strings.Join(referrers, ", "))
	}

	tables, err := s.listDataTables(ctx, pageType)
	if err != nil {
		return nil, err
	}

	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback() }()

	mode := "archive"
	res := &DeleteSchemaResult{PageType: pageType}

	if purge {
		mode = "delete"
		for _, tbl := range tables {
			if err := validateIdentifier(tbl); err != nil {
				return nil, err
			}
			if _, err := tx.ExecContext(ctx, fmt.Sprintf(`DROP TABLE IF EXISTS %s`, quoteIdent(tbl))); err != nil {
				return nil, fmt.Errorf("drop table %s: %w", tbl, err)
			}
		}
		res.TablesDropped = tables
	} else {
		res.TablesKept = tables
	}

	if _, err := tx.ExecContext(ctx, `DELETE FROM schema_table_registry WHERE page_type = ?`, pageType); err != nil {
		return nil, err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM page_schemas WHERE page_type = ?`, pageType); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}

	res.Mode = mode
	return res, nil
}

// findIncomingRefs returns page_types whose schemas have ref fields pointing at pageType.
func (s *Store) findIncomingRefs(ctx context.Context, pageType string) ([]string, error) {
	items, err := s.ListSchemaItems(ctx)
	if err != nil {
		return nil, err
	}
	var refs []string
	for _, item := range items {
		if item.Schema.PageType == pageType {
			continue
		}
		for _, f := range item.Schema.Fields {
			if strings.EqualFold(f.Type, "ref") && strings.EqualFold(strings.TrimSpace(f.RefPageType), pageType) {
				refs = append(refs, item.Schema.PageType)
				break
			}
		}
	}
	return refs, nil
}

// listDataTables returns all SQLite table names registered for a page type.
func (s *Store) listDataTables(ctx context.Context, pageType string) ([]string, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT sqlite_table FROM schema_table_registry WHERE page_type = ? ORDER BY version`,
		pageType,
	)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var tbl string
		if err := rows.Scan(&tbl); err != nil {
			return nil, err
		}
		out = append(out, tbl)
	}
	return out, rows.Err()
}

func dataTableName(pageType string, version int) string {
	return "d_" + sqlSafeSegment(pageType) + "_v" + strconv.Itoa(version)
}

func sqlSafeSegment(s string) string {
	s = strings.TrimSpace(strings.ToLower(s))
	if s == "" {
		return "page_type"
	}
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '_':
			b.WriteRune(r)
		case r == '-', r == ' ', r == '.':
			b.WriteRune('_')
		}
	}
	if b.Len() == 0 {
		return "page_type"
	}
	return b.String()
}
