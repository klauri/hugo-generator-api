import {
  callMcpTool,
  connectMcp,
  mcpToolsToOllama,
} from "./mcp.js";
import {
  normalizeToolArgs,
  ollamaChat,
  type OllamaMessage,
} from "./ollama.js";
import { SYSTEM_PROMPT } from "./system.js";

export type AgentStep = {
  tool: string;
  args: Record<string, unknown>;
  ok: boolean;
  result: string;
};

export type AgentChatResult = {
  reply: string;
  steps: AgentStep[];
  model: string;
  rounds: number;
};

export type AgentConfig = {
  mcpUrl: string;
  mcpApiKey?: string;
  ollamaBaseUrl: string;
  ollamaModel: string;
  maxToolRounds: number;
};

export type AgentProgressEvent =
  | { type: "status"; message: string }
  | { type: "tool_start"; tool: string; args: Record<string, unknown> }
  | { type: "tool_end"; tool: string; ok: boolean; result: string }
  | { type: "round"; round: number };

export async function runAgentChat(
  config: AgentConfig,
  userMessage: string,
  onProgress?: (event: AgentProgressEvent) => void,
): Promise<AgentChatResult> {
  const emit = (event: AgentProgressEvent) => {
    try {
      onProgress?.(event);
    } catch {
      // ignore listener errors
    }
  };

  emit({ type: "status", message: "Connecting to MCP tools…" });
  const mcp = await connectMcp(config.mcpUrl, config.mcpApiKey);
  const steps: AgentStep[] = [];

  try {
    const tools = mcpToolsToOllama(mcp.tools);
    emit({
      type: "status",
      message: `Loaded ${tools.length} tools · thinking with ${config.ollamaModel}…`,
    });

    const messages: OllamaMessage[] = [
      { role: "system", content: SYSTEM_PROMPT },
      { role: "user", content: userMessage },
    ];

    let rounds = 0;
    for (; rounds < config.maxToolRounds; rounds += 1) {
      emit({ type: "round", round: rounds + 1 });
      emit({
        type: "status",
        message:
          rounds === 0
            ? `Waiting on ${config.ollamaModel}…`
            : `Model round ${rounds + 1} · waiting on ${config.ollamaModel}…`,
      });

      const response = await ollamaChat({
        baseUrl: config.ollamaBaseUrl,
        model: config.ollamaModel,
        messages,
        tools,
      });

      const assistant = response.message;
      messages.push({
        role: "assistant",
        content: assistant.content ?? "",
        tool_calls: assistant.tool_calls,
      });

      const toolCalls = assistant.tool_calls ?? [];
      if (toolCalls.length === 0) {
        emit({ type: "status", message: "Composing final reply…" });
        return {
          reply: (assistant.content ?? "").trim() || "(empty model response)",
          steps,
          model: config.ollamaModel,
          rounds,
        };
      }

      emit({
        type: "status",
        message: `Running ${toolCalls.length} tool call(s)…`,
      });

      for (const call of toolCalls) {
        const name = call.function.name;
        const args = normalizeToolArgs(call.function.arguments);
        emit({ type: "tool_start", tool: name, args });
        try {
          const result = await callMcpTool(mcp.client, name, args);
          steps.push({ tool: name, args, ok: true, result });
          emit({ type: "tool_end", tool: name, ok: true, result });
          messages.push({
            role: "tool",
            tool_name: name,
            content: result,
          });
        } catch (error) {
          const message =
            error instanceof Error ? error.message : String(error);
          steps.push({ tool: name, args, ok: false, result: message });
          emit({ type: "tool_end", tool: name, ok: false, result: message });
          messages.push({
            role: "tool",
            tool_name: name,
            content: `Tool error: ${message}`,
          });
        }
      }
    }

    return {
      reply:
        "Stopped after the maximum number of tool rounds without a final answer. Check the tool steps for progress.",
      steps,
      model: config.ollamaModel,
      rounds,
    };
  } finally {
    await mcp.close();
  }
}
