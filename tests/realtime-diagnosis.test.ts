import { test } from 'node:test';
import assert from 'node:assert/strict';
import { readFileSync } from 'node:fs';
import path from 'node:path';
import {
  NETWORK_PROBE_PATH,
  probeNetwork,
  probeRealtime,
  resolveDegradation,
  type DeviceState,
} from '../src/engine/deviceCheck.ts';
import { effectiveInputMode } from '../src/engine/inputMode.ts';
import { RealtimeClient, RealtimeUnavailableError, type WsLike } from '../src/services/realtimeClient.ts';
import realtimeTokenHandler from '../api/realtime-token.ts';

/** 只用来模拟"握手就被上游关掉"的假 WS（同时记录上行帧） */
class FakeWs implements WsLike {
  readyState = 0;
  sent: string[] = [];
  onopen: (() => void) | null = null;
  onmessage: ((ev: { data: unknown }) => void) | null = null;
  onclose: ((ev?: { code?: number; reason?: string }) => void) | null = null;
  onerror: ((ev?: unknown) => void) | null = null;
  send(data: string): void {
    this.sent.push(data);
  }
  close(): void {
    this.readyState = 3;
  }
  open(): void {
    this.readyState = 1;
    this.onopen?.();
  }
  closeWith(code: number, reason: string): void {
    this.readyState = 3;
    this.onclose?.({ code, reason });
  }
}
/**
 * 实时语音链路：根因回归（见 docs/voice-realtime-diagnosis.md）
 *
 * 四类缺陷各守一条：
 *   A. 网络探测目标必须是真实存在的路由（曾经打 /api/health → 永远 404 → 全判弱网）
 *   B. 进房前要能判断实时链路可不可用（token 端点 + WS 代理）
 *   C. 失败后 UI 必须收敛（realtimeStatus → effectiveInputMode；按键=抢话）
 *   D. serverless 部署要显式声明没有 WS 代理，客户端不许白试两次握手
 */

const ROOT = path.resolve(import.meta.dirname, '..');
const read = (rel: string) => readFileSync(path.join(ROOT, rel), 'utf8');

const healthy: DeviceState = {
  mic: 'ok',
  camera: 'skipped',
  speaker: 'ok',
  network: 'ok',
  micLevel: 0.4,
  networkLatencyMs: 120,
};

// ---------------- A. 探测目标 ----------------

test('A: 网络探测目标在两个服务端路由表里都真实存在', () => {
  const prodRoutes = [...read('server/prod-api.ts').matchAll(/'(\/api\/[^']+)':/g)].map((m) => m[1]);
  const localRoutes = [...read('server/local-api.ts').matchAll(/'(\/api\/[^']+)':/g)].map((m) => m[1]);
  assert.ok(prodRoutes.includes(NETWORK_PROBE_PATH), `${NETWORK_PROBE_PATH} 不在 prod-api 路由表`);
  assert.ok(localRoutes.includes(NETWORK_PROBE_PATH), `${NETWORK_PROBE_PATH} 不在 local-api 路由表`);
  assert.notEqual(NETWORK_PROBE_PATH, '/api/health', '/api/health 从未被挂载过');
});

test('A: probeNetwork 用真实路由并如实返回延迟', async () => {
  let requested = '';
  const out = await probeNetwork(async (url) => {
    requested = url;
    return new Response('{}', { status: 200 });
  });
  assert.equal(requested, NETWORK_PROBE_PATH);
  assert.equal(out.ok, true);
  assert.equal(typeof out.latencyMs, 'number');

  const down = await probeNetwork(async () => new Response('{}', { status: 404 }));
  assert.equal(down.ok, false);
});

// ---------------- B. 进房前的能力探测 ----------------

