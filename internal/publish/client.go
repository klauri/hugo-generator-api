package publish

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"
	"time"
)

// EnvPublisherURL is the API → publisher base URL (e.g. http://publisher:8090).
const EnvPublisherURL = "PUBLISH_URL"

// TriggerRequest is an optional body sent to the publisher (credentials stay on the publisher).
type TriggerRequest struct {
	SourceKind  string       `json:"source_kind,omitempty"`
	SourcePath  string       `json:"source_path,omitempty"`
	SyncMode    string       `json:"sync_mode,omitempty"`
	Destination *Destination `json:"destination,omitempty"`
}

// Client calls the publisher HTTP entrypoint (T4.3).
type Client struct {
	BaseURL    string
	HTTPClient *http.Client
}

// NewClientFromEnv builds a client from PUBLISH_URL, or nil if unset.
func NewClientFromEnv() *Client {
	base := strings.TrimSpace(os.Getenv(EnvPublisherURL))
	if base == "" {
		return nil
	}
	return &Client{BaseURL: strings.TrimRight(base, "/")}
}

func (c *Client) httpClient() *http.Client {
	if c != nil && c.HTTPClient != nil {
		return c.HTTPClient
	}
	return &http.Client{Timeout: clientTimeout()}
}

func clientTimeout() time.Duration {
	raw := os.Getenv(EnvTimeout)
	if raw == "" {
		return 30 * time.Minute
	}
	d, err := time.ParseDuration(raw)
	if err != nil || d <= 0 {
		return 30 * time.Minute
	}
	return d
}

// Trigger POSTs to {base}/v1/publish and returns the publisher result plus HTTP status.
func (c *Client) Trigger(ctx context.Context, req TriggerRequest) (Result, int, error) {
	var zero Result
	if c == nil || strings.TrimSpace(c.BaseURL) == "" {
		return zero, 0, fmt.Errorf("publisher URL is not configured (set %s)", EnvPublisherURL)
	}
	base, err := url.Parse(c.BaseURL)
	if err != nil {
		return zero, 0, fmt.Errorf("invalid %s: %w", EnvPublisherURL, err)
	}
	endpoint := base.JoinPath("v1", "publish").String()

	body, err := json.Marshal(req)
	if err != nil {
		return zero, 0, err
	}
	httpReq, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return zero, 0, err
	}
	httpReq.Header.Set("Content-Type", "application/json")

	resp, err := c.httpClient().Do(httpReq)
	if err != nil {
		return zero, 0, fmt.Errorf("publisher request failed: %w", err)
	}
	defer resp.Body.Close()

	raw, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return zero, resp.StatusCode, fmt.Errorf("read publisher response: %w", err)
	}

	var result Result
	if len(bytes.TrimSpace(raw)) > 0 {
		if uerr := json.Unmarshal(raw, &result); uerr != nil {
			result = Result{
				Status: "failed",
				Error:  strings.TrimSpace(string(raw)),
			}
		}
	}
	if result.Status == "" {
		if resp.StatusCode >= 200 && resp.StatusCode < 300 {
			result.Status = "published"
		} else {
			result.Status = "failed"
			if result.Error == "" {
				result.Error = fmt.Sprintf("publisher returned HTTP %d", resp.StatusCode)
			}
		}
	}
	return result, resp.StatusCode, nil
}
