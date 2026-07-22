import type { McpServer } from "@modelcontextprotocol/sdk/server/mcp.js";
import { z } from "zod";
import type { HugoApiClient } from "../client.js";
import { toolError, toolResult } from "../client.js";

export function registerThemeTools(server: McpServer, client: HugoApiClient): void {
  server.registerTool(
    "list_themes",
    {
      title: "List themes",
      description: "List imported Hugo themes and the currently selected theme id.",
    },
    async () => {
      try {
        return toolResult(await client.listThemes());
      } catch (error) {
        return toolError(error);
      }
    },
  );

  server.registerTool(
    "get_theme",
    {
      title: "Get theme",
      description: "Get one theme by id, including whether it is selected.",
      inputSchema: {
        theme_id: z.string().describe("Theme id (library directory name)"),
      },
    },
    async ({ theme_id }) => {
      try {
        return toolResult(await client.getTheme(theme_id));
      } catch (error) {
        return toolError(error);
      }
    },
  );

  server.registerTool(
    "get_selected_theme",
    {
      title: "Get selected theme",
      description: "Get the theme currently selected for the active Hugo site.",
    },
    async () => {
      try {
        return toolResult(await client.getSelectedTheme());
      } catch (error) {
        return toolError(error);
      }
    },
  );

  server.registerTool(
    "import_theme",
    {
      title: "Import theme",
      description:
        "Import a Hugo theme package from a server-side directory, .zip, or .tar.gz into the theme library and register metadata.",
      inputSchema: {
        id: z
          .string()
          .describe("Theme id (library directory name); lowercase [a-z0-9][a-z0-9_-]*"),
        source_path: z
          .string()
          .describe("Server path to a theme directory, .zip, or .tar.gz"),
        name: z.string().optional().describe("Display name"),
        version: z.string().optional(),
        source: z.string().optional().describe("Origin label stored in metadata"),
        replace: z
          .boolean()
          .optional()
          .describe("Overwrite existing theme id if present"),
      },
    },
    async (args) => {
      try {
        return toolResult(await client.importTheme(args));
      } catch (error) {
        return toolError(error);
      }
    },
  );

  server.registerTool(
    "select_theme",
    {
      title: "Select theme",
      description:
        "Copy a theme into the Hugo site themes/ directory and set theme in site config.",
      inputSchema: {
        theme_id: z.string().describe("Theme id to select"),
      },
    },
    async ({ theme_id }) => {
      try {
        return toolResult(await client.selectTheme(theme_id));
      } catch (error) {
        return toolError(error);
      }
    },
  );

  server.registerTool(
    "delete_theme",
    {
      title: "Delete theme",
      description:
        "Remove theme metadata from SQLite. Pass purge=true to also delete files from the theme library.",
      inputSchema: {
        theme_id: z.string().describe("Theme id to delete"),
        purge: z
          .boolean()
          .optional()
          .describe("Also delete files under the theme library"),
      },
    },
    async ({ theme_id, purge }) => {
      try {
        return toolResult(await client.deleteTheme(theme_id, purge));
      } catch (error) {
        return toolError(error);
      }
    },
  );

  server.registerTool(
    "scan_theme_signals",
    {
      title: "Scan theme schema signals",
      description:
        "Inspect a theme for front-matter signals used to suggest page schemas.",
      inputSchema: {
        theme_id: z.string().describe("Theme id to scan"),
      },
    },
    async ({ theme_id }) => {
      try {
        return toolResult(await client.scanThemeSignals(theme_id));
      } catch (error) {
        return toolError(error);
      }
    },
  );

  server.registerTool(
    "suggest_theme_schemas",
    {
      title: "Suggest schemas from theme",
      description:
        "Preview suggested PageSchema documents for a theme without writing them. Review before apply_theme_schemas.",
      inputSchema: {
        theme_id: z.string().describe("Theme id"),
        include_signals: z
          .boolean()
          .optional()
          .describe("Also return raw scan signals"),
      },
    },
    async ({ theme_id, include_signals }) => {
      try {
        return toolResult(
          await client.suggestThemeSchemas(theme_id, include_signals),
        );
      } catch (error) {
        return toolError(error);
      }
    },
  );

  server.registerTool(
    "apply_theme_schemas",
    {
      title: "Apply suggested theme schemas",
      description:
        "Regenerate schema suggestions for a theme and upsert them into the schema registry. on_conflict: skip (default), overwrite, or fail.",
      inputSchema: {
        theme_id: z.string().describe("Theme id"),
        on_conflict: z
          .enum(["skip", "overwrite", "fail"])
          .optional()
          .describe("How to handle existing page_types"),
        page_types: z
          .array(z.string())
          .optional()
          .describe("Optional filter of suggested page_types to apply"),
      },
    },
    async ({ theme_id, on_conflict, page_types }) => {
      try {
        return toolResult(
          await client.applyThemeSchemas(theme_id, { on_conflict, page_types }),
        );
      } catch (error) {
        return toolError(error);
      }
    },
  );
}
