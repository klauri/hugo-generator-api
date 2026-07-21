#!/bin/sh
# Default entrypoint: one-shot sync (T4.2) or HTTP server (T4.3).
# Loads Docker Compose file secrets from R2_*_FILE when set (T4.4).
# Extra args (e.g. healthcheck) are exec'd directly so Compose healthchecks work.
set -eu

load_secret_file() {
  # $1 = env var name (e.g. R2_ACCESS_KEY_ID)
  var="$1"
  eval "file=\${${var}_FILE:-}"
  if [ -n "${file}" ] && [ -f "${file}" ]; then
    # shellcheck disable=SC2154
    val=$(cat "${file}")
    export "${var}=${val}"
  fi
}

load_secret_file R2_ACCESS_KEY_ID
load_secret_file R2_SECRET_ACCESS_KEY
load_secret_file R2_ACCOUNT_ID
load_secret_file R2_BUCKET

if [ "$#" -gt 0 ]; then
  exec "$@"
fi

MODE="${PUBLISH_MODE:-sync}"

case "$MODE" in
  sync|once|"")
    exec /app/sync.sh
    ;;
  http)
    exec /app/publisher
    ;;
  *)
    echo "[publisher] unknown PUBLISH_MODE=$MODE (use sync or http)" >&2
    exit 1
    ;;
esac
