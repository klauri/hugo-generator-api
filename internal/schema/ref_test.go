package schema

import "testing"

func TestValidateDefinition_RefRequiresRefPageType(t *testing.T) {
	p := PageSchema{
		PageType:      "x",
		ContentSubdir: "s",
		Fields: []FieldDef{
			{Name: "r", Type: "ref", Required: false},
		},
	}
	if err := p.ValidateDefinition(); err == nil {
		t.Fatal("expected error: ref_page_type required")
	}
}

func TestRefIDsForValidation_Single(t *testing.T) {
	f := FieldDef{Name: "d", Type: "ref", RefPageType: "department-page", RefMany: false}
	ids, err := RefIDsForValidation(f, int64(7))
	if err != nil || len(ids) != 1 || ids[0] != 7 {
		t.Fatalf("got %v %v", ids, err)
	}
}

func TestRefIDsForValidation_Many(t *testing.T) {
	f := FieldDef{Name: "d", Type: "ref", RefPageType: "department-page", RefMany: true}
	ids, err := RefIDsForValidation(f, []int64{2, 2, 3})
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 2 {
		t.Fatalf("dedupe: got %v", ids)
	}
}
