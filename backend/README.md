# interview-new Go 后端（go-sqlite-backend 分支）

原生 Go + 静态编译 SQLite 的单二进制后端，从 0 重构原 `api/*.ts`（Vercel/ECS Node）全部 API。
前端 `src/` 零改动：路径、方法、状态码、JSON/SSE 契约逐条对齐。

## 架构硬约束（实现位置）

| 约束 | 实现 |
|---|---|
| 零外部中间件 / 零 ORM / 无 Docker·PG·Redis | 仅 stdlib + mattn/go-sqlite3 + gorilla/websocket；SQL 手写 |
| embed.FS 单二进制 | `internal/webui`（前端 dist）+ `internal/db/migrations`（SQL 迁移） |
| ReadDB / WriteDB 显式拆分 | `internal/db/db.go`：两个 `sql.DB` + 连接级 PRAGMA connector |
| WAL / NORMAL / mmap 128MiB / cache -32000 | 同上，`pragmaConnector` 每条物理连接建立时执行 |
| ReadDB `mode=ro&_query_only=on`，4-6 连接 | DSN 字面量 + `PRAGMA query_only=ON` 双保险；池大小钳制 [4,6] |
| WriteDB `SetMaxOpenConns(1)` + `_txlock=immediate` + `sync.Mutex` | `db.DB.WriteMu` 串行化一切写入 |
| 热路径内存化 | `internal/config`（atomic.Pointer 配置快照）、`internal/hot`（限流分片锁 + 钱包额度 atomic/账号锁）、`internal/realtime`（活跃连接 atomic）、LLM 路由按快照热读 |
| 异步组提交 | `internal/writer`：8192 缓冲 channel，单写协程，15ms / 64 条合并单事务；Shutdown Drain 排空 |
| `wal_autocheckpoint=0` | WriteDB 连接 PRAGMA；checkpoint 控制权交给 Litestream |
| Litestream 10s → R2 + 一键 restore | `deploy/litestream.yml`、`deploy/restore.sh`、`deploy/systemd/litestream.service` |
| systemd 部署 | `deploy/systemd/interview.service` + `deploy/install.sh` |

## API 对照（原 TS → Go handler）

| 路径 | 原文件 | Go |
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

## 数据层语义变化（相对 PG 时代）

- 全新 SQLite schema（`internal/db/migrations/0001_init.sql`），合并 v0.7→v0.9.1；
  **不再保留 legacy 表与 schema 漂移自适应**（新库单路径）。
- JSONB→TEXT（API 层解析回对象）、BOOLEAN→0/1（API 层转回 bool）、
  NUMERIC→定点 TEXT（Go 整数分运算，禁止浮点比较）、TIMESTAMP→RFC3339 毫秒 TEXT。
- 所有写入经组提交器（单写协程批量事务）；需要持久化确认的路径（支付状态迁移、
  创建会话返回行）用 `Submit` 等待批次提交 ack，语义与原同步写一致。
- `DATABASE_URL` 配置项退役，替换为 `INTERVIEW_DB_PATH` / `READ_POOL_SIZE`
  （改动需重启；设置页分组已同步更新）。

## 构建与测试

```bash
# WSL/Linux（Go 1.26 + musl-tools）：
bash backend/build.sh              # pnpm build + embed + musl 静态链接
SKIP_WEB=1 bash backend/build.sh   # 只构建后端
bash backend/dev-go.sh test ./...  # 全部 Go 测试
bash backend/dev-go.sh test -race ./internal/writer/... ./internal/hot/...
```

产物 `backend/interview-server`：静态链接，`ldd` 报 not a dynamic executable。

## 部署

```bash
sudo bash backend/deploy/install.sh backend/interview-server
# 填 /opt/interview/app.env（LLM/StepFun/支付宝密钥）
# 填 /opt/interview/litestream.yml 的 R2 endpoint + litestream.env 凭据
sudo systemctl enable --now litestream.service
# 灾难恢复：
sudo bash /opt/interview/restore.sh
```

环境变量与原仓库一致（DEEPSEEK_* / STEPFUN_* / ALIPAY_* / SETTINGS_ADMIN_TOKEN），
另加 LISTEN_ADDR（默认 :3000）、INTERVIEW_DB_PATH、READ_POOL_SIZE。
设置页 `.runtime-config.json` 覆盖层行为不变（0600、原子 rename、空串回落 env）。
