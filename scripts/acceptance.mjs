#!/usr/bin/env node
/**
 * Autoresearch 验收脚本（acceptance）
 *
 * 只做「可验证的行为断言」：
 *   - 能跑的模块直接 import 后调用（provider 注册表、模型导入、探测函数、输入模式解析）
 *   - 只能静态看的接线（React 组件）用结构化特征断言，不做逐字匹配
 * 每条 CHECK 输出 PASS/FAIL + 原因，最后输出 METRIC 行给 autoresearch 采集。
 *
 * 运行：node scripts/acceptance.mjs
 */
import { existsSync, mkdtempSync, readFileSync } from 'node:fs';
import { tmpdir } from 'node:os';
import { join, resolve } from 'node:path';

const ROOT = resolve(import.meta.dirname, '..');
// 设置页落盘路径改到临时目录，避免碰仓库里的 .runtime-config.json
process.env.RUNTIME_CONFIG_FILE = join(mkdtempSync(join(tmpdir(), 'ar-accept-')), 'runtime.json');

const read = (rel) => readFileSync(join(ROOT, rel), 'utf8');
const has = (rel) => existsSync(join(ROOT, rel));
const url = (rel) => new URL(rel, import.meta.url).href;

const checks = [];
function sync(name, fn) {
  try {
    checks.push({ name, ok: true, detail: String(fn() ?? 'ok') });
  } catch (error) {
    checks.push({ name, ok: false, detail: error instanceof Error ? error.message : String(error) });
  }
}
async function asyncCheck(name, fn) {
  try {
    checks.push({ name, ok: true, detail: String((await fn()) ?? 'ok') });
  } catch (error) {
    checks.push({ name, ok: false, detail: error instanceof Error ? error.message : String(error) });
  }
}
const need = (cond, msg) => {
  if (!cond) throw new Error(msg);
};

// ============================================================
// 任务 1：3D 卡片功能移除（形象位回落到首字占位，卡片区保留）
// ============================================================
sync('no3d_components', () => {
  for (const file of ['src/components/Avatar3dThumb.tsx', 'src/components/Avatar3dModal.tsx']) {
    need(!has(file), `${file} 仍存在`);
  }
  return 'Avatar3dThumb / Avatar3dModal 已删除';
});

sync('no3d_wiring', () => {
  const form = read('src/components/SetupForm.tsx');
  const banned = ['Avatar3dThumb', 'Avatar3dModal', 'persona-3d', 'modelIdForRoleCard', 'modelIdForInterviewer', 'avatarThumbUrl', 'avatarViewerUrl'];
  for (const kw of banned) need(!form.includes(kw), `SetupForm 仍引用 3D 卡片接线：${kw}`);
  return 'SetupForm 无 3D 接线';
});

sync('no3d_artifacts', () => {
  need(!has('public/avatars/3d/thumbs'), '缩略图目录 public/avatars/3d/thumbs 仍在');
  need(!has('scripts/gen-avatar-thumbs.mjs'), '缩略图生成脚本仍在');
  const css = read('src/index.css');
  const leftover = ['avatar3d-', 'persona-3d', 'persona-thumb'].filter((kw) => css.includes(kw));
  need(leftover.length === 0, `index.css 仍残留 3D 卡片样式：${leftover.join(',')}`);
  return '缩略图与样式已清理';
});

sync('persona_cards_kept', () => {
  const form = read('src/components/SetupForm.tsx');
  for (const kw of ['群面伙伴', 'generateCandidates', '换一批', 'persona-grid', 'persona-avatar']) {
    need(form.includes(kw), `卡片区被误删：${kw}`);
  }
  return '候选人卡片区保留（首字占位）';
});

