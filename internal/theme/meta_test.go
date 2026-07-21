package theme

import "testing"

func TestMeta_Validate(t *testing.T) {
	m := &Meta{
		ID:             "site-theme",
		Name:           "Site Theme",
		StorageBackend: BackendLocal,
		StorageURI:     "/theme-library/site-theme",
	}
	if err := m.Validate(); err != nil {
		t.Fatal(err)
	}

	m2 := &Meta{ID: "site-theme", Name: "X", StorageURI: "/x"}
	if err := m2.Validate(); err != nil {
		t.Fatal(err)
	}
	if m2.StorageBackend != BackendLocal {
		t.Fatalf("default backend: %q", m2.StorageBackend)
	}

	if err := (&Meta{ID: "x", Name: "X", StorageBackend: "gcs", StorageURI: "/x"}).Validate(); err == nil {
		t.Fatal("expected bad backend")
	}
}
