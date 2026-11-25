package pay

import (
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"html"
	"io"
	"maps"
	"math"
	"net/http"
	"net/http/httptest"
	"net/url"
	"reflect"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

var generateTestKey = sync.OnceValues(func() (*rsa.PrivateKey, error) {
	return rsa.GenerateKey(rand.Reader, 2048)
})

func testKey(t *testing.T) *rsa.PrivateKey {
	t.Helper()
	key, err := generateTestKey()
	if err != nil {
		t.Fatal(err)
	}
	return key
}

func testPublicDER(t *testing.T, key *rsa.PrivateKey) []byte {
	t.Helper()
	der, err := x509.MarshalPKIXPublicKey(&key.PublicKey)
	if err != nil {
		t.Fatal(err)
	}
	return der
}

func testAlipayConfig(t *testing.T) *AlipayConfig {
	t.Helper()
	key := testKey(t)
	return &AlipayConfig{
		AppID:              "2021000000000000",
		PrivateKeyPEM:      string(pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(key)})),
		AlipayPublicKeyPEM: string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: testPublicDER(t, key)})),
		Gateway:            alipayProdGateway,
		SignType:           "RSA2",
	}
}

func mapGetenv(values map[string]string) func(string) string {
	return func(key string) string { return values[key] }
}

func TestBuildSignContent(t *testing.T) {
	for _, tt := range []struct {
		name    string
		params  map[string]string
		exclude []string
		want    string
	}{
		{"requests", map[string]string{"b": "2", "a": "1", "empty": "", "sign": "ignored", "sign_type": "RSA2"}, []string{"sign"}, "a=1&b=2&sign_type=RSA2"},
		{"notifications", map[string]string{"out_trade_no": "X1", "sign": "S", "sign_type": "RSA2", "total_amount": "9.90"}, []string{"sign", "sign_type"}, "out_trade_no=X1&total_amount=9.90"},
		{"default exclusion, raw values, ASCII order", map[string]string{"Z": " z ", "b": "汉字+&=%", "sign": "ignored", "0": "0"}, nil, "0=0&Z= z &b=汉字+&=%"},
		{"explicitly no exclusions", map[string]string{"sign": "S", "a": "1"}, []string{}, "a=1&sign=S"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got := BuildSignContent(tt.params, tt.exclude); got != tt.want {
				t.Errorf("BuildSignContent = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestSignParamsMatchesPKCS1v15(t *testing.T) {
	key := testKey(t)
	cfg := testAlipayConfig(t)
	sha256Digest := sha256.Sum256([]byte("a=1&b=2"))
	sha1Digest := sha1.Sum([]byte("a=1&b=2"))
	for _, tt := range []struct {
		signType string
		hash     crypto.Hash
		digest   []byte
	}{
		{"RSA2", crypto.SHA256, sha256Digest[:]},
		{"RSA", crypto.SHA1, sha1Digest[:]},
	} {
		t.Run(tt.signType, func(t *testing.T) {
			sig, err := rsa.SignPKCS1v15(rand.Reader, key, tt.hash, tt.digest)
			if err != nil {
				t.Fatal(err)
			}
			want := base64.StdEncoding.EncodeToString(sig)
			got, err := SignParams(map[string]string{"b": "2", "a": "1", "sign": "ignored"}, cfg.PrivateKeyPEM, tt.signType)
			if err != nil || got != want {
				t.Fatalf("SignParams not equal to direct PKCS1v15 signature: %v", err)
			}
		})
	}
}

func TestVerifyNotifySign(t *testing.T) {
	cfg := testAlipayConfig(t)
	otherKey, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		t.Fatal(err)
	}
	otherPublic := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: testPublicDER(t, otherKey)}))
	params := map[string]string{
		"app_id": cfg.AppID, "notify_id": "n-1", "out_trade_no": "GM20260101000000ABCD",
		"total_amount": "9.90", "trade_status": "TRADE_SUCCESS",
	}
	sig, err := SignParams(params, cfg.PrivateKeyPEM, "")
	if err != nil || sig == "" {
		t.Fatalf("could not sign notification: %v", err)
	}
	rsaSig, err := SignParams(params, cfg.PrivateKeyPEM, "RSA")
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		name, signature, amount, publicPEM, signType string
		withType, want                               bool
	}{
		{"valid RSA2 with sign_type", sig, "9.90", cfg.AlipayPublicKeyPEM, "RSA2", true, true},
		{"valid RSA2 without sign_type", sig, "9.90", cfg.AlipayPublicKeyPEM, "", false, true},
		{"valid RSA", rsaSig, "9.90", cfg.AlipayPublicKeyPEM, "RSA", true, true},
		{"tampered amount", sig, "0.01", cfg.AlipayPublicKeyPEM, "RSA2", true, false},
		{"wrong key", sig, "9.90", otherPublic, "RSA2", false, false},
		{"invalid PEM", sig, "9.90", "bad key", "RSA2", true, false},
		{"missing sign", "", "9.90", cfg.AlipayPublicKeyPEM, "RSA2", true, false},
		{"garbage sign", "not-base64!!", "9.90", cfg.AlipayPublicKeyPEM, "RSA2", false, false},
		{"wrong algorithm", sig, "9.90", cfg.AlipayPublicKeyPEM, "RSA", true, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			notify := maps.Clone(params)
			notify["total_amount"] = tt.amount
			if tt.signature != "" {
				notify["sign"] = tt.signature
			}
			if tt.withType {
				notify["sign_type"] = tt.signType
			}
			if got := VerifyNotifySign(notify, tt.publicPEM, tt.signType); got != tt.want {
				t.Errorf("VerifyNotifySign = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestToPem(t *testing.T) {
	key := testKey(t)
	cfg := testAlipayConfig(t)
	pkcs1 := base64.StdEncoding.EncodeToString(x509.MarshalPKCS1PrivateKey(key))
	pkcs8DER, err := x509.MarshalPKCS8PrivateKey(key)
	if err != nil {
		t.Fatal(err)
	}
	pkcs8 := base64.StdEncoding.EncodeToString(pkcs8DER)
	pub := base64.StdEncoding.EncodeToString(testPublicDER(t, key))
	for _, tt := range []struct {
		name, raw, kind, keyType, label, wantErr string
	}{
		{"bare PKCS1", pkcs1, "private", "PKCS1", "RSA PRIVATE KEY", ""},
		{"folded PKCS1", " \t" + pkcs1[:30] + " \n\t" + pkcs1[30:] + "\n", "private", "", "RSA PRIVATE KEY", ""},
		{"bare PKCS8", pkcs8, "private", "PKCS8", "PRIVATE KEY", ""},
		{"PKCS8 in default wrapper", pkcs8, "private", "", "RSA PRIVATE KEY", ""},
		{"public PKIX", pub, "public", "PKCS8", "PUBLIC KEY", ""},
		{"literal newlines", strings.ReplaceAll(strings.TrimSpace(cfg.PrivateKeyPEM), "\n", `\n`), "private", "", "RSA PRIVATE KEY", ""},
		{"invalid base64", "这不是密钥", "private", "", "", "密钥不是合法 base64，请检查是否复制完整"},
		{"empty", "\t\n", "private", "", "", "密钥为空"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			got, err := ToPem(tt.raw, tt.kind, tt.keyType)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr {
					t.Errorf("ToPem error = %v, want %s", err, tt.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			end := "\n-----END " + tt.label + "-----"
			if !strings.Contains(tt.raw, "-----BEGIN") {
				end += "\n"
			}
			if !strings.HasPrefix(got, "-----BEGIN "+tt.label+"-----\n") || !strings.HasSuffix(got, end) {
				t.Fatalf("incorrect PEM wrapping for %s", tt.label)
			}
			lines := strings.Split(strings.TrimSpace(got), "\n")
			for _, line := range lines[1 : len(lines)-2] {
				if len(line) != 64 {
					t.Errorf("body line has length %d, want 64", len(line))
				}
			}
			params := map[string]string{"a": "1"}
			privatePEM, publicPEM := cfg.PrivateKeyPEM, cfg.AlipayPublicKeyPEM
			if tt.kind == "public" {
				publicPEM = got
			} else {
				privatePEM = got
			}
			params["sign"], err = SignParams(params, privatePEM, "RSA2")
			if err != nil || !VerifyNotifySign(params, publicPEM, "RSA2") {
				t.Errorf("wrapped key does not sign/verify: %v", err)
			}
		})
	}
}

func TestReadAlipayConfig(t *testing.T) {
	cfg := testAlipayConfig(t)
	base := map[string]string{
		"ALIPAY_APP_ID": " \t" + cfg.AppID + "\n", "ALIPAY_PRIVATE_KEY": cfg.PrivateKeyPEM,
		"ALIPAY_PUBLIC_KEY": cfg.AlipayPublicKeyPEM,
	}
	for _, tt := range []struct{ name, key, value string }{
		{"missing app id", "ALIPAY_APP_ID", " "},
		{"missing private key", "ALIPAY_PRIVATE_KEY", ""},
		{"missing public key", "ALIPAY_PUBLIC_KEY", ""},
		{"invalid private base64", "ALIPAY_PRIVATE_KEY", "密钥?"},
		{"invalid private DER", "ALIPAY_PRIVATE_KEY", "Zm9v"},
		{"invalid public DER", "ALIPAY_PUBLIC_KEY", "Zm9v"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			values := maps.Clone(base)
			values[tt.key] = tt.value
			getenv := mapGetenv(values)
			if ReadAlipayConfig(getenv) != nil || IsAlipayConfigured(getenv) {
				t.Fatal("invalid config reported as configured")
			}
			want := map[string]any{"configured": false, "appId": nil, "gateway": nil, "notifyUrl": nil, "returnUrl": nil, "sandbox": false}
			if got := PublicConfig(getenv); !reflect.DeepEqual(got, want) {
				t.Errorf("PublicConfig = %#v, want %#v", got, want)
			}
		})
	}
	t.Run("defaults", func(t *testing.T) {
		getenv := mapGetenv(base)
		got := ReadAlipayConfig(getenv)
		if got == nil || !IsAlipayConfigured(getenv) || got.Gateway != "https://openapi.alipay.com/gateway.do" || got.SignType != "RSA2" || got.AppID != cfg.AppID {
			t.Fatal("required settings and defaults not loaded")
		}
		want := map[string]any{"configured": true, "appId": cfg.AppID, "gateway": cfg.Gateway, "notifyUrl": nil, "returnUrl": nil, "sandbox": false}
		if public := PublicConfig(getenv); !reflect.DeepEqual(public, want) {
			t.Errorf("PublicConfig = %#v, want %#v", public, want)
		}
	})
	t.Run("sandbox and PKCS8 override", func(t *testing.T) {
		pkcs8, err := x509.MarshalPKCS8PrivateKey(testKey(t))
		if err != nil {
			t.Fatal(err)
		}
		values := maps.Clone(base)
		values["ALIPAY_PRIVATE_KEY"] = base64.StdEncoding.EncodeToString(pkcs8)
		values["ALIPAY_PUBLIC_KEY"] = base64.StdEncoding.EncodeToString(testPublicDER(t, testKey(t)))
		values["ALIPAY_KEY_TYPE"] = " pkcs8 "
		values["ALIPAY_SIGN_TYPE"] = " rsa "
		values["ALIPAY_GATEWAY"] = "https://openapi-sandbox.dl.alipaydev.com/gateway.do"
		values["ALIPAY_NOTIFY_URL"] = " https://example.com/notify "
		values["ALIPAY_RETURN_URL"] = " https://example.com/return "
		values["ALIPAY_SELLER_ID"] = " 20001 "
		values["ALIPAY_SELLER_EMAIL"] = " account@example.com "
		getenv := mapGetenv(values)
		got := ReadAlipayConfig(getenv)
		if got == nil || got.SignType != "RSA" || got.SellerID != "20001" || got.SellerEmail != "account@example.com" || !strings.HasPrefix(got.PrivateKeyPEM, "-----BEGIN PRIVATE KEY-----") {
			t.Fatal("overrides not loaded")
		}
		want := map[string]any{"configured": true, "appId": cfg.AppID, "gateway": values["ALIPAY_GATEWAY"], "notifyUrl": "https://example.com/notify", "returnUrl": "https://example.com/return", "sandbox": true}
		if public := PublicConfig(getenv); !reflect.DeepEqual(public, want) {
			t.Errorf("PublicConfig = %#v, want %#v", public, want)
		}
	})
}

func TestNormalizeAmount(t *testing.T) {
	a, b := 0.1, 0.2
	for _, tt := range []struct {
		name  string
		value any
		want  string
	}{
		{"one decimal", "9.9", "9.90"},
		{"integer text", "9", "9.00"},
		{"float", 9.9, "9.90"},
		{"cent", "0.01", "0.01"},
		{"leading zeroes and JS whitespace", "\ufeff \t0009.90\u202f", "9.90"},
		{"number as exponent", json.Number("15e-1"), "1.50"},
		{"single element array", []any{"9.9"}, "9.90"},
		{"zero", "000", "0.00"},
		{"negative numeric zero", math.Copysign(0, -1), "0.00"},
		{"arbitrary precision", "0123456789012345678901234567890.12", "123456789012345678901234567890.12"},
		{"garbage", "abc", ""},
		{"too many decimals", "9.999", ""},
		{"nil", nil, ""},
		{"negative", "-1", ""},
		{"exponent string", "1e2", ""},
		{"exponent-sized float", 1e21, ""},
		{"floating error is not rounded", a + b, ""},
		{"non-ASCII digit", "９.９", ""},
	} {
		t.Run(tt.name, func(t *testing.T) {
			if got, ok := NormalizeAmount(tt.value); got != tt.want || ok != (tt.want != "") {
				t.Errorf("NormalizeAmount(%v) = %q, %v; want %q", tt.value, got, ok, tt.want)
			}
		})
	}
}

func TestAmountEquals(t *testing.T) {
	for _, tt := range []struct {
		a, b any
		want bool
	}{
		{"9.90", "9.9", true}, {"9.90", "9.91", false}, {"0.1", "0.10", true}, {"abc", "0.10", false},
		{nil, nil, false}, {"abc", "abc", false}, {9.9, "0009.90", true},
		{"9007199254740993.10", "9007199254740993.1", true},
		{"9007199254740993.10", "9007199254740993.11", false},
	} {
		if got := AmountEquals(tt.a, tt.b); got != tt.want {
			t.Errorf("AmountEquals(%v, %v) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestAlipayTimestamp(t *testing.T) {
	for _, tt := range []struct{ input, want string }{
		{"2026-01-02T03:04:05Z", "2026-01-02 11:04:05"},
		{"2025-12-31T16:04:05.999Z", "2026-01-01 00:04:05"},
	} {
		now, err := time.Parse(time.RFC3339Nano, tt.input)
		if err != nil {
			t.Fatal(err)
		}
		if got := AlipayTimestamp(now); got != tt.want {
			t.Errorf("AlipayTimestamp(%s) = %q, want %q", tt.input, got, tt.want)
		}
	}
}

func TestBuildPagePayForm(t *testing.T) {
	cfg := testAlipayConfig(t)
	cfg.NotifyURL = "https://example.com/api/pay?action=notify"
	cfg.ReturnURL = "https://example.com/api/pay?action=return&x=1"
	for _, tt := range []struct {
		name    string
		in      PagePayInput
		wantBiz string
	}{
		{"basic", PagePayInput{OutTradeNo: "GM20260101000000ABCD", TotalAmount: "9.90", Subject: "群面模拟 5 场"}, `{"out_trade_no":"GM20260101000000ABCD","total_amount":"9.90","subject":"群面模拟 5 场","product_code":"FAST_INSTANT_TRADE_PAY"}`},
		{"optional fields and escaping", PagePayInput{OutTradeNo: "X2", TotalAmount: "9.90", Subject: `"<商>&'`, Body: "说明\n详情", PassbackParams: "中 文&+!'()*~", TimeExpire: "2026-01-02 11:04:05"}, `{"out_trade_no":"X2","total_amount":"9.90","subject":"\"<商>&'","product_code":"FAST_INSTANT_TRADE_PAY","body":"说明\n详情","passback_params":"%E4%B8%AD%20%E6%96%87%26%2B!'()*~","time_expire":"2026-01-02 11:04:05"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			form, err := BuildPagePayForm(cfg, tt.in)
			if err != nil {
				t.Fatal(err)
			}
			for _, pattern := range []string{
				`<form[^>]+method="post"`, `action="https://openapi\.alipay\.com/gateway\.do\?charset=utf-8"`,
				`name="method" value="alipay\.trade\.page\.pay"`, `&quot;product_code&quot;:&quot;FAST_INSTANT_TRADE_PAY&quot;`,
				`name="sign" value="[A-Za-z0-9+/=]+"`, `document\.forms\[0\]\.submit\(\)`, `value="立即支付"`,
			} {
				if !regexp.MustCompile(pattern).MatchString(form) {
					t.Errorf("form missing pattern %q", pattern)
				}
			}
			if strings.Contains(form, "<商>") || !strings.Contains(form, "action=return&amp;x=1") {
				t.Error("HTML values were not escaped")
			}
			params := make(map[string]string)
			for _, field := range regexp.MustCompile(`<input type="hidden" name="([^"]+)" value="([^"]*)">`).FindAllStringSubmatch(form, -1) {
				params[html.UnescapeString(field[1])] = html.UnescapeString(field[2])
			}
			if params["biz_content"] != tt.wantBiz || params["notify_url"] != cfg.NotifyURL || params["return_url"] != cfg.ReturnURL {
				t.Errorf("unexpected form fields: %#v", params)
			}
			assertRequestSignature(t, cfg, params)
		})
	}
}

func assertRequestSignature(t *testing.T, cfg *AlipayConfig, params map[string]string) {
	t.Helper()
	wantSign, err := SignParams(params, cfg.PrivateKeyPEM, cfg.SignType)
	if err != nil || params["sign"] == "" || params["sign"] != wantSign {
		t.Errorf("request parameters do not match the transmitted signature: %v", err)
	}
}

func signedGatewayRequest(t *testing.T, cfg *AlipayConfig, r *http.Request) (string, map[string]string) {
	t.Helper()
	if r.Method != http.MethodPost || r.Header.Get("Content-Type") != "application/x-www-form-urlencoded;charset=utf-8" {
		t.Errorf("wrong gateway request method or headers: %s %v", r.Method, r.Header)
	}
	body, err := io.ReadAll(r.Body)
	if err != nil {
		t.Error(err)
		return "", nil
	}
	values, err := url.ParseQuery(string(body))
	if err != nil {
		t.Error(err)
		return "", nil
	}
	params := make(map[string]string, len(values))
	for key := range values {
		params[key] = values.Get(key)
	}
	if params["app_id"] != cfg.AppID || params["charset"] != "utf-8" || params["sign_type"] != cfg.SignType || params["version"] != "1.0" || params["format"] != "JSON" {
		t.Errorf("bad public gateway params: %#v", params)
	}
	assertRequestSignature(t, cfg, params)
	return string(body), params
}

func TestCallGateway(t *testing.T) {
	const method = "alipay.trade.query"
	const outTradeNo = "X1 +&<中*~"
	for _, tt := range []struct {
		name, response, code, wantErr string
		status                        int
	}{
		{"method response wins", `{"alipay_trade_query_response":{"code":"method"},"error_response":{"code":"err"},"sign":"x"}`, "method", "", 200},
		{"error response", `{"alipay_trade_query_response":null,"error_response":{"code":"err"}}`, "err", "", 502},
		{"plain body", `{"code":"top","error_response":null}`, "top", "", 200},
		{"UTF-8 BOM", "\ufeff" + `{"code":"top"}`, "top", "", 200},
		{"non-JSON", strings.Repeat("错", 205), "", "支付宝网关返回非 JSON（HTTP 502）：" + strings.Repeat("错", 200), 502},
		{"invalid top-level shape", `[]`, "", "支付宝网关返回的 JSON 不是对象（HTTP 200）", 200},
		{"invalid nested shape", `{"alipay_trade_query_response":"code"}`, "", "支付宝网关响应 alipay_trade_query_response 不是对象", 200},
	} {
		t.Run(tt.name, func(t *testing.T) {
			cfg := testAlipayConfig(t)
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				raw, params := signedGatewayRequest(t, cfg, r)
				if params["method"] != method || !strings.Contains(raw, "*%7E") {
					t.Errorf("wrong method or URLSearchParams encoding: %s", raw)
				}
				want := map[string]any{"out_trade_no": outTradeNo}
				var got map[string]any
				if err := json.Unmarshal([]byte(params["biz_content"]), &got); err != nil || !reflect.DeepEqual(got, want) {
					t.Errorf("biz_content = %#v (%v), want %#v", got, err, want)
				}
				w.WriteHeader(tt.status)
				_, _ = io.WriteString(w, tt.response)
			}))
			defer server.Close()
			cfg.Gateway = server.URL
			got, err := CallGateway(context.Background(), cfg, method, map[string]any{"out_trade_no": outTradeNo}, 0)
			if tt.wantErr != "" {
				if err == nil || err.Error() != tt.wantErr || got != nil {
					t.Fatalf("CallGateway = %#v, %v, want error %q", got, err, tt.wantErr)
				}
			} else if err != nil || got["code"] != tt.code {
				t.Fatalf("CallGateway = %#v, %v, want code %q", got, err, tt.code)
			}
		})
	}
}

func TestCallGatewayTimeout(t *testing.T) {
	stop := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = io.Copy(io.Discard, r.Body)
		w.WriteHeader(http.StatusOK)
		w.(http.Flusher).Flush()
		select {
		case <-r.Context().Done():
		case <-stop:
		}
	}))
	defer server.Close()
	defer close(stop)
	cfg := testAlipayConfig(t)
	cfg.Gateway = server.URL
	start := time.Now()
	_, err := CallGateway(context.Background(), cfg, "alipay.trade.query", map[string]any{"out_trade_no": "X1"}, 50*time.Millisecond)
	if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) >= 5*time.Second {
		t.Fatalf("expected fast timeout, got %v in %s", err, time.Since(start))
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err = CallGateway(ctx, cfg, "alipay.trade.query", nil, 0)
	if !errors.Is(err, context.Canceled) {
		t.Errorf("expected caller cancellation, got %v", err)
	}
}
