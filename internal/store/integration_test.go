package store

import (
	"context"
	"encoding/json"
	"sort"
	"testing"

	"github.com/static-site-builder/hugo-generator-api/internal/schema"
)

// Example schema matching sample-site blog posts (see schemas/blog-post.json).
func exampleBlogSchema() schema.PageSchema {
	return schema.PageSchema{
		PageType:      "blog-post",
		Description:   "Blog article",
		ContentSubdir: "blog",
		IndexFile:     false,
		Fields: []schema.FieldDef{
			{Name: "title", Type: "string", Required: true},
			{Name: "date", Type: "date", Required: true},
			{Name: "draft", Type: "bool", Required: false, Default: json.RawMessage(`false`)},
		},
	}
}

func TestUpsertSchema_FirstSave_CreatesV1TableAndRegistry(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)

	def := exampleBlogSchema()
	res, err := st.UpsertSchema(ctx, &def)
	if err != nil {
		t.Fatal(err)
	}
	if res.Version != 1 {
		t.Fatalf("version: got %d want 1", res.Version)
	}
	if res.DataTable != "d_blog_post_v1" {
		t.Fatalf("data_table: got %q want d_blog_post_v1", res.DataTable)
	}
	if !res.NewVersionCreated {
		t.Fatal("NewVersionCreated should be true on first save")
	}

	reg, err := st.ListRegistry(ctx, "blog-post")
	if err != nil {
		t.Fatal(err)
	}
	if len(reg) != 1 || reg[0].Version != 1 || reg[0].SQLiteTable != "d_blog_post_v1" {
		t.Fatalf("registry: %+v", reg)
	}

	item, err := st.GetSchemaWithStorage(ctx, "blog-post")
	if err != nil {
		t.Fatal(err)
	}
	if item.Version != 1 || item.DataTable != "d_blog_post_v1" || item.Fingerprint == "" {
		t.Fatalf("GetSchemaWithStorage: %+v", item)
	}
	if item.Schema.PageType != "blog-post" {
		t.Fatalf("schema page_type: %q", item.Schema.PageType)
	}
}

func TestUpsertSchema_SameFieldShape_UpdatesJSONOnly(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)

	def := exampleBlogSchema()
	if _, err := st.UpsertSchema(ctx, &def); err != nil {
		t.Fatal(err)
	}

	def.Description = "Updated description only — field shape unchanged"
	res, err := st.UpsertSchema(ctx, &def)
	if err != nil {
		t.Fatal(err)
	}
	if res.NewVersionCreated {
		t.Fatal("NewVersionCreated should be false when fingerprint unchanged")
	}
	if res.Version != 1 || res.DataTable != "d_blog_post_v1" {
		t.Fatalf("got version=%d table=%q", res.Version, res.DataTable)
	}

	got, err := st.GetSchema(ctx, "blog-post")
	if err != nil {
		t.Fatal(err)
	}
	if got.Description != def.Description {
		t.Fatalf("description not updated: %q", got.Description)
	}
}

func TestUpsertSchema_FieldStructureChange_BumpsVersion(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)

	def := exampleBlogSchema()
	if _, err := st.UpsertSchema(ctx, &def); err != nil {
		t.Fatal(err)
	}

	def.Fields = append(def.Fields, schema.FieldDef{Name: "author", Type: "string", Required: false})
	res, err := st.UpsertSchema(ctx, &def)
	if err != nil {
		t.Fatal(err)
	}
	if !res.NewVersionCreated {
		t.Fatal("NewVersionCreated should be true when fields change")
	}
	if res.Version != 2 || res.DataTable != "d_blog_post_v2" {
		t.Fatalf("got version=%d table=%q", res.Version, res.DataTable)
	}

	reg, err := st.ListRegistry(ctx, "blog-post")
	if err != nil {
		t.Fatal(err)
	}
	if len(reg) != 2 {
		t.Fatalf("want 2 registry rows, got %d: %+v", len(reg), reg)
	}
}

