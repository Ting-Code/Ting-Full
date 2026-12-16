# 多阶段：前端 + Go 静态二进制 → distroless，体积小、无 shell。
FROM node:22-alpine AS web
WORKDIR /web
COPY web/package.json web/pnpm-workspace.yaml web/pnpm-lock.yaml ./
COPY web/apps/admin/package.json apps/admin/
COPY web/packages/shared/package.json packages/shared/
RUN corepack enable && pnpm install --frozen-lockfile
COPY web/ .
RUN pnpm --filter @app/admin build

FROM golang:1.24-alpine AS build
WORKDIR /src
ENV CGO_ENABLED=0 GOPROXY=https://goproxy.cn,direct
COPY server-go/go.mod server-go/go.sum ./
RUN go mod download
COPY server-go/ .
RUN go build -trimpath -ldflags="-s -w" -o /out/ting-server ./cmd/server

FROM gcr.io/distroless/static-debian12:nonroot
WORKDIR /app
COPY --from=build /out/ting-server /app/ting-server
COPY --from=web /web/apps/admin/dist /app/static
ENV HTTP_ADDR=:8080 \
    STATIC_DIR=/app/static \
    GOMEMLIMIT=128MiB \
    COOKIE_SECURE=false
EXPOSE 8080
USER nonroot:nonroot
HEALTHCHECK --interval=15s --timeout=3s --start-period=10s --retries=3 \
  CMD ["/app/ting-server", "-healthcheck"]
ENTRYPOINT ["/app/ting-server"]