# Hugo Generator Agent

Bridges **host Ollama** to the in-stack **MCP** server with a tool-calling loop. Exposes a small chat UI and `POST /v1/chat`.

## Prerequisites

- Ollama running on the host: https://ollama.com
- A tool-capable model pulled once:

```bash
ollama pull qwen2.5
# or any tool-capable model, e.g. llama3.1 / mistral-nemo:
# OLLAMA_MODEL=llama3.1 docker compose up -d agent
```

## Compose

From the repo root:

```bash
docker compose up -d --build agent
# or the full stack:
docker compose up -d --build
```

| URL | Purpose |
|-----|---------|
| http://localhost:3200/ | Chat UI |
| http://localhost:3200/v1/chat | Chat API |
| http://localhost:3200/health | Health (includes Ollama reachability) |

The agent container reaches Ollama at `http://host.docker.internal:11434` and MCP at `http://mcp:3100/mcp`.

## Chat API

```bash
curl -s -X POST http://localhost:3200/v1/chat \
  -H 'Content-Type: application/json' \
  -d '{"message":"List the registered schemas"}'
```

Response shape:

```json
{
  "reply": "…",
  "steps": [{ "tool": "list_schemas", "args": {}, "ok": true, "result": "…" }],
  "model": "qwen2.5",
  "rounds": 1
}
```

## Local development

```bash
cd agent
cp .env.example .env
# MCP_URL=http://localhost:3100/mcp
# OLLAMA_BASE_URL=http://localhost:11434
npm install
npm run dev
```

## Environment

| Variable | Default | Description |
|----------|---------|-------------|
| `PORT` | `3200` | Listen port |
| `MCP_URL` | _(required)_ | MCP Streamable HTTP URL |
| `MCP_API_KEY` | _(empty)_ | Bearer token if MCP auth is enabled |
| `OLLAMA_BASE_URL` | `http://host.docker.internal:11434` | Host Ollama |
| `OLLAMA_MODEL` | `qwen2.5` | Model name |
| `AGENT_MAX_TOOL_ROUNDS` | `10` | Max tool loop iterations per request |

Trusted-network only: the chat UI and API have no authentication.
