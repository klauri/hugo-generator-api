package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/static-site-builder/hugo-generator-api/internal/api"
	"github.com/static-site-builder/hugo-generator-api/internal/openapi"
	"github.com/static-site-builder/hugo-generator-api/internal/preview"
	"github.com/static-site-builder/hugo-generator-api/internal/store"
)

func main() {
	addr := os.Getenv("HUGO_GEN_ADDR")
	if addr == "" {
		addr = ":8080"
	}
	dbPath := os.Getenv("HUGO_GEN_DB")
	if dbPath == "" {
		dbPath = "hugo-schemas.db"
	}
	absDB, err := filepath.Abs(dbPath)
	if err != nil {
		log.Fatal(err)
	}
	dsn := "file:" + filepath.ToSlash(absDB) + "?mode=rwc"

	siteRoot := os.Getenv("HUGO_SITE_ROOT")
	if siteRoot == "" {
		wd, _ := os.Getwd()
		siteRoot = filepath.Join(wd, "..", "sample-site")
	}
	siteRoot, err = filepath.Abs(siteRoot)
	if err != nil {
		log.Fatal(err)
	}

	schemasDir := os.Getenv("HUGO_GEN_SCHEMAS_DIR")
	if schemasDir == "" {
		wd, _ := os.Getwd()
		schemasDir = filepath.Join(wd, "schemas")
	}
	schemasDir, err = filepath.Abs(schemasDir)
	if err != nil {
		log.Fatal(err)
	}

	themesDir := os.Getenv("HUGO_GEN_THEMES_DIR")
	if themesDir == "" {
		wd, _ := os.Getwd()
		themesDir = filepath.Join(wd, "theme-library")
	}
	themesDir, err = filepath.Abs(themesDir)
	if err != nil {
		log.Fatal(err)
	}
	if err := os.MkdirAll(themesDir, 0o755); err != nil {
		log.Fatal("theme library: ", err)
	}

	st, err := store.Open(dsn)
	if err != nil {
		log.Fatal("sqlite: ", err)
	}
	defer st.Close()

	if os.Getenv("HUGO_GEN_SKIP_LOAD") == "" {
		ctx := context.Background()
		if err := api.LoadSchemasFromDir(ctx, st, schemasDir); err != nil {
			log.Fatal("load schemas: ", err)
		}
	} else {
		log.Println("Skipping schema auto-load (HUGO_GEN_SKIP_LOAD is set)")
	}

	h := api.NewHandler(st, siteRoot, schemasDir, themesDir, os.Getenv("PUBLISH_URL"), openapi.Spec, openapi.SwaggerHTML)
	if previewDir := strings.TrimSpace(os.Getenv("PREVIEW_DIR")); previewDir != "" {
		absPreview, err := filepath.Abs(previewDir)
		if err != nil {
			log.Fatal("PREVIEW_DIR: ", err)
		}
		if err := os.MkdirAll(absPreview, 0o755); err != nil {
			log.Fatal("PREVIEW_DIR: ", err)
		}
		h.PreviewDir = absPreview
		h.PreviewURL = strings.TrimSpace(os.Getenv("PREVIEW_URL"))
		if err := preview.EnsurePlaceholder(absPreview); err != nil {
			log.Println("preview placeholder:", err)
		}
	}
	mux := http.NewServeMux()
	h.Register(mux)

	// Publish can run for a long time (rclone sync); keep write timeout above PUBLISH_TIMEOUT default.
	writeTimeout := 35 * time.Minute
	if v := os.Getenv("HUGO_GEN_WRITE_TIMEOUT"); v != "" {
		if d, err := time.ParseDuration(v); err == nil && d > 0 {
			writeTimeout = d
		}
	}

	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      writeTimeout,
		IdleTimeout:       120 * time.Second,
	}
	pubURL := os.Getenv("PUBLISH_URL")
	if pubURL == "" {
		pubURL = "(unset — POST /api/v1/publish disabled)"
	}
	previewInfo := "(disabled)"
	if h.PreviewDir != "" {
		previewInfo = h.PreviewDir
		if h.PreviewURL != "" {
			previewInfo += " → " + h.PreviewURL
		}
	}
	log.Printf("Hugo Generator API listening on %s (site root: %s, schemas: %s, themes: %s, db: %s, publish: %s, preview: %s)", addr, siteRoot, schemasDir, themesDir, absDB, pubURL, previewInfo)
	log.Printf("Swagger UI: http://localhost%s/swagger (or your host)", addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
