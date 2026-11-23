#!/usr/bin/env node
/**
 * 生产构建入口（带堆上限保护）
 *
 * 为什么需要这一层：Node 24 的老生代上限是**按可用内存自动算**的，本机 / GitHub runner /
 * 构建容器分别只给到 ~2.2GB。这个项目打出来的 chunk 有 2.1–2.4MB（Para 钱包 + 主包），
 * minify 阶段峰值超过默认上限，于是：
 *
 *   FATAL ERROR: Ineffective mark-compacts near heap limit
 *   Allocation failed - JavaScript heap out of memory   (exit 134)
 *
 * CI 的「生产构建」和 ECS 镜像的 Build & Push 都是死在这一步。实测 4096MB 足够。
 * 这里显式重拉一个带 `--max-old-space-size` 的 node，让 `pnpm run build` / Dockerfile /
 * 任何 CI 调用点都不再依赖调用者记得加 flag。
 *
 * 用法：
 *   node scripts/build.mjs            # 默认 4096MB
 *   VITE_BUILD_HEAP_MB=6144 node scripts/build.mjs
 */
import { spawnSync } from 'node:child_process';
import { existsSync } from 'node:fs';
import path from 'node:path';

const ROOT = path.resolve(import.meta.dirname, '..');
const SELF = path.join(import.meta.dirname, 'build.mjs');
const WANT_MB = Number(process.env.VITE_BUILD_HEAP_MB ?? '') || 4096;

const matched = /--max-old-space-size=(\d+)/.exec(process.env.NODE_OPTIONS ?? '');
const currentMb = matched ? Number(matched[1]) : 0;

if (currentMb < WANT_MB) {
  const stripped = (process.env.NODE_OPTIONS ?? '').replace(/--max-old-space-size=\d+/g, '').trim();
  const nodeOptions = `${stripped} --max-old-space-size=${WANT_MB}`.trim();
  console.log(`[build] 堆上限 ${currentMb > 0 ? `${currentMb}MB` : '默认'} → ${WANT_MB}MB（重新拉起 node）`);
  const child = spawnSync(process.execPath, [SELF], {
    cwd: ROOT,
    stdio: 'inherit',
    env: { ...process.env, NODE_OPTIONS: nodeOptions },
  });
  if (child.error) {
    console.error('[build] 拉起构建进程失败:', child.error.message);
    process.exit(1);
  }
  process.exit(child.status ?? 1);
}

const viteBin = path.join(ROOT, 'node_modules', 'vite', 'bin', 'vite.js');
if (!existsSync(viteBin)) {
  console.error(`[build] 找不到 ${viteBin}，先执行 pnpm install`);
  process.exit(1);
}

const child = spawnSync(process.execPath, [viteBin, 'build', ...process.argv.slice(2)], {
  cwd: ROOT,
  stdio: 'inherit',
});
if (child.error) {
  console.error('[build] vite 启动失败:', child.error.message);
  process.exit(1);
}
process.exit(child.status ?? 1);
