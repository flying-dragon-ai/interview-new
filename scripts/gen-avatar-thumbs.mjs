#!/usr/bin/env node
/**
 * scripts/gen-avatar-thumbs.mjs — 生成「选择卡片」用的角色 3D 缩略图
 *
 * 干什么：起一个静态服务器指向 public/，用 headless Chrome 逐个打开
 * public/avatars/3d/thumb.html?id=<角色>，等页面报 window.__ready，
 * 再把 canvas 区域按透明背景截成 PNG，写到 public/avatars/3d/thumbs/<角色>.png。
 *
 * 用法：
 *   node scripts/gen-avatar-thumbs.mjs                 # 全部 13 个角色
 *   node scripts/gen-avatar-thumbs.mjs --id host_01    # 单个角色
 *   node scripts/gen-avatar-thumbs.mjs --force         # 已存在也重拍
 *
 * 依赖：本机 Chrome（CHROME_PATH 可覆盖）+ 仓库里的 ws（CDP 客户端）。WebGL 走 SwiftShader。
 * 产物是提交进仓库的静态资源，卡片直接 <img> 引用，运行时不加载 three。
 */

import { spawn } from 'node:child_process';
import fs from 'node:fs';
import http from 'node:http';
import os from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import WebSocket from 'ws';

const ROOT = path.resolve(path.dirname(fileURLToPath(import.meta.url)), '..');
const PUBLIC = path.join(ROOT, 'public');
const OUT_DIR = path.join(PUBLIC, 'avatars', '3d', 'thumbs');

const ALL_IDS = [
  'visionary_01', 'legend_01', 'master_01', 'pioneer_01', 'investor_01', 'analyst_01',
  'consultant_01', 'brand_01', 'ops_01', 'expert_01', 'hr_01', 'tech_01', 'host_01',
];

const argv = process.argv.slice(2);
const val = (f, d) => {
  const key = f.startsWith('--') ? f : `--${f}`;
  const i = argv.indexOf(key);
  return i >= 0 && argv[i + 1] && !argv[i + 1].startsWith('--') ? argv[i + 1] : d;
};
const ONLY = val('id', null);
const FORCE = argv.includes('--force');
const PORT = Number(val('port', '8776'));
const DEBUG_PORT = Number(val('debug-port', '9334'));
const TIMEOUT_MS = Number(val('timeout', '120000'));

const CHROME_CANDIDATES = [
  process.env.CHROME_PATH,
  'C:/Users/Administrator/AppData/Local/Google/Chrome/Application/chrome.exe',
  'C:/Program Files/Google/Chrome/Application/chrome.exe',
  'C:/Program Files (x86)/Google/Chrome/Application/chrome.exe',
  'C:/Program Files (x86)/Microsoft/Edge/Application/msedge.exe',
].filter(Boolean);

const sleep = (ms) => new Promise((r) => setTimeout(r, ms));

function findChrome() {
  for (const c of CHROME_CANDIDATES) if (fs.existsSync(c)) return c;
  return null;
}

const MIME = {
  '.html': 'text/html; charset=utf-8',
  '.js': 'text/javascript; charset=utf-8',
  '.mjs': 'text/javascript; charset=utf-8',
  '.json': 'application/json; charset=utf-8',
  '.glb': 'model/gltf-binary',
  '.png': 'image/png',
  '.wasm': 'application/wasm',
};

function serve() {
  const srv = http.createServer((req, res) => {
    const rel = decodeURIComponent((req.url || '/').split('?')[0]);
    const file = path.join(PUBLIC, rel);
    if (!file.startsWith(PUBLIC)) {
      res.writeHead(403);
      res.end('forbidden');
      return;
    }
    fs.readFile(file, (err, buf) => {
      if (err) {
        res.writeHead(404);
        res.end('not found');
        return;
      }
      res.writeHead(200, { 'Content-Type': MIME[path.extname(file)] || 'application/octet-stream' });
      res.end(buf);
    });
  });
  return new Promise((resolve) => srv.listen(PORT, '127.0.0.1', () => resolve(srv)));
}

class Cdp {
  constructor(ws) {
    this.ws = ws;
    this.id = 0;
    this.pending = new Map();
    ws.on('message', (raw) => {
      const msg = JSON.parse(raw.toString());
      if (msg.id && this.pending.has(msg.id)) {
        const { resolve, reject } = this.pending.get(msg.id);
        this.pending.delete(msg.id);
        if (msg.error) reject(new Error(`${msg.error.message} (${msg.error.code})`));
        else resolve(msg.result);
      }
    });
  }
  send(method, params = {}) {
    const id = ++this.id;
    return new Promise((resolve, reject) => {
      this.pending.set(id, { resolve, reject });
      this.ws.send(JSON.stringify({ id, method, params }));
      setTimeout(() => {
        if (this.pending.has(id)) {
          this.pending.delete(id);
          reject(new Error(`CDP 超时：${method}`));
        }
      }, TIMEOUT_MS);
    });
  }
}

