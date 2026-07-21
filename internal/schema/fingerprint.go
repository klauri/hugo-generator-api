package schema

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
)

// fieldShape is used only for stable JSON hashing (version bumps).
type fieldShape struct {
	Name        string `json:"name"`
	Type        string `json:"type"`
	Required    bool   `json:"required"`
	RefPageType string `json:"ref_page_type,omitempty"`
	RefMany     bool   `json:"ref_many,omitempty"`
}

// FieldStructureFingerprint hashes field names, types, and required flags (order-independent).
func FieldStructureFingerprint(fields []FieldDef) string {
	shapes := make([]fieldShape, 0, len(fields))
	for _, f := range fields {
		shapes = append(shapes, fieldShape{
			Name:        f.Name,
			Type:        f.Type,
			Required:    f.Required,
			RefPageType: f.RefPageType,
			RefMany:     f.RefMany,
		})
	}
	sort.Slice(shapes, func(i, j int) bool {
		if shapes[i].Name != shapes[j].Name {
			return shapes[i].Name < shapes[j].Name
		}
		if shapes[i].Type != shapes[j].Type {
			return shapes[i].Type < shapes[j].Type
		}
		if shapes[i].RefPageType != shapes[j].RefPageType {
			return shapes[i].RefPageType < shapes[j].RefPageType
		}
		if shapes[i].RefMany != shapes[j].RefMany {
			return !shapes[i].RefMany && shapes[j].RefMany
		}
		return !shapes[i].Required && shapes[j].Required
	})
	b, _ := json.Marshal(shapes)
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
