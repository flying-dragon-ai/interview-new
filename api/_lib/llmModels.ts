import {
  CUSTOM_PROVIDER_ID,
  detectLlmProviderId,
  modelsUrlFor,
  normalizeBaseUrl,
  providerFallbackModels,
  resolveLlmProvider,
} from '../../src/data/llmProviders.ts';

/**
 * 「导入模型」的服务端实现。
 *
 * 一次 GET {baseUrl}/models，把厂商真实可用的模型列表拿回来给设置页选。
 * 为什么放服务端：前端不持 key（C9），而且浏览器直连厂商端点会被 CORS 挡。
 *
 * 三条硬约束：
 * 1. 只打 https 公网地址（拒绝内网 / 回环 / 明文 http）——这是用户可填的 URL，必须防 SSRF。
 * 2. key 只走 Authorization 头，绝不进日志、绝不回显。
 * 3. 上游返回什么形状都尽量认（OpenAI 的 data[].id、vLLM 的 models[].name、纯数组…），
 *    但认不出来就如实报错，不编造模型名。
 */

const DEFAULT_TIMEOUT_MS = 15_000;
const MAX_MODELS = 300;

export interface ListModelsInput {
  /** 页面草稿里的 base URL（优先于已保存配置） */
  baseUrl?: string;
  /** 页面草稿里的 key（优先于环境变量） */
  apiKey?: string;
  /** 厂商 id；baseUrl 缺失时用它的默认端点 */
  provider?: string;
}

export interface ListModelsDeps {
  fetchImpl?: typeof fetch;
  timeoutMs?: number;
  env?: Record<string, string | undefined>;
}

export interface ListModelsResult {
  ok: boolean;
  baseUrl: string;
  provider: string;
  models: string[];
  /** 离线兜底模型：导入失败时页面仍可展示这些候选 */
  fallbackModels: string[];
  status?: number;
  latencyMs: number;
  keySource: 'draft' | 'env' | 'none';
  error?: string;
}

/** 内网 / 回环 / 链路本地 / 云元数据地址 */
function isBlockedHost(hostname: string): boolean {
  const host = hostname.replace(/^\[|\]$/g, '').toLowerCase();
  if (!host) return true;
  if (host === 'localhost' || host.endsWith('.localhost') || host.endsWith('.internal')) return true;
  if (host === '::1' || host === '0:0:0:0:0:0:0:1') return true;
  if (/^f[cd][0-9a-f]{2}:/i.test(host) || /^fe[89ab][0-9a-f]:/i.test(host)) return true;
  const v4 = /^(\d{1,3})\.(\d{1,3})\.(\d{1,3})\.(\d{1,3})$/.exec(host);
  if (!v4) return false;
  const [a, b] = [Number(v4[1]), Number(v4[2])];
  if (a === 10 || a === 127 || a === 0) return true;
  if (a === 169 && b === 254) return true; // 云元数据 169.254.169.254
  if (a === 192 && b === 168) return true;
  if (a === 172 && b >= 16 && b <= 31) return true;
  return false;
}

/** 校验并返回可请求的 URL；不合规直接抛，调用方转成 ok:false */
function assertPublicEndpoint(rawUrl: string): URL {
  let parsed: URL;
  try {
    parsed = new URL(rawUrl);
  } catch {
    throw new Error(`base URL 不合法：${rawUrl}`);
  }
  if (parsed.protocol !== 'https:') {
    throw new Error('base URL 必须是 https（明文 http 会把 key 暴露在链路上）');
  }
  if (parsed.username || parsed.password) {
    throw new Error('base URL 不能带账号密码');
  }
  if (isBlockedHost(parsed.hostname)) {
    throw new Error(`base URL 指向内网地址（${parsed.hostname}），已拒绝`);
  }
  return parsed;
}

/** 从各种厂商返回形状里收集模型 id */
function collectModelIds(value: unknown, out: string[], depth = 0): void {
  if (depth > 6 || value == null) return;
  if (typeof value === 'string') {
    const id = value.trim();
    if (id) out.push(id);
    return;
  }
  if (Array.isArray(value)) {
    for (const item of value) collectModelIds(item, out, depth + 1);
    return;
  }
  if (typeof value !== 'object') return;
  const obj = value as Record<string, unknown>;
  const direct = [obj.id, obj.name, obj.model, obj.model_id].find((v): v is string => typeof v === 'string' && v.trim() !== '');
  if (direct) out.push(direct.trim());
  for (const key of ['data', 'models', 'result', 'items', 'list', 'model_list']) {
    if (key in obj) collectModelIds(obj[key], out, depth + 1);
  }
}

