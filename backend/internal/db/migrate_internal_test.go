package db

import (
	"io/fs"
	"testing"
)

// 回归：回滚脚本（*.down.sql）绝不能进启动流程 —— 那会把刚建好的表删掉。
// 非 .sql 文件（README 等）同样必须跳过，否则启动时执行会直接报错。
func TestIsForwardMigration(t *testing.T) {
	forward := []string{"0001_init.sql", "0002_add_index.sql", "v1.sql"}
	for _, name := range forward {
		if !isForwardMigration(name) {
			t.Fatalf("%q 应作为正向迁移执行", name)
		}
	}
	skip := []string{
		"0001_init.down.sql",
		"0002_x.down.sql",
		"README.md",
		"notes.txt",
		"0001_init.sql.bak",
		"",
	}
	for _, name := range skip {
		if isForwardMigration(name) {
			t.Fatalf("%q 不该在启动时执行", name)
		}
	}
}

// 回归：embed 里的迁移目录必须真的包含 0001_init.sql 与它的回滚脚本，
// 且回滚脚本被过滤器排除（两者同时成立才算配置正确）。
func TestEmbeddedMigrations(t *testing.T) {
	entries, err := fs.ReadDir(migrationFS, "migrations")
	if err != nil {
		t.Fatal(err)
	}
	var hasInit, hasDown, forwardCount int
	for _, e := range entries {
		switch e.Name() {
		case "0001_init.sql":
			hasInit = 1
		case "0001_init.down.sql":
			hasDown = 1
		}
		if isForwardMigration(e.Name()) {
			forwardCount++
		}
	}
	if hasInit != 1 {
		t.Fatal("embed 里缺 0001_init.sql")
	}
	if hasDown != 1 {
		t.Fatal("embed 里缺 0001_init.down.sql（回滚脚本）")
	}
	if forwardCount != 1 {
		t.Fatalf("正向迁移应只有 1 个，实际 %d（回滚脚本被误算进启动流程？）", forwardCount)
	}
}
