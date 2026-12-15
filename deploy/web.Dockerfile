# syntax=docker/dockerfile:1
# 前端打包后由 Nginx 托管，/api 反向代理到网关。构建上下文是仓库根目录。
# 国内构建示例：
#   docker build -f deploy/web.Dockerfile \
#     --build-arg NPM_REGISTRY=https://registry.npmmirror.com .

FROM node:22-alpine AS build
ARG NPM_REGISTRY=
WORKDIR /src
RUN corepack enable
COPY web/ .
RUN if [ -n "$NPM_REGISTRY" ]; then \
      echo "registry=$NPM_REGISTRY" > .npmrc; \
    fi
RUN --mount=type=cache,target=/root/.local/share/pnpm/store \
    pnpm install --frozen-lockfile && pnpm --filter @app/admin build

FROM nginx:1.27-alpine
COPY deploy/nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build /src/apps/admin/dist /usr/share/nginx/html