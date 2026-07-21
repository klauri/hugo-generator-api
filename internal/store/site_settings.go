package store

import (
	"context"
	"database/sql"
	"errors"
	"strings"

	"github.com/static-site-builder/hugo-generator-api/internal/theme"
)

const settingSelectedThemeID = "selected_theme_id"

// GetSelectedThemeID returns the selected Theme id, or "" if none.
func (s *Store) GetSelectedThemeID(ctx context.Context) (string, error) {
	var v string
	err := s.db.QueryRowContext(ctx,
		`SELECT value FROM site_settings WHERE key = ?`, settingSelectedThemeID,
	).Scan(&v)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return "", nil
		}
		return "", err
	}
	return strings.TrimSpace(v), nil
}

// SetSelectedThemeID records which Theme is selected for the active site.
// themeID must already exist in themes (or be empty to clear).
func (s *Store) SetSelectedThemeID(ctx context.Context, themeID string) error {
	themeID = strings.TrimSpace(themeID)
	if themeID == "" {
		_, err := s.db.ExecContext(ctx, `DELETE FROM site_settings WHERE key = ?`, settingSelectedThemeID)
		return err
	}
	if err := theme.ValidateID(themeID); err != nil {
		return err
	}
	if _, err := s.GetTheme(ctx, themeID); err != nil {
		return err
	}
	now := theme.NowRFC3339()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO site_settings (key, value, updated_at) VALUES (?, ?, ?)
		 ON CONFLICT(key) DO UPDATE SET value = excluded.value, updated_at = excluded.updated_at`,
		settingSelectedThemeID, themeID, now,
	)
	return err
}

// GetSelectedTheme returns metadata for the selected Theme, or nil if none selected.
func (s *Store) GetSelectedTheme(ctx context.Context) (*theme.Meta, error) {
	id, err := s.GetSelectedThemeID(ctx)
	if err != nil {
		return nil, err
	}
	if id == "" {
		return nil, nil
	}
	return s.GetTheme(ctx, id)
}
