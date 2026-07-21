package generator

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/static-site-builder/hugo-generator-api/internal/schema"
)

// WritePage builds YAML front matter + body and writes under content/{subdir}/.
func WritePage(siteRoot string, def *schema.PageSchema, slug string, frontMatter map[string]any, body string) (string, error) {
	if strings.Contains(siteRoot, "..") {
		return "", fmt.Errorf("invalid site root")
	}
	contentDir := filepath.Join(siteRoot, "content", filepath.FromSlash(def.ContentSubdir))
	if err := os.MkdirAll(contentDir, 0o755); err != nil {
		return "", err
	}
	var name string
	if def.IndexFile {
		name = "_index.md"
	} else {
		s := strings.TrimSpace(slug)
		if s == "" {
			return "", fmt.Errorf("slug is required for non-index pages")
		}
		if strings.Contains(s, "..") || strings.ContainsAny(s, `/\`) {
			return "", fmt.Errorf("invalid slug")
		}
		name = s + ".md"
	}
	path := filepath.Join(contentDir, name)
	fmYAML, err := frontMatterYAML(frontMatter)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString(fmYAML)
	b.WriteString("---\n")
	if strings.TrimSpace(body) != "" {
		b.WriteString("\n")
		b.WriteString(strings.TrimRight(body, "\n"))
		b.WriteString("\n")
	}
	if err := os.WriteFile(path, []byte(b.String()), 0o644); err != nil {
		return "", err
	}
	return path, nil
}

func frontMatterYAML(m map[string]any) (string, error) {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var root yaml.Node
	root.Kind = yaml.MappingNode
	root.Tag = "!!map"
	for _, k := range keys {
		var kn yaml.Node
		kn.Kind = yaml.ScalarNode
		kn.Tag = "!!str"
		kn.Value = k
		var vn yaml.Node
		if err := vn.Encode(m[k]); err != nil {
			return "", err
		}
		root.Content = append(root.Content, &kn, &vn)
	}
	out, err := yaml.Marshal(&root)
	return string(out), err
}
