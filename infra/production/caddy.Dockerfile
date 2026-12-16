# Caddy с DNS Cloudflare (сертификат на все поддомены) и лимитом запросов.
FROM caddy:2-builder-alpine AS build
RUN xcaddy build \
    --with github.com/caddy-dns/cloudflare \
    --with github.com/mholt/caddy-ratelimit

FROM caddy:2-alpine
COPY --from=build /usr/bin/caddy /usr/bin/caddy
COPY infra/production/caddy /etc/caddy
