// Command publisher serves an on-request HTTP entrypoint that runs R2 sync (G4 / T4.3).
// See docs/PUBLISH.md and publisher/README.md.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"log"
	"net/http"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const (
	defaultListen   = ":8090"
	defaultSyncPath = "/app/sync.sh"
)

type destination struct {
	Bucket   string `json:"bucket,omitempty"`
	Prefix   string `json:"prefix,omitempty"`
	Endpoint string `json:"endpoint,omitempty"`
	Region   string `json:"region,omitempty"`
}

type publishRequest struct {
	SourceKind  string       `json:"source_kind,omitempty"`
	SourcePath  string       `json:"source_path,omitempty"`
	SyncMode    string       `json:"sync_mode,omitempty"`
	Destination *destination `json:"destination,omitempty"`
}

type publishResponse struct {
	Status     string `json:"status"`
	SyncMode   string `json:"sync_mode,omitempty"`
	SourcePath string `json:"source_path,omitempty"`
	Bucket     string `json:"bucket,omitempty"`
	Prefix     string `json:"prefix,omitempty"`
	Duration   string `json:"duration,omitempty"`
	Error      string `json:"error,omitempty"`
}

type server struct {
	syncPath string
	mu       sync.Mutex
	busy     bool
}

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(runHealthcheck())
	}

	listen := envOr("PUBLISH_LISTEN", defaultListen)
	syncPath := envOr("PUBLISH_SYNC_SCRIPT", defaultSyncPath)

	s := &server{syncPath: syncPath}
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", s.handleHealthz)
	mux.HandleFunc("GET /", s.handleRoot)
	mux.HandleFunc("POST /v1/publish", s.handlePublish)
	mux.HandleFunc("POST /publish", s.handlePublish) // alias for convenience

	log.Printf("[publisher] listening on %s (POST /v1/publish)", listen)
	if err := http.ListenAndServe(listen, mux); err != nil {
		log.Fatal(err)
	}
}

func runHealthcheck() int {
	listen := envOr("PUBLISH_LISTEN", defaultListen)
	host := listen
	if strings.HasPrefix(host, ":") {
		host = "127.0.0.1" + host
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get("http://" + host + "/healthz")
	if err != nil {
		log.Printf("[publisher] healthcheck failed: %v", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		log.Printf("[publisher] healthcheck status %d", resp.StatusCode)
		return 1
	}
	return 0
}

func (s *server) handleHealthz(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{"status": "ok"})
}

func (s *server) handleRoot(w http.ResponseWriter, _ *http.Request) {
	writeJSON(w, http.StatusOK, map[string]string{
		"service": "hugo-r2-publisher",
		"healthz": "/healthz",
		"publish": "POST /v1/publish",
	})
}

func (s *server) handlePublish(w http.ResponseWriter, r *http.Request) {
	var req publishRequest
	if r.Body != nil {
		defer r.Body.Close()
		body, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
		if err != nil {
			writeJSON(w, http.StatusBadRequest, publishResponse{Status: "failed", Error: "read body: " + err.Error()})
			return
		}
		if len(bytes.TrimSpace(body)) > 0 {
			if err := json.Unmarshal(body, &req); err != nil {
				writeJSON(w, http.StatusBadRequest, publishResponse{Status: "failed", Error: "invalid JSON: " + err.Error()})
				return
			}
		}
	}

	if req.SourceKind != "" && req.SourceKind != "local" {
		writeJSON(w, http.StatusBadRequest, publishResponse{
			Status: "failed",
			Error:  "source_kind must be local (s3 not implemented yet)",
		})
		return
	}
	if req.SyncMode != "" && req.SyncMode != "replace" && req.SyncMode != "mirror" {
		writeJSON(w, http.StatusBadRequest, publishResponse{
			Status: "failed",
			Error:  "sync_mode must be replace or mirror",
		})
		return
	}

	if !s.tryLock() {
		writeJSON(w, http.StatusConflict, publishResponse{
			Status: "failed",
			Error:  "publish already in progress",
		})
		return
	}
	defer s.unlock()

	env := os.Environ()
	env = applyOverrides(env, req)

	ctx, cancel := context.WithTimeout(r.Context(), publishTimeout())
	defer cancel()

	cmd := exec.CommandContext(ctx, s.syncPath)
	cmd.Env = env
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr

	err := cmd.Run()
	out := strings.TrimSpace(stdout.String())
	errOut := strings.TrimSpace(stderr.String())

	if err != nil {
		msg := err.Error()
		if ctx.Err() == context.DeadlineExceeded {
			msg = "publish timed out"
		} else if errOut != "" {
			msg = lastLine(errOut)
		} else if out != "" {
			msg = lastLine(out)
		}
		log.Printf("[publisher] publish failed: %s", msg)
		writeJSON(w, http.StatusInternalServerError, publishResponse{Status: "failed", Error: msg})
		return
	}

	resp := publishResponse{Status: "published"}
	if line := lastJSONObject(out); line != "" {
		if uerr := json.Unmarshal([]byte(line), &resp); uerr != nil {
			resp.Status = "published"
			resp.Duration = ""
		}
	}
	if resp.Status == "" {
		resp.Status = "published"
	}
	log.Printf("[publisher] publish ok sync_mode=%s duration=%s", resp.SyncMode, resp.Duration)
	writeJSON(w, http.StatusOK, resp)
}

func (s *server) tryLock() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy {
		return false
	}
	s.busy = true
	return true
}

func (s *server) unlock() {
	s.mu.Lock()
	s.busy = false
	s.mu.Unlock()
}

func applyOverrides(env []string, req publishRequest) []string {
	set := func(key, val string) {
		if val == "" {
			return
		}
		env = setEnv(env, key, val)
	}
	set("PUBLISH_SOURCE_PATH", req.SourcePath)
	set("PUBLISH_SYNC_MODE", req.SyncMode)
	if req.Destination != nil {
		set("R2_BUCKET", req.Destination.Bucket)
		// Allow clearing prefix only when key present with empty string — treat as set when Destination is non-nil
		env = setEnv(env, "R2_PREFIX", req.Destination.Prefix)
		set("R2_ENDPOINT", req.Destination.Endpoint)
		set("R2_REGION", req.Destination.Region)
	}
	return env
}

func setEnv(env []string, key, val string) []string {
	prefix := key + "="
	for i, e := range env {
		if strings.HasPrefix(e, prefix) {
			env[i] = prefix + val
			return env
		}
	}
	return append(env, prefix+val)
}

func publishTimeout() time.Duration {
	raw := os.Getenv("PUBLISH_TIMEOUT")
	if raw == "" {
		return 30 * time.Minute
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return 30 * time.Minute
	}
	return d
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func writeJSON(w http.ResponseWriter, code int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(code)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(true)
	_ = enc.Encode(v)
}

func lastLine(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	lines := strings.Split(s, "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

func lastJSONObject(s string) string {
	for _, line := range reverseLines(s) {
		line = strings.TrimSpace(line)
		if strings.HasPrefix(line, "{") && strings.HasSuffix(line, "}") {
			return line
		}
	}
	return ""
}

func reverseLines(s string) []string {
	lines := strings.Split(s, "\n")
	for i, j := 0, len(lines)-1; i < j; i, j = i+1, j-1 {
		lines[i], lines[j] = lines[j], lines[i]
	}
	return lines
}
