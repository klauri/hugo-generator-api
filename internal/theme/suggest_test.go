package theme

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/static-site-builder/hugo-generator-api/internal/infer"
)

func TestSuggestSchemas_FromLayoutsAndExample(t *testing.T) {
	root := t.TempDir()
	// staff single + departments single + list
	write := func(rel, body string) {
		t.Helper()
		p := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	write("layouts/index.html", `{{ define "main" }}<h1>{{ .Title }}</h1>{{ .Content }}{{ end }}`)
	write("layouts/staff/single.html", `
{{ .Title }}
{{ .Params.role }}
{{ .Params.email }}
{{ .Params.departments }}
`)
	write("layouts/departments/single.html", `{{ .Title }}{{ .Params.department_key }}`)
	write("layouts/departments/list.html", `{{ .Title }}`)
	write("layouts/_default/single.html", `{{ .Title }}{{ .Params.draft }}`)

	blog := filepath.Join(root, "exampleSite", "content", "blog")
	if err := os.MkdirAll(blog, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(blog, "a.md"), []byte("---\ntitle: A\ndate: 2026-01-02\ndraft: false\n---\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	sig, err := ScanSchemaSignals(root)
	if err != nil {
		t.Fatal(err)
	}
	schemas := SuggestSchemas(sig)
	if len(schemas) == 0 {
		t.Fatal("expected suggestions")
	}

	byType := map[string]bool{}
	for _, s := range schemas {
		if err := s.ValidateDefinition(); err != nil {
			t.Fatalf("%s: %v", s.PageType, err)
		}
		byType[s.PageType] = true
	}
	for _, want := range []string{"home-index", "staff-member", "department-page", "section-index-departments", "blog-post"} {
		if !byType[want] {
			t.Fatalf("missing %s in %#v", want, byType)
		}
	}

	var staff *struct {
		pageType string
		fields   map[string]string
		refMany  bool
	}
	for i := range schemas {
		s := &schemas[i]
		if s.PageType != "staff-member" {
			continue
		}
		fields := map[string]string{}
		refMany := false
		for _, f := range s.Fields {
			fields[f.Name] = f.Type
			if f.Name == "departments" && f.Type == "ref" && f.RefMany && f.RefPageType == "department-page" {
				refMany = true
			}
		}
		staff = &struct {
			pageType string
			fields   map[string]string
			refMany  bool
		}{s.PageType, fields, refMany}
	}
	if staff == nil {
		t.Fatal("no staff-member")
	}
	if staff.fields["role"] != "string" || staff.fields["title"] != "string" {
		t.Fatalf("staff fields: %#v", staff.fields)
	}
	if !staff.refMany {
		t.Fatalf("expected departments ref_many: %#v", staff.fields)
	}
}

func TestSuggestPageType(t *testing.T) {
	if got := infer.PageType("blog", false); got != "blog-post" {
		t.Fatalf("%q", got)
	}
	if got := infer.PageType("departments", false); got != "department-page" {
		t.Fatalf("%q", got)
	}
	if got := infer.PageType("staff", true); got != "section-index-staff" {
		t.Fatalf("%q", got)
	}
}
