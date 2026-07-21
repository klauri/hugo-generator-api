package theme

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// ImportOptions configures a Theme import into the library.
type ImportOptions struct {
	ID      string
	Name    string // optional; defaults to theme.toml name or id
	Version string
	Source  string // origin label stored in metadata (defaults to source path)
	Replace bool   // if true, overwrite an existing theme_id directory
}

// ImportResult is the on-disk destination plus suggested Meta fields (not yet persisted).
type ImportResult struct {
	Dir  string
	Meta Meta
}

// ImportFromPath imports a Theme from a .zip, .tar.gz/.tgz, or an existing directory
// into {library}/{id}/. Does not write SQLite metadata — callers should UpsertTheme.
func (l *Library) ImportFromPath(srcPath string, opts ImportOptions) (*ImportResult, error) {
	if err := ValidateID(opts.ID); err != nil {
		return nil, err
	}
	srcPath = filepath.Clean(strings.TrimSpace(srcPath))
	if srcPath == "" {
		return nil, fmt.Errorf("source path is required")
	}
	info, err := os.Stat(srcPath)
	if err != nil {
		return nil, fmt.Errorf("source: %w", err)
	}

	dest, err := l.Dir(opts.ID)
	if err != nil {
		return nil, err
	}
	exists, err := l.Exists(opts.ID)
	if err != nil {
		return nil, err
	}
	if exists {
		if !opts.Replace {
			return nil, fmt.Errorf("theme %q already exists (set replace=true to overwrite)", opts.ID)
		}
		if err := os.RemoveAll(dest); err != nil {
			return nil, fmt.Errorf("remove existing theme: %w", err)
		}
	}
	if err := l.EnsureRoot(); err != nil {
		return nil, err
	}

	staging, err := os.MkdirTemp(l.Root, ".import-"+opts.ID+"-*")
	if err != nil {
		return nil, err
	}
	defer func() { _ = os.RemoveAll(staging) }()

	switch {
	case info.IsDir():
		if err := copyTree(srcPath, staging); err != nil {
			return nil, err
		}
	case isZip(srcPath):
		if err := extractZip(srcPath, staging); err != nil {
			return nil, err
		}
	case isTarGz(srcPath):
		if err := extractTarGz(srcPath, staging); err != nil {
			return nil, err
		}
	default:
		return nil, fmt.Errorf("unsupported source %q (need directory, .zip, or .tar.gz)", srcPath)
	}

	themeRoot, err := resolveThemeRoot(staging)
	if err != nil {
		return nil, err
	}

	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return nil, err
	}
	if err := copyTree(themeRoot, dest); err != nil {
		_ = os.RemoveAll(dest)
		return nil, fmt.Errorf("install theme: %w", err)
	}

	if !LooksLikeTheme(dest) {
		_ = os.RemoveAll(dest)
		return nil, fmt.Errorf("imported files do not look like a Hugo theme (need layouts/ or theme.toml)")
	}

	name := strings.TrimSpace(opts.Name)
	if name == "" {
		name = readThemeName(dest)
	}
	if name == "" {
		name = opts.ID
	}
	source := strings.TrimSpace(opts.Source)
	if source == "" {
		source = srcPath
	}
	now := NowRFC3339()
	meta := Meta{
		ID:             opts.ID,
		Name:           name,
		Version:        strings.TrimSpace(opts.Version),
		Source:         source,
		StorageBackend: BackendLocal,
		StorageURI:     dest,
		ImportedAt:     now,
		UpdatedAt:      now,
	}
	return &ImportResult{Dir: dest, Meta: meta}, nil
}

func isZip(path string) bool {
	return strings.HasSuffix(strings.ToLower(path), ".zip")
}

func isTarGz(path string) bool {
	lower := strings.ToLower(path)
	return strings.HasSuffix(lower, ".tar.gz") || strings.HasSuffix(lower, ".tgz")
}

// resolveThemeRoot returns the directory that contains the theme package.
// If staging has a single subdirectory and that looks like a theme (or staging
// itself does not), unwrap the single root folder (common for zip downloads).
func resolveThemeRoot(staging string) (string, error) {
	if LooksLikeTheme(staging) {
		return staging, nil
	}
	entries, err := os.ReadDir(staging)
	if err != nil {
		return "", err
	}
	var dirs []string
	for _, e := range entries {
		name := e.Name()
		if name == "__MACOSX" {
			continue
		}
		if e.IsDir() {
			dirs = append(dirs, filepath.Join(staging, name))
		}
	}
	if len(dirs) == 1 && LooksLikeTheme(dirs[0]) {
		return dirs[0], nil
	}
	if LooksLikeTheme(staging) {
		return staging, nil
	}
	if len(dirs) == 1 {
		return dirs[0], nil
	}
	return staging, nil
}

func extractZip(zipPath, dest string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer r.Close()
	for _, f := range r.File {
		if err := extractZipFile(dest, f); err != nil {
			return err
		}
	}
	return nil
}

func extractZipFile(dest string, f *zip.File) error {
	target, err := safeJoin(dest, f.Name)
	if err != nil {
		return err
	}
	if f.FileInfo().IsDir() {
		return os.MkdirAll(target, 0o755)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, f.Mode())
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, rc)
	return err
}

func extractTarGz(path, dest string) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			return err
		}
		target, err := safeJoin(dest, hdr.Name)
		if err != nil {
			return err
		}
		switch hdr.Typeflag {
		case tar.TypeDir:
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
		case tar.TypeReg, tar.TypeRegA:
			if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
				return err
			}
			out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, os.FileMode(hdr.Mode))
			if err != nil {
				return err
			}
			if _, err := io.Copy(out, tr); err != nil {
				_ = out.Close()
				return err
			}
			if err := out.Close(); err != nil {
				return err
			}
		default:
			// skip symlinks / others for safety
		}
	}
	return nil
}

func safeJoin(dest, name string) (string, error) {
	// Zip/tar entries use forward slashes; clean and reject escapes.
	name = strings.ReplaceAll(name, "\\", "/")
	name = strings.TrimPrefix(name, "/")
	if name == "" || name == "." {
		return dest, nil
	}
	cleaned := filepath.Clean(filepath.FromSlash(name))
	if cleaned == ".." || strings.HasPrefix(cleaned, ".."+string(os.PathSeparator)) {
		return "", fmt.Errorf("illegal path in archive: %q", name)
	}
	target := filepath.Join(dest, cleaned)
	rel, err := filepath.Rel(dest, target)
	if err != nil || strings.HasPrefix(rel, "..") {
		return "", fmt.Errorf("illegal path in archive: %q", name)
	}
	return target, nil
}

func copyTree(src, dst string) error {
	return filepath.Walk(src, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return os.MkdirAll(dst, 0o755)
		}
		target := filepath.Join(dst, rel)
		if info.IsDir() {
			return os.MkdirAll(target, 0o755)
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil // skip symlinks
		}
		in, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		return os.WriteFile(target, in, info.Mode().Perm())
	})
}

// readThemeName pulls name = "..." from theme.toml if present.
func readThemeName(dir string) string {
	raw, err := os.ReadFile(filepath.Join(dir, "theme.toml"))
	if err != nil {
		return ""
	}
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "name") {
			continue
		}
		_, rest, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		rest = strings.TrimSpace(rest)
		rest = strings.Trim(rest, `"'`)
		return strings.TrimSpace(rest)
	}
	return ""
}
