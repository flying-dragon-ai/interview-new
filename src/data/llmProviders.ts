/**
 * src/data/llmProviders.ts —— LLM 厂商注册表（前端与 API 共用）
 *
 * 设置页以前让用户自己填 base URL、自己抄模型名：抄错就是 404 / 400，且六个
 * `DEEPSEEK_*` 字段全摊在页面上（temperature / max_tokens / reasoning 属于调参，不该让人填）。
 * 这里把「OpenAI 兼容厂商」的 base URL、key 申请入口、离线兜底模型收敛成数据：
 * 页面选厂商 → 自动填 base URL → 点「导入模型」向该厂商 GET /models 拉真实列表。
 *
 * 只收 OpenAI 兼容协议（Bearer + POST /chat/completions + GET /models）。
 * 非兼容协议（Anthropic Messages、Gemini native）不在这里假装能接，走「自定义」填兼容网关。
 *
 * `models` 只是离线兜底（厂商 /models 需要额外权限或临时不可用时仍能选一个），
 * 真实可用列表以「导入模型」的结果为准。
 */

export interface LlmProvider {
  id: string;
  label: string;
  /** 归一化后的 base URL（到 /v1 这一层，不含 /chat/completions） */
  baseUrl: string;
  /** 离线兜底模型（不做保证，仅为可选项） */
  models: string[];
  /** key 申请 / 控制台入口 */
  keyUrl?: string;
  /** 端点差异、模型命名规则等需要人看一眼的说明 */
  note?: string;
}

/** 自定义厂商：baseUrl 由用户填 */
export const CUSTOM_PROVIDER_ID = 'custom';

export const LLM_PROVIDERS: LlmProvider[] = [
  {
    id: 'deepseek',
    label: 'DeepSeek 官方',
    baseUrl: 'https://api.deepseek.com/v1',
    models: ['deepseek-chat', 'deepseek-reasoner'],
    keyUrl: 'https://platform.deepseek.com/api_keys',
  },
  {
    id: 'moonshot',
    label: 'Moonshot / Kimi',
    baseUrl: 'https://api.moonshot.cn/v1',
    models: ['kimi-k3', 'kimi-k2.6', 'kimi-k2.7-code', 'kimi-k2.7-code-highspeed'],
    keyUrl: 'https://platform.moonshot.cn/console/api-keys',
    note: '推理模型只接受 temperature=1；思考链长，必要时配 DEEPSEEK_REASONING=low',
  },
  {
    id: 'minimax',
    label: 'MiniMax',
    baseUrl: 'https://api.minimax.chat/v1',
    models: ['MiniMax-M2.7-highspeed', 'MiniMax-M3', 'MiniMax-M2.5-highspeed'],
    keyUrl: 'https://platform.minimax.chat/',
    note: '思考链直接写在 content 里（<think>…</think>），服务端已过滤；M2 已下线，用 M2.5 以上',
  },
  {
    id: 'stepfun',
    label: 'StepFun 阶跃星辰',
    baseUrl: 'https://api.stepfun.com/step_plan/v1',
    models: ['step-5-preview'],
    keyUrl: 'https://platform.stepfun.com/interface-key',
    note: '文本走 /step_plan/v1，与语音共用同一把 key',
  },
  {
    id: 'zhipu',
    label: '智谱 GLM',
    baseUrl: 'https://open.bigmodel.cn/api/paas/v4',
    models: [],
    keyUrl: 'https://bigmodel.cn/usercenter/apikeys',
  },
  {
    id: 'dashscope',
    label: '阿里云百炼 / 通义千问',
    baseUrl: 'https://dashscope.aliyuncs.com/compatible-mode/v1',
    models: [],
    keyUrl: 'https://bailian.console.aliyun.com/',
    note: '必须走 compatible-mode 兼容层',
  },
  {
    id: 'volcengine',
    label: '火山方舟（豆包）',
    baseUrl: 'https://ark.cn-beijing.volces.com/api/v3',
    models: [],
    keyUrl: 'https://console.volcengine.com/ark',
    note: '模型名是控制台创建的推理接入点 ID（ep-…）',
  },
  {
    id: 'siliconflow',
    label: '硅基流动 SiliconFlow',
    baseUrl: 'https://api.siliconflow.cn/v1',
    models: [],
    keyUrl: 'https://cloud.siliconflow.cn/account/ak',
  },
  {
    id: 'openrouter',
    label: 'OpenRouter',
    baseUrl: 'https://openrouter.ai/api/v1',
    models: [],
    keyUrl: 'https://openrouter.ai/keys',
    note: '模型名带厂商前缀（vendor/model）',
  },
  {
    id: 'openai',
    label: 'OpenAI',
    baseUrl: 'https://api.openai.com/v1',
    models: [],
    keyUrl: 'https://platform.openai.com/api-keys',
  },
  {
    id: CUSTOM_PROVIDER_ID,
    label: '自定义 / 其它 OpenAI 兼容端点',
    baseUrl: '',
    models: [],
    note: '填到 /v1 的 base URL，必须支持 GET /models 才能导入',
  },
];

const BY_ID = new Map(LLM_PROVIDERS.map((provider) => [provider.id, provider]));

export function resolveLlmProvider(id: string | null | undefined): LlmProvider | undefined {
  if (!id) return undefined;
  return BY_ID.get(id.trim());
}

/**
 * base URL 归一化：
 * - 去掉首尾空白与尾部斜杠
 * - 允许用户直接粘 `.../chat/completions`（照抄厂商文档时最常见）
 * - 允许粘 `.../models`
 */
export function normalizeBaseUrl(raw: string | null | undefined): string {
  const trimmed = (raw ?? '').trim();
  if (!trimmed) return '';
  return trimmed
    .replace(/\/+$/, '')
    .replace(/\/chat\/completions$/i, '')
    .replace(/\/models$/i, '')
    .replace(/\/+$/, '');
}

/** 模型列表地址：{baseUrl}/models */
export function modelsUrlFor(baseUrl: string, modelsPath = '/models'): string {
  const base = normalizeBaseUrl(baseUrl);
  const suffix = modelsPath.startsWith('/') ? modelsPath : `/${modelsPath}`;
  return `${base}${suffix}`;
}

/** 按 host 反查厂商（用户改了 base URL 时用来把下拉框对齐过去） */
export function detectLlmProviderId(baseUrl: string | null | undefined): string {
  const raw = normalizeBaseUrl(baseUrl);
  if (!raw) return CUSTOM_PROVIDER_ID;
  let host = '';
  try {
    host = new URL(raw).hostname.toLowerCase();
  } catch {
    return CUSTOM_PROVIDER_ID;
  }
  for (const provider of LLM_PROVIDERS) {
    if (!provider.baseUrl) continue;
    let providerHost = '';
    try {
      providerHost = new URL(provider.baseUrl).hostname.toLowerCase();
    } catch {
      continue;
    }
    if (host === providerHost) return provider.id;
  }
  return CUSTOM_PROVIDER_ID;
}

/** 该厂商的离线兜底模型（导入失败时下拉框不空） */
export function providerFallbackModels(id: string | null | undefined): string[] {
  return resolveLlmProvider(id)?.models ?? [];
}
