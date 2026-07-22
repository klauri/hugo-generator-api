export type OllamaMessage = {
  role: "system" | "user" | "assistant" | "tool";
  content: string;
  tool_calls?: OllamaToolCall[];
  tool_name?: string;
};

export type OllamaToolCall = {
  function: {
    name: string;
    arguments: Record<string, unknown> | string;
  };
};

export type OllamaTool = {
  type: "function";
  function: {
    name: string;
    description: string;
    parameters: Record<string, unknown>;
  };
};

export type OllamaChatResponse = {
  model: string;
  message: OllamaMessage;
  done: boolean;
};

export class OllamaError extends Error {
  constructor(
    message: string,
    readonly status: number,
    readonly body: string,
  ) {
    super(message);
    this.name = "OllamaError";
  }
}

export async function ollamaChat(options: {
  baseUrl: string;
  model: string;
  messages: OllamaMessage[];
  tools?: OllamaTool[];
}): Promise<OllamaChatResponse> {
  const url = `${options.baseUrl.replace(/\/+$/, "")}/api/chat`;
  const response = await fetch(url, {
    method: "POST",
    headers: { "Content-Type": "application/json", Accept: "application/json" },
    body: JSON.stringify({
      model: options.model,
      stream: false,
      messages: options.messages,
      tools: options.tools,
    }),
  });

  const text = await response.text();
  if (!response.ok) {
    throw new OllamaError(
      `Ollama ${response.status}: ${text.slice(0, 400)}`,
      response.status,
      text,
    );
  }

  return JSON.parse(text) as OllamaChatResponse;
}

export async function ollamaTags(baseUrl: string): Promise<unknown> {
  const url = `${baseUrl.replace(/\/+$/, "")}/api/tags`;
  const response = await fetch(url, {
    headers: { Accept: "application/json" },
  });
  const text = await response.text();
  if (!response.ok) {
    throw new OllamaError(
      `Ollama ${response.status}: ${text.slice(0, 400)}`,
      response.status,
      text,
    );
  }
  return JSON.parse(text) as unknown;
}

export function normalizeToolArgs(
  args: Record<string, unknown> | string | undefined,
): Record<string, unknown> {
  if (args === undefined) return {};
  if (typeof args === "string") {
    if (!args.trim()) return {};
    try {
      const parsed = JSON.parse(args) as unknown;
      if (typeof parsed === "object" && parsed !== null && !Array.isArray(parsed)) {
        return parsed as Record<string, unknown>;
      }
      return { value: parsed };
    } catch {
      return { raw: args };
    }
  }
  return args;
}
