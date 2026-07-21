package api

import (
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/static-site-builder/hugo-generator-api/internal/schema"
	"github.com/static-site-builder/hugo-generator-api/internal/theme"
)

func (h *Handler) themeLibrary() (*theme.Library, error) {
	return theme.NewLibrary(h.ThemesDir)
}

type importThemeBody struct {
	ID         string `json:"id"`
	Name       string `json:"name,omitempty"`
	Version    string `json:"version,omitempty"`
	SourcePath string `json:"source_path"`
	Source     string `json:"source,omitempty"`
	Replace    bool   `json:"replace,omitempty"`
}

func (h *Handler) importTheme(w http.ResponseWriter, r *http.Request) {
	ct := r.Header.Get("Content-Type")
	if strings.HasPrefix(ct, "multipart/form-data") {
		h.importThemeMultipart(w, r)
		return
	}

	var req importThemeBody
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<20)).Decode(&req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
		return
	}
	if strings.TrimSpace(req.SourcePath) == "" {
		writeErr(w, http.StatusBadRequest, "source_path is required")
		return
	}
	h.doImportTheme(w, r, req, req.SourcePath)
}

func (h *Handler) importThemeMultipart(w http.ResponseWriter, r *http.Request) {
	if err := r.ParseMultipartForm(64 << 20); err != nil {
		writeErr(w, http.StatusBadRequest, "multipart: "+err.Error())
		return
	}
	req := importThemeBody{
		ID:      r.FormValue("id"),
		Name:    r.FormValue("name"),
		Version: r.FormValue("version"),
		Source:  r.FormValue("source"),
		Replace: strings.EqualFold(r.FormValue("replace"), "true") || r.FormValue("replace") == "1",
	}
	file, hdr, err := r.FormFile("file")
	if err != nil {
		writeErr(w, http.StatusBadRequest, "file is required: "+err.Error())
		return
	}
	defer file.Close()

	tmp, err := os.CreateTemp("", "theme-upload-*"+filepath.Ext(hdr.Filename))
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	tmpPath := tmp.Name()
	defer func() { _ = os.Remove(tmpPath) }()
	if _, err := io.Copy(tmp, io.LimitReader(file, 64<<20)); err != nil {
		_ = tmp.Close()
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := tmp.Close(); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if req.Source == "" {
		req.Source = hdr.Filename
	}
	h.doImportTheme(w, r, req, tmpPath)
}

func (h *Handler) doImportTheme(w http.ResponseWriter, r *http.Request, req importThemeBody, srcPath string) {
	lib, err := h.themeLibrary()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	res, err := lib.ImportFromPath(srcPath, theme.ImportOptions{
		ID:      req.ID,
		Name:    req.Name,
		Version: req.Version,
		Source:  req.Source,
		Replace: req.Replace,
	})
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "already exists") {
			status = http.StatusConflict
		}
		writeErr(w, status, err.Error())
		return
	}
	saved, err := h.Store.UpsertTheme(r.Context(), &res.Meta)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{
		"status": "imported",
		"theme":  saved,
	})
}

func (h *Handler) scanThemeSignals(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("themeId")
	if _, err := h.Store.GetTheme(r.Context(), id); err != nil {
		if strings.Contains(err.Error(), "unknown theme") {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	lib, err := h.themeLibrary()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	sig, err := lib.ScanSchemaSignalsForID(id)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"theme_id": id,
		"signals":  sig,
	})
}

