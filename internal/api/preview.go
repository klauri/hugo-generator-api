package api

import (
	"net/http"
	"path/filepath"
	"strings"

	"github.com/static-site-builder/hugo-generator-api/internal/preview"
	"github.com/static-site-builder/hugo-generator-api/internal/publish"
)

func (h *Handler) getPreview(w http.ResponseWriter, r *http.Request) {
	if strings.TrimSpace(h.PreviewDir) == "" {
		writeJSON(w, http.StatusOK, map[string]any{
			"status": "disabled",
			"error":  "preview not configured: set PREVIEW_DIR",
		})
		return
	}
	st := preview.Inspect(h.PreviewDir, h.PreviewURL)
	writeJSON(w, http.StatusOK, st)
}

func (h *Handler) refreshPreview(w http.ResponseWriter, r *http.Request) {
	if strings.TrimSpace(h.PreviewDir) == "" {
		writeErr(w, http.StatusServiceUnavailable, "preview not configured: set PREVIEW_DIR")
		return
	}
	src := filepath.Join(h.SiteRoot, publish.DefaultPublicDir)
	res, err := preview.Sync(src, h.PreviewDir)
	res.PreviewURL = strings.TrimRight(strings.TrimSpace(h.PreviewURL), "/")
	if err != nil {
		res.Status = "failed"
		res.Error = err.Error()
		writeJSON(w, http.StatusBadRequest, res)
		return
	}
	writeJSON(w, http.StatusOK, res)
}

func (h *Handler) syncPreviewAfterBuild(publicDir string) map[string]any {
	if strings.TrimSpace(h.PreviewDir) == "" {
		return nil
	}
	res, err := preview.Sync(publicDir, h.PreviewDir)
	out := map[string]any{
		"status":      res.Status,
		"preview_dir": res.PreviewDir,
		"files":       res.Files,
		"duration":    res.Duration,
	}
	if u := strings.TrimRight(strings.TrimSpace(h.PreviewURL), "/"); u != "" {
		out["preview_url"] = u
	}
	if err != nil {
		out["status"] = "failed"
		out["error"] = err.Error()
	}
	return out
}
