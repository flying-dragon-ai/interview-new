package pay

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"
	"time"
)

type AgentServiceConfig struct {
	ServiceID string `json:"serviceId"`
	Price     string `json:"price"`
	GoodsName string `json:"goodsName"`
}

func ReadAgentServiceConfig(getenv func(string) string) *AgentServiceConfig {
	serviceID := env(getenv, "ALIPAY_AGENT_SERVICE_ID")
	price := env(getenv, "ALIPAY_AGENT_PRICE")
	if serviceID == "" || price == "" {
		return nil
	}
	cents, ok := parseAmountCents(price)
	// 支付宝限制：0.01 ≤ 单价 ≤ 50
	if !ok || !cents.IsInt64() || cents.Int64() < 1 || cents.Int64() > 50*100 {
		return nil
	}
	goodsName := env(getenv, "ALIPAY_AGENT_GOODS_NAME")
	if goodsName == "" {
		goodsName = "AI 群面模拟"
	}
	return &AgentServiceConfig{ServiceID: serviceID, Price: formatAmountCents(cents), GoodsName: goodsName}
}

// HashRequest hashes compact JSON in JavaScript key order and number format.
// Non-JSON Go values (such as channels or cycles) return an empty digest.
func HashRequest(body any) string {
	var canonical strings.Builder
	if !writeCanonicalJSON(&canonical, body, 0) {
		return ""
	}
	digest := sha256.Sum256([]byte(canonical.String()))
	return hex.EncodeToString(digest[:])
}

func writeCanonicalJSON(out *strings.Builder, value any, depth int) bool {
	if depth > 10000 { // encoding/json's nesting limit; also bounds Go cycles.
		return false
	}
	switch v := value.(type) {
	case nil:
		out.WriteString("null")
	case string:
		writeJSONString(out, v)
	case bool:
		out.WriteString(strconv.FormatBool(v))
	case float64:
		writeJSONNumber(out, v)
	case json.Number:
		n, err := v.Float64()
		if err != nil && !errors.Is(err, strconv.ErrRange) {
			return false
		}
		writeJSONNumber(out, n)
	case []any:
		if v == nil {
			out.WriteString("null")
			break
		}
		out.WriteByte('[')
		for i, item := range v {
			if i > 0 {
				out.WriteByte(',')
			}
			if !writeCanonicalJSON(out, item, depth+1) {
				return false
			}
		}
		out.WriteByte(']')
	case map[string]any:
		if v == nil {
			out.WriteString("null")
			break
		}
		keys := make([]string, 0, len(v))
		for key := range v {
			keys = append(keys, key)
		}
		sortJSKeys(keys)
		out.WriteByte('{')
		for i, key := range keys {
			if i > 0 {
				out.WriteByte(',')
			}
			writeJSONString(out, key)
			out.WriteByte(':')
			if !writeCanonicalJSON(out, v[key], depth+1) {
				return false
			}
		}
		out.WriteByte('}')
	default:
		// Project structs and other typed Go values through their JSON tags
		// and MarshalJSON methods before applying the same canonical rules.
		encoded, err := json.Marshal(v)
		if err != nil {
			return false
		}
		decoder := json.NewDecoder(bytes.NewReader(encoded))
		decoder.UseNumber()
		var projected any
		return decoder.Decode(&projected) == nil && writeCanonicalJSON(out, projected, depth)
	}
	return true
}

func writeJSONNumber(out *strings.Builder, value float64) {
	if math.IsInf(value, 0) || math.IsNaN(value) {
		out.WriteString("null")
	} else {
		out.WriteString(jsNumberText(value, 64))
	}
}

func NewAgentOutTradeNo() string {
	stamp := strconv.FormatInt(time.Now().UnixMilli(), 36)
	var random [6]byte
	rand.Read(random[:])
	return "AG" + strings.ToUpper(stamp+hex.EncodeToString(random[:]))
}

// PayBeforeISO uses a fixed UTC+08:00 offset. Callers choose the duration.
func PayBeforeISO(hours int, now time.Time) string {
	return now.Add(time.Duration(hours) * time.Hour).In(beijing).Format(time.RFC3339)
}

