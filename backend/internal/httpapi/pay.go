package httpapi

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"interview/backend/internal/httpx"
	"interview/backend/internal/pay"
	"interview/backend/internal/store"
)

var paidStatuses = map[string]bool{"TRADE_SUCCESS": true, "TRADE_FINISHED": true}

// amountCents 定点金额字符串 → 整数分（禁止浮点比较）。
func amountCents(amount string) (int64, bool) {
	s := strings.TrimSpace(amount)
	parts := strings.SplitN(s, ".", 2)
	if parts[0] == "" {
		return 0, false
	}
	yuan, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil {
		return 0, false
	}
	frac := ""
	if len(parts) == 2 {
		if len(parts[1]) > 2 {
			return 0, false
		}
		frac = parts[1]
	}
	for len(frac) < 2 {
		frac += "0"
	}
	cents, err := strconv.ParseInt(frac, 10, 64)
	if err != nil {
		return 0, false
	}
	return yuan*100 + cents, true
}

func centsString(cents int64) string { return fmt.Sprintf("%d.%02d", cents/100, cents%100) }

// skuCredits 发货钩子：practice_N → N 点练习额度。
func skuCredits(sku string) int64 {
	if !strings.HasPrefix(sku, "practice_") {
		return 0
	}
	n, err := strconv.ParseInt(strings.TrimPrefix(sku, "practice_"), 10, 64)
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// grantOrderCredits 只在订单状态首次迁移到 PAID（changed=true）时调用。
// 查单与异步通知共用：谁先完成支付状态迁移，谁负责发货；另一边 changed=false 不会重复发。
func (s *Server) grantOrderCredits(order map[string]any) {
	if order == nil {
		return
	}
	wallet, _ := order["wallet_address"].(string)
	if wallet == "" {
		return
	}
	if credits := skuCredits(toString(order["sku"])); credits > 0 {
		s.Quota.Grant(strings.ToLower(wallet), credits)
	}
}

// handlePay /api/pay?action=… 统一入口（含 /api/agent/interview 兜底识别）。
func (s *Server) handlePay(w http.ResponseWriter, r *http.Request) {
	action := r.URL.Query().Get("action")
	if action == "" {
		if r.URL.Path == "/api/agent/interview" {
			action = "agent-interview"
		} else {
			action = "catalog"
		}
	}
	switch action {
	case "agent-interview":
		s.handleAgentInterview(w, r)
		return
	case "catalog":
		if r.Method != http.MethodGet {
			methodNotAllowed(w)
			return
		}
		httpx.JSON(w, 200, map[string]any{
			"alipay":   pay.PublicConfig(s.getenv),
			"database": true,
			"skus":     pay.Catalog(s.getenv),
		})
		return
	case "notify":
		s.handlePayNotify(w, r)
		return
	case "return":
		s.handlePayReturn(w, r)
		return
	}

	cfg := pay.ReadAlipayConfig(s.getenv)
	if cfg == nil {
		httpx.JSON(w, 503, map[string]any{
			"error":   "ALIPAY_NOT_CONFIGURED",
			"message": "服务端未配置 ALIPAY_APP_ID / ALIPAY_PRIVATE_KEY / ALIPAY_PUBLIC_KEY，支付不可用",
		})
		return
	}

	switch action {
	case "create":
		s.handlePayCreate(w, r, cfg)
	case "query":
		s.handlePayQuery(w, r, cfg)
	case "refund":
		s.handlePayRefund(w, r, cfg)
	case "close":
		s.handlePayClose(w, r, cfg)
	case "orders":
		s.handlePayOrders(w, r)
	case "balance":
		s.handlePayBalance(w, r)
	default:
		httpx.JSON(w, 404, map[string]any{"error": "UNKNOWN_ACTION", "action": action})
	}
}

func (s *Server) payAdminOK(r *http.Request) bool {
	expected := strings.TrimSpace(s.getenv("ALIPAY_ADMIN_TOKEN"))
	if expected == "" {
		return false
	}
	return httpx.TokenEquals(r.Header.Get("x-admin-token"), expected)
}

func (s *Server) handlePayCreate(w http.ResponseWriter, r *http.Request, cfg *pay.AlipayConfig) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	if limit := s.Limiter.Check(httpx.ClientIP(r), "", 0); !limit.Allowed {
		httpx.JSON(w, 429, map[string]any{"error": "rate_limited", "reason": limit.Reason, "retry_after_ms": limit.RetryAfterMs})
		return
	}
	body := httpx.ReadBodyJSON(r)
	skuID := bodyString(body, "sku")
	sku := pay.FindSku(s.getenv, skuID)
	if sku == nil {
		msg := skuID
		if msg == "" {
			msg = "(空)"
		}
		httpx.JSON(w, 400, map[string]any{"error": "SKU_NOT_FOUND", "message": "未知商品：" + msg})
		return
	}
	var wallet *string
	if raw := bodyString(body, "wallet_address"); raw != "" && walletRe.MatchString(raw) {
		addr := strings.ToLower(raw)
		wallet = &addr
	}
	var sessionID *int64
	if f, ok := bodyFloat(body, "session_id"); ok {
		n := int64(f)
		sessionID = &n
	}
	outTradeNo := store.NewOutTradeNo("GM")
	if _, err := s.Store.CreateOrder(r.Context(), store.CreateOrderInput{
		OutTradeNo: outTradeNo, SKU: sku.SKU, Subject: sku.Subject, TotalAmount: sku.Amount,
		WalletAddress: wallet, SessionID: sessionID,
	}); err != nil {
		httpx.Err(w, 500, err.Error())
		return
	}
	passback := ""
	if wallet != nil {
		passback = `{"w":"` + *wallet + `"}`
	}
	html, err := pay.BuildPagePayForm(cfg, pay.PagePayInput{
		OutTradeNo: outTradeNo, TotalAmount: sku.Amount, Subject: sku.Subject,
		Body: sku.Description, PassbackParams: passback,
	})
	if err != nil {
		httpx.Err(w, 500, err.Error())
		return
	}
	httpx.JSON(w, 200, map[string]any{
		"out_trade_no": outTradeNo, "sku": sku.SKU, "subject": sku.Subject,
		"total_amount": sku.Amount, "payment_html": html,
	})
}

