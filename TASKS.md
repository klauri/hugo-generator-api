# Tasks

Work needed to reach the product goals below. Each task is tagged with the goal(s) it serves.

Definitions for **Schema**, **Page**, and **Theme** live in [README.md](./README.md).

---

## Goals

### G1 — Database-backed Hugo markdown generation

Store Schemas and Pages in a database; use them to generate the markdown files Hugo needs under a site’s `content/` tree so a static site can be built.

### G2 — Theme import and selection

Import Hugo Theme packages into a managed store (local directory and/or optional S3), and select which Theme a site uses.

### G3 — Theme-driven Schema suggestions

Inspect what a Theme expects in front matter (archetypes, example content, template params) and propose Schemas that match those expectations.

### G4 — Publish build output to Cloudflare R2

After Hugo builds the site (`public/` or an equivalent build output directory), **publish** by syncing that directory to a Cloudflare R2 bucket: copy all files from the build output into the bucket, replacing any objects that already exist (mirror/overwrite semantics).

This is intended to run in a **Docker Compose** stack. Prefer a dedicated **publisher container** that performs the sync **on request** (HTTP trigger or compose service call), rather than baking R2 credentials and sync logic into the main API process. The API (or an orchestrator) can request publish after a successful build; the publisher mounts or fetches the build directory (local volume and/or S3-compatible source) and syncs to R2.

---

## Current state (baseline)

Already in place for **G1** (partial):

- [x] Schema registry in SQLite (CRUD, JSON definitions, versioned `d_{page_type}_v{n}` tables)
- [x] Page records API (insert / list / get against current or historical version)
- [x] `POST /api/v1/generate` — validate front matter against a Schema and write one markdown file
- [x] Hand-authored sample Schemas under `schemas/`
- [x] Content-directory ingest that infers Schemas from existing `.md` files (`POST /api/v1/ingest`, `POST /api/v1/ingest/apply`) — useful for G1/G3, but **not** Theme-based
- [x] Bulk generate from stored Pages (`POST /api/v1/generate/from-records`)
- [x] Hugo build via API (`POST /api/v1/build`) + e2e test (`TestE2E_SeedGenerateBuild`)
- [x] Ref resolution on generate (numeric ids → target Page slugs)
- [x] Theme library layout on disk (`theme-library/{theme_id}/`, `internal/theme`)
- [x] Theme metadata in SQLite (`themes` table: id, name, version, source, backend, uri, timestamps)
- [x] Theme import from directory / zip / tar.gz (`POST /api/v1/themes/import`)
- [x] Theme list / get / delete / select (+ apply to Hugo site config)
- [ ] Optional S3 Theme backend (**T2.4**)
- [ ] Theme-driven Schema suggestions (**G3**)
- [x] Theme schema signal scan (`GET /api/v1/themes/{id}/signals`)
- [x] Infer suggested Schemas from signals (`SuggestSchemas`)
- [x] API preview suggested Schemas (`GET /api/v1/themes/{id}/suggest-schemas`)
- [x] Apply suggested Schemas with conflict policy (`POST …/apply-schemas`)
- [x] Shared Theme/content inference (`internal/infer`) + Theme schema docs / QA theme
- [x] Publish contract (build `public/` → R2; `replace` default, optional `mirror`)
- [x] Publisher Docker image + HTTP + Compose (**T4.2–T4.4**)
- [x] API publish trigger (`POST /api/v1/publish`) (**T4.5**)
- [x] Document publish API in OpenAPI/Swagger (**T4.5-docs**)
- [x] Built-site preview via shared volume + nginx (`POST /api/v1/build` syncs preview; Compose `preview` service)
---

## Tasks

### G1 — Database → markdown → buildable site

| ID | Task | Goal | Status |
|----|------|------|--------|
| T1.1 | Document Schema / Page / Theme terms in README | G1, G2, G3 | Done (this pass) |
| T1.2 | Add OpenAPI docs for ingest endpoints (`/api/v1/ingest`, `/api/v1/ingest/apply`) | G1 | Todo |
| T1.3 | Bulk generate: emit markdown for all Pages of a Schema (or entire site) from DB records, not only ad-hoc `POST /generate` payloads | G1 | Done |
| T1.4 | Optional: update / delete Page records (today: create + read) | G1 | Todo |
| T1.5 | Wire generate-from-records to resolve `ref` fields into front-matter values suitable for Hugo (ids → slugs/titles/paths as needed) | G1 | Done (ids → slugs on generate) |
| T1.6 | Site workspace model: associate generated `content/` (and later Theme selection) with a named site root, not only `HUGO_SITE_ROOT` env | G1, G2 | Todo |
| T1.7 | Optional: invoke or document `hugo` build against the generated site root (API trigger or CLI recipe) | G1 | Done (`POST /api/v1/build`) |
| T1.8 | End-to-end smoke path: seed Schemas → insert Pages → bulk generate → Hugo build succeeds | G1 | Done (`TestE2E_SeedGenerateBuild`) |

### G2 — Theme import and selection

