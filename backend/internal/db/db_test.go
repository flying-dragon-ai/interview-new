package db

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
)

func openTemp(t *testing.T, opts Options) *DB {
	t.Helper()
	path := filepath.Join(t.TempDir(), "test.db")
	d, err := Open(path, opts)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}

func pragmaInt(t *testing.T, d *DB, query string) int64 {
	t.Helper()
	var v int64
	if err := d.Write.QueryRow(query).Scan(&v); err != nil {
		t.Fatalf("%s: %v", query, err)
	}
	return v
}

// 架构硬性约束：WAL / NORMAL / mmap 128MiB / cache -32000 / wal_autocheckpoint=0。
func TestWritePragmas(t *testing.T) {
	d := openTemp(t, Options{})
	var mode string
	if err := d.Write.QueryRow("PRAGMA journal_mode").Scan(&mode); err != nil || mode != "wal" {
		t.Fatalf("journal_mode = %q (err %v), want wal", mode, err)
	}
	if v := pragmaInt(t, d, "PRAGMA synchronous"); v != 1 {
		t.Fatalf("synchronous = %d, want 1 (NORMAL)", v)
	}
	if v := pragmaInt(t, d, "PRAGMA mmap_size"); v != 134217728 {
		t.Fatalf("mmap_size = %d, want 134217728", v)
	}
	if v := pragmaInt(t, d, "PRAGMA cache_size"); v != -32000 {
		t.Fatalf("cache_size = %d, want -32000", v)
	}
	if v := pragmaInt(t, d, "PRAGMA wal_autocheckpoint"); v != 0 {
		t.Fatalf("wal_autocheckpoint = %d, want 0（checkpoint 交给 Litestream）", v)
	}
}

// ReadDB 强制只读：query_only=1，写操作必须失败。
func TestReadPoolReadOnly(t *testing.T) {
	d := openTemp(t, Options{})
	var qo int64
	if err := d.Read.QueryRow("PRAGMA query_only").Scan(&qo); err != nil || qo != 1 {
		t.Fatalf("read query_only = %d (err %v), want 1", qo, err)
	}
	if _, err := d.Read.Exec("INSERT INTO avatars (name) VALUES ('x')"); err == nil {
		t.Fatal("只读池执行 INSERT 竟然成功")
	}
}

// 连接池规格：Write 单连接；Read 4-6 条（越界钳制）。
func TestPoolSizes(t *testing.T) {
	d := openTemp(t, Options{ReadPoolSize: 99})
	if got := d.Write.Stats().MaxOpenConnections; got != 1 {
		t.Fatalf("Write MaxOpenConnections = %d, want 1", got)
	}
	if got := d.Read.Stats().MaxOpenConnections; got != 6 {
		t.Fatalf("Read MaxOpenConnections = %d, want 6（99 钳制到 6）", got)
	}
	d2 := openTemp(t, Options{ReadPoolSize: 2})
	if got := d2.Read.Stats().MaxOpenConnections; got != 4 {
		t.Fatalf("Read MaxOpenConnections = %d, want 4（2 钳制到 4）", got)
	}
}

// 迁移幂等：重复 Open 不重复建表、不报错。
func TestMigrateIdempotent(t *testing.T) {
	path := filepath.Join(t.TempDir(), "test.db")
	d1, err := Open(path, Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d1.Write.Exec("INSERT INTO sessions (company, job_title, topic) VALUES ('c','j','t')"); err != nil {
		t.Fatal(err)
	}
	_ = d1.Close()
	d2, err := Open(path, Options{})
	if err != nil {
		t.Fatalf("二次 Open: %v", err)
	}
	defer d2.Close()
	var n int64
	if err := d2.Read.QueryRow("SELECT COUNT(*) FROM sessions").Scan(&n); err != nil || n != 1 {
		t.Fatalf("数据丢失或迁移重跑: n=%d err=%v", n, err)
	}
	var versions int64
	_ = d2.Write.QueryRow("SELECT COUNT(*) FROM schema_migrations").Scan(&versions)
	if versions != 1 {
		t.Fatalf("schema_migrations = %d, want 1", versions)
	}
}

// immediate 事务锁 + WriteMu：并发写不产生 SQLITE_BUSY。
func TestConcurrentWritesNoBusy(t *testing.T) {
	d := openTemp(t, Options{})
	ctx := context.Background()
	const n = 64
	done := make(chan error, n)
	for i := 0; i < n; i++ {
		go func() {
			done <- d.WithWriteTx(ctx, func(tx *sql.Tx) error {
				_, err := tx.ExecContext(ctx, "INSERT INTO avatars (name) VALUES ('x')")
				return err
			})
		}()
	}
	for i := 0; i < n; i++ {
		if err := <-done; err != nil {
			t.Fatalf("并发写入失败（SQLITE_BUSY 防线失效）: %v", err)
		}
	}
	var count int64
	if err := d.Read.QueryRow("SELECT COUNT(*) FROM avatars").Scan(&count); err != nil || count != n {
		t.Fatalf("count = %d (err %v), want %d", count, err, n)
	}
}
