#!/bin/bash
set -euo pipefail
cd "$(dirname "$0")"

# 基准：完整测试套件（TAP 输出，机器可读）
out=$(node --test --test-reporter tap tests/*.test.ts 2>&1 || true)

pass=$(printf '%s\n' "$out" | rg -o '^# pass [0-9]+' | head -1 | rg -o '[0-9]+' || true)
fail=$(printf '%s\n' "$out" | rg -o '^# fail [0-9]+' | head -1 | rg -o '[0-9]+' || true)
dur=$(printf '%s\n' "$out" | rg -o '^# duration_ms [0-9.]+' | head -1 | rg -o '[0-9.]+' || true)

echo "METRIC pass=${pass:-0}"
echo "METRIC fail=${fail:-0}"
echo "METRIC duration_ms=${dur:-0}"

if [ "${fail:-1}" -gt 0 ]; then
  echo "BENCH_FAILED: $fail failing tests"
  printf '%s\n' "$out" | rg '^not ok' | head -25 || true
  exit 1
fi
