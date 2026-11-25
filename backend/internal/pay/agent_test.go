package pay

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"io"
	"math"
	"net/http"
	"net/http/httptest"
	"reflect"
	"regexp"
	"strconv"
	"testing"
	"time"
)

func TestReadAgentServiceConfig(t *testing.T) {
	const id = "API_67A60134AB7A4BCE"
	for _, tt := range []struct {
		name, id, price, goodsName string
		want                       *AgentServiceConfig
	}{
		{"unconfigured", "", "", "", nil},
		{"missing service ID", " ", "1.00", "", nil},
		{"missing price", id, " ", "", nil},
		{"below range", id, "0", "", nil},
		{"too precise", id, "0.001", "", nil},
		{"above range", id, "50.01", "", nil},
		{"not numeric", id, "abc", "", nil},
		{"negative", id, "-1", "", nil},
		{"signed", id, "+1", "", nil},
		{"exponent", id, "1e0", "", nil},
		{"normalized", id, "3", "AI 群面模拟", &AgentServiceConfig{id, "3.00", "AI 群面模拟"}},
		{"minimum and default name", " " + id + " ", " 000.01 ", "\t ", &AgentServiceConfig{id, "0.01", "AI 群面模拟"}},
		{"maximum and custom name", id, "50", " 群面练习 ", &AgentServiceConfig{id, "50.00", "群面练习"}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			getenv := mapGetenv(map[string]string{
				"ALIPAY_AGENT_SERVICE_ID": tt.id, "ALIPAY_AGENT_PRICE": tt.price, "ALIPAY_AGENT_GOODS_NAME": tt.goodsName,
			})
			if got := ReadAgentServiceConfig(getenv); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ReadAgentServiceConfig = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestHashRequest(t *testing.T) {
	a := HashRequest(json.RawMessage(`{"job_title":"产品经理","company":"字节跳动","format":"lgd"}`))
	b := HashRequest(json.RawMessage(`{"format":"lgd","company":"字节跳动","job_title":"产品经理"}`))
	c := HashRequest(json.RawMessage(`{"job_title":"产品经理","company":"腾讯","format":"lgd"}`))
	if a != b || a == c || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(a) {
		t.Fatalf("unexpected hashes, a=%s b=%s c=%s", a, b, c)
	}

	for _, tt := range []struct {
		name string
		body any
		want string
	}{
		{"TS request shape", map[string]any{"job_title": "产品经理", "company": "字节跳动", "format": "lgd"}, `{"company":"字节跳动","format":"lgd","job_title":"产品经理"}`},
		{"nested ordering and JS numbers", map[string]any{
			"whole": json.Number("3.0"), "precision": json.Number("9007199254740993"), "edge": 0.000001, "big": 1e21,
			"n": math.Copysign(0, -1), "fraction": 1e-7,
			"nested": []any{nil, true, map[string]any{"2": 5, "10": 4, "\ue000": 2, "😀": 1}},
		}, `{"big":1e+21,"edge":0.000001,"fraction":1e-7,"n":0,"nested":[null,true,{"10":4,"2":5,"😀":1,"` + "\ue000" + `":2}],"precision":9007199254740992,"whole":3}`},
		{"JSON.stringify string escaping", "<>&\u2028\u2029\t\"\\\x00", `"<>&` + "\u2028\u2029" + `\t\"\\\u0000"`},
		{"nonfinite number projection", map[string]any{"b": math.Inf(1), "a": math.NaN(), "c": json.Number("1e400")}, `{"a":null,"b":null,"c":null}`},
		{"typed body and JSON tags", struct {
			Title string `json:"job_title"`
			Count int    `json:"duration_minutes"`
			Extra string `json:"extra,omitempty"`
		}{Title: "产品经理", Count: 25}, `{"duration_minutes":25,"job_title":"产品经理"}`},
		{"nil", nil, `null`},
		{"empty array", []any{}, `[]`},
		{"empty object", map[string]any{}, `{}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			digest := sha256.Sum256([]byte(tt.want))
			if got, want := HashRequest(tt.body), hex.EncodeToString(digest[:]); got != want {
				t.Errorf("hash = %s, want %s (canonical body %q)", got, want, tt.want)
			}
		})
	}
}

func TestParsePaymentProof(t *testing.T) {
	const full = `{"protocol":{"payment_proof":"proof-abc","trade_no":"20260324008281172041220000012182"},"method":{"client_session":"sess-xyz"}}`
	const noSession = `{"protocol":{"payment_proof":"proof-abc","trade_no":"20260324008281172041220000012182"}}`
	std := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	withSession := &PaymentProof{PaymentProof: "proof-abc", TradeNo: "20260324008281172041220000012182", ClientSession: "sess-xyz"}
	withoutSession := &PaymentProof{PaymentProof: "proof-abc", TradeNo: "20260324008281172041220000012182"}
	wrapped := std(full)
	for _, tt := range []struct {
		name, raw string
		want      *PaymentProof
	}{
		{"full header", wrapped, withSession},
		{"whitespace and folded base64", "\t" + wrapped[:30] + " \n\t" + wrapped[30:] + "\n", withSession},
		{"base64url and no padding", base64.RawURLEncoding.EncodeToString([]byte(full)), withSession},
		{"no optional method", std(noSession), withoutSession},
		{"ignore empty session", std(noSession[:len(noSession)-1] + `,"method":{"client_session":""}}`), withoutSession},
		{"ignore non-string session", std(noSession[:len(noSession)-1] + `,"method":{"client_session":42}}`), withoutSession},
		{"ignore non-object method", std(noSession[:len(noSession)-1] + `,"method":false}`), withoutSession},
		{"missing header", "", nil},
		{"blank header", " \t ", nil},
		{"invalid base64", "!!!not-base64!!!", nil},
		{"invalid JSON", std("not json"), nil},
		{"null payload", std("null"), nil},
		{"missing proof", std(`{"protocol":{"trade_no":"x"}}`), nil},
		{"missing trade number", std(`{"protocol":{"payment_proof":"p"}}`), nil},
		{"wrong key case", std(`{"Protocol":{"payment_proof":"p","trade_no":"x"}}`), nil},
		{"empty proof", std(`{"protocol":{"payment_proof":"","trade_no":"x"}}`), nil},
		{"non-string trade number", std(`{"protocol":{"payment_proof":"p","trade_no":20260324}}`), nil},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := ParsePaymentProof(tt.raw); !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ParsePaymentProof = %#v, want %#v", got, tt.want)
			}
		})
	}
}

func TestPayBeforeISO(t *testing.T) {
	for _, tt := range []struct {
		input, want string
		hours       int
	}{
		{"2026-11-02T00:00:00Z", "2026-11-02T10:00:00+08:00", 2},
		{"2026-12-31T18:09:00Z", "2027-01-01T02:09:00+08:00", 0},
		{"2026-01-02T23:00:00-05:00", "2026-01-04T00:00:00+08:00", 12},
	} {
		now, err := time.Parse(time.RFC3339, tt.input)
		if err != nil {
			t.Fatal(err)
		}
		got := PayBeforeISO(tt.hours, now)
		if got != tt.want || !regexp.MustCompile(`^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:\d{2}\+08:00$`).MatchString(got) {
			t.Errorf("PayBeforeISO = %s, want %s", got, tt.want)
		}
		deadline, err := time.Parse(time.RFC3339, got)
		if err != nil || deadline.Sub(now) != time.Duration(tt.hours)*time.Hour || deadline.Sub(now) > 12*time.Hour {
			t.Errorf("unexpected deadline: %s (%v)", got, err)
		}
	}
}

func TestNewAgentOutTradeNo(t *testing.T) {
	start := time.Now().UnixMilli()
	a, b := NewAgentOutTradeNo(), NewAgentOutTradeNo()
	end := time.Now().UnixMilli()
	if a == b {
		t.Fatal("subsequent orders reused the same ID")
	}
	pattern := regexp.MustCompile(`^AG([0-9A-Z]+)([0-9A-F]{12})$`)
	for _, id := range []string{a, b} {
		parts := pattern.FindStringSubmatch(id)
		if len(id) > 32 || parts == nil {
			t.Fatalf("wrong order ID format: %q", id)
		}
		stamp, err := strconv.ParseInt(parts[1], 36, 64)
		if err != nil || stamp < start || stamp > end {
			t.Errorf("order ID does not contain a current base-36 timestamp: %q", id)
		}
	}
}

func TestPrecreate(t *testing.T) {
	const method = "alipay.aipay.agent.payment.precreate"
	for _, tt := range []struct {
		name, response, wantID, wantCode string
		wantSubCode, wantSubMsg          *string
	}{
		{"success", `{"alipay_aipay_agent_payment_precreate_response":{"code":"10000","msg":"Success","amt_pre_pay_id":"amtpp_test_123"}}`, "amtpp_test_123", "10000", nil, nil},
		{"error and empty sub-code", `{"error_response":{"code":"40004","amt_pre_pay_id":1337,"sub_code":"","sub_msg":"预下单失败"}}`, "", "40004", new(""), new("预下单失败")},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := testAlipayConfig(t)
			agent := &AgentServiceConfig{ServiceID: "API_TEST", Price: "3.00", GoodsName: "AI 群面模拟"}
			wantBiz := map[string]any{
				"amount": agent.Price, "out_trade_no": "AGTEST0001", "service_id": agent.ServiceID,
				"goods_name": agent.GoodsName, "memo": agent.GoodsName, "currency": "CNY",
			}
			deadline := make(chan string, 1)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, params := signedGatewayRequest(t, cfg, r)
				if params["method"] != method {
					t.Errorf("gateway method = %q, want %s", params["method"], method)
				}
				var biz map[string]any
				if err := json.Unmarshal([]byte(params["biz_content"]), &biz); err != nil {
					t.Error(err)
				}
				payBefore, _ := biz["pay_before"].(string)
				deadline <- payBefore
				delete(biz, "pay_before")
				if !reflect.DeepEqual(biz, wantBiz) {
					t.Errorf("precreate biz = %#v, want %#v", biz, wantBiz)
				}
				_, _ = io.WriteString(w, tt.response)
			}))
			defer server.Close()
			cfg.Gateway = server.URL
			start := time.Now()
			got, err := Precreate(context.Background(), cfg, agent, "AGTEST0001")
			if err != nil {
				t.Fatal(err)
			}
			if sent := <-deadline; sent != got.PayBefore {
				t.Errorf("requested deadline = %q, returned %q", sent, got.PayBefore)
			}
			if before, err := time.Parse(time.RFC3339, got.PayBefore); err != nil || before.Sub(start) < 2*time.Hour-time.Second || before.After(time.Now().Add(2*time.Hour)) {
				t.Errorf("bad default payment deadline: %q", got.PayBefore)
			}
			want := PrecreateResult{AmtPrePayID: tt.wantID, PayBefore: got.PayBefore, Code: tt.wantCode, SubCode: tt.wantSubCode, SubMsg: tt.wantSubMsg}
			if !reflect.DeepEqual(got, want) {
				t.Errorf("Precreate = %#v, want %#v", got, want)
			}
			wantJSON := map[string]any{"amtPrePayId": tt.wantID, "payBefore": got.PayBefore, "code": tt.wantCode}
			if tt.wantSubCode != nil {
				wantJSON["subCode"] = *tt.wantSubCode
			}
			if tt.wantSubMsg != nil {
				wantJSON["subMsg"] = *tt.wantSubMsg
			}
			assertJSONFields(t, got, wantJSON)
		})
	}
}

func TestVerifyProof(t *testing.T) {
	const method = "alipay.aipay.agent.payment.verify"
	const tradeNo = "20260324008281172041220000012182"
	for _, tt := range []struct {
		name, session, response string
		want                    VerifyResult
	}{
		{"inactive proof", "sess-xyz", `{"alipay_aipay_agent_payment_verify_response":{"code":"10000","active":false,"amount":"3.00","out_trade_no":"AGTEST0001","trade_no":"` + tradeNo + `"}}`, VerifyResult{Active: false, Amount: "3.00", OutTradeNo: "AGTEST0001", TradeNo: tradeNo, Code: "10000"}},
		{"reported amount passed through", "", `{"alipay_aipay_agent_payment_verify_response":{"code":"10000","active":true,"amount":"0.01","out_trade_no":"AGTEST0001","trade_no":"` + tradeNo + `"}}`, VerifyResult{Active: true, Amount: "0.01", OutTradeNo: "AGTEST0001", TradeNo: tradeNo, Code: "10000"}},
		{"strict response types", "", `{"active":"true","amount":3.00,"trade_no":50,"out_trade_no":1,"code":10000,"sub_code":"ACQ.BAD","sub_msg":5}`, VerifyResult{SubCode: new("ACQ.BAD")}},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := testAlipayConfig(t)
			proof := &PaymentProof{PaymentProof: "proof-abc", TradeNo: tradeNo, ClientSession: tt.session}
			wantBiz := map[string]any{"payment_proof": proof.PaymentProof, "trade_no": proof.TradeNo}
			if tt.session != "" {
				wantBiz["client_session"] = tt.session
			}
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				_, params := signedGatewayRequest(t, cfg, r)
				if params["method"] != method {
					t.Errorf("gateway method = %q, want %s", params["method"], method)
				}
				var biz map[string]any
				if err := json.Unmarshal([]byte(params["biz_content"]), &biz); err != nil || !reflect.DeepEqual(biz, wantBiz) {
					t.Errorf("verify biz = %#v (%v), want %#v", biz, err, wantBiz)
				}
				_, _ = io.WriteString(w, tt.response)
			}))
			defer server.Close()
			cfg.Gateway = server.URL
			got, err := VerifyProof(context.Background(), cfg, proof)
			if err != nil || !reflect.DeepEqual(got, tt.want) {
				t.Fatalf("VerifyProof = %#v, %v; want %#v", got, err, tt.want)
			}
			wantJSON := map[string]any{"active": tt.want.Active, "amount": tt.want.Amount, "outTradeNo": tt.want.OutTradeNo, "tradeNo": tt.want.TradeNo, "code": tt.want.Code}
			if tt.want.SubCode != nil {
				wantJSON["subCode"] = *tt.want.SubCode
			}
			assertJSONFields(t, got, wantJSON)
		})
	}
}

func assertJSONFields(t *testing.T, result any, want map[string]any) {
	t.Helper()
	encoded, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal(encoded, &got); err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("unexpected result JSON: %s (%v), want %#v", encoded, err, want)
	}
}
