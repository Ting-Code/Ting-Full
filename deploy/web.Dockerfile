# syntax=docker/dockerfile:1
# 前端打包后由 Nginx 托管，/api 反向代理到网关。构建上下文是仓库根目录。

FROM node:22-alpine AS build
WORKDIR /src
RUN corepack enable
COPY web/ .
RUN --mount=type=cache,target=/root/.local/share/pnpm/store \
    pnpm install --frozen-lockfile && pnpm --filter @app/admin build

FROM nginx:1.27-alpine
COPY deploy/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /src/apps/admin/dist /usr/share/nginx/html
