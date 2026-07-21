package theme

import (
	"os"
	"path/filepath"
	"testing"
)

func TestScanSchemaSignals_ArchetypesLayoutsExample(t *testing.T) {
	root := t.TempDir()
	// layouts
	staffLayout := filepath.Join(root, "layouts", "staff")
	if err := os.MkdirAll(staffLayout, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(staffLayout, "single.html"), []byte(`
{{ define "main" }}
<h1>{{ .Title }}</h1>
{{ with .Params.role }}{{ . }}{{ end }}
{{ with .Params.email }}{{ . }}{{ end }}
{{ .Content }}
{{ end }}
`), 0o644); err != nil {
		t.Fatal(err)
	}
	// archetype (TOML)
	if err := os.MkdirAll(filepath.Join(root, "archetypes"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "archetypes", "default.md"), []byte(`+++
title = '{{ replace .File.ContentBaseName "-" " " | title }}'
date = '{{ .Date }}'
draft = true
+++
Body
`), 0o644); err != nil {
		t.Fatal(err)
	}
	// example content
	blog := filepath.Join(root, "exampleSite", "content", "blog")
	if err := os.MkdirAll(blog, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(blog, "hello.md"), []byte(`---
title: Hello
date: 2026-01-15
draft: false
---
Hi
`), 0o644); err != nil {
		t.Fatal(err)
	}

	sig, err := ScanSchemaSignals(root)
	if err != nil {
		t.Fatal(err)
	}
	if len(sig.Archetypes) != 1 || sig.Archetypes[0].Name != "default" {
		t.Fatalf("archetypes: %+v", sig.Archetypes)
	}
	archFields := map[string]string{}
	for _, f := range sig.Archetypes[0].Fields {
		archFields[f.Name] = f.LikelyType
	}
	if archFields["title"] == "" || archFields["draft"] != "bool" {
		t.Fatalf("archetype fields: %#v", archFields)
	}

	if len(sig.ExampleContent) != 1 || sig.ExampleContent[0].DirName != "blog" {
		t.Fatalf("example: %+v", sig.ExampleContent)
	}

	var staff *LayoutSignal
	for i := range sig.Layouts {
		if sig.Layouts[i].Section == "staff" && sig.Layouts[i].Kind == "single" {
			staff = &sig.Layouts[i]
			break
		}
	}
	if staff == nil {
		t.Fatalf("layouts: %+v", sig.Layouts)
	}
	if !staff.UsesTitle || !staff.UsesContent {
		t.Fatalf("title/content flags: %+v", staff)
	}
	wantParams := map[string]bool{"role": true, "email": true}
	for _, p := range staff.PageParams {
		delete(wantParams, p)
	}
	if len(wantParams) != 0 {
		t.Fatalf("missing params %v in %v", wantParams, staff.PageParams)
	}
}

func TestScanSchemaSignals_LibraryID(t *testing.T) {
	libRoot := t.TempDir()
	lib, err := NewLibrary(libRoot)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(libRoot, "demo-theme", "layouts", "_default")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "single.html"), []byte(`{{ .Params.summary }}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(libRoot, "demo-theme", "theme.toml"), []byte("name=\"D\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	sig, err := lib.ScanSchemaSignalsForID("demo-theme")
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, l := range sig.Layouts {
		for _, p := range l.PageParams {
			if p == "summary" {
				found = true
			}
		}
	}
	if !found {
		t.Fatalf("expected summary param: %+v", sig.Layouts)
	}
}

func TestLayoutSectionAndKind(t *testing.T) {
	if got := layoutSection("staff/single.html"); got != "staff" {
		t.Fatalf("section: %q", got)
	}
	if got := layoutKind("staff/single.html"); got != "single" {
		t.Fatalf("kind: %q", got)
	}
	if got := layoutKind("index.html"); got != "index" {
		t.Fatalf("index kind: %q", got)
	}
	if got := layoutSection("section/staff.html"); got != "staff" {
		t.Fatalf("section layout: %q", got)
	}
}
