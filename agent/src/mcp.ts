import { Client } from "@modelcontextprotocol/sdk/client/index.js";
import { StreamableHTTPClientTransport } from "@modelcontextprotocol/sdk/client/streamableHttp.js";

export type McpToolDef = {
  name: string;
  description?: string;
  inputSchema: Record<string, unknown>;
};

export type ConnectedMcp = {
  client: Client;
  tools: McpToolDef[];
  close: () => Promise<void>;
};

export async function connectMcp(
  mcpUrl: string,
  apiKey?: string,
): Promise<ConnectedMcp> {
  const headers: Record<string, string> = {
    Accept: "application/json, text/event-stream",
  };
  if (apiKey) {
    headers.Authorization = `Bearer ${apiKey}`;
  }

  const transport = new StreamableHTTPClientTransport(new URL(mcpUrl), {
    requestInit: { headers },
  });

  const client = new Client({
    name: "hugo-generator-agent",
    version: "1.0.0",
  });

  await client.connect(transport);

  const listed = await client.listTools();
  const tools: McpToolDef[] = listed.tools.map((tool) => ({
    name: tool.name,
    description: tool.description,
    inputSchema: (tool.inputSchema ?? {
      type: "object",
      properties: {},
    }) as Record<string, unknown>,
  }));

  return {
    client,
    tools,
    close: async () => {
      await client.close();
      await transport.close();
    },
  };
}

export function mcpToolsToOllama(tools: McpToolDef[]) {
  return tools.map((tool) => ({
    type: "function" as const,
    function: {
      name: tool.name,
      description: tool.description ?? "",
      parameters: tool.inputSchema,
    },
  }));
}

export async function callMcpTool(
  client: Client,
  name: string,
  args: Record<string, unknown>,
): Promise<string> {
  const result = await client.callTool({ name, arguments: args });
  const content = result.content;
  if (!Array.isArray(content) || content.length === 0) {
    return JSON.stringify(result);
  }
  return content
    .map((part) => {
      if (
        typeof part === "object" &&
        part !== null &&
        "type" in part &&
        (part as { type: string }).type === "text" &&
        "text" in part
      ) {
        return String((part as { text: unknown }).text);
      }
      return JSON.stringify(part);
    })
    .join("\n");
}
