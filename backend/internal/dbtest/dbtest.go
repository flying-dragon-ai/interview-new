// Package dbtest 为测试提供隔离的 PostgreSQL schema。
// 每个测试拿到独立 schema（search_path 指向它），互不干扰，结束后 DROP CASCADE。
// 连接串取 TEST_DATABASE_URL，缺省用本地 WSL 的 interview_test 库；
// 连不上时测试自动 skip（CI 无 PG 也能跑其余包）。
package dbtest

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	_ "github.com/jackc/pgx/v5/stdlib"

	"interview/backend/internal/db"
)

// DefaultDSN 本地开发默认连接串（WSL 内 postgresql 16）。
const DefaultDSN = "postgres://interview:interview@127.0.0.1:5432/interview_test?sslmode=disable"

// BaseDSN 返回测试用基础连接串。
func BaseDSN() string {
	if v := strings.TrimSpace(os.Getenv("TEST_DATABASE_URL")); v != "" {
		return v
	}
	return DefaultDSN
}

func randomSuffix() string {
	buf := make([]byte, 6)
	_, _ = rand.Read(buf)
	return hex.EncodeToString(buf)
}

// SchemaDSN 创建独立 schema 并返回带 search_path 的连接串。
func SchemaDSN(t *testing.T) string {
	t.Helper()
	base := BaseDSN()
	admin, err := sql.Open("pgx", base)
	if err != nil {
		t.Skipf("跳过：无法初始化 PG 驱动: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := admin.PingContext(ctx); err != nil {
		_ = admin.Close()
		t.Skipf("跳过：PostgreSQL 不可达（%s）: %v", base, err)
	}
	schema := "test_" + randomSuffix()
	if _, err := admin.ExecContext(ctx, "CREATE SCHEMA "+schema); err != nil {
		_ = admin.Close()
		t.Fatalf("创建测试 schema 失败: %v", err)
	}
	t.Cleanup(func() {
		cleanupCtx, cancelCleanup := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancelCleanup()
		_, _ = admin.ExecContext(cleanupCtx, "DROP SCHEMA "+schema+" CASCADE")
		_ = admin.Close()
	})
	sep := "?"
	if strings.Contains(base, "?") {
		sep = "&"
	}
	return fmt.Sprintf("%s%ssearch_path=%s", base, sep, schema)
}

// Open 打开一个指向独立 schema 的 DB（已跑完迁移）。
func Open(t *testing.T, opts db.Options) *db.DB {
	t.Helper()
	d, err := db.Open(SchemaDSN(t), opts)
	if err != nil {
		t.Fatalf("db.Open: %v", err)
	}
	t.Cleanup(func() { _ = d.Close() })
	return d
}
