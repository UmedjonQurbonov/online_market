# Go API и миграции. Собирается из корня репозитория.
FROM golang:1.26-alpine AS build
WORKDIR /src/services/api
ENV CGO_ENABLED=0
COPY services/api/go.mod services/api/go.sum ./
RUN --mount=type=cache,target=/go/pkg/mod go mod download
COPY services/api .
RUN --mount=type=cache,target=/go/pkg/mod --mount=type=cache,target=/root/.cache/go-build \
    go build -trimpath -ldflags="-s -w" -tags nodynamic -o /out/ ./cmd/...

FROM alpine:3.23
RUN adduser -D -H -u 10001 app && install -d -o app -g app /data/files
# Корневые сертификаты для запросов к SMS, хранилищу и Sentry.
COPY --from=build /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
COPY --from=build /out/ /usr/local/bin/
COPY db/migrations /migrations
USER app
CMD ["api"]
