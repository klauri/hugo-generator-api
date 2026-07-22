# Hugo MCP remote server

Streamable HTTP MCP server that wraps this repo’s Hugo Generator API. In Docker Compose it runs as the `mcp` service and talks to `http://api:8080` on the internal network.

## In Compose (preferred)

From the repo root:

```bash
docker compose up -d --build mcp
# or the full stack:
docker compose up -d --build
```

| URL | Purpose |
|-----|---------|
| http://localhost:3100/health | MCP process health |
| http://localhost:3100/mcp | Streamable HTTP MCP endpoint |

Cursor / MCP client example:

```json
{
  "mcpServers": {
    "hugo": {
      "url": "http://localhost:3100/mcp"
    }
  }
}
```

With optional auth (`MCP_API_KEY` in the root `.env`):

```json
{
  "mcpServers": {
    "hugo": {
      "url": "http://localhost:3100/mcp",
      "headers": {
        "Authorization": "Bearer change-me"
      }
    }
  }
}
```

## Local development (outside Compose)

```bash
cd mcp
cp .env.example .env   # HUGO_API_BASE_URL=http://localhost:8080
npm install
npm run dev
```

## Environment

| Variable | Required | Description |
|----------|----------|-------------|
| `HUGO_API_BASE_URL` | yes | Generator API base URL (Compose sets `http://api:8080`) |
| `PORT` | no | Listen port (default `3100`) |
| `MCP_API_KEY` | no | When set, `/mcp` requires `Authorization: Bearer <key>` |

`GET /health` is always unauthenticated (for Docker healthchecks).

## Tools

Schemas, page records, generate/build/publish, and themes — see tool descriptions via `tools/list` on the MCP endpoint. Typical content workflow: `list_schemas` → `create_record` → `generate_from_records` → `build_site` → `publish_site`.
