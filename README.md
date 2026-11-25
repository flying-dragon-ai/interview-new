<div align="center">

# LGD Simulator · AI 群面模拟器

**打开即练的 AI 面试房间：无领导小组讨论 × 结构化单面，全双工实时语音，摄像头本地分析，证据可溯源的评估报告。**

[![CI](https://github.com/llingqi77-tech/interview-new/actions/workflows/ci.yml/badge.svg)](https://github.com/llingqi77-tech/interview-new/actions/workflows/ci.yml)
[![License: MIT](https://img.shields.io/badge/License-MIT-yellow.svg)](LICENSE)
[![Node](https://img.shields.io/badge/Node-24-339933?logo=node.js)](.nvmrc)
[![pnpm](https://img.shields.io/badge/pnpm-10.28.0-F69220?logo=pnpm)](package.json)
[![React](https://img.shields.io/badge/React-19-61DAFB?logo=react)](https://react.dev/)
[![TypeScript](https://img.shields.io/badge/TypeScript-5.8-3178C6?logo=typescript)](https://www.typescriptlang.org/)

生产域名：**[groupinterview.online](https://groupinterview.online)** · 免注册登录 · 密钥 0 前端暴露

</div>

---

## 产品形态

四段式状态机（[src/App.tsx](src/App.tsx)），任一时刻处于且仅处于一个状态：

| 状态 | 环节 | 说明 |
|---|---|---|
| `IDLE` | 练习配置 | 公司 / 岗位 / 模式 / 题型；LGD 题目从精选题库抽取，Panel 题目由 AI 按岗位即时生成 |
| `PREPARING` | 设备检测 | 麦克风 / 摄像头 / 扬声器 / 网络四连检，数据同意开关 |
| `DISCUSSING` | 面试房间 | 倒计时驱动的分阶段模拟，语音或文字参与，随时抢话打断 |
| `FINISHED` | 面后报告 | 多维评估 + 证据定位原话，可再来一场或级联删除本次记录 |

两种模式（[src/engine/phaseEngine.ts](src/engine/phaseEngine.ts)）：

- **无领导小组讨论（LGD）**：1 位主持面试官 + 3 位 AI 候选人 + 你。审题 3min → 自我介绍每人 1min（共 4min）→ 自由讨论 15min（最后 3min 收尾提示）→ 总结陈词 3min。
- **结构化单面（Panel）**：2 或 3 位面试官 + 你。自我介绍 1min → 面试官问答 8–10min → 反问 2min；题目在自我介绍后按目标岗位即时生成（STAR 结构化）。

<div align="center">

![产品首页](screenshots/homepage.jpg)

</div>

| 练习配置 | 设备检测 | 面试房间 |
|---|---|---|
| ![配置](screenshots/lg-1-setup.png) | ![设备检测](screenshots/lg-2-devicecheck.png) | ![房间](screenshots/lg-3-room.png) |

| 面后报告 | 移动端房间 |
|---|---|
| ![报告](screenshots/lg-4-report.png) | ![移动端](screenshots/lg-5-room-mobile.png) |

## 核心能力

- **全双工实时语音**：StepFun Realtime（server_vad 自动断句、barge-in 抢话）；回声消除防止 AI 外放骗过自己的 VAD（[src/services/echoSuppressor.ts](src/services/echoSuppressor.ts)）。未配置时自动降级 Web Speech → 文字。
- **发言权调度**：打分公式分配发言 + 打断规则 + 用户保护，事件全量落库（[src/engine/turnTaking.ts](src/engine/turnTaking.ts)）。
- **摄像头本地分析**：MediaPipe FaceLandmarker 在 Web Worker 内推理，每秒一条聚合特征，**原始视频 0 字节上传**（[src/vision/](src/vision/)）。
- **数据驱动角色**：12 张角色卡（音色 / 形象 / 策略 / 性格约束），13 个 3D 形象（GLB）+ 音色绑定（[src/data/roleCards.ts](src/data/roleCards.ts)）。
- **证据可溯源报告**：规则引擎实算维度分 + LLM 语义分析，每条评分可定位到原话与上下文（[src/engine/evidenceLocator.ts](src/engine/evidenceLocator.ts)）。
- **链上证书（可选）**：报告哈希锚定 Monad Testnet soulbound NFT（[contracts/src/InterviewCertificate.sol](contracts/src/InterviewCertificate.sol)）。
- **AI 按量付费（可选）**：支付宝 AI 付，RSA2 验签；未配置时 `/api/pay` 返回 503，不影响其它功能。

## 打分机制

百分制：维度 0–100 子分 × 权重求和（[src/engine/scoring.ts](src/engine/scoring.ts)）。≥90 优秀 / 80–89 良好 / 70–79 合格 / 60–69 待提升 / <60 重点改进。

| LGD 维度 | 权重 | | Panel 维度 | 权重 |
|---|---|---|---|---|
| 内容贡献 | 20% | | 岗位匹配度 | 25% |
| 团队协作 | 20% | | 综合分析能力 | 15% |
| 结构贡献 | 15% | | 行为与成果（STAR） | 15% |
| 领导与影响力 | 15% | | 沟通表达 | 10% |
| 抗压与冲突处理 | 10% | | 学习与成长潜力 | 10% |
| 沟通表达 | 10% | | 动机与价值观 | 10% |
| 语音表现 | 8% | | 抗压与应变 | 10% |
| 视觉表现 | 2% | | 反问质量 | 3% |
| | | | 语音与视觉表现 | 2% |

纯语音模式不评估视觉维度，权重按比例分摊至其余维度，总分仍为百分制。

## 架构

```
浏览器（React 19 SPA）
  │  同源 /api/*（SSE + JSON）        /api/realtime（WebSocket）
  ▼                                  ▼
服务端（同一套 api/*.ts，两种运行时）
  ├─ Vercel Functions（hkg1）         ← 生产主链路
  └─ ECS 容器（server/prod-api.ts + Caddy）
  │
  ├─ OpenAI 兼容 LLM（Moonshot / MiniMax / StepFun / DeepSeek / 自定义）
  ├─ StepFun ASR / TTS / Realtime     ├─ PostgreSQL（RDS）
  └─ 支付宝开放平台

浏览器本地（0 上传）：MediaPipe 视觉 Worker · Para 钱包 · Monad 铸证
```

模块边界、数据流与安全约束的完整描述见 **[docs/ARCHITECTURE.md](docs/ARCHITECTURE.md)**。

> **go-sqlite-backend 分支**：后端已用原生 Go 从 0 重构为单二进制
> （`backend/`，零外部中间件 / 零 ORM / ReadDB·WriteDB 双池 / 组提交落盘 / systemd 部署）。
> 数据层为 PostgreSQL（目标机自有 ECS 的现成库）；前端契约零改动。
> 构建与部署见 [backend/README.md](backend/README.md)。
> 原 `api/*.ts` 保留供 `pnpm dev` 本地中间件使用，生产部署以 `backend/interview-server` 为准。

## 快速开始

前置：Node 24（[.nvmrc](.nvmrc)）+ pnpm 10.28.0（`packageManager` 钉死）。

```bash
pnpm install
cp .env.example .env.local    # 填入 LLM / StepFun / 数据库配置（见下表）
pnpm dev                      # http://localhost:3000（Vite + 本地 API 中间件）
pnpm verify                   # 密钥扫描 → 类型 → 393 测试 → 构建 → 体积预算
```

也可以不碰 env 文件：启动后点页面右上角「配置」，在设置弹窗填写厂商 / Base URL / Key 并导入模型，
值写入 `.runtime-config.json`（gitignored，0600），保存即生效。优先级：设置页 > `.env.local` > 代码默认值。

### 环境变量（仅服务端，前端 bundle 0 key）

| 变量 | 用途 | 未配置时行为 |
|---|---|---|
| `LLM_PROVIDER` · `DEEPSEEK_API_KEY` · `DEEPSEEK_BASE_URL` · `DEEPSEEK_MODEL` | 文本 LLM（OpenAI 兼容端点，厂商注册表见 [src/data/llmProviders.ts](src/data/llmProviders.ts)） | 题目 / 发言 / 报告不可用，界面提示降级 |
| `STEPFUN_API_KEY` | ASR / TTS 短时凭证 + Realtime 全双工 | Web Speech 输入 + 文字播报 |
| `DATABASE_URL` | PostgreSQL 会话 / 转写 / 事件 / 报告落库 | 本地模式：不落库，模拟照常 |
| `SETTINGS_ADMIN_TOKEN` | 设置页写保护 | 仅本机 / 内网可写，Vercel 上只读 |
| `VITE_PARA_API_KEY` | Para 钱包（公开 key，可上前端） | 钱包 UI 不渲染，匿名可用 |
| `VITE_CERT_ADDRESS` · `VITE_ENVIO_GRAPHQL_URL` | 链上证书合约 + 索引器 | 铸证 UI 不渲染 |
| `ALIPAY_*` | 支付宝 AI 付 / 网页收款 | `/api/pay` 返回 503 |
| `VITE_BASE_PATH` | GitHub Pages 基路径 | `/` |

完整字段与厂商切换示例见 [.env.example](.env.example)。

### 数据库迁移

```bash
psql "$DATABASE_URL" -f db/migration-v0.7.sql
psql "$DATABASE_URL" -f db/migration-v0.7.1-wallet.sql
psql "$DATABASE_URL" -f db/migration-v0.8-format.sql
psql "$DATABASE_URL" -f db/migration-v0.9-pay.sql
```

`docker compose --profile localdb` 首次启动会按序自动执行 [db/](db/) 下全部迁移。

## 项目结构

```
interview-new/
├── .github/workflows/          # CI 门禁与发布流水线
│   ├── ci.yml                  #   verify：密钥 / 类型 / 测试 / 构建 / 体积
│   ├── deploy-pages.yml        #   GitHub Pages 预览（手动触发）
│   └── deploy-ecs.yml          #   ECS：镜像构建 → SSH 部署 → 健康检查 → 回滚
├── api/                        # 服务端函数（Vercel 与 ECS 共用同一套 handler）
│   ├── _lib/                   #   共享库：LLM 路由 / 签名 / 限流 / DB（_ 前缀不计函数）
│   ├── _sessions/[id]/         #   会话子路由实现（analyze / report / visual，由 sessions.ts 分发）
│   └── *.ts                    #   12 个函数入口（Vercel Hobby 上限，scripts/check-functions.mjs 门禁）
├── contracts/                  # Foundry 工程：InterviewCertificate（Monad Testnet 10143）
├── db/                         # PostgreSQL 迁移（v0.7 → v0.9-pay）
├── docs/                       # 工程文档
│   ├── ARCHITECTURE.md         #   运行拓扑 / 模块边界 / 安全约束
│   └── deploy/                 #   vercel.md · ecs.md · github-pages.md
├── public/                     # 静态资产：avatars/3d/*.glb · vision/（MediaPipe 模型 + wasm）
├── scripts/                    # 构建 / 验收 / 运维脚本（build · check-* · prd-conformance · e2e-*）
│   └── ecs/                    #   机上部署与引导（deploy.sh · bootstrap.sh）
├── server/                     # 非 Vercel 运行时
│   ├── local-api.ts            #   Vite dev 中间件（ssrLoadModule 挂载 api/）
│   ├── prod-api.ts             #   ECS 生产 HTTP（Node 24 类型擦除直跑 .ts）
│   └── realtime-proxy.ts       #   StepFun Realtime WSS 透传
├── src/                        # 应用源码（前端 + 前后端共享逻辑）
│   ├── components/             #   页面组件：SetupForm / DeviceCheck / RoomStage / ReportView …
│   ├── data/                   #   题库 / 角色卡 / 面试官 / 厂商注册表 / 形象
│   ├── engine/                 #   纯逻辑：阶段 / 调度 / 打分 / 报告 / 隐私 / 设备检测
│   ├── services/               #   浏览器 IO：LLM 客户端 / Realtime / 语音降级 / 回声消除
│   ├── session/                #   会话编排：controller / store / 落库队列
│   ├── vision/                 #   摄像头本地分析（client + Worker）
│   ├── wallet/                 #   Para 钱包（Monad 身份层）
│   ├── onchain/                #   证书铸造（viem / wagmi / 报告哈希）
│   ├── App.tsx                 #   四状态根组件
│   ├── main.tsx                #   应用入口
│   └── types.ts · constants.ts · index.css · api.ts · pay.ts · settings.ts
├── tests/                      # node:test 单元 / 集成（393）+ prd/ 行为断言（177）
├── index.html                  # Vite 入口
├── app.html                    # 旧链接兼容跳转页
├── Dockerfile                  # 多阶段生产镜像（Node 24 + tini，非 root）
├── docker-compose.yml          # ECS 编排：app + caddy + 可选 localdb
├── Caddyfile                   # 自动 HTTPS + 反代（SSE 关缓冲 / WSS 长超时）
├── vercel.json                 # 路由重写 / hkg1 / 域名别名
└── vite.config.ts · tsconfig.json · postcss.config.js · package.json
```

## API 一览

12 个函数入口（[api/](api/)），Vercel 与 ECS 行为一致；路由重写见 [vercel.json](vercel.json)。

| 方法 | 路径 | 说明 |
|---|---|---|
| POST | `/api/llm` | LLM 代理：`topic` / `reply` / `feedback` / `analyze`，SSE 流式，服务端限流 |
| POST | `/api/asr` · `/api/tts` | StepFun 短时凭证签发（`?__route=token`，别名 `/api/asr-token` / `/api/tts-token`） |
| GET | `/api/realtime-token` | Realtime 全双工会话凭证 |
| POST/GET | `/api/session` · `/api/sessions` | 会话创建 / 列表 |
| GET/DELETE | `/api/sessions/:id` | 会话详情 / 级联删除（隐私） |
| POST | `/api/sessions/:id/analyze` | 面后分析（规则引擎 + LLM） |
| GET | `/api/sessions/:id/report` | 报告 v1.5（维度分 + evidence） |
| POST/GET | `/api/sessions/:id/visual` | 视觉聚合特征批量入库 / 查询 |
| POST/GET | `/api/message` | 转写落库 |
| POST/GET | `/api/events` | 发言权调度事件 |
| POST/GET | `/api/feedback` | 报告落库 |
| GET/DELETE | `/api/avatars` | 预设形象（`/presets`）/ 删除上传形象 |
| GET/PUT | `/api/settings` | 运行时配置（写保护） |
| POST/GET | `/api/pay` | 支付宝 AI 付 / 网页收款 / 回调验签 |

## 质量门

```bash
pnpm verify        # check:secrets → typecheck → test → build → check:bundle（CI 同款）
pnpm test:prd      # PRD 一致性行为断言：177/177（导入真实模块 / 渲染真实组件）
pnpm test:e2e      # 真服务端到端（需 .env.local）
```

| 门禁 | 判据 | 实现 |
|---|---|---|
| 密钥 0 泄漏 | 源码无硬编码 key / 凭据 | [scripts/check-secrets.mjs](scripts/check-secrets.mjs) |
| 类型 0 错误 | `tsc --noEmit` | [tsconfig.json](tsconfig.json) |
| 单元 / 集成 | 393 用例（引擎 / API / 语音 / 隐私 / 接线） | [tests/](tests/) |
| PRD 一致性 | 177 条行为断言 | [tests/prd/](tests/prd/) |
| 构建 | 4096MB 堆保护，函数数 ≤ 12 | [scripts/build.mjs](scripts/build.mjs) · [scripts/check-functions.mjs](scripts/check-functions.mjs) |
| 产物预算 | 总量 + 单 chunk 双闸，bundle 0 key | [scripts/check-bundle.mjs](scripts/check-bundle.mjs) |

## 部署

| 链路 | 定位 | 触发 | 文档 |
|---|---|---|---|
| **Vercel + 自有域名** | 生产主链路（`*.vercel.app` 国内被污染，绑域名即通） | push `main` 自动 | [docs/deploy/vercel.md](docs/deploy/vercel.md) |
| **ECS Docker + Caddy** | 完整后端自持（无函数数 / 时长限制） | push `main` → 镜像 → SSH + 健康检查 + 自动回滚 | [docs/deploy/ecs.md](docs/deploy/ecs.md) |
| **GitHub Pages** | 纯 UI 预览跳转页（无 API） | 手动 `workflow_dispatch` | [docs/deploy/github-pages.md](docs/deploy/github-pages.md) |

## 文档索引

| 文档 | 内容 |
|---|---|
| [docs/ARCHITECTURE.md](docs/ARCHITECTURE.md) | 运行拓扑 / 模块边界 / 数据流 / 安全约束 |
| [docs/monad-onchain.md](docs/monad-onchain.md) · [docs/monad-wallet.md](docs/monad-wallet.md) | 链上证书与 Para 钱包落地全流程 |
| [docs/alipay-aipay.md](docs/alipay-aipay.md) | 支付宝 AI 付接入 |
| [docs/realtime-duplex-design.md](docs/realtime-duplex-design.md) · [docs/voice-echo-cancellation.md](docs/voice-echo-cancellation.md) | 全双工语音设计与回声消除 |
| [docs/stepfun-realtime-notes.md](docs/stepfun-realtime-notes.md) · [docs/voice-realtime-diagnosis.md](docs/voice-realtime-diagnosis.md) · [docs/voice-uml.md](docs/voice-uml.md) | StepFun Realtime 实测 / 诊断 / 时序 |
| [docs/avatar-3d-assets.md](docs/avatar-3d-assets.md) | 3D 形象资产产线（Tripo → GLB） |
| [docs/live-verification.md](docs/live-verification.md) | 真 key 实测记录（离线可证 vs 必须真 key） |
| [docs/test-audit.md](docs/test-audit.md) | PRD 逐项测试审计 |

## 开发约定

- Node 24 + pnpm 10.28.0；提交前过 `pnpm verify`，CI 逐项执行同一组门禁。
- Conventional Commits（`feat:` / `fix:` / `test:` / `docs:` …），发布永远钉 commit sha。
- 密钥只进服务端环境变量或 gitignored 运行时配置；任何 key 不进 git、不进 bundle。
- 原始音视频不上传、默认不保存；转写与聚合特征需用户明确同意（隐私回归见 [tests/privacy.test.ts](tests/privacy.test.ts)）。

## 许可证

[MIT](LICENSE) © 2026 llingqi77-tech

