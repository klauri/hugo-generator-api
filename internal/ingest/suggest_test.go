package ingest

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSuggestSchemas_AlignedPageTypes(t *testing.T) {
	root := t.TempDir()
	blog := filepath.Join(root, "blog")
	if err := os.MkdirAll(blog, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(blog, "_index.md"), []byte("---\ntitle: Blog\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(blog, "hello.md"), []byte("---\ntitle: Hello\ndate: 2026-03-01\n---\nHi\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	schemas, err := SuggestSchemas(root)
	if err != nil {
		t.Fatal(err)
	}
	byType := map[string]bool{}
	for _, s := range schemas {
		if err := s.ValidateDefinition(); err != nil {
			t.Fatal(err)
		}
		byType[s.PageType] = true
	}
	if !byType["blog-post"] || !byType["section-index-blog"] {
		t.Fatalf("%#v", byType)
	}
}
