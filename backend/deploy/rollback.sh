#!/usr/bin/env bash
# 回滚 0001_init：删掉全部业务表与迁移记账表。
#
# 用法：
#   DATABASE_URL=postgres://... bash backend/deploy/rollback.sh --yes
#
# 破坏性操作：会删掉全部会话/转写/报告/订单数据。必须显式带 --yes。
set -euo pipefail

if [[ "${1:-}" != "--yes" ]]; then
  cat >&2 <<'EOF'
拒绝执行：这是破坏性操作，会删掉全部业务数据。

确认要回滚时加 --yes：
  DATABASE_URL=postgres://... bash backend/deploy/rollback.sh --yes

回滚前请先备份：
  bash backend/deploy/backup.sh /var/backups/interview
EOF
  exit 2
fi

: "${DATABASE_URL:?DATABASE_URL 未设置}"

HERE="$(cd "$(dirname "$0")" && pwd)"
SQL="$HERE/../internal/db/migrations/0001_init.down.sql"
[[ -f "$SQL" ]] || { echo "找不到回滚脚本: $SQL" >&2; exit 1; }

echo "[rollback] 目标库：$(printf '%s' "$DATABASE_URL" | sed -E 's#://[^@]*@#://***@#')"
echo "[rollback] 执行 $SQL"
psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f "$SQL"
echo "[rollback] 完成。下次启动 interview-server 会重新跑 0001_init。"
