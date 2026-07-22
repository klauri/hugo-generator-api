package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/static-site-builder/hugo-generator-api/internal/build"
	"github.com/static-site-builder/hugo-generator-api/internal/generator"
	"github.com/static-site-builder/hugo-generator-api/internal/ingest"
	"github.com/static-site-builder/hugo-generator-api/internal/publish"
	"github.com/static-site-builder/hugo-generator-api/internal/schema"
	"github.com/static-site-builder/hugo-generator-api/internal/store"
)

type Handler struct {
	Store       *store.Store
	SiteRoot    string
	SchemasDir  string
	ThemesDir   string // on-disk Theme library root (HUGO_GEN_THEMES_DIR)
	Publish     *publish.Client
	PreviewDir  string // PREVIEW_DIR — copy of public/ for nginx
	PreviewURL  string // PREVIEW_URL — browser-facing preview base URL
	openAPISpec []byte
	swaggerHTML []byte
}

func NewHandler(st *store.Store, siteRoot, schemasDir, themesDir, publishURL string, openAPISpec, swaggerHTML []byte) *Handler {
	var pub *publish.Client
	if strings.TrimSpace(publishURL) != "" {
		pub = &publish.Client{BaseURL: strings.TrimRight(strings.TrimSpace(publishURL), "/")}
	}
	return &Handler{
		Store:       st,
		SiteRoot:    siteRoot,
		SchemasDir:  schemasDir,
		ThemesDir:   themesDir,
		Publish:     pub,
		openAPISpec: openAPISpec,
		swaggerHTML: swaggerHTML,
	}
}

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /health", h.health)
	mux.HandleFunc("GET /openapi.yaml", h.serveOpenAPI)
	mux.HandleFunc("GET /swagger", h.swaggerUI)
	mux.HandleFunc("GET /api/v1/schemas", h.listSchemas)
	mux.HandleFunc("GET /api/v1/schemas/{pageType}", h.getSchema)
	mux.HandleFunc("DELETE /api/v1/schemas/{pageType}", h.deleteSchema)
	mux.HandleFunc("PUT /api/v1/schemas", h.putSchema)
	mux.HandleFunc("POST /api/v1/schemas/import", h.importSchema)
	mux.HandleFunc("POST /api/v1/generate", h.generate)
	mux.HandleFunc("POST /api/v1/generate/from-records", h.generateFromRecords)
	mux.HandleFunc("POST /api/v1/build", h.buildSite)
	mux.HandleFunc("POST /api/v1/publish", h.publishSite)
	mux.HandleFunc("GET /api/v1/preview", h.getPreview)
	mux.HandleFunc("POST /api/v1/preview", h.refreshPreview)

	mux.HandleFunc("POST /api/v1/themes/import", h.importTheme)
	mux.HandleFunc("GET /api/v1/themes", h.listThemes)
	mux.HandleFunc("GET /api/v1/themes/selected", h.getSelectedTheme)
	mux.HandleFunc("GET /api/v1/themes/{themeId}", h.getTheme)
	mux.HandleFunc("GET /api/v1/themes/{themeId}/signals", h.scanThemeSignals)
	mux.HandleFunc("GET /api/v1/themes/{themeId}/suggest-schemas", h.suggestThemeSchemas)
	mux.HandleFunc("POST /api/v1/themes/{themeId}/apply-schemas", h.applyThemeSchemas)
	mux.HandleFunc("DELETE /api/v1/themes/{themeId}", h.deleteTheme)
	mux.HandleFunc("POST /api/v1/themes/{themeId}/select", h.selectTheme)

	mux.HandleFunc("POST /api/v1/data/{pageType}/records", h.createRecord)
	mux.HandleFunc("GET /api/v1/data/{pageType}/records", h.listRecords)
	mux.HandleFunc("GET /api/v1/data/{pageType}/records/{id}", h.getRecord)
	mux.HandleFunc("GET /api/v1/data/{pageType}/registry", h.registry)

	mux.HandleFunc("POST /api/v1/ingest", h.ingestScan)
	mux.HandleFunc("POST /api/v1/ingest/apply", h.ingestApply)
}

func (h *Handler) health(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (h *Handler) serveOpenAPI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	_, _ = w.Write(h.openAPISpec)
}