/** 去重 + 稳定排序 + 截断 */
export function normalizeModelList(ids: string[]): string[] {
  const unique = new Map<string, string>();
  for (const raw of ids) {
    const id = raw.trim();
    if (!id || id.length > 200) continue;
    if (!unique.has(id)) unique.set(id, id);
  }
  return [...unique.values()].sort((a, b) => a.localeCompare(b, 'en')).slice(0, MAX_MODELS);
}

function readEnv(env: Record<string, string | undefined>, key: string): string {
  return (env[key] ?? '').trim();
}

export async function listModels(input: ListModelsInput = {}, deps: ListModelsDeps = {}): Promise<ListModelsResult> {
  const env = deps.env ?? process.env;
  const started = Date.now();
  const providerId = input.provider?.trim() || detectLlmProviderId(input.baseUrl ?? '');
  const provider = resolveLlmProvider(providerId);
  const baseUrl = normalizeBaseUrl(input.baseUrl || readEnv(env, 'DEEPSEEK_BASE_URL') || provider?.baseUrl || '');
  const draftKey = (input.apiKey ?? '').trim();
  const envKey = readEnv(env, 'DEEPSEEK_API_KEY');
  const apiKey = draftKey || envKey;
  const keySource: ListModelsResult['keySource'] = draftKey ? 'draft' : envKey ? 'env' : 'none';
  const fallbackModels = providerFallbackModels(providerId === CUSTOM_PROVIDER_ID ? detectLlmProviderId(baseUrl) : providerId);

  const fail = (error: string, extra: Partial<ListModelsResult> = {}): ListModelsResult => ({
    ok: false,
    baseUrl,
    provider: providerId,
    models: [],
    fallbackModels,
    latencyMs: Date.now() - started,
    keySource,
    error,
    ...extra,
  });

  if (!baseUrl) return fail('请先填 Base URL');
  if (!apiKey) return fail('请先填 API Key（或配置服务端 DEEPSEEK_API_KEY）');

  const endpoint = modelsUrlFor(baseUrl);
  try {
    assertPublicEndpoint(endpoint);
  } catch (error) {
    return fail(error instanceof Error ? error.message : String(error));
  }

  const fetchImpl = deps.fetchImpl ?? fetch;
  const timeoutMs = deps.timeoutMs ?? DEFAULT_TIMEOUT_MS;
  const controller = new AbortController();
  const timer = setTimeout(() => controller.abort(), timeoutMs);
  try {
    const res = await fetchImpl(endpoint, {
      method: 'GET',
      headers: { Authorization: `Bearer ${apiKey}`, Accept: 'application/json' },
      signal: controller.signal,
    });
    const text = await res.text();
    if (!res.ok) {
      // 上游错误正文最多回 300 字，足以定位（多数厂商会写清 key 无效 / 无权限）
      return fail(text.slice(0, 300) || `HTTP ${res.status}`, { status: res.status });
    }
    let parsed: unknown = null;
    try {
      parsed = JSON.parse(text);
    } catch {
      return fail('上游返回的不是 JSON，无法解析模型列表（该端点可能不兼容 GET /models）', { status: res.status });
    }
    const ids: string[] = [];
    collectModelIds(parsed, ids);
    const models = normalizeModelList(ids);
    if (models.length === 0) {
      return fail('上游没有返回任何模型（GET /models 可能需要额外权限，或模型名来自控制台）', { status: res.status });
    }
    return {
      ok: true,
      baseUrl,
      provider: providerId,
      models,
      fallbackModels,
      status: res.status,
      latencyMs: Date.now() - started,
      keySource,
    };
  } catch (error) {
    const message = error instanceof Error ? error.message : String(error);
    return fail(/abort/i.test(message) ? `请求超时（${timeoutMs}ms）` : message);
  } finally {
    clearTimeout(timer);
  }
}
