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
- Exp6 (406): 消息 id 同毫秒碰撞（单调序号）；管理令牌 === 比较改常数时间
  （http.ts tokenEquals，对齐 stepfun.verifyToken 姿态）；DB_POOL_MAX 非法值回落 3；
  index.html Google Fonts 渲染阻塞改 media=print 异步（build+check-bundle 验证）。
- Exp7 (408): ① api/pay.ts 查单退款谓词漏判 refund_fee（notify 路径三字段、query 只查
  两个）→ 已退款订单查单会把 REFUNDED 翻回 PAID（金额状态污染）；对齐谓词 + 行为级回归。
  ② App.finishSimulation 旧报告晚归竞态 → runId 守卫。
- 终局验证：pnpm verify 全绿（secrets/typecheck/408 tests/build/bundle 门禁）；
  test:prd 一致性 100%（60/60）；test:acceptance 18/18。
- 审计覆盖：src/{session,services,engine,vision,components,data,wallet}、api/ 全部、
  server/ 全部、scripts/ 全部、indexer（仅 README）、tests（只增不删）。两个并行子代理
  报告均经主会话逐行核实后才修；后端子代理输出损坏弃用，后端由主会话亲审。

## Go 后端审计（go-sqlite-backend 分支，2026-11-26）

前端指标（`node --test tests/*.test.ts`）不覆盖 `backend/`，所以这一轮不进 pass 计量，
单独记在这里。Go 侧基线：`go test ./...` 21 个测试文件 / 约 120 个 Test 全绿。

- **P0 全新 clone 编译失败**：根 `.gitignore` 的未锚定 `dist` 把
  `backend/internal/webui/dist` 一起吞掉，`//go:embed all:dist` 报
  `pattern all:dist: no matching files found`。修复：`dist` → `/dist` 锚定仓库根 +
  提交自包含占位页 `internal/webui/dist/index.html`。回归：`webui_test.go` 断言占位页
  无 `/assets/` 引用；CI 加 `git ls-files` 守卫。
- **P0 部署链路没接 Go**：`deploy-ecs.yml` → 根 `Dockerfile` → `CMD node server/prod-api.ts`。
  修复：新增 `backend/Dockerfile`（node 出前端 → golang 出静态二进制 → debian 运行时，
  非 root + `/data` 持久卷），`deploy-ecs.yml` 改指它；`docker-compose.yml` 的 app 服务
  换成 Go 的 env（`LISTEN_ADDR`/`READ_POOL_SIZE`/`RUNTIME_CONFIG_FILE`）与 curl healthcheck。
- **P0 CI 不跑 Go**：`ci.yml` 只有 pnpm 五步。修复：新增 `go` job（postgres:17 service +
  `go vet` / `go build` / `go test -race` + 占位产物守卫）。`autoresearch.checks.sh` 同步加
  Go 闸门（工具链缺失时明确跳过，不静默通过）。
- **P1 healthz 不探数据库**：`db.Open` 只在启动 ping 一次，handler 恒回 `ok:true`。
  修复：`db.Ping` + 2s 上限，数据库不可用回 **503** + `db_ok:false`；`db` 字段改用新增的
  `db.Host()`（只含 host:port/db，不含用户名）。回归：`TestHealthzReportsDBState` 关读池
  断言 503，`TestPingReflectsPoolState` / `TestPingHonorsContext`。
- **P1 HTTP 层无基础设施**：无 panic 恢复、无访问日志、无请求 ID、无 Read/Idle 超时。
  修复：`middleware.go`（requestID → panic 恢复 → 访问日志），包装器显式透出
  `http.Flusher` 与 `http.Hijacker`（漏掉任一都会让 SSE/WS 直接失效）；`http.Server` 补
  `ReadTimeout=60s` / `IdleTimeout=120s`（`WriteTimeout` 仍不设，SSE/WS 需要）。
  回归：`TestMiddlewareRecoversPanic` / `TestMiddlewareRequestIDPassthrough` /
  `TestMiddlewarePreservesFlusher`。
- **P1 两套 schema 源且 compose 指向错的那套**：`docker-compose.yml` 把 `./db` 挂成
  `docker-entrypoint-initdb.d`，但那批是增量迁移（首条 `ALTER TABLE simulation_sessions`），
  全新卷必然失败。修复：改挂 `backend/internal/db/migrations`。