func (h *Handler) suggestThemeSchemas(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("themeId")
	if _, err := h.Store.GetTheme(r.Context(), id); err != nil {
		if strings.Contains(err.Error(), "unknown theme") {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	lib, err := h.themeLibrary()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	sig, schemas, err := lib.SuggestSchemasForID(id)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	existing := map[string]bool{}
	if items, err := h.Store.ListSchemaItems(r.Context()); err == nil {
		for _, it := range items {
			existing[it.Schema.PageType] = true
		}
	}

	type suggestion struct {
		schema.PageSchema
		AlreadyExists bool `json:"already_exists"`
	}
	out := make([]suggestion, 0, len(schemas))
	conflicts := make([]string, 0)
	for _, s := range schemas {
		exists := existing[s.PageType]
		out = append(out, suggestion{PageSchema: s, AlreadyExists: exists})
		if exists {
			conflicts = append(conflicts, s.PageType)
		}
	}

	includeSignals := strings.EqualFold(r.URL.Query().Get("include_signals"), "true") ||
		r.URL.Query().Get("include_signals") == "1"

	resp := map[string]any{
		"theme_id":         id,
		"status":           "preview",
		"schemas":          out,
		"count":            len(out),
		"conflict_count":   len(conflicts),
		"conflicts":        conflicts,
	}
	if includeSignals {
		resp["signals"] = sig
	}
	writeJSON(w, http.StatusOK, resp)
}

type applyThemeSchemasBody struct {
	// OnConflict: skip (default) | overwrite | fail
	OnConflict string   `json:"on_conflict,omitempty"`
	PageTypes  []string `json:"page_types,omitempty"` // optional filter; empty = all suggestions
}

func (h *Handler) applyThemeSchemas(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("themeId")
	if _, err := h.Store.GetTheme(r.Context(), id); err != nil {
		if strings.Contains(err.Error(), "unknown theme") {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	var req applyThemeSchemasBody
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
	policy := strings.ToLower(strings.TrimSpace(req.OnConflict))
	if policy == "" {
		policy = "skip"
	}
	switch policy {
	case "skip", "overwrite", "fail":
	default:
		writeErr(w, http.StatusBadRequest, `on_conflict must be "skip", "overwrite", or "fail"`)
		return
	}

	lib, err := h.themeLibrary()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	_, schemas, err := lib.SuggestSchemasForID(id)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	filter := map[string]struct{}{}
	for _, pt := range req.PageTypes {
		pt = strings.TrimSpace(pt)
		if pt != "" {
			filter[pt] = struct{}{}
		}
	}
	if len(filter) > 0 {
		filtered := schemas[:0]
		for _, s := range schemas {
			if _, ok := filter[s.PageType]; ok {
				filtered = append(filtered, s)
			}
		}
		schemas = filtered
	}

	existing := map[string]bool{}
	if items, err := h.Store.ListSchemaItems(r.Context()); err == nil {
		for _, it := range items {
			existing[it.Schema.PageType] = true
		}
	}

	var conflicts []string
	for _, s := range schemas {
		if existing[s.PageType] {
			conflicts = append(conflicts, s.PageType)
		}
	}
	if policy == "fail" && len(conflicts) > 0 {
		writeJSON(w, http.StatusConflict, map[string]any{
			"status":   "conflict",
			"theme_id": id,
			"error":    "one or more suggested page_types already exist",
			"conflicts": conflicts,
		})
		return
	}

	type appliedItem struct {
		PageType          string `json:"page_type"`
		Action            string `json:"action"` // created | updated | skipped
		Version           int    `json:"version,omitempty"`
		DataTable         string `json:"data_table,omitempty"`
		NewVersionCreated bool   `json:"new_version_created,omitempty"`
	}

	var applied []appliedItem
	var skipped []string
	ctx := r.Context()

	for _, s := range schemas {
		def := s
		exists := existing[def.PageType]
		if exists && policy == "skip" {
			skipped = append(skipped, def.PageType)
			applied = append(applied, appliedItem{PageType: def.PageType, Action: "skipped"})
			continue
		}
		res, err := h.Store.UpsertSchema(ctx, &def)
		if err != nil {
			writeErr(w, http.StatusBadRequest, "schema "+def.PageType+": "+err.Error())
			return
		}
		action := "created"
		if exists {
			action = "updated"
		}
		applied = append(applied, appliedItem{
			PageType:          res.PageType,
			Action:            action,
			Version:           res.Version,
			DataTable:         res.DataTable,
			NewVersionCreated: res.NewVersionCreated,
		})
	}

	created, updated, skippedN := 0, 0, 0
	for _, it := range applied {
		switch it.Action {
		case "created":
			created++
		case "updated":
			updated++
		case "skipped":
			skippedN++
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":        "applied",
		"theme_id":      id,
		"on_conflict":   policy,
		"applied":       applied,
		"created_count": created,
		"updated_count": updated,
		"skipped_count": skippedN,
		"skipped":       skipped,
	})
}

func (h *Handler) listThemes(w http.ResponseWriter, r *http.Request) {
	items, err := h.Store.ListThemes(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	selected, err := h.Store.GetSelectedThemeID(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if items == nil {
		items = []theme.Meta{}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"items":          items,
		"selected_theme": selected,
	})
}

func (h *Handler) getTheme(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("themeId")
	meta, err := h.Store.GetTheme(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "unknown theme") {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	selected, _ := h.Store.GetSelectedThemeID(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{
		"theme":    meta,
		"selected": selected == meta.ID,
	})
}

func (h *Handler) deleteTheme(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("themeId")
	purge := strings.EqualFold(strings.TrimSpace(r.URL.Query().Get("purge")), "true") ||
		r.URL.Query().Get("purge") == "1"

	if err := h.Store.DeleteTheme(r.Context(), id); err != nil {
		if strings.Contains(err.Error(), "unknown theme") {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	selected, _ := h.Store.GetSelectedThemeID(r.Context())
	clearedSelection := false
	if selected == id {
		_ = h.Store.SetSelectedThemeID(r.Context(), "")
		clearedSelection = true
	}

	filesRemoved := false
	if purge {
		lib, err := h.themeLibrary()
		if err == nil {
			if dir, err := lib.Dir(id); err == nil {
				if err := os.RemoveAll(dir); err == nil {
					filesRemoved = true
				}
			}
		}
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":            "deleted",
		"id":                id,
		"files_removed":     filesRemoved,
		"cleared_selection": clearedSelection,
	})
}

func (h *Handler) getSelectedTheme(w http.ResponseWriter, r *http.Request) {
	meta, err := h.Store.GetSelectedTheme(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if meta == nil {
		writeJSON(w, http.StatusOK, map[string]any{
			"selected_theme": "",
			"theme":          nil,
		})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"selected_theme": meta.ID,
		"theme":          meta,
	})
}

func (h *Handler) selectTheme(w http.ResponseWriter, r *http.Request) {
	id := strings.TrimSpace(r.PathValue("themeId"))
	if id == "" {
		writeErr(w, http.StatusBadRequest, "theme id is required")
		return
	}

	meta, err := h.Store.GetTheme(r.Context(), id)
	if err != nil {
		if strings.Contains(err.Error(), "unknown theme") {
			writeErr(w, http.StatusNotFound, err.Error())
			return
		}
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}

	lib, err := h.themeLibrary()
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	themeDir, err := lib.Dir(id)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	exists, err := lib.Exists(id)
	if err != nil || !exists {
		writeErr(w, http.StatusBadRequest, "theme files missing from library; re-import the theme")
		return
	}

	configPath, err := theme.ApplyToSite(h.SiteRoot, themeDir, id)
	if err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := h.Store.SetSelectedThemeID(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{
		"status":      "selected",
		"theme":       meta,
		"config_path": configPath,
		"site_theme":  filepath.Join(h.SiteRoot, "themes", id),
	})
}
