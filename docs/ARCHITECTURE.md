# 架构说明

> 本文描述运行拓扑与模块边界。目录职责见 [README](../README.md) 的「项目结构」；
> 部署落地见 [deploy/vercel.md](deploy/vercel.md) 与 [deploy/ecs.md](deploy/ecs.md)。

## 1. 运行拓扑

```
浏览器（React 19 SPA，Vite 构建）
  │  同源 /api/*（SSE 流式 + JSON）          /api/realtime（WebSocket upgrade）
  ▼                                          ▼
服务端（二选一，同一套 api/*.ts handler）
  ├─ Vercel Functions（hkg1，vercel.json 路由重写，12 函数上限）
  └─ ECS 容器（server/prod-api.ts，Node 24 原生类型擦除直跑 .ts；Caddy 反代 + TLS）
  │
  ├─ OpenAI 兼容 LLM 端点（Moonshot / MiniMax / StepFun / DeepSeek / 自定义，api/_lib/llmRoute.ts 路由）
  ├─ StepFun（ASR / TTS 短时凭证签发；Realtime 全双工 WSS 代理）
  ├─ PostgreSQL（阿里云 RDS；DATABASE_URL，pg Pool）
  └─ 支付宝开放平台（AI 付 / 网页收款，api/_lib/alipay.ts 签名）

浏览器本地（0 字节上传）
  ├─ MediaPipe FaceLandmarker（Web Worker，public/vision/ 模型与 wasm 同源分发）
  ├─ Para 钱包（Monad Testnet 身份，src/wallet/）
  └─ 链上证书铸造（viem/wagmi → contracts/InterviewCertificate.sol，src/onchain/）
```

本地开发：`pnpm dev` 起 Vite（3000 端口），`server/local-api.ts` 以 dev 中间件挂载同一套
`api/*.ts` handler（`ssrLoadModule` 加载），`.env.local` / 设置页运行时配置提供密钥。

## 2. 模块边界

| 目录 | 职责 | 关键模块 |
|---|---|---|
| `src/components/` | 页面组件（四状态：配置/设备检测/房间/报告） | SetupForm · DeviceCheck · RoomStage · InterviewRoom · ReportView · SettingsModal · CertificateSection |
| `src/engine/` | 纯逻辑，无 IO，前后端共享 | phaseEngine（四阶段倒计时）· turnTaking（发言权调度）· scoring / reportEngine（打分）· roster / roleSelector（角色）· privacy · deviceCheck · trajectory；scheduler / discussionPlan / panelTurn 为 PRD 参考实现，由 tests/prd 行为断言守护 |
| `src/services/` | 浏览器 IO 与语音链路 | geminiService（/api/llm 客户端）· realtimeClient（StepFun Realtime）· voiceService / voiceLanes（realtime→Web Speech→文字降级）· echoSuppressor（全双工回声消除）· realtimeVoiceRouter |
| `src/session/` | 会话编排 | sessionController（状态机）· sessionStore · saveQueue（落库队列）· useSession · transcript |
| `src/data/` | 数据驱动内容 | topicBank（LGD 精选题库）· roleCards（12 张角色卡）· interviewerCards · llmProviders · avatars / avatarModels |
| `src/vision/` | 摄像头本地分析 | visionClient（采样调度）· visionWorker（MediaPipe 推理，聚合特征 1Hz） |
| `src/wallet/` · `src/onchain/` | Monad 身份与证书 | ParaWalletProvider · reportHash（报告哈希锚定）· abi / config |
| `api/` | 服务端函数（Vercel 与 ECS 共用） | llm · asr · tts · realtime-token · session(s) · message · events · feedback · avatars · settings · pay；`_lib/` 为共享库（`_` 前缀不被 Vercel 识别为函数） |
| `server/` | 非 Vercel 运行时 | local-api（Vite dev 插件）· prod-api（ECS 生产 HTTP 服务）· realtime-proxy（WSS 透传） |
| `contracts/` | Foundry 工程 | InterviewCertificate.sol（soulbound 证书 NFT）+ 测试 |
| `db/` | SQL 迁移 | v0.7 / v0.7.1-wallet / v0.8-format / v0.9-pay |
| `public/` | 静态资产 | avatars/3d/*.glb（13 个角色模型）· vision/（MediaPipe 模型 + wasm） |

## 3. 关键数据流

### 3.1 一场练习

1. **配置**（IDLE）：SetupForm 收集公司/岗位/模式；LGD 题目由 `pickTopic()` 从精选题库抽取，
   Panel 题目在自我介绍后由 LLM 按岗位即时生成（STAR 结构化）。
2. **设备检测**（PREPARING）：麦克风/摄像头/扬声器/网络四连检 + 数据同意开关（engine/deviceCheck · privacy）。
3. **房间**（DISCUSSING）：phaseEngine 倒计时驱动四阶段；turnTaking 按打分公式分配发言权，
   支持抢话（barge-in）与用户保护；语音三通道降级（Realtime 全双工 → Web Speech → 文字）。
4. **报告**（FINISHED）：规则引擎实算维度分 + LLM 语义分析（/api/sessions/:id/analyze），
   evidence 引用可定位到原话（engine/evidenceLocator）；可选链上铸证（报告哈希 → Monad）。

### 3.2 语音链路

- 输入：StepFun ASR（短时凭证由 /api/asr 签发）；Realtime 模式下 server_vad 自动断句。
- 输出：StepFun TTS（/api/tts 签发）或 Realtime 模型直出音频；echoSuppressor 抑制 AI 外放
  被自己的 VAD 误判为用户开口（见 [voice-echo-cancellation.md](voice-echo-cancellation.md)）。
- 降级：未配置 STEPFUN_API_KEY 时自动切 Web Speech 输入 + 文字播报。

### 3.3 视觉链路（隐私边界）

摄像头帧只在浏览器 Web Worker 内推理；每秒一条聚合特征（眼神接触/情绪/头姿/参与度）
经 /api/sessions/:id/visual 落库；**原始音视频 0 字节上传、默认不保存**（PRD C3/C4，
tests/privacy.test.ts 静态回归）。

## 4. 安全边界

| 约束 | 实现 | 回归 |
|---|---|---|
| C9/D1：密钥仅存服务端 | api/_lib/runtimeConfig（设置页 > .env.local > 默认值）；前端 bundle 0 key | scripts/check-secrets.mjs · scripts/check-bundle.mjs |
| D2：数据库凭据不入库 | DATABASE_URL 环境变量 | check-secrets |
| C3/C4：原始音视频不上传 | 视觉仅聚合特征；转写需明确同意 | tests/privacy.test.ts |
| 设置页写保护 | SETTINGS_ADMIN_TOKEN；未设时仅本机/内网可写，Vercel 只读 | api/settings.ts |
| 支付回调验签 | 支付宝 RSA2 验签 + seller 校验；退款/关单需 ALIPAY_ADMIN_TOKEN | api/_lib/alipay.ts · tests/pay.test.ts |

## 5. 质量门

`pnpm verify` = check:secrets → typecheck → test（393 用例）→ build（4096MB 堆保护）→ check:bundle（体积预算 + 产物 0 密钥）。
另有 `pnpm test:prd`（177 条 PRD 一致性行为断言）与 `pnpm test:acceptance`（验收脚本）。
CI（.github/workflows/ci.yml）逐项执行同一组门禁。

