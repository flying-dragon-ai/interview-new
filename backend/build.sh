#!/usr/bin/env bash
# 单二进制静态构建（Linux amd64，musl + CGO，SQLite 编进二进制）。
# 依赖：Go >= 1.26、musl-gcc（Ubuntu: apt install musl-tools）、pnpm（前端）。
# 用法：bash backend/build.sh          # 前端 + 后端
#       SKIP_WEB=1 bash backend/build.sh  # 只构建后端（沿用已拷入的 dist）
set -euo pipefail
export PATH=/usr/local/go/bin:$PATH
export GOPROXY=${GOPROXY:-https://goproxy.cn,direct}
cd "$(dirname "$0")"
ROOT="$(cd .. && pwd)"

if [[ "${SKIP_WEB:-0}" != "1" ]]; then
  echo "[build] 前端：pnpm build"
  (cd "$ROOT" && pnpm build)
  rm -rf internal/webui/dist
  mkdir -p internal/webui/dist
  cp -r "$ROOT/dist/." internal/webui/dist/
fi

echo "[build] 后端：CGO + musl 静态链接"
export CGO_ENABLED=1 GOOS=linux GOARCH=amd64 CC=musl-gcc
go build -trimpath \
  -ldflags '-s -w -extldflags "-static"' \
  -o interview-server ./cmd/server

file interview-server
echo "[build] 产物：backend/interview-server（静态，无外部依赖）"
