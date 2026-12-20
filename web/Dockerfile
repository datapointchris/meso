# Frontend image — Caddy serving the built Vite SPA + reverse-proxying /api.
# The stack's entry point: the edge proxy forwards traffic here.

# ─── Build stage ───────────────────────────────────────────────────────────
# Node major must match local (npm lockfile formats diverge across majors).
FROM node:24-alpine AS builder
WORKDIR /app

COPY package*.json ./
RUN npm ci

COPY . .
RUN npm run build

# ─── Caddy stage ───────────────────────────────────────────────────────────
# Caddy compiled from its release's source. A released Caddy binary keeps the
# Go and the modules it was built with until upstream's next release, so an
# advisory against either stays in the image for as long as upstream waits.
# This stage builds that release with the Go the API image uses, and raises
# the modules named in go get to their patched versions.
FROM golang:1.26.12-alpine AS caddy-builder
WORKDIR /caddy
RUN printf '%s\n' \
      'package main' \
      'import (' \
      '    caddycmd "github.com/caddyserver/caddy/v2/cmd"' \
      '    _ "github.com/caddyserver/caddy/v2/modules/standard"' \
      ')' \
      'func main() { caddycmd.Main() }' > main.go \
 && go mod init caddy \
 && go get github.com/caddyserver/caddy/v2@v2.11.9 \
      golang.org/x/net@v0.64.0 \
      github.com/klauspost/compress@v1.20.2 \
 && go mod tidy \
 && CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o /caddy/caddy .

# ─── Runtime stage ─────────────────────────────────────────────────────────
FROM caddy:2.11-alpine

COPY --from=caddy-builder /caddy/caddy /usr/bin/caddy

# The base tag trails Alpine's security fixes until it is rebuilt, so each
# build upgrades the packages it carries to the fixes Alpine has published.
# An account of its own rather than root. A copied binary carries no file
# capability, so setcap gives it cap_net_bind_service, as the caddy image does
# its own, and the server still binds :80.
RUN apk upgrade --no-cache \
 && setcap cap_net_bind_service=+ep /usr/bin/caddy \
 && addgroup -S -g 10037 meso-web \
 && adduser -S -D -H -u 10037 -G meso-web -s /sbin/nologin meso-web \
 && chown -R meso-web:meso-web /data /config

COPY --from=builder /app/dist /srv/dist
COPY Caddyfile.docker /etc/caddy/Caddyfile

USER 10037:10037
EXPOSE 80

HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 \
    CMD ["/bin/sh", "-c", "wget -qO- http://localhost/health || exit 1"]

# Caddy's default CMD invokes /etc/caddy/Caddyfile; nothing to override.
