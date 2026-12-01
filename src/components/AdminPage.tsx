import React, { useEffect } from 'react';
import SettingsModal from './SettingsModal';

/**
 * 管理后台（/admin）
 *
 * 用户配置页只有 LLM 文本与语音；支付宝、数据库、安全令牌只在这里维护。
 * 页面本身不藏 key：真正的门禁在 /api/settings?scope=admin（SETTINGS_ADMIN_TOKEN
 * 或本机 / 内网），未授权时连配置分组都拿不到。
 */

const AdminPage: React.FC = () => {
  // /admin、/repo/admin、/admin/ 都回落到应用根；?admin=1 也要去掉参数
  const homeUrl = new URL(window.location.href);
  homeUrl.searchParams.delete('admin');
  homeUrl.pathname = homeUrl.pathname.replace(/\/admin\/?$/, '/') || '/';
  homeUrl.hash = '';
  const home = homeUrl.href;

  useEffect(() => {
    document.title = '管理后台 · AI 面试练习';
  }, []);

  return (
    <div className="product-app min-h-screen">
      <div className="max-w-5xl mx-auto px-4 py-6 md:py-10">
        <header className="flex items-start justify-between gap-4 mb-4">
          <div>
            <h1 className="text-xl md:text-2xl font-bold text-ink">管理后台</h1>
            <p className="text-xs text-muted mt-1">
              部署级配置：支付宝、数据库、安全令牌，以及 LLM 文本 / 语音。
            </p>
          </div>
          <a href={home} className="glass-btn-ghost text-xs md:text-sm px-3 py-1.5 whitespace-nowrap">
            返回应用
          </a>
        </header>

        <SettingsModal
          open
          scope="admin"
          variant="page"
          onClose={() => window.location.assign(home)}
        />
      </div>
    </div>
  );
};

export default AdminPage;
