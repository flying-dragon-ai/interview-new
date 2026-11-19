#!/usr/bin/env node
/**
 * 支付宝网关探针（pay-probe）
 *
 * 用法：
 *   node scripts/pay-probe.mjs
 *   node scripts/pay-probe.mjs --env .env.local
 *
 * 它做什么：真的打一次支付宝网关，用返回的错误码反推配置状态。
 * 不扣钱、不创建可支付的订单（预下单号 2 小时后自动失效）。
 *
 * 怎么读结果：
 *   isv.invalid-signature / isv.missing-signature
 *       → 签名不对。查 ALIPAY_PRIVATE_KEY 格式（PKCS1/PKCS8）、ALIPAY_PUBLIC_KEY 是不是填成了应用公钥
 *   isv.insufficient-isv-permissions (40006)
 *       → 签名已通过，但应用没签约该产品。去开放平台「产品绑定」加产品
 *   ACQ.TRADE_NOT_EXIST
 *       → 签名通过、权限通过，订单不存在（探针用假订单号，这是预期结果）
 *   10000
 *       → 完全通
 *   网络异常 / 非 JSON
 *       → 网关不可达，查代理或出网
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

const { readAlipayConfig, callGateway } = await import('../api/_lib/alipay.ts');
const { readAgentServiceConfig, precreate } = await import('../api/_lib/agentPay.ts');

console.log('\n=== 支付宝网关探针 ===\n');
console.log(loadedFrom ? `环境文件：${loadedFrom}` : '环境文件：未找到，只用进程环境变量');

const config = readAlipayConfig();
if (!config) {
  console.log('\n[FAIL] ALIPAY_APP_ID / ALIPAY_PRIVATE_KEY / ALIPAY_PUBLIC_KEY 未配置\n');
  process.exitCode = 1;
  process.exit();
}

console.log(`appId   ：${config.appId}`);
console.log(`gateway ：${config.gateway}`);
console.log(`signType：${config.signType}`);

function classify(result) {
  const sub = String(result.sub_code ?? '');
  const code = String(result.code ?? '');
  if (code === '10000') return { ok: true, note: '完全通' };
  if (sub.includes('invalid-signature') || sub.includes('missing-signature')) {
    return { ok: false, note: '签名不对 —— 查私钥格式 / 公钥是否填成了应用公钥' };
  }
  if (sub.includes('insufficient-isv-permissions') || code === '40006') {
    return { ok: false, note: '签名已通过，但应用未签约该产品 —— 去开放平台「产品绑定」加产品' };
  }
  if (sub === 'ACQ.TRADE_NOT_EXIST') {
    return { ok: true, note: '签名通过、权限通过，订单不存在（探针用假订单号，预期结果）' };
  }
  return { ok: false, note: `未归类错误：${code} / ${sub || '(no sub_code)'}` };
}

// ---- 探针 1：收单类接口（验证签名 + 收单产品签约） ----
console.log('\n--- 探针 1：alipay.trade.query（收单产品）---');
try {
  const result = await callGateway(config, 'alipay.trade.query', {
    out_trade_no: `PROBE${Date.now()}`,
  });
  console.log(`code    ：${result.code}`);
  console.log(`msg     ：${result.msg}`);
  console.log(`sub_code：${result.sub_code ?? '(none)'}`);
  console.log(`sub_msg ：${result.sub_msg ?? '(none)'}`);
  const verdict = classify(result);
  console.log(`判定    ：${verdict.ok ? '[OK]  ' : '[FAIL]'} ${verdict.note}`);
} catch (error) {
  console.log(`[FAIL] 网关调用异常：${error instanceof Error ? error.message : String(error)}`);
}

// ---- 探针 2：按量付费预下单（验证 AI 按量付费签约） ----
console.log('\n--- 探针 2：alipay.aipay.agent.payment.precreate（AI 按量付费）---');
const agent = readAgentServiceConfig();
if (!agent) {
  console.log('[SKIP] ALIPAY_AGENT_SERVICE_ID / ALIPAY_AGENT_PRICE 未配置');
} else {
  console.log(`service_id：${agent.serviceId}`);
  console.log(`price     ：${agent.price}`);
  try {
    const outTradeNo = `PROBE${Date.now().toString(36).toUpperCase()}`;
    const pre = await precreate(config, agent, outTradeNo);
    console.log(`out_trade_no ：${outTradeNo}`);
    console.log(`code         ：${pre.code}`);
    console.log(`amt_pre_pay_id：${pre.amtPrePayId || '(empty)'}`);
    console.log(`sub_code     ：${pre.subCode ?? '(none)'}`);
    console.log(`sub_msg      ：${pre.subMsg ?? '(none)'}`);
    console.log(`pay_before   ：${pre.payBefore}`);
    if (pre.amtPrePayId) {
      console.log('[OK]   预下单成功，402 链路可用');
    } else {
      const verdict = classify({ code: pre.code, sub_code: pre.subCode });
      console.log(`[FAIL] ${verdict.note}`);
    }
  } catch (error) {
    console.log(`[FAIL] 网关调用异常：${error instanceof Error ? error.message : String(error)}`);
  }
}

console.log('\n提示：预下单号 2 小时后自动失效，探针不会产生任何扣款。\n');
