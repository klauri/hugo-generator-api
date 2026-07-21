package theme

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/static-site-builder/hugo-generator-api/internal/infer"
	"github.com/static-site-builder/hugo-generator-api/internal/ingest"
)

var (
	siteParamsPat = regexp.MustCompile(`site\.Params\.[A-Za-z_][A-Za-z0-9_]*`)
	paramsPat     = regexp.MustCompile(`\.Params\.([A-Za-z_][A-Za-z0-9_]*)`)
	titlePat      = regexp.MustCompile(`\.Title\b`)
	contentPat    = regexp.MustCompile(`\.Content\b`)
	datePatTmpl   = regexp.MustCompile(`\.Date\b`)
	draftPat      = regexp.MustCompile(`\.Draft\b`)
)

// SchemaSignals is the raw scan output used to suggest Schemas (T3.2+).
type SchemaSignals struct {
	ThemePath       string                  `json:"theme_path"`
	Archetypes      []ArchetypeSignal       `json:"archetypes"`
	ExampleContent  []ExampleContentSignal  `json:"example_content"`
	Layouts         []LayoutSignal          `json:"layouts"`
	Notes           []string                `json:"notes,omitempty"`
}

// ArchetypeSignal is front matter discovered in archetypes/*.md.
type ArchetypeSignal struct {
	File   string         `json:"file"`
	Name   string         `json:"name"`
	Fields []FieldSignal  `json:"fields"`
}

// ExampleContentSignal summarizes front matter in theme example content (if present).
type ExampleContentSignal struct {
	DirName   string        `json:"dir_name"`
	HasIndex  bool          `json:"has_index"`
	FileCount int           `json:"file_count"`
	Fields    []FieldSignal `json:"fields"`
}

// LayoutSignal is params/title usage extracted from a layout template.
type LayoutSignal struct {
	Path       string   `json:"path"`
	Section    string   `json:"section,omitempty"` // e.g. staff, departments; empty for _default/index
	Kind       string   `json:"kind"`              // single, list, index, section, partial, other
	PageParams []string `json:"page_params"`       // .Params.* keys (page front matter)
	UsesTitle  bool     `json:"uses_title"`
	UsesContent bool    `json:"uses_content"`
	UsesDate   bool     `json:"uses_date"`
	UsesDraft  bool     `json:"uses_draft"`
}

// FieldSignal is a candidate front-matter field with provenance.
type FieldSignal struct {
	Name       string   `json:"name"`
	LikelyType string   `json:"likely_type,omitempty"` // string, bool, date, int
	Sources    []string `json:"sources"`
}

// ScanSchemaSignals inspects a Hugo theme directory for archetype front matter,
// example content sections, and .Params / .Title usage in layouts.
func ScanSchemaSignals(themeDir string) (*SchemaSignals, error) {
	themeDir, err := filepath.Abs(themeDir)
	if err != nil {
		return nil, err
	}
	info, err := os.Stat(themeDir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("theme path is not a directory")
	}

	out := &SchemaSignals{ThemePath: themeDir}

	arch, notes, err := scanArchetypes(themeDir)
	if err != nil {
		return nil, err
	}
	out.Archetypes = arch
	out.Notes = append(out.Notes, notes...)

	ex, notes, err := scanExampleContent(themeDir)
	if err != nil {
		return nil, err
	}
	out.ExampleContent = ex
	out.Notes = append(out.Notes, notes...)

	layouts, err := scanLayouts(themeDir)
	if err != nil {
		return nil, err
	}
	out.Layouts = layouts

	if len(out.Archetypes) == 0 && len(out.ExampleContent) == 0 && len(out.Layouts) == 0 {
		out.Notes = append(out.Notes, "no schema signals found (no archetypes, example content, or layout params)")
	}
	return out, nil
}

// ScanSchemaSignalsForID scans {library}/{themeID}/.
func (l *Library) ScanSchemaSignalsForID(themeID string) (*SchemaSignals, error) {
	dir, err := l.Dir(themeID)
	if err != nil {
		return nil, err
	}
	exists, err := l.Exists(themeID)
	if err != nil {
		return nil, err
	}
	if !exists {
		return nil, fmt.Errorf("theme %q not found in library", themeID)
	}
	return ScanSchemaSignals(dir)
}