type PaymentProof struct {
	PaymentProof  string `json:"paymentProof"`
	TradeNo       string `json:"tradeNo"`
	ClientSession string `json:"clientSession,omitempty"`
}

// ParsePaymentProof parses the base64(JSON) Payment-Proof request header.
func ParsePaymentProof(raw string) *PaymentProof {
	decoded, err := decodeBase64(raw)
	if err != nil || len(decoded) == 0 {
		return nil
	}
	var envelope, protocol map[string]json.RawMessage
	if err := json.Unmarshal(decoded, &envelope); err != nil {
		return nil
	}
	if err := json.Unmarshal(envelope["protocol"], &protocol); err != nil {
		return nil
	}
	var proof PaymentProof
	_ = json.Unmarshal(protocol["payment_proof"], &proof.PaymentProof)
	_ = json.Unmarshal(protocol["trade_no"], &proof.TradeNo)
	if proof.PaymentProof == "" || proof.TradeNo == "" {
		return nil
	}
	var method map[string]json.RawMessage
	if json.Unmarshal(envelope["method"], &method) == nil {
		_ = json.Unmarshal(method["client_session"], &proof.ClientSession)
	}
	return &proof
}

type PrecreateResult struct {
	AmtPrePayID string  `json:"amtPrePayId"`
	PayBefore   string  `json:"payBefore"`
	Code        string  `json:"code"`
	SubCode     *string `json:"subCode,omitempty"`
	SubMsg      *string `json:"subMsg,omitempty"`
}

func Precreate(ctx context.Context, alipay *AlipayConfig, agent *AgentServiceConfig, outTradeNo string) (PrecreateResult, error) {
	if agent == nil {
		return PrecreateResult{}, errors.New("按量付费服务配置为空")
	}
	payBefore := PayBeforeISO(2, time.Now())
	response, err := CallGateway(ctx, alipay, "alipay.aipay.agent.payment.precreate", map[string]any{
		"pay_before":   payBefore,
		"amount":       agent.Price,
		"goods_name":   agent.GoodsName,
		"service_id":   agent.ServiceID,
		"out_trade_no": outTradeNo,
		"currency":     "CNY",
		"memo":         agent.GoodsName,
	}, 0)
	if err != nil {
		return PrecreateResult{}, err
	}
	return PrecreateResult{
		AmtPrePayID: stringField(response, "amt_pre_pay_id"),
		PayBefore:   payBefore,
		Code:        stringField(response, "code"),
		SubCode:     optionalStringField(response, "sub_code"),
		SubMsg:      optionalStringField(response, "sub_msg"),
	}, nil
}

type VerifyResult struct {
	Active     bool    `json:"active"`
	Amount     string  `json:"amount"`
	OutTradeNo string  `json:"outTradeNo"`
	TradeNo    string  `json:"tradeNo"`
	Code       string  `json:"code"`
	SubCode    *string `json:"subCode,omitempty"`
	SubMsg     *string `json:"subMsg,omitempty"`
}

func VerifyProof(ctx context.Context, alipay *AlipayConfig, proof *PaymentProof) (VerifyResult, error) {
	if proof == nil {
		return VerifyResult{}, errors.New("支付凭证为空")
	}
	biz := map[string]any{
		"trade_no":      proof.TradeNo,
		"payment_proof": proof.PaymentProof,
	}
	if proof.ClientSession != "" {
		biz["client_session"] = proof.ClientSession
	}
	response, err := CallGateway(ctx, alipay, "alipay.aipay.agent.payment.verify", biz, 0)
	if err != nil {
		return VerifyResult{}, err
	}
	active, _ := response["active"].(bool)
	return VerifyResult{
		Active:     active,
		Amount:     stringField(response, "amount"),
		OutTradeNo: stringField(response, "out_trade_no"),
		TradeNo:    stringField(response, "trade_no"),
		Code:       stringField(response, "code"),
		SubCode:    optionalStringField(response, "sub_code"),
		SubMsg:     optionalStringField(response, "sub_msg"),
	}, nil
}

func stringField(obj map[string]any, key string) string {
	value, _ := obj[key].(string)
	return value
}

func optionalStringField(obj map[string]any, key string) *string {
	value, ok := obj[key].(string)
	if !ok {
		return nil
	}
	return &value
}
