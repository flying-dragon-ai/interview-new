// Package db 提供 ReadDB / WriteDB 双连接池的 SQLite 访问层。
//
// 架构约束（硬性）：
//   - WAL + synchronous=NORMAL + mmap_size=128MiB + cache_size=-32000
//   - ReadDB：mode=ro&_query_only=on，4-6 条连接并发读
//   - WriteDB：SetMaxOpenConns(1) + _txlock=immediate + Go 层 sync.Mutex 串行化
//   - wal_autocheckpoint=0：WAL checkpoint 控制权完全交给 Litestream
package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"embed"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"sync"
	"time"

	sqlite3 "github.com/mattn/go-sqlite3"
)

//go:embed migrations/*.sql
var migrationFS embed.FS

// 底层 PRAGMA（WriteDB 连接建立时执行；ReadDB 只执行读侧安全项）。
const (
	pragmaJournalWAL     = "PRAGMA journal_mode = WAL"
	pragmaSynchronous    = "PRAGMA synchronous = NORMAL"
	pragmaMmapSize       = "PRAGMA mmap_size = 134217728"
	pragmaCacheSize      = "PRAGMA cache_size = -32000"
	pragmaWalAutocheckpt = "PRAGMA wal_autocheckpoint = 0"
	pragmaQueryOnly      = "PRAGMA query_only = ON"
)

// DB 持有读写两个显式拆分的连接池。
type DB struct {
	Read  *sql.DB
	Write *sql.DB
	// WriteMu 在 Go 层串行化所有写入（含组提交协程与同步写路径），
	// 与 SetMaxOpenConns(1) + _txlock=immediate 双保险，杜绝 SQLITE_BUSY。
	WriteMu sync.Mutex
	path    string
}

// Options 控制连接池参数。
type Options struct {
	// ReadPoolSize 读连接数，强制落在 [4,6]；0 取默认 6。
	ReadPoolSize int
}

// pragmaConnector 包装 mattn/go-sqlite3：每条物理连接建立后立即执行 PRAGMA。
// database/sql 池化复用连接，PRAGMA 是连接级状态，必须在 Connect 时设置。
type pragmaConnector struct {
	dsn     string
	pragmas []string
}

func (c *pragmaConnector) Connect(ctx context.Context) (driver.Conn, error) {
	drv := &sqlite3.SQLiteDriver{}
	conn, err := drv.Open(c.dsn)
	if err != nil {
		return nil, err
	}
	execer, ok := conn.(driver.ExecerContext)
	if !ok {
		_ = conn.Close()
		return nil, fmt.Errorf("sqlite3 连接不支持 ExecerContext")
	}
	for _, p := range c.pragmas {
		if _, err := execer.ExecContext(ctx, p, nil); err != nil {
			_ = conn.Close()
			return nil, fmt.Errorf("执行 %q 失败: %w", p, err)
		}
	}
	return conn, nil
}

func (c *pragmaConnector) Driver() driver.Driver { return &sqlite3.SQLiteDriver{} }

// Open 打开（必要时创建）数据库：先以读写模式建库 + 跑迁移，再开只读池。
func Open(path string, opts Options) (*DB, error) {
	if path == "" {
		return nil, fmt.Errorf("数据库路径为空")
	}
	if dir := filepath.Dir(path); dir != "" && dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return nil, fmt.Errorf("创建数据目录失败: %w", err)
		}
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

	// WriteDB：单连接 + immediate 事务锁。wal_autocheckpoint=0 在建库第一时间生效。
	writeDSN := "file:" + path + "?_busy_timeout=10000&_txlock=immediate&_foreign_keys=on"
	write := sql.OpenDB(&pragmaConnector{
		dsn: writeDSN,
		pragmas: []string{
			pragmaJournalWAL,
			pragmaSynchronous,
			pragmaMmapSize,
			pragmaCacheSize,
			pragmaWalAutocheckpt,
		},
	})
	write.SetMaxOpenConns(1)
	write.SetMaxIdleConns(1)
	write.SetConnMaxLifetime(0)

	d := &DB{Write: write, path: path}
	if err := d.migrate(context.Background()); err != nil {
		_ = write.Close()
		return nil, fmt.Errorf("迁移失败: %w", err)
	}

	// ReadDB：强制只读（DSN mode=ro&_query_only=on + 连接级 PRAGMA 双保险）。
	readDSN := "file:" + path + "?mode=ro&_query_only=on&_busy_timeout=10000&_foreign_keys=on"
	read := sql.OpenDB(&pragmaConnector{
		dsn: readDSN,
		pragmas: []string{
			pragmaSynchronous,
			pragmaMmapSize,
			pragmaCacheSize,
			pragmaQueryOnly,
		},
	})
	read.SetMaxOpenConns(readPool)
	read.SetMaxIdleConns(readPool)
	read.SetConnMaxLifetime(0)
	d.Read = read

	// 预热一条读连接，尽早暴露 ro 配置错误。
	if err := d.Read.PingContext(context.Background()); err != nil {
		_ = read.Close()
		_ = write.Close()
		return nil, fmt.Errorf("只读池初始化失败: %w", err)
	}
	return d, nil
}

// Path 返回数据库文件路径。
func (d *DB) Path() string { return d.path }

// WithWriteTx 在 WriteMu 保护下执行一个 immediate 事务。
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

// migrate 按文件名顺序应用 embed 的 SQL 迁移（幂等，schema_migrations 记账）。
func (d *DB) migrate(ctx context.Context) error {
	d.WriteMu.Lock()
	defer d.WriteMu.Unlock()
	if _, err := d.Write.ExecContext(ctx,
		`CREATE TABLE IF NOT EXISTS schema_migrations (version TEXT PRIMARY KEY, applied_at TEXT NOT NULL)`); err != nil {
		return err
	}
	entries, err := fs.ReadDir(migrationFS, "migrations")
	if err != nil {
		return err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Strings(names)
	for _, name := range names {
		var exists int
		if err := d.Write.QueryRowContext(ctx,
			`SELECT COUNT(*) FROM schema_migrations WHERE version = ?`, name).Scan(&exists); err != nil {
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
			`INSERT INTO schema_migrations (version, applied_at) VALUES (?, ?)`,
			name, time.Now().UTC().Format("2006-01-02T15:04:05.000Z")); err != nil {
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
