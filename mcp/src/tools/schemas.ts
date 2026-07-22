import type { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { z } from "zod";
import type { HugoApiClient } from "../client.js";
import { toolError, toolResult } from "../client.js";

const fieldDefSchema = z.object({
  name: z.string().describe("Front matter key"),
  type: z.enum(["string", "date", "bool", "int", "ref"]),
  required: z.boolean(),
  default: z.union([z.string(), z.boolean(), z.number(), z.array(z.unknown())]).optional(),
  ref_page_type: z
    .string()
    .optional()
    .describe("Target schema page_type when type is ref"),
  ref_many: z
    .boolean()
    .optional()
    .describe("If true, value is an array of integer ids"),
});

const pageSchemaInput = z.object({
  page_type: z.string().describe("Unique schema id used in generate/records APIs"),
  description: z.string().optional(),
  content_subdir: z
    .string()
    .describe("Path segment under content/ (no slashes, no ..)"),
  index_file: z
    .boolean()
    .describe("If true, filename is always _index.md; otherwise {slug}.md"),
  fields: z.array(fieldDefSchema),
});

export function registerSchemaTools(server: McpServer, client: HugoApiClient): void {
  server.registerTool(
    "list_schemas",
    {
      title: "List schemas",
      description:
        "List all registered page schemas with version, data table, and fingerprint metadata. Call this before create_record to learn available page_types and required front_matter fields.",
    },
    async () => {
      try {
        return toolResult(await client.listSchemas());
      } catch (error) {
        return toolError(error);
      }
    },
  );

  server.registerTool(
    "get_schema",
    {
      title: "Get schema",
      description: "Get one page schema by page_type, including storage metadata.",
      inputSchema: {
        page_type: z.string().describe("Schema id (page_type)"),
      },
    },
    async ({ page_type }) => {
      try {
        return toolResult(await client.getSchema(page_type));
      } catch (error) {
        return toolError(error);
      }
    },
  );

  server.registerTool(
    "upsert_schema",
    {
      title: "Create or replace schema",
      description:
        "Create or replace a full page schema JSON document. Ensures a versioned data table exists; bumps version when field structure (name/type/required) changes.",
      inputSchema: {
        schema: pageSchemaInput.describe("Full PageSchema document"),
      },
    },
    async ({ schema }) => {
      try {
        return toolResult(await client.upsertSchema(schema));
      } catch (error) {
        return toolError(error);
      }
    },
  );

  server.registerTool(
    "delete_schema",
    {
      title: "Delete schema",
      description:
        "Remove a schema. mode=archive (default) keeps versioned data tables; mode=delete drops them permanently. Returns 409 if other schemas have ref fields pointing at this schema.",
      inputSchema: {
        page_type: z.string().describe("Schema id (page_type)"),
        mode: z
          .enum(["archive", "delete"])
          .optional()
          .describe("archive keeps data tables; delete drops them"),
      },
    },
    async ({ page_type, mode }) => {
      try {
        return toolResult(await client.deleteSchema(page_type, mode));
      } catch (error) {
        return toolError(error);
      }
    },
  );

  server.registerTool(
    "import_schema",
    {
      title: "Import schema from file",
      description:
        "Import a schema JSON file relative to the server schemas directory (e.g. blog-post.json).",
      inputSchema: {
        file: z
          .string()
          .describe("Filename relative to the configured schemas directory"),
      },
    },
    async ({ file }) => {
      try {
        return toolResult(await client.importSchema(file));
      } catch (error) {
        return toolError(error);
      }
    },
  );
}
