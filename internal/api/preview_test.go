package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func TestPreviewDisabled(t *testing.T) {
	st := openTestStore(t)
	h := NewHandler(st, t.TempDir(), t.TempDir(), t.TempDir(), "", nil, nil)
	mux := http.NewServeMux()
	h.Register(mux)

	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodGet, "/api/v1/preview", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d", rr.Code)
	}
	var body map[string]any
	_ = json.Unmarshal(rr.Body.Bytes(), &body)
	if body["status"] != "disabled" {
		t.Fatalf("%v", body)
	}
}

func TestPreviewRefresh(t *testing.T) {
	st := openTestStore(t)
	site := t.TempDir()
	mustWritePublic(t, site)
	prev := t.TempDir()

	h := NewHandler(st, site, t.TempDir(), t.TempDir(), "", nil, nil)
	h.PreviewDir = prev
	h.PreviewURL = "http://localhost:8081"
	mux := http.NewServeMux()
	h.Register(mux)

	rr := httptest.NewRecorder()
	mux.ServeHTTP(rr, httptest.NewRequest(http.MethodPost, "/api/v1/preview", http.NoBody))
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rr.Code, rr.Body.String())
	}
	b, err := os.ReadFile(filepath.Join(prev, "index.html"))
	if err != nil {
		t.Fatal(err)
	}
	if len(b) == 0 {
		t.Fatal("empty preview index")
	}

	rr2 := httptest.NewRecorder()
	mux.ServeHTTP(rr2, httptest.NewRequest(http.MethodGet, "/api/v1/preview", nil))
	var stBody map[string]any
	_ = json.Unmarshal(rr2.Body.Bytes(), &stBody)
	if stBody["status"] != "ready" {
		t.Fatalf("%v", stBody)
	}
}
