// Package theme defines how Hugo Theme packages are stored on disk for this API.
//
// Layout (local backend):
//
//	{HUGO_GEN_THEMES_DIR}/
//	  {theme_id}/                 # one Theme; theme_id is the API identifier
//	    theme.toml                # optional Hugo theme metadata
//	    layouts/                  # Hugo layouts (required for a usable theme)
//	    static/
//	    assets/
//	    archetypes/
//	    …
//
// Each {theme_id}/ directory is a standard Hugo theme package (the same shape as
// a folder under a site’s themes/ directory). Import (T2.3) places files here;
// selection (T2.6) copies or links the package into the site’s themes/ tree.
//
// Optional S3 layout (T2.4) mirrors the same key prefix: themes/{theme_id}/…
package theme

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// DefaultRelativeRoot is used when HUGO_GEN_THEMES_DIR is unset.
const DefaultRelativeRoot = "theme-library"

// themeIDPat: lowercase letters, digits, hyphen, underscore; 1–64 chars.
var themeIDPat = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

// Library is the on-disk Theme store rooted at Root.
type Library struct {
	Root string
}

// NewLibrary returns a Library for an absolute or relative root path.
// The path is cleaned; it is not created until EnsureRoot is called.
func NewLibrary(root string) (*Library, error) {
	root = strings.TrimSpace(root)
	if root == "" {
		return nil, fmt.Errorf("theme library root is required")
	}
	abs, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	return &Library{Root: abs}, nil
}

// ValidateID checks that themeID is a safe directory name for the library.
func ValidateID(themeID string) error {
	id := strings.TrimSpace(themeID)
	if id == "" {
		return fmt.Errorf("theme id is required")
	}
	if id != strings.ToLower(id) {
		return fmt.Errorf("theme id must be lowercase")
	}
	if strings.Contains(id, "..") || strings.ContainsAny(id, `/\`) {
		return fmt.Errorf("theme id must not contain path separators")
	}
	if !themeIDPat.MatchString(id) {
		return fmt.Errorf("theme id must match %s", themeIDPat.String())
	}
	return nil
}

// Dir returns the absolute path to {root}/{theme_id}/.
func (l *Library) Dir(themeID string) (string, error) {
	if err := ValidateID(themeID); err != nil {
		return "", err
	}
	dir := filepath.Join(l.Root, themeID)
	// Ensure the joined path stays under Root (defense in depth).
	rel, err := filepath.Rel(l.Root, dir)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("theme path escapes library root")
	}
	return dir, nil
}

// EnsureRoot creates the library root directory if it does not exist.
func (l *Library) EnsureRoot() error {
	return os.MkdirAll(l.Root, 0o755)
}

// Exists reports whether {root}/{theme_id} exists as a directory.
func (l *Library) Exists(themeID string) (bool, error) {
	dir, err := l.Dir(themeID)
	if err != nil {
		return false, err
	}
	info, err := os.Stat(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return false, nil
		}
		return false, err
	}
	return info.IsDir(), nil
}

// ListIDs returns sorted theme_id values for immediate child directories of Root.
// Non-directories and invalid ids are skipped.
func (l *Library) ListIDs() ([]string, error) {
	entries, err := os.ReadDir(l.Root)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var ids []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		name := e.Name()
		if err := ValidateID(name); err != nil {
			continue
		}
		ids = append(ids, name)
	}
	sort.Strings(ids)
	return ids, nil
}

// LooksLikeTheme reports whether dir contains typical Hugo theme markers
// (theme.toml and/or a layouts/ directory). Used by import validation later.
func LooksLikeTheme(dir string) bool {
	if info, err := os.Stat(filepath.Join(dir, "layouts")); err == nil && info.IsDir() {
		return true
	}
	for _, name := range []string{"theme.toml", "theme.yaml", "theme.yml"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}
