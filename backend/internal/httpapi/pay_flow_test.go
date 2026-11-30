package httpapi

import (
	"crypto/rand"
	"crypto/rsa"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"interview/backend/internal/pay"
	"interview/backend/internal/store"
)

func testKeys(t *testing.T) (privPEM, pubB64 string) {
	t.Helper()
	key, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	privDER := x509.MarshalPKCS1PrivateKey(key)
	privPEM = string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: privDER}))
	pubDER, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	pubB64 = base64.StdEncoding.EncodeToString(pubDER)
	return privPEM, pubB64
}

// 支付宝异步通知全链路：验签 → 校验 → 去重 → PAID → 发货（额度热路径入账）。
func TestPayNotifyFlow(t *testing.T) {
	privPEM, pubB64 := testKeys(t)
	t.Setenv("ALIPAY_APP_ID", "2021000000000001")
	t.Setenv("ALIPAY_PRIVATE_KEY", privPEM)
	t.Setenv("ALIPAY_PUBLIC_KEY", pubB64)
	t.Setenv("ALIPAY_SELLER_ID", "2088000000000001")
	srv, ts := newTestServer(t)

	wallet := testWallet
	order, err := srv.Store.CreateOrder(t.Context(), store.CreateOrderInput{
		OutTradeNo: "GM20260101TEST01", SKU: "practice_5", Subject: "群面模拟 5 场",
		TotalAmount: "9.90", WalletAddress: &wallet,
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = order

	params := map[string]string{
		"app_id": "2021000000000001", "out_trade_no": "GM20260101TEST01",
		"total_amount": "9.90", "trade_no": "2026010122001400001",
		"trade_status": "TRADE_SUCCESS", "notify_id": "notify-001",
		"seller_id": "2088000000000001",
	}
	// 支付宝通知签名不含 sign_type（验签剔除 sign + sign_type）。
	params["sign"], err = pay.SignParams(params, privPEM, "RSA2")
	if err != nil {
		t.Fatal(err)
	}
	params["sign_type"] = "RSA2"
	postForm := func(p map[string]string) string {
		form := url.Values{}
		for k, v := range p {
			form.Set(k, v)
		}
		resp, err := http.Post(ts.URL+"/api/pay?action=notify", "application/x-www-form-urlencoded", strings.NewReader(form.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(resp.Body)
		return string(raw)
	}

	if got := postForm(params); got != "success" {
		t.Fatalf("首次通知 = %q, want success", got)
	}
	updated, _ := srv.Store.FindOrder(t.Context(), "GM20260101TEST01")
	if updated["status"] != "PAID" {
		t.Fatalf("订单状态 = %v, want PAID", updated["status"])
	}
	if bal := srv.Quota.Balance(wallet); bal != 5 {
		t.Fatalf("发货额度 = %d, want 5", bal)
	}
	// 重复通知：幂等，不重复发货
	if got := postForm(params); got != "success" {
		t.Fatalf("重复通知 = %q", got)
	}
	if bal := srv.Quota.Balance(wallet); bal != 5 {
		t.Fatalf("重复通知重复发货: %d", bal)
	}
	// 金额篡改 → fail
	tampered := map[string]string{}
	for k, v := range params {
		tampered[k] = v
	}
	tampered["total_amount"] = "0.01"
	if got := postForm(tampered); got != "fail" {
		t.Fatalf("篡改金额 = %q, want fail", got)
	}
	// 验签失败 → fail
	badSign := map[string]string{}
	for k, v := range params {
		badSign[k] = v
	}
	badSign["sign"] = "AAAA" + params["sign"][4:]
	if got := postForm(badSign); got != "fail" {
		t.Fatalf("篡改签名 = %q, want fail", got)
	}
	// 余额接口（热路径读）
	code, m := doJSON(t, ts, "GET", "/api/pay?action=balance&wallet_address="+wallet, nil)
	if code != 200 || m["balance"].(float64) != 5 {
		t.Fatalf("balance: %d %v", code, m)
	}
}

// 回归：notify_id 已记录但状态迁移失败（进程崩溃/DB 抖动）→ 重投必须自愈。
// 去重后直接回 success 会把订单永久留在 CREATED。
func TestPayNotifyHealsRecordedButUnapplied(t *testing.T) {
	privPEM, pubB64 := testKeys(t)
	t.Setenv("ALIPAY_APP_ID", "2021000000000002")
	t.Setenv("ALIPAY_PRIVATE_KEY", privPEM)
	t.Setenv("ALIPAY_PUBLIC_KEY", pubB64)
	srv, ts := newTestServer(t)

	wallet := testWallet
	const outTradeNo = "GM20260101HEAL01"
	if _, err := srv.Store.CreateOrder(t.Context(), store.CreateOrderInput{
		OutTradeNo: outTradeNo, SKU: "practice_5", Subject: "群面模拟 5 场",
		TotalAmount: "9.90", WalletAddress: &wallet,
	}); err != nil {
		t.Fatal(err)
	}
	// 模拟上次通知：notify_id 已落库，但 MarkPaid 之前失败。
	if first, err := srv.Store.RecordNotifyEvent(t.Context(), "notify-heal-001", outTradeNo, nil, nil, map[string]string{}); err != nil || !first {
		t.Fatalf("预置 notify 事件失败: first=%v err=%v", first, err)
	}

	params := map[string]string{
		"app_id": "2021000000000002", "out_trade_no": outTradeNo,
		"total_amount": "9.90", "trade_no": "2026010122001400009",
		"trade_status": "TRADE_SUCCESS", "notify_id": "notify-heal-001",
	}
	var err error
	params["sign"], err = pay.SignParams(params, privPEM, "RSA2")
	if err != nil {
		t.Fatal(err)
	}
	params["sign_type"] = "RSA2"

	form := url.Values{}
	for k, v := range params {
		form.Set(k, v)
	}
	resp, err := http.Post(ts.URL+"/api/pay?action=notify", "application/x-www-form-urlencoded", strings.NewReader(form.Encode()))
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if string(raw) != "success" {
		t.Fatalf("重投通知 = %q, want success", raw)
	}
	order, _ := srv.Store.FindOrder(t.Context(), outTradeNo)
	if order["status"] != "PAID" {
		t.Fatalf("重投未自愈，订单状态 = %v", order["status"])
	}
	if bal := srv.Quota.Balance(wallet); bal != 5 {
		t.Fatalf("重投未发货，额度 = %d", bal)
	}
}

// 退款：admin 令牌门禁 + 网关确认 + 状态推进。
func TestPayRefundFlow(t *testing.T) {
	privPEM, pubB64 := testKeys(t)
	gateway := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		method := r.PostForm.Get("method")
		key := strings.ReplaceAll(method, ".", "_") + "_response"
		_ = json.NewEncoder(w).Encode(map[string]any{key: map[string]any{"code": "10000"}})
	}))
	defer gateway.Close()
	t.Setenv("ALIPAY_APP_ID", "2021000000000001")
	t.Setenv("ALIPAY_PRIVATE_KEY", privPEM)
	t.Setenv("ALIPAY_PUBLIC_KEY", pubB64)
	t.Setenv("ALIPAY_GATEWAY", gateway.URL)
	t.Setenv("ALIPAY_ADMIN_TOKEN", "admin-secret")
	srv, ts := newTestServer(t)

	if _, err := srv.Store.CreateOrder(t.Context(), store.CreateOrderInput{
		OutTradeNo: "GMREFUND01", SKU: "practice_5", Subject: "s", TotalAmount: "9.90",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.Store.MarkPaidIdempotent(t.Context(), store.PaidInput{
		OutTradeNo: "GMREFUND01", TradeNo: "t", AppID: "2021000000000001",
	}); err != nil {
		t.Fatal(err)
	}

	// 无令牌 → 403
	if code, _ := doJSON(t, ts, "POST", "/api/pay?action=refund", map[string]any{"out_trade_no": "GMREFUND01"}); code != 403 {
		t.Fatalf("无令牌退款 = %d", code)
	}
	req, _ := http.NewRequest("POST", ts.URL+"/api/pay?action=refund", strings.NewReader(`{"out_trade_no":"GMREFUND01","refund_amount":"9.90"}`))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("x-admin-token", "admin-secret")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode != 200 {
		t.Fatalf("退款 = %d %s", resp.StatusCode, raw)
	}
	order, _ := srv.Store.FindOrder(t.Context(), "GMREFUND01")
	if order["status"] != "REFUNDED" || order["refunded_amount"] != "9.90" {
		t.Fatalf("退款后状态 = %v %v", order["status"], order["refunded_amount"])
	}
}

// Machine Pay 402 协议：预下单 → 凭证验证 → 交付 → 回放（不重复烧 LLM）。
