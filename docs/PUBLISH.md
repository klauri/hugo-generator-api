# Publish contract (build output → Cloudflare R2)

**Goal G4 / task T4.1.** Publishing means syncing the Hugo **build output directory** to a Cloudflare R2 bucket on request (typically via a Docker publisher service in Compose).

## Overview

```text
Hugo site root
  └── public/          ← default build output (source)
         │
         ▼  publish (on request)
Cloudflare R2
  s3://{bucket}/{prefix?}/**   ← destination objects
```

The main API builds the site (`POST /api/v1/build` → `{HUGO_SITE_ROOT}/public`). A separate **publisher** process/container performs the sync so R2 credentials and sync tooling stay out of the generator API process (T4.2–T4.5).

## Source

| Field | Description | Default |
|-------|-------------|---------|
| `source_kind` | `local` or `s3` (S3-compatible staging; T4.6) | `local` |
| `source_path` | Absolute or container path to the build output directory | `{HUGO_SITE_ROOT}/public` |
| `source_uri` | When `source_kind=s3`, URI of a prefix to pull/sync from before or instead of a local mount | — |

Rules:

- Source must be a **directory** of static files (HTML, CSS, JS, images, etc.), not the Hugo project root.
- Default directory name is **`public`** (Hugo’s usual destination). Override only when the build writes elsewhere.
- Empty source directory is an error (refuses to publish nothing by accident).
- Hidden/system junk may be excluded by the publisher implementation (e.g. `.DS_Store`); the contract requires that **all site assets under the source tree** are uploaded.

## Destination (Cloudflare R2)

R2 is S3-compatible. Destination is fully described by:

| Field | Description | Example |
|-------|-------------|---------|
| `r2_account_id` | Cloudflare account id | `abc123…` |
| `r2_bucket` | Bucket name | `mysite-prod` |
| `r2_prefix` | Optional key prefix (no leading slash; trailing slash optional) | `sites/riverside/` or empty |
| `r2_endpoint` | S3 API endpoint | `https://{account_id}.r2.cloudflarestorage.com` |
| `r2_region` | Region string for S3 clients | `auto` |

Object key mapping:

```text
local:  {source_path}/blog/index.html
remote: {r2_prefix}blog/index.html
```

- Paths use forward slashes in object keys.
- `r2_prefix` is prepended as-is after normalizing (trim leading `/`, ensure at most one trailing `/` when non-empty).
- Publishing never writes outside `{bucket}/{r2_prefix}`.

## Sync semantics

Two modes are defined. Implementations MUST document which mode they run.

### `replace` (default)

1. Walk the source directory.
2. For each file, `PUT` (or multipart upload) to the corresponding R2 key.
3. **Overwrite** any existing object at that key.
4. **Do not delete** remote keys that are absent from the source.

Matches “copy the build directory to the bucket, replacing files that exist.” Stale remote objects (pages removed from the site) may remain until cleaned manually or a later `mirror` publish.

### `mirror`

Same as `replace`, then:

5. List objects under `{r2_prefix}`.
6. **Delete** remote keys that have no corresponding source file.

Preferred for production “this bucket *is* the live site” when you want removed pages to disappear. Use carefully if the prefix is shared with other content.

### Content types and metadata

- Set `Content-Type` from file extension when known (e.g. `text/html`, `text/css`, `application/javascript`).
- Optional cache headers are implementation-defined (not part of the core contract).
- No transform of HTML/URLs is required at publish time (Hugo already emitted the static site).

## Request / response shape (API ↔ publisher)

Logical publish request (T4.3 HTTP entrypoint / T4.5 API):

```json
{
  "source_kind": "local",
  "source_path": "/data/site/public",
  "destination": {
    "bucket": "mysite-prod",
    "prefix": "",
    "endpoint": "https://ACCOUNT_ID.r2.cloudflarestorage.com",
    "region": "auto"
  },
  "sync_mode": "replace"
}
```

Credentials are **not** passed in the JSON body; they come from the publisher environment / secrets (T4.2).

Logical success response:

```json
{
  "status": "published",
  "sync_mode": "replace",
  "source_path": "/data/site/public",
  "bucket": "mysite-prod",
  "prefix": "",
  "uploaded": 42,
  "deleted": 0,
  "duration": "1.2s"
}
```

Failure: non-2xx with `status: "failed"` and an `error` message; no partial success requirement (best-effort upload then fail is acceptable if documented by the implementation).

## Environment variables (publisher container)

