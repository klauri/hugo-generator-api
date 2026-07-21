package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/static-site-builder/hugo-generator-api/internal/publish"
	"github.com/static-site-builder/hugo-generator-api/internal/store"
)

func TestPublishNotConfigured(t *testing.T) {
	st := openTestStore(t)
	site := t.TempDir()
	mustWritePublic(t, site)
	h := NewHandler(st, site, t.TempDir(), t.TempDir(), "", nil, nil)
	mux := http.NewServeMux()
	h.Register(mux)

	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/api/v1/publish", nil))
	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d body %s", rr.Code, rr.Body.String())
	}
}

func TestPublishTriggersPublisher(t *testing.T) {
	st := openTestStore(t)
	site := t.TempDir()
	mustWritePublic(t, site)

	pub := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/publish" {
			http.NotFound(w, r)
			return
		}
		_ = json.NewEncoder(w).Encode(publish.Result{
			Status:     "published",
			SyncMode:   "replace",
			SourcePath: "/data/site/public",
			Bucket:     "mysite",
			Duration:   "2s",
		})
	}))
	defer pub.Close()

	h := NewHandler(st, site, t.TempDir(), t.TempDir(), pub.URL, nil, nil)
	h.Publish.HTTPClient = pub.Client()
	mux := http.NewServeMux()
	h.Register(mux)

	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/api/v1/publish", http.NoBody))
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rr.Code, rr.Body.String())
	}
	var body map[string]any
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "published" || body["bucket"] != "mysite" {
		t.Fatalf("%v", body)
	}
}

func TestPublishEmptySource(t *testing.T) {
	st := openTestStore(t)
	site := t.TempDir()
	_ = os.MkdirAll(filepath.Join(site, "public"), 0o755)
	h := NewHandler(st, site, t.TempDir(), t.TempDir(), "http://publisher:8090", nil, nil)
	mux := http.NewServeMux()
	h.Register(mux)

	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/api/v1/publish", http.NoBody))
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status %d body %s", rr.Code, rr.Body.String())
	}
}

func openTestStore(t *testing.T) *store.Store {
	t.Helper()
	dir := t.TempDir()
	st, err := store.Open("file:" + filepath.ToSlash(filepath.Join(dir, "t.db")) + "?mode=rwc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st
}

func mustWritePublic(t *testing.T, siteRoot string) {
	t.Helper()
	dir := filepath.Join(siteRoot, "public")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "index.html"), []byte("<html>ok</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
}