- **P1 测试覆盖断层**：`internal/store`(726 行 SQL)、`internal/llmroute`(752 行路由核心)、
  `internal/httpx`、`internal/realtime`、`internal/types`、`internal/webui` 全部零测试；
  `internal/httpapi` 28 个 handler 只有 5 个 Test。修复：新增 68 个测试，覆盖
  store 的 SQL 形状/级联删除/金额定点/订单号并发唯一/支付幂等、llmroute 的角色卡消毒与
  reply 解析、httpx 的 SSE 帧与令牌比较、realtime 的 close 帧消毒与鉴权闸门、types 的
  JSON 键名契约、httpapi 的设置页写保护/支付管理令牌/钱包校验/405/入参校验。
  Go 测试总数 120 → 188。
- **P1 顺带修的真 bug**：`llmroute.finiteNumber` 名字说 finite 但不检查 NaN/Inf ——
  `json.Marshal` 遇到 `+Inf` 会直接失败，漏进角色卡就把整个 SSE `done` 事件打挂。
  修复：加 `math.IsNaN` / `math.IsInf` 判定。回归：`TestFiniteNumberRejectsNonFinite`。
- **P2 证据完整性**：`backend/screenshots/local-run.png` 与 `pg-run.png` md5 完全相同
  （`38d442be…`）——「PG 实跑」截图是本地跑截图的副本，`ecs-pg.png` 还未提交。
  修复：删掉三张 PNG，改为 `backend/scripts/smoke.sh`（真起二进制、真连 PG、真打 HTTP，
  22 项断言）+ 可复现的文本记录 `screenshots/smoke-pg.txt`。
- **P2 文档/脚本漂移**：`dev-go.sh` 写 `CGO_ENABLED=1` + 「CGO + musl 静态构建」，
  与 `build.sh` 的 `CGO_ENABLED=0` 矛盾（PG 迁移后没跟上）→ 改 0；
  `run-local.sh` 默认连 `interview_test`（`dbtest` 会 DROP CASCADE schema）→ 改
  `interview_local`；新增 `backend/.env.example`。
- **P3 迁移无回滚路径**：新增 `0001_init.down.sql` + `deploy/rollback.sh`（需 `--yes`）。
  迁移器加 `isForwardMigration` 过滤：只跑 `*.sql` 且跳过 `*.down.sql`，否则回滚脚本会在
  启动时把刚建好的表删掉。回归：`TestIsForwardMigration` / `TestEmbeddedMigrations`。
- **P2 metrics 端点**：新增 `GET /metrics`（Prometheus 文本格式，手写不引依赖）：
  `interview_http_requests_total{method,status}` / `_duration_seconds_{sum,count}` /
  `_inflight` / `interview_writer_{committed,batches,dropped,pending}` /
  `interview_realtime_active` / `interview_db_up`。回归：`metrics_test.go` 4 个
  （格式、405、db_up 转 0、按 method+status 分桶）。
- **P3 handler 级契约测试**：`contract_test.go` 逐字锁定 7 个响应的键集合
  （会话行、报告行、头像目录、支付目录、设置页、healthz、错误体）。
- **P3 `internal/llm` 测试**：新增 `client_test.go` 12 个，覆盖 SSRF 防护
  （`isBlockedHost` / `assertPublicEndpoint`：内网、回环、云元数据、明文 http、
  带账号密码）、`Call` 请求体与响应解析、上游 4xx、`CallStream` 的 think 过滤、
  `ModelFor` 覆盖优先级、`DEEPSEEK_TEMPERATURE` / `MAX_TOKENS` / `REASONING` 的
  回落与白名单。
- **P1 顺带修的第二个真 bug**：`NormalizeModelList(nil)` 返回 nil 切片，
  `ListModelsResult.Models` 没有 omitempty → 序列化成 `null`，前端 `models.map(...)`
  直接抛。TS 侧恒回 `[]`。修复：`make([]string, 0, len(ids))`。
  回归：`TestNormalizeModelList`。
- 验证：`go vet ./...` 干净；`go test -race ./...` 18 包全绿（**219** 个 Test，基线 120）；
  `scripts/smoke.sh` 26/26 通过（含 metrics、优雅停机与组提交排空）。