// ============================================================
// 任务 2：LLM 配置简化 + 厂商选择 + 导入模型
// ============================================================
await asyncCheck('provider_registry', async () => {
  const mod = await import(url('../src/data/llmProviders.ts'));
  const list = mod.LLM_PROVIDERS;
  need(Array.isArray(list) && list.length >= 8, `厂商数量不足：${list?.length}`);
  const ids = new Set();
  for (const p of list) {
    need(typeof p.id === 'string' && p.id, '厂商缺 id');
    need(!ids.has(p.id), `厂商 id 重复：${p.id}`);
    ids.add(p.id);
    need(typeof p.label === 'string' && p.label, `${p.id} 缺 label`);
    need(typeof p.baseUrl === 'string', `${p.id} 缺 baseUrl`);
    if (p.id !== mod.CUSTOM_PROVIDER_ID) need(/^https:\/\//.test(p.baseUrl), `${p.id} baseUrl 必须 https`);
  }
  need(ids.has(mod.CUSTOM_PROVIDER_ID), '缺少自定义厂商选项');
  need(mod.resolveLlmProvider('deepseek')?.baseUrl === 'https://api.deepseek.com/v1', 'resolveLlmProvider 解析错误');
  need(mod.normalizeBaseUrl('https://api.moonshot.cn/v1/chat/completions/') === 'https://api.moonshot.cn/v1', 'normalizeBaseUrl 未归一化');
  need(mod.modelsUrlFor('https://api.moonshot.cn/v1') === 'https://api.moonshot.cn/v1/models', 'modelsUrlFor 拼装错误');
  need(mod.detectLlmProviderId('https://api.moonshot.cn/v1') === 'moonshot', 'detectLlmProviderId 未按域名识别');
  return `${list.length} 个厂商`;
});

await asyncCheck('list_models_core', async () => {
  const mod = await import(url('../api/_lib/llmModels.ts'));
  const calls = [];
  const fakeFetch = async (target, init) => {
    calls.push({ target: String(target), auth: init?.headers?.Authorization });
    return new Response(JSON.stringify({ data: [{ id: 'kimi-k3' }, { id: 'kimi-k2' }, { id: 'kimi-k3' }] }), {
      status: 200,
      headers: { 'content-type': 'application/json' },
    });
  };
  const result = await mod.listModels({ baseUrl: 'https://api.moonshot.cn/v1/', apiKey: 'test-key' }, { fetchImpl: fakeFetch });
  need(result.ok, `导入失败：${result.error}`);
  need(result.models.length === 2, `未去重：${result.models.join(',')}`);
  need(result.models[0] === 'kimi-k2' && result.models[1] === 'kimi-k3', `未排序：${result.models.join(',')}`);
  need(calls[0].target === 'https://api.moonshot.cn/v1/models', `请求地址错误：${calls[0].target}`);
  need(calls[0].auth === 'Bearer test-key', '未带 Bearer key');

  const noKey = await mod.listModels({ baseUrl: 'https://api.moonshot.cn/v1' }, { fetchImpl: fakeFetch });
  need(noKey.ok === false && /key/i.test(noKey.error ?? ''), '缺 key 未拒绝');

  const bad = await mod.listModels({ baseUrl: 'https://api.moonshot.cn/v1', apiKey: 'test-key' }, { fetchImpl: async () => new Response('nope', { status: 401 }) });
  need(bad.ok === false && bad.status === 401, '上游 401 未如实上报');

  const blocked = await mod.listModels({ baseUrl: 'http://127.0.0.1:8080/v1', apiKey: 'test-key' }, { fetchImpl: fakeFetch });
  need(blocked.ok === false, '内网地址未拦截');
  return 'GET /models 解析/去重/鉴权/SSRF 拦截均通过';
});

await asyncCheck('list_models_endpoint', async () => {
  const { default: handler } = await import(url('../api/settings.ts'));
  const res = () => {
    const r = {
      statusCode: 200,
      body: undefined,
      status(code) { r.statusCode = code; return r; },
      json(data) { r.body = data; return r; },
      send(data) { r.body = data; return r; },
      setHeader() { return r; },
    };
    return r;
  };
  const req = (body) => ({
    method: 'POST',
    query: { action: 'list-models' },
    url: '/api/settings?action=list-models',
    headers: {},
    body,
    socket: { remoteAddress: '127.0.0.1' },
  });
  const original = globalThis.fetch;
  globalThis.fetch = async () =>
    new Response(JSON.stringify({ data: [{ id: 'deepseek-chat' }, { id: 'deepseek-reasoner' }] }), { status: 200 });
  try {
    const ok = res();
    await handler(req({ baseUrl: 'https://api.deepseek.com/v1', apiKey: 'test-key' }), ok);
    need(ok.statusCode === 200, `HTTP ${ok.statusCode}`);
    need(ok.body?.ok === true, `ok=${ok.body?.ok} ${ok.body?.error ?? ''}`);
    need(Array.isArray(ok.body.models) && ok.body.models.includes('deepseek-chat'), '未返回模型列表');

    const readonly = res();
    process.env.VERCEL = '1';
    try {
      await handler(req({ baseUrl: 'https://api.deepseek.com/v1', apiKey: 'test-key' }), readonly);
    } finally {
      delete process.env.VERCEL;
    }
    need(readonly.statusCode === 200 && readonly.body?.ok === true, 'Vercel 只读环境下导入模型应仍可用（纯读）');

    const pub = res();
    await handler({ ...req({ baseUrl: 'https://api.deepseek.com/v1', apiKey: 'test-key' }), socket: { remoteAddress: '8.8.8.8' } }, pub);
    need(pub.statusCode === 403, '公网来源未鉴权即可探测');
  } finally {
    globalThis.fetch = original;
  }
  return 'POST /api/settings?action=list-models 契约成立';
});

sync('llm_fields_minimal', () => {
  const src = read('api/_lib/runtimeConfig.ts');
  need(src.includes('LLM_PROVIDER'), '缺少厂商选择配置项 LLM_PROVIDER');
  const llmGroup = src.slice(src.indexOf("id: 'llm'"), src.indexOf("id: 'voice'"));
  const keys = [...llmGroup.matchAll(/key: '([A-Z0-9_]+)'/g)].map((m) => m[1]);
  const expected = ['LLM_PROVIDER', 'DEEPSEEK_API_KEY', 'DEEPSEEK_BASE_URL', 'DEEPSEEK_MODEL'];
  need(keys.length === expected.length && expected.every((k) => keys.includes(k)), `LLM 分组字段应只有 ${expected.join(',')}，实际 ${keys.join(',')}`);
  for (const dropped of ['DEEPSEEK_TEMPERATURE', 'DEEPSEEK_MAX_TOKENS', 'DEEPSEEK_REASONING']) {
    need(!keys.includes(dropped), `${dropped} 仍在设置页`);
  }
  return keys.join(',');
});

sync('import_models_ui', () => {
  const modal = read('src/components/SettingsModal.tsx');
  for (const kw of ['LLM_PROVIDERS', '导入模型', 'importModels', 'LLM_PROVIDER']) {
    need(modal.includes(kw), `设置弹窗缺少 ${kw}`);
  }
  need(modal.includes('<select'), '缺少厂商/模型下拉');
  const client = read('src/settings.ts');
  need(/export async function importModels/.test(client), 'src/settings.ts 缺 importModels');
  need(/action=list-models/.test(client), 'importModels 未打 list-models 动作');
  return '设置弹窗接入厂商选择与导入模型';
});

// ============================================================
// 任务 3：实时语音链路排查与修复
// ============================================================
sync('voice_diagnosis_doc', () => {
  need(has('docs/voice-realtime-diagnosis.md'), '缺少排查报告 docs/voice-realtime-diagnosis.md');
  const doc = read('docs/voice-realtime-diagnosis.md');
  for (const kw of ['根因', '/api/health', 'inputMode', 'realtimeStatus', '修复', '验证']) {
    need(doc.includes(kw), `报告缺少「${kw}」`);
  }
  need(doc.length > 2000, '报告过短');
  return `${doc.split('\n').length} 行`;
});

await asyncCheck('voice_probe_routed', async () => {
  const mod = await import(url('../src/engine/deviceCheck.ts'));
  const routeTable = read('server/prod-api.ts');
  let requested = '';
  const out = await mod.probeNetwork(async (target) => {
    requested = String(target);
    return new Response('{}', { status: 200 });
  });
  need(requested, 'probeNetwork 未发起请求');
  const mapped = [...routeTable.matchAll(/'(\/api\/[^']+)':/g)].map((m) => m[1]);
  need(mapped.includes(requested), `探测目标 ${requested} 不在生产路由表里（会永远 404 → 每次都被判弱网）`);
  need(out.ok === true, '探测结果应为 ok');
  return `探测 ${requested}`;
});

await asyncCheck('realtime_capability_probe', async () => {
  const mod = await import(url('../src/engine/deviceCheck.ts'));
  need(typeof mod.probeRealtime === 'function', '缺 probeRealtime');
  const up = await mod.probeRealtime(async () => new Response('{"token":"t","model":"m"}', { status: 200 }));
  need(up.available === true, '200 应判定可用');
  const down = await mod.probeRealtime(async () => new Response('{"error":"STEPFUN_NOT_CONFIGURED"}', { status: 503 }));
  need(down.available === false, '503 应判定不可用');
  need(typeof down.reason === 'string' && down.reason.length > 0, '不可用时缺少原因');
  const boom = await mod.probeRealtime(async () => { throw new Error('offline'); });
  need(boom.available === false, '抛错应判定不可用');
  return 'probeRealtime 三态覆盖';
});

await asyncCheck('realtime_mode_degrade', async () => {
  const mod = await import(url('../src/engine/inputMode.ts'));
  need(typeof mod.effectiveInputMode === 'function', '缺 effectiveInputMode');
  const caps = { asr: true, webSpeech: true };
  need(mod.effectiveInputMode('realtime', 'active', caps) === 'realtime', 'active 不该降级');
  need(mod.effectiveInputMode('realtime', 'connecting', caps) === 'realtime', 'connecting 不该降级');
  need(mod.effectiveInputMode('realtime', 'fallback', caps) === 'asr', 'fallback 应降级到按键说话');
  need(mod.effectiveInputMode('realtime', 'fallback', { asr: false, webSpeech: true }) === 'webspeech', '无 ASR 应退浏览器识别');
  need(mod.effectiveInputMode('realtime', 'fallback', { asr: false, webSpeech: false }) === 'text', '都没有应退文字');
  need(mod.effectiveInputMode('asr', 'active', caps) === 'asr', '非 realtime 模式不应被改写');

  const { resolveDegradation } = await import(url('../src/engine/deviceCheck.ts'));
  const state = { mic: 'ok', camera: 'skipped', speaker: 'ok', network: 'ok', micLevel: 0.4, networkLatencyMs: 120, realtime: 'failed' };
  const degraded = resolveDegradation(state);
  need(degraded.inputMode === 'asr', `实时不可用时应选按键说话，实际 ${degraded.inputMode}`);
  need(degraded.degraded === true, '应标记为降级');
  const healthy = resolveDegradation({ ...state, realtime: 'passed' });
  need(healthy.inputMode === 'realtime', '实时可用时应选 realtime');
  return '降级链 realtime → asr → webspeech → text';
});

sync('realtime_status_wiring', () => {
  const stage = read('src/components/RoomStage.tsx');
  need(stage.includes('realtimeStatus'), 'RoomStage 未消费 snapshot.realtimeStatus');
  need(stage.includes('effectiveInputMode'), 'RoomStage 未按实时状态推导输入模式');
  need(stage.includes('realtimeActive'), 'RoomStage 未区分实时链路（按键=抢话，不是录音）');
  const client = read('src/services/realtimeClient.ts');
  need(/unavailable/.test(client), '客户端未识别服务端「无 WS 代理」信号');
  return 'UI 与客户端按实时状态收敛';
});

sync('realtime_ws_signal', () => {
  const token = read('api/realtime-token.ts');
  need(/VERCEL/.test(token), 'realtime-token 未区分 serverless（无 WS 代理）环境');
  return 'serverless 环境显式声明无 WS 代理';
});

// ============================================================
// 全双工回声消除（AI 的声音不能被自己的麦克风听见）
// ============================================================
await asyncCheck('echo_cancellation', async () => {
  const mod = await import(url('../src/services/echoSuppressor.ts'));
  need(typeof mod.EchoSuppressor === 'function', '缺 EchoSuppressor');
  need(typeof mod.frameRms === 'function', '缺 frameRms');
  const frame = (amp, len = 320) => {
    const out = new Int16Array(len);
    const v = Math.round(amp * 32767);
    for (let i = 0; i < len; i += 1) out[i] = i % 2 === 0 ? v : -v;
    return out;
  };
  let t = 0;
  const sup = new mod.EchoSuppressor({ now: () => t, tailMs: 250, bootstrapFrames: 2 });
  need(sup.process(frame(0.2), false) === 'pass', '未播放时应放行');
  t = 1000;
  need(sup.process(frame(0.02), true) === 'echo', 'bootstrap 帧应吞掉');
  need(sup.process(frame(0.02), true) === 'echo', 'bootstrap 帧应吞掉');
  need(sup.process(frame(0.02), true) === 'echo', '残余回声应吞掉');
  need(sup.process(frame(0.6), true) === 'double-talk', '真人抢话应放行');
  t = 1100;
  need(sup.process(frame(0.02), false) === 'echo', '尾音窗内应继续吞');
  t = 1400;
  need(sup.process(frame(0.02), false) === 'pass', '尾音窗过后应放行');

  // AEC 关闭（回声很大）时不能把回声当抢话，也不能让抢话彻底失效
  let t2 = 0;
  const loud = new mod.EchoSuppressor({ now: () => t2, bootstrapFrames: 2 });
  t2 = 1000;
  loud.process(frame(0.45), true);
  loud.process(frame(0.45), true);
  need(loud.process(frame(0.45), true) === 'echo', 'AEC 关闭时的满幅回声被误判成抢话');
  need(loud.process(frame(0.9), true) === 'double-talk', 'AEC 关闭时抢话应仍然有效（门限封顶）');

  const client = read('src/services/realtimeClient.ts');
  need(/EchoSuppressor/.test(client), 'RealtimeClient 未接回声抑制');
  need(/verdict === 'echo'/.test(client), '上行帧未按判决丢弃');
  need(/echoCancellation: true/.test(client), '采集未请求 AEC');
  need(/getSettings\?\.\(\)\.echoCancellation/.test(client), '未读回 AEC 真实生效值');
  need(/echoCancellationActive/.test(client), '未暴露 AEC 生效状态');
  const router = read('src/services/realtimeVoiceRouter.ts');
  need(/echoReference/.test(router), '多音色路由未把「任一分嘴在播」作为回声参考（耳会话自己不放音）');
  return '自适应底噪 + 双讲放行 + 尾音窗 + AEC 约束读回';
});


// ============================================================
// 内联推理块过滤（MiniMax M2.7/M3 把思考链写在 content 里）
// ============================================================
await asyncCheck('no_inline_reasoning', async () => {
  const mod = await import(url('../api/_lib/thinkFilter.ts'));
  need(typeof mod.stripThinkBlocks === 'function', '缺 stripThinkBlocks');
  need(typeof mod.createThinkStreamFilter === 'function', '缺 createThinkStreamFilter');

  const sample =
    '<think>We need output JSON one line. Use 100 chars.</think>\n\n' +
    '{"content":"先定义 all-in","emotion":"neutral"}';
  const clean = mod.stripThinkBlocks(sample);
  need(!/think/i.test(clean), `非流式仍带推理：${clean.slice(0, 60)}`);
  need(clean.startsWith('{"content"'), '非流式正文被误伤');
  need(mod.stripThinkBlocks('正文<think>截断的推理') === '正文', '未闭合 think 未丢弃');
  need(mod.stripThinkBlocks('A<think>x</think>B') === 'AB', '多个 think 块未清理');

  const filter = mod.createThinkStreamFilter();
  const chunks = ['<thi', 'nk>reasoning', '</thi', 'nk>\n\n{"content":"先定义', ' all-in"}'];
  const streamed = chunks.map((c) => filter.push(c)).join('') + filter.flush();
  need(!/think/i.test(streamed), `流式仍带推理：${streamed.slice(0, 60)}`);
  need(streamed === '{"content":"先定义 all-in"}', `流式输出不一致：${streamed}`);

  const llm = read('api/_lib/llm.ts');
  need(/stripThinkBlocks\(/.test(llm), '非流式调用未过滤推理块');
  need(/createThinkStreamFilter\(/.test(llm), '流式调用未过滤推理块');
  return '非流式 + 流式（含标签跨 chunk）都干净';
});

// ============================================================
// 实时链路实测调优（真 key 验出来的两条）
// ============================================================
await asyncCheck('realtime_tuning', async () => {
  const client = read('src/services/realtimeClient.ts');
  need(/DEFAULT_VAD_THRESHOLD\s*=\s*1200/.test(client), 'VAD 阈值不是 1200（2500 会吞掉开口前 2.5s）');
  need(/energy_awakeness_threshold:\s*this\.opts\.vadThreshold \?\? DEFAULT_VAD_THRESHOLD/.test(client), 'VAD 阈值未接线');
  need(/vadThreshold\?: number/.test(client), 'VAD 阈值不可按会话覆盖');

  const stepfun = await import(url('../api/_lib/stepfun.ts'));
  const old = process.env.STEPFUN_REALTIME_MODEL;
  try {
    delete process.env.STEPFUN_REALTIME_MODEL;
    need(stepfun.realtimeTarget().model === 'stepaudio-3-realtime-preview', '默认实时模型被改坏');
    process.env.STEPFUN_REALTIME_MODEL = 'step-audio-2-mini';
    need(stepfun.realtimeTarget().model === 'step-audio-2-mini', 'STEPFUN_REALTIME_MODEL 未生效（必须延迟求值）');
  } finally {
    if (old === undefined) delete process.env.STEPFUN_REALTIME_MODEL;
    else process.env.STEPFUN_REALTIME_MODEL = old;
  }

  const lanes = read('src/services/voiceLanes.ts');
  need(/429/.test(lanes) && /reopen/.test(lanes), '429（并发槽满）没有重开逻辑');
  return 'VAD 1200 + 模型可切 + 429 重开';
});
// ============================================================
// 汇总
// ============================================================
const passed = checks.filter((c) => c.ok).length;
const total = checks.length;
for (const c of checks) console.log(`${c.ok ? 'PASS' : 'FAIL'} ${c.name} :: ${c.detail}`);
console.log(`METRIC conformance=${Math.round((passed / total) * 100)}`);
console.log(`METRIC checks_passed=${passed}`);
console.log(`METRIC checks_total=${total}`);
