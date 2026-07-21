# Theme → Schema inference

How the API proposes Schemas from a Hugo Theme (`GET /api/v1/themes/{id}/suggest-schemas`, `POST …/apply-schemas`), and how that relates to content ingest.

## Shared pipeline

Content ingest and Theme suggestion share **`internal/infer`**:

| Helper | Role |
|--------|------|
| `infer.ValueType` | Guess `string` / `date` / `bool` / `int` from a front-matter value |
| `infer.FieldsFromMaps` | Merge many front-matter maps into typed fields (`required` = present in every map) |
| `infer.PageType` | Canonical `page_type` names (`blog` → `blog-post`, `staff` → `staff-member`, indexes → `section-index-{section}`) |

Theme **example content** (`exampleSite/content` or `content/`) is scanned with `ingest.ScanDirectory`, then merged with layout/archetype signals. Live site content can use `ingest.SuggestSchemas(contentRoot)` for the same naming and field merge rules.

## What can be inferred

| Source | Signals |
|--------|---------|
| `archetypes/*.md` | Front-matter keys (YAML `---` or TOML `+++`) |
| `exampleSite/content/**` or `content/**` | Section folders + front-matter field types |
| `layouts/**/*.html` | `.Params.*`, `.Title`, `.Content`, `.Date`, `.Draft` (page-scoped; `site.Params` ignored) |
| Layout path | Section name (`layouts/staff/single.html` → `staff`) and kind (`single` / `list` / `index`) |

Heuristic: a param whose name matches another content section (e.g. `departments`) becomes `type: ref` / `ref_many` pointing at that section’s suggested `page_type`.

## Limitations (what cannot be reliably inferred)

- **Dynamic / nested params** — `index .Params "key"`, maps, or slices of objects are not modeled beyond a flat field name (usually `string`).
- **Conditional params** — a field only used inside `{{ if }}` still appears optional; requiredness from templates is not proven.
- **Partial-only usage** — params only referenced from `layouts/partials/` may be omitted when the partial has no other page signals.
- **Hugo built-ins vs front matter** — `.Title` / `.Date` / `.Draft` may come from filename or system fields; we still suggest front-matter keys for them.
- **Theme config** — `site.Params.*` and `hugo.toml` `[params]` are **not** turned into Page Schemas (site-level, not page-level).
- **Taxonomies / shortcodes / JS** — not scanned.
- **Naming guesses** — `departments` → `department-page` is conventional, not guaranteed to match an author’s existing registry.
- **No body schema** — markdown body is unstructured; only front matter is typed.

Treat suggestions as a **starting point**: preview with `suggest-schemas`, then apply with `on_conflict=skip|overwrite|fail`, and edit Schemas as needed.

## Manual QA sample Theme

Use the fixture under [`testdata/qa-theme/`](../testdata/qa-theme/):

```bash
# Import into the theme library (adjust path)
curl -X POST http://localhost:8080/api/v1/themes/import \
  -H 'Content-Type: application/json' \
  -d "{\"id\":\"qa-theme\",\"source_path\":\"$(pwd)/testdata/qa-theme\"}"

curl http://localhost:8080/api/v1/themes/qa-theme/signals
curl http://localhost:8080/api/v1/themes/qa-theme/suggest-schemas
```

Expected suggestions include roughly:

- `home-index` (from `layouts/index.html`)
- `staff-member` + fields like `role`, `email` (from `layouts/staff/single.html`)
- `department-page` / `section-index-departments` when those layouts exist
- `blog-post` from `exampleSite/content/blog/` when present

Automated coverage: `go test ./internal/theme/ ./internal/ingest/ ./internal/infer/`.
