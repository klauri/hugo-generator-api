import express from "express";
import path from "node:path";
import { fileURLToPath } from "node:url";
import { runAgentChat, type AgentProgressEvent } from "./agent.js";
import { OllamaError, ollamaTags } from "./ollama.js";
import { fetchSiteInfo } from "./siteInfo.js";

function requireEnv(name: string, fallback?: string): string {
  const value = process.env[name]?.trim();
  if (value) return value;
  if (fallback !== undefined) return fallback;
  throw new Error(`Missing required environment variable: ${name}`);
}

function loadConfig() {
  const port = Number(process.env.PORT ?? "3200");
  if (!Number.isFinite(port) || port <= 0) {
    throw new Error(`Invalid PORT: ${process.env.PORT}`);
  }

  const maxToolRounds = Number(process.env.AGENT_MAX_TOOL_ROUNDS ?? "10");
  if (!Number.isFinite(maxToolRounds) || maxToolRounds < 1) {
    throw new Error(`Invalid AGENT_MAX_TOOL_ROUNDS: ${process.env.AGENT_MAX_TOOL_ROUNDS}`);
  }

  return {
    port,
    mcpUrl: requireEnv("MCP_URL"),
    mcpApiKey: process.env.MCP_API_KEY?.trim() || undefined,
    ollamaBaseUrl: requireEnv(
      "OLLAMA_BASE_URL",
      "http://host.docker.internal:11434",
    ),
    ollamaModel: requireEnv("OLLAMA_MODEL", "qwen2.5"),
    maxToolRounds,
    hugoApiBaseUrl: requireEnv("HUGO_API_BASE_URL", "http://api:8080"),
    siteRoot: requireEnv("HUGO_SITE_ROOT", "/data/site"),
    themesDir: requireEnv("HUGO_GEN_THEMES_DIR", "/data/themes"),
    dbPath: requireEnv("HUGO_GEN_DB", "/data/db/hugo-schemas.db"),
    hugoVersion: requireEnv("HUGO_VERSION", "0.139.4"),
    previewUrl: requireEnv("PREVIEW_URL", "http://localhost:8081"),
  };
}

function writeSse(res: express.Response, event: string, data: unknown): void {
  res.write(`event: ${event}\ndata: ${JSON.stringify(data)}\n\n`);
}

async function main(): Promise<void> {
  const config = loadConfig();
  const app = express();
  app.use(express.json({ limit: "1mb" }));

  const __dirname = path.dirname(fileURLToPath(import.meta.url));
  const publicDir = path.resolve(__dirname, "../public");
  app.use(express.static(publicDir));

  app.get("/health", async (_req, res) => {
    let ollama: "ok" | "unreachable" = "unreachable";
    try {
      await ollamaTags(config.ollamaBaseUrl);
      ollama = "ok";
    } catch {
      ollama = "unreachable";
    }
    res.json({
      status: "ok",
      mcp_url: config.mcpUrl,
      ollama_base_url: config.ollamaBaseUrl,
      ollama_model: config.ollamaModel,
      ollama,
      hugo_api_base_url: config.hugoApiBaseUrl,
    });
  });

  app.get("/v1/site-info", async (_req, res) => {
    try {
      const info = await fetchSiteInfo({
        hugoApiBaseUrl: config.hugoApiBaseUrl,
        siteRoot: config.siteRoot,
        themesDir: config.themesDir,
        dbPath: config.dbPath,
        hugoVersion: config.hugoVersion,
        previewUrlFallback: config.previewUrl,
      });
      res.json(info);
    } catch (error) {
      const msg = error instanceof Error ? error.message : String(error);
      res.status(500).json({ error: msg });
    }
  });

  app.post("/v1/chat", async (req, res) => {
    const message =
      typeof req.body?.message === "string" ? req.body.message.trim() : "";
    if (!message) {
      res.status(400).json({ error: "message is required" });
      return;
    }

    const wantsStream =
      req.body?.stream === true ||
      String(req.headers.accept ?? "").includes("text/event-stream");

    const agentConfig = {
      mcpUrl: config.mcpUrl,
      mcpApiKey: config.mcpApiKey,
      ollamaBaseUrl: config.ollamaBaseUrl,
      ollamaModel: config.ollamaModel,
      maxToolRounds: config.maxToolRounds,
    };

    if (!wantsStream) {
      try {
        const result = await runAgentChat(agentConfig, message);
        res.json(result);
      } catch (error) {
        console.error("chat error:", error);
        if (error instanceof OllamaError) {
          res.status(502).json({
            error: error.message,
            status: error.status,
          });
          return;
        }
        const msg = error instanceof Error ? error.message : String(error);
        res.status(500).json({ error: msg });
      }
      return;
    }

    res.status(200);
    res.setHeader("Content-Type", "text/event-stream; charset=utf-8");
    res.setHeader("Cache-Control", "no-cache, no-transform");
    res.setHeader("Connection", "keep-alive");
    res.flushHeaders?.();

    const onProgress = (event: AgentProgressEvent) => {
      writeSse(res, event.type, event);
    };

    try {
      writeSse(res, "status", { type: "status", message: "Starting…" });
      const result = await runAgentChat(agentConfig, message, onProgress);
      writeSse(res, "done", result);
    } catch (error) {
      console.error("chat stream error:", error);
      const msg =
        error instanceof OllamaError
          ? error.message
          : error instanceof Error
            ? error.message
            : String(error);
      writeSse(res, "error", { error: msg });
    } finally {
      res.end();
    }
  });

  app.listen(config.port, () => {
    console.log(`hugo-generator-agent listening on :${config.port}`);
    console.log(`  UI:     http://localhost:${config.port}/`);
    console.log(`  Chat:   POST http://localhost:${config.port}/v1/chat`);
    console.log(`  MCP:    ${config.mcpUrl}`);
    console.log(`  API:    ${config.hugoApiBaseUrl}`);
    console.log(`  Ollama: ${config.ollamaBaseUrl} model=${config.ollamaModel}`);
  });
}

main().catch((error) => {
  console.error(error);
  process.exit(1);
});
