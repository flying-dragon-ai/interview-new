package httpapi

import (
	"net/http"
	"strconv"
	"strings"
	"time"

	"interview/backend/internal/httpx"
	"interview/backend/internal/pay"
)

func (s *Server) handlePayRefund(w http.ResponseWriter, r *http.Request, cfg *pay.AlipayConfig) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	if !s.payAdminOK(r) {
		httpx.JSON(w, 403, map[string]any{"error": "ADMIN_TOKEN_REQUIRED", "message": "退款需要 ALIPAY_ADMIN_TOKEN，并在请求头带 x-admin-token"})
		return
	}
	body := httpx.ReadBodyJSON(r)
	outTradeNo := bodyString(body, "out_trade_no")
	if outTradeNo == "" {
		httpx.Err(w, 400, "out_trade_no 必填")
		return
	}
	order, err := s.Store.FindOrder(r.Context(), outTradeNo)
	if err != nil {
		httpx.Err(w, 500, err.Error())
		return
	}
	if order == nil {
		httpx.Err(w, 404, "ORDER_NOT_FOUND")
		return
	}
	status := toString(order["status"])
	if status != "PAID" && status != "PARTIAL_REFUNDED" {
		httpx.JSON(w, 409, map[string]any{"error": "ORDER_NOT_REFUNDABLE", "status": status})
		return
	}
	totalC, ok1 := amountCents(toString(order["total_amount"]))
	refC, ok2 := amountCents(toString(order["refunded_amount"]))
	if !ok1 || !ok2 {
		httpx.Err(w, 500, "订单金额损坏")
		return
	}
	remaining := centsString(totalC - refC)
	requested := remaining
	if v, ok := body["refund_amount"]; ok && v != nil {
		requested, ok = pay.NormalizeAmount(v)
		if !ok {
			httpx.Err(w, 400, "refund_amount 非法")
			return
		}
	}
	reqC, ok := amountCents(requested)
	if !ok {
		httpx.Err(w, 400, "refund_amount 非法")
		return
	}
	if reqC <= 0 {
		httpx.Err(w, 400, "refund_amount 必须大于 0")
		return
	}
	if reqC > totalC-refC {
		httpx.JSON(w, 400, map[string]any{"error": "REFUND_EXCEEDS_REMAINING", "remaining": remaining})
		return
	}
	outRequestNo := bodyString(body, "out_request_no")
	if outRequestNo == "" {
		outRequestNo = outTradeNo + "R" + strconv.FormatInt(time.Now().UnixMilli(), 10)
	}
	remote, err := pay.CallGateway(r.Context(), cfg, "alipay.trade.refund", map[string]any{
		"out_trade_no": outTradeNo, "refund_amount": requested, "out_request_no": outRequestNo,
	}, 15*time.Second)
	if err != nil {
		httpx.Err(w, 500, err.Error())
		return
	}
	ok = toString(remote["code"]) == "10000"
	if ok && toString(remote["fund_change"]) != "N" {
		// fund_change=N：支付宝按 out_request_no 判定退款已处理，本次无资金变动；
		// 重试/并发重放不得再次累加 refunded_amount。
		if _, err := s.Store.ApplyRefund(r.Context(), outTradeNo, requested); err != nil {
			httpx.Err(w, 500, err.Error())
			return
		}
	}
	statusCode := 502
	if ok {
		statusCode = 200
	}
	httpx.JSON(w, statusCode, map[string]any{"remote": remote, "refund_amount": requested})
}

func (s *Server) handlePayClose(w http.ResponseWriter, r *http.Request, cfg *pay.AlipayConfig) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	if !s.payAdminOK(r) {
		httpx.JSON(w, 403, map[string]any{"error": "ADMIN_TOKEN_REQUIRED", "message": "关单需要 ALIPAY_ADMIN_TOKEN，并在请求头带 x-admin-token"})
		return
	}
	body := httpx.ReadBodyJSON(r)
	outTradeNo := bodyString(body, "out_trade_no")
	if outTradeNo == "" {
		httpx.Err(w, 400, "out_trade_no 必填")
		return
	}
	remote, err := pay.CallGateway(r.Context(), cfg, "alipay.trade.close", map[string]any{"out_trade_no": outTradeNo}, 15*time.Second)
	if err != nil {
		httpx.Err(w, 500, err.Error())
		return
	}
	ok := toString(remote["code"]) == "10000"
	if ok {
		_ = s.Store.RecordTradeStatus(r.Context(), outTradeNo, "TRADE_CLOSED", remote)
	}
	statusCode := 502
	if ok {
		statusCode = 200
	}
	httpx.JSON(w, statusCode, map[string]any{"remote": remote})
}

func (s *Server) handlePayOrders(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	wallet := r.URL.Query().Get("wallet_address")
	if !walletRe.MatchString(wallet) {
		httpx.Err(w, 400, "wallet_address 必填（0x + 40 位十六进制）")
		return
	}
	limit := int64(50)
	if v := r.URL.Query().Get("limit"); v != "" {
		if n, err := strconv.ParseInt(v, 10, 64); err == nil {
			limit = n
		}
	}
	orders, err := s.Store.ListOrdersByWallet(r.Context(), wallet, limit)
	if err != nil {
		httpx.Err(w, 500, err.Error())
		return
	}
	httpx.JSON(w, 200, map[string]any{"orders": orders})
}

// handlePayBalance 钱包练习额度（热路径内存读；发货钩子入账）。
func (s *Server) handlePayBalance(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		methodNotAllowed(w)
		return
	}
	wallet := r.URL.Query().Get("wallet_address")
	if !walletRe.MatchString(wallet) {
		httpx.Err(w, 400, "wallet_address 必填（0x + 40 位十六进制）")
		return
	}
	addr := strings.ToLower(wallet)
	httpx.JSON(w, 200, map[string]any{"wallet_address": addr, "balance": s.Quota.Balance(addr)})
}
