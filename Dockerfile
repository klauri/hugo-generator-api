# Hugo Generator API (Compose stack)
FROM golang:1.22-alpine AS build
WORKDIR /src
RUN apk add --no-cache git ca-certificates
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 go build -o /out/server ./cmd/server

FROM alpine:3.20
ARG HUGO_VERSION=0.139.4
ARG TARGETARCH
RUN apk add --no-cache ca-certificates wget tzdata \
  && case "${TARGETARCH}" in \
       amd64) HUGO_ARCH=amd64 ;; \
       arm64) HUGO_ARCH=arm64 ;; \
       *) HUGO_ARCH=amd64 ;; \
     esac \
  && wget -qO /tmp/hugo.tar.gz \
       "https://github.com/gohugoio/hugo/releases/download/v${HUGO_VERSION}/hugo_${HUGO_VERSION}_linux-${HUGO_ARCH}.tar.gz" \
  && tar -xzf /tmp/hugo.tar.gz -C /usr/local/bin hugo \
  && rm /tmp/hugo.tar.gz \
  && hugo version

WORKDIR /app
COPY --from=build /out/server /app/server
COPY schemas /app/schemas
COPY deploy/compose-site /app/default-site
COPY deploy/api-entrypoint.sh /app/entrypoint.sh
RUN chmod +x /app/server /app/entrypoint.sh \
  && mkdir -p /data/site /data/db /data/themes /data/preview

ENV HUGO_GEN_ADDR=:8080 \
    HUGO_SITE_ROOT=/data/site \
    HUGO_GEN_DB=/data/db/hugo-schemas.db \
    HUGO_GEN_SCHEMAS_DIR=/app/schemas \
    HUGO_GEN_THEMES_DIR=/data/themes \
    HUGO_BINARY=hugo \
    PUBLISH_URL=http://publisher:8090 \
    PREVIEW_DIR=/data/preview \
    PREVIEW_URL=http://localhost:8081

EXPOSE 8080
VOLUME ["/data/site", "/data/db", "/data/themes", "/data/preview"]

ENTRYPOINT ["/app/entrypoint.sh"]
CMD ["/app/server"]
