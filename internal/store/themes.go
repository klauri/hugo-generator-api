package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"strings"

	"github.com/static-site-builder/hugo-generator-api/internal/theme"
)

// UpsertTheme inserts or updates Theme metadata. Does not touch files on disk.
func (s *Store) UpsertTheme(ctx context.Context, meta *theme.Meta) (*theme.Meta, error) {
	if err := meta.Validate(); err != nil {
		return nil, err
	}
	now := theme.NowRFC3339()
	importedAt := strings.TrimSpace(meta.ImportedAt)
	if importedAt == "" {
		importedAt = now
	}

	_, err := s.db.ExecContext(ctx,
		`INSERT INTO themes (id, name, version, source, storage_backend, storage_uri, imported_at, updated_at)
		 VALUES (?, ?, ?, ?, ?, ?, ?, ?)
		 ON CONFLICT(id) DO UPDATE SET
		   name = excluded.name,
		   version = excluded.version,
		   source = excluded.source,
		   storage_backend = excluded.storage_backend,
		   storage_uri = excluded.storage_uri,
		   updated_at = excluded.updated_at`,
		meta.ID,
		strings.TrimSpace(meta.Name),
		nullEmpty(meta.Version),
		nullEmpty(meta.Source),
		meta.StorageBackend,
		strings.TrimSpace(meta.StorageURI),
		importedAt,
		now,
	)
	if err != nil {
		return nil, err
	}
	return s.GetTheme(ctx, meta.ID)
}

// GetTheme returns Theme metadata by id.
func (s *Store) GetTheme(ctx context.Context, id string) (*theme.Meta, error) {
	if err := theme.ValidateID(id); err != nil {
		return nil, err
	}
	row := s.db.QueryRowContext(ctx,
		`SELECT id, name, version, source, storage_backend, storage_uri, imported_at, updated_at
		 FROM themes WHERE id = ?`, id)
	m, err := scanTheme(row)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, fmt.Errorf("unknown theme id %q", id)
		}
		return nil, err
	}
	return m, nil
}

// ListThemes returns all Theme metadata ordered by id.
func (s *Store) ListThemes(ctx context.Context) ([]theme.Meta, error) {
	rows, err := s.db.QueryContext(ctx,
		`SELECT id, name, version, source, storage_backend, storage_uri, imported_at, updated_at
		 FROM themes ORDER BY id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []theme.Meta
	for rows.Next() {
		m, err := scanTheme(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, *m)
	}
	return out, rows.Err()
}

// DeleteTheme removes Theme metadata. Does not delete files on disk.
func (s *Store) DeleteTheme(ctx context.Context, id string) error {
	if err := theme.ValidateID(id); err != nil {
		return err
	}
	res, err := s.db.ExecContext(ctx, `DELETE FROM themes WHERE id = ?`, id)
	if err != nil {
		return err
	}
	n, err := res.RowsAffected()
	if err != nil {
		return err
	}
	if n == 0 {
		return fmt.Errorf("unknown theme id %q", id)
	}
	return nil
}

type scannable interface {
	Scan(dest ...any) error
}

func scanTheme(row scannable) (*theme.Meta, error) {
	var m theme.Meta
	var version, source, updated sql.NullString
	if err := row.Scan(
		&m.ID, &m.Name, &version, &source, &m.StorageBackend, &m.StorageURI, &m.ImportedAt, &updated,
	); err != nil {
		return nil, err
	}
	if version.Valid {
		m.Version = version.String
	}
	if source.Valid {
		m.Source = source.String
	}
	if updated.Valid {
		m.UpdatedAt = updated.String
	}
	return &m, nil
}

func nullEmpty(s string) any {
	s = strings.TrimSpace(s)
	if s == "" {
		return nil
	}
	return s
}