func (s *Server) handlePayQuery(w http.ResponseWriter, r *http.Request, cfg *pay.AlipayConfig) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	outTradeNo := r.URL.Query().Get("out_trade_no")
	if outTradeNo == "" {
		httpx.Err(w, 400, "out_trade_no 必填")
		return
	}
	local, _ := s.Store.FindOrder(r.Context(), outTradeNo)
	remote, err := pay.CallGateway(r.Context(), cfg, "alipay.trade.query", map[string]any{"out_trade_no": outTradeNo}, 15*time.Second)
	if err != nil {
		httpx.Err(w, 500, err.Error())
		return
	}
	if toString(remote["code"]) == "10000" {
		tradeStatus := toString(remote["trade_status"])
		isRefundEvent := remote["out_biz_no"] != nil || remote["gmt_refund"] != nil || remote["refund_fee"] != nil
		if paidStatuses[tradeStatus] && !isRefundEvent {
			changed, err := s.Store.MarkPaidIdempotent(r.Context(), store.PaidInput{
				OutTradeNo: outTradeNo, TradeNo: toString(remote["trade_no"]), AppID: cfg.AppID,
				SellerID: strPtrOrNil(remote["seller_id"]), BuyerID: strPtrOrNil(remote["buyer_id"]),
				BuyerOpenID: strPtrOrNil(remote["buyer_open_id"]), RawParams: remote,
			})
			if err != nil {
				httpx.Err(w, 500, err.Error())
				return
			}
			// 查单先于异步通知到达时，这里必须同时发货；否则 notify 的 changed=false
			// 会让订单 PAID 但额度永久为 0。
			if changed {
				if local == nil {
					local, _ = s.Store.FindOrder(r.Context(), outTradeNo)
				}
				s.grantOrderCredits(local)
			}
		} else if tradeStatus != "" {
			_ = s.Store.RecordTradeStatus(r.Context(), outTradeNo, tradeStatus, remote)
		}
	}
	httpx.JSON(w, 200, map[string]any{"local": local, "remote": remote})
}

func strPtrOrNil(v any) *string {
	if s, ok := v.(string); ok {
		return &s
	}
	return nil
}
