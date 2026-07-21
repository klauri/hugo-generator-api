package publish

import (
	"os"
	"path/filepath"
	"testing"
)

func TestDefaultContract(t *testing.T) {
	c := DefaultContract("/data/site")
	if c.SourceKind != SourceKindLocal || c.SyncMode != SyncModeReplace {
		t.Fatalf("%+v", c)
	}
	want := filepath.Join("/data/site", "public")
	if c.SourcePath != want {
		t.Fatalf("source: %q want %q", c.SourcePath, want)
	}
}

func TestNormalizePrefixAndObjectKey(t *testing.T) {
	if got := NormalizePrefix("/sites/a"); got != "sites/a/" {
		t.Fatalf("%q", got)
	}
	if got := ObjectKey("sites/a/", `blog\index.html`); got != "sites/a/blog/index.html" {
		t.Fatalf("%q", got)
	}
	if got := ObjectKey("", "css/main.css"); got != "css/main.css" {
		t.Fatalf("%q", got)
	}
}

func TestContract_Validate(t *testing.T) {
	c := Contract{
		SourceKind:  SourceKindLocal,
		SourcePath:  "/tmp/public",
		Destination: Destination{Bucket: "b"},
	}
	if err := c.Validate(); err != nil {
		t.Fatal(err)
	}
	if c.SyncMode != SyncModeReplace || c.Destination.Region != "auto" {
		t.Fatalf("%+v", c)
	}

	bad := Contract{SourceKind: SourceKindLocal, Destination: Destination{Bucket: "b"}}
	if err := bad.Validate(); err == nil {
		t.Fatal("expected missing source_path")
	}

	badMode := DefaultContract("/x")
	badMode.Destination.Bucket = "b"
	badMode.SyncMode = "sync"
	if err := badMode.Validate(); err == nil {
		t.Fatal("expected bad sync_mode")
	}
}

func TestValidateLocalSource(t *testing.T) {
	dir := t.TempDir()
	if err := ValidateLocalSource(dir); err == nil {
		t.Fatal("empty dir should fail")
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := ValidateLocalSource(dir); err != nil {
		t.Fatal(err)
	}
}
