package store

import (
	"database/sql"
	"fmt"
)

func tableColumns(db *sql.DB, table string) (map[string]bool, error) {
	rows, err := db.Query(`PRAGMA table_info(` + quoteIdent(table) + `)`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make(map[string]bool)
	for rows.Next() {
		var cid int
		var name, ctype string
		var notnull, pk int
		var dflt sql.NullString
		if err := rows.Scan(&cid, &name, &ctype, &notnull, &dflt, &pk); err != nil {
			return nil, err
		}
		out[name] = true
	}
	return out, rows.Err()
}

func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS page_schemas (
			page_type TEXT PRIMARY KEY,
			json_definition TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS schema_table_registry (
			page_type TEXT NOT NULL,
			version INTEGER NOT NULL,
			sqlite_table TEXT NOT NULL,
			structure_fingerprint TEXT NOT NULL,
			created_at TEXT NOT NULL,
			PRIMARY KEY (page_type, version)
		);`,
		`CREATE TABLE IF NOT EXISTS themes (
			id TEXT PRIMARY KEY,
			name TEXT NOT NULL,
			version TEXT,
			source TEXT,
			storage_backend TEXT NOT NULL DEFAULT 'local',
			storage_uri TEXT NOT NULL,
			imported_at TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
		`CREATE TABLE IF NOT EXISTS site_settings (
			key TEXT PRIMARY KEY,
			value TEXT NOT NULL,
			updated_at TEXT NOT NULL
		);`,
	}
	for _, st := range stmts {
		if _, err := s.db.Exec(st); err != nil {
			return fmt.Errorf("migrate: %w", err)
		}
	}
	return s.ensurePageSchemaColumns()
}

func (s *Store) ensurePageSchemaColumns() error {
	cols, err := tableColumns(s.db, "page_schemas")
	if err != nil {
		return err
	}
	alters := []struct {
		name string
		sql  string
	}{
		{"current_version", `ALTER TABLE page_schemas ADD COLUMN current_version INTEGER NOT NULL DEFAULT 1`},
		{"current_table", `ALTER TABLE page_schemas ADD COLUMN current_table TEXT`},
		{"structure_fingerprint", `ALTER TABLE page_schemas ADD COLUMN structure_fingerprint TEXT`},
	}
	for _, a := range alters {
		if !cols[a.name] {
			if _, err := s.db.Exec(a.sql); err != nil {
				return fmt.Errorf("alter add %s: %w", a.name, err)
			}
			cols[a.name] = true
		}
	}
	return nil
}

func quoteIdent(name string) string {
	return `"` + escapeIdent(name) + `"`
}

func escapeIdent(name string) string {
	b := make([]rune, 0, len(name))
	for _, r := range name {
		if r == '"' {
			b = append(b, '"', '"')
		} else {
			b = append(b, r)
		}
	}
	return string(b)
}
