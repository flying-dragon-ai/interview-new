#!/usr/bin/env bash
# 一次性安装：用户/目录/二进制/systemd 单元/备份脚本。
# 用法：sudo bash install.sh <interview-server 二进制路径>
set -euo pipefail
BIN="${1:?用法: sudo bash install.sh <interview-server 路径>}"
HERE="$(cd "$(dirname "$0")" && pwd)"

id interview >/dev/null 2>&1 || useradd --system --home /opt/interview --shell /usr/sbin/nologin interview
mkdir -p /opt/interview /var/backups/interview
install -m 0755 "$BIN" /opt/interview/interview-server
if [[ ! -f /opt/interview/app.env ]]; then
  cat > /opt/interview/app.env <<'ENVEOF'
LISTEN_ADDR=:3000
DATABASE_URL=postgresql://user:pass@127.0.0.1:5432/interview_db?sslmode=disable
READ_POOL_SIZE=6
ENVEOF
  chmod 600 /opt/interview/app.env
fi
install -m 0644 "$HERE/systemd/interview.service" /etc/systemd/system/interview.service
install -m 0755 "$HERE/backup.sh" /opt/interview/backup.sh
install -m 0755 "$HERE/restore.sh" /opt/interview/restore.sh
chown -R interview:interview /opt/interview /var/backups/interview

systemctl daemon-reload
systemctl enable --now interview.service
echo "[install] interview 已启动。"
echo "  配置：/opt/interview/app.env（DATABASE_URL 必填）"
echo "  备份：/opt/interview/backup.sh（建议加 cron）"
echo "  恢复：/opt/interview/restore.sh <备份文件>"
