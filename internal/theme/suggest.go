package theme

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/static-site-builder/hugo-generator-api/internal/infer"
	"github.com/static-site-builder/hugo-generator-api/internal/schema"
)

type fieldAcc struct {
	types   map[string]int
	sources map[string]struct{}
}

// SuggestSchemas turns SchemaSignals into proposed PageSchema definitions.
// Suggestions are not persisted; callers validate and upsert as needed (T3.3/T3.4).
func SuggestSchemas(sig *SchemaSignals) []schema.PageSchema {
	if sig == nil {
		return nil
	}

	type bucket struct {
		section string
		single  bool
		index   bool
		fields  map[string]*fieldAcc
	}

	buckets := map[string]*bucket{}
	ensure := func(section string) *bucket {
		b, ok := buckets[section]
		if !ok {
			b = &bucket{section: section, fields: map[string]*fieldAcc{}}
			buckets[section] = b
		}
		return b
	}
	addField := func(b *bucket, name, typ, source string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		fa, ok := b.fields[name]
		if !ok {
			fa = &fieldAcc{types: map[string]int{}, sources: map[string]struct{}{}}
			b.fields[name] = fa
		}
		typ = normalizeType(typ)
		if typ != "" {
			fa.types[typ]++
		}
		if source != "" {
			fa.sources[source] = struct{}{}
		}
	}
	addLayoutFields := func(b *bucket, lay LayoutSignal) {
		src := "layout:" + lay.Path
		if lay.UsesTitle {
			addField(b, "title", "string", src)
		}
		if lay.UsesDate {
			addField(b, "date", "date", src)
		}
		if lay.UsesDraft {
			addField(b, "draft", "bool", src)
		}
		for _, p := range lay.PageParams {
			addField(b, p, "string", src)
		}
	}

	for _, lay := range sig.Layouts {
		switch lay.Kind {
		case "partial", "shortcode", "baseof":
			continue
		case "index":
			b := ensure("")
			b.index = true
			addLayoutFields(b, lay)
		default:
			if lay.Section == "" {
				continue
			}
			b := ensure(lay.Section)
			switch lay.Kind {
			case "single":
				b.single = true
			case "list", "section":
				b.index = true
			default:
				if len(lay.PageParams) > 0 || lay.UsesTitle {
					b.single = true
				}
			}
			addLayoutFields(b, lay)
		}
	}

	var defaultSingle *LayoutSignal
	for i := range sig.Layouts {
		lay := &sig.Layouts[i]
		if lay.Kind == "single" && lay.Section == "" && strings.Contains(lay.Path, "_default") {
			defaultSingle = lay
			break
		}
	}

	for _, ex := range sig.ExampleContent {
		b := ensure(ex.DirName)
		if ex.HasIndex {
			b.index = true
		}
		if ex.FileCount > 0 {
			if !(ex.HasIndex && ex.FileCount == 1) {
				b.single = true
			}
		}
		for _, f := range ex.Fields {
			addField(b, f.Name, f.LikelyType, "example-content:"+ex.DirName)
		}
	}

	var archFields []FieldSignal
	for _, a := range sig.Archetypes {
		if a.Name == "default" || len(sig.Archetypes) == 1 {
			archFields = append(archFields, a.Fields...)
		}
	}

	if defaultSingle != nil {
		for _, b := range buckets {
			if b.single || b.section == "" {
				addLayoutFields(b, *defaultSingle)
			}
		}
	}
	for _, b := range buckets {
		if !b.single && b.section != "" {
			continue
		}
		for _, f := range archFields {
			if b.single || b.section == "" {
				addField(b, f.Name, f.LikelyType, "archetype")
			}
		}
	}

	for _, b := range buckets {
		if !b.single && !b.index {
			b.single = true
		}
	}

	sections := map[string]struct{}{}
	for sec := range buckets {
		if sec != "" {
			sections[sec] = struct{}{}
		}
	}

	var out []schema.PageSchema
	keys := make([]string, 0, len(buckets))
	for k := range buckets {
		keys = append(keys, k)
	}
	sort.Strings(keys)

	for _, key := range keys {
		b := buckets[key]
		if b.section == "" {
			if b.index || len(b.fields) > 0 {
				out = append(out, buildSchema(
					"home-index",
					"Suggested home page (_index.md at content root)",
					".",
					true,
					b.fields,
					sections,
				))
			}
			continue
		}
		if b.single {
			out = append(out, buildSchema(
				infer.PageType(b.section, false),
				fmt.Sprintf("Suggested single pages under content/%s/", b.section),
				b.section,
				false,
				b.fields,
				sections,
			))
		}
		if b.index {
			out = append(out, buildSchema(
				infer.PageType(b.section, true),
				fmt.Sprintf("Suggested section index (_index.md under content/%s/)", b.section),
				b.section,
				true,
				filterIndexFields(b.fields),
				sections,
			))
		}
	}

	sort.Slice(out, func(i, j int) bool { return out[i].PageType < out[j].PageType })
	return out
}

