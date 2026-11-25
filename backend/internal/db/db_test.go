package db_test

import (
	"context"
	"database/sql"
	"testing"

	"interview/backend/internal/db"
	"interview/backend/internal/dbtest"
)

func openTemp(t *testing.T, opts db.Options) *db.DB {
	t.Helper()
	return dbtest.Open(t, opts)
}

// 架构硬性约束：ReadDB 只读会话、WriteDB 单连接、读池 4-6 条。
func TestReadPoolReadOnly(t *testing.T) {
	d := openTemp(t, db.Options{})
	var ro string
	if err := d.Read.QueryRow("SHOW default_transaction_read_only").Scan(&ro); err != nil || ro != "on" {
		t.Fatalf("read default_transaction_read_only = %q (err %v), want on", ro, err)
	}
	if _, err := d.Read.Exec("INSERT INTO avatars (name) VALUES ('x')"); err == nil {
		t.Fatal("只读池执行 INSERT 竟然成功")
	}
	// 写池必须可写
	if _, err := d.Write.Exec("INSERT INTO avatars (name) VALUES ('x')"); err != nil {
		t.Fatalf("写池 INSERT 失败: %v", err)
	}
}

func TestPoolSizes(t *testing.T) {
	d := openTemp(t, db.Options{ReadPoolSize: 99})
	if got := d.Write.Stats().MaxOpenConnections; got != 1 {
		t.Fatalf("Write MaxOpenConnections = %d, want 1", got)
	}
	if got := d.Read.Stats().MaxOpenConnections; got != 6 {
		t.Fatalf("Read MaxOpenConnections = %d, want 6（99 钳制到 6）", got)
	}
	d2 := openTemp(t, db.Options{ReadPoolSize: 2})
	if got := d2.Read.Stats().MaxOpenConnections; got != 4 {
		t.Fatalf("Read MaxOpenConnections = %d, want 4（2 钳制到 4）", got)
	}
}

// 会话级参数：statement_timeout / application_name 生效。
func TestSessionParams(t *testing.T) {
	d := openTemp(t, db.Options{})
	var appName string
	if err := d.Write.QueryRow("SHOW application_name").Scan(&appName); err != nil || appName != "interview-write" {
		t.Fatalf("write application_name = %q (err %v)", appName, err)
	}
	if err := d.Read.QueryRow("SHOW application_name").Scan(&appName); err != nil || appName != "interview-read" {
		t.Fatalf("read application_name = %q (err %v)", appName, err)
	}
	var timeout string
	if err := d.Write.QueryRow("SHOW statement_timeout").Scan(&timeout); err != nil || timeout == "0" {
		t.Fatalf("statement_timeout = %q (err %v), want 非 0", timeout, err)
	}
}

// 迁移幂等：重复 Open 不重复建表、不报错、数据保留。
func TestMigrateIdempotent(t *testing.T) {
	dsn := dbtest.SchemaDSN(t)
	d1, err := db.Open(dsn, db.Options{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := d1.Write.Exec("INSERT INTO sessions (company, job_title, topic) VALUES ('c','j','t')"); err != nil {
		t.Fatal(err)
	}
	_ = d1.Close()
	d2, err := db.Open(dsn, db.Options{})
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

// WriteMu + 单连接：并发写不产生连接争用错误。
func TestConcurrentWritesNoBusy(t *testing.T) {
	d := openTemp(t, db.Options{})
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
			t.Fatalf("并发写入失败: %v", err)
		}
	}
	var count int64
	if err := d.Read.QueryRow("SELECT COUNT(*) FROM avatars").Scan(&count); err != nil || count != n {
		t.Fatalf("count = %d (err %v), want %d", count, err, n)
	}
}

// DSN 脱敏：日志里不能出现密码。
func TestDSNRedacted(t *testing.T) {
	d := openTemp(t, db.Options{})
	dsn := d.DSN()
	if dsn == "" || dsn == "(unparsed)" {
		t.Fatalf("DSN = %q", dsn)
	}
	if contains(dsn, "interview:interview") {
		t.Fatalf("DSN 未脱敏: %s", dsn)
	}
}

func contains(s, sub string) bool {
	return len(s) >= len(sub) && (func() bool {
		for i := 0; i+len(sub) <= len(s); i++ {
			if s[i:i+len(sub)] == sub {
				return true
			}
		}
		return false
	})()
}
