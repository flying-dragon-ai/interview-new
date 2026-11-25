package httpapi

import (
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
)

// Machine Pay 402 协议：预下单 → 凭证验证 → 交付 → 回放（不重复烧 LLM）。
func TestAgentInterview402Flow(t *testing.T) {
	privPEM, pubB64 := testKeys(t)

	var llmCalls atomic.Int64
	llmServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		llmCalls.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{
			"choices": []map[string]any{{"message": map[string]any{
				"content": `{"topic":"t","roles":[],"transcript":[],"report":{"overall_score":80}}`,
			}}},
		})
	}))
	defer llmServer.Close()

	var mu sync.Mutex
	lastOutTradeNo := ""
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		method := r.PostForm.Get("method")
		key := strings.ReplaceAll(method, ".", "_") + "_response"
		resp := map[string]any{"code": "10000"}
		switch method {
		case "alipay.aipay.agent.payment.precreate":
			var biz map[string]any
			_ = json.Unmarshal([]byte(r.PostForm.Get("biz_content")), &biz)
			mu.Lock()
			lastOutTradeNo, _ = biz["out_trade_no"].(string)
			mu.Unlock()
			resp["amt_pre_pay_id"] = "PREPAY_001"
		case "alipay.aipay.agent.payment.verify":
			mu.Lock()
			otn := lastOutTradeNo
			mu.Unlock()
			resp["active"] = true
			resp["amount"] = "0.50"
			resp["out_trade_no"] = otn
			resp["trade_no"] = "TRADE_AGENT_001"
		}
		_ = json.NewEncoder(w).Encode(map[string]any{key: resp})
	}))
	defer gateway.Close()

	t.Setenv("ALIPAY_APP_ID", "2021000000000001")
	t.Setenv("ALIPAY_PRIVATE_KEY", privPEM)
	t.Setenv("ALIPAY_PUBLIC_KEY", pubB64)
	t.Setenv("ALIPAY_GATEWAY", gateway.URL)
	t.Setenv("ALIPAY_AGENT_SERVICE_ID", "API_TEST0001")
	t.Setenv("ALIPAY_AGENT_PRICE", "0.50")
	t.Setenv("DEEPSEEK_API_KEY", "test-key")
	t.Setenv("DEEPSEEK_BASE_URL", llmServer.URL+"/v1")
	srv, ts := newTestServer(t)

	body := map[string]any{"job_title": "后端工程师", "company": "测试公司"}
	code, m := doJSON(t, ts, "POST", "/api/agent/interview", body)
	if code != 402 || m["error"] != "PAYMENT_REQUIRED" || m["amt_payment_link"] != "PREPAY_001" {
		t.Fatalf("402 协议: %d %v", code, m)
	}
	outTradeNo := m["out_trade_no"].(string)
	// 同一请求重试 → 复用同一订单（30 分钟窗口）
	code, m2 := doJSON(t, ts, "POST", "/api/agent/interview", body)
	if code != 402 || m2["out_trade_no"] != outTradeNo {
		t.Fatalf("重试未复用订单: %v vs %v", m2["out_trade_no"], outTradeNo)
	}

	proofJSON, _ := json.Marshal(map[string]any{
		"protocol": map[string]any{"payment_proof": "proof-001", "trade_no": "TRADE_AGENT_001"},
	})
	proofHeader := base64.StdEncoding.EncodeToString(proofJSON)
	postWithProof := func() (int, map[string]any) {
		req, _ := http.NewRequest("POST", ts.URL+"/api/agent/interview",
			strings.NewReader(`{"job_title":"后端工程师","company":"测试公司"}`))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("Payment-Proof", proofHeader)
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		var mm map[string]any
		_ = json.Unmarshal(raw, &mm)
		return resp.StatusCode, mm
	}

	code, delivered := postWithProof()
	if code != 200 || delivered["cached"] != false || delivered["out_trade_no"] != outTradeNo {
		t.Fatalf("首次交付: %d %v", code, delivered)
	}
	if llmCalls.Load() != 1 {
		t.Fatalf("LLM 调用 %d 次, want 1", llmCalls.Load())
	}
	order, _ := srv.Store.FindOrder(t.Context(), outTradeNo)
	if order["status"] != "PAID" {
		t.Fatalf("订单状态 = %v", order["status"])
	}
	// 同一凭证重复调用 → 回放，不重复烧 LLM
	code, replay := postWithProof()
	if code != 200 || replay["cached"] != true {
		t.Fatalf("回放: %d %v", code, replay)
	}
	if llmCalls.Load() != 1 {
		t.Fatalf("回放重复烧 LLM: %d", llmCalls.Load())
	}
}