// SuggestSchemasForID scans a library theme and returns suggested schemas.
func (l *Library) SuggestSchemasForID(themeID string) (*SchemaSignals, []schema.PageSchema, error) {
	sig, err := l.ScanSchemaSignalsForID(themeID)
	if err != nil {
		return nil, nil, err
	}
	return sig, SuggestSchemas(sig), nil
}

func filterIndexFields(fields map[string]*fieldAcc) map[string]*fieldAcc {
	out := map[string]*fieldAcc{}
	for name, fa := range fields {
		switch strings.ToLower(name) {
		case "title", "draft", "description", "weight":
			out[name] = fa
		}
	}
	if len(out) == 0 {
		if fa, ok := fields["title"]; ok {
			out["title"] = fa
		} else {
			out["title"] = &fieldAcc{types: map[string]int{"string": 1}, sources: map[string]struct{}{"inferred": {}}}
		}
	}
	return out
}

func buildSchema(
	pageType, desc, subdir string,
	index bool,
	fields map[string]*fieldAcc,
	sections map[string]struct{},
) schema.PageSchema {
	names := make([]string, 0, len(fields))
	for n := range fields {
		names = append(names, n)
	}
	sort.Strings(names)

	var defs []schema.FieldDef
	for _, name := range names {
		fa := fields[name]
		typ := pickType(fa.types)
		fd := schema.FieldDef{
			Name:     name,
			Type:     typ,
			Required: isRequiredField(name, typ),
		}
		if strings.EqualFold(name, "draft") {
			fd.Required = false
			fd.Default = json.RawMessage(`false`)
		}
		if refSection := matchRefSection(name, sections); refSection != "" && !index {
			fd.Type = "ref"
			fd.RefPageType = infer.PageType(refSection, false)
			fd.RefMany = true
			fd.Required = false
		}
		defs = append(defs, fd)
	}

	hasTitle := false
	for _, d := range defs {
		if d.Name == "title" {
			hasTitle = true
			break
		}
	}
	if !hasTitle {
		defs = append([]schema.FieldDef{{Name: "title", Type: "string", Required: true}}, defs...)
	}

	return schema.PageSchema{
		PageType:      pageType,
		Description:   desc,
		ContentSubdir: subdir,
		IndexFile:     index,
		Fields:        defs,
	}
}

func matchRefSection(fieldName string, sections map[string]struct{}) string {
	n := strings.ToLower(strings.TrimSpace(fieldName))
	if _, ok := sections[n]; ok {
		return n
	}
	return ""
}

func normalizeType(t string) string {
	switch strings.ToLower(strings.TrimSpace(t)) {
	case "string", "date", "bool", "int", "ref":
		return strings.ToLower(strings.TrimSpace(t))
	default:
		return "string"
	}
}

func pickType(counts map[string]int) string {
	if len(counts) == 0 {
		return "string"
	}
	priority := []string{"date", "bool", "int", "string"}
	for _, p := range priority {
		if counts[p] > 0 {
			return p
		}
	}
	return "string"
}

func isRequiredField(name, typ string) bool {
	switch strings.ToLower(name) {
	case "title":
		return true
	case "date":
		return typ == "date"
	default:
		return false
	}
}