func scanArchetypes(themeDir string) ([]ArchetypeSignal, []string, error) {
	dir := filepath.Join(themeDir, "archetypes")
	entries, err := os.ReadDir(dir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, []string{"no archetypes/ directory"}, nil
		}
		return nil, nil, err
	}
	var out []ArchetypeSignal
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		name := e.Name()
		lower := strings.ToLower(name)
		if !strings.HasSuffix(lower, ".md") && !strings.HasSuffix(lower, ".html") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(dir, name))
		if err != nil {
			return nil, nil, err
		}
		fm, _ := splitFrontMatterAny(string(raw))
		fields := fieldsFromFrontMatterMap(fm, "archetype:"+name)
		base := strings.TrimSuffix(name, filepath.Ext(name))
		out = append(out, ArchetypeSignal{
			File:   filepath.ToSlash(filepath.Join("archetypes", name)),
			Name:   base,
			Fields: fields,
		})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out, nil, nil
}

func scanExampleContent(themeDir string) ([]ExampleContentSignal, []string, error) {
	candidates := []string{
		filepath.Join(themeDir, "exampleSite", "content"),
		filepath.Join(themeDir, "example-site", "content"),
		filepath.Join(themeDir, "content"),
	}
	var contentRoot string
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && info.IsDir() {
			contentRoot = c
			break
		}
	}
	if contentRoot == "" {
		return nil, []string{"no example content/ (checked exampleSite/content, content/)"}, nil
	}

	scan, err := ingest.ScanDirectory(contentRoot)
	if err != nil {
		return nil, nil, fmt.Errorf("example content: %w", err)
	}
	var out []ExampleContentSignal
	for _, sec := range scan.Sections {
		fields := make([]FieldSignal, 0, len(sec.Schema.Fields))
		for _, f := range sec.Schema.Fields {
			fields = append(fields, FieldSignal{
				Name:       f.Name,
				LikelyType: f.Type,
				Sources:    []string{"example-content:" + sec.DirName},
			})
		}
		fileCount := len(sec.Files)
		if sec.HasIndex {
			fileCount++
		}
		out = append(out, ExampleContentSignal{
			DirName:   sec.DirName,
			HasIndex:  sec.HasIndex,
			FileCount: fileCount,
			Fields:    fields,
		})
	}
	note := fmt.Sprintf("example content scanned from %s", relUnder(themeDir, contentRoot))
	return out, []string{note}, nil
}

func scanLayouts(themeDir string) ([]LayoutSignal, error) {
	layoutsDir := filepath.Join(themeDir, "layouts")
	var out []LayoutSignal
	err := filepath.Walk(layoutsDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			if os.IsNotExist(err) && path == layoutsDir {
				return nil
			}
			return err
		}
		if info.IsDir() {
			return nil
		}
		lower := strings.ToLower(info.Name())
		if !strings.HasSuffix(lower, ".html") && !strings.HasSuffix(lower, ".htm") {
			return nil
		}
		rel, err := filepath.Rel(layoutsDir, path)
		if err != nil {
			return err
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		// Ignore site.Params.* (site config) when collecting page front-matter signals.
		text := siteParamsPat.ReplaceAllString(string(raw), "")
		sig := LayoutSignal{
			Path:         filepath.ToSlash(filepath.Join("layouts", rel)),
			Section:      layoutSection(rel),
			Kind:         layoutKind(rel),
			PageParams:   uniqueSorted(paramsPat.FindAllStringSubmatch(text, -1)),
			UsesTitle:    titlePat.MatchString(text),
			UsesContent:  contentPat.MatchString(text),
			UsesDate:     datePatTmpl.MatchString(text),
			UsesDraft:    draftPat.MatchString(text),
		}
		// Skip empty partials that only use site.Params (no page signals).
		if sig.Kind == "partial" && len(sig.PageParams) == 0 && !sig.UsesTitle && !sig.UsesContent && !sig.UsesDate {
			return nil
		}
		out = append(out, sig)
		return nil
	})
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Path < out[j].Path })
	return out, nil
}