func (h *Handler) swaggerUI(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = w.Write(h.swaggerHTML)
}

func (h *Handler) listSchemas(w http.ResponseWriter, r *http.Request) {
	items, err := h.Store.ListSchemaItems(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"items": items})
}

func (h *Handler) getSchema(w http.ResponseWriter, r *http.Request) {
	pageType := r.PathValue("pageType")
	if pageType == "" {
		writeErr(w, http.StatusBadRequest, "missing pageType")
		return
	}
	item, err := h.Store.GetSchemaWithStorage(r.Context(), pageType)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, item)
}

func (h *Handler) deleteSchema(w http.ResponseWriter, r *http.Request) {
	pageType := r.PathValue("pageType")
	if pageType == "" {
		writeErr(w, http.StatusBadRequest, "missing pageType")
		return
	}
	purge := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("mode")), "delete")
	res, err := h.Store.DeleteSchema(r.Context(), pageType, purge)
	if err != nil {
		if strings.Contains(err.Error(), "unknown page_type") {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		if strings.Contains(err.Error(), "cannot delete") {
			writeErr(w, http.StatusConflict, err.Error())
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) putSchema(w http.ResponseWriter, r *http.Request) {
	body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "read body")
		return
	}
	var def schema.PageSchema
	if err := json.Unmarshal(body, &def); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	res, err := h.Store.UpsertSchema(r.Context(), &def)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, res)
}

type importBody struct {
	File string `json:"file"`
}

func (h *Handler) importSchema(w http.ResponseWriter, r *http.Request) {
	var req importBody
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	base := filepath.Clean(h.SchemasDir)
	path := filepath.Clean(filepath.Join(base, filepath.FromSlash(req.File)))
	if !strings.HasPrefix(path, base) || path == base {
		writeErr(w, http.StatusBadRequest, "invalid file path")
		return
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			writeErr(w, http.StatusNotFound, "file not found")
			return
		}
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	var def schema.PageSchema
	if err := json.Unmarshal(raw, &def); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid schema JSON: "+err.Error())
		return
	}
	res, err := h.Store.UpsertSchema(r.Context(), &def)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"page_type":             res.PageType,
		"version":               res.Version,
		"data_table":            res.DataTable,
		"new_version_created":   res.NewVersionCreated,
		"status":                "imported",
		"file":                  req.File,
	})
}

type generateBody struct {
	PageType    string         `json:"page_type"`
	Slug        string         `json:"slug,omitempty"`
	FrontMatter map[string]any `json:"front_matter"`
	Body        string         `json:"body,omitempty"`
}

func (h *Handler) generate(w http.ResponseWriter, r *http.Request) {
	var req generateBody
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	if strings.TrimSpace(req.PageType) == "" {
		writeErr(w, http.StatusBadRequest, "page_type is required")
		return
	}
	if req.FrontMatter == nil {
		req.FrontMatter = map[string]any{}
	}
	def, err := h.Store.GetSchema(r.Context(), req.PageType)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	fm, err := def.ValidatePayload(req.FrontMatter)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.Store.ValidateReferenceFields(r.Context(), def, fm); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	fm, err = h.Store.ResolveFrontMatterRefs(r.Context(), def, fm)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	path, err := generator.WritePage(h.SiteRoot, def, req.Slug, fm, req.Body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"path": path, "status": "written"})
}

type generateFromRecordsBody struct {
	// PageType limits generation to one Schema. Empty = all registered Schemas.
	PageType string `json:"page_type,omitempty"`
}

type generateWrittenItem struct {
	PageType string `json:"page_type"`
	ID       int64  `json:"id"`
	Slug     string `json:"slug,omitempty"`
	Path     string `json:"path"`
}

type generateErrorItem struct {
	PageType string `json:"page_type"`
	ID       int64  `json:"id,omitempty"`
	Error    string `json:"error"`
}