func TestInsertRecord_List_Get(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)

	def := exampleBlogSchema()
	if _, err := st.UpsertSchema(ctx, &def); err != nil {
		t.Fatal(err)
	}

	slug := "summer-update"
	id, err := st.InsertRecord(ctx, "blog-post", &slug, map[string]any{
		"title": "Pool opens Monday",
		"date":  "2026-06-01",
		"draft": false,
	}, "Bring towels.")
	if err != nil {
		t.Fatal(err)
	}
	if id < 1 {
		t.Fatalf("id: %d", id)
	}

	rows, err := st.ListRecords(ctx, "blog-post", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("len(rows)=%d", len(rows))
	}
	row := rows[0]
	if got := asInt64(row["id"]); got != id {
		t.Fatalf("row id: got %v (%T) want %d", row["id"], row["id"], id)
	}
	if row["slug"] != "summer-update" {
		t.Fatalf("slug: %v", row["slug"])
	}
	if row["body"] != "Bring towels." {
		t.Fatalf("body: %v", row["body"])
	}
	if row["fm_title"] != "Pool opens Monday" {
		t.Fatalf("fm_title: %v", row["fm_title"])
	}
	if row["fm_date"] != "2026-06-01" {
		t.Fatalf("fm_date: %v", row["fm_date"])
	}
	// bool stored as integer
	switch d := row["fm_draft"].(type) {
	case int64:
		if d != 0 {
			t.Fatalf("fm_draft: %v", d)
		}
	default:
		t.Fatalf("fm_draft type %T", row["fm_draft"])
	}

	got, err := st.GetRecord(ctx, "blog-post", 0, id)
	if err != nil {
		t.Fatal(err)
	}
	if got["fm_title"] != "Pool opens Monday" {
		t.Fatalf("GetRecord: %+v", got)
	}
}

func TestListRecords_PreviousVersionAfterBump(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)

	def := exampleBlogSchema()
	if _, err := st.UpsertSchema(ctx, &def); err != nil {
		t.Fatal(err)
	}
	slug := "v1-only"
	id, err := st.InsertRecord(ctx, "blog-post", &slug, map[string]any{
		"title": "Only in V1",
		"date":  "2026-01-01",
	}, "")
	if err != nil {
		t.Fatal(err)
	}

	def.Fields = append(def.Fields, schema.FieldDef{Name: "author", Type: "string", Required: false})
	if _, err := st.UpsertSchema(ctx, &def); err != nil {
		t.Fatal(err)
	}

	cur, err := st.ListRecords(ctx, "blog-post", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(cur) != 0 {
		t.Fatalf("current table should be empty, got %d rows", len(cur))
	}

	old, err := st.ListRecords(ctx, "blog-post", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(old) != 1 {
		t.Fatalf("v1 table should have 1 row, got %d", len(old))
	}
	if asInt64(old[0]["id"]) != id {
		t.Fatalf("id mismatch: %+v", old[0])
	}
}

func TestListSchemaItems_IncludesStorageMeta(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)
	def := exampleBlogSchema()
	if _, err := st.UpsertSchema(ctx, &def); err != nil {
		t.Fatal(err)
	}
	items, err := st.ListSchemaItems(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 {
		t.Fatalf("len=%d", len(items))
	}
	if items[0].Version != 1 || items[0].DataTable == "" {
		t.Fatalf("%+v", items[0])
	}
}

func TestListSchemas_DefinitionsOnly(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)
	def := exampleBlogSchema()
	if _, err := st.UpsertSchema(ctx, &def); err != nil {
		t.Fatal(err)
	}
	list, err := st.ListSchemas(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(list) != 1 || list[0].PageType != "blog-post" {
		t.Fatalf("%+v", list)
	}
}

func TestUpsertSchema_InvalidDefinitionRejected(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)
	def := schema.PageSchema{
		PageType:      "",
		ContentSubdir: "blog",
		IndexFile:     false,
		Fields:        []schema.FieldDef{{Name: "x", Type: "string", Required: true}},
	}
	if _, err := st.UpsertSchema(ctx, &def); err == nil {
		t.Fatal("expected error")
	}
}

