package store

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/static-site-builder/hugo-generator-api/internal/theme"
)

func TestSelectedTheme_SetGetClear(t *testing.T) {
	ctx := context.Background()
	st := testStore(t)

	if id, err := st.GetSelectedThemeID(ctx); err != nil || id != "" {
		t.Fatalf("empty: %q %v", id, err)
	}

	uri := filepath.Join(t.TempDir(), "a")
	if _, err := st.UpsertTheme(ctx, &theme.Meta{
		ID: "alpha-theme", Name: "Alpha", StorageURI: uri,
	}); err != nil {
		t.Fatal(err)
	}
	if err := st.SetSelectedThemeID(ctx, "alpha-theme"); err != nil {
		t.Fatal(err)
	}
	meta, err := st.GetSelectedTheme(ctx)
	if err != nil || meta == nil || meta.ID != "alpha-theme" {
		t.Fatalf("selected: %+v %v", meta, err)
	}
	if err := st.SetSelectedThemeID(ctx, "missing-theme"); err == nil {
		t.Fatal("expected error for unknown theme")
	}
	if err := st.SetSelectedThemeID(ctx, ""); err != nil {
		t.Fatal(err)
	}
	meta, err = st.GetSelectedTheme(ctx)
	if err != nil || meta != nil {
		t.Fatalf("cleared: %+v %v", meta, err)
	}
}
