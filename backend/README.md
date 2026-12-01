# interview-new Go 后端（go-sqlite-backend 分支）

原生 Go 单二进制后端，从 0 重构原 Node/TS API（旧实现已从仓库删除）。
前端 `src/` 只经 HTTP `/api/*` 调用：路径、方法、状态码、JSON/SSE 契约逐条对齐。

> 分支名沿用 `go-sqlite-backend`（历史），数据层已按部署目标改为 **PostgreSQL**：
> 目标机是自有 ECS，库是现成的 PG。SQLite 版本留在 git 历史里（commit `6710c45`）。

## 架构硬约束（实现位置）

| 约束 | 实现 |
|---|---|
| 零外部中间件 / 零 ORM | 仅 stdlib + pgx/v5 + gorilla/websocket；SQL 手写 |
| 单二进制 | `internal/webui`（前端 dist）+ `internal/db/migrations`（SQL 迁移）全部 embed |
| ReadDB / WriteDB 显式拆分 | `internal/db/db.go`：两个 `sql.DB`，pgx stdlib 驱动 |
| ReadDB 只读 | DSN `default_transaction_read_only=on` + 连接建立后 `SET SESSION CHARACTERISTICS AS TRANSACTION READ ONLY` 双保险；池大小钳制 [4,6] |
| WriteDB 单连接 + 串行化 | `SetMaxOpenConns(1)` + `db.WriteMu`（sync.Mutex）串行化一切写入 |
| 会话级参数 | `statement_timeout=30s`、`idle_in_transaction_session_timeout=60s`、`application_name=interview-read/write` |
| 热路径内存化 | `internal/config`（atomic.Pointer 配置快照）、`internal/hot`（限流 16 分片细粒度锁 + 钱包额度 atomic/账号锁）、`internal/realtime`（活跃连接 atomic） |
| 异步组提交 | `internal/writer`：8192 缓冲 channel，单写协程，15ms / 64 条合并单事务；Shutdown Drain 排空 |
| 容灾 | `deploy/backup.sh`（pg_dump 自定义格式 + 14 份轮转）、`deploy/restore.sh`（pg_restore --clean） |
| systemd 部署 | `deploy/systemd/interview.service` + `deploy/install.sh` |

## API 对照（原 TS → Go handler）

| 路径 | 原文件（已删除） | Go |
|---|---|---|
| /api/llm（topic/reply/feedback/analyze，SSE） | api/llm.ts + _lib/llmRoute | internal/httpapi/llm.go + internal/llmroute |
| /api/asr、/api/asr-token | api/asr.ts | internal/httpapi/voice.go |
| /api/tts、/api/tts-token | api/tts.ts | internal/httpapi/voice_tts.go |
| /api/realtime-token、/api/realtime（WSS 代理） | api/realtime-token.ts + server/realtime-proxy.ts | voice_tts.go + internal/realtime |
| /api/session、/api/sessions/{id}[/analyze/report/visual] | api/session(s).ts + _sessions | internal/httpapi/session*.go |
| /api/message、/api/events、/api/feedback | 同名 | internal/httpapi/logs.go、feedback.go |
| /api/avatars[/presets] | api/avatars.ts | internal/httpapi/avatars.go |
| /api/settings（含 list-models/test-llm） | api/settings.ts + _lib/runtimeConfig | internal/httpapi/settings.go + internal/config |
| /api/pay?action=…（catalog/create/notify/return/query/refund/close/orders） | api/pay.ts + _lib/alipay/payStore/payCatalog | internal/httpapi/pay*.go + internal/pay + internal/store/payorder.go |
| /api/agent/interview（Machine Pay 402） | _lib/agentInterview/agentPay | internal/httpapi/agent.go + internal/pay/agent.go |
| /healthz、静态 + SPA 兜底 | server/prod-api.ts | internal/httpapi/router.go + internal/webui |

新增：`/api/pay?action=balance`（钱包练习额度热路径读；支付发货钩子按 SKU 入账，
`practice_5/20/50` → +5/20/50，幂等由 markPaid 条件更新保证）。

## 数据层

- 全新 PG schema（`internal/db/migrations/0001_init.sql`），合并 v0.7→v0.9.1；
  **不再保留 legacy 表与 schema 漂移自适应**（新库单路径）。
- JSONB / BOOLEAN / NUMERIC(12,2) / TIMESTAMPTZ 用原生类型；金额在 Go 层按定点字符串
  读写、整数分运算，禁止浮点比较。
- 行以 `map[string]any` 返回，TIMESTAMPTZ 转 RFC3339 毫秒串、JSONB 解析回对象，
  JSON 形状与 PG 时代的 `SELECT *` 完全一致。
- 所有写入经组提交器（单写协程批量事务）；需要持久化确认的路径（支付状态迁移、
  创建会话返回行）用 `Submit` 等待批次提交 ack，语义与原同步写一致。
- 迁移在启动时自动执行（`schema_migrations` 记账，幂等）。迁移器只跑 `*.sql`
  且跳过 `*.down.sql` —— 回滚脚本不会在启动时误执行。

