package theme

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestApplyToSite_CopiesAndSetsToml(t *testing.T) {
	site := t.TempDir()
	if err := os.WriteFile(filepath.Join(site, "hugo.toml"), []byte("baseURL = 'https://example.test/'\ntheme = 'old-theme'\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	libTheme := writeMinimalTheme(t, t.TempDir(), "new-theme")

	cfg, err := ApplyToSite(site, libTheme, "new-theme")
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(cfg) != "hugo.toml" {
		t.Fatalf("config: %s", cfg)
	}
	raw, err := os.ReadFile(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "theme = 'new-theme'") {
		t.Fatalf("config content:\n%s", raw)
	}
	if !strings.Contains(string(raw), "baseURL") {
		t.Fatal("should preserve other config keys")
	}
	if _, err := os.Stat(filepath.Join(site, "themes", "new-theme", "layouts", "index.html")); err != nil {
		t.Fatal(err)
	}
}

func TestApplyToSite_CreatesConfigWhenMissing(t *testing.T) {
	site := t.TempDir()
	libTheme := writeMinimalTheme(t, t.TempDir(), "solo")
	cfg, err := ApplyToSite(site, libTheme, "solo")
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(cfg)
	if strings.TrimSpace(string(raw)) != "theme = 'solo'" {
		t.Fatalf("%q", raw)
	}
}
