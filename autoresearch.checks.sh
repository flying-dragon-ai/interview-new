#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"

# 正确性闸门：类型检查（失败输出末尾即可）
pnpm typecheck 2>&1 | tail -8

# Go 后端闸门（backend/）。与前端指标（node --test）分开计量：
# 前端 pass 数不含 Go 测试，所以这里只做「不许红」的硬门禁。
# 需要 Go 工具链 + 可达的 PostgreSQL；缺任一则跳过并明确说明，不静默通过。
if command -v go >/dev/null 2>&1 || [ -x /usr/local/go/bin/go ]; then
  export PATH=/usr/local/go/bin:$PATH
  echo "--- go vet ---"
  (cd backend && go vet ./... 2>&1 | tail -8)

  echo "--- go build ---"
  (cd backend && go build ./... 2>&1 | tail -8)

  echo "--- go test ---"
  # 连不上 PG 时 dbtest 会自动 skip 相关用例；这里只要求不出现 FAIL。
  (cd backend && go test ./... 2>&1 | tail -25)
else
  echo "--- go: 工具链缺失，跳过 Go 闸门（backend/ 未验证）---"
fi
