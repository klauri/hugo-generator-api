package theme

import (
	"fmt"
	"strings"
	"time"
)

// Storage backends for Theme packages.
const (
	BackendLocal = "local"
	BackendS3    = "s3"
)

// Meta is persisted Theme metadata (SQLite). Files live under Library for local backend.
type Meta struct {
	ID             string `json:"id"`
	Name           string `json:"name"`
	Version        string `json:"version,omitempty"`
	Source         string `json:"source,omitempty"` // import origin (URL, archive path, etc.)
	StorageBackend string `json:"storage_backend"`  // local | s3
	StorageURI     string `json:"storage_uri"`      // absolute path or s3://…
	ImportedAt     string `json:"imported_at"`
	UpdatedAt      string `json:"updated_at,omitempty"`
}

// Validate checks Meta fields before persistence.
func (m *Meta) Validate() error {
	if m == nil {
		return fmt.Errorf("theme meta is nil")
	}
	if err := ValidateID(m.ID); err != nil {
		return err
	}
	if strings.TrimSpace(m.Name) == "" {
		return fmt.Errorf("theme name is required")
	}
	switch strings.ToLower(strings.TrimSpace(m.StorageBackend)) {
	case BackendLocal, BackendS3:
		m.StorageBackend = strings.ToLower(strings.TrimSpace(m.StorageBackend))
	case "":
		m.StorageBackend = BackendLocal
	default:
		return fmt.Errorf("storage_backend must be %q or %q", BackendLocal, BackendS3)
	}
	if strings.TrimSpace(m.StorageURI) == "" {
		return fmt.Errorf("storage_uri is required")
	}
	return nil
}

// NowRFC3339 returns UTC time for imported_at / updated_at.
func NowRFC3339() string {
	return time.Now().UTC().Format(time.RFC3339)
}
