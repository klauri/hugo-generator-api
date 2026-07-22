// Package preview copies Hugo build output into a directory served by the preview nginx.
package preview

import (
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Env names.
const (
	EnvDir = "PREVIEW_DIR" // local path the API writes (e.g. /data/preview)
	EnvURL = "PREVIEW_URL" // browser-facing base URL (e.g. http://localhost:8081)
)

// Result summarizes a preview sync.
type Result struct {
	Status     string `json:"status"` // ready | failed | disabled
	SourcePath string `json:"source_path,omitempty"`
	PreviewDir string `json:"preview_dir,omitempty"`
	PreviewURL string `json:"preview_url,omitempty"`
	Files      int    `json:"files,omitempty"`
	Duration   string `json:"duration,omitempty"`
	Error      string `json:"error,omitempty"`
}

// Status describes the current preview directory without syncing.
type Status struct {
	Status     string `json:"status"` // ready | empty | disabled
	PreviewDir string `json:"preview_dir,omitempty"`
	PreviewURL string `json:"preview_url,omitempty"`
	Files      int    `json:"files,omitempty"`
	HasIndex   bool   `json:"has_index"`
}

// Sync mirrors sourceDir into destDir (replace contents; remove orphans under dest).
func Sync(sourceDir, destDir string) (Result, error) {
	start := time.Now()
	res := Result{
		SourcePath: sourceDir,
		PreviewDir: destDir,
	}
	sourceDir = filepath.Clean(strings.TrimSpace(sourceDir))
	destDir = filepath.Clean(strings.TrimSpace(destDir))
	if sourceDir == "" || destDir == "" {
		res.Status = "failed"
		return res, fmt.Errorf("source and destination are required")
	}
	if sourceDir == destDir {
		res.Status = "failed"
		return res, fmt.Errorf("preview dir must differ from build output dir")
	}
	info, err := os.Stat(sourceDir)
	if err != nil {
		res.Status = "failed"
		return res, fmt.Errorf("source: %w", err)
	}
	if !info.IsDir() {
		res.Status = "failed"
		return res, fmt.Errorf("source is not a directory")
	}

	if err := os.MkdirAll(destDir, 0o755); err != nil {
		res.Status = "failed"
		return res, err
	}

	// Build set of relative paths that should exist after sync.
	keep := map[string]struct{}{}
	files := 0
	err = filepath.WalkDir(sourceDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		rel, err := filepath.Rel(sourceDir, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		keep[filepath.ToSlash(rel)] = struct{}{}
		destPath := filepath.Join(destDir, rel)
		if d.IsDir() {
			return os.MkdirAll(destPath, 0o755)
		}
		if err := copyFile(path, destPath); err != nil {
			return err
		}
		files++
		return nil
	})
	if err != nil {
		res.Status = "failed"
		return res, err
	}

	// Remove files/dirs in dest that are not in source (mirror).
	_ = filepath.WalkDir(destDir, func(path string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		rel, err := filepath.Rel(destDir, path)
		if err != nil || rel == "." {
			return nil
		}
		key := filepath.ToSlash(rel)
		if _, ok := keep[key]; ok {
			return nil
		}
		// Also keep if any parent prefix... actually if file missing from keep, delete.
		// For directories: delete if not in keep (source didn't have this dir).
		_ = os.RemoveAll(path)
		if d.IsDir() {
			return fs.SkipDir
		}
		return nil
	})

	res.Status = "ready"
	res.Files = files
	res.Duration = time.Since(start).Round(time.Millisecond).String()
	return res, nil
}

func copyFile(src, dst string) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer out.Close()

	if _, err := io.Copy(out, in); err != nil {
		return err
	}
	return out.Close()
}

// Inspect reports whether the preview dir has content.
func Inspect(previewDir, previewURL string) Status {
	st := Status{
		PreviewDir: previewDir,
		PreviewURL: strings.TrimRight(strings.TrimSpace(previewURL), "/"),
	}
	if strings.TrimSpace(previewDir) == "" {
		st.Status = "disabled"
		return st
	}
	info, err := os.Stat(previewDir)
	if err != nil || !info.IsDir() {
		st.Status = "empty"
		return st
	}
	files := 0
	_ = filepath.WalkDir(previewDir, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		files++
		return nil
	})
	st.Files = files
	if _, err := os.Stat(filepath.Join(previewDir, "index.html")); err == nil {
		st.HasIndex = true
	}
	if files == 0 {
		st.Status = "empty"
	} else {
		st.Status = "ready"
	}
	return st
}

// EnsurePlaceholder writes a minimal index if the preview dir has no index.html.
func EnsurePlaceholder(previewDir string) error {
	previewDir = filepath.Clean(strings.TrimSpace(previewDir))
	if previewDir == "" {
		return nil
	}
	if err := os.MkdirAll(previewDir, 0o755); err != nil {
		return err
	}
	index := filepath.Join(previewDir, "index.html")
	if _, err := os.Stat(index); err == nil {
		return nil
	}
	html := `<!DOCTYPE html>
<html lang="en">
<head><meta charset="utf-8"><title>Site preview</title></head>
<body>
  <h1>No preview yet</h1>
  <p>Run <code>POST /api/v1/build</code> to generate the site, then refresh this page.</p>
</body>
</html>
`
	return os.WriteFile(index, []byte(html), 0o644)
}
