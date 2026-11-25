package config

import (
	"path/filepath"
	"testing"
)

func TestSaveLoadSnapshot(t *testing.T) {
	t.Setenv("DEEPSEEK_API_KEY", "env-key-1234567890")
	file := filepath.Join(t.TempDir(), ".runtime-config.json")
	st := NewStore(file)
	if got := st.Load().Get("DEEPSEEK_API_KEY"); got != "env-key-1234567890" {
		t.Fatalf("基线环境未生效: %q", got)
	}
	res, err := st.Save(map[string]string{"DEEPSEEK_API_KEY": "runtime-key-abcdefghij", "NOT_IN_WHITELIST": "x"})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Changed) != 1 || res.Changed[0] != "DEEPSEEK_API_KEY" {
		t.Fatalf("changed = %v（白名单外 key 不许落盘）", res.Changed)
	}
	if got := st.Load().Get("DEEPSEEK_API_KEY"); got != "runtime-key-abcdefghij" {
		t.Fatalf("快照未更新: %q", got)
	}
	// 新 Store 从文件恢复（重启路径）。
	st2 := NewStore(file)
	if got := st2.Load().Get("DEEPSEEK_API_KEY"); got != "runtime-key-abcdefghij" {
		t.Fatalf("重启恢复失败: %q", got)
	}
	// 空串清除 → 回落基线环境。
	if _, err := st2.Save(map[string]string{"DEEPSEEK_API_KEY": ""}); err != nil {
		t.Fatal(err)
	}
	if got := st2.Load().Get("DEEPSEEK_API_KEY"); got != "env-key-1234567890" {
		t.Fatalf("清除后未回落 env: %q", got)
	}
}

func TestEntriesMasking(t *testing.T) {
	t.Setenv("DEEPSEEK_API_KEY", "sk-abcdefghijklmnop")
	st := NewStore(filepath.Join(t.TempDir(), "c.json"))
	hidden := st.Entries(false)["DEEPSEEK_API_KEY"]
	if !hidden.Configured || hidden.Preview != nil || hidden.Source != "env" {
		t.Fatalf("未授权回显泄露: %+v", hidden)
	}
	shown := st.Entries(true)["DEEPSEEK_API_KEY"]
	if shown.Preview == nil || *shown.Preview != "sk-a••••••mnop" {
		t.Fatalf("掩码错误: %+v", shown)
	}
}

func TestMaskValue(t *testing.T) {
	if MaskValue("") != "" || MaskValue("short") != "••••••" {
		t.Fatal("短值掩码错误")
	}
	if MaskValue("12345678901") != "1234••••••8901" {
		t.Fatal("长值掩码错误")
	}
}
