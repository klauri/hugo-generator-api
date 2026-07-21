package publish

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestClientTriggerOK(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/publish" || r.Method != http.MethodPost {
			t.Fatalf("unexpected %s %s", r.Method, r.URL.Path)
		}
		var req TriggerRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Fatal(err)
		}
		if req.SyncMode != "mirror" {
			t.Fatalf("sync_mode=%q", req.SyncMode)
		}
		_ = json.NewEncoder(w).Encode(Result{
			Status:     "published",
			SyncMode:   "mirror",
			SourcePath: "/data/site/public",
			Bucket:     "b",
			Duration:   "1s",
		})
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL, HTTPClient: srv.Client()}
	res, code, err := c.Trigger(context.Background(), TriggerRequest{SyncMode: "mirror"})
	if err != nil {
		t.Fatal(err)
	}
	if code != http.StatusOK {
		t.Fatalf("code %d", code)
	}
	if res.Status != "published" || res.Bucket != "b" {
		t.Fatalf("%+v", res)
	}
}

func TestClientTriggerConflict(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusConflict)
		_ = json.NewEncoder(w).Encode(Result{Status: "failed", Error: "publish already in progress"})
	}))
	defer srv.Close()

	c := &Client{BaseURL: srv.URL, HTTPClient: srv.Client()}
	res, code, err := c.Trigger(context.Background(), TriggerRequest{})
	if err != nil {
		t.Fatal(err)
	}
	if code != http.StatusConflict {
		t.Fatalf("code %d", code)
	}
	if res.Status != "failed" {
		t.Fatalf("%+v", res)
	}
}

func TestNewClientFromEnvEmpty(t *testing.T) {
	t.Setenv(EnvPublisherURL, "")
	if NewClientFromEnv() != nil {
		t.Fatal("expected nil")
	}
}
