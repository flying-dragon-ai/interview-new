import { test } from 'node:test';
import assert from 'node:assert/strict';
import { mkdtempSync } from 'node:fs';
import os from 'node:os';
import path from 'node:path';
import {
  CUSTOM_PROVIDER_ID,
  LLM_PROVIDERS,
  detectLlmProviderId,
  modelsUrlFor,
  normalizeBaseUrl,
  providerFallbackModels,
  resolveLlmProvider,
} from '../src/data/llmProviders.ts';
import { listModels, normalizeModelList } from '../api/_lib/llmModels.ts';
import settingsHandler from '../api/settings.ts';

/**
 * LLM 厂商注册表 + 导入模型（/api/settings?action=list-models）
 *
 * 守的是「设置页只需要填厂商、Base URL、Key」这件事：
 *   厂商表可用 → base URL 自动填 → 一次 GET /models 拿真实模型列表 → 选模型。
 * 以及一条安全线：base URL 是用户可填的，服务端必须拒绝内网 / 明文 http（SSRF）。
 */

process.env.RUNTIME_CONFIG_FILE = path.join(mkdtempSync(path.join(os.tmpdir(), 'lgd-llm-')), 'runtime.json');

function mockRes() {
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
    send(data: unknown) {
      res.body = data;
      return res;
    },
    setHeader() {
      return res;
    },
  };
  return res;
}

function mockReq(body: unknown, overrides: Record<string, unknown> = {}) {
  return {
    method: 'POST',
    query: { action: 'list-models' },
    url: '/api/settings?action=list-models',
    headers: {},
    body,
    socket: { remoteAddress: '127.0.0.1' },
    ...overrides,
  } as any;
}

