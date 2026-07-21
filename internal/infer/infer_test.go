package infer

import "testing"

func TestValueType(t *testing.T) {
	if ValueType(true) != "bool" {
		t.Fatal("bool")
	}
	if ValueType("2026-01-02") != "date" {
		t.Fatal("date")
	}
	if ValueType("{{ .Date }}") != "date" {
		t.Fatal("archetype date")
	}
	if ValueType("hello") != "string" {
		t.Fatal("string")
	}
}

func TestFieldsFromMaps_Required(t *testing.T) {
	fields := FieldsFromMaps([]map[string]any{
		{"title": "A", "draft": false},
		{"title": "B"},
	})
	by := map[string]bool{}
	for _, f := range fields {
		by[f.Name] = f.Required
	}
	if !by["title"] || by["draft"] {
		t.Fatalf("%#v", by)
	}
}

func TestPageType(t *testing.T) {
	if PageType("blog", false) != "blog-post" {
		t.Fatal(PageType("blog", false))
	}
	if PageType("staff", true) != "section-index-staff" {
		t.Fatal(PageType("staff", true))
	}
	if PageType(".", true) != "home-index" {
		t.Fatal(PageType(".", true))
	}
}
