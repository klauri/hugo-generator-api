// Package publish defines the contract for syncing Hugo build output to Cloudflare R2 (G4).
// See docs/PUBLISH.md for the full specification.
package publish

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Sync modes.
const (
	// SyncModeReplace uploads/overwrites keys present in the source; does not delete remote-only keys.
	SyncModeReplace = "replace"
	// SyncModeMirror is replace plus deleting remote keys under the prefix that are absent from the source.
	SyncModeMirror = "mirror"
)

// Source kinds.
const (
	SourceKindLocal = "local"
	SourceKindS3    = "s3"
)

// DefaultPublicDir is Hugo’s usual build output directory name under the site root.
const DefaultPublicDir = "public"

// Env names for the publisher container (T4.2+).
const (
	EnvR2AccountID       = "R2_ACCOUNT_ID"
	EnvR2AccessKeyID     = "R2_ACCESS_KEY_ID"
	EnvR2SecretAccessKey = "R2_SECRET_ACCESS_KEY"
	EnvR2Bucket          = "R2_BUCKET"
	EnvR2Prefix          = "R2_PREFIX"
	EnvR2Endpoint        = "R2_ENDPOINT"
	EnvR2Region          = "R2_REGION"
	EnvSourcePath        = "PUBLISH_SOURCE_PATH"
	EnvSyncMode          = "PUBLISH_SYNC_MODE"
	EnvDryRun            = "PUBLISH_DRY_RUN"
	EnvMode              = "PUBLISH_MODE"
	EnvListen            = "PUBLISH_LISTEN"
	EnvTimeout           = "PUBLISH_TIMEOUT"
)

// Destination is a Cloudflare R2 (S3-compatible) target.
type Destination struct {
	Bucket   string `json:"bucket"`
	Prefix   string `json:"prefix,omitempty"`
	Endpoint string `json:"endpoint,omitempty"`
	Region   string `json:"region,omitempty"`
}

// Contract is a publish request: build output → R2.
type Contract struct {
	SourceKind string      `json:"source_kind"`
	SourcePath string      `json:"source_path,omitempty"`
	SourceURI  string      `json:"source_uri,omitempty"`
	Destination Destination `json:"destination"`
	SyncMode   string      `json:"sync_mode"`
}

// DefaultContract returns a contract for local `{siteRoot}/public` with replace mode.
// Bucket/endpoint should be filled from env or the caller.
func DefaultContract(siteRoot string) Contract {
	siteRoot = filepath.Clean(strings.TrimSpace(siteRoot))
	src := ""
	if siteRoot != "" && siteRoot != "." {
		src = filepath.Join(siteRoot, DefaultPublicDir)
	}
	return Contract{
		SourceKind: SourceKindLocal,
		SourcePath: src,
		Destination: Destination{
			Region: "auto",
		},
		SyncMode: SyncModeReplace,
	}
}

// NormalizePrefix trims and normalizes an R2 key prefix.
func NormalizePrefix(prefix string) string {
	prefix = strings.TrimSpace(prefix)
	prefix = strings.TrimPrefix(prefix, "/")
	if prefix == "" {
		return ""
	}
	if !strings.HasSuffix(prefix, "/") {
		prefix += "/"
	}
	return prefix
}

// ObjectKey maps a path relative to the source root onto an R2 object key (with prefix).
func ObjectKey(prefix, relPath string) string {
	rel := filepath.ToSlash(filepath.Clean(relPath))
	rel = strings.TrimPrefix(rel, "./")
	if rel == "." {
		rel = ""
	}
	p := NormalizePrefix(prefix)
	if rel == "" {
		return strings.TrimSuffix(p, "/")
	}
	return p + rel
}

// Validate checks the contract fields (does not contact the network).
func (c *Contract) Validate() error {
	if c == nil {
		return fmt.Errorf("publish contract is nil")
	}
	kind := strings.ToLower(strings.TrimSpace(c.SourceKind))
	if kind == "" {
		kind = SourceKindLocal
		c.SourceKind = SourceKindLocal
	}
	switch kind {
	case SourceKindLocal:
		c.SourceKind = SourceKindLocal
		if strings.TrimSpace(c.SourcePath) == "" {
			return fmt.Errorf("source_path is required for local publish")
		}
	case SourceKindS3:
		c.SourceKind = SourceKindS3
		if strings.TrimSpace(c.SourceURI) == "" {
			return fmt.Errorf("source_uri is required for s3 publish")
		}
	default:
		return fmt.Errorf("source_kind must be %q or %q", SourceKindLocal, SourceKindS3)
	}

	mode := strings.ToLower(strings.TrimSpace(c.SyncMode))
	if mode == "" {
		mode = SyncModeReplace
		c.SyncMode = SyncModeReplace
	}
	switch mode {
	case SyncModeReplace, SyncModeMirror:
		c.SyncMode = mode
	default:
		return fmt.Errorf("sync_mode must be %q or %q", SyncModeReplace, SyncModeMirror)
	}

	if strings.TrimSpace(c.Destination.Bucket) == "" {
		return fmt.Errorf("destination.bucket is required")
	}
	c.Destination.Prefix = NormalizePrefix(c.Destination.Prefix)
	if c.Destination.Region == "" {
		c.Destination.Region = "auto"
	}
	return nil
}

// ValidateLocalSource ensures the local source path exists and is a non-empty directory.
func ValidateLocalSource(sourcePath string) error {
	sourcePath = filepath.Clean(strings.TrimSpace(sourcePath))
	if sourcePath == "" {
		return fmt.Errorf("source_path is empty")
	}
	info, err := os.Stat(sourcePath)
	if err != nil {
		return fmt.Errorf("source_path: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("source_path is not a directory")
	}
	entries, err := os.ReadDir(sourcePath)
	if err != nil {
		return err
	}
	if len(entries) == 0 {
		return fmt.Errorf("source_path is empty (refusing to publish)")
	}
	return nil
}

// Result is a successful (or partial) publish outcome summary.
type Result struct {
	Status     string `json:"status"` // published | failed
	SyncMode   string `json:"sync_mode,omitempty"`
	SourcePath string `json:"source_path,omitempty"`
	Bucket     string `json:"bucket,omitempty"`
	Prefix     string `json:"prefix,omitempty"`
	Uploaded   int    `json:"uploaded,omitempty"`
	Deleted    int    `json:"deleted,omitempty"`
	Duration   string `json:"duration,omitempty"`
	Error      string `json:"error,omitempty"`
}
