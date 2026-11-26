// Package db 提供 ReadDB / WriteDB 双连接池的 PostgreSQL 访问层。
//
// 架构约束（硬性）：
//   - ReadDB：只读会话（default_transaction_read_only=on + 连接级 SET），4-6 条连接并发读
//   - WriteDB：SetMaxOpenConns(1) + Go 层 sync.Mutex 串行化，配合组提交批量事务
//   - 连接级参数：statement_timeout / idle_in_transaction_session_timeout / application_name
//
// 说明：本包从 SQLite 版本迁移而来。SQLite 的 WAL / mmap / cache_size / wal_autocheckpoint
// 属于嵌入式引擎参数，PostgreSQL 由服务端统一管理，这里换成等价的会话级约束。
package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"embed"
	"fmt"
	"io/fs"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// DB 持有读写两个显式拆分的连接池。
type DB struct {
	Read  *sql.DB
	Write *sql.DB
	// WriteMu 在 Go 层串行化所有写入（含组提交协程与同步写路径），
	// 与 WriteDB 单连接双保险，避免连接争用与长事务堆积。
	WriteMu sync.Mutex
	dsn     string
}

// Options 控制连接池参数。
type Options struct {
	// ReadPoolSize 读连接数，强制落在 [4,6]；0 取默认 6。
	ReadPoolSize int
	// StatementTimeout 单语句超时；0 取默认 30s。
	StatementTimeout time.Duration
	// IdleTxTimeout 事务内空闲超时；0 取默认 60s。
	IdleTxTimeout time.Duration
}

// roConnector 包装 pgx 连接器：每条物理连接建立后立即切只读会话。
// database/sql 池化复用连接，会话状态是连接级的，必须在 Connect 时设置。
type roConnector struct {
	inner driver.Connector
}

func (c roConnector) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := c.inner.Connect(ctx)
	if err != nil {
		return nil, err
	}
	execer, ok := conn.(driver.ExecerContext)
	if !ok {
		_ = conn.Close()
		return nil, fmt.Errorf("pgx 连接不支持 ExecerContext")
	}
	if _, err := execer.ExecContext(ctx, "SET SESSION CHARACTERISTICS AS TRANSACTION READ ONLY", nil); err != nil {
		_ = conn.Close()
		return nil, fmt.Errorf("只读会话设置失败: %w", err)
	}
	return conn, nil
}

func (c roConnector) Driver() driver.Driver { return c.inner.Driver() }

// Open 连接 PostgreSQL：先跑迁移（写池），再开只读池。
func Open(dsn string, opts Options) (*DB, error) {
	dsn = strings.TrimSpace(dsn)
	if dsn == "" {
		return nil, fmt.Errorf("DATABASE_URL 未配置")
	}
	readPool := opts.ReadPoolSize
	if readPool == 0 {
		readPool = 6
	}
	if readPool < 4 {
		readPool = 4
	}
	if readPool > 6 {
		readPool = 6
	}
	stmtTimeout := opts.StatementTimeout
	if stmtTimeout == 0 {
		stmtTimeout = 30 * time.Second
	}
	idleTx := opts.IdleTxTimeout
	if idleTx == 0 {
		idleTx = 60 * time.Second
	}

	writeCfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return nil, fmt.Errorf("DATABASE_URL 解析失败: %w", err)
	}
	writeCfg.RuntimeParams["application_name"] = "interview-write"
	writeCfg.RuntimeParams["statement_timeout"] = fmt.Sprintf("%d", stmtTimeout.Milliseconds())
	writeCfg.RuntimeParams["idle_in_transaction_session_timeout"] = fmt.Sprintf("%d", idleTx.Milliseconds())
	write := sql.OpenDB(stdlib.GetConnector(*writeCfg))
	write.SetMaxOpenConns(1)
	write.SetMaxIdleConns(1)
	write.SetConnMaxLifetime(0)

	d := &DB{Write: write, dsn: redactDSN(dsn)}
	if err := d.migrate(context.Background()); err != nil {
		_ = write.Close()
		return nil, fmt.Errorf("迁移失败: %w", err)
	}

	readCfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		_ = write.Close()
		return nil, fmt.Errorf("DATABASE_URL 解析失败: %w", err)
	}
	readCfg.RuntimeParams["application_name"] = "interview-read"
	readCfg.RuntimeParams["statement_timeout"] = fmt.Sprintf("%d", stmtTimeout.Milliseconds())
	// 双保险：连接参数 + 连接建立后的 SET SESSION。
	readCfg.RuntimeParams["default_transaction_read_only"] = "on"
	read := sql.OpenDB(roConnector{inner: stdlib.GetConnector(*readCfg)})
	read.SetMaxOpenConns(readPool)
	read.SetMaxIdleConns(readPool)
	read.SetConnMaxLifetime(0)
	d.Read = read

	// 预热一条读连接，尽早暴露只读配置错误。
	if err := d.Read.PingContext(context.Background()); err != nil {
		_ = read.Close()
		_ = write.Close()
		return nil, fmt.Errorf("只读池初始化失败: %w", err)
	}
	return d, nil
}

