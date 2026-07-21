package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"

	"github.com/static-site-builder/hugo-generator-api/internal/schema"

	_ "modernc.org/sqlite"
)

type Store struct {
	db *sql.DB
}

func Open(dsn string) (*Store, error) {
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, err
	}
	if err := db.Ping(); err != nil {
		_ = db.Close()
		return nil, err
	}
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, err
	}
	return s, nil
}

func (s *Store) Close() error {
	return s.db.Close()
}

func (s *Store) GetSchema(ctx context.Context, pageType string) (*schema.PageSchema, error) {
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
	return &def, nil
}

// ListSchemas returns schema definitions only (no storage metadata).
func (s *Store) ListSchemas(ctx context.Context) ([]schema.PageSchema, error) {
	items, err := s.ListSchemaItems(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]schema.PageSchema, len(items))
	for i := range items {
		out[i] = items[i].Schema
	}
	return out, nil
}
