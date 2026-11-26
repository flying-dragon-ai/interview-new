-- ============================================================
-- 0001_init 的回滚脚本（手工执行，不进启动流程）
--
-- 用法：
--   psql "$DATABASE_URL" -v ON_ERROR_STOP=1 -f backend/internal/db/migrations/0001_init.down.sql
--   或 bash backend/deploy/rollback.sh
--
-- 注意：这是**破坏性**操作，会删掉全部业务数据。
-- 迁移器只跑 *.sql 且跳过 *.down.sql（见 internal/db/db.go migrate），
-- 所以这个文件不会被服务启动时误执行。
-- ============================================================

BEGIN;

-- 按外键依赖倒序删除。
DROP TABLE IF EXISTS wallet_credits;
DROP TABLE IF EXISTS pay_notify_events;
DROP TABLE IF EXISTS pay_orders;
DROP TABLE IF EXISTS avatars;
DROP TABLE IF EXISTS visual_features;
DROP TABLE IF EXISTS events;
DROP TABLE IF EXISTS reports;
DROP TABLE IF EXISTS transcripts;
DROP TABLE IF EXISTS sessions;

-- 记账表最后删：删掉它意味着「下次启动会重新跑 0001_init」。
DROP TABLE IF EXISTS schema_migrations;

COMMIT;
