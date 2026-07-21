package api

import (
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strings"

	"github.com/static-site-builder/hugo-generator-api/internal/publish"
)

type publishBody struct {
	SourceKind  string               `json:"source_kind,omitempty"`
	SourcePath  string               `json:"source_path,omitempty"`
	SyncMode    string               `json:"sync_mode,omitempty"`
	Destination *publish.Destination `json:"destination,omitempty"`
}

func (h *Handler) publishSite(w http.ResponseWriter, r *http.Request) {
	if h.Publish == nil || strings.TrimSpace(h.Publish.BaseURL) == "" {
		writeErr(w, http.StatusServiceUnavailable,
			"publish not configured: set PUBLISH_URL to the publisher base URL (e.g. http://publisher:8090)")
		return
	}

	var req publishBody
	if r.Body != nil {
		defer r.Body.Close()
		raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			writeErr(w, http.StatusBadRequest, "read body: "+err.Error())
			return
		}
		if len(strings.TrimSpace(string(raw))) > 0 {
			if err := json.Unmarshal(raw, &req); err != nil {
				writeErr(w, http.StatusBadRequest, "invalid JSON: "+err.Error())
				return
			}
		}
	}

	if req.SourceKind != "" && !strings.EqualFold(req.SourceKind, publish.SourceKindLocal) {
		writeErr(w, http.StatusBadRequest, "source_kind must be local (s3 not implemented yet)")
		return
	}
	if req.SyncMode != "" {
		mode := strings.ToLower(strings.TrimSpace(req.SyncMode))
		if mode != publish.SyncModeReplace && mode != publish.SyncModeMirror {
			writeErr(w, http.StatusBadRequest, "sync_mode must be replace or mirror")
			return
		}
		req.SyncMode = mode
	}

	localSource := filepath.Join(h.SiteRoot, publish.DefaultPublicDir)
	if strings.TrimSpace(req.SourcePath) != "" {
		localSource = filepath.Clean(req.SourcePath)
	}
	if err := publish.ValidateLocalSource(localSource); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{
			"status":      "failed",
			"error":       err.Error(),
			"source_path": localSource,
		})
		return
	}

	trigger := publish.TriggerRequest{
		SourceKind:  publish.SourceKindLocal,
		SyncMode:    req.SyncMode,
		Destination: req.Destination,
	}
	// Only forward source_path when the caller set it explicitly (Compose usually
	// relies on the publisher's PUBLISH_SOURCE_PATH mount instead).
	if strings.TrimSpace(req.SourcePath) != "" {
		trigger.SourcePath = req.SourcePath
	}

	result, pubCode, err := h.Publish.Trigger(r.Context(), trigger)
	if err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{
			"status":        "failed",
			"error":         err.Error(),
			"publisher_url": h.Publish.BaseURL,
		})
		return
	}

	out := map[string]any{
		"status":        result.Status,
		"sync_mode":     result.SyncMode,
		"source_path":   result.SourcePath,
		"bucket":        result.Bucket,
		"prefix":        result.Prefix,
		"uploaded":      result.Uploaded,
		"deleted":       result.Deleted,
		"duration":      result.Duration,
		"publisher_url": h.Publish.BaseURL,
	}
	if result.Error != "" {
		out["error"] = result.Error
	}

	code := http.StatusOK
	switch {
	case pubCode == http.StatusConflict:
		code = http.StatusConflict
	case pubCode == http.StatusBadRequest:
		code = http.StatusBadRequest
	case pubCode >= 500 || result.Status == "failed":
		code = http.StatusBadGateway
	case pubCode >= 200 && pubCode < 300:
		code = http.StatusOK
	default:
		code = http.StatusBadGateway
	}
	writeJSON(w, code, out)
}