test('厂商表：id 唯一、https、含自定义项', () => {
  assert.ok(LLM_PROVIDERS.length >= 8, '厂商太少，等于没做选择');
  const ids = new Set<string>();
  for (const provider of LLM_PROVIDERS) {
    assert.match(provider.id, /^[a-z0-9_-]+$/, `${provider.id} 不是合法 id`);
    assert.ok(!ids.has(provider.id), `厂商 id 重复：${provider.id}`);
    ids.add(provider.id);
    assert.ok(provider.label.trim(), `${provider.id} 缺 label`);
    if (provider.id === CUSTOM_PROVIDER_ID) {
      assert.equal(provider.baseUrl, '', '自定义厂商不该预填 baseUrl');
      continue;
    }
    assert.match(provider.baseUrl, /^https:\/\//, `${provider.id} 必须 https`);
    assert.ok(!provider.baseUrl.endsWith('/'), `${provider.id} baseUrl 不该带尾斜杠`);
  }
  assert.ok(ids.has(CUSTOM_PROVIDER_ID));
  // 仓库里实际用到的三家必须在表里
  for (const id of ['deepseek', 'moonshot', 'stepfun']) {
    assert.ok(ids.has(id), `缺少常用厂商 ${id}`);
  }
});

test('base URL 归一化：尾斜杠 / chat-completions / models 都吃', () => {
  assert.equal(normalizeBaseUrl(' https://api.moonshot.cn/v1/ '), 'https://api.moonshot.cn/v1');
  assert.equal(normalizeBaseUrl('https://api.deepseek.com/v1/chat/completions'), 'https://api.deepseek.com/v1');
  assert.equal(normalizeBaseUrl('https://api.deepseek.com/v1/models/'), 'https://api.deepseek.com/v1');
  assert.equal(normalizeBaseUrl(''), '');
  assert.equal(modelsUrlFor('https://api.moonshot.cn/v1'), 'https://api.moonshot.cn/v1/models');
});

test('按域名反查厂商，认不出就是自定义', () => {
  assert.equal(detectLlmProviderId('https://api.moonshot.cn/v1'), 'moonshot');
  assert.equal(detectLlmProviderId('https://api.deepseek.com/v1/chat/completions'), 'deepseek');
  assert.equal(detectLlmProviderId('https://llm.example.com/v1'), CUSTOM_PROVIDER_ID);
  assert.equal(detectLlmProviderId(''), CUSTOM_PROVIDER_ID);
  assert.equal(detectLlmProviderId('not a url'), CUSTOM_PROVIDER_ID);
  assert.deepEqual(providerFallbackModels('deepseek'), resolveLlmProvider('deepseek')?.models);
});

test('normalizeModelList：去重 + 排序 + 过滤空值', () => {
  assert.deepEqual(normalizeModelList(['b', 'a', 'b', '  ', 'c']), ['a', 'b', 'c']);
  assert.deepEqual(normalizeModelList([]), []);
});

test('listModels：GET {baseUrl}/models，带 Bearer，去重排序', async () => {
  const calls: { url: string; auth?: string }[] = [];
  const fetchImpl = (async (url: string, init: RequestInit) => {
    calls.push({ url, auth: (init.headers as Record<string, string>).Authorization });
    return new Response(
      JSON.stringify({ object: 'list', data: [{ id: 'kimi-k3' }, { id: 'kimi-k2' }, { id: 'kimi-k3' }] }),
      { status: 200 }
    );
  }) as unknown as typeof fetch;

  const result = await listModels({ baseUrl: 'https://api.moonshot.cn/v1/', apiKey: 'test-key' }, { fetchImpl });
  assert.equal(result.ok, true);
  assert.deepEqual(result.models, ['kimi-k2', 'kimi-k3']);
  assert.equal(result.provider, 'moonshot');
  assert.equal(result.keySource, 'draft');
  assert.equal(calls[0].url, 'https://api.moonshot.cn/v1/models');
  assert.equal(calls[0].auth, 'Bearer test-key');
});

test('listModels：认 models[].name 与裸数组两种形状', async () => {
  const named = await listModels(
    { baseUrl: 'https://api.example.com/v1', apiKey: 'test-key' },
    { fetchImpl: (async () => new Response(JSON.stringify({ models: [{ name: 'x-1' }, { name: 'x-2' }] }), { status: 200 })) as unknown as typeof fetch }
  );
  assert.deepEqual(named.models, ['x-1', 'x-2']);

  const bare = await listModels(
    { baseUrl: 'https://api.example.com/v1', apiKey: 'test-key' },
    { fetchImpl: (async () => new Response(JSON.stringify(['m1', 'm2']), { status: 200 })) as unknown as typeof fetch }
  );
  assert.deepEqual(bare.models, ['m1', 'm2']);
});

test('listModels：缺 key / 401 / 非 JSON / 空列表都如实报错', async () => {
  const okFetch = (async () => new Response('{"data":[]}', { status: 200 })) as unknown as typeof fetch;

  const noKey = await listModels({ baseUrl: 'https://api.example.com/v1' }, { fetchImpl: okFetch, env: {} });
  assert.equal(noKey.ok, false);
  assert.match(noKey.error ?? '', /Key/i);

  const unauthorized = await listModels(
    { baseUrl: 'https://api.example.com/v1', apiKey: 'test-key' },
    { fetchImpl: (async () => new Response('invalid api key', { status: 401 })) as unknown as typeof fetch }
  );
  assert.equal(unauthorized.ok, false);
  assert.equal(unauthorized.status, 401);
  assert.match(unauthorized.error ?? '', /invalid api key/);

  const notJson = await listModels(
    { baseUrl: 'https://api.example.com/v1', apiKey: 'test-key' },
    { fetchImpl: (async () => new Response('<html>nope</html>', { status: 200 })) as unknown as typeof fetch }
  );
  assert.equal(notJson.ok, false);
  assert.match(notJson.error ?? '', /JSON/);

  const empty = await listModels(
    { baseUrl: 'https://api.example.com/v1', apiKey: 'test-key' },
    { fetchImpl: (async () => new Response('{"data":[]}', { status: 200 })) as unknown as typeof fetch }
  );
  assert.equal(empty.ok, false);
  assert.match(empty.error ?? '', /没有返回任何模型/);
});

test('listModels：SSRF —— 明文 http / 内网 / 带账号密码全部拒绝', async () => {
  const fetchImpl = (async () => {
    throw new Error('不该发出请求');
  }) as unknown as typeof fetch;

  for (const baseUrl of [
    'http://api.example.com/v1',
    'https://127.0.0.1:8080/v1',
    'https://localhost/v1',
    'https://169.254.169.254/latest',
    'https://192.168.1.10/v1',
    'https://user:pass@api.example.com/v1',
  ]) {
    const result = await listModels({ baseUrl, apiKey: 'test-key' }, { fetchImpl });
    assert.equal(result.ok, false, `${baseUrl} 应被拒绝`);
  }
});

test('listModels：缺省 baseUrl 时回落到厂商默认端点', async () => {
  let requested = '';
  const result = await listModels(
    { provider: 'deepseek', apiKey: 'test-key' },
    {
      fetchImpl: (async (url: string) => {
        requested = url;
        return new Response('{"data":[{"id":"deepseek-chat"}]}', { status: 200 });
      }) as unknown as typeof fetch,
      env: {},
    }
  );
  assert.equal(result.ok, true);
  assert.equal(requested, 'https://api.deepseek.com/v1/models');
});

test('POST /api/settings?action=list-models：草稿 key 可用，不写盘', async () => {
  const original = globalThis.fetch;
  let authHeader = '';
  globalThis.fetch = (async (_url: string, init: RequestInit) => {
    authHeader = (init.headers as Record<string, string>).Authorization;
    return new Response(JSON.stringify({ data: [{ id: 'deepseek-chat' }, { id: 'deepseek-reasoner' }] }), { status: 200 });
  }) as unknown as typeof fetch;
  try {
    const res = mockRes();
    await settingsHandler(mockReq({ baseUrl: 'https://api.deepseek.com/v1', apiKey: 'test-key' }), res);
    assert.equal(res.statusCode, 200);
    assert.equal(res.body.ok, true);
    assert.deepEqual(res.body.models, ['deepseek-chat', 'deepseek-reasoner']);
    assert.equal(authHeader, 'Bearer test-key');
    assert.equal(JSON.stringify(res.body).includes('test-key'), false, '响应里不许回显 key');
  } finally {
    globalThis.fetch = original;
  }
});

test('POST /api/settings?action=list-models：公网来源必须鉴权', async () => {
  const res = mockRes();
  await settingsHandler(
    mockReq({ baseUrl: 'https://api.deepseek.com/v1', apiKey: 'test-key' }, { socket: { remoteAddress: '8.8.8.8' } }),
    res
  );
  assert.equal(res.statusCode, 403);
  assert.equal(res.body.error, 'FORBIDDEN');
});

test('POST /api/settings?action=list-models：Vercel 只读环境仍可导入（纯读）', async () => {
  const original = globalThis.fetch;
  globalThis.fetch = (async () =>
    new Response(JSON.stringify({ data: [{ id: 'kimi-k3' }] }), { status: 200 })) as unknown as typeof fetch;
  process.env.VERCEL = '1';
  try {
    const res = mockRes();
    await settingsHandler(mockReq({ baseUrl: 'https://api.moonshot.cn/v1', apiKey: 'test-key' }), res);
    assert.equal(res.statusCode, 200, '只读环境不该 501');
    assert.equal(res.body.ok, true);
  } finally {
    delete process.env.VERCEL;
    globalThis.fetch = original;
  }
});
