#!/usr/bin/env bash
# WSL 侧 Go 工具链包装：在 Windows 宿主上通过
#   wsl.exe -d Ubuntu-24.04 -- bash /mnt/d/codingProjects/GITHUB/interview-new-go/backend/dev-go.sh <go 子命令...>
# 调用 Linux Go。pgx 是纯 Go 驱动，CGO_ENABLED=0 即可静态链接（与 build.sh 一致）。
set -euo pipefail
export PATH=/usr/local/go/bin:$PATH
export GOPROXY=${GOPROXY:-https://goproxy.cn,direct}
export CGO_ENABLED=0
cd "$(dirname "$0")"
exec go "$@"