package store

import (
	"path/filepath"
	"testing"
)

// testStore opens SQLite in a directory that is removed when the test finishes (t.TempDir).
// The database file lives only for the test; no manual delete is required.
func testStore(t *testing.T) *Store {
	t.Helper()
	dir := t.TempDir()
	path := filepath.Join(dir, "test.db")
	dsn := "file:" + filepath.ToSlash(path) + "?mode=rwc"
	st, err := Open(dsn)
	if err != nil {
		t.Fatalf("open test db: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}
