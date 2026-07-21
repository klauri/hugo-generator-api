package main

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestApplyOverrides(t *testing.T) {
	env := []string{
		"PUBLISH_SOURCE_PATH=/data/site/public",
		"PUBLISH_SYNC_MODE=replace",
		"R2_BUCKET=old",
		"R2_PREFIX=oldpref/",
	}
	req := publishRequest{
		SourcePath: "/tmp/out",
		SyncMode:   "mirror",
		Destination: &destination{
			Bucket: "newbucket",
			Prefix: "sites/a/",
			Region: "auto",
		},
	}
	got := applyOverrides(env, req)
	m := envMap(got)
	if m["PUBLISH_SOURCE_PATH"] != "/tmp/out" {
		t.Fatalf("source path: %q", m["PUBLISH_SOURCE_PATH"])
	}
	if m["PUBLISH_SYNC_MODE"] != "mirror" {
		t.Fatalf("sync mode: %q", m["PUBLISH_SYNC_MODE"])
	}
	if m["R2_BUCKET"] != "newbucket" {
		t.Fatalf("bucket: %q", m["R2_BUCKET"])
	}
	if m["R2_PREFIX"] != "sites/a/" {
		t.Fatalf("prefix: %q", m["R2_PREFIX"])
	}
	if m["R2_REGION"] != "auto" {
		t.Fatalf("region: %q", m["R2_REGION"])
	}
}

func TestLastJSONObject(t *testing.T) {
	in := "[publisher] status=published\n{\"status\":\"published\",\"sync_mode\":\"replace\"}\n"
	got := lastJSONObject(in)
	if got != `{"status":"published","sync_mode":"replace"}` {
		t.Fatalf("got %q", got)
	}
}

func TestHandleHealthz(t *testing.T) {
	s := &server{syncPath: "/bin/true"}
	rr := httptest.NewRecorder()
	s.handleHealthz(rr, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d", rr.Code)
	}
	var body map[string]string
	if err := json.Unmarshal(rr.Body.Bytes(), &body); err != nil {
		t.Fatal(err)
	}
	if body["status"] != "ok" {
		t.Fatalf("body %#v", body)
	}
}

func TestHandlePublishBusy(t *testing.T) {
	s := &server{syncPath: "/bin/true", busy: true}
	rr := httptest.NewRecorder()
	s.handlePublish(rr, httptest.NewRequest(http.MethodPost, "/v1/publish", strings.NewReader("{}")))
	if rr.Code != http.StatusConflict {
		t.Fatalf("status %d body %s", rr.Code, rr.Body.String())
	}
}

func TestHandlePublishRunsScript(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell sync script exercise is unix-oriented")
	}
	dir := t.TempDir()
	script := filepath.Join(dir, "sync.sh")
	content := "#!/bin/sh\necho '{\"status\":\"published\",\"sync_mode\":\"replace\",\"source_path\":\"/data\",\"bucket\":\"b\",\"prefix\":\"\",\"duration\":\"0s\"}'\n"
	if err := os.WriteFile(script, []byte(content), 0o755); err != nil {
		t.Fatal(err)
	}

	s := &server{syncPath: script}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/publish", strings.NewReader(`{"sync_mode":"replace"}`))
	s.handlePublish(rr, req)
	if rr.Code != http.StatusOK {
		t.Fatalf("status %d body %s", rr.Code, rr.Body.String())
	}
	var resp publishResponse
	if err := json.Unmarshal(rr.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Status != "published" {
		t.Fatalf("resp %#v", resp)
	}
}

func TestHandlePublishRejectsS3(t *testing.T) {
	s := &server{syncPath: "/bin/true"}
	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodPost, "/v1/publish", strings.NewReader(`{"source_kind":"s3"}`))
	s.handlePublish(rr, req)
	if rr.Code != http.StatusBadRequest {
		t.Fatalf("status %d", rr.Code)
	}
}

func envMap(env []string) map[string]string {
	m := make(map[string]string, len(env))
	for _, e := range env {
		k, v, ok := strings.Cut(e, "=")
		if ok {
			m[k] = v
		}
	}
	return m
}
