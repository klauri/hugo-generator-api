# Hugo Generator API — R2 publisher (G4 / T4.2–T4.3)
# Syncs a mounted Hugo public/ directory to Cloudflare R2 via rclone.
# PUBLISH_MODE=sync → one-shot; PUBLISH_MODE=http → on-request HTTP server.
FROM golang:1.22-alpine AS build
WORKDIR /src
COPY go.mod ./
COPY *.go ./
RUN CGO_ENABLED=0 go build -o /out/publisher .

FROM rclone/rclone:1.68

USER root
WORKDIR /app
COPY sync.sh entrypoint.sh /app/
COPY --from=build /out/publisher /app/publisher
RUN chmod +x /app/sync.sh /app/entrypoint.sh /app/publisher \
  && mkdir -p /data/site/public

# Default mount point for Hugo build output (override with PUBLISH_SOURCE_PATH).
ENV PUBLISH_SOURCE_PATH=/data/site/public \
    PUBLISH_SYNC_MODE=replace \
    PUBLISH_MODE=sync \
    PUBLISH_LISTEN=:8090 \
    R2_REGION=auto

EXPOSE 8090
# Do not declare VOLUME on /data/site/public — it creates an anonymous volume that
# shadows the shared site mount from Compose and makes publish see an empty tree.

ENTRYPOINT ["/app/entrypoint.sh"]
