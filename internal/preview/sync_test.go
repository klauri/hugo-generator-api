package preview

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSyncMirrorsAndRemovesOrphans(t *testing.T) {
	src := t.TempDir()
	dst := t.TempDir()
	mustWrite(t, filepath.Join(src, "index.html"), "<html>home</html>")
	mustWrite(t, filepath.Join(src, "blog", "a", "index.html"), "<html>a</html>")
	mustWrite(t, filepath.Join(dst, "stale.html"), "gone")

	res, err := Sync(src, dst)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "ready" || res.Files != 2 {
		t.Fatalf("%+v", res)
	}
	assertContains(t, filepath.Join(dst, "index.html"), "home")
	assertContains(t, filepath.Join(dst, "blog", "a", "index.html"), "a")
	if _, err := os.Stat(filepath.Join(dst, "stale.html")); !os.IsNotExist(err) {
		t.Fatalf("stale.html should be removed: %v", err)
	}
}

func TestInspect(t *testing.T) {
	dir := t.TempDir()
	st := Inspect(dir, "http://localhost:8081")
	if st.Status != "empty" {
		t.Fatalf("%+v", st)
	}
	mustWrite(t, filepath.Join(dir, "index.html"), "x")
	st = Inspect(dir, "http://localhost:8081/")
	if st.Status != "ready" || !st.HasIndex || st.PreviewURL != "http://localhost:8081" {
		t.Fatalf("%+v", st)
	}
}

func TestEnsurePlaceholder(t *testing.T) {
	dir := t.TempDir()
	if err := EnsurePlaceholder(dir); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(filepath.Join(dir, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "No preview yet") {
		t.Fatalf("%s", b)
	}
	// second call should not overwrite
	mustWrite(t, filepath.Join(dir, "index.html"), "kept")
	if err := EnsurePlaceholder(dir); err != nil {
		t.Fatal(err)
	}
	assertContains(t, filepath.Join(dir, "index.html"), "kept")
}

func mustWrite(t *testing.T, path, body string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func assertContains(t *testing.T, path, want string) {
	t.Helper()
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), want) {
		t.Fatalf("%s: want %q in %q", path, want, b)
	}
}
