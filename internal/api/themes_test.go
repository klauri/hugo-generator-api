package api_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"

	"github.com/static-site-builder/hugo-generator-api/internal/api"
	"github.com/static-site-builder/hugo-generator-api/internal/store"
)

func TestImportTheme_FromDirectory(t *testing.T) {
	themesDir := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "t.db")
	st, err := store.Open("file:" + filepath.ToSlash(dbPath) + "?mode=rwc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	h := api.NewHandler(st, t.TempDir(), t.TempDir(), themesDir, "", nil, nil)
	mux := http.NewServeMux()
	h.Register(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	src := filepath.Join(t.TempDir(), "src-theme")
	if err := os.MkdirAll(filepath.Join(src, "layouts"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "theme.toml"), []byte("name = \"API Theme\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(src, "layouts", "index.html"), []byte("ok"), 0o644); err != nil {
		t.Fatal(err)
	}

	body, _ := json.Marshal(map[string]any{
		"id":          "api-theme",
		"source_path": src,
		"version":     "0.1.0",
	})
	resp, err := http.Post(srv.URL+"/api/v1/themes/import", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		var errBody map[string]any
		_ = json.NewDecoder(resp.Body).Decode(&errBody)
		t.Fatalf("status %d: %#v", resp.StatusCode, errBody)
	}
	var out map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil {
		t.Fatal(err)
	}
	themeObj, _ := out["theme"].(map[string]any)
	if themeObj["id"] != "api-theme" || themeObj["name"] != "API Theme" {
		t.Fatalf("theme: %#v", themeObj)
	}

	meta, err := st.GetTheme(context.Background(), "api-theme")
	if err != nil {
		t.Fatal(err)
	}
	if meta.Version != "0.1.0" {
		t.Fatalf("version: %q", meta.Version)
	}

	dest := filepath.Join(themesDir, "api-theme", "layouts", "index.html")
	if _, err := os.Stat(dest); err != nil {
		t.Fatal(err)
	}
}

func TestThemeListSelectDelete(t *testing.T) {
	themesDir := t.TempDir()
	siteRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(siteRoot, "hugo.toml"), []byte("title = 'T'\ntheme = 'old'\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	dbPath := filepath.Join(t.TempDir(), "t.db")
	st, err := store.Open("file:" + filepath.ToSlash(dbPath) + "?mode=rwc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	h := api.NewHandler(st, siteRoot, t.TempDir(), themesDir, "", nil, nil)
	mux := http.NewServeMux()
	h.Register(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	src := filepath.Join(t.TempDir(), "src")
	_ = os.MkdirAll(filepath.Join(src, "layouts"), 0o755)
	_ = os.WriteFile(filepath.Join(src, "theme.toml"), []byte("name = \"Pick Me\"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(src, "layouts", "index.html"), []byte("x"), 0o644)

	importBody, _ := json.Marshal(map[string]any{"id": "pick-me", "source_path": src})
	resp, err := http.Post(srv.URL+"/api/v1/themes/import", "application/json", bytes.NewReader(importBody))
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusCreated {
		t.Fatalf("import %d", resp.StatusCode)
	}

	listResp, err := http.Get(srv.URL + "/api/v1/themes")
	if err != nil {
		t.Fatal(err)
	}
	defer listResp.Body.Close()
	var list map[string]any
	_ = json.NewDecoder(listResp.Body).Decode(&list)
	items, _ := list["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("list: %#v", list)
	}

	selResp, err := http.Post(srv.URL+"/api/v1/themes/pick-me/select", "application/json", nil)
	if err != nil {
		t.Fatal(err)
	}
	defer selResp.Body.Close()
	if selResp.StatusCode != http.StatusOK {
		var eb map[string]any
		_ = json.NewDecoder(selResp.Body).Decode(&eb)
		t.Fatalf("select %d %#v", selResp.StatusCode, eb)
	}

	cfg, err := os.ReadFile(filepath.Join(siteRoot, "hugo.toml"))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(cfg, []byte("theme = 'pick-me'")) {
		t.Fatalf("hugo.toml: %s", cfg)
	}
	if _, err := os.Stat(filepath.Join(siteRoot, "themes", "pick-me", "layouts", "index.html")); err != nil {
		t.Fatal(err)
	}

	gotSel, err := http.Get(srv.URL + "/api/v1/themes/selected")
	if err != nil {
		t.Fatal(err)
	}
	defer gotSel.Body.Close()
	var selBody map[string]any
	_ = json.NewDecoder(gotSel.Body).Decode(&selBody)
	if selBody["selected_theme"] != "pick-me" {
		t.Fatalf("selected: %#v", selBody)
	}

	req, _ := http.NewRequest(http.MethodDelete, srv.URL+"/api/v1/themes/pick-me?purge=true", nil)
	delResp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer delResp.Body.Close()
	if delResp.StatusCode != http.StatusOK {
		t.Fatalf("delete %d", delResp.StatusCode)
	}
	if _, err := os.Stat(filepath.Join(themesDir, "pick-me")); !os.IsNotExist(err) {
		t.Fatalf("library dir should be gone: %v", err)
	}
	id, err := st.GetSelectedThemeID(context.Background())
	if err != nil || id != "" {
		t.Fatalf("selection should clear: %q %v", id, err)
	}
}

func TestSuggestThemeSchemas_PreviewOnly(t *testing.T) {
	themesDir := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "t.db")
	st, err := store.Open("file:" + filepath.ToSlash(dbPath) + "?mode=rwc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	h := api.NewHandler(st, t.TempDir(), t.TempDir(), themesDir, "", nil, nil)
	mux := http.NewServeMux()
	h.Register(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	src := filepath.Join(t.TempDir(), "src")
	_ = os.MkdirAll(filepath.Join(src, "layouts", "staff"), 0o755)
	_ = os.WriteFile(filepath.Join(src, "theme.toml"), []byte("name = \"Suggest\"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(src, "layouts", "staff", "single.html"), []byte(`{{ .Title }}{{ .Params.role }}`), 0o644)

	importBody, _ := json.Marshal(map[string]any{"id": "suggest-theme", "source_path": src})
	imp, err := http.Post(srv.URL+"/api/v1/themes/import", "application/json", bytes.NewReader(importBody))
	if err != nil {
		t.Fatal(err)
	}
	imp.Body.Close()
	if imp.StatusCode != http.StatusCreated {
		t.Fatalf("import %d", imp.StatusCode)
	}

	// Seed a conflicting schema so already_exists is true for staff-member.
	putBody, _ := json.Marshal(map[string]any{
		"page_type":      "staff-member",
		"content_subdir": "staff",
		"index_file":     false,
		"fields":         []map[string]any{{"name": "title", "type": "string", "required": true}},
	})
	putReq, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/v1/schemas", bytes.NewReader(putBody))
	putReq.Header.Set("Content-Type", "application/json")
	putResp, err := http.DefaultClient.Do(putReq)
	if err != nil {
		t.Fatal(err)
	}
	putResp.Body.Close()
	if putResp.StatusCode != http.StatusOK {
		t.Fatalf("put schema %d", putResp.StatusCode)
	}

	resp, err := http.Get(srv.URL + "/api/v1/themes/suggest-theme/suggest-schemas")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		t.Fatalf("suggest %d", resp.StatusCode)
	}
	var body map[string]any
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "preview" {
		t.Fatalf("%#v", body)
	}
	schemas, _ := body["schemas"].([]any)
	if len(schemas) == 0 {
		t.Fatal("expected schemas")
	}
	foundConflict := false
	for _, raw := range schemas {
		item, _ := raw.(map[string]any)
		if item["page_type"] == "staff-member" && item["already_exists"] == true {
			foundConflict = true
		}
	}
	if !foundConflict {
		t.Fatalf("expected staff-member already_exists: %#v", body)
	}
	conflicts, _ := body["conflicts"].([]any)
	if len(conflicts) == 0 {
		t.Fatal("expected conflicts list")
	}

	// Preview must not have created extra schemas beyond the one we put.
	listResp, err := http.Get(srv.URL + "/api/v1/schemas")
	if err != nil {
		t.Fatal(err)
	}
	defer listResp.Body.Close()
	var list map[string]any
	_ = json.NewDecoder(listResp.Body).Decode(&list)
	items, _ := list["items"].([]any)
	if len(items) != 1 {
		t.Fatalf("preview should not persist suggestions; got %d schemas", len(items))
	}
}

func TestApplyThemeSchemas_SkipAndOverwrite(t *testing.T) {
	themesDir := t.TempDir()
	dbPath := filepath.Join(t.TempDir(), "t.db")
	st, err := store.Open("file:" + filepath.ToSlash(dbPath) + "?mode=rwc")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = st.Close() })

	h := api.NewHandler(st, t.TempDir(), t.TempDir(), themesDir, "", nil, nil)
	mux := http.NewServeMux()
	h.Register(mux)
	srv := httptest.NewServer(mux)
	t.Cleanup(srv.Close)

	src := filepath.Join(t.TempDir(), "src")
	_ = os.MkdirAll(filepath.Join(src, "layouts", "staff"), 0o755)
	_ = os.WriteFile(filepath.Join(src, "theme.toml"), []byte("name = \"Apply\"\n"), 0o644)
	_ = os.WriteFile(filepath.Join(src, "layouts", "staff", "single.html"), []byte(`{{ .Title }}{{ .Params.role }}`), 0o644)
	_ = os.WriteFile(filepath.Join(src, "layouts", "index.html"), []byte(`{{ .Title }}`), 0o644)

	importBody, _ := json.Marshal(map[string]any{"id": "apply-theme", "source_path": src})
	imp, err := http.Post(srv.URL+"/api/v1/themes/import", "application/json", bytes.NewReader(importBody))
	if err != nil {
		t.Fatal(err)
	}
	imp.Body.Close()
	if imp.StatusCode != http.StatusCreated {
		t.Fatalf("import %d", imp.StatusCode)
	}

	// Seed conflicting staff-member
	putBody, _ := json.Marshal(map[string]any{
		"page_type":      "staff-member",
		"content_subdir": "staff",
		"index_file":     false,
		"fields":         []map[string]any{{"name": "title", "type": "string", "required": true}},
	})
	putReq, _ := http.NewRequest(http.MethodPut, srv.URL+"/api/v1/schemas", bytes.NewReader(putBody))
	putReq.Header.Set("Content-Type", "application/json")
	putResp, err := http.DefaultClient.Do(putReq)
	if err != nil {
		t.Fatal(err)
	}
	putResp.Body.Close()

	// fail policy
	failBody, _ := json.Marshal(map[string]any{"on_conflict": "fail"})
	failResp, err := http.Post(srv.URL+"/api/v1/themes/apply-theme/apply-schemas", "application/json", bytes.NewReader(failBody))
	if err != nil {
		t.Fatal(err)
	}
	defer failResp.Body.Close()
	if failResp.StatusCode != http.StatusConflict {
		t.Fatalf("fail policy: %d", failResp.StatusCode)
	}

	// skip: creates home-index, skips staff-member
	skipBody, _ := json.Marshal(map[string]any{"on_conflict": "skip"})
	skipResp, err := http.Post(srv.URL+"/api/v1/themes/apply-theme/apply-schemas", "application/json", bytes.NewReader(skipBody))
	if err != nil {
		t.Fatal(err)
	}
	defer skipResp.Body.Close()
	if skipResp.StatusCode != http.StatusOK {
		t.Fatalf("skip: %d", skipResp.StatusCode)
	}
	var skipOut map[string]any
	_ = json.NewDecoder(skipResp.Body).Decode(&skipOut)
	if skipOut["skipped_count"].(float64) < 1 {
		t.Fatalf("expected skip: %#v", skipOut)
	}

	got, err := st.GetSchema(context.Background(), "staff-member")
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Fields) != 1 {
		t.Fatalf("skip should not overwrite staff fields: %+v", got.Fields)
	}

	// overwrite: adds role field to staff-member
	ovBody, _ := json.Marshal(map[string]any{"on_conflict": "overwrite", "page_types": []string{"staff-member"}})
	ovResp, err := http.Post(srv.URL+"/api/v1/themes/apply-theme/apply-schemas", "application/json", bytes.NewReader(ovBody))
	if err != nil {
		t.Fatal(err)
	}
	defer ovResp.Body.Close()
	if ovResp.StatusCode != http.StatusOK {
		t.Fatalf("overwrite: %d", ovResp.StatusCode)
	}
	got, err = st.GetSchema(context.Background(), "staff-member")
	if err != nil {
		t.Fatal(err)
	}
	hasRole := false
	for _, f := range got.Fields {
		if f.Name == "role" {
			hasRole = true
		}
	}
	if !hasRole {
		t.Fatalf("overwrite should add role: %+v", got.Fields)
	}
}
