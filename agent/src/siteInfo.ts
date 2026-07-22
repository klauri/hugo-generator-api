export type SiteInfo = {
  site_title: string | null;
  site_root: string;
  public_dir: string;
  preview_dir: string | null;
  preview_url: string | null;
  preview_status: string | null;
  preview_files: number | null;
  themes_dir: string;
  db_path: string;
  hugo_version: string;
  selected_theme: string | null;
  theme_name: string | null;
  theme_storage_uri: string | null;
  schema_count: number | null;
  api_status: string | null;
};

export type SiteInfoConfig = {
  hugoApiBaseUrl: string;
  siteRoot: string;
  themesDir: string;
  dbPath: string;
  hugoVersion: string;
  previewUrlFallback?: string;
};

async function fetchJson(url: string): Promise<{ ok: boolean; data: unknown }> {
  try {
    const res = await fetch(url, {
      headers: { Accept: "application/json" },
    });
    const text = await res.text();
    let data: unknown = text;
    try {
      data = text ? JSON.parse(text) : null;
    } catch {
      data = text;
    }
    return { ok: res.ok, data };
  } catch (error) {
    return {
      ok: false,
      data: { error: error instanceof Error ? error.message : String(error) },
    };
  }
}

export async function fetchSiteInfo(config: SiteInfoConfig): Promise<SiteInfo> {
  const base = config.hugoApiBaseUrl.replace(/\/+$/, "");
  const siteRoot = config.siteRoot.replace(/\/+$/, "") || "/data/site";

  const [health, theme, preview, schemas] = await Promise.all([
    fetchJson(`${base}/health`),
    fetchJson(`${base}/api/v1/themes/selected`),
    fetchJson(`${base}/api/v1/preview`),
    fetchJson(`${base}/api/v1/schemas`),
  ]);

  const themeData =
    theme.ok && typeof theme.data === "object" && theme.data !== null
      ? (theme.data as {
          selected_theme?: string;
          theme?: { name?: string; storage_uri?: string } | null;
        })
      : null;

  const previewData =
    preview.ok && typeof preview.data === "object" && preview.data !== null
      ? (preview.data as {
          status?: string;
          preview_dir?: string;
          preview_url?: string;
          files?: number;
        })
      : null;

  const schemaItems =
    schemas.ok &&
    typeof schemas.data === "object" &&
    schemas.data !== null &&
    Array.isArray((schemas.data as { items?: unknown }).items)
      ? ((schemas.data as { items: unknown[] }).items)
      : null;

  let siteTitle: string | null = null;
  // Best-effort: read title from hugo.toml via API is unavailable; leave null unless preview implies ready.
  if (previewData?.status === "ready") {
    siteTitle = "Hugo site";
  }

  return {
    site_title: siteTitle,
    site_root: siteRoot,
    public_dir: `${siteRoot}/public`,
    preview_dir: previewData?.preview_dir ?? null,
    preview_url:
      previewData?.preview_url ?? config.previewUrlFallback ?? null,
    preview_status: previewData?.status ?? null,
    preview_files:
      typeof previewData?.files === "number" ? previewData.files : null,
    themes_dir: config.themesDir,
    db_path: config.dbPath,
    hugo_version: config.hugoVersion,
    selected_theme: themeData?.selected_theme || null,
    theme_name: themeData?.theme?.name ?? null,
    theme_storage_uri: themeData?.theme?.storage_uri ?? null,
    schema_count: schemaItems ? schemaItems.length : null,
    api_status:
      health.ok &&
      typeof health.data === "object" &&
      health.data !== null &&
      "status" in health.data
        ? String((health.data as { status: unknown }).status)
        : health.ok
          ? "ok"
          : "unreachable",
  };
}
