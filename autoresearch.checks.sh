#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"

# 正确性闸门：类型检查（失败输出末尾即可）
pnpm typecheck 2>&1 | tail -8
