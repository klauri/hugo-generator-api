package theme

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"os"
	"path/filepath"
	"testing"
)

func TestImportFromPath_Directory(t *testing.T) {
	libRoot := t.TempDir()
	lib, err := NewLibrary(libRoot)
	if err != nil {
		t.Fatal(err)
	}
	src := writeMinimalTheme(t, t.TempDir(), "src-theme")

	res, err := lib.ImportFromPath(src, ImportOptions{ID: "my-theme", Replace: false})
	if err != nil {
		t.Fatal(err)
	}
	if !LooksLikeTheme(res.Dir) {
		t.Fatal("dest should look like theme")
	}
	if res.Meta.ID != "my-theme" || res.Meta.StorageBackend != BackendLocal {
		t.Fatalf("meta: %+v", res.Meta)
	}
	if res.Meta.Name != "Minimal Theme" {
		t.Fatalf("name from theme.toml: %q", res.Meta.Name)
	}
	if _, err := os.Stat(filepath.Join(res.Dir, "layouts", "index.html")); err != nil {
		t.Fatal(err)
	}

	_, err = lib.ImportFromPath(src, ImportOptions{ID: "my-theme"})
	if err == nil {
		t.Fatal("expected exists error without replace")
	}
	_, err = lib.ImportFromPath(src, ImportOptions{ID: "my-theme", Name: "Renamed", Replace: true})
	if err != nil {
		t.Fatal(err)
	}
}

func TestImportFromPath_ZipWithRootFolder(t *testing.T) {
	lib, err := NewLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	themeDir := writeMinimalTheme(t, t.TempDir(), "wrapped")
	zipPath := filepath.Join(t.TempDir(), "theme.zip")
	if err := zipDir(zipPath, filepath.Base(themeDir), themeDir); err != nil {
		t.Fatal(err)
	}

	res, err := lib.ImportFromPath(zipPath, ImportOptions{ID: "zip-theme", Source: "test-zip"})
	if err != nil {
		t.Fatal(err)
	}
	if !LooksLikeTheme(res.Dir) {
		t.Fatal("expected theme after unwrap")
	}
	if res.Meta.Source != "test-zip" {
		t.Fatalf("source: %q", res.Meta.Source)
	}
}

func TestImportFromPath_TarGz(t *testing.T) {
	lib, err := NewLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	themeDir := writeMinimalTheme(t, t.TempDir(), "tg")
	tarPath := filepath.Join(t.TempDir(), "theme.tar.gz")
	if err := tarGzDir(tarPath, themeDir); err != nil {
		t.Fatal(err)
	}
	res, err := lib.ImportFromPath(tarPath, ImportOptions{ID: "tar-theme"})
	if err != nil {
		t.Fatal(err)
	}
	if !LooksLikeTheme(res.Dir) {
		t.Fatal("expected theme")
	}
}

func TestImportFromPath_RejectsNonTheme(t *testing.T) {
	lib, err := NewLibrary(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	src := t.TempDir()
	_ = os.WriteFile(filepath.Join(src, "readme.txt"), []byte("hi"), 0o644)
	_, err = lib.ImportFromPath(src, ImportOptions{ID: "bad-theme"})
	if err == nil {
		t.Fatal("expected rejection")
	}
}

func TestSafeJoin_RejectsTraversal(t *testing.T) {
	dest := t.TempDir()
	if _, err := safeJoin(dest, "../evil"); err == nil {
		t.Fatal("expected error")
	}
}

func writeMinimalTheme(t *testing.T, parent, name string) string {
	t.Helper()
	dir := filepath.Join(parent, name)
	if err := os.MkdirAll(filepath.Join(dir, "layouts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "theme.toml"), []byte("name = \"Minimal Theme\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "layouts", "index.html"), []byte("{{ define \"main\" }}hi{{ end }}\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func zipDir(zipPath, rootName, srcDir string) error {
	f, err := os.Create(zipPath)
	if err != nil {
		return err
	}
	defer f.Close()
	w := zip.NewWriter(f)
	defer w.Close()
	return filepath.Walk(srcDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		name := filepath.ToSlash(filepath.Join(rootName, rel))
		if info.IsDir() {
			_, err := w.Create(name + "/")
			return err
		}
		zw, err := w.Create(name)
		if err != nil {
			return err
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		_, err = zw.Write(b)
		return err
	})
}

func tarGzDir(tarPath, srcDir string) error {
	f, err := os.Create(tarPath)
	if err != nil {
		return err
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	defer gz.Close()
	tw := tar.NewWriter(gz)
	defer tw.Close()
	return filepath.Walk(srcDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(srcDir, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		hdr, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		hdr.Name = filepath.ToSlash(rel)
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if info.IsDir() {
			return nil
		}
		b, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		_, err = tw.Write(b)
		return err
	})
}
