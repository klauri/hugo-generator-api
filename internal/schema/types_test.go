package schema

import (
	"encoding/json"
	"testing"
)

func TestValidateDefinition_DuplicateFieldNames(t *testing.T) {
	p := PageSchema{
		PageType:      "dup",
		ContentSubdir: "blog",
		IndexFile:     false,
		Fields: []FieldDef{
			{Name: "title", Type: "string", Required: true},
			{Name: "Title", Type: "string", Required: false},
		},
	}
	if err := p.ValidateDefinition(); err == nil {
		t.Fatal("expected duplicate field error")
	}
}

func TestValidatePayload_MissingRequired(t *testing.T) {
	p := PageSchema{
		PageType:      "t",
		ContentSubdir: "blog",
		Fields: []FieldDef{
			{Name: "title", Type: "string", Required: true},
		},
	}
	_, err := p.ValidatePayload(map[string]any{})
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestValidatePayload_DefaultBool(t *testing.T) {
	p := PageSchema{
		PageType:      "t",
		ContentSubdir: "blog",
		Fields: []FieldDef{
			{Name: "draft", Type: "bool", Required: false, Default: json.RawMessage(`true`)},
		},
	}
	out, err := p.ValidatePayload(map[string]any{})
	if err != nil {
		t.Fatal(err)
	}
	if out["draft"] != true {
		t.Fatalf("got %v", out["draft"])
	}
}
