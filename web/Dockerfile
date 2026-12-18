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

# ─── Runtime stage ─────────────────────────────────────────────────────────
FROM caddy:2-alpine

# The base tag trails Alpine's security fixes until it is rebuilt, so each
# build upgrades the packages it carries to the fixes Alpine has published.
# An account of its own rather than root. The caddy binary carries
# cap_net_bind_service, so it still binds :80.
RUN apk upgrade --no-cache \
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