func layoutSection(rel string) string {
	parts := strings.Split(filepath.ToSlash(rel), "/")
	if len(parts) < 2 {
		return ""
	}
	top := parts[0]
	switch top {
	case "_default", "partials", "shortcodes":
		return ""
	case "section":
		// layouts/section/staff.html → staff
		base := strings.TrimSuffix(parts[len(parts)-1], filepath.Ext(parts[len(parts)-1]))
		return base
	default:
		return top
	}
}

func layoutKind(rel string) string {
	slash := filepath.ToSlash(rel)
	parts := strings.Split(slash, "/")
	base := strings.TrimSuffix(parts[len(parts)-1], filepath.Ext(parts[len(parts)-1]))
	if parts[0] == "partials" {
		return "partial"
	}
	if parts[0] == "shortcodes" {
		return "shortcode"
	}
	if len(parts) == 1 && base == "index" {
		return "index"
	}
	if parts[0] == "section" {
		return "section"
	}
	switch base {
	case "single", "list", "baseof", "terms", "taxonomy":
		return base
	default:
		return "other"
	}
}

func uniqueSorted(matches [][]string) []string {
	seen := map[string]struct{}{}
	for _, m := range matches {
		if len(m) < 2 {
			continue
		}
		seen[m[1]] = struct{}{}
	}
	out := make([]string, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func fieldsFromFrontMatterMap(fm map[string]any, source string) []FieldSignal {
	if len(fm) == 0 {
		return nil
	}
	names := make([]string, 0, len(fm))
	for k := range fm {
		names = append(names, k)
	}
	sort.Strings(names)
	var out []FieldSignal
	for _, name := range names {
		out = append(out, FieldSignal{
			Name:       name,
			LikelyType: inferTypeFromValue(fm[name]),
			Sources:    []string{source},
		})
	}
	return out
}

func inferTypeFromValue(v any) string {
	return infer.ValueType(v)
}

// splitFrontMatterAny supports YAML (---) and TOML (+++) Hugo front matter.
func splitFrontMatterAny(content string) (map[string]any, string) {
	content = strings.TrimSpace(content)
	var delim string
	switch {
	case strings.HasPrefix(content, "---"):
		delim = "---"
	case strings.HasPrefix(content, "+++"):
		delim = "+++"
	default:
		return map[string]any{}, content
	}
	rest := content[len(delim):]
	idx := strings.Index(rest, delim)
	if idx < 0 {
		return map[string]any{}, content
	}
	fmRaw := strings.TrimSpace(rest[:idx])
	body := rest[idx+len(delim):]
	parsed := map[string]any{}
	if delim == "---" {
		_ = yaml.Unmarshal([]byte(fmRaw), &parsed)
	} else {
		parsed = parseSimpleTOMLMap(fmRaw)
	}
	if parsed == nil {
		parsed = map[string]any{}
	}
	return parsed, body
}

// parseSimpleTOMLMap handles flat archetype key = value lines (enough for signals).
func parseSimpleTOMLMap(raw string) map[string]any {
	out := map[string]any{}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, val, ok := strings.Cut(line, "=")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if key == "" {
			continue
		}
		out[key] = unquoteTOML(val)
	}
	return out
}

func unquoteTOML(v string) any {
	if strings.EqualFold(v, "true") {
		return true
	}
	if strings.EqualFold(v, "false") {
		return false
	}
	if len(v) >= 2 {
		if (v[0] == '"' && v[len(v)-1] == '"') || (v[0] == '\'' && v[len(v)-1] == '\'') {
			return v[1 : len(v)-1]
		}
	}
	return v
}

func relUnder(root, path string) string {
	rel, err := filepath.Rel(root, path)
	if err != nil {
		return path
	}
	return filepath.ToSlash(rel)
}
