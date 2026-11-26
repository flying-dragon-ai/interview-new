# syntax=docker/dockerfile:1.7
#
# interview-server 生产镜像：前端 Vite 产物 + 原生 Go 单二进制。
#
# 构建（上下文必须是仓库根，前端构建需要 src/ 与 pnpm 工作区）：
#   docker build -f backend/Dockerfile -t interview-server .
#
# 运行：
#   docker run --env-file app.env -p 3000:3000 -v interview-data:/data interview-server
#
# 为什么分三段：node 与 go 工具链都只在构建期需要，最终镜像只留一个静态二进制
# （CGO_ENABLED=0，pgx 纯 Go，无 libc 依赖）。

# ---------- 前端产物 ----------
FROM node:24-bookworm-slim AS web
RUN npm install -g pnpm@10.28.0
WORKDIR /app
COPY package.json pnpm-lock.yaml pnpm-workspace.yaml ./
RUN pnpm install --frozen-lockfile
COPY . .
# 走 scripts/build.mjs：它会用 4096MB 堆重拉 node（默认堆 ~2.2GB，vite minify 会 OOM）。
# 跳过 check-functions：那是 Vercel 专属的 12 函数上限，容器部署没有这个约束。
RUN node scripts/check-secrets.mjs && node scripts/build.mjs

# ---------- Go 二进制 ----------
FROM golang:1.26-bookworm AS build
ARG GOPROXY=https://goproxy.cn,direct
ENV GOPROXY=${GOPROXY} \
    CGO_ENABLED=0 \
    GOOS=linux \
    GOARCH=amd64
WORKDIR /src/backend
# 先只拷依赖清单，让 go mod download 单独成层，改代码不重下模块。
COPY backend/go.mod backend/go.sum ./
RUN go mod download
COPY backend/ ./
# 前端产物覆盖占位 dist：build.sh 里同样的动作，这里手工做一遍。
RUN rm -rf internal/webui/dist && mkdir -p internal/webui/dist
COPY --from=web /app/dist/ ./internal/webui/dist/
RUN go build -trimpath -ldflags '-s -w' -o /out/interview-server ./cmd/server

# ---------- 运行时 ----------
FROM debian:bookworm-slim AS runtime
ENV TZ=Asia/Shanghai \
    LISTEN_ADDR=:3000 \
    RUNTIME_CONFIG_FILE=/data/.runtime-config.json
WORKDIR /data

# ca-certificates：LLM / StepFun / 支付宝网关全是 HTTPS。
# tzdata：报告时间戳与支付宝对账都按 Asia/Shanghai。
# curl：容器 healthcheck 用（compose 与 ECS 部署脚本都打 /healthz）。
RUN apt-get update \
 && apt-get install -y --no-install-recommends ca-certificates tzdata curl \
 && rm -rf /var/lib/apt/lists/* \
 && useradd --system --uid 10001 --home /data --shell /usr/sbin/nologin interview \
 && mkdir -p /data \
 && chown -R interview:interview /data

COPY --from=build /out/interview-server /usr/local/bin/interview-server

USER interview
EXPOSE 3000

# healthz 现在会真探数据库：数据库掉线时返回 503，容器随之 unhealthy。
HEALTHCHECK --interval=30s --timeout=5s --start-period=20s --retries=3 \
  CMD curl -fsS http://127.0.0.1:3000/healthz || exit 1

ENTRYPOINT ["/usr/local/bin/interview-server"]
