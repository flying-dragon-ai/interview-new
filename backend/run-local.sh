#!/usr/bin/env bash
# 本地起服务（WSL 内运行，Windows 浏览器经 localhost 访问）。
# 用法：DATABASE_URL=... bash backend/run-local.sh [端口]
set -euo pipefail
PORT="${1:-3000}"
HERE="$(cd "$(dirname "$0")" && pwd)"
DATA="${INTERVIEW_DATA_DIR:-/tmp/interview-local}"
mkdir -p "$DATA"
cd "$HERE"
# 默认指向独立的本地库 interview_local，不是 interview_test ——
# dbtest 会对测试库里的 schema 做 DROP CASCADE，本地跑服务绝不能连它。
: "${DATABASE_URL:=postgres://interview:interview@127.0.0.1:5432/interview_local?sslmode=disable}"
if [[ ! -x ./interview-server ]]; then
  echo "[run] 二进制缺失，先构建"
  SKIP_WEB=1 bash ./build.sh
fi
if [[ -f "$DATA/server.pid" ]] && kill -0 "$(cat "$DATA/server.pid")" 2>/dev/null; then
  echo "[run] 已在运行 pid=$(cat "$DATA/server.pid")"
  exit 0
fi
DATABASE_URL="$DATABASE_URL" LISTEN_ADDR="0.0.0.0:$PORT" \
  setsid nohup ./interview-server > "$DATA/server.log" 2>&1 &
echo $! > "$DATA/server.pid"
sleep 2
echo "[run] pid=$(cat "$DATA/server.pid") 日志=$DATA/server.log"
curl -fsS "http://127.0.0.1:$PORT/healthz" && echo
