package store

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/static-site-builder/hugo-generator-api/internal/theme"
)

func TestUpsertTheme_GetListDelete(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)

	uri := filepath.Join(t.TempDir(), "site-theme")
	meta := &theme.Meta{
		ID:             "site-theme",
		Name:           "Site Theme",
		Version:        "1.0.0",
		Source:         "file://sample/site-theme.zip",
		StorageBackend: theme.BackendLocal,
		StorageURI:     uri,
	}
	got, err := st.UpsertTheme(ctx, meta)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID != "site-theme" || got.Name != "Site Theme" {
		t.Fatalf("upsert: %+v", got)
	}
	if got.ImportedAt == "" || got.UpdatedAt == "" {
		t.Fatalf("timestamps missing: %+v", got)
	}
	if got.StorageBackend != theme.BackendLocal || got.StorageURI != uri {
		t.Fatalf("storage: %+v", got)
	}

	listed, err := st.ListThemes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 1 {
		t.Fatalf("list: %d", len(listed))
	}

	// Update name; imported_at should stay, updated_at should change.
	prevImported := got.ImportedAt
	meta.Name = "Site Theme Updated"
	meta.ImportedAt = prevImported
	got2, err := st.UpsertTheme(ctx, meta)
	if err != nil {
		t.Fatal(err)
	}
	if got2.Name != "Site Theme Updated" {
		t.Fatalf("name: %q", got2.Name)
	}
	if got2.ImportedAt != prevImported {
		t.Fatalf("imported_at changed on update: %q -> %q", prevImported, got2.ImportedAt)
	}

	if err := st.DeleteTheme(ctx, "site-theme"); err != nil {
		t.Fatal(err)
	}
	if _, err := st.GetTheme(ctx, "site-theme"); err == nil {
		t.Fatal("expected not found after delete")
	}
	listed, err = st.ListThemes(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 0 {
		t.Fatalf("list after delete: %d", len(listed))
	}
}

func TestUpsertTheme_Validation(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)

	_, err := st.UpsertTheme(ctx, &theme.Meta{
		ID: "Bad", Name: "X", StorageURI: "/tmp/x",
	})
	if err == nil {
		t.Fatal("expected invalid id")
	}

	_, err = st.UpsertTheme(ctx, &theme.Meta{
		ID: "ok-theme", Name: "", StorageURI: "/tmp/x",
	})
	if err == nil {
		t.Fatal("expected missing name")
	}

	_, err = st.UpsertTheme(ctx, &theme.Meta{
		ID: "ok-theme", Name: "Ok", StorageBackend: "ftp", StorageURI: "/tmp/x",
	})
	if err == nil {
		t.Fatal("expected bad backend")
	}
}

func TestGetTheme_Unknown(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)
	_, err := st.GetTheme(ctx, "missing-theme")
	if err == nil {
		t.Fatal("expected error")
	}
}

func TestDeleteTheme_Unknown(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)
	if err := st.DeleteTheme(ctx, "missing-theme"); err == nil {
		t.Fatal("expected error")
	}
}

func TestUpsertTheme_DefaultBackendLocal(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)
	got, err := st.UpsertTheme(ctx, &theme.Meta{
		ID: "plain-theme", Name: "Plain", StorageURI: "/themes/plain-theme",
	})
	if err != nil {
		t.Fatal(err)
	}
	if got.StorageBackend != theme.BackendLocal {
		t.Fatalf("backend: %q", got.StorageBackend)
	}
}
