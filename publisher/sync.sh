#!/bin/sh
# Publish Hugo build output to Cloudflare R2 (G4 / T4.2).
# See docs/PUBLISH.md and publisher/README.md.
set -eu

log() { echo "[publisher] $*"; }
die() { echo "[publisher] ERROR: $*" >&2; exit 1; }

require() {
  eval "val=\${$1:-}"
  [ -n "$val" ] || die "$1 is required"
}

# --- config from env (contract) ---
SOURCE="${PUBLISH_SOURCE_PATH:-/data/site/public}"
SYNC_MODE="${PUBLISH_SYNC_MODE:-replace}"
BUCKET="${R2_BUCKET:-}"
PREFIX="${R2_PREFIX:-}"
ACCOUNT_ID="${R2_ACCOUNT_ID:-}"
ACCESS_KEY="${R2_ACCESS_KEY_ID:-}"
SECRET_KEY="${R2_SECRET_ACCESS_KEY:-}"
ENDPOINT="${R2_ENDPOINT:-}"
REGION="${R2_REGION:-auto}"
DRY_RUN="${PUBLISH_DRY_RUN:-0}"

require R2_BUCKET
require R2_ACCESS_KEY_ID
require R2_SECRET_ACCESS_KEY

case "$SYNC_MODE" in
  replace|mirror) ;;
  *) die "PUBLISH_SYNC_MODE must be replace or mirror (got: $SYNC_MODE)" ;;
esac

if [ ! -d "$SOURCE" ]; then
  die "source path is not a directory: $SOURCE"
fi
# Refuse empty publish source
FILE_COUNT=$(find "$SOURCE" -type f 2>/dev/null | wc -l | tr -d ' ')
if [ "$FILE_COUNT" = "0" ]; then
  die "source path is empty (refusing to publish): $SOURCE"
fi

if [ -z "$ENDPOINT" ]; then
  [ -n "$ACCOUNT_ID" ] || die "R2_ENDPOINT or R2_ACCOUNT_ID is required"
  ENDPOINT="https://${ACCOUNT_ID}.r2.cloudflarestorage.com"
fi

# Normalize prefix: no leading slash; trailing slash when non-empty
PREFIX="${PREFIX#/}"
if [ -n "$PREFIX" ]; then
  case "$PREFIX" in
    */) ;;
    *) PREFIX="${PREFIX}/" ;;
  esac
fi

DEST="r2:${BUCKET}"
if [ -n "$PREFIX" ]; then
  # rclone: remote:bucket/prefix  (no leading slash on prefix)
  DEST="r2:${BUCKET}/${PREFIX}"
fi

log "source=$SOURCE"
log "destination=$DEST"
log "sync_mode=$SYNC_MODE endpoint=$ENDPOINT region=$REGION"

# Configure rclone remote "r2" entirely via environment (no config file).
export RCLONE_CONFIG_R2_TYPE=s3
export RCLONE_CONFIG_R2_PROVIDER=Cloudflare
export RCLONE_CONFIG_R2_ACCESS_KEY_ID="$ACCESS_KEY"
export RCLONE_CONFIG_R2_SECRET_ACCESS_KEY="$SECRET_KEY"
export RCLONE_CONFIG_R2_ENDPOINT="$ENDPOINT"
export RCLONE_CONFIG_R2_REGION="$REGION"
export RCLONE_CONFIG_R2_ACL=private
export RCLONE_CONFIG_R2_NO_CHECK_BUCKET=true

RCLONE_FLAGS="--checksum --fast-list --exclude .DS_Store --exclude Thumbs.db"
if [ "$DRY_RUN" = "1" ] || [ "$DRY_RUN" = "true" ]; then
  RCLONE_FLAGS="$RCLONE_FLAGS --dry-run"
  log "dry-run enabled"
fi

START=$(date +%s)
# replace → copy (no remote deletes); mirror → sync (deletes orphans under prefix)
case "$SYNC_MODE" in
  replace)
    # shellcheck disable=SC2086
    rclone copy "$SOURCE" "$DEST" $RCLONE_FLAGS
    ;;
  mirror)
    # shellcheck disable=SC2086
    rclone sync "$SOURCE" "$DEST" $RCLONE_FLAGS
    ;;
esac
END=$(date +%s)
DUR=$((END - START))

log "status=published sync_mode=$SYNC_MODE duration=${DUR}s"
echo "{\"status\":\"published\",\"sync_mode\":\"$SYNC_MODE\",\"source_path\":\"$SOURCE\",\"bucket\":\"$BUCKET\",\"prefix\":\"$PREFIX\",\"duration\":\"${DUR}s\"}"
