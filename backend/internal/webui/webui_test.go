package webui

import (
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// 回归：dist 必须至少有一个文件，否则 //go:embed all:dist 在全新 clone 上编译失败。
// 这条测试跑得起来本身就说明 embed 成功了；下面再断言占位页是自包含的。
func TestDistEmbedded(t *testing.T) {
	sub, err := distFS.Open("dist/index.html")
	if err != nil {
		t.Fatalf("dist/index.html 未被打进二进制: %v", err)
	}
	_ = sub.Close()
}

// 回归：仓库里提交的 index.html 是占位页，必须自包含。
// 如果它引用了 /assets/* 而产物没构建，浏览器会拿到一个白屏 + 一堆 404。
func TestPlaceholderIndexIsSelfContained(t *testing.T) {
	raw, err := distFS.ReadFile("dist/index.html")
	if err != nil {
		t.Fatal(err)
	}
	html := string(raw)

	// 真实构建产物一定带 /assets/ 引用；占位页不该有。
	// 两者互斥：要么是构建产物（有 assets），要么是占位页（无 assets）。
	hasAssets := strings.Contains(html, "/assets/")
	if hasAssets {
		// 构建产物：必须真的存在对应目录，否则是半拷贝状态。
		if _, err := distFS.Open("dist/assets"); err != nil {
			t.Fatalf("index.html 引用了 /assets/ 但 dist/assets 不存在: %v", err)
		}
		return
	}
	if !strings.Contains(html, "前端产物未构建") {
		t.Fatal("无 /assets/ 引用的 index.html 必须是占位页（含「前端产物未构建」提示）")
	}
}

// 回归：SPA 兜底必须把未知前端路由回 index.html，而不是 404。
func TestSPAFallback(t *testing.T) {
	ts := httptest.NewServer(Handler())
	defer ts.Close()

	for _, path := range []string{"/", "/app", "/room/abc"} {
		resp, err := http.Get(ts.URL + path)
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("%s 应回 200，实际 %d", path, resp.StatusCode)
		}
		if !strings.Contains(string(body), "<html") {
			t.Fatalf("%s 未回 index.html", path)
		}
	}
}
