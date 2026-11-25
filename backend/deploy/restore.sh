#!/usr/bin/env bash
# 一键恢复：从 pg_dump 备份还原到 DATABASE_URL 指向的库。
# 用法：sudo bash restore.sh <备份文件.dump.gz>
# 注意：会先停服务，恢复后自动拉起。
set -euo pipefail
FILE="${1:?用法: sudo bash restore.sh <备份文件.dump.gz>}"
ENV_FILE="${APP_ENV:-/opt/interview/app.env}"
[[ -f "$ENV_FILE" ]] && { set -a; source "$ENV_FILE"; set +a; }
: "${DATABASE_URL:?DATABASE_URL 未配置}"

echo "[restore] 停止 interview 服务"
systemctl stop interview.service 2>/dev/null || true

TMP="$(mktemp -d)"
trap 'rm -rf "$TMP"' EXIT
case "$FILE" in
  *.gz) gunzip -c "$FILE" > "$TMP/restore.dump" ;;
  *)    cp "$FILE" "$TMP/restore.dump" ;;
esac

echo "[restore] pg_restore --clean --if-exists → $DATABASE_URL"
pg_restore --clean --if-exists --no-owner --no-privileges \
  --dbname="$DATABASE_URL" "$TMP/restore.dump" || true

echo "[restore] 拉起服务"
systemctl start interview.service
sleep 2
curl -fsS http://127.0.0.1:3000/healthz || echo "[restore] 健康检查失败，请 journalctl -u interview -n 100"
