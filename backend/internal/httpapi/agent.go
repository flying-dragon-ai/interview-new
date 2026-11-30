package httpapi

import (
	"net/http"
	"strconv"
	"strings"

	"interview/backend/internal/httpx"
	"interview/backend/internal/llm"
	"interview/backend/internal/pay"
	"interview/backend/internal/store"
)

const agentSKU = "agent_interview"

// agentFlight 是同一订单的一次在途交付；done 关闭后 status/body 只读。
type agentFlight struct {
	done   chan struct{}
	status int
	body   map[string]any
}

var allowedDurations = map[float64]bool{15: true, 25: true, 40: true}

// agentRequest 归一化后的请求（与 TS normalizeRequest 对齐）。
func normalizeAgentRequest(body map[string]any) map[string]any {
	jobTitle := strings.TrimSpace(bodyString(body, "job_title"))
	company := strings.TrimSpace(bodyString(body, "company"))
	if jobTitle == "" || len([]rune(jobTitle)) > 64 || company == "" || len([]rune(company)) > 64 {
		return nil
	}
	out := map[string]any{"job_title": jobTitle, "company": company}
	topic := strings.TrimSpace(bodyString(body, "topic"))
	if topic != "" {
		r := []rune(topic)
		if len(r) > 200 {
			topic = string(r[:200])
		}
		out["topic"] = topic
	}
	format := "lgd"
	if bodyString(body, "format") == "panel" {
		format = "panel"
	}
	out["format"] = format
	var roles []string
	if arr, ok := body["roles"].([]any); ok {
		for _, v := range arr {
			if s, ok := v.(string); ok && strings.TrimSpace(s) != "" {
				roles = append(roles, s)
				if len(roles) >= 5 {
					break
				}
			}
		}
	}
	if len(roles) > 0 {
		out["roles"] = roles
	}
	duration := 25.0
	if f, ok := bodyFloat(body, "duration_minutes"); ok && allowedDurations[f] {
		duration = f
	}
	out["duration_minutes"] = duration
	return out
}

func buildAgentPrompt(in map[string]any) string {
	formatHint := "lgd 阵型：1 位主持人 + 3 位候选人，围绕同一题目做无领导小组讨论"
	if in["format"] == "panel" {
		formatHint = "panel 阵型：2-3 位面试官轮流提问，候选人（用户视角）作答"
	}
	topic, _ := in["topic"].(string)
	if topic == "" {
		topic = "由你根据岗位和公司拟定一个贴合真实业务、有争议空间的题目"
	}
	rolesLine := "由你按岗位自动配置"
	if roles, ok := in["roles"].([]string); ok && len(roles) > 0 {
		rolesLine = strings.Join(roles, "、")
	}
	duration := 25
	if f, ok := in["duration_minutes"].(float64); ok {
		duration = int(f)
	}
	return `你是群面（无领导小组讨论）模拟器。根据下面的参数生成一场完整的模拟群面，并给出示范性评估报告。

参数：
- 目标岗位：` + in["job_title"].(string) + `
- 目标公司：` + in["company"].(string) + `
- 讨论题目：` + topic + `
- 阵型：` + formatHint + `
- 指定角色：` + rolesLine + `
- 时长：` + strconv.Itoa(duration) + ` 分钟

要求：
1. 题目要贴合目标岗位和公司的真实业务场景，能考察结构化思维、协作与影响力。
2. 每位候选人发言 2-3 轮，风格必须区分明显（有人抢话定框架、有人提数据、有人做总结收口）。
3. 评估报告针对「候选人整体表现」给出示范性评分，并说明什么样的发言能拿高分。

只输出 JSON，不要任何解释、不要 markdown 代码块。结构严格如下：
{
  "topic": "讨论题目",
  "roles": [{"id": "角色标识", "name": "角色名", "stance": "一句话立场"}],
  "transcript": [{"round": 1, "speaker": "角色名", "content": "发言内容"}],
  "report": {
    "overall_score": 0到100的整数,
    "dimensions": [{"name": "维度名", "score": 0到100的整数, "evidence": "原文证据", "advice": "改进建议"}],
    "highlights": ["亮点"],
    "improvements": ["改进点"]
  }
}`
}

