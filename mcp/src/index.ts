import { StreamableHTTPServerTransport } from "@modelcontextprotocol/sdk/server/streamableHttp.js";
import express, { type NextFunction, type Request, type Response } from "express";
import { HugoApiClient } from "./client.js";
import { createMcpServer } from "./server.js";

function requireEnv(name: string): string {
  const value = process.env[name]?.trim();
  if (!value) {
    throw new Error(`Missing required environment variable: ${name}`);
  }
  return value;
}

function bearerAuth(apiKey: string | undefined) {
  return (req: Request, res: Response, next: NextFunction): void => {
    if (!apiKey) {
      next();
      return;
    }
    const header = req.header("authorization");
    if (header === `Bearer ${apiKey}`) {
      next();
      return;
    }
    res.status(401).json({
      jsonrpc: "2.0",
      error: { code: -32001, message: "Unauthorized" },
      id: null,
    });
  };
}

async function handleMcpRequest(
  client: HugoApiClient,
  req: Request,
  res: Response,
): Promise<void> {
  const server = createMcpServer(client);
  const transport = new StreamableHTTPServerTransport({
    sessionIdGenerator: undefined,
    enableJsonResponse: true,
  });

  res.on("close", () => {
    void transport.close();
    void server.close();
  });

  try {
    await server.connect(transport);
    await transport.handleRequest(req, res, req.body);
  } catch (error) {
    console.error("Error handling MCP request:", error);
    if (!res.headersSent) {
      res.status(500).json({
        jsonrpc: "2.0",
        error: { code: -32603, message: "Internal server error" },
        id: null,
      });
    }
  }
}

async function main(): Promise<void> {
  const baseUrl = requireEnv("HUGO_API_BASE_URL");
  const port = Number(process.env.PORT ?? "3100");
  const apiKey = process.env.MCP_API_KEY?.trim() || undefined;

  if (!Number.isFinite(port) || port <= 0) {
    throw new Error(`Invalid PORT: ${process.env.PORT}`);
  }

  const client = new HugoApiClient(baseUrl);
  const app = express();
  app.use(express.json({ limit: "10mb" }));

  app.get("/health", (_req, res) => {
    res.json({ status: "ok", upstream: baseUrl });
  });

  app.post("/mcp", bearerAuth(apiKey), async (req, res) => {
    await handleMcpRequest(client, req, res);
  });

  app.get("/mcp", bearerAuth(apiKey), async (req, res) => {
    await handleMcpRequest(client, req, res);
  });

  app.delete("/mcp", bearerAuth(apiKey), async (req, res) => {
    await handleMcpRequest(client, req, res);
  });

  app.listen(port, () => {
    console.log(`hugo-mcp-server listening on :${port}`);
    console.log(`  MCP endpoint: http://localhost:${port}/mcp`);
    console.log(`  Upstream API: ${baseUrl}`);
    console.log(`  Auth: ${apiKey ? "Bearer MCP_API_KEY required" : "disabled"}`);
  });
}

main().catch((error) => {
  console.error(error);
  process.exit(1);
});
