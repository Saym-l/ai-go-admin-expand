# ---------- 前端构建 ----------
FROM node:24-alpine AS web-builder
WORKDIR /build
RUN npm i -g pnpm@12
COPY web/package.json web/pnpm-lock.yaml web/pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY web/ ./
RUN pnpm build

# ---------- 后端构建 ----------
FROM golang:1.27-alpine AS app-builder
WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY embed.go ./
COPY cmd ./cmd
COPY internal ./internal
COPY pkg ./pkg
COPY config ./config
COPY asset ./asset
COPY static/images ./static/images
RUN CGO_ENABLED=0 go build -ldflags="-s -w" -o /out/aigo ./cmd

# ---------- app 运行时 ----------
FROM alpine:3.21 AS app
WORKDIR /app
RUN apk add --no-cache ca-certificates \
    && adduser -D -u 1000 aigo \
    && mkdir -p /app/static/upload \
    && chown -R aigo:aigo /app
COPY --from=app-builder /out/aigo /app/aigo
USER aigo
ENV GIN_MODE=release
EXPOSE 8080
HEALTHCHECK --interval=30s --timeout=3s --start-period=10s --retries=3 CMD wget -qO- http://127.0.0.1:8080/ping >/dev/null 2>&1 || exit 1
# 首次启动自动应用全部迁移（建表 + 种子数据），随后用 exec 替换 sh 让主进程直接接收 SIGTERM
CMD ["sh", "-c", "./aigo migrate up && exec ./aigo serve"]

# ---------- web 运行时（nginx 服务前端产物 + 反代 API） ----------
FROM nginx:1.31-alpine AS web
COPY --from=web-builder /build/dist /usr/share/nginx/html
COPY deploy/nginx.conf /etc/nginx/conf.d/default.conf
EXPOSE 80