async function fetchJson(url, tries = 40) {
  for (let i = 0; i < tries; i += 1) {
    try {
      const res = await fetch(url, { signal: AbortSignal.timeout(2000) });
      if (res.ok) return await res.json();
    } catch {
      /* Chrome 还没起来 */
    }
    await sleep(250);
  }
  throw new Error(`拿不到 ${url}`);
}

async function waitReady(cdp) {
  const deadline = Date.now() + TIMEOUT_MS;
  while (Date.now() < deadline) {
    await sleep(400);
    try {
      const res = await cdp.send('Runtime.evaluate', {
        expression: 'JSON.stringify({ ready: !!window.__ready, thumb: window.__thumb ?? null, error: window.__thumbError ?? null })',
        returnByValue: true,
      });
      const state = JSON.parse(res.result.value);
      if (state.ready) return state;
    } catch {
      /* 页面还在导航 */
    }
  }
  throw new Error('等待页面就绪超时');
}

async function main() {
  const chrome = findChrome();
  if (!chrome) {
    console.error('找不到 Chrome/Edge，可用 CHROME_PATH 指定');
    process.exit(2);
  }
  const ids = ONLY ? ALL_IDS.filter((id) => id === ONLY) : ALL_IDS;
  if (ids.length === 0) {
    console.error(`未知角色：${ONLY}`);
    process.exit(2);
  }

  fs.mkdirSync(OUT_DIR, { recursive: true });
  const server = await serve();
  const userDataDir = fs.mkdtempSync(path.join(os.tmpdir(), 'avatar-thumb-'));
  const browser = spawn(
    chrome,
    [
      '--headless=new',
      '--no-first-run',
      '--no-default-browser-check',
      '--disable-extensions',
      '--disable-background-networking',
      '--mute-audio',
      '--enable-unsafe-swiftshader',
      '--hide-scrollbars',
      '--window-size=480,560',
      `--remote-debugging-port=${DEBUG_PORT}`,
      `--user-data-dir=${userDataDir}`,
      'about:blank',
    ],
    { stdio: ['ignore', 'ignore', 'pipe'] },
  );
  browser.stderr.on('data', () => {});

  let failed = 0;
  try {
    const targets = await fetchJson(`http://127.0.0.1:${DEBUG_PORT}/json/list`);
    const page = targets.find((t) => t.type === 'page');
    if (!page) throw new Error('找不到可用的 page target');
    const ws = new WebSocket(page.webSocketDebuggerUrl, { perMessageDeflate: false, maxPayload: 256 * 1024 * 1024 });
    await new Promise((resolve, reject) => {
      ws.once('open', resolve);
      ws.once('error', reject);
    });
    const cdp = new Cdp(ws);
    await cdp.send('Runtime.enable');
    await cdp.send('Page.enable');

    for (const id of ids) {
      const out = path.join(OUT_DIR, `${id}.png`);
      if (!FORCE && fs.existsSync(out)) {
        console.log(`跳过 ${id}（已存在，--force 可重拍）`);
        continue;
      }
      await cdp.send('Page.navigate', { url: `http://127.0.0.1:${PORT}/avatars/3d/thumb.html?id=${id}` });
      const state = await waitReady(cdp);
      if (state.error) {
        console.error(`✗ ${id}：${state.error}`);
        failed += 1;
        continue;
      }
      const rectRes = await cdp.send('Runtime.evaluate', {
        expression: "(()=>{const b=document.getElementById('c').getBoundingClientRect();return JSON.stringify({x:b.x,y:b.y,width:b.width,height:b.height})})()",
        returnByValue: true,
      });
      const rect = JSON.parse(rectRes.result.value);
      const shot = await cdp.send('Page.captureScreenshot', {
        format: 'png',
        clip: { x: rect.x, y: rect.y, width: rect.width, height: rect.height, scale: 1 },
        omitBackground: true,
        captureBeyondViewport: false,
      });
      fs.writeFileSync(out, Buffer.from(shot.data, 'base64'));
      const kb = (fs.statSync(out).size / 1024).toFixed(0);
      console.log(`✓ ${id} → ${path.relative(ROOT, out)}（${kb}KB，动画 ${state.thumb?.animations?.[0] ?? '无'}）`);
    }
    ws.close();
  } finally {
    browser.kill();
    server.close();
    try {
      fs.rmSync(userDataDir, { recursive: true, force: true });
    } catch {
      /* Chrome 退出时可能还占着目录，忽略 */
    }
  }

  if (failed > 0) {
    console.error(`失败 ${failed} 个`);
    process.exit(1);
  }
  console.log(`完成：${ids.length} 个角色`);
}

main().catch((err) => {
  console.error(err);
  process.exit(1);
});
