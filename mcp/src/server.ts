import { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import type { HugoApiClient } from "./client.js";
import { registerBuildTools } from "./tools/build.js";
import { registerGenerateTools } from "./tools/generate.js";
import { registerHealthTools } from "./tools/health.js";
import { registerPublishTools } from "./tools/publish.js";
import { registerRecordTools } from "./tools/records.js";
import { registerSchemaTools } from "./tools/schemas.js";
import { registerThemeTools } from "./tools/themes.js";

export function createMcpServer(client: HugoApiClient): McpServer {
  const server = new McpServer({
    name: "hugo-mcp-server",
    version: "1.0.0",
  });

  registerHealthTools(server, client);
  registerSchemaTools(server, client);
  registerRecordTools(server, client);
  registerGenerateTools(server, client);
  registerBuildTools(server, client);
  registerPublishTools(server, client);
  registerThemeTools(server, client);

  return server;
}
