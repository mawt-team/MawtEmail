# MawtEmail 多阶段构建
# 阶段 1:构建前端(React + Vite)
FROM node:22-alpine AS frontend
WORKDIR /build/web
COPY web/package.json web/package-lock.json ./
RUN npm ci --no-audit --no-fund --registry=https://registry.npmmirror.com
COPY web/ ./
RUN npm run build

# 阶段 1.5:构建管理端前端(admin/,go:embed 需要 internal/web/admindist)
FROM node:22-alpine AS adminfrontend
WORKDIR /build/admin
COPY admin/package.json admin/package-lock.json ./
RUN npm ci --no-audit --no-fund --registry=https://registry.npmmirror.com
COPY admin/ ./
RUN npm run build

# 阶段 2:编译 Go 二进制(内嵌前端产物)
FROM golang:1.26-alpine AS backend
WORKDIR /build
COPY go.mod go.sum ./
RUN go mod download
COPY cmd/ ./cmd/
COPY internal/ ./internal/
COPY migrations/ ./migrations/
COPY --from=frontend /build/web/dist ./internal/web/dist
COPY --from=adminfrontend /build/admin/dist ./internal/web/admindist
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/mawtemail ./cmd/mawtemail && \
    CGO_ENABLED=0 GOOS=linux go build -ldflags="-s -w" -o /out/mawtctl ./cmd/mawtctl

# 阶段 3:运行时(最小化 alpine)
FROM alpine:3.21
RUN apk add --no-cache ca-certificates tzdata libcap && \
    adduser -D -u 10001 mawt
WORKDIR /app
COPY --from=backend /out/mawtemail /usr/local/bin/mawtemail
COPY --from=backend /out/mawtctl /usr/local/bin/mawtctl
COPY config.docker.yaml ./config.yaml
COPY --from=backend /build/migrations ./migrations
# 非 root 用户绑定 25/465/587 特权端口:给二进制设置文件能力 cap_net_bind_service
RUN setcap cap_net_bind_service=+ep /usr/local/bin/mawtemail && \
    mkdir -p /app/data/maildir /app/keys /app/logs && chown -R mawt:mawt /app
USER mawt
EXPOSE 25 465 587 993 52100 52101 52102
HEALTHCHECK --interval=30s --timeout=5s --start-period=15s \
  CMD wget -qO- http://127.0.0.1:52101/health || exit 1
ENTRYPOINT ["mawtemail", "-config", "config.yaml"]