func (h *Handler) generateFromRecords(w http.ResponseWriter, r *http.Request) {
	var req generateFromRecordsBody
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "read body")
		return
	}
	if len(strings.TrimSpace(string(raw))) > 0 {
		if err := json.Unmarshal(raw, &req); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
			return
		}
	}

	ctx := r.Context()
	var pageTypes []string
	if pt := strings.TrimSpace(req.PageType); pt != "" {
		if _, err := h.Store.GetSchema(ctx, pt); err != nil {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		pageTypes = []string{pt}
	} else {
		items, err := h.Store.ListSchemaItems(ctx)
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		pageTypes = make([]string, 0, len(items))
		for _, it := range items {
			pageTypes = append(pageTypes, it.Schema.PageType)
		}
	}

	var written []generateWrittenItem
	var errs []generateErrorItem

	for _, pageType := range pageTypes {
		def, err := h.Store.GetSchema(ctx, pageType)
		if err != nil {
			errs = append(errs, generateErrorItem{PageType: pageType, Error: err.Error()})
			continue
		}
		rows, err := h.Store.ListRecords(ctx, pageType, 0)
		if err != nil {
			errs = append(errs, generateErrorItem{PageType: pageType, Error: err.Error()})
			continue
		}
		for _, row := range rows {
			payload, err := store.PayloadFromRecord(def, row)
			if err != nil {
				id, _ := row["id"].(int64)
				errs = append(errs, generateErrorItem{PageType: pageType, ID: id, Error: err.Error()})
				continue
			}
			fm, err := def.ValidatePayload(payload.FrontMatter)
			if err != nil {
				errs = append(errs, generateErrorItem{PageType: pageType, ID: payload.ID, Error: err.Error()})
				continue
			}
			if err := h.Store.ValidateReferenceFields(ctx, def, fm); err != nil {
				errs = append(errs, generateErrorItem{PageType: pageType, ID: payload.ID, Error: err.Error()})
				continue
			}
			fm, err = h.Store.ResolveFrontMatterRefs(ctx, def, fm)
			if err != nil {
				errs = append(errs, generateErrorItem{PageType: pageType, ID: payload.ID, Error: err.Error()})
				continue
			}
			path, err := generator.WritePage(h.SiteRoot, def, payload.Slug, fm, payload.Body)
			if err != nil {
				errs = append(errs, generateErrorItem{PageType: pageType, ID: payload.ID, Error: err.Error()})
				continue
			}
			written = append(written, generateWrittenItem{
				PageType: pageType,
				ID:       payload.ID,
				Slug:     payload.Slug,
				Path:     path,
			})
		}
	}

	status := "written"
	if len(written) == 0 && len(errs) > 0 {
		status = "failed"
	} else if len(errs) > 0 {
		status = "partial"
	} else if len(written) == 0 {
		status = "noop"
	}

	code := http.StatusOK
	if status == "failed" {
		code = http.StatusBadRequest
	}
	writeJSON(w, code, map[string]any{
		"status":        status,
		"pages_written": len(written),
		"error_count":   len(errs),
		"written":       written,
		"errors":        errs,
	})
}

func (h *Handler) buildSite(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	res, err := build.RunHugo(ctx, h.SiteRoot)
	if err != nil {
		payload := map[string]any{
			"status":    "failed",
			"error":     err.Error(),
			"site_root": h.SiteRoot,
		}
		if res != nil {
			payload["exit_code"] = res.ExitCode
			payload["stdout"] = res.Stdout
			payload["stderr"] = res.Stderr
			payload["public_dir"] = res.Public
			payload["duration"] = res.Duration
		}
		writeJSON(w, http.StatusBadRequest, payload)
		return
	}
	payload := map[string]any{
		"status":     "built",
		"site_root":  h.SiteRoot,
		"exit_code":  res.ExitCode,
		"stdout":     res.Stdout,
		"stderr":     res.Stderr,
		"public_dir": res.Public,
		"duration":   res.Duration,
	}
	if prev := h.syncPreviewAfterBuild(res.Public); prev != nil {
		payload["preview"] = prev
	}
	writeJSON(w, http.StatusOK, payload)
}

type recordBody struct {
	Slug        *string        `json:"slug,omitempty"`
	FrontMatter map[string]any `json:"front_matter"`
	Body        string         `json:"body,omitempty"`
}

func (h *Handler) createRecord(w http.ResponseWriter, r *http.Request) {
	pageType := r.PathValue("pageType")
	if pageType == "" {
		writeErr(w, http.StatusBadRequest, "missing pageType")
		return
	}
	var req recordBody
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	if req.FrontMatter == nil {
		req.FrontMatter = map[string]any{}
	}
	id, err := h.Store.InsertRecord(r.Context(), pageType, req.Slug, req.FrontMatter, req.Body)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"id": id, "page_type": pageType, "status": "inserted"})
}