test('B: probeRealtime —— 200 可用 / 503 不可用 / 抛错不可用', async () => {
  const ok = await probeRealtime(async () => new Response(JSON.stringify({ token: 't', model: 'm' }), { status: 200 }));
  assert.equal(ok.available, true);
  assert.equal(ok.ws, 'unknown');

  const noKey = await probeRealtime(async () => new Response(JSON.stringify({ error: 'STEPFUN_NOT_CONFIGURED' }), { status: 503 }));
  assert.equal(noKey.available, false);
  assert.match(noKey.reason ?? '', /key/i);

  const serverless = await probeRealtime(
    async () => new Response(JSON.stringify({ token: 't', ws: 'unavailable' }), { status: 200 })
  );
  assert.equal(serverless.available, false);
  assert.equal(serverless.ws, 'unavailable');
  assert.match(serverless.reason ?? '', /WebSocket/);

  const boom = await probeRealtime(async () => {
    throw new Error('offline');
  });
  assert.equal(boom.available, false);
  assert.equal(boom.latencyMs, null);
});

test('B: resolveDegradation —— 实时不可用 → 按键说话，且标记降级', () => {
  const realtimeDown = resolveDegradation({ ...healthy, realtime: 'failed' });
  assert.equal(realtimeDown.inputMode, 'asr');
  assert.equal(realtimeDown.degraded, true);
  assert.equal(realtimeDown.voiceEnabled, true, '语音降级不等于关语音');
  assert.match(realtimeDown.reason, /实时语音不可用/);

  const realtimeOk = resolveDegradation({ ...healthy, camera: 'ok', realtime: 'ok' });
  assert.equal(realtimeOk.inputMode, 'realtime');
  assert.equal(realtimeOk.degraded, false);

  // 未知（没探过）按可用处理，不能因为缺字段就降级
  assert.equal(resolveDegradation(healthy).inputMode, 'realtime');

  // 网络整体不通时，浏览器识别优先于按键说话（ASR 也要走网络）
  const offline = resolveDegradation({ ...healthy, network: 'failed', realtime: 'failed' });
  assert.equal(offline.inputMode, 'webspeech');

  // 麦克风不可用 → 纯文字，实时状态不该翻案
  const noMic = resolveDegradation({ ...healthy, mic: 'failed', realtime: 'ok' });
  assert.equal(noMic.inputMode, 'text');
});

// ---------------- C. UI 收敛 ----------------

test('C: effectiveInputMode —— fallback 逐级降级，connecting 不闪降级', () => {
  const caps = { asr: true, webSpeech: true };
  assert.equal(effectiveInputMode('realtime', 'off', caps), 'realtime');
  assert.equal(effectiveInputMode('realtime', 'connecting', caps), 'realtime');
  assert.equal(effectiveInputMode('realtime', 'active', caps), 'realtime');
  assert.equal(effectiveInputMode('realtime', 'fallback', caps), 'asr');
  assert.equal(effectiveInputMode('realtime', 'fallback', { asr: false, webSpeech: true }), 'webspeech');
  assert.equal(effectiveInputMode('realtime', 'fallback', { asr: false, webSpeech: false }), 'text');
  // 已经是别的模式就不动它
  assert.equal(effectiveInputMode('webspeech', 'fallback', caps), 'webspeech');
  assert.equal(effectiveInputMode('text', 'active', caps), 'text');
});