## 构建与测试

```bash
# WSL/Linux（Go 1.26；pgx 纯 Go，无需 CGO/musl）：
bash backend/build.sh              # pnpm build + embed + 静态链接
SKIP_WEB=1 bash backend/build.sh   # 只构建后端
bash backend/dev-go.sh test ./...  # 全部 Go 测试（需要 PG，见下）
bash backend/dev-go.sh test -race ./...
```

测试用真实 PostgreSQL：每个测试建独立 schema（`search_path` 隔离，结束 DROP CASCADE）。
连接串取 `TEST_DATABASE_URL`，缺省 `postgres://interview:interview@127.0.0.1:5432/interview_test?sslmode=disable`；
连不上时相关测试自动 skip。CI 里由 `postgres:17-alpine` service 提供（见 `.github/workflows/ci.yml` 的 `go` job）。

产物 `backend/interview-server`：静态链接，`ldd` 报 not a dynamic executable。

### 前端占位产物

`internal/webui/dist/index.html` 是**提交进仓库的占位页**，存在的唯一理由是让
`//go:embed all:dist` 在全新 clone 上也能编译（否则报
`pattern all:dist: no matching files found`）。`build.sh` 会先 `rm -rf` 再整目录覆盖，
所以真实产物不会残留占位页。

副作用：跑过 `pnpm build` 之后 `git status` 会显示这个文件被改。提交前还原：

```bash
git checkout -- backend/internal/webui/dist/index.html
```

### 端到端冒烟

```bash
DATABASE_URL=postgres://interview:interview@127.0.0.1:5432/interview_local?sslmode=disable \
  bash backend/scripts/smoke.sh
```

真起二进制、真连 PG、真打 HTTP：healthz（含数据库探活与脱敏）、嵌入产物、SPA 兜底、
会话 CRUD、转写/事件/视觉、报告、状态迁移、级联删除、优雅停机与组提交排空。
输出是可复现的文本记录（`backend/screenshots/smoke-pg.txt`），不是截图。

## 可观测性

- `GET /healthz` 会真探数据库（2s 上限）：数据库不可用返回 **503** + `db_ok:false`，
  部署门禁与容器 healthcheck 都靠这个状态码。响应里的 `db` 字段只含 `host:port/db`，
  不含用户名与密码。
- 每个请求一条结构化访问日志（`request_id` / `method` / `path` / `status` / `bytes` /
  `duration_ms` / `ip`），`X-Request-Id` 客户端可自带、服务端总是回写。
- handler panic 由中间件兜住：记 `panic` + 完整 stack，回 500 JSON，连接不留在半开状态。
- 中间件包装器透出 `http.Flusher` 与 `http.Hijacker`，SSE 与 WebSocket 不受影响。
- `GET /metrics` 暴露 Prometheus 文本格式（`text/plain; version=0.0.4`）：
  `interview_http_requests_total{method,status}`、`interview_http_request_duration_seconds_{sum,count}`、
  `interview_http_inflight`、`interview_writer_{committed,batches,dropped,pending}`、
  `interview_realtime_active`、`interview_db_up`。手写实现，不引第三方库。
  与 healthz 一样不鉴权：只含计数与耗时，不含业务数据或凭据。

## 部署（ECS）

### 容器（推荐，与 CI 一致）

```bash
docker build -f backend/Dockerfile -t interview-server .
docker run --env-file backend/app.env -p 3000:3000 -v interview-data:/data interview-server
```

镜像三段构建：`node:24` 出前端产物 → `golang:1.26` 出静态二进制 → `debian:bookworm-slim`
运行时（非 root，`/data` 持久卷存 `.runtime-config.json`）。
`deploy-ecs.yml` 用的就是这个 Dockerfile。

### systemd（无容器）

```bash
sudo bash backend/deploy/install.sh backend/interview-server
# 填 /opt/interview/app.env：DATABASE_URL 必填，LISTEN_ADDR / READ_POOL_SIZE 可选
sudo systemctl restart interview.service

# 备份（建议加 cron）
sudo bash /opt/interview/backup.sh /var/backups/interview
# 灾难恢复
sudo bash /opt/interview/restore.sh /var/backups/interview/interview-20260101-030000.dump.gz
# 回滚 schema（破坏性，需 --yes）
DATABASE_URL=... bash backend/deploy/rollback.sh --yes
```


环境变量与原仓库一致（DEEPSEEK_* / STEPFUN_* / ALIPAY_* / SETTINGS_ADMIN_TOKEN / DATABASE_URL），
另加 LISTEN_ADDR（默认 :3000）、READ_POOL_SIZE（4-6）。
设置页 `.runtime-config.json` 覆盖层行为不变（0600、原子 rename、空串回落 env）；
用户配置页只有 LLM 文本 / 语音，支付宝、数据库、安全令牌在管理后台 `/admin`（API `scope=admin`）。
数据库连接串改动需重启（连接池在启动时建立）。
