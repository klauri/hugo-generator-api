import type { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { z } from "zod";
import type { HugoApiClient } from "../client.js";
import { toolError, toolResult } from "../client.js";

export function registerGenerateTools(server: McpServer, client: HugoApiClient): void {
  server.registerTool(
    "generate_page",
    {
      title: "Generate Hugo markdown page",
      description:
        "Validate front_matter against a registered schema and write one Hugo markdown file under content/. Prefer generate_from_records when pages are already stored as records. Ref field numeric ids are resolved to target page slugs before writing.",
      inputSchema: {
        page_type: z.string().describe("Must match a registered schema"),
        slug: z
          .string()
          .optional()
          .describe("Required when schema has index_file=false"),
        front_matter: z
          .record(z.string(), z.unknown())
          .describe("Keys must cover required schema fields"),
        body: z.string().optional().describe("Markdown after front matter"),
      },
    },
    async ({ page_type, slug, front_matter, body }) => {
      try {
        return toolResult(
          await client.generatePage({ page_type, slug, front_matter, body }),
        );
      } catch (error) {
        return toolError(error);
      }
    },
  );

  server.registerTool(
    "generate_from_records",
    {
      title: "Bulk-generate from stored records",
      description:
        "Write Hugo markdown for every stored Page record. Omit page_type to generate for all schemas; set page_type to limit to one schema. Typical workflow: create_record → generate_from_records → build_site → publish_site.",
      inputSchema: {
        page_type: z
          .string()
          .optional()
          .describe("Optional. When omitted, all registered schemas are processed."),
      },
    },
    async ({ page_type }) => {
      try {
        return toolResult(
          await client.generateFromRecords(
            page_type !== undefined ? { page_type } : undefined,
          ),
        );
      } catch (error) {
        return toolError(error);
      }
    },
  );
}