func TestInsertRecord_ValidationError(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)
	def := exampleBlogSchema()
	if _, err := st.UpsertSchema(ctx, &def); err != nil {
		t.Fatal(err)
	}
	_, err := st.InsertRecord(ctx, "blog-post", nil, map[string]any{
		"title": "Missing date",
	}, "")
	if err == nil {
		t.Fatal("expected validation error for missing date")
	}
}

func TestRefMany_LinkToDepartmentRecords(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)

	dept := schema.PageSchema{
		PageType:      "department-page",
		ContentSubdir: "departments",
		IndexFile:     false,
		Fields: []schema.FieldDef{
			{Name: "title", Type: "string", Required: true},
			{Name: "draft", Type: "bool", Required: false, Default: json.RawMessage(`false`)},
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
			{Name: "draft", Type: "bool", Required: false, Default: json.RawMessage(`false`)},
			{Name: "departments", Type: "ref", Required: false, RefPageType: "department-page", RefMany: true},
		},
	}
	if _, err := st.UpsertSchema(ctx, &staff); err != nil {
		t.Fatal(err)
	}

	d1, err := st.InsertRecord(ctx, "department-page", strPtr("programs"), map[string]any{
		"title": "Programs", "draft": false,
	}, "Programs body")
	if err != nil {
		t.Fatal(err)
	}
	d2, err := st.InsertRecord(ctx, "department-page", strPtr("operations"), map[string]any{
		"title": "Operations", "draft": false,
	}, "Ops body")
	if err != nil {
		t.Fatal(err)
	}

	sid, err := st.InsertRecord(ctx, "staff-member", strPtr("alex-chen"), map[string]any{
		"title":       "Alex Chen",
		"draft":       false,
		"departments": []any{float64(d1), float64(d2)},
	}, "Bio here.")
	if err != nil {
		t.Fatal(err)
	}

	rows, err := st.ListRecords(ctx, "staff-member", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 {
		t.Fatalf("rows: %d", len(rows))
	}
	deps, ok := rows[0]["fm_departments"].([]int64)
	if !ok || len(deps) != 2 {
		t.Fatalf("fm_departments: %v (%T)", rows[0]["fm_departments"], rows[0]["fm_departments"])
	}

	_, err = st.InsertRecord(ctx, "staff-member", strPtr("bad"), map[string]any{
		"title": "X", "draft": false,
		"departments": []any{float64(d1), 99999},
	}, "")
	if err == nil {
		t.Fatal("expected validation error for missing department id")
	}
	if sid < 1 {
		t.Fatal("expected staff record id")
	}
}

func TestGetRecord_NotFound(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)
	def := exampleBlogSchema()
	if _, err := st.UpsertSchema(ctx, &def); err != nil {
		t.Fatal(err)
	}
	_, err := st.GetRecord(ctx, "blog-post", 0, 999)
	if err == nil {
		t.Fatal("expected not found")
	}
}

func TestListRecords_RowContainsExpectedColumns(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)
	def := exampleBlogSchema()
	if _, err := st.UpsertSchema(ctx, &def); err != nil {
		t.Fatal(err)
	}
	_, err := st.InsertRecord(ctx, "blog-post", strPtr("x"), map[string]any{
		"title": "T", "date": "2026-01-02", "draft": true,
	}, "b")
	if err != nil {
		t.Fatal(err)
	}
	rows, err := st.ListRecords(ctx, "blog-post", 0)
	if err != nil {
		t.Fatal(err)
	}
	keys := make([]string, 0, len(rows[0]))
	for k := range rows[0] {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	want := []string{"body", "created_at", "fm_date", "fm_draft", "fm_title", "id", "slug"}
	if len(keys) != len(want) {
		t.Fatalf("key count: got %v", keys)
	}
	for i := range want {
		if keys[i] != want[i] {
			t.Fatalf("keys: got %v want %v", keys, want)
		}
	}
}

func strPtr(s string) *string { return &s }

func asInt64(v any) int64 {
	switch n := v.(type) {
	case int64:
		return n
	case int:
		return int64(n)
	default:
		return -1
	}
}
