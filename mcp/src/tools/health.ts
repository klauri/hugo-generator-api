import type { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import type { HugoApiClient } from "../client.js";
import { toolError, toolResult } from "../client.js";

export function registerHealthTools(server: McpServer, client: HugoApiClient): void {
  server.registerTool(
    "health",
    {
      title: "Health check",
      description:
        "Check that the upstream Hugo Generator API is reachable and healthy.",
    },
    async () => {
      try {
        return toolResult(await client.health());
      } catch (error) {
        return toolError(error);
      }
    },
  );
}
