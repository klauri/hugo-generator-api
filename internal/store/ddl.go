package store

import (
	"context"
	"database/sql"
	"fmt"
	"strings"

	"github.com/static-site-builder/hugo-generator-api/internal/schema"
)

func fieldColumnName(fieldName string) string {
	return "fm_" + sqlSafeSegment(fieldName)
}

func createDataTableTx(ctx context.Context, tx *sql.Tx, tbl string, def *schema.PageSchema) error {
	if err := validateIdentifier(tbl); err != nil {
		return err
	}
	var b strings.Builder
	fmt.Fprintf(&b, "CREATE TABLE %s (\n", quoteIdent(tbl))
	b.WriteString("  id INTEGER PRIMARY KEY AUTOINCREMENT,\n")
	b.WriteString("  slug TEXT,\n")
	b.WriteString("  body TEXT,\n")
	b.WriteString("  created_at TEXT NOT NULL")
	for _, f := range def.Fields {
		col := fieldColumnName(f.Name)
		if err := validateIdentifier(col); err != nil {
			return fmt.Errorf("field %q: %w", f.Name, err)
		}
		typ := sqliteFieldType(f.Type)
		line := fmt.Sprintf(",\n  %s %s", quoteIdent(col), typ)
		if f.Required {
			line += " NOT NULL"
		}
		b.WriteString(line)
	}
	b.WriteString("\n)")
	_, err := tx.ExecContext(ctx, b.String())
	return err
}

func sqliteFieldType(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "int":
		return "INTEGER"
	case "bool":
		return "INTEGER"
	case "date", "string", "ref":
		return "TEXT"
	default:
		return "TEXT"
	}
}

func validateIdentifier(name string) error {
	if name == "" {
		return fmt.Errorf("empty identifier")
	}
	for _, r := range name {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '_' {
			continue
		}
		return fmt.Errorf("invalid identifier %q", name)
	}
	return nil
}
