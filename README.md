# Hugo Generator API

API that stores typed page content in a database and generates the Hugo markdown (front matter + body) needed to build a static site.

## Definitions

| Term | Meaning |
|------|---------|
| **Schema** | The basic data type for a specific page type. It describes the fields expected in the YAML front matter at the top of a Hugo content file (`---` … `---`), plus where that file should be written under `content/` (for example `blog/`, `staff/`). |
| **Page** | A single record of a Schema. Each Page holds front-matter values and an optional markdown body, and is used to generate one content file in the resulting Hugo site (for example `content/blog/my-post.md` or a section `_index.md`). |
| **Theme** | The files that make up a Hugo theme. Themes are stored as files under a configured directory on disk, or optionally in an S3 bucket. A site selects which theme to use when generating or building. |

### Theme storage layout (local)

Imported Themes live in a **library** separate from any one Hugo site’s `themes/` folder:

```text
{HUGO_GEN_THEMES_DIR}/          # default: ./theme-library
  {theme_id}/                   # lowercase id, e.g. site-theme
    theme.toml                  # optional Hugo metadata
    layouts/                    # typical Hugo theme package
    static/
    assets/
    archetypes/
    …
```

Each `{theme_id}/` directory is a standard Hugo theme package (same shape as under a site’s `themes/`). Selecting a Theme copies it into the active site’s `themes/` folder and updates Hugo config.

Related concepts used by the API today:

- **Front matter** — YAML metadata between `---` fences at the top of a Hugo markdown file; field shapes are defined by a Schema.
- **Versioned data table** — When a Schema’s field structure changes, the API creates a new SQLite table version (`d_{page_type}_v{n}`) and keeps prior tables.
- **Ref fields** — Schema fields of type `ref` that point at Page id(s) in another Schema’s current data table.
- **Theme metadata** — SQLite row describing an imported Theme (`id`, `name`, `version`, `source`, `storage_backend`, `storage_uri`, timestamps). File contents live under the Theme library path for `local` backend.

## Status

See [TASKS.md](./TASKS.md) for goals and remaining work.

## Quick start (Docker Compose — API + preview + publisher + MCP + agent)

```bash
cp .env.example .env          # set R2_* credentials
ollama pull qwen2.5           # host Ollama model used by the agent
docker compose up -d --build
```

| URL | Purpose |
|-----|---------|
| http://localhost:8080/health | API health |
| http://localhost:8080/swagger | Swagger UI |
| http://localhost:8081/ | Built site preview (nginx) |
| http://localhost:8090/healthz | Publisher health |
| http://localhost:3100/mcp | MCP remote server (Streamable HTTP) |
| http://localhost:3200/ | Ollama agent chat UI |
| http://localhost:3200/v1/chat | Agent chat API |

MCP source: [`mcp/`](./mcp/). Agent (Ollama ↔ MCP bridge): [`agent/`](./agent/).

Cursor can still use MCP directly at `http://localhost:3100/mcp`. The agent is for chatting with a local Ollama model that calls those same tools.

```bash
curl -s -X POST http://localhost:8080/api/v1/build
# open http://localhost:8081/
curl -s -X POST http://localhost:8080/api/v1/publish -d '{}'
```

Bind-mount your own Hugo site: `HUGO_SITE_ROOT=./path/to/site docker compose up -d --build`

## Quick start (local Go)

```bash
go run ./cmd/server
```

| Variable | Purpose | Default |
|----------|---------|---------|
| `HUGO_GEN_ADDR` | Listen address | `:8080` |
| `HUGO_SITE_ROOT` | Hugo site root (folder that contains `content/`) | `../sample-site` |
| `HUGO_GEN_SCHEMAS_DIR` | Directory of `*.json` schemas auto-loaded at startup | `./schemas` |
| `HUGO_GEN_DB` | SQLite database file path | `./hugo-schemas.db` |
| `HUGO_GEN_THEMES_DIR` | On-disk Theme library root | `./theme-library` |
| `HUGO_BINARY` | Hugo CLI path for `POST /api/v1/build` | `hugo` on `PATH` |
| `PUBLISH_URL` | Publisher base URL for `POST /api/v1/publish` | _(unset; Compose sets `http://publisher:8090`)_ |
| `PREVIEW_DIR` | Mirror of `public/` for preview nginx | _(unset; Compose sets `/data/preview`)_ |
| `PREVIEW_URL` | Browser URL returned for preview | _(optional; Compose sets `http://localhost:8081`)_ |

- Health: `GET /health`
- Swagger UI: `GET /swagger`
- OpenAPI: `GET /openapi.yaml`

## End-to-end test

Requires Hugo on `PATH` (or `HUGO_BINARY`):

```bash
go test ./internal/api/ -run TestE2E_SeedGenerateBuild -count=1
```

The test seeds Schemas and Pages through the HTTP API, bulk-generates markdown, calls `POST /api/v1/build`, and asserts HTML under `public/`.

## Theme → Schema suggestion

See [docs/THEME_SCHEMAS.md](./docs/THEME_SCHEMAS.md) for the shared ingest/Theme inference pipeline, limitations, and the `testdata/qa-theme` manual QA fixture.

## Publish (Cloudflare R2)

Full stack (API + publisher) via Compose — see Quick start above and [docs/PUBLISH.md](./docs/PUBLISH.md).

```bash
docker compose up -d --build
curl -s -X POST http://localhost:8080/api/v1/build
# Preview: http://localhost:8081/
curl -s -X POST http://localhost:8080/api/v1/publish -d '{}'
```

Swagger documents `POST /api/v1/publish` and preview endpoints at `/swagger`.

## Theme import

```bash
curl -X POST http://localhost:8080/api/v1/themes/import \
  -H 'Content-Type: application/json' \
  -d '{"id":"site-theme","source_path":"/path/to/theme-or.zip","replace":false}'
```

Accepts a directory, `.zip`, or `.tar.gz`. For git themes, clone first, then pass the theme folder as `source_path`.

| Method | Path | Purpose |
|--------|------|---------|
| `GET` | `/api/v1/themes` | List Themes |
| `GET` | `/api/v1/themes/{id}` | Get one Theme |
| `GET` | `/api/v1/themes/selected` | Currently selected Theme |
| `GET` | `/api/v1/themes/{id}/signals` | Scan Theme for Schema signals |
| `GET` | `/api/v1/themes/{id}/suggest-schemas` | Preview suggested Schemas (no write) |
| `POST` | `/api/v1/themes/{id}/apply-schemas` | Apply suggestions (`on_conflict`: skip \| overwrite \| fail) |
| `POST` | `/api/v1/themes/{id}/select` | Select Theme (copy into site `themes/` + update Hugo config) |
| `DELETE` | `/api/v1/themes/{id}?purge=true` | Delete metadata (and library files when `purge`) |