// DSN 返回脱敏后的连接串（日志用，不含密码）。
func (d *DB) DSN() string { return d.dsn }

// Host 返回脱敏后的 host:port/db（healthz 用，不含用户名与密码）。
func (d *DB) Host() string {
	cfg, err := pgx.ParseConfig(d.dsn)
	if err != nil {
		return "?"
	}
	host := cfg.Host
	if host == "" {
		host = "?"
	}
	return fmt.Sprintf("%s:%d/%s", host, cfg.Port, cfg.Database)
}

// Ping 探活读池（healthz 用）。读池不可用即视为整体不可用：
// 写池单连接，读池挂了写池也撑不住业务。
func (d *DB) Ping(ctx context.Context) error {
	return d.Read.PingContext(ctx)
}

func redactDSN(dsn string) string {
	cfg, err := pgx.ParseConfig(dsn)
	if err != nil {
		return "(unparsed)"
	}
	host := cfg.Host
	if host == "" {
		host = "?"
	}
	return fmt.Sprintf("postgres://%s@%s:%d/%s", cfg.User, host, cfg.Port, cfg.Database)
}

// WithWriteTx 在 WriteMu 保护下执行一个事务。
func (d *DB) WithWriteTx(ctx context.Context, fn func(tx *sql.Tx) error) error {
	d.WriteMu.Lock()
	defer d.WriteMu.Unlock()
	tx, err := d.Write.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		_ = tx.Rollback()
		return err
	}
	return tx.Commit()
}

// isForwardMigration 判定一个文件名是否该在启动时执行。
// 只跑 *.sql，且跳过 *.down.sql —— 回滚脚本由 deploy/rollback.sh 手工执行，
// 混进启动流程会把刚建好的表删掉。非 .sql 文件（README 等）同样跳过。
func isForwardMigration(name string) bool {
	return strings.HasSuffix(name, ".sql") && !strings.HasSuffix(name, ".down.sql")
}

// migrate 按文件名顺序应用 embed 的 SQL 迁移（幂等，schema_migrations 记账）。
func (d *DB) migrate(ctx context.Context) error {
	d.WriteMu.Lock()
	defer d.WriteMu.Unlock()
	if _, err := d.Write.ExecContext(ctx,
		`CREATE TABLE IF NOT EXISTS schema_migrations (version TEXT PRIMARY KEY, applied_at TIMESTAMPTZ NOT NULL DEFAULT now())`); err != nil {
		return err
	}
	entries, err := fs.ReadDir(migrationFS, "migrations")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		if isForwardMigration(e.Name()) {
			names = append(names, e.Name())
		}
	}

	sort.Strings(names)
	for _, name := range names {
		var exists int
		if err := d.Write.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM schema_migrations WHERE version = $1`, name).Scan(&exists); err != nil {
			return err
		}
		if exists > 0 {
			continue
		}
		body, err := migrationFS.ReadFile("migrations/" + name)
		if err != nil {
			return err
		}
		tx, err := d.Write.BeginTx(ctx, nil)
		if err != nil {
			return err
		}
		if _, err := tx.ExecContext(ctx, string(body)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("迁移 %s: %w", name, err)
		}
		if _, err := tx.ExecContext(ctx,
			`INSERT INTO schema_migrations (version) VALUES ($1)`, name); err != nil {
			_ = tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// Close 关闭两个池（先读后写）。
func (d *DB) Close() error {
	errRead := d.Read.Close()
	errWrite := d.Write.Close()
	if errRead != nil {
		return errRead
	}
	return errWrite
}
