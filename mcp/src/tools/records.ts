import type { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { z } from "zod";
import type { HugoApiClient } from "../client.js";
import { toolError, toolResult } from "../client.js";

export function registerRecordTools(server: McpServer, client: HugoApiClient): void {
  server.registerTool(
    "list_records",
    {
      title: "List page records",
      description:
        "List stored page records for a schema page_type. Omit version for the current table; set version to read a historical table. Note: the upstream API does not support updating or deleting records.",
      inputSchema: {
        page_type: z.string().describe("Schema id (page_type)"),
        version: z
          .number()
          .int()
          .positive()
          .optional()
          .describe("Optional schema version; omit for current table"),
      },
    },
    async ({ page_type, version }) => {
      try {
        return toolResult(await client.listRecords(page_type, version));
      } catch (error) {
        return toolError(error);
      }
    },
  );

  server.registerTool(
    "get_record",
    {
      title: "Get page record",
      description: "Get one stored page record by id for a schema page_type.",
      inputSchema: {
        page_type: z.string().describe("Schema id (page_type)"),
        id: z.number().int().describe("Record id"),
        version: z
          .number()
          .int()
          .positive()
          .optional()
          .describe("Optional schema version; omit for current table"),
      },
    },
    async ({ page_type, id, version }) => {
      try {
        return toolResult(await client.getRecord(page_type, id, version));
      } catch (error) {
        return toolError(error);
      }
    },
  );

  server.registerTool(
    "create_record",
    {
      title: "Create page record",
      description:
        "Insert a page record into the current version table for a schema. Validate front_matter against the schema first (use get_schema). After creating records, call generate_from_records to write Hugo markdown, then build_site.",
      inputSchema: {
        page_type: z.string().describe("Schema id (page_type)"),
        slug: z
          .string()
          .optional()
          .describe("Optional slug (required later for non-index pages on generate)"),
        front_matter: z
          .record(z.string(), z.unknown())
          .describe("Front matter keys matching the schema fields"),
        body: z.string().optional().describe("Markdown body stored with the row"),
      },
    },
    async ({ page_type, slug, front_matter, body }) => {
      try {
        return toolResult(
          await client.createRecord(page_type, { slug, front_matter, body }),
        );
      } catch (error) {
        return toolError(error);
      }
    },
  );

  server.registerTool(
    "list_registry",
    {
      title: "List schema version registry",
      description:
        "List version → SQLite table mappings for a page_type (useful for reading historical tables).",
      inputSchema: {
        page_type: z.string().describe("Schema id (page_type)"),
      },
    },
    async ({ page_type }) => {
      try {
        return toolResult(await client.listRegistry(page_type));
      } catch (error) {
        return toolError(error);
      }
    },
  );
}
