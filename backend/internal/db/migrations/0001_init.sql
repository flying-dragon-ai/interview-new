-- ============================================================
-- interview-new Go 后端 · SQLite 初始 schema（v1.0）
-- 由 db/migration-v0.7.sql → v0.7.1-wallet → v0.8-format → v0.9-pay(+v0.9.1)
-- 合并翻译而来；全新数据库，不再保留 PG 时代的 legacy 表与漂移适配。
-- 约定：
--   JSONB      → TEXT（存 JSON 文本，API 层解析后回给前端）
--   TIMESTAMP  → TEXT（RFC3339 毫秒 UTC，strftime('%Y-%m-%dT%H:%M:%fZ','now')）
--   NUMERIC    → TEXT（金额定点字符串，禁止浮点；Go 层用整数分计算）
--   BOOLEAN    → INTEGER 0/1（API 层转回 JSON bool）
-- ============================================================

CREATE TABLE IF NOT EXISTS sessions (
    id             INTEGER PRIMARY KEY AUTOINCREMENT,
    company        TEXT NOT NULL,
    job_title      TEXT NOT NULL,
    topic          TEXT NOT NULL,
    topic_type     TEXT,
    roles          TEXT,                              -- JSON 数组
    voice_enabled  INTEGER NOT NULL DEFAULT 0,
    camera_enabled INTEGER NOT NULL DEFAULT 0,
    status         TEXT NOT NULL DEFAULT 'DISCUSSING',
    user_id        INTEGER,
    wallet_address TEXT,                              -- 小写 0x…42 字符
    format         TEXT NOT NULL DEFAULT 'lgd',       -- lgd | panel
    started_at     TEXT,
    ended_at       TEXT,
    created_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX IF NOT EXISTS idx_sessions_wallet  ON sessions(wallet_address);
CREATE INDEX IF NOT EXISTS idx_sessions_created ON sessions(created_at DESC);

CREATE TABLE IF NOT EXISTS transcripts (
    id                 INTEGER PRIMARY KEY AUTOINCREMENT,
    session_id         INTEGER NOT NULL REFERENCES sessions(id),
    speaker            TEXT,                          -- 'user' 或角色卡 id
    speaker_type       TEXT,                          -- user | ai
    speaker_id         TEXT,
    speaker_name       TEXT,
    message            TEXT NOT NULL,
    round              INTEGER NOT NULL DEFAULT 1,
    start_ms           REAL,
    end_ms             REAL,
    confidence         REAL,
    stepfun_segment_id TEXT,
    created_at         TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX IF NOT EXISTS idx_transcripts_session ON transcripts(session_id, created_at);

CREATE TABLE IF NOT EXISTS reports (
    id                      INTEGER PRIMARY KEY AUTOINCREMENT,
    session_id              INTEGER NOT NULL REFERENCES sessions(id),
    overall_score           REAL,
    dimension_scores        TEXT,                     -- JSON
    evidence_pool           TEXT,                     -- JSON
    suggestions             TEXT,                     -- JSON
    timing                  TEXT,
    voice_share             REAL,
    structural_contribution TEXT,
    interruption_handling   TEXT,
    created_at              TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX IF NOT EXISTS idx_reports_session ON reports(session_id, created_at DESC);

CREATE TABLE IF NOT EXISTS events (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    session_id   INTEGER NOT NULL REFERENCES sessions(id),
    event_type   TEXT,                                -- stage_change | interrupt | yield | speak_grant
    actor        TEXT,
    target       TEXT,
    timestamp_ms INTEGER,
    metadata     TEXT,                                -- JSON
    created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX IF NOT EXISTS idx_events_session ON events(session_id, timestamp_ms);

CREATE TABLE IF NOT EXISTS visual_features (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    session_id   INTEGER NOT NULL REFERENCES sessions(id),
    timestamp_ms REAL,
    eye_contact  REAL,
    emotion      TEXT,                                -- neutral | happy | nervous | serious
    head_pose    TEXT,                                -- JSON {pitch,yaw,roll}
    engagement   REAL
);
CREATE INDEX IF NOT EXISTS idx_visual_session ON visual_features(session_id, timestamp_ms);

CREATE TABLE IF NOT EXISTS avatars (
    id                INTEGER PRIMARY KEY AUTOINCREMENT,
    name              TEXT,
    industry          TEXT,
    type              TEXT,                           -- preset | uploaded
    asset_url         TEXT,
    viseme_asset_url  TEXT,
    emotion_asset_url TEXT,
    default_voice_id  TEXT,
    tags              TEXT,                           -- JSON
    created_at        TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX IF NOT EXISTS idx_avatars_industry ON avatars(industry);

-- ---- 支付（v0.9 / v0.9.1）----

CREATE TABLE IF NOT EXISTS pay_orders (
    id              INTEGER PRIMARY KEY AUTOINCREMENT,
    out_trade_no    TEXT NOT NULL UNIQUE,
    sku             TEXT NOT NULL,
    subject         TEXT NOT NULL,
    total_amount    TEXT NOT NULL,                    -- 定点字符串（元，两位小数）
    status          TEXT NOT NULL DEFAULT 'CREATED',  -- CREATED | PAID | CLOSED | REFUNDED | PARTIAL_REFUNDED
    trade_no        TEXT,
    buyer_id        TEXT,
    buyer_open_id   TEXT,
    app_id          TEXT,
    seller_id       TEXT,
    wallet_address  TEXT,
    session_id      INTEGER,
    paid_at         TEXT,
    closed_at       TEXT,
    refunded_amount TEXT NOT NULL DEFAULT '0.00',
    raw_notify      TEXT,                             -- JSON（已剔除 sign）
    request_hash    TEXT,                             -- AI 按量付费：请求体规范化哈希
    result_json     TEXT,                             -- AI 按量付费：已交付结果
    created_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now')),
    updated_at      TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX IF NOT EXISTS idx_pay_orders_wallet  ON pay_orders(wallet_address, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_pay_orders_status  ON pay_orders(status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_pay_orders_trade   ON pay_orders(trade_no);
CREATE INDEX IF NOT EXISTS idx_pay_orders_request ON pay_orders(request_hash, created_at DESC);

CREATE TABLE IF NOT EXISTS pay_notify_events (
    id           INTEGER PRIMARY KEY AUTOINCREMENT,
    notify_id    TEXT NOT NULL UNIQUE,
    out_trade_no TEXT NOT NULL,
    trade_no     TEXT,
    trade_status TEXT,
    raw_params   TEXT NOT NULL,                       -- JSON
    created_at   TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);
CREATE INDEX IF NOT EXISTS idx_pay_notify_out_trade ON pay_notify_events(out_trade_no);

-- ---- 钱包练习额度（发货钩子落地；热路径内存化的持久化底座）----
-- 余额的权威读写在 Go 进程内存（atomic + 按账号细粒度锁），
-- 本表只是组提交落盘的快照，重启时从这里恢复。
CREATE TABLE IF NOT EXISTS wallet_credits (
    wallet_address TEXT PRIMARY KEY,
    balance        INTEGER NOT NULL DEFAULT 0,
    updated_at     TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%fZ','now'))
);