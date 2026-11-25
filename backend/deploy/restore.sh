#!/usr/bin/env bash
# 一键恢复：从 Cloudflare R2 拉回最新 SQLite 副本并拉起服务。
# 用法：sudo bash restore.sh [目标路径]
# 前置：/opt/interview/litestream.yml 与 litestream.env 已就位。
set -euo pipefail

TARGET="${1:-/opt/interview/data/interview.db}"
CONFIG="${LITESTREAM_CONFIG:-/opt/interview/litestream.yml}"
ENV_FILE="${LITESTREAM_ENV:-/opt/interview/litestream.env}"

if [[ -f "$ENV_FILE" ]]; then
  set -a; source "$ENV_FILE"; set +a
fi

echo "[restore] 停止 interview 服务（避免写冲突）"
systemctl stop interview.service 2>/dev/null || true
systemctl stop litestream.service 2>/dev/null || true

if [[ -f "$TARGET" ]]; then
  backup="${TARGET}.pre-restore.$(date +%Y%m%d%H%M%S)"
  echo "[restore] 现有库备份到 $backup"
  mv "$TARGET" "$backup"
  for suffix in -wal -shm; do
    [[ -f "${TARGET}${suffix}" ]] && mv "${TARGET}${suffix}" "${backup}${suffix}"
  done
fi

mkdir -p "$(dirname "$TARGET")"
echo "[restore] 从 R2 恢复最新副本 → $TARGET"
litestream restore -config "$CONFIG" -if-replica-exists -o "$TARGET" \
  "$(grep -o 's3://[^ ]*' "$CONFIG" | head -1)"

chown interview:interview "$TARGET" 2>/dev/null || true
chmod 600 "$TARGET"

echo "[restore] 拉起服务"
systemctl start interview.service
systemctl start litestream.service
echo "[restore] 完成。健康检查："
sleep 2
curl -fsS http://127.0.0.1:3000/healthz || echo "[restore] 健康检查失败，请 journalctl -u interview -n 100"
