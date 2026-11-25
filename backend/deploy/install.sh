#!/usr/bin/env bash
# 一次性安装：用户/目录/二进制/systemd 单元/Litestream 配置骨架。
# 用法：sudo bash install.sh <interview-server 二进制路径>
set -euo pipefail
BIN="${1:?用法: sudo bash install.sh <interview-server 路径>}"
HERE="$(cd "$(dirname "$0")" && pwd)"

id interview >/dev/null 2>&1 || useradd --system --home /opt/interview --shell /usr/sbin/nologin interview
mkdir -p /opt/interview/data
install -m 0755 "$BIN" /opt/interview/interview-server
[[ -f /opt/interview/app.env ]] || { printf 'LISTEN_ADDR=:3000\nINTERVIEW_DB_PATH=/opt/interview/data/interview.db\n' > /opt/interview/app.env; chmod 600 /opt/interview/app.env; }
install -m 0644 "$HERE/litestream.yml" /opt/interview/litestream.yml
[[ -f /opt/interview/litestream.env ]] || { install -m 0600 "$HERE/litestream.env.example" /opt/interview/litestream.env; }
install -m 0644 "$HERE/systemd/interview.service" /etc/systemd/system/interview.service
install -m 0644 "$HERE/systemd/litestream.service" /etc/systemd/system/litestream.service
install -m 0755 "$HERE/restore.sh" /opt/interview/restore.sh
chown -R interview:interview /opt/interview

# Litestream 二进制（若缺失）
if ! command -v litestream >/dev/null 2>&1; then
  echo "[install] 安装 litestream v0.3.13"
  curl -fsSL -o /tmp/litestream.deb https://github.com/benbjohnson/litestream/releases/download/v0.3.13/litestream-v0.3.13-linux-amd64.deb
  dpkg -i /tmp/litestream.deb
fi

systemctl daemon-reload
systemctl enable --now interview.service
echo "[install] interview 已启动。填好 /opt/interview/litestream.yml 的 R2 端点与 litestream.env 凭据后："
echo "  systemctl enable --now litestream.service"
