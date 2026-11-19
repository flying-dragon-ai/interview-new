#!/usr/bin/env node
/**
 * 项目密钥健康检查（key-health）
 *
 * 用法：
 *   node scripts/key-health.mjs
 *   node scripts/key-health.mjs --env .env.local
 *
 * 对每个密钥真发一次请求，用返回码判断「有效 / 失效 / 未配置 / 权限不足」。
 * 不打印任何密钥原文。
 *
 * 检查项：
 *   DEEPSEEK_API_KEY   → GET /models + 1 token 真实补全
 *   STEPFUN_API_KEY    → GET /models
 *   ALIPAY_*           → 网关验签探针（复用 pay-probe 的判定逻辑）
 *   DATABASE_URL       → 存在性 + 能否连上
 *   VITE_*             → 存在性（前端公开值，服务端无法验证）
 */

import { existsSync, readFileSync } from 'node:fs';
import { resolve } from 'node:path';

const args = process.argv.slice(2);
const envFlag = args.indexOf('--env');
const explicitEnv = envFlag >= 0 ? args[envFlag + 1] : null;

function loadEnvFile(path) {
  if (!existsSync(path)) return false;
  for (const raw of readFileSync(path, 'utf8').split(/\r?\n/)) {
    const line = raw.trim();
    if (!line || line.startsWith('#') || !line.includes('=')) continue;
    const i = line.indexOf('=');
    const key = line.slice(0, i).trim();
    let value = line.slice(i + 1).trim();
    if (!/^['"]/.test(value)) value = value.replace(/\s+#.*$/, '');
    if (/^['"].*['"]$/.test(value)) value = value.slice(1, -1);
    if (process.env[key] === undefined) process.env[key] = value;
  }
  return true;
}

let loadedFrom = null;
for (const candidate of explicitEnv ? [explicitEnv] : ['.env.local', '.env']) {
  if (loadEnvFile(resolve(process.cwd(), candidate))) {
    loadedFrom = candidate;
    break;
  }
}

const env = (k) => (process.env[k] ?? '').trim();

const results = [];
function record(name, status, detail) {
  results.push({ name, status, detail });
}

const ICON = { ok: '✅', fail: '❌', warn: '⚠️ ', skip: '⏭️ ' };

console.log('\n=== 项目密钥健康检查 ===\n');
console.log(loadedFrom ? `环境文件：${loadedFrom}` : '环境文件：未找到，只用进程环境变量');
console.log('');

// ---------------------------------------------------------------- DeepSeek

async function checkDeepSeek() {
  const key = env('DEEPSEEK_API_KEY');
  const base = env('DEEPSEEK_BASE_URL') || 'https://api.deepseek.com/v1';
  const model = env('DEEPSEEK_MODEL') || 'deepseek-chat';

  if (!key) return record('DEEPSEEK_API_KEY', 'fail', '未配置');

  // 1) /models —— 验证 key 有效 + 列出可用模型
  let models = [];
  try {
    const res = await fetch(`${base}/models`, {
      headers: { Authorization: `Bearer ${key}` },
      signal: AbortSignal.timeout(20_000),
    });
    const text = await res.text();
    if (res.status === 401 || res.status === 403) {
      return record('DEEPSEEK_API_KEY', 'fail', `HTTP ${res.status} —— key 无效或已失效`);
    }
    if (!res.ok) {
      return record('DEEPSEEK_API_KEY', 'warn', `HTTP ${res.status} —— ${text.slice(0, 120)}`);
    }
    const json = JSON.parse(text);
    models = Array.isArray(json?.data) ? json.data.map((m) => m.id) : [];
  } catch (error) {
    return record('DEEPSEEK_API_KEY', 'warn', `网络异常：${error instanceof Error ? error.message : String(error)}`);
  }

  // 2) 真实补全（1 token）—— 证明不只是 /models 能过
  try {
    const res = await fetch(`${base}/chat/completions`, {
      method: 'POST',
      headers: { Authorization: `Bearer ${key}`, 'Content-Type': 'application/json' },
      body: JSON.stringify({
        model,
        messages: [{ role: 'user', content: 'ping' }],
        max_tokens: 1,
        temperature: 1,
      }),
      signal: AbortSignal.timeout(30_000),
    });
    const text = await res.text();
    if (!res.ok) {
      // 余额不足：key 本身有效，但账户没钱 —— 和「key 失效」是两回事
      if (/insufficient[_-]?balance|insufficient_quota|quota/i.test(text)) {
        return record(
          'DEEPSEEK_API_KEY',
          'fail',
          `key 有效，但账户余额不足 —— 所有 LLM 调用都会失败。去 ${base.replace(/\/v1$/, '')} 充值`
        );
      }
      const modelMissing = /model|not found/i.test(text) && !models.includes(model);
      if (modelMissing) {
        return record(
          'DEEPSEEK_API_KEY',
          'fail',
          `key 有效，但模型 ${model} 不存在。可用：${models.join(', ') || '(空)'}`
        );
      }
      return record('DEEPSEEK_API_KEY', 'fail', `补全失败 HTTP ${res.status} —— ${text.slice(0, 140)}`);
    }
    return record('DEEPSEEK_API_KEY', 'ok', `key 有效，模型 ${model} 可用（${models.length} 个模型可选）`);
  } catch (error) {
    return record('DEEPSEEK_API_KEY', 'warn', `补全请求异常：${error instanceof Error ? error.message : String(error)}`);
  }
}

// ---------------------------------------------------------------- StepFun

async function checkStepFun() {
  const key = env('STEPFUN_API_KEY');
  if (!key) return record('STEPFUN_API_KEY', 'fail', '未配置（语音功能会降级到浏览器 Web Speech）');

  try {
    const res = await fetch('https://api.stepfun.com/v1/models', {
      headers: { Authorization: `Bearer ${key}` },
      signal: AbortSignal.timeout(20_000),
    });
    const text = await res.text();
    if (res.status === 401 || res.status === 403) {
      return record('STEPFUN_API_KEY', 'fail', `HTTP ${res.status} —— key 无效或已失效`);
    }
    if (!res.ok) {
      return record('STEPFUN_API_KEY', 'warn', `HTTP ${res.status} —— ${text.slice(0, 120)}`);
    }
    let count = 0;
    try {
      const json = JSON.parse(text);
      count = Array.isArray(json?.data) ? json.data.length : 0;
    } catch {
      /* 非 JSON 也算通 */
    }
    return record('STEPFUN_API_KEY', 'ok', `key 有效（${count} 个模型可选）`);
  } catch (error) {
    return record('STEPFUN_API_KEY', 'warn', `网络异常：${error instanceof Error ? error.message : String(error)}`);
  }
}

// ---------------------------------------------------------------- 支付宝

async function checkAlipay() {
  const appId = env('ALIPAY_APP_ID');
  const priv = env('ALIPAY_PRIVATE_KEY');
  const pub = env('ALIPAY_PUBLIC_KEY');
  if (!appId || !priv || !pub) {
    return record('ALIPAY_*', 'fail', 'ALIPAY_APP_ID / PRIVATE_KEY / PUBLIC_KEY 未配齐');
  }

  const { readAlipayConfig, callGateway } = await import('../api/_lib/alipay.ts');
  const config = readAlipayConfig();
  if (!config) return record('ALIPAY_*', 'fail', '配置无法解析');

  try {
    const r = await callGateway(config, 'alipay.trade.query', { out_trade_no: `HEALTH${Date.now()}` });
    const sub = String(r.sub_code ?? '');
    if (r.code === '10000' || sub === 'ACQ.TRADE_NOT_EXIST') {
      return record('ALIPAY_*', 'ok', `appId ${appId} 签名通过、权限通过`);
    }
    if (sub.includes('invalid-signature') || sub.includes('missing-signature')) {
      return record('ALIPAY_*', 'fail', `签名不对：${sub}`);
    }
    if (sub.includes('insufficient-isv-permissions') || r.code === '40006') {
      return record('ALIPAY_*', 'warn', `签名通过，但应用未签约产品（${sub}）`);
    }
    return record('ALIPAY_*', 'warn', `${r.code} / ${sub || '(no sub_code)'}`);
  } catch (error) {
    return record('ALIPAY_*', 'warn', `网关异常：${error instanceof Error ? error.message : String(error)}`);
  }
}

// ---------------------------------------------------------------- 数据库

async function checkDatabase() {
  const url = env('DATABASE_URL') || env('POSTGRES_URL');
  if (!url) return record('DATABASE_URL', 'fail', '未配置（下单 / 按需付费都会 503）');

  const masked = url.replace(/(:\/\/[^:]+:)[^@]+@/, '$1***@');
  try {
    const { Pool } = await import('pg');
    const pool = new Pool({
      connectionString: url,
      ssl: /sslmode=disable/i.test(url) ? undefined : { rejectUnauthorized: false },
      connectionTimeoutMillis: 8_000,
      max: 1,
    });
    const res = await pool.query('SELECT version() AS v, now() AS t');
    await pool.end();
    return record('DATABASE_URL', 'ok', `可连接 —— ${String(res.rows[0].v).split(',')[0]}`);
  } catch (error) {
    return record('DATABASE_URL', 'fail', `连不上 ${masked} —— ${error instanceof Error ? error.message : String(error)}`);
  }
}

// ---------------------------------------------------------------- 前端公开值

function checkPublicVars() {
  const vars = ['VITE_PARA_API_KEY', 'VITE_CERT_ADDRESS', 'VITE_ENVIO_GRAPHQL_URL'];
  const missing = vars.filter((v) => !env(v));
  if (missing.length === vars.length) {
    return record('VITE_*', 'skip', '全部未配置（钱包 / 链上证书 UI 不渲染，应用仍可用）');
  }
  if (missing.length > 0) {
    return record('VITE_*', 'warn', `缺 ${missing.join(', ')}`);
  }
  return record('VITE_*', 'ok', '全部已配置');
}

// ---------------------------------------------------------------- 跑

await checkDeepSeek();
await checkStepFun();
await checkAlipay();
await checkDatabase();
checkPublicVars();

console.log('--- 结果 ---\n');
for (const r of results) {
  console.log(`${ICON[r.status]} ${r.name.padEnd(18)} ${r.detail}`);
}

const fails = results.filter((r) => r.status === 'fail').length;
const warns = results.filter((r) => r.status === 'warn').length;
console.log('');
if (fails === 0 && warns === 0) console.log('全部通过。\n');
else console.log(`${fails} 项失效 / 未配置，${warns} 项需注意。\n`);

process.exitCode = fails > 0 ? 1 : 0;
