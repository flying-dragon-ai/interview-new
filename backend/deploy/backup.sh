#!/usr/bin/env bash
# PostgreSQL 逻辑备份（pg_dump 自定义格式，可并行恢复）。
# 用法：sudo bash backup.sh [输出目录]
# 建议 cron：0 3 * * * /opt/interview/backup.sh /var/backups/interview
set -euo pipefail
OUT_DIR="${1:-/var/backups/interview}"
ENV_FILE="${APP_ENV:-/opt/interview/app.env}"
[[ -f "$ENV_FILE" ]] && { set -a; source "$ENV_FILE"; set +a; }
: "${DATABASE_URL:?DATABASE_URL 未配置}"

mkdir -p "$OUT_DIR"
STAMP="$(date +%Y%m%d-%H%M%S)"
FILE="$OUT_DIR/interview-$STAMP.dump"
pg_dump --format=custom --no-owner --no-privileges --file="$FILE" "$DATABASE_URL"
gzip -f "$FILE"
echo "[backup] $FILE.gz ($(du -h "$FILE.gz" | cut -f1))"

# 保留最近 14 份
ls -1t "$OUT_DIR"/interview-*.dump.gz 2>/dev/null | tail -n +15 | xargs -r rm -f
