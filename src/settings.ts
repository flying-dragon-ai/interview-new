/**
 * 服务端密钥配置 —— 前端客户端
 *
 * 后端统一入口：/api/settings
 * 密钥永不回传明文：未授权时连掩码都不给，只回 configured 布尔。
 */

const API_BASE = '/api';

export interface SettingsField {
  key: string;
  label: string;
  hint?: string;
  secret?: boolean;
  placeholder?: string;
}

export interface SettingsGroup {
  id: string;
  title: string;
  description: string;
  fields: SettingsField[];
}

export type ConfigSource = 'runtime' | 'env' | 'none';

export interface SettingsEntry {
  key: string;
  configured: boolean;
  source: ConfigSource;
  preview: string | null;
}

export interface SettingsSnapshot {
  writable: boolean;
  reason: string | null;
  authorized: boolean;
  authReason: string | null;
  tokenRequired: boolean;
  configFile: string | null;
  groups: SettingsGroup[];
  entries: Record<string, SettingsEntry>;
}

export interface SaveSettingsResult {
  ok: boolean;
  changed: string[];
  entries: Record<string, SettingsEntry>;
}

export interface LlmProbeResult {
  ok: boolean;
  status?: number;
  latencyMs?: number;
  baseUrl?: string;
  model?: string;
  modelAvailable?: boolean | null;
  models?: string[];
  error?: string;
}

async function parseJson<T>(res: Response): Promise<T | null> {
  const text = await res.text();
  if (!text) return null;
  try {
    return JSON.parse(text) as T;
  } catch {
    return null;
  }
}

function authHeaders(token?: string): Record<string, string> {
  return token ? { 'x-admin-token': token } : {};
}

export async function getSettings(token?: string): Promise<SettingsSnapshot | null> {
  const res = await fetch(`${API_BASE}/settings`, {
    method: 'GET',
    headers: authHeaders(token),
    cache: 'no-store',
  });
  return parseJson<SettingsSnapshot>(res);
}

export async function saveSettings(
  values: Record<string, string>,
  token?: string
): Promise<SaveSettingsResult> {
  const res = await fetch(`${API_BASE}/settings`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', ...authHeaders(token) },
    body: JSON.stringify({ values }),
  });
  const data = await parseJson<SaveSettingsResult & { message?: string; error?: string }>(res);
  if (!res.ok || !data) {
    throw new Error(data?.message ?? data?.error ?? `保存失败（HTTP ${res.status}）`);
  }
  return data;
}

export async function testLlm(token?: string): Promise<LlmProbeResult> {
  const res = await fetch(`${API_BASE}/settings?action=test-llm`, {
    method: 'POST',
    headers: authHeaders(token),
  });
  const data = await parseJson<LlmProbeResult & { message?: string }>(res);
  if (!data) throw new Error(`探活失败（HTTP ${res.status}）`);
  return data;
}

/** 导入模型结果（服务端 GET {baseUrl}/models 的归一化输出） */
export interface ImportModelsResult {
  ok: boolean;
  baseUrl: string;
  provider: string;
  models: string[];
  /** 离线兜底候选（导入失败时仍可展示） */
  fallbackModels: string[];
  status?: number;
  latencyMs: number;
  keySource: 'draft' | 'env' | 'none';
  error?: string;
}

/**
 * 导入模型：把页面上的草稿 baseUrl / key 交给服务端探一次 GET /models。
 * 不落盘 —— 用户可以先看清列表再保存，也不会因为探测失败污染已保存配置。
 */
export async function importModels(
  input: { baseUrl?: string; apiKey?: string; provider?: string },
  token?: string
): Promise<ImportModelsResult> {
  const res = await fetch(`${API_BASE}/settings?action=list-models`, {
    method: 'POST',
    headers: { 'Content-Type': 'application/json', ...authHeaders(token) },
    body: JSON.stringify(input),
  });
  const data = await parseJson<ImportModelsResult & { message?: string }>(res);
  if (!data) {
    throw new Error(
      res.status === 403
        ? '没有权限探测模型列表（未设 SETTINGS_ADMIN_TOKEN 时只允许本机 / 内网）'
        : `导入模型失败（HTTP ${res.status}）`
    );
  }
  return data;
}
