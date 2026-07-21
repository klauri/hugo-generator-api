package store

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/static-site-builder/hugo-generator-api/internal/generator"
	"github.com/static-site-builder/hugo-generator-api/internal/schema"
)

func TestPayloadFromRecord_CoercesDBTypes(t *testing.T) {
	def := exampleBlogSchema()
	row := map[string]any{
		"id":         int64(7),
		"slug":       "pool-opens",
		"body":       "Bring a towel.",
		"created_at": "2026-01-01T00:00:00Z",
		"fm_title":   "Pool opens Monday",
		"fm_date":    "2026-06-01",
		"fm_draft":   int64(0),
	}

	p, err := PayloadFromRecord(&def, row)
	if err != nil {
		t.Fatal(err)
	}
	if p.ID != 7 || p.Slug != "pool-opens" || p.Body != "Bring a towel." {
		t.Fatalf("payload meta: %+v", p)
	}
	if p.FrontMatter["title"] != "Pool opens Monday" {
		t.Fatalf("title: %v", p.FrontMatter["title"])
	}
	if p.FrontMatter["date"] != "2026-06-01" {
		t.Fatalf("date: %v", p.FrontMatter["date"])
	}
	draft, ok := p.FrontMatter["draft"].(bool)
	if !ok || draft {
		t.Fatalf("draft: %v (%T)", p.FrontMatter["draft"], p.FrontMatter["draft"])
	}
}

func TestGenerateFromRecords_WritesMarkdownFiles(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)
	siteRoot := t.TempDir()

	def := exampleBlogSchema()
	if _, err := st.UpsertSchema(ctx, &def); err != nil {
		t.Fatal(err)
	}
	indexDef := schema.PageSchema{
		PageType:      "blog-index",
		ContentSubdir: "blog",
		IndexFile:     true,
		Fields: []schema.FieldDef{
			{Name: "title", Type: "string", Required: true},
		},
	}
	if _, err := st.UpsertSchema(ctx, &indexDef); err != nil {
		t.Fatal(err)
	}

	slug1 := "announce-earth-day"
	slug2 := "pool-opens"
	id1, err := st.InsertRecord(ctx, "blog-post", &slug1, map[string]any{
		"title": "Earth day",
		"date":  "2026-04-03",
		"draft": false,
	}, "Meet at 9 a.m.")
	if err != nil {
		t.Fatal(err)
	}
	id2, err := st.InsertRecord(ctx, "blog-post", &slug2, map[string]any{
		"title": "Pool opens",
		"date":  "2026-06-01",
	}, "Bring sunscreen.")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertRecord(ctx, "blog-index", nil, map[string]any{
		"title": "Blog",
	}, "Welcome."); err != nil {
		t.Fatal(err)
	}

	// Simulate the bulk-generate loop for blog-post only.
	rows, err := st.ListRecords(ctx, "blog-post", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 2 {
		t.Fatalf("records: %d", len(rows))
	}

	written := 0
	for _, row := range rows {
		payload, err := PayloadFromRecord(&def, row)
		if err != nil {
			t.Fatal(err)
		}
		fm, err := def.ValidatePayload(payload.FrontMatter)
		if err != nil {
			t.Fatal(err)
		}
		path, err := generator.WritePage(siteRoot, &def, payload.Slug, fm, payload.Body)
		if err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		text := string(raw)
		if !strings.HasPrefix(text, "---\n") {
			t.Fatalf("missing front matter fence in %s", path)
		}
		if !strings.Contains(text, "title:") {
			t.Fatalf("missing title in %s:\n%s", path, text)
		}
		written++
		_ = id1
		_ = id2
	}
	if written != 2 {
		t.Fatalf("written %d", written)
	}

	earthPath := filepath.Join(siteRoot, "content", "blog", "announce-earth-day.md")
	if _, err := os.Stat(earthPath); err != nil {
		t.Fatal(err)
	}

	indexRows, err := st.ListRecords(ctx, "blog-index", 0)
	if err != nil {
		t.Fatal(err)
	}
	p, err := PayloadFromRecord(&indexDef, indexRows[0])
	if err != nil {
		t.Fatal(err)
	}
	fm, err := indexDef.ValidatePayload(p.FrontMatter)
	if err != nil {
		t.Fatal(err)
	}
	indexPath, err := generator.WritePage(siteRoot, &indexDef, p.Slug, fm, p.Body)
	if err != nil {
		t.Fatal(err)
	}
	wantIndex := filepath.Join(siteRoot, "content", "blog", "_index.md")
	if indexPath != wantIndex {
		t.Fatalf("index path: got %q want %q", indexPath, wantIndex)
	}
}

func TestPayloadFromRecord_RefField(t *testing.T) {
	def := schema.PageSchema{
		PageType:      "staff-member",
		ContentSubdir: "staff",
		Fields: []schema.FieldDef{
			{Name: "title", Type: "string", Required: true},
			{Name: "departments", Type: "ref", Required: false, RefPageType: "department-page", RefMany: true},
		},
	}
	row := map[string]any{
		"id":             int64(3),
		"slug":           "ada-lovelace",
		"body":           "",
		"fm_title":       "Ada Lovelace",
		"fm_departments": []int64{1, 2},
	}
	p, err := PayloadFromRecord(&def, row)
	if err != nil {
		t.Fatal(err)
	}
	deps, ok := p.FrontMatter["departments"].([]int64)
	if !ok || len(deps) != 2 {
		t.Fatalf("departments: %v (%T)", p.FrontMatter["departments"], p.FrontMatter["departments"])
	}
}
