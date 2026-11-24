# GitHub Pages（纯 UI 预览备用入口）

> 状态：**手动触发**（`workflow_dispatch`）。公网正式落点是 Vercel + 自有域名，见 [vercel.md](vercel.md)。
> Pages 只托管静态文件，不执行 `api/*.ts`；因此 Pages 产物不是完整应用，而是跳转到正式域名的入口页。

## 1. 架构事实

- GitHub Pages 只能承载 `dist/` 静态产物，没有服务端函数、Postgres 与 SSE。
- `scripts/prepare-pages.mjs` 把构建产物里的 `index.html` 与 `app.html` 都改写为跳转页，
  目标由 `PAGES_APP_URL` 指定（工作流里钉为 `https://interview-practice-77.vercel.app/`），
  保留查询参数与锚点，兼容旧收藏链接。
- Pages 构建**不需要任何 API 密钥**；`DEEPSEEK_API_KEY` / `STEPFUN_API_KEY` / `DATABASE_URL`
  只配置在 Vercel 服务端环境变量。

## 2. 一次性配置

1. 仓库 **Settings → Pages → Build and deployment → Source** 选择 **GitHub Actions**
   （不是 "Deploy from a branch"）。未启用时工作流报 `Creating Pages deployment failed` / `HttpError: Not Found`。
2. 确认仓库 **Settings → Actions → General → Workflow permissions** 为 Read and write
   （`pages: write` / `id-token: write` 已在 `.github/workflows/deploy-pages.yml` 声明）。
3. Actions 页手动运行 **Build and Deploy to GitHub Pages**（`workflow_dispatch`）。

## 3. 发布流程（工作流内部）

1. Node.js 24 + pnpm 10.28.0 + `--frozen-lockfile`。
2. 按 `/<仓库名>/` 基路径构建（`VITE_BASE_PATH`，用户站点 `*.github.io` 则为 `/`）。
3. `node scripts/prepare-pages.mjs` 生成跳转入口。
4. 保留 `.nojekyll`，只上传 `dist/`。

## 4. 故障定位

| 现象 | 原因 | 处置 |
|---|---|---|
| `Get Pages site failed` / `Not Found` | Pages 未启用或 Source 不是 GitHub Actions | 第 2 节步骤 1 |
| 部署成功但 404 | 访问路径少了仓库名前缀 | 项目站点根地址是 `https://<owner>.github.io/interview-new/` |
| 页面打开但 AI 功能报错 | 把 Pages 当完整应用用 | Pages 只是跳转入口；完整应用在正式域名 |
| 跳转目标错误 | `PAGES_APP_URL` 未设置或非 HTTPS | `prepare-pages.mjs` 拒绝不安全目标并原样保留首页 |

## 5. 本地验证

```bash
pnpm build
PAGES_APP_URL=https://interview-practice-77.vercel.app/ node scripts/prepare-pages.mjs
```

此步骤只用于 Pages 产物；Vercel 构建不运行它。回归测试见 `tests/pages-deployment.test.ts`。