func (h *Handler) listRecords(w http.ResponseWriter, r *http.Request) {
	pageType := r.PathValue("pageType")
	if pageType == "" {
		writeErr(w, http.StatusBadRequest, "missing pageType")
		return
	}
	ver := 0
	if v := strings.TrimSpace(r.URL.Query().Get("version")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			writeErr(w, http.StatusBadRequest, "invalid version")
			return
		}
		ver = n
	}
	rows, err := h.Store.ListRecords(r.Context(), pageType, ver)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"page_type": pageType, "records": rows})
}

func (h *Handler) getRecord(w http.ResponseWriter, r *http.Request) {
	pageType := r.PathValue("pageType")
	idStr := r.PathValue("id")
	if pageType == "" || idStr == "" {
		writeErr(w, http.StatusBadRequest, "missing pageType or id")
		return
	}
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid id")
		return
	}
	ver := 0
	if v := strings.TrimSpace(r.URL.Query().Get("version")); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 0 {
			writeErr(w, http.StatusBadRequest, "invalid version")
			return
		}
		ver = n
	}
	row, err := h.Store.GetRecord(r.Context(), pageType, ver, id)
	if err != nil {
		writeErr(w, http.StatusNotFound, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, row)
}

func (h *Handler) registry(w http.ResponseWriter, r *http.Request) {
	pageType := r.PathValue("pageType")
	if pageType == "" {
		writeErr(w, http.StatusBadRequest, "missing pageType")
		return
	}
	entries, err := h.Store.ListRegistry(r.Context(), pageType)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"page_type": pageType, "versions": entries})
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, code int, msg string) {
	writeJSON(w, code, map[string]string{"error": msg})
}

type ingestScanBody struct {
	Path string `json:"path"`
}

func (h *Handler) ingestScan(w http.ResponseWriter, r *http.Request) {
	var req ingestScanBody
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	dir := strings.TrimSpace(req.Path)
	if dir == "" {
		writeErr(w, http.StatusBadRequest, "path is required")
		return
	}
	result, err := ingest.ScanDirectory(dir)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, result)
}

type ingestApplyBody struct {
	Sections []ingestApplySection `json:"sections"`
}
type ingestApplySection struct {
	Schema schema.PageSchema `json:"schema"`
	Files  []ingestApplyFile `json:"files"`
}
type ingestApplyFile struct {
	Slug        string         `json:"slug"`
	FrontMatter map[string]any `json:"front_matter"`
	Body        string         `json:"body"`
}

func (h *Handler) ingestApply(w http.ResponseWriter, r *http.Request) {
	var req ingestApplyBody
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}

	type sectionResult struct {
		PageType       string `json:"page_type"`
		SchemaVersion  int    `json:"schema_version"`
		RecordsCreated int    `json:"records_created"`
	}

	var results []sectionResult
	ctx := r.Context()

	for _, sec := range req.Sections {
		res, err := h.Store.UpsertSchema(ctx, &sec.Schema)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "schema "+sec.Schema.PageType+": "+err.Error())
			return
		}

		created := 0
		for _, f := range sec.Files {
			fm := f.FrontMatter
			if fm == nil {
				fm = map[string]any{}
			}
			slug := f.Slug
			_, err := h.Store.InsertRecord(ctx, sec.Schema.PageType, &slug, fm, f.Body)
			if err != nil {
				writeErr(w, http.StatusBadRequest,
					"record "+sec.Schema.PageType+"/"+f.Slug+": "+err.Error())
				return
			}
			created++
		}
		results = append(results, sectionResult{
			PageType:       sec.Schema.PageType,
			SchemaVersion:  res.Version,
			RecordsCreated: created,
		})
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"status":   "applied",
		"sections": results,
	})
}

// LoadSchemasFromDir imports every *.json in dir (non-recursive) into the store.
func LoadSchemasFromDir(ctx context.Context, st *store.Store, dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".json") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, e.Name()))
		if err != nil {
			return err
		}
		var def schema.PageSchema
		if err := json.Unmarshal(raw, &def); err != nil {
			return err
		}
		if _, err := st.UpsertSchema(ctx, &def); err != nil {
			return err
		}
	}
	return nil
}
