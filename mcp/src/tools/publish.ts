import type { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { z } from "zod";
import type { HugoApiClient } from "../client.js";
import { toolError, toolResult } from "../client.js";

export function registerPublishTools(server: McpServer, client: HugoApiClient): void {
  server.registerTool(
    "publish_site",
    {
      title: "Publish site to R2",
      description:
        "Ask the publisher service to sync Hugo public/ output to Cloudflare R2. Requires PUBLISH_URL on the generator API. Credentials stay on the publisher; they are never sent here. Call after a successful build_site.",
      inputSchema: {
        sync_mode: z.enum(["replace", "mirror"]).optional(),
        source_path: z
          .string()
          .optional()
          .describe("Optional local build output path override"),
        destination: z
          .object({
            bucket: z.string().optional(),
            prefix: z.string().optional(),
            endpoint: z.string().optional(),
            region: z.string().optional(),
          })
          .optional()
          .describe("Optional destination overrides"),
      },
    },
    async ({ sync_mode, source_path, destination }) => {
      try {
        const body: Record<string, unknown> = {};
        if (sync_mode !== undefined) body.sync_mode = sync_mode;
        if (source_path !== undefined) body.source_path = source_path;
        if (destination !== undefined) body.destination = destination;
        return toolResult(
          await client.publishSite(Object.keys(body).length > 0 ? body : undefined),
        );
      } catch (error) {
        return toolError(error);
      }
    },
  );
}
