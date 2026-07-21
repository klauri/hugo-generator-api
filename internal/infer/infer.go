// Package infer provides shared front-matter field and page_type helpers used by
// content ingest and Theme schema suggestion so both pipelines stay aligned.
package infer

import (
	"regexp"
	"sort"
	"strings"

	"github.com/static-site-builder/hugo-generator-api/internal/schema"
)

var datePat = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// ValueType guesses a schema field type from a front-matter value.
func ValueType(v any) string {
	switch t := v.(type) {
	case bool:
		return "bool"
	case int, int64:
		return "int"
	case float64:
		if t == float64(int64(t)) {
			return "int"
		}
		return "string"
	case string:
		s := strings.TrimSpace(t)
		if strings.Contains(s, "{{") {
			low := strings.ToLower(s)
			if strings.Contains(low, "date") {
				return "date"
			}
			if strings.Contains(low, "draft") || strings.Contains(low, "true") || strings.Contains(low, "false") {
				return "bool"
			}
			return "string"
		}
		if datePat.MatchString(s) {
			return "date"
		}
		if strings.EqualFold(s, "true") || strings.EqualFold(s, "false") {
			return "bool"
		}
		return "string"
	default:
		return "string"
	}
}

// FieldsFromMaps merges front-matter maps into FieldDefs (required = present in every map).
func FieldsFromMaps(maps []map[string]any) []schema.FieldDef {
	total := len(maps)
	if total == 0 {
		return nil
	}
	type stats struct {
		count    int
		typeSeen map[string]int
	}
	byName := map[string]*stats{}
	for _, m := range maps {
		if m == nil {
			continue
		}
		for k, v := range m {
			st, ok := byName[k]
			if !ok {
				st = &stats{typeSeen: map[string]int{}}
				byName[k] = st
			}
			st.count++
			st.typeSeen[ValueType(v)]++
		}
	}
	names := make([]string, 0, len(byName))
	for k := range byName {
		names = append(names, k)
	}
	sort.Strings(names)
	var out []schema.FieldDef
	for _, name := range names {
		st := byName[name]
		out = append(out, schema.FieldDef{
			Name:     name,
			Type:     pickBestType(st.typeSeen),
			Required: st.count == total,
		})
	}
	return out
}

func pickBestType(seen map[string]int) string {
	if len(seen) == 1 {
		for t := range seen {
			return t
		}
	}
	if _, ok := seen["string"]; ok {
		return "string"
	}
	priority := []string{"date", "bool", "int", "string"}
	for _, p := range priority {
		if seen[p] > 0 {
			return p
		}
	}
	best, bestN := "string", 0
	for t, n := range seen {
		if n > bestN {
			best, bestN = t, n
		}
	}
	return best
}

// PageType returns the canonical page_type for a content section (aligned with Theme suggestions).
func PageType(section string, index bool) string {
	section = strings.TrimSpace(strings.ToLower(section))
	if section == "" || section == "." {
		return "home-index"
	}
	if index {
		return "section-index-" + section
	}
	switch section {
	case "blog", "news":
		return section + "-post"
	case "posts":
		return "blog-post"
	case "staff":
		return "staff-member"
	default:
		if strings.HasSuffix(section, "s") && len(section) > 1 {
			return strings.TrimSuffix(section, "s") + "-page"
		}
		return section + "-page"
	}
}
