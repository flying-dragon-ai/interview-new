#!/usr/bin/env bash
set -euo pipefail
DATA="${INTERVIEW_DATA_DIR:-/tmp/interview-local}"
if [[ -f "$DATA/server.pid" ]]; then
  PID="$(cat "$DATA/server.pid")"
  kill -TERM "$PID" 2>/dev/null || true
  for _ in $(seq 1 30); do kill -0 "$PID" 2>/dev/null || break; sleep 0.2; done
  rm -f "$DATA/server.pid"
  echo "[stop] 已停止（优雅退出，组提交已排空）"
else
  echo "[stop] 没有 pid 文件"
fi