| ID | Task | Goal | Status |
|----|------|------|--------|
| T2.1 | Define Theme storage layout on disk (e.g. `themes/{theme_id}/…` mirroring Hugo’s `themes/` tree) | G2 | Done (`internal/theme`, `HUGO_GEN_THEMES_DIR`) |
| T2.2 | Persist Theme metadata in SQLite (id, name, version/source, storage backend, path or S3 URI, imported_at) | G2 | Done (`themes` table + store CRUD) |
| T2.3 | Import Theme from zip/tarball or git-style source into the local Theme directory | G2 | Done (`POST /api/v1/themes/import`) |
| T2.4 | Optional S3 backend: upload/download Theme files; configure bucket via env | G2 | Todo |
| T2.5 | API: list / get / delete Themes; mark one Theme as selected for a site | G2 | Done |
| T2.6 | On Theme select, ensure Hugo site config points at the Theme (`theme` in `hugo.toml` / `config.yaml`, or symlink/copy into site `themes/`) | G2 | Done (copy + config update) |
| T2.7 | OpenAPI + Swagger coverage for Theme endpoints | G2 | Done |

### G3 — Suggested Schemas from Theme expectations

| ID | Task | Goal | Status |
|----|------|------|--------|
| T3.1 | Scan Theme for schema signals: `archetypes/`, example `content/`, and front-matter keys used in templates (`.Params`, `.Title`, etc.) | G3 | Done (`ScanSchemaSignals`, `GET …/signals`) |
| T3.2 | Infer suggested Schemas (page_type, content_subdir, index vs slug page, field name/type/required) from those signals | G3 | Done (`SuggestSchemas`) |
| T3.3 | API: `suggest-schemas` for a Theme id — return proposed Schema JSON without writing (preview) | G3 | Done (`GET …/suggest-schemas`) |
| T3.4 | API: apply suggested Schemas (upsert into Schema registry), with conflict/merge policy when a page_type already exists | G3 | Done (`POST …/apply-schemas`) |
| T3.5 | Reuse or align with content ingest (`internal/ingest`) so Theme sample content and live site content share one inference pipeline where possible | G3, G1 | Done (`internal/infer`, `ingest.SuggestSchemas`) |
| T3.6 | Document limitations (what can/cannot be inferred from templates) and sample Themes for manual QA | G3 | Done (`docs/THEME_SCHEMAS.md`, `testdata/qa-theme`) |

### G4 — Publish site build → Cloudflare R2

| ID | Task | Goal | Status |
|----|------|------|--------|
| T4.1 | Define publish contract: source = Hugo build output dir (default `public/`); destination = R2 bucket (+ optional key prefix); sync = upload/replace existing keys (document whether remote-only keys are deleted) | G4 | Done (`docs/PUBLISH.md`, `internal/publish`) |
| T4.2 | Create a dedicated **publisher** Docker image (e.g. rclone / aws-cli S3-compatible sync) configured via env (`R2_ACCOUNT_ID`, `R2_ACCESS_KEY_ID`, `R2_SECRET_ACCESS_KEY`, `R2_BUCKET`, `R2_ENDPOINT`, source path) | G4 | Done (`publisher/`) |
| T4.3 | Expose an on-request entrypoint in the publisher container (small HTTP server or script endpoint) that runs the sync when called — suitable for Compose-internal calls | G4 | Done (`publisher` `PUBLISH_MODE=http`, `POST /v1/publish`) |
| T4.4 | Add Compose service for the publisher: mount build output volume (and optional S3-pull if build artifacts live in object storage); wire network/secrets for R2 | G4 | Done (`compose.yaml`, `.env.example`, `compose.secrets.yaml`) |
| T4.5 | API (or orchestrator) `POST /api/v1/publish` (or equivalent): after build, request the publisher container to sync; return status / logs summary | G4 | Done (`POST /api/v1/publish`, `PUBLISH_URL`) |
| T4.5-docs | Document `POST /api/v1/publish` in OpenAPI / Swagger UI (`internal/openapi/openapi.yaml`) | G4 | Done |
| T4.5-preview | Preview built site: mirror `public/` → shared volume; Compose nginx; `GET`/`POST /api/v1/preview` | G1, G4 | Done (`internal/preview`, `deploy/preview`, Compose `preview`) |
| T4.6 | Support build-output source as local path **or** S3-compatible location before R2 sync (same “copy whatever is in the build directory” semantics) | G4 | Todo |
| T4.7 | Document publish flow in README (Compose, env vars, publish request, R2 public URL / custom domain notes) | G4 | Todo |
| T4.8 | Smoke test: build → publish → assert expected objects exist in R2 (or LocalStack/MinIO stand-in in CI) | G4 | Todo |

### Cross-cutting

| ID | Task | Goal | Status |
|----|------|------|--------|
| TX.1 | Keep OpenAPI (`internal/openapi/openapi.yaml`) in sync with every new endpoint (including publish → Swagger) | G1–G4 | Ongoing |
| TX.2 | Integration tests for Theme import → suggest Schemas → create Pages → bulk generate | G1–G3 | Todo |
| TX.3 | Expand README with architecture diagram (Schema → Page → markdown → Hugo + Theme) | G1–G3 | Todo |
| TX.4 | Extend architecture docs for publish path (build `public/` → publisher container → R2) | G4 | Todo |

---

## Suggested implementation order

1. **G4** — T4.6–T4.8 (S3 source, README publish docs, smoke test; T4.1–T4.5 done).
2. **Hardening** — T2.4 (S3), T1.2, T1.4, T1.6, TX.2.

---

## Done when

- A Theme can be imported and selected for a site (**G2**).
- The API can propose and register Schemas that match that Theme’s front-matter expectations (**G3**).
- Pages stored in the database can be bulk-exported to Hugo markdown under the site’s `content/` tree, ready for `hugo` to build (**G1**).
- A successful build can be **published** on request by syncing the build output directory to Cloudflare R2 via a Docker publisher service (**G4**).
