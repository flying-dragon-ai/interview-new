package db_test

import (
	"context"
	"strings"
	"testing"

	"interview/backend/internal/db"
	"interview/backend/internal/dbtest"
)

// 回归：Host() 是 healthz 对外暴露的字段，必须只含 host:port/db，
// 不能带用户名或密码（DSN() 已由 TestDSNRedacted 覆盖）。
func TestHostHasNoCredentials(t *testing.T) {
	d := dbtest.Open(t, db.Options{})
	host := d.Host()
	if host == "" || host == "?" {
		t.Fatalf("Host 不该为空: %q", host)
	}
	if strings.Contains(host, "@") || strings.Contains(host, "interview:") {
		t.Fatalf("Host 泄露了用户名: %q", host)
	}
	if !strings.Contains(host, "/") {
		t.Fatalf("Host 应包含库名: %q", host)
	}
}

// 回归：Ping 必须反映读池真实状态 —— healthz 的 503 判定完全依赖它。
// 读池关掉后 Ping 必须失败，否则数据库掉线时 healthz 仍回 200。
func TestPingReflectsPoolState(t *testing.T) {
	d := dbtest.Open(t, db.Options{})
	ctx := context.Background()
	if err := d.Ping(ctx); err != nil {
		t.Fatalf("正常状态 Ping 应成功: %v", err)
	}
	if err := d.Read.Close(); err != nil {
		t.Fatal(err)
	}
	if err := d.Ping(ctx); err == nil {
		t.Fatal("读池关闭后 Ping 应失败")
	}
}

// 回归：已取消的 context 上 Ping 必须立刻返回错误，不能挂住 healthz。
func TestPingHonorsContext(t *testing.T) {
	d := dbtest.Open(t, db.Options{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := d.Ping(ctx); err == nil {
		t.Fatal("已取消的 context 上 Ping 应返回错误")
	}
}
