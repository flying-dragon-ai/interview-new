#!/usr/bin/env bash
# WSL 侧 Go 工具链包装：在 Windows 宿主上通过
#   wsl.exe -d Ubuntu-24.04 -- bash /mnt/d/codingProjects/GITHUB/interview-new-go/backend/dev-go.sh <go 子命令...>
# 调用 Linux Go（CGO + musl 静态构建）。
set -euo pipefail
export PATH=/usr/local/go/bin:$PATH
export GOPROXY=${GOPROXY:-https://goproxy.cn,direct}
export CGO_ENABLED=1
cd "$(dirname "$0")"
exec go "$@"