| Variable | Purpose |
|----------|---------|
| `R2_ACCOUNT_ID` | Cloudflare account id |
| `R2_ACCESS_KEY_ID` | R2 API token access key |
| `R2_SECRET_ACCESS_KEY` | R2 API token secret |
| `R2_BUCKET` | Default bucket |
| `R2_PREFIX` | Default key prefix (optional) |
| `R2_ENDPOINT` | Override endpoint (optional; default from account id) |
| `R2_REGION` | Default `auto` |
| `PUBLISH_SOURCE_PATH` | Default local build output path (e.g. `/data/site/public`) |
| `PUBLISH_SYNC_MODE` | `replace` (default) or `mirror` |
| `PUBLISH_DRY_RUN` | Optional; `1` = rclone dry-run (T4.2 image) |
| `PUBLISH_MODE` | `sync` (one-shot; T4.2) or `http` (T4.3) |
| `PUBLISH_LISTEN` | Publisher HTTP listen addr (T4.3), e.g. `:8090` |
| `PUBLISH_TIMEOUT` | Max publish duration in http mode (default `30m`); also used by API client |
| `PUBLISH_URL` | **API process:** publisher base URL for `POST /api/v1/publish` (T4.5) |

## Implementation (T4.2–T4.4)

Image and scripts live under [`publisher/`](../publisher/):

- **Tool:** rclone (S3 / Cloudflare provider)
- **`replace`:** `rclone copy`
- **`mirror`:** `rclone sync` (deletes remote orphans under the prefix)
- **One-shot:** `PUBLISH_MODE=sync` (default) runs `sync.sh` and exits
- **On request (T4.3):** `PUBLISH_MODE=http` serves:
  - `GET /healthz`
  - `POST /v1/publish` (optional JSON overrides; credentials from env only)
  - Concurrent publish → **409**; sync failure → **500**

```bash
docker build -t hugo-r2-publisher ./publisher
docker run --rm -p 8090:8090 -e PUBLISH_MODE=http … hugo-r2-publisher
curl -X POST http://localhost:8090/v1/publish -d '{}'
```

## Compose (T4.4+)

Root [`compose.yaml`](../compose.yaml) runs **api** + **publisher** on the `hugo-gen` network with a shared Hugo site volume at `/data/site`.

```bash
cp .env.example .env   # set R2_*
docker compose up -d --build
curl -s http://localhost:8080/health
curl -s -X POST http://localhost:8080/api/v1/build
curl -s -X POST http://localhost:8080/api/v1/publish -d '{}'
```

| Compose piece | Role |
|---------------|------|
| Service `api` | Generator API + Hugo CLI (`:8080`); `PUBLISH_URL=http://publisher:8090` |
| Service `preview` | nginx serving mirrored build output (`:8081`) |
| Service `publisher` | R2 sync HTTP server (`:8090`) |
| Volume `site_data` | Shared Hugo site (`content/`, `public/`, `themes/`) |
| Volume `preview_data` | Snapshot of `public/` for nginx (`PREVIEW_DIR`) |
| Volumes `api_db`, `theme_library` | SQLite DB and Theme library |
| `HUGO_SITE_ROOT` | Optional host path bind-mount instead of `site_data` |
| Network `hugo-gen` | Internal DNS between api ↔ publisher |
| `.env` / `.env.example` | R2 credentials and ports |
| `compose.secrets.yaml` | Optional file secrets under `secrets/` (`R2_*_FILE`) |

On first start with an empty volume, the API seeds a minimal site from `deploy/compose-site/`.

Bind-mount example:

```bash
HUGO_SITE_ROOT=./path/to/site docker compose up -d --build
```

File secrets:

```bash
mkdir -p secrets
printf '%s' "$R2_ACCESS_KEY_ID" > secrets/r2_access_key_id
printf '%s' "$R2_SECRET_ACCESS_KEY" > secrets/r2_secret_access_key
docker compose -f compose.yaml -f compose.secrets.yaml up -d --build
```

S3-compatible pull of build artifacts before sync is deferred to **T4.6** (`source_kind=s3`).

## API trigger (T4.5)

In Compose, publish is:

```bash
curl -s -X POST http://localhost:8080/api/v1/publish -H 'Content-Type: application/json' -d '{}'
```

Documented in Swagger UI at `/swagger` (`operationId: publishSite`).

## Non-goals (this contract)

- CDN / custom domain setup (document later in T4.7).
- Building the site (that remains `POST /api/v1/build`).
- Theme or content DB sync.
- Atomic blue/green bucket swap (future enhancement).

## Code reference

Go types and validation live in `internal/publish`. Docker publisher + Compose: `publisher/`, `compose.yaml` (T4.2–T4.4). API trigger: `POST /api/v1/publish` with `PUBLISH_URL` (T4.5); documented in OpenAPI/Swagger (T4.5-docs).