// handleAgentInterview AI 按量付费（Machine Pay）：402 协议 + 幂等交付。
func (s *Server) handleAgentInterview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		methodNotAllowed(w)
		return
	}
	cfg := pay.ReadAlipayConfig(s.getenv)
	if cfg == nil {
		httpx.JSON(w, 503, map[string]any{"error": "ALIPAY_NOT_CONFIGURED", "message": "服务端未配置 ALIPAY_APP_ID / ALIPAY_PRIVATE_KEY / ALIPAY_PUBLIC_KEY"})
		return
	}
	agentCfg := pay.ReadAgentServiceConfig(s.getenv)
	if agentCfg == nil {
		httpx.JSON(w, 503, map[string]any{"error": "AGENT_SERVICE_NOT_CONFIGURED", "message": "服务端未配置 ALIPAY_AGENT_SERVICE_ID / ALIPAY_AGENT_PRICE（按量付费服务注册后分配）"})
		return
	}
	if !s.LLM.IsConfigured() {
		httpx.JSON(w, 503, map[string]any{"error": "LLM_NOT_CONFIGURED", "message": "服务端未配置 DEEPSEEK_API_KEY"})
		return
	}
	input := normalizeAgentRequest(httpx.ReadBodyJSON(r))
	if input == nil {
		httpx.JSON(w, 400, map[string]any{"error": "INVALID_REQUEST", "message": "job_title 与 company 必填（各 ≤64 字符）；format 取 lgd|panel；duration_minutes 取 15|25|40"})
		return
	}
	requestHash := pay.HashRequest(input)
	// 限流覆盖所有请求（含已付凭证重放）：否则同一 proof 可并发放大 LLM 调用。
	if limit := s.Limiter.Check(httpx.ClientIP(r), "", 0); !limit.Allowed {
		httpx.JSON(w, 429, map[string]any{"error": "rate_limited", "reason": limit.Reason, "retry_after_ms": limit.RetryAfterMs})
		return
	}
	proof := pay.ParsePaymentProof(r.Header.Get("Payment-Proof"))

	if proof == nil {
		reusable, _ := s.Store.FindReusableAgentOrder(r.Context(), requestHash, 30)
		outTradeNo := pay.NewAgentOutTradeNo()
		if reusable != nil {
			outTradeNo = toString(reusable["out_trade_no"])
		} else {
			if _, err := s.Store.CreateOrder(r.Context(), store.CreateOrderInput{
				OutTradeNo: outTradeNo, SKU: agentSKU, Subject: agentCfg.GoodsName,
				TotalAmount: agentCfg.Price, RequestHash: &requestHash,
			}); err != nil {
				httpx.Err(w, 500, err.Error())
				return
			}
		}
		pre, err := pay.Precreate(r.Context(), cfg, agentCfg, outTradeNo)
		if err != nil {
			httpx.Err(w, 500, err.Error())
			return
		}
		if pre.AmtPrePayID == "" {
			msg := "支付宝预下单失败"
			if pre.SubMsg != nil && *pre.SubMsg != "" {
				msg = *pre.SubMsg
			} else if pre.SubCode != nil && *pre.SubCode != "" {
				msg = *pre.SubCode
			}
			httpx.JSON(w, 502, map[string]any{"error": "PRECREATE_FAILED", "message": msg, "code": pre.Code})
			return
		}
		w.Header().Set("amtPaymentLink", pre.AmtPrePayID)
		httpx.JSON(w, 402, map[string]any{
			"error":   "PAYMENT_REQUIRED",
			"message": "该资源需要先支付，请用 amtPaymentLink 完成付款后携带 Payment-Proof 重试",
			"amount":  agentCfg.Price, "currency": "CNY", "goods_name": agentCfg.GoodsName,
			"out_trade_no": outTradeNo, "pay_before": pre.PayBefore, "amt_payment_link": pre.AmtPrePayID,
		})
		return
	}

	verified, err := pay.VerifyProof(r.Context(), cfg, proof)
	if err != nil {
		httpx.Err(w, 500, err.Error())
		return
	}
	if !verified.Active {
		msg := "支付凭证无效或已过期，请重新支付"
		if verified.SubMsg != nil && *verified.SubMsg != "" {
			msg = *verified.SubMsg
		}
		httpx.JSON(w, 402, map[string]any{"error": "PAYMENT_INVALID", "message": msg, "code": verified.Code})
		return
	}
	if !pay.AmountEquals(verified.Amount, agentCfg.Price) {
		httpx.JSON(w, 402, map[string]any{"error": "AMOUNT_MISMATCH", "message": "凭证金额 " + verified.Amount + " 与服务单价 " + agentCfg.Price + " 不一致"})
		return
	}
	order, _ := s.Store.FindOrder(r.Context(), verified.OutTradeNo)
	if order == nil {
		httpx.JSON(w, 402, map[string]any{"error": "ORDER_NOT_FOUND", "message": "凭证对应的订单不存在"})
		return
	}
	if toString(order["request_hash"]) != requestHash {
		httpx.JSON(w, 402, map[string]any{"error": "ORDER_REQUEST_MISMATCH", "message": "该支付凭证不是为本次请求创建的订单，请重新下单"})
		return
	}
	if status := toString(order["status"]); status == "REFUNDED" || status == "PARTIAL_REFUNDED" || status == "CLOSED" {
		httpx.JSON(w, 409, map[string]any{"error": "ORDER_NOT_DELIVERABLE", "message": "该订单已退款或关闭，不能继续交付内容", "status": status})
		return
	}
	if cached, _ := s.Store.FindOrderResult(r.Context(), verified.OutTradeNo); cached != nil {
		httpx.JSON(w, 200, map[string]any{
			"service": agentCfg.GoodsName, "out_trade_no": verified.OutTradeNo, "trade_no": verified.TradeNo,
			"amount": agentCfg.Price, "cached": true, "result": cached,
		})
		return
	}
	if _, err := s.Store.MarkPaidIdempotent(r.Context(), store.PaidInput{
		OutTradeNo: verified.OutTradeNo, TradeNo: verified.TradeNo, AppID: cfg.AppID,
		RawParams: map[string]any{"source": "machine_pay", "amount": verified.Amount},
	}); err != nil {
		httpx.Err(w, 500, err.Error())
		return
	}

	fresh := &agentFlight{done: make(chan struct{})}
	actual, loaded := s.agentInflight.LoadOrStore(verified.OutTradeNo, fresh)
	if loaded {
		f := actual.(*agentFlight)
		select {
		case <-f.done:
			if f.status == 200 {
				body := make(map[string]any, len(f.body)+1)
				for k, v := range f.body {
					body[k] = v
				}
				body["cached"] = true
				httpx.JSON(w, 200, body)
				return
			}
			httpx.JSON(w, f.status, f.body)
			return
		case <-r.Context().Done():
			return
		}
	}

	f := actual.(*agentFlight)
	defer func() {
		s.agentInflight.Delete(verified.OutTradeNo)
		close(f.done)
	}()
	raw, err := s.LLM.Call(r.Context(), buildAgentPrompt(input), 0.7, "analyze")
	if err != nil {
		f.status = 500
		f.body = map[string]any{"error": err.Error()}
		httpx.Err(w, 500, err.Error())
		return
	}
	var result map[string]any
	if !llm.SafeJSONParse(raw, &result) || result == nil {
		f.status = 502
		f.body = map[string]any{"error": "GENERATION_FAILED", "message": "模型返回内容不是合法 JSON，请重试（本次已支付，重试不会重复扣费）"}
		httpx.JSON(w, 502, f.body)
		return
	}
	if err := s.Store.SaveOrderResult(r.Context(), verified.OutTradeNo, result); err != nil {
		f.status = 500
		f.body = map[string]any{"error": err.Error()}
		httpx.Err(w, 500, err.Error())
		return
	}
	f.status = 200
	f.body = map[string]any{
		"service": agentCfg.GoodsName, "out_trade_no": verified.OutTradeNo, "trade_no": verified.TradeNo,
		"amount": agentCfg.Price, "cached": false, "result": result,
	}
	httpx.JSON(w, 200, f.body)
}
