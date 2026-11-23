import React, { useCallback, useEffect, useMemo, useState } from 'react';
import {
import {
  getSettings,
  saveSettings,
  importModels,
  type SettingsEntry,
  type SettingsField,
  type SettingsSnapshot,
} from '../src/settings';
import {
  LLM_PROVIDERS,
  detectLlmProviderId,
  providerFallbackModels,
  resolveLlmProvider,
} from '../data/llmProviders';

/**
 * 服务端密钥配置弹窗
 *
 * 只负责「填 → 存 → 看状态」。密钥永不回显明文：
 * 已配置的项只显示掩码（如 sk-a••••••9f2c），输入框留空表示"不改"。
 * 保存后服务端立即把值写进 process.env，无需重启 dev server。
 */

interface SettingsModalProps {
  open: boolean;
  onClose: () => void;
}

const TOKEN_STORAGE_KEY = 'lgd.settings.token';

function readStoredToken(): string {
  try {
    return sessionStorage.getItem(TOKEN_STORAGE_KEY) ?? '';
  } catch {
    return '';
  }
}

function storeToken(token: string): void {
  try {
    if (token) sessionStorage.setItem(TOKEN_STORAGE_KEY, token);
    else sessionStorage.removeItem(TOKEN_STORAGE_KEY);
  } catch {
    // 隐私模式下 sessionStorage 可能不可用，忽略
  }
}

function sourceLabel(entry: SettingsEntry | undefined): string {
  if (!entry || !entry.configured) return '未配置';
  return entry.source === 'runtime' ? '已配置 · 页面' : '已配置 · 环境变量';
}

const SettingsModal: React.FC<SettingsModalProps> = ({ open, onClose }) => {
  const [snapshot, setSnapshot] = useState<SettingsSnapshot | null>(null);
  const [loading, setLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [activeGroupId, setActiveGroupId] = useState<string>('llm');
  const [drafts, setDrafts] = useState<Record<string, string>>({});
  const [saving, setSaving] = useState(false);
  const [notice, setNotice] = useState<string | null>(null);
  const [token, setToken] = useState<string>(() => readStoredToken());
  const [tokenInput, setTokenInput] = useState('');
  const [importing, setImporting] = useState(false);
  const [importNote, setImportNote] = useState<{ tone: 'ok' | 'error'; text: string } | null>(null);
  const [models, setModels] = useState<string[]>([]);

  const load = useCallback(
    async (withToken?: string) => {
      setLoading(true);
      setError(null);
      try {
        const data = await getSettings(withToken ?? token);
        if (!data) {
          setError('设置接口无响应（/api/settings）');
          return;
        }
        setSnapshot(data);
        // 模型下拉的候选：已保存的模型 + 该厂商的离线兜底（导入成功后再覆盖成真实列表）
        const savedModel = data.entries.DEEPSEEK_MODEL?.preview?.trim() ?? '';
        const savedProvider =
          data.entries.LLM_PROVIDER?.preview?.trim() ||
          detectLlmProviderId(data.entries.DEEPSEEK_BASE_URL?.preview ?? '');
        setModels(
          [...new Set([savedModel, ...providerFallbackModels(savedProvider)].filter(Boolean))]
        );
        if (data.groups.length > 0 && !data.groups.some((group) => group.id === activeGroupId)) {
          setActiveGroupId(data.groups[0].id);
        }
      } catch (err: unknown) {
        setError(err instanceof Error ? err.message : String(err));
      } finally {
        setLoading(false);
      }
    },
    // activeGroupId 只用于兜底切换，不参与请求
    // eslint-disable-next-line react-hooks/exhaustive-deps
    [token]
  );

  useEffect(() => {
    if (!open) return;
    setDrafts({});
    setNotice(null);
    setImportNote(null);
    void load();
  }, [open, load]);

  const activeGroup = useMemo(
    () => snapshot?.groups.find((group) => group.id === activeGroupId) ?? snapshot?.groups[0] ?? null,
    [snapshot, activeGroupId]
  );

  const dirtyKeys = useMemo(() => Object.keys(drafts), [drafts]);

  /** 草稿优先，其次已保存值（非密钥项的 preview 就是原值） */
  const valueOf = (key: string) => drafts[key] ?? snapshot?.entries[key]?.preview ?? '';
  const providerId =
    valueOf('LLM_PROVIDER') || (valueOf('DEEPSEEK_BASE_URL') ? detectLlmProviderId(valueOf('DEEPSEEK_BASE_URL')) : '');
  const currentModel = valueOf('DEEPSEEK_MODEL');
  const activeProvider = resolveLlmProvider(providerId);
  const modelOptions = useMemo(() => {
    const list = [...models];
    if (currentModel && !list.includes(currentModel)) list.unshift(currentModel);
    return list;
  }, [models, currentModel]);

  if (!open) return null;

  const setDraft = (key: string, value: string) => {
    setDrafts((prev) => ({ ...prev, [key]: value }));
    setNotice(null);
  };

  const clearDraft = (key: string) => {
    setDrafts((prev) => {
      const next = { ...prev };
      delete next[key];
      return next;
    });
  };

  const handleSave = async () => {
    if (dirtyKeys.length === 0) return;
    setSaving(true);
    setError(null);
    setNotice(null);
    try {
      const result = await saveSettings(drafts, token);
      setSnapshot((prev) => (prev ? { ...prev, entries: result.entries } : prev));
      setDrafts({});
      setNotice(
        result.changed.length > 0
          ? `已保存 ${result.changed.length} 项：${result.changed.join('、')}`
          : '没有变化'
      );
      // 刚设置了设置页令牌：立刻用它，否则下一次请求会被 403
      const newToken = drafts.SETTINGS_ADMIN_TOKEN;
      if (newToken) {
        setToken(newToken);
        storeToken(newToken);
        setTokenInput('');
      }
    } catch (err: unknown) {
      setError(err instanceof Error ? err.message : String(err));
    } finally {
      setSaving(false);
    }
  };

  const handleTokenSubmit = async () => {
    const value = tokenInput.trim();
    if (!value) return;
    setToken(value);
    storeToken(value);
    setTokenInput('');
    await load(value);
  };

  /** 换厂商：自动填 base URL + 该厂商的兜底模型，清掉上一家的导入结果 */
  const handleProviderChange = (id: string) => {
    setDraft('LLM_PROVIDER', id);
    const picked = resolveLlmProvider(id);
    if (picked?.baseUrl) setDraft('DEEPSEEK_BASE_URL', picked.baseUrl);
    setModels(picked?.models ?? []);
    setImportNote(null);
  };

  /**
   * 导入模型：把草稿 baseUrl / key 交给服务端打一次厂商 GET /models。
   * 不保存也能用 —— 先看清这家到底有哪些模型，再决定存不存。
   */
  const handleImportModels = async () => {
    setImporting(true);
    setImportNote(null);
    try {
      const result = await importModels(
        {
          baseUrl: drafts.DEEPSEEK_BASE_URL || snapshot?.entries.DEEPSEEK_BASE_URL?.preview || undefined,
          apiKey: drafts.DEEPSEEK_API_KEY || undefined,
          provider: providerId || undefined,
        },
        token
      );
      const list = result.models.length > 0 ? result.models : result.fallbackModels;
      setModels(list);
      if (result.ok) {
        setImportNote({ tone: 'ok', text: `导入 ${result.models.length} 个模型 · ${result.latencyMs}ms` });
        if (list.length > 0 && !list.includes(currentModel)) setDraft('DEEPSEEK_MODEL', list[0]);
      } else {
        setImportNote({ tone: 'error', text: result.error ?? '导入失败' });
      }
    } catch (err: unknown) {
      setImportNote({ tone: 'error', text: err instanceof Error ? err.message : String(err) });
    } finally {
      setImporting(false);
    }
  };

  const renderField = (field: SettingsField) => {
    const entry = snapshot?.entries[field.key];
    const dirty = Object.prototype.hasOwnProperty.call(drafts, field.key);
    const value = drafts[field.key] ?? '';
    const configured = entry?.configured ?? false;

    return (
      <div key={field.key} className="space-y-1.5">
        <div className="flex items-center justify-between gap-2">
          <label className="text-xs text-ink flex items-center gap-2 min-w-0">
            <span className="truncate">{field.label}</span>
            <code className="text-xs text-muted truncate">{field.key}</code>
          </label>
          <span
            className={`glass-chip text-xs px-2 py-0.5 shrink-0 ${
              configured ? 'badge-success' : 'badge-warning'
            }`}
          >
            {sourceLabel(entry)}
          </span>
        </div>

        {field.hint && <p className="text-xs text-muted leading-snug">{field.hint}</p>}

        <div className="flex items-center gap-2">
          <input
            className="glass-input flex-1 px-3 py-2 text-sm font-mono"
            type={field.secret ? 'password' : 'text'}
            value={value}
            onChange={(event) => setDraft(field.key, event.target.value)}
            placeholder={entry?.preview ?? field.placeholder ?? '未配置'}
            autoComplete="off"
            spellCheck={false}
          />
          {dirty ? (
            <button
              type="button"
              onClick={() => clearDraft(field.key)}
              className="glass-btn-ghost text-xs px-2 py-1 shrink-0"
              title="撤销这次修改"
            >
              撤销
            </button>
          ) : (
            <button
              type="button"
              onClick={() => setDraft(field.key, '')}
              className="glass-btn-ghost text-xs px-2 py-1 shrink-0"
              title="清除页面配置，回落到 .env.local"
              disabled={!configured || entry?.source !== 'runtime'}
            >
              清除
            </button>
          )}
        </div>

        {dirty && (
          <p className="text-xs text-brand/80">
            {value === '' ? '将清除页面配置，回落到环境变量' : '待保存'}
          </p>
        )}
      </div>
    );
  };

  return (
    <div className="glass-modal-backdrop" onClick={onClose} role="presentation">
      <div
        className="glass-modal p-5 md:p-6 max-w-3xl w-full mx-4 max-h-[92vh] flex flex-col"
        onClick={(event) => event.stopPropagation()}
        role="dialog"
        aria-modal="true"
        aria-label="服务端配置"
      >
        <div className="flex items-start justify-between mb-3 shrink-0">
          <div>
            <h2 className="text-lg font-semibold text-ink">服务端配置</h2>
            <p className="text-xs text-muted mt-1">
              <span title={snapshot?.configFile ?? undefined}>
                填完即生效，写入 {(snapshot?.configFile ?? '.runtime-config.json').split(/[\\/]/).pop()}，无需重启
              </span>
            </p>
          </div>
          <button onClick={onClose} className="glass-btn-ghost text-sm px-2 py-1" aria-label="关闭">
            ✕
          </button>
        </div>

        {snapshot && !snapshot.writable && (
          <div className="glass-chip badge-warning text-xs px-3 py-2 mb-3 block shrink-0">
            {snapshot.reason ?? '当前环境不可写'}
          </div>
        )}

        {snapshot && snapshot.tokenRequired && !snapshot.authorized && (
          <div className="glass-chip badge-warning text-xs px-3 py-2 mb-3 block shrink-0 space-y-2">
            <div>{snapshot.authReason ?? '需要设置页令牌'}</div>
            <div className="flex items-center gap-2">
              <input
                className="glass-input flex-1 px-3 py-1.5 text-xs font-mono"
                type="password"
                value={tokenInput}
                onChange={(event) => setTokenInput(event.target.value)}
                placeholder="SETTINGS_ADMIN_TOKEN"
                autoComplete="off"
              />
              <button
                type="button"
                onClick={handleTokenSubmit}
                className="glass-btn text-xs px-2 py-1 shrink-0"
              >
                验证
              </button>
            </div>
          </div>
        )}

        {error && (
          <div className="glass-chip badge-danger text-xs px-3 py-2 mb-3 block shrink-0">{error}</div>
        )}
        {notice && (
          <div className="glass-chip badge-success text-xs px-3 py-2 mb-3 block shrink-0">{notice}</div>
        )}

        {loading && !snapshot && <p className="text-sm text-muted py-10 text-center">加载中…</p>}

        {snapshot && (
          <div className="flex-1 min-h-0 flex flex-col md:flex-row gap-4">
            <div className="flex md:flex-col gap-1.5 overflow-x-auto md:overflow-visible shrink-0 md:w-36 scrollbar-hide">
              {snapshot.groups.map((group) => {
                const active = group.id === activeGroup?.id;
                const missing = group.fields.filter(
                  (field) => field.secret && !snapshot.entries[field.key]?.configured
                ).length;
                return (
                  <button
                    key={group.id}
                    type="button"
                    onClick={() => setActiveGroupId(group.id)}
                    className={`text-left text-xs px-3 py-2 rounded-xl whitespace-nowrap transition-colors ${
                      active ? 'glass-selected text-ink' : 'text-muted hover:text-ink'
                    }`}
                  >
                    {group.title}
                    {missing > 0 && <span className="ml-1 text-xs text-warning">·{missing}</span>}
                  </button>
                );
              })}
            </div>

            <div className="flex-1 min-h-0 overflow-y-auto glass-scroll pr-1 pb-2 space-y-3">
              {activeGroup && (
                <>
                  <p className="text-xs text-muted leading-relaxed">{activeGroup.description}</p>
                  {activeGroup.id === 'llm' ? (
                    <div className="space-y-3">
                      <div className="space-y-1.5">
                        <div className="flex items-center justify-between gap-2">
                          <label className="text-xs text-ink flex items-center gap-2 min-w-0">
                            <span>厂商</span>
                            <code className="text-xs text-muted truncate">LLM_PROVIDER</code>
                          </label>
                          <span
                            className={`glass-chip text-xs px-2 py-0.5 shrink-0 ${
                              snapshot.entries.LLM_PROVIDER?.configured ? 'badge-success' : 'badge-warning'
                            }`}
                          >
                            {sourceLabel(snapshot.entries.LLM_PROVIDER)}
                          </span>
                        </div>
                        <select
                          className="glass-input w-full px-3 py-2 text-sm"
                          value={providerId}
                          onChange={(event) => handleProviderChange(event.target.value)}
                        >
                          <option value="">未选择</option>
                          {LLM_PROVIDERS.map((provider) => (
                            <option key={provider.id} value={provider.id}>
                              {provider.label}
                            </option>
                          ))}
                        </select>
                        {activeProvider?.note && (
                          <p className="text-xs text-muted leading-snug">{activeProvider.note}</p>
                        )}
                        {activeProvider?.keyUrl && (
                          <a
                            className="text-xs text-brand/80 underline"
                            href={activeProvider.keyUrl}
                            target="_blank"
                            rel="noreferrer"
                          >
                            打开控制台申请 / 查看 Key
                          </a>
                        )}
                      </div>

                      {activeGroup.fields
                        .filter((field) => field.key !== 'LLM_PROVIDER' && field.key !== 'DEEPSEEK_MODEL')
                        .map(renderField)}

                      <div className="space-y-1.5">
                        <div className="flex items-center justify-between gap-2">
                          <label className="text-xs text-ink flex items-center gap-2 min-w-0">
                            <span>模型</span>
                            <code className="text-xs text-muted truncate">DEEPSEEK_MODEL</code>
                          </label>
                          <span
                            className={`glass-chip text-xs px-2 py-0.5 shrink-0 ${
                              currentModel ? 'badge-success' : 'badge-warning'
                            }`}
                          >
                            {currentModel || '未选择'}
                          </span>
                        </div>
                        <div className="flex items-center gap-2">
                          <select
                            className="glass-input flex-1 px-3 py-2 text-sm font-mono"
                            value={currentModel}
                            onChange={(event) => setDraft('DEEPSEEK_MODEL', event.target.value)}
                          >
                            <option value="">未选择</option>
                            {modelOptions.map((id) => (
                              <option key={id} value={id}>
                                {id}
                              </option>
                            ))}
                          </select>
                          <button
                            type="button"
                            onClick={handleImportModels}
                            disabled={importing}
                            className="glass-btn text-xs px-3 py-2 shrink-0 disabled:opacity-50"
                          >
                            {importing ? '导入中…' : '导入模型'}
                          </button>
                        </div>
                        {importNote ? (
                          <p
                            className={`text-xs leading-snug ${
                              importNote.tone === 'ok' ? 'text-brand/80' : 'text-warning'
                            }`}
                          >
                            {importNote.text}
                          </p>
                        ) : (
                          <p className="text-xs text-muted leading-snug">
                            先填 Key 再点「导入模型」，列表来自厂商 GET /models；没保存也能试
                          </p>
                        )}
                      </div>
                    </div>
                  ) : (
                    activeGroup.fields.map(renderField)
                  )}
                </>
              )}
            </div>
          </div>
        )}

        <div className="flex items-center justify-between gap-3 mt-4 pt-3 border-t border-line shrink-0">
          <span className="text-xs text-muted">
            {dirtyKeys.length > 0 ? `${dirtyKeys.length} 项待保存` : '密钥只存服务端，前端不持有'}
          </span>
          <div className="flex items-center gap-2">
            <button
              type="button"
              onClick={() => setDrafts({})}
              disabled={dirtyKeys.length === 0 || saving}
              className="glass-btn-ghost text-sm px-3 py-1.5 disabled:opacity-40"
            >
              重置
            </button>
            <button
              type="button"
              onClick={handleSave}
              disabled={dirtyKeys.length === 0 || saving || !snapshot?.writable}
              className="glass-btn-primary text-sm px-4 py-1.5 disabled:opacity-40"
            >
              {saving ? '保存中…' : '保存'}
            </button>
          </div>
        </div>
      </div>
    </div>
  );
};

export default SettingsModal;
