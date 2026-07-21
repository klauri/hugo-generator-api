package schema

import "testing"

func TestFieldStructureFingerprint_OrderIndependent(t *testing.T) {
	f1 := FieldStructureFingerprint([]FieldDef{
		{Name: "a", Type: "string", Required: true},
		{Name: "b", Type: "int", Required: false},
	})
	f2 := FieldStructureFingerprint([]FieldDef{
		{Name: "b", Type: "int", Required: false},
		{Name: "a", Type: "string", Required: true},
	})
	if f1 != f2 {
		t.Fatalf("fingerprints differ: %s vs %s", f1, f2)
	}
}

func TestFieldStructureFingerprint_RequiredMatters(t *testing.T) {
	f1 := FieldStructureFingerprint([]FieldDef{
		{Name: "title", Type: "string", Required: true},
	})
	f2 := FieldStructureFingerprint([]FieldDef{
		{Name: "title", Type: "string", Required: false},
	})
	if f1 == f2 {
		t.Fatal("expected different fingerprints when required changes")
	}
}

func TestFieldStructureFingerprint_TypeMatters(t *testing.T) {
	f1 := FieldStructureFingerprint([]FieldDef{
		{Name: "x", Type: "string", Required: true},
	})
	f2 := FieldStructureFingerprint([]FieldDef{
		{Name: "x", Type: "int", Required: true},
	})
	if f1 == f2 {
		t.Fatal("expected different fingerprints when type changes")
	}
}
