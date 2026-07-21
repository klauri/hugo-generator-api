package theme

import (
	"os"
	"path/filepath"
	"testing"
)

func TestValidateID(t *testing.T) {
	ok := []string{"site-theme", "e2e_theme", "a", "theme1"}
	for _, id := range ok {
		if err := ValidateID(id); err != nil {
			t.Fatalf("%q: %v", id, err)
		}
	}
	bad := []string{"", "Site-Theme", "../x", "foo/bar", "foo\\bar", "-bad", "_bad", "has space"}
	for _, id := range bad {
		if err := ValidateID(id); err == nil {
			t.Fatalf("%q: expected error", id)
		}
	}
}

func TestLibrary_DirAndList(t *testing.T) {
	root := t.TempDir()
	lib, err := NewLibrary(root)
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.EnsureRoot(); err != nil {
		t.Fatal(err)
	}

	dir, err := lib.Dir("site-theme")
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(root, "site-theme")
	if dir != want {
		t.Fatalf("Dir: got %q want %q", dir, want)
	}

	exists, err := lib.Exists("site-theme")
	if err != nil || exists {
		t.Fatalf("Exists before create: %v %v", exists, err)
	}

	if err := os.MkdirAll(filepath.Join(dir, "layouts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "theme.toml"), []byte("name = \"Site\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	exists, err = lib.Exists("site-theme")
	if err != nil || !exists {
		t.Fatalf("Exists after create: %v %v", exists, err)
	}
	if !LooksLikeTheme(dir) {
		t.Fatal("LooksLikeTheme should be true")
	}

	// Invalid sibling names are ignored by ListIDs.
	_ = os.MkdirAll(filepath.Join(root, "BadName"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "readme.txt"), []byte("x"), 0o644)

	ids, err := lib.ListIDs()
	if err != nil {
		t.Fatal(err)
	}
	if len(ids) != 1 || ids[0] != "site-theme" {
		t.Fatalf("ListIDs: %#v", ids)
	}
}

func TestLooksLikeTheme_False(t *testing.T) {
	dir := t.TempDir()
	if LooksLikeTheme(dir) {
		t.Fatal("empty dir should not look like theme")
	}
}

func TestNewLibrary_EmptyRoot(t *testing.T) {
	if _, err := NewLibrary(""); err == nil {
		t.Fatal("expected error")
	}
}
