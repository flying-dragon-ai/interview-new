-- ============================================================
-- interview-new Go 后端 · PostgreSQL 初始 schema（v1.0）
-- 由 db/migration-v0.7.sql → v0.7.1-wallet → v0.8-format → v0.9-pay(+v0.9.1)
-- 合并而来；全新数据库，不再保留 PG 时代的 legacy 表与漂移适配。
-- 与 SQLite 版本的差异：JSONB / BOOLEAN / NUMERIC / TIMESTAMPTZ 用原生类型，
-- 金额一律 NUMERIC(12,2)（Go 层按定点字符串读写，禁止浮点比较）。
-- ============================================================

CREATE TABLE IF NOT EXISTS sessions (
    id             BIGSERIAL PRIMARY KEY,
    company        TEXT NOT NULL,
    job_title      TEXT NOT NULL,
    topic          TEXT NOT NULL,
    topic_type     TEXT,
    roles          JSONB,
    voice_enabled  BOOLEAN NOT NULL DEFAULT FALSE,
    camera_enabled BOOLEAN NOT NULL DEFAULT FALSE,
    status         TEXT NOT NULL DEFAULT 'DISCUSSING',
    user_id        BIGINT,
    wallet_address VARCHAR(42),
    format         TEXT NOT NULL DEFAULT 'lgd',
    started_at     TIMESTAMPTZ,
    ended_at       TIMESTAMPTZ,
    created_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_sessions_wallet  ON sessions(wallet_address);
CREATE INDEX IF NOT EXISTS idx_sessions_created ON sessions(created_at DESC);

CREATE TABLE IF NOT EXISTS transcripts (
    id                 BIGSERIAL PRIMARY KEY,
    session_id         BIGINT NOT NULL REFERENCES sessions(id),
    speaker            TEXT,
    speaker_type       TEXT,
    speaker_id         TEXT,
    speaker_name       TEXT,
    message            TEXT NOT NULL,
    round              INTEGER NOT NULL DEFAULT 1,
    start_ms           DOUBLE PRECISION,
    end_ms             DOUBLE PRECISION,
    confidence         DOUBLE PRECISION,
    stepfun_segment_id TEXT,
    created_at         TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_transcripts_session ON transcripts(session_id, created_at);

CREATE TABLE IF NOT EXISTS reports (
    id                      BIGSERIAL PRIMARY KEY,
    session_id              BIGINT NOT NULL REFERENCES sessions(id),
    overall_score           DOUBLE PRECISION,
    dimension_scores        JSONB,
    evidence_pool           JSONB,
    suggestions             JSONB,
    timing                  TEXT,
    voice_share             DOUBLE PRECISION,
    structural_contribution TEXT,
    interruption_handling   TEXT,
    created_at              TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_reports_session ON reports(session_id, created_at DESC);

CREATE TABLE IF NOT EXISTS events (
    id           BIGSERIAL PRIMARY KEY,
    session_id   BIGINT NOT NULL REFERENCES sessions(id),
    event_type   TEXT,
    actor        TEXT,
    target       TEXT,
    timestamp_ms BIGINT,
    metadata     JSONB,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_events_session ON events(session_id, timestamp_ms);

CREATE TABLE IF NOT EXISTS visual_features (
    id           BIGSERIAL PRIMARY KEY,
    session_id   BIGINT NOT NULL REFERENCES sessions(id),
    timestamp_ms DOUBLE PRECISION,
    eye_contact  DOUBLE PRECISION,
    emotion      TEXT,
    head_pose    JSONB,
    engagement   DOUBLE PRECISION
);
CREATE INDEX IF NOT EXISTS idx_visual_session ON visual_features(session_id, timestamp_ms);

CREATE TABLE IF NOT EXISTS avatars (
    id                BIGSERIAL PRIMARY KEY,
    name              TEXT,
    industry          TEXT,
    type              TEXT,
    asset_url         TEXT,
    viseme_asset_url  TEXT,
    emotion_asset_url TEXT,
    default_voice_id  TEXT,
    tags              JSONB,
    created_at        TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_avatars_industry ON avatars(industry);

-- ---- 支付（v0.9 / v0.9.1）----

CREATE TABLE IF NOT EXISTS pay_orders (
    id              BIGSERIAL PRIMARY KEY,
    out_trade_no    VARCHAR(64) NOT NULL UNIQUE,
    sku             VARCHAR(32) NOT NULL,
    subject         VARCHAR(256) NOT NULL,
    total_amount    NUMERIC(12,2) NOT NULL,
    status          VARCHAR(24) NOT NULL DEFAULT 'CREATED',
    trade_no        VARCHAR(64),
    buyer_id        VARCHAR(128),
    buyer_open_id   VARCHAR(128),
    app_id          VARCHAR(32),
    seller_id       VARCHAR(30),
    wallet_address  VARCHAR(42),
    session_id      BIGINT,
    paid_at         TIMESTAMPTZ,
    closed_at       TIMESTAMPTZ,
    refunded_amount NUMERIC(12,2) NOT NULL DEFAULT 0,
    raw_notify      JSONB,
    request_hash    VARCHAR(64),
    result_json     JSONB,
    created_at      TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at      TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_pay_orders_wallet  ON pay_orders(wallet_address, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_pay_orders_status  ON pay_orders(status, created_at DESC);
CREATE INDEX IF NOT EXISTS idx_pay_orders_trade   ON pay_orders(trade_no);
CREATE INDEX IF NOT EXISTS idx_pay_orders_request ON pay_orders(request_hash, created_at DESC);

CREATE TABLE IF NOT EXISTS pay_notify_events (
    id           BIGSERIAL PRIMARY KEY,
    notify_id    VARCHAR(128) NOT NULL UNIQUE,
    out_trade_no VARCHAR(64) NOT NULL,
    trade_no     VARCHAR(64),
    trade_status VARCHAR(32),
    raw_params   JSONB NOT NULL,
    created_at   TIMESTAMPTZ NOT NULL DEFAULT now()
);
CREATE INDEX IF NOT EXISTS idx_pay_notify_out_trade ON pay_notify_events(out_trade_no);

-- ---- 钱包练习额度 ----
-- 余额的权威读写在 Go 进程内存（atomic + 按账号细粒度锁），
-- 本表是组提交落盘的快照，重启时从这里恢复。
CREATE TABLE IF NOT EXISTS wallet_credits (
    wallet_address VARCHAR(42) PRIMARY KEY,
    balance        BIGINT NOT NULL DEFAULT 0,
    updated_at     TIMESTAMPTZ NOT NULL DEFAULT now()
);