test('C: RoomStage 消费 realtimeStatus，且实时链路下按键只抢话', () => {
  const stage = read('src/components/RoomStage.tsx');
  assert.ok(/snapshot\.realtimeStatus/.test(stage), '未读取 realtimeStatus');
  assert.ok(/effectiveInputMode\(/.test(stage), '未按实时状态推导输入模式');
  assert.ok(/inputMode: mode/.test(stage), '视图仍渲染进房时的死值');
  // 抢话分支必须在 startUserAsr 之前 return（否则 UI 卡在 listening）
  const barge = stage.slice(stage.indexOf('const handleVoiceInput'));
  const realtimeGuard = barge.indexOf('if (realtimeActive)');
  const asrCall = barge.indexOf('startUserAsr');
  assert.ok(realtimeGuard >= 0, '缺少 realtimeActive 分支');
  assert.ok(asrCall > realtimeGuard, 'realtimeActive 分支未在 ASR 之前生效');
});

test('C: DeviceCheck 进房前探测实时链路并写进 DeviceState', () => {
  const dc = read('src/components/DeviceCheck.tsx');
  assert.ok(/probeRealtime/.test(dc), '设备检测未探实时链路');
  assert.ok(/realtime: realtimeStatus/.test(dc), 'onReady 未带 realtime 状态');
  assert.ok(/实时语音不可用/.test(dc), '检测页未告知用户实时语音不可用');
});

// ---------------- D. serverless 语义 ----------------

function tokenRes() {
  const res: any = {
    statusCode: 200,
    body: undefined as unknown,
    status(code: number) {
      res.statusCode = code;
      return res;
    },
    json(data: unknown) {
      res.body = data;
      return res;
    },
  };
  return res;
}

const tokenReq = () => ({ method: 'POST', query: {}, headers: {}, url: '/api/realtime-token' }) as any;

test('D: /api/realtime-token 在自建 Node 上声明 ws:proxy', async () => {
  process.env.STEPFUN_API_KEY = 'sf-test-key';
  delete process.env.VERCEL;
  try {
    const res = tokenRes();
    await realtimeTokenHandler(tokenReq(), res);
    assert.equal(res.statusCode, 200);
    assert.equal(res.body.ws, 'proxy');
    assert.ok(res.body.token, '未签发凭证');
    assert.equal(JSON.stringify(res.body).includes('sf-test-key'), false, '响应里不许出现 key');
  } finally {
    delete process.env.STEPFUN_API_KEY;
  }
});

test('D: /api/realtime-token 在 serverless 上声明 ws:unavailable', async () => {
  process.env.STEPFUN_API_KEY = 'sf-test-key';
  process.env.VERCEL = '1';
  try {
    const res = tokenRes();
    await realtimeTokenHandler(tokenReq(), res);
    assert.equal(res.statusCode, 200);
    assert.equal(res.body.ws, 'unavailable');
  } finally {
    delete process.env.STEPFUN_API_KEY;
    delete process.env.VERCEL;
  }
});

test('D: 未配 key → 503 + fallback:push-to-talk（前端降级契约不变）', async () => {
  delete process.env.STEPFUN_API_KEY;
  const res = tokenRes();
  await realtimeTokenHandler(tokenReq(), res);
  assert.equal(res.statusCode, 503);
  assert.equal(res.body.fallback, 'push-to-talk');
});

test('D: 客户端见到 ws:unavailable 直接判不可用，不建连', async () => {
  let wsCreated = 0;
  await assert.rejects(
    RealtimeClient.create({
      events: { onVadStart() {}, onVadStop() {}, onUserTranscript() {}, onError() {}, onClose() {} },
      fetchFn: (async () =>
        new Response(JSON.stringify({ token: 't', model: 'm', ws: 'unavailable' }), { status: 200 })) as typeof fetch,
      wsFactory: () => {
        wsCreated += 1;
        throw new Error('不该建连');
      },
    }),
    (err: unknown) => err instanceof RealtimeUnavailableError
  );
  assert.equal(wsCreated, 0, 'serverless 环境不该发起 WS 握手');
});

test('D: 建连失败把上游关闭原因带进 onError（402 = 额度 / 401 = 凭证）', async () => {
  const errors: string[] = [];
  const sockets: FakeWs[] = [];
  const client = await RealtimeClient.create({
    events: {
      onVadStart() {},
      onVadStop() {},
      onUserTranscript() {},
      onError(e: { code: string; message: string }) {
        errors.push(e.message);
      },
      onClose() {},
    },
    fetchFn: (async () =>
      new Response(JSON.stringify({ token: 't', model: 'm' }), { status: 200 })) as typeof fetch,
    wsFactory: () => {
      const ws = new FakeWs();
      sockets.push(ws);
      return ws;
    },
    initialRetryMs: 5,
    reconnectDelaysMs: [5],
  });
  client.start();
  sockets[0].closeWith(1011, 'upstream http 402');
  await new Promise((r) => setTimeout(r, 40));
  sockets[sockets.length - 1].closeWith(1011, 'upstream http 402');
  await new Promise((r) => setTimeout(r, 30));
  assert.ok(errors.length > 0, '建连失败没有上报 onError');
  assert.match(errors[0], /upstream http 402/, `关闭原因丢失：${errors[0]}`);
  client.dispose();
});

test('D: STEPFUN_REALTIME_MODEL 可切模型（不同 key 的额度按模型开通）', async () => {
  const mod = await import('../api/_lib/stepfun.ts');
  const old = process.env.STEPFUN_REALTIME_MODEL;
  try {
    delete process.env.STEPFUN_REALTIME_MODEL;
    assert.equal(mod.realtimeTarget().model, 'stepaudio-3-realtime-preview');
    process.env.STEPFUN_REALTIME_MODEL = 'step-audio-2-mini';
    // 必须是延迟求值：vite dev 先 import 插件、后 loadEnv，模块顶层读 env 会永远拿到 undefined
    assert.equal(mod.realtimeTarget().model, 'step-audio-2-mini');
  } finally {
    if (old === undefined) delete process.env.STEPFUN_REALTIME_MODEL;
    else process.env.STEPFUN_REALTIME_MODEL = old;
  }
});

test('D: 429（并发槽满）延迟重开一次，不把分路整场摘掉', async () => {
  const { VoiceLanePool } = await import('../src/services/voiceLanes.ts');
  let attempts = 0;
  let errSink: ((e: { code: string; message: string }) => void) | null = null;
  let closeSink: (() => void) | null = null;
  const fakeClient = () =>
    ({
      state: 'open',
      start() {},
      stop() {},
      dispose() {},
      stopAISpeech() {},
      isAIPlaying: () => false,
      getPlaybackAnalyser: () => null,
      speak: () => true,
      setMuted() {},
      setLocalBargeHandler() {},
    }) as never;

  const pool = await VoiceLanePool.create({
    voices: ['v1'],
    createClient: async (opts) => {
      attempts += 1;
      queueMicrotask(() => {
        errSink = opts.events.onError;
        closeSink = opts.events.onClose;
      });
      return fakeClient();
    },
  });
  pool.start();
  await new Promise((r) => setTimeout(r, 10));

  errSink?.({ code: 'REALTIME_RECONNECT_FAILED', message: 'Realtime 初始建连不可达（code=1011 reason=upstream http 429）' });
  closeSink?.();
  assert.equal(pool.size, 1, '429 不该立刻摘掉分路');

  await new Promise((r) => setTimeout(r, 1700));
  assert.equal(attempts, 2, '429 后应重开一次');
  assert.equal(pool.size, 1, '重开后分路仍在');
  pool.dispose();
});

test('D: 默认 VAD 阈值 1200（上游 2500 会吃掉开口前 2.5s）', async () => {
  const ws = new FakeWs();
  const client = await RealtimeClient.create({
    events: { onVadStart() {}, onVadStop() {}, onUserTranscript() {}, onError() {}, onClose() {} },
    fetchFn: (async () => new Response(JSON.stringify({ token: 't', model: 'm' }), { status: 200 })) as typeof fetch,
    wsFactory: () => ws,
    micFactory: async () => ({ stop() {} }),
  });
  client.start();
  ws.open();
  await new Promise((r) => setTimeout(r, 5));
  const update = ws.sent
    .map((s) => JSON.parse(s) as { type: string; session?: { turn_detection?: { energy_awakeness_threshold?: number } } })
    .find((m) => m.type === 'session.update');
  assert.equal(update?.session?.turn_detection?.energy_awakeness_threshold, 1200);
  client.dispose();
});
