import type { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import type { HugoApiClient } from "../client.js";
import { toolError, toolResult } from "../client.js";

export function registerBuildTools(server: McpServer, client: HugoApiClient): void {
  server.registerTool(
    "build_site",
    {
      title: "Build Hugo site",
      description:
        "Run the Hugo CLI against HUGO_SITE_ROOT and write static output to public/. Call after generate_page or generate_from_records.",
    },
    async () => {
      try {
        return toolResult(await client.buildSite());
      } catch (error) {
        return toolError(error);
      }
    },
  );
}
