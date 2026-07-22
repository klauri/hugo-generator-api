export class HugoApiError extends Error {
  constructor(
    message: string,
    readonly status: number,
    readonly body: unknown,
  ) {
    super(message);
    this.name = "HugoApiError";
  }
}

export type RequestOptions = {
  method?: string;
  query?: Record<string, string | number | boolean | undefined>;
  body?: unknown;
};

function joinUrl(base: string, path: string): string {
  const normalizedBase = base.replace(/\/+$/, "");
  const normalizedPath = path.startsWith("/") ? path : `/${path}`;
  return `${normalizedBase}${normalizedPath}`;
}

export class HugoApiClient {
  constructor(private readonly baseUrl: string) {}

  async request<T = unknown>(path: string, options: RequestOptions = {}): Promise<T> {
    const url = new URL(joinUrl(this.baseUrl, path));
    if (options.query) {
      for (const [key, value] of Object.entries(options.query)) {
        if (value !== undefined) {
          url.searchParams.set(key, String(value));
        }
      }
    }

    const headers: Record<string, string> = {
      Accept: "application/json",
    };
    let body: string | undefined;
    if (options.body !== undefined) {
      headers["Content-Type"] = "application/json";
      body = JSON.stringify(options.body);
    }

    const response = await fetch(url, {
      method: options.method ?? "GET",
      headers,
      body,
    });

    const text = await response.text();
    let parsed: unknown = text;
    if (text.length > 0) {
      try {
        parsed = JSON.parse(text) as unknown;
      } catch {
        parsed = text;
      }
    } else {
      parsed = null;
    }

    if (!response.ok) {
      const errorMessage =
        typeof parsed === "object" &&
        parsed !== null &&
        "error" in parsed &&
        typeof (parsed as { error: unknown }).error === "string"
          ? (parsed as { error: string }).error
          : `Hugo API ${response.status} ${response.statusText}`;
      throw new HugoApiError(errorMessage, response.status, parsed);
    }

    return parsed as T;
  }

  health() {
    return this.request("/health");
  }

  listSchemas() {
    return this.request("/api/v1/schemas");
  }

  getSchema(pageType: string) {
    return this.request(`/api/v1/schemas/${encodeURIComponent(pageType)}`);
  }

  upsertSchema(schema: unknown) {
    return this.request("/api/v1/schemas", { method: "PUT", body: schema });
  }

  deleteSchema(pageType: string, mode?: "archive" | "delete") {
    return this.request(`/api/v1/schemas/${encodeURIComponent(pageType)}`, {
      method: "DELETE",
      query: { mode },
    });
  }

  importSchema(file: string) {
    return this.request("/api/v1/schemas/import", {
      method: "POST",
      body: { file },
    });
  }

  listRecords(pageType: string, version?: number) {
    return this.request(`/api/v1/data/${encodeURIComponent(pageType)}/records`, {
      query: { version },
    });
  }

  getRecord(pageType: string, id: number, version?: number) {
    return this.request(
      `/api/v1/data/${encodeURIComponent(pageType)}/records/${id}`,
      { query: { version } },
    );
  }

  createRecord(
    pageType: string,
    body: { slug?: string; front_matter: Record<string, unknown>; body?: string },
  ) {
    return this.request(`/api/v1/data/${encodeURIComponent(pageType)}/records`, {
      method: "POST",
      body,
    });
  }

  listRegistry(pageType: string) {
    return this.request(`/api/v1/data/${encodeURIComponent(pageType)}/registry`);
  }

  generatePage(body: {
    page_type: string;
    slug?: string;
    front_matter: Record<string, unknown>;
    body?: string;
  }) {
    return this.request("/api/v1/generate", { method: "POST", body });
  }

  generateFromRecords(body?: { page_type?: string }) {
    return this.request("/api/v1/generate/from-records", {
      method: "POST",
      body: body ?? {},
    });
  }

  buildSite() {
    return this.request("/api/v1/build", { method: "POST" });
  }

  publishSite(body?: unknown) {
    return this.request("/api/v1/publish", {
      method: "POST",
      body: body ?? {},
    });
  }

  listThemes() {
    return this.request("/api/v1/themes");
  }

  getTheme(themeId: string) {
    return this.request(`/api/v1/themes/${encodeURIComponent(themeId)}`);
  }

  getSelectedTheme() {
    return this.request("/api/v1/themes/selected");
  }

  importTheme(body: {
    id: string;
    source_path: string;
    name?: string;
    version?: string;
    source?: string;
    replace?: boolean;
  }) {
    return this.request("/api/v1/themes/import", { method: "POST", body });
  }

  selectTheme(themeId: string) {
    return this.request(`/api/v1/themes/${encodeURIComponent(themeId)}/select`, {
      method: "POST",
    });
  }

  deleteTheme(themeId: string, purge?: boolean) {
    return this.request(`/api/v1/themes/${encodeURIComponent(themeId)}`, {
      method: "DELETE",
      query: { purge },
    });
  }

  scanThemeSignals(themeId: string) {
    return this.request(`/api/v1/themes/${encodeURIComponent(themeId)}/signals`);
  }

  suggestThemeSchemas(themeId: string, includeSignals?: boolean) {
    return this.request(
      `/api/v1/themes/${encodeURIComponent(themeId)}/suggest-schemas`,
      { query: { include_signals: includeSignals } },
    );
  }

  applyThemeSchemas(
    themeId: string,
    body?: { on_conflict?: "skip" | "overwrite" | "fail"; page_types?: string[] },
  ) {
    return this.request(
      `/api/v1/themes/${encodeURIComponent(themeId)}/apply-schemas`,
      { method: "POST", body: body ?? {} },
    );
  }
}

/** Format API results (and errors) as MCP tool text content. */
export function toolResult(data: unknown, isError = false) {
  return {
    content: [
      {
        type: "text" as const,
        text: typeof data === "string" ? data : JSON.stringify(data, null, 2),
      },
    ],
    isError,
  };
}

export function toolError(error: unknown) {
  if (error instanceof HugoApiError) {
    return toolResult(
      {
        error: error.message,
        status: error.status,
        body: error.body,
      },
      true,
    );
  }
  const message = error instanceof Error ? error.message : String(error);
  return toolResult({ error: message }, true);
}
