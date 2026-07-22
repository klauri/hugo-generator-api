#!/bin/sh
# Seed a minimal Hugo site into the site volume on first start.
set -eu

SITE_ROOT="${HUGO_SITE_ROOT:-/data/site}"
mkdir -p "$SITE_ROOT" "${HUGO_GEN_THEMES_DIR:-/data/themes}" "$(dirname "${HUGO_GEN_DB:-/data/db/hugo-schemas.db}")" "${PREVIEW_DIR:-/data/preview}"

if [ ! -f "$SITE_ROOT/hugo.toml" ] && [ ! -f "$SITE_ROOT/config.toml" ] && [ ! -f "$SITE_ROOT/config.yaml" ]; then
  echo "[api] seeding default Hugo site into $SITE_ROOT"
  cp -a /app/default-site/. "$SITE_ROOT/"
fi

mkdir -p "$SITE_ROOT/content" "$SITE_ROOT/public" "$SITE_ROOT/themes"

exec "$@"
