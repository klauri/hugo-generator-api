# R2 publisher image (T4.2–T4.3)

Docker image that syncs a Hugo build output directory (`public/`) to **Cloudflare R2** using [rclone](https://rclone.org/). Implements the [publish contract](../docs/PUBLISH.md).

For Compose (shared volume, network, secrets), see the repo-root [`compose.yaml`](../compose.yaml) (**T4.4**).

## Build

```bash
docker build -t hugo-r2-publisher ./publisher
```

## Required environment

| Variable | Description |
|----------|-------------|
| `R2_BUCKET` | Destination bucket |
| `R2_ACCESS_KEY_ID` | R2 API token access key (or `R2_ACCESS_KEY_ID_FILE`) |
| `R2_SECRET_ACCESS_KEY` | R2 API token secret (or `R2_SECRET_ACCESS_KEY_FILE`) |
| `R2_ACCOUNT_ID` | Cloudflare account id (used to build endpoint if `R2_ENDPOINT` unset) |
| `R2_ENDPOINT` | Optional override, e.g. `https://<accountid>.r2.cloudflarestorage.com` |

## Optional environment

| Variable | Default | Description |
|----------|---------|-------------|
| `PUBLISH_SOURCE_PATH` | `/data/site/public` | Local build output directory inside the container |
| `PUBLISH_SYNC_MODE` | `replace` | `replace` (rclone copy) or `mirror` (rclone sync / deletes orphans) |
| `R2_PREFIX` | _(empty)_ | Key prefix under the bucket |
| `R2_REGION` | `auto` | S3 region string |
| `PUBLISH_DRY_RUN` | `0` | Set `1` to pass `--dry-run` to rclone |
| `PUBLISH_MODE` | `sync` | `sync` = run once and exit; `http` = stay up and serve HTTP |
| `PUBLISH_LISTEN` | `:8090` | HTTP listen address (http mode) |
| `PUBLISH_TIMEOUT` | `30m` | Max duration for one publish (http mode) |

## Run (one-shot publish)

```bash
docker run --rm \
  -e R2_ACCOUNT_ID \
  -e R2_ACCESS_KEY_ID \
  -e R2_SECRET_ACCESS_KEY \
  -e R2_BUCKET \
  -e PUBLISH_SYNC_MODE=replace \
  -v /path/to/site/public:/data/site/public:ro \
  hugo-r2-publisher
```

## Run (HTTP on-request — T4.3)

```bash
docker run --rm -p 8090:8090 \
  -e PUBLISH_MODE=http \
  -e R2_ACCOUNT_ID \
  -e R2_ACCESS_KEY_ID \
  -e R2_SECRET_ACCESS_KEY \
  -e R2_BUCKET \
  -v /path/to/site/public:/data/site/public:ro \
  hugo-r2-publisher
```

### Endpoints

| Method | Path | Description |
|--------|------|-------------|
| `GET` | `/healthz` | Liveness |
| `POST` | `/v1/publish` | Run sync (alias: `POST /publish`) |

Optional JSON body (credentials stay in env; omit fields to use env defaults):

```json
{
  "source_kind": "local",
  "source_path": "/data/site/public",
  "sync_mode": "replace",
  "destination": {
    "bucket": "mysite-prod",
    "prefix": "",
    "endpoint": "https://ACCOUNT_ID.r2.cloudflarestorage.com",
    "region": "auto"
  }
}
```

Examples:

```bash
curl -s http://localhost:8090/healthz
curl -s -X POST http://localhost:8090/v1/publish -H 'Content-Type: application/json' -d '{}'
```

- **200** — `{"status":"published",...}`
- **400** — bad request (invalid JSON / unsupported `source_kind`)
- **409** — another publish is already running
- **500** — sync failed (rclone / empty source / etc.)

## Sync modes

- **`replace`** — `rclone copy`: upload/overwrite; leave remote-only keys alone.
- **`mirror`** — `rclone sync`: upload/overwrite and **delete** remote keys under the prefix that are missing locally.

## Compose (T4.4+)

Full stack at repo root (API + publisher):

```bash
cp .env.example .env   # set R2_*
docker compose up -d --build
```

- Shared volume: Hugo site at `/data/site` (API writes `public/`; publisher syncs it)
- Network: `hugo-gen` → API uses `PUBLISH_URL=http://publisher:8090`
- Optional secrets: `compose.secrets.yaml` + `secrets/r2_*` files

See [docs/PUBLISH.md](../docs/PUBLISH.md) and the root [README](../README.md).

## Next

- **T4.6** — Optional S3 pull of build artifacts before R2 sync.
- **T4.7** — Broader README publish / R2 domain notes.
