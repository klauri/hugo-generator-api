package ingest

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/static-site-builder/hugo-generator-api/internal/infer"
	"github.com/static-site-builder/hugo-generator-api/internal/schema"
)

type ScanResult struct {
	Sections []SectionResult `json:"sections"`
}

type SectionResult struct {
	DirName  string            `json:"dir_name"`
	Schema   schema.PageSchema `json:"inferred_schema"` // single-page schema for the section
	Files    []ParsedFile      `json:"files"`
	HasIndex bool              `json:"has_index"`
	Index    *ParsedFile       `json:"index,omitempty"`
}

type ParsedFile struct {
	Filename    string         `json:"filename"`
	Slug        string         `json:"slug"`
	IsIndex     bool           `json:"is_index"`
	FrontMatter map[string]any `json:"front_matter"`
	Body        string         `json:"body"`
}

// ScanDirectory reads a Hugo-style content directory. Each top-level subdirectory
// becomes a section whose front-matter fields are merged to infer a schema.
func ScanDirectory(root string) (*ScanResult, error) {
	root, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(root)
	if err != nil {
		return nil, fmt.Errorf("read dir: %w", err)
	}
	var sections []SectionResult
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		sec, err := scanSection(root, e.Name())
		if err != nil {
			return nil, fmt.Errorf("section %s: %w", e.Name(), err)
		}
		if sec != nil {
			sections = append(sections, *sec)
		}
	}
	sort.Slice(sections, func(i, j int) bool {
		return sections[i].DirName < sections[j].DirName
	})
	return &ScanResult{Sections: sections}, nil
}

func scanSection(root, dirName string) (*SectionResult, error) {
	dir := filepath.Join(root, dirName)
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	var files []ParsedFile
	var indexFile *ParsedFile
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
			continue
		}
		pf, err := parseMarkdown(filepath.Join(dir, e.Name()))
		if err != nil {
			return nil, fmt.Errorf("parse %s: %w", e.Name(), err)
		}
		pf.Filename = e.Name()
		if e.Name() == "_index.md" {
			pf.IsIndex = true
			pf.Slug = ""
			indexFile = pf
		} else {
			pf.Slug = strings.TrimSuffix(e.Name(), ".md")
			files = append(files, *pf)
		}
	}

	if len(files) == 0 && indexFile == nil {
		return nil, nil
	}

	var maps []map[string]any
	for _, f := range files {
		maps = append(maps, f.FrontMatter)
	}
	inferred := schema.PageSchema{
		PageType:      infer.PageType(dirName, false),
		ContentSubdir: dirName,
		IndexFile:     false,
		Fields:        infer.FieldsFromMaps(maps),
		Description:   fmt.Sprintf("Inferred from content/%s/", dirName),
	}

	return &SectionResult{
		DirName:  dirName,
		Schema:   inferred,
		Files:    files,
		HasIndex: indexFile != nil,
		Index:    indexFile,
	}, nil
}

// SuggestSchemas builds PageSchema definitions from a content tree using the same
// page_type naming as Theme suggestions (single + optional section-index).
func SuggestSchemas(contentRoot string) ([]schema.PageSchema, error) {
	scan, err := ScanDirectory(contentRoot)
	if err != nil {
		return nil, err
	}
	var out []schema.PageSchema
	for _, sec := range scan.Sections {
		if len(sec.Files) > 0 {
			out = append(out, sec.Schema)
		}
		if sec.HasIndex && sec.Index != nil {
			maps := []map[string]any{sec.Index.FrontMatter}
			out = append(out, schema.PageSchema{
				PageType:      infer.PageType(sec.DirName, true),
				ContentSubdir: sec.DirName,
				IndexFile:     true,
				Fields:        infer.FieldsFromMaps(maps),
				Description:   fmt.Sprintf("Inferred section index from content/%s/_index.md", sec.DirName),
			})
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].PageType < out[j].PageType })
	return out, nil
}

func parseMarkdown(path string) (*ParsedFile, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	content := string(raw)
	fm, body := splitFrontMatter(content)
	var parsed map[string]any
	if fm != "" {
		if err := yaml.Unmarshal([]byte(fm), &parsed); err != nil {
			return nil, fmt.Errorf("yaml: %w", err)
		}
	}
	if parsed == nil {
		parsed = map[string]any{}
	}
	return &ParsedFile{
		FrontMatter: parsed,
		Body:        strings.TrimSpace(body),
	}, nil
}

func splitFrontMatter(content string) (string, string) {
	content = strings.TrimSpace(content)
	if !strings.HasPrefix(content, "---") {
		return "", content
	}
	rest := content[3:]
	idx := strings.Index(rest, "---")
	if idx < 0 {
		return "", content
	}
	fm := strings.TrimSpace(rest[:idx])
	body := rest[idx+3:]
	return fm, body
}
