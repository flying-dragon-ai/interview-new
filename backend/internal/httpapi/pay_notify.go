package httpapi

import (
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"strings"

	"interview/backend/internal/pay"
	"interview/backend/internal/store"
)

// payFormParams 支付宝异步通知是 form-urlencoded；也容忍 JSON 体。
func payFormParams(r *http.Request) map[string]string {
	out := make(map[string]string)
	ct := r.Header.Get("Content-Type")
	if strings.Contains(ct, "application/x-www-form-urlencoded") {
		_ = r.ParseForm()
		for k, v := range r.PostForm {
			if len(v) > 0 {
				out[k] = v[0]
			}
		}
		return out
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	s := strings.TrimSpace(string(body))
	if strings.HasPrefix(s, "{") {
		var m map[string]any
		if json.Unmarshal([]byte(s), &m) == nil {
			for k, v := range m {
				if v != nil {
					out[k] = toString(v)
				}
			}
		}
		return out
	}
	if vals, err := url.ParseQuery(s); err == nil {
		for k, v := range vals {
			if len(v) > 0 {
				out[k] = v[0]
			}
		}
	}
	return out
}

// handlePayNotify 顺序固定：验签 → 业务校验 → 去重 → 状态迁移 → 回 success。
func (s *Server) handlePayNotify(w http.ResponseWriter, r *http.Request) {
	params := payFormParams(r)
	fail := func(reason string) {
		safe := make(map[string]string, len(params))
		for k, v := range params {
			if k != "sign" {
				safe[k] = v
			}
		}
		slog.Warn("alipay notify fail", "reason", reason, "params", safe)
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(200)
		_, _ = w.Write([]byte("fail"))
	}
	success := func() {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.WriteHeader(200)
		_, _ = w.Write([]byte("success"))
	}

	if r.Method != http.MethodPost {
		fail("method not post")
		return
	}
	cfg := pay.ReadAlipayConfig(s.getenv)
	if cfg == nil {
		fail("alipay not configured")
		return
	}

	// 1. 验签
	signType := "RSA2"
	if params["sign_type"] == "RSA" {
		signType = "RSA"
	}
	if !pay.VerifyNotifySign(params, cfg.AlipayPublicKeyPEM, signType) {
		fail("signature check failed")
		return
	}

	// 2. 业务校验
	if params["app_id"] != cfg.AppID {
		fail("app_id mismatch")
		return
	}
	outTradeNo := params["out_trade_no"]
	if outTradeNo == "" {
		fail("out_trade_no missing")
		return
	}
	order, err := s.Store.FindOrder(r.Context(), outTradeNo)
	if err != nil || order == nil {
		fail("order not found")
		return
	}
	if !pay.AmountEquals(order["total_amount"], params["total_amount"]) {
		fail("amount mismatch: order=" + toString(order["total_amount"]) + " notify=" + params["total_amount"])
		return
	}
	if cfg.SellerID != "" || cfg.SellerEmail != "" {
		sellerOK := (cfg.SellerID != "" && params["seller_id"] == cfg.SellerID) ||
			(cfg.SellerEmail != "" && params["seller_email"] == cfg.SellerEmail)
		if !sellerOK {
			fail("seller mismatch")
			return
		}
	}

	// 3. 去重
	notifyID := params["notify_id"]
	if notifyID == "" {
		fail("notify_id missing")
		return
	}
	firstTime, err := s.Store.RecordNotifyEvent(r.Context(), notifyID, outTradeNo,
		strPtrOrNil(params["trade_no"]), strPtrOrNil(params["trade_status"]), params)
	if err != nil {
		fail("notify record failed")
		return
	}
	if !firstTime {
		// 重复通知也要继续走幂等状态迁移：上次可能已写入 notify_id，
		// 但在 MarkPaid/RecordTradeStatus 前失败。直接 success 会让订单永久停在 CREATED。
		slog.Warn("alipay notify duplicate notify_id, re-run idempotent transition", "notify_id", notifyID)
	}

	// 4. 状态迁移
	tradeStatus := params["trade_status"]
	isRefundEvent := params["out_biz_no"] != "" || params["gmt_refund"] != "" || params["refund_fee"] != ""
	if paidStatuses[tradeStatus] && !isRefundEvent {
		changed, err := s.Store.MarkPaidIdempotent(r.Context(), store.PaidInput{
			OutTradeNo: outTradeNo, TradeNo: params["trade_no"], AppID: params["app_id"],
			SellerID: strPtrOrNil(params["seller_id"]), BuyerID: strPtrOrNil(params["buyer_id"]),
			BuyerOpenID: strPtrOrNil(params["buyer_open_id"]), RawParams: params,
		})
		if err != nil {
			fail("mark paid failed")
			return
		}
		// 发货钩子：幂等由 MarkPaidIdempotent 返回值保证，重复通知不重复发货。
		if changed {
			s.grantOrderCredits(order)
		}
	} else {
		if err := s.Store.RecordTradeStatus(r.Context(), outTradeNo, tradeStatus, params); err != nil {
			fail("record trade status failed")
			return
		}
	}
	success()
}

func escapeHTML(v string) string {
	r := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")
	return r.Replace(v)
}

// handlePayReturn 同步回跳结果页：只按本地库展示，不判定成功。
func (s *Server) handlePayReturn(w http.ResponseWriter, r *http.Request) {
	outTradeNo := r.URL.Query().Get("out_trade_no")
	status, subject, amount := "UNKNOWN", "", ""
	if outTradeNo != "" {
		if order, _ := s.Store.FindOrder(r.Context(), outTradeNo); order != nil {
			status = toString(order["status"])
			subject = toString(order["subject"])
			amount = toString(order["total_amount"])
		}
	}
	paid := status == "PAID" || status == "REFUNDED" || status == "PARTIAL_REFUNDED"
	title := "支付结果确认中"
	if paid {
		title = "支付成功"
	} else if status == "CLOSED" {
		title = "订单已关闭"
	}
	hint := "如果刚刚完成付款，请稍等几秒后刷新；支付结果以支付宝异步通知为准。"
	if paid {
		hint = "权益已到账，可以关闭本页返回应用。"
	}
	amountHTML, subjectHTML := "", ""
	if amount != "" {
		amountHTML = `<div class="amt">¥` + escapeHTML(amount) + `</div>`
	}
	if subject != "" {
		subjectHTML = `<p>` + escapeHTML(subject) + `</p>`
	}
	orderNo := outTradeNo
	if orderNo == "" {
		orderNo = "(缺失)"
	}
	html := `<!doctype html>
<html lang="zh-CN"><head><meta charset="utf-8">
<meta name="viewport" content="width=device-width,initial-scale=1">
<title>` + escapeHTML(title) + `</title>
<style>
  body{margin:0;min-height:100vh;display:flex;align-items:center;justify-content:center;
       font-family:-apple-system,BlinkMacSystemFont,"Segoe UI","PingFang SC","Microsoft YaHei",sans-serif;
       background:#0b0d12;color:#e8eaed}
  .card{max-width:420px;padding:32px;border-radius:16px;background:#151922;border:1px solid #232936;text-align:center}
  h1{font-size:20px;margin:0 0 12px}
  p{font-size:14px;line-height:1.7;color:#9aa4b2;margin:0 0 8px}
  .amt{font-size:28px;font-weight:600;color:#e8eaed;margin:16px 0}
  .meta{font-size:12px;color:#5f6b7d;margin-top:20px;word-break:break-all}
  a{display:inline-block;margin-top:20px;padding:10px 20px;border-radius:10px;background:#1677ff;color:#fff;
    text-decoration:none;font-size:14px}
</style></head>
<body><div class="card">
  <h1>` + escapeHTML(title) + `</h1>
  ` + amountHTML + `
  ` + subjectHTML + `
  <p>` + escapeHTML(hint) + `</p>
  <div class="meta">订单号：` + escapeHTML(orderNo) + `<br>状态：` + escapeHTML(status) + `</div>
  <a href="/">返回应用</a>
</div></body></html>`
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(200)
	_, _ = w.Write([]byte(html))
}
