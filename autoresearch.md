# Autoresearch: interview-new 全量代码审计（bug + 性能）

## Objective

逐行审计 interview-new 全部源码（src/、api/、server/、indexer/、scripts/、tests/），
发现真实 bug 与性能问题并修复。每个修复的 bug 必须配一个回归测试（仓库惯例见
tests/bugfix-regression.test.ts）；性能优化必须以测得的次级指标为证据。

## Metrics

- **Primary**: pass（通过的 node --test 测试数，higher is better）。基线 393。
  pass 增长 = 真实 bug 被修复且被回归测试锁定。
- **Target**: none（审计不设上限）。
- **Secondary**:
  - fail（必须为 0；>0 视为本轮失败）
  - duration_ms（测试套件时长，观察值）
  - bundle_total_kb / bundle_entry_kb（仅在动到前端 bundle 相关代码时手动跑
    `pnpm build && pnpm check:bundle` 测量，不进每轮基准）
  - typecheck 错误数（必须为 0，由 autoresearch.checks.sh 守护）

## How to Run

`bash autoresearch.sh` — 跑 `node --test --reporter tap tests/*.test.ts`，输出：

```
METRIC pass=N
METRIC fail=N
METRIC duration_ms=N
```

fail>0 时脚本以非零退出并列出失败的测试名。

## Files in Scope

审计与修改范围（全部源码）：

- `src/` — React 前端：session/sessionController(1170行), services/realtimeClient(700),
  services/voiceService(527), engine/reportEngine(521), engine/visionMetrics(464),
  engine/phaseEngine(392), services/voiceLanes(326), engine/turnTaking(318), …
- `api/` — Vercel serverless：pay.ts(472), _lib/prompts(923), _lib/llmRoute(368),
  _lib/payStore(342), _lib/alipay(330), _lib/agentInterview(303), …
- `server/` — prod-api.ts(304), realtime-proxy(198), local-api(144)
- `indexer/` — 链上索引
- `scripts/` — build/check/e2e 脚本
- `tests/` — 仅允许新增或加强测试，绝不许删除/弱化/跳过既有断言

## Off Limits

- `node_modules/`、`dist/`、`.git/`、`public/` 静态资源
- 不得修改 `package.json` 依赖版本（不引新依赖升主版本）
- 不得改 `scripts/check-bundle.mjs` 的体积阈值来“通过”体积门禁
- 不得修改基准脚本本身来美化指标（autoresearch.sh 只许加诊断输出，不许改计量逻辑）

## Constraints（反作弊铁律）

1. **不许削弱测试**：任何既有断言只能变严不许变松；不许 skip/todo 掉测试。
2. **不许为指标写空测试**：每个新增测试必须针对一个已定位的真实 bug，
   并在 `log --asi` 中记录 root cause。指标是修复进度的代理，不是刷分对象。
3. **不许在产品码里特判测试环境**（新增 `if (isTest)` 之类）。
4. **不许 overfit 基准**：优化必须针对真实运行路径（首屏 bundle、SS7 延迟、
   会话循环、报告生成），不许针对测试套件本身计时作弊。
5. 性能结论必须给出测量数据（bundle 字节、耗时），不接受“应该更快”。
6. 修复行为变化必须同步更新受影响的既有测试语义时，先证明旧断言锁定的是
   bug 行为本身（在 log 中记录证据），否则视为削弱。

## What's Been Tried
## What's Been Tried

（每轮记：模块 → 定位的 bug（root cause）→ 修复 → 测试数变化。）

- Baseline: 393 pass / 0 fail / ~7.8s, typecheck clean, build ~64s。
- Exp1 (394): voiceService webspeech 兜底 TTS 链 — speechSynthesis.cancel() 触发当前
  utterance 的 onend，旧链 speakNext 继续读被打断台词的下一句（TC-04 在降级模式失效）。
  修复：speechChain 代数守卫。回归：MockSynth.cancel 复刻真实浏览器行为。
- Exp2 (395): turnTaking.recentSpeaks 无限增长（30min+ 会话内存泄漏 + 全量扫描）；
  60s 窗口就地剪枝。附带：sessionController.silenceMs 沉默下限对齐 barge-in 口径。
- Exp3 (396): alipay.callGateway 无超时（挂死网关烧满函数预算）→ AbortSignal.timeout(15s)
  + 参数化；回归：只在 abort 信号上 reject 的 mock fetch。附带：agentInterview 金额比较
  Number()→amountEquals（对齐「禁止浮点比较」仓库铁律）。
- Exp4 (405): 前端 7 项确认 bug（子代理报告逐行验证后修复）：
  ① DeviceCheck 摄像头首测黑屏（video 仅 passed 挂载，srcObject 永不绑定）
  ② withTimeout 超时后迟到 MediaStream 无人回收（麦克风/摄像头常亮）→ engine
    withPermissionTimeout 显式停轨
  ③ RoomStage 倒计时冻结（墙钟派生值无重渲时钟）→ 1s ticker
  ④ 转写区无自动滚动 ⑤ IME 组词回车误发 ⑥ 进房双击重复建会话 ⑦ 报告重试丢视觉行。
  回归：tests/frontend-bugfix.test.ts（3 行为级 + 6 接线级，ui-wiring 惯例）。
- Exp5 (405, perf): requestReply 每 chunk store.set 全房间重渲（streamingText 无 UI 消费）
  → 120ms 合流；Bubble React.memo；DeviceCheck 音量条 RAF 60→10fps；
  visionClient start/stop 竞态守卫（泄漏 interval + document listener）。
- 误报排除：sessionController 双重 commitAiUtterance 疑虑（playAiLine 各层均不抛，不可达）；
  payStore orders limit（SQL 层已钳 1-200）；reportEngine 等（见各轮 ASI）。
