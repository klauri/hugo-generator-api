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

func TestResolveFrontMatterRefs_IDsToSlugs(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)

	dept := schema.PageSchema{
		PageType:      "department-page",
		ContentSubdir: "departments",
		IndexFile:     false,
		Fields: []schema.FieldDef{
			{Name: "title", Type: "string", Required: true},
		},
	}
	if _, err := st.UpsertSchema(ctx, &dept); err != nil {
		t.Fatal(err)
	}
	staff := schema.PageSchema{
		PageType:      "staff-member",
		ContentSubdir: "staff",
		IndexFile:     false,
		Fields: []schema.FieldDef{
			{Name: "title", Type: "string", Required: true},
			{Name: "departments", Type: "ref", Required: false, RefPageType: "department-page", RefMany: true},
		},
	}
	if _, err := st.UpsertSchema(ctx, &staff); err != nil {
		t.Fatal(err)
	}

	d1, err := st.InsertRecord(ctx, "department-page", strPtr("programs"), map[string]any{
		"title": "Programs",
	}, "")
	if err != nil {
		t.Fatal(err)
	}
	d2, err := st.InsertRecord(ctx, "department-page", strPtr("operations"), map[string]any{
		"title": "Operations",
	}, "")
	if err != nil {
		t.Fatal(err)
	}

	fm := map[string]any{
		"title":       "Alex Chen",
		"departments": []int64{d1, d2},
	}
	resolved, err := st.ResolveFrontMatterRefs(ctx, &staff, fm)
	if err != nil {
		t.Fatal(err)
	}
	slugs, ok := resolved["departments"].([]string)
	if !ok {
		t.Fatalf("departments type: %T (%v)", resolved["departments"], resolved["departments"])
	}
	if len(slugs) != 2 || slugs[0] != "programs" || slugs[1] != "operations" {
		t.Fatalf("slugs: %#v", slugs)
	}
	// Original map unchanged.
	if _, ok := fm["departments"].([]int64); !ok {
		t.Fatalf("original fm mutated: %#v", fm["departments"])
	}
}

func TestResolveFrontMatterRefs_LeavesStringSlugs(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)

	dept := schema.PageSchema{
		PageType:      "department-page",
		ContentSubdir: "departments",
		Fields:        []schema.FieldDef{{Name: "title", Type: "string", Required: true}},
	}
	if _, err := st.UpsertSchema(ctx, &dept); err != nil {
		t.Fatal(err)
	}
	staff := schema.PageSchema{
		PageType:      "staff-member",
		ContentSubdir: "staff",
		Fields: []schema.FieldDef{
			{Name: "title", Type: "string", Required: true},
			{Name: "departments", Type: "ref", RefPageType: "department-page", RefMany: true},
		},
	}
	if _, err := st.UpsertSchema(ctx, &staff); err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertRecord(ctx, "department-page", strPtr("programs"), map[string]any{"title": "Programs"}, ""); err != nil {
		t.Fatal(err)
	}

	resolved, err := st.ResolveFrontMatterRefs(ctx, &staff, map[string]any{
		"title":       "Alex",
		"departments": []string{"programs"},
	})
	if err != nil {
		t.Fatal(err)
	}
	slugs := resolved["departments"].([]string)
	if len(slugs) != 1 || slugs[0] != "programs" {
		t.Fatalf("%#v", slugs)
	}
}

func TestResolveFrontMatterRefs_MissingID(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)

	dept := schema.PageSchema{
		PageType:      "department-page",
		ContentSubdir: "departments",
		Fields:        []schema.FieldDef{{Name: "title", Type: "string", Required: true}},
	}
	if _, err := st.UpsertSchema(ctx, &dept); err != nil {
		t.Fatal(err)
	}
	staff := schema.PageSchema{
		PageType:      "staff-member",
		ContentSubdir: "staff",
		Fields: []schema.FieldDef{
			{Name: "title", Type: "string", Required: true},
			{Name: "dept", Type: "ref", RefPageType: "department-page", RefMany: false},
		},
	}
	if _, err := st.UpsertSchema(ctx, &staff); err != nil {
		t.Fatal(err)
	}

	_, err := st.ResolveFrontMatterRefs(ctx, &staff, map[string]any{
		"title": "X",
		"dept":  int64(999),
	})
	if err == nil {
		t.Fatal("expected error for missing id")
	}
}

func TestGenerateFromRecords_WritesResolvedRefSlugs(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)
	siteRoot := t.TempDir()

	dept := schema.PageSchema{
		PageType:      "department-page",
		ContentSubdir: "departments",
		Fields:        []schema.FieldDef{{Name: "title", Type: "string", Required: true}},
	}
	staff := schema.PageSchema{
		PageType:      "staff-member",
		ContentSubdir: "staff",
		Fields: []schema.FieldDef{
			{Name: "title", Type: "string", Required: true},
			{Name: "departments", Type: "ref", RefPageType: "department-page", RefMany: true},
		},
	}
	if _, err := st.UpsertSchema(ctx, &dept); err != nil {
		t.Fatal(err)
	}
	if _, err := st.UpsertSchema(ctx, &staff); err != nil {
		t.Fatal(err)
	}
	d1, err := st.InsertRecord(ctx, "department-page", strPtr("programs"), map[string]any{"title": "Programs"}, "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.InsertRecord(ctx, "staff-member", strPtr("alex-chen"), map[string]any{
		"title":       "Alex Chen",
		"departments": []any{float64(d1)},
	}, "Bio"); err != nil {
		t.Fatal(err)
	}

	rows, err := st.ListRecords(ctx, "staff-member", 0)
	if err != nil {
		t.Fatal(err)
	}
	payload, err := PayloadFromRecord(&staff, rows[0])
	if err != nil {
		t.Fatal(err)
	}
	fm, err := staff.ValidatePayload(payload.FrontMatter)
	if err != nil {
		t.Fatal(err)
	}
	fm, err = st.ResolveFrontMatterRefs(ctx, &staff, fm)
	if err != nil {
		t.Fatal(err)
	}
	path, err := generator.WritePage(siteRoot, &staff, payload.Slug, fm, payload.Body)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := string(raw)
	if !strings.Contains(text, "programs") {
		t.Fatalf("expected slug in front matter:\n%s", text)
	}
	if strings.Contains(text, "departments:\n    - 1") || strings.Contains(text, "departments: [1]") {
		t.Fatalf("still wrote numeric id:\n%s", text)
	}
	wantPath := filepath.Join(siteRoot, "content", "staff", "alex-chen.md")
	if path != wantPath {
		t.Fatalf("path: %s", path)
	}
}
