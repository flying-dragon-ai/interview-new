// Package pay implements the Alipay gateway and Machine Pay protocols.
package pay

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rsa"
	"crypto/sha1"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math"
	"math/big"
	"net/http"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf16"
)

const (
	alipayProdGateway = "https://openapi.alipay.com/gateway.do"
	gatewayTimeout    = 15 * time.Second
)

var beijing = time.FixedZone("UTC+08:00", 8*60*60)

type AlipayConfig struct {
	AppID              string `json:"appId"`
	PrivateKeyPEM      string `json:"privateKeyPem"`
	AlipayPublicKeyPEM string `json:"alipayPublicKeyPem"`
	Gateway            string `json:"gateway"`
	NotifyURL          string `json:"notifyUrl"`
	ReturnURL          string `json:"returnUrl"`
	SellerID           string `json:"sellerId,omitempty"`
	SellerEmail        string `json:"sellerEmail,omitempty"`
	SignType           string `json:"signType"`
}

func env(getenv func(string) string, name string) string {
	if getenv == nil {
		return ""
	}
	return strings.TrimFunc(getenv(name), jsSpace)
}

// jsSpace is the ECMAScript trim/\s character set.
func jsSpace(r rune) bool {
	switch r {
	case '\t', '\n', '\v', '\f', '\r', ' ', '\u00a0', '\u1680', '\u2028', '\u2029', '\u202f', '\u205f', '\u3000', '\ufeff':
		return true
	}
	return r >= '\u2000' && r <= '\u200a'
}

var keyBase64 = regexp.MustCompile(`^[A-Za-z0-9+/=]+$`)

// ToPem accepts full PEM (including literal \n), or a bare base64 key.
// DER validation is done when reading config or using the key.
func ToPem(raw, kind, keyType string) (string, error) {
	text := strings.TrimFunc(raw, jsSpace)
	if text == "" {
		return "", errors.New("密钥为空")
	}
	if strings.Contains(text, "-----BEGIN") {
		return strings.ReplaceAll(text, `\n`, "\n"), nil
	}

	body := strings.Join(strings.FieldsFunc(text, jsSpace), "")
	if !keyBase64.MatchString(body) {
		return "", errors.New("密钥不是合法 base64，请检查是否复制完整")
	}
	label := "RSA PRIVATE KEY"
	if kind == "public" {
		label = "PUBLIC KEY"
	} else if keyType == "PKCS8" {
		label = "PRIVATE KEY"
	}

	var out strings.Builder
	fmt.Fprintf(&out, "-----BEGIN %s-----\n", label)
	for len(body) > 64 {
		out.WriteString(body[:64])
		out.WriteByte('\n')
		body = body[64:]
	}
	fmt.Fprintf(&out, "%s\n-----END %s-----\n", body, label)
	return out.String(), nil
}

func parsePrivateKey(keyPEM string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(keyPEM))
	if block == nil {
		return nil, errors.New("应用私钥不是有效的 PEM")
	}
	switch block.Type {
	case "RSA PRIVATE KEY":
		if key, err := x509.ParsePKCS1PrivateKey(block.Bytes); err == nil {
			return key, nil
		}
		// Node/OpenSSL also accepts PKCS8 DER in the default PKCS1 wrapper.
		fallthrough
	case "PRIVATE KEY":
		key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
		if err != nil {
			return nil, err
		}
		if rsaKey, ok := key.(*rsa.PrivateKey); ok {
			return rsaKey, nil
		}
	}
	return nil, errors.New("应用私钥必须是 PKCS1 或 PKCS8 RSA 私钥")
}

func parsePublicKey(keyPEM string) (*rsa.PublicKey, error) {
	block, _ := pem.Decode([]byte(keyPEM))
	if block == nil || block.Type != "PUBLIC KEY" {
		return nil, errors.New("支付宝公钥必须是 PKIX PEM")
	}
	key, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil, err
	}
	if rsaKey, ok := key.(*rsa.PublicKey); ok {
		return rsaKey, nil
	}
	return nil, errors.New("支付宝公钥必须是 RSA 公钥")
}

func ReadAlipayConfig(getenv func(string) string) *AlipayConfig {
	appID := env(getenv, "ALIPAY_APP_ID")
	privateRaw := env(getenv, "ALIPAY_PRIVATE_KEY")
	publicRaw := env(getenv, "ALIPAY_PUBLIC_KEY")
	if appID == "" || privateRaw == "" || publicRaw == "" {
		return nil
	}

	keyType := strings.ToUpper(env(getenv, "ALIPAY_KEY_TYPE"))
	privatePEM, err := ToPem(privateRaw, "private", keyType)
	if err != nil {
		return nil
	}
	if _, err := parsePrivateKey(privatePEM); err != nil {
		return nil
	}
	publicPEM, err := ToPem(publicRaw, "public", "")
	if err != nil {
		return nil
	}
	if _, err := parsePublicKey(publicPEM); err != nil {
		return nil
	}

	signType := "RSA2"
	if strings.ToUpper(env(getenv, "ALIPAY_SIGN_TYPE")) == "RSA" {
		signType = "RSA"
	}
	gateway := env(getenv, "ALIPAY_GATEWAY")
	if gateway == "" {
		gateway = alipayProdGateway
	}
	return &AlipayConfig{
		AppID:              appID,
		PrivateKeyPEM:      privatePEM,
		AlipayPublicKeyPEM: publicPEM,
		Gateway:            gateway,
		NotifyURL:          env(getenv, "ALIPAY_NOTIFY_URL"),
		ReturnURL:          env(getenv, "ALIPAY_RETURN_URL"),
		SellerID:           env(getenv, "ALIPAY_SELLER_ID"),
		SellerEmail:        env(getenv, "ALIPAY_SELLER_EMAIL"),
		SignType:           signType,
	}
}

func IsAlipayConfigured(getenv func(string) string) bool {
	return ReadAlipayConfig(getenv) != nil
}

func PublicConfig(getenv func(string) string) map[string]any {
	out := map[string]any{
		"configured": false,
		"appId":      nil,
		"gateway":    nil,
		"notifyUrl":  nil,
		"returnUrl":  nil,
		"sandbox":    false,
	}
	if cfg := ReadAlipayConfig(getenv); cfg != nil {
		out["configured"] = true
		out["appId"] = cfg.AppID
		out["gateway"] = cfg.Gateway
		if cfg.NotifyURL != "" {
			out["notifyUrl"] = cfg.NotifyURL
		}
		if cfg.ReturnURL != "" {
			out["returnUrl"] = cfg.ReturnURL
		}
		out["sandbox"] = strings.Contains(cfg.Gateway, "alipaydev.com")
	}
	return out
}

// sortJSKeys matches Array.sort's UTF-16 order, including non-ASCII keys.
func sortJSKeys(keys []string) {
	slices.SortFunc(keys, func(a, b string) int {
		return slices.Compare(utf16.Encode([]rune(a)), utf16.Encode([]rune(b)))
	})
}

// BuildSignContent sorts parameters, skips empty strings and joins raw values.
// A nil exclude list skips sign; an empty (non-nil) list skips nothing.
func BuildSignContent(params map[string]string, exclude []string) string {
	if exclude == nil {
		exclude = []string{"sign"}
	}
	keys := make([]string, 0, len(params))
	for key, value := range params {
		if value != "" && !slices.Contains(exclude, key) {
			keys = append(keys, key)
		}
	}
	sortJSKeys(keys)

	var out strings.Builder
	for i, key := range keys {
		if i > 0 {
			out.WriteByte('&')
		}
		out.WriteString(key)
		out.WriteByte('=')
		out.WriteString(params[key])
	}
	return out.String()
}

func signDigest(content, signType string) (crypto.Hash, []byte) {
	if signType == "RSA" {
		digest := sha1.Sum([]byte(content))
		return crypto.SHA1, digest[:]
	}
	digest := sha256.Sum256([]byte(content))
	return crypto.SHA256, digest[:]
}

func SignParams(params map[string]string, privateKeyPEM, signType string) (string, error) {
	key, err := parsePrivateKey(privateKeyPEM)
	if err != nil {
		return "", err
	}
	hash, digest := signDigest(BuildSignContent(params, nil), signType)
	signature, err := rsa.SignPKCS1v15(nil, key, hash, digest)
	if err != nil {
		return "", err
	}
	return base64.StdEncoding.EncodeToString(signature), nil
}

// decodeBase64 accepts the standard and URL-safe alphabets and optional padding.
func decodeBase64(text string) ([]byte, error) {
	text = strings.Map(func(r rune) rune {
		switch {
		case jsSpace(r):
			return -1
		case r == '-':
			return '+'
		case r == '_':
			return '/'
		}
		return r
	}, text)
	if strings.Contains(text, "=") {
		return base64.StdEncoding.DecodeString(text)
	}
	return base64.RawStdEncoding.DecodeString(text)
}

// VerifyNotifySign expects URL-decoded parameters, including sign.
func VerifyNotifySign(params map[string]string, alipayPublicKeyPEM, signType string) bool {
	if params["sign"] == "" {
		return false
	}
	signature, err := decodeBase64(params["sign"])
	if err != nil {
		return false
	}
	key, err := parsePublicKey(alipayPublicKeyPEM)
	if err != nil {
		return false
	}
	hash, digest := signDigest(BuildSignContent(params, []string{"sign", "sign_type"}), signType)
	return rsa.VerifyPKCS1v15(key, hash, digest, signature) == nil
}

func AlipayTimestamp(now time.Time) string {
	return now.In(beijing).Format("2006-01-02 15:04:05")
}

var amountPattern = regexp.MustCompile(`^[0-9]+(?:\.[0-9]{1,2})?$`)

// parseAmountCents is shared by the amount helpers, catalog and agent config.
// Use arbitrary precision to match the TS BigInt normalization without overflow.
func parseAmountCents(text string) (*big.Int, bool) {
	if !amountPattern.MatchString(text) {
		return nil, false
	}
	whole, frac, _ := strings.Cut(text, ".")
	return new(big.Int).SetString(whole+frac+strings.Repeat("0", 2-len(frac)), 10)
}

func formatAmountCents(cents *big.Int) string {
	text := cents.String()
	if len(text) < 3 {
		text = strings.Repeat("0", 3-len(text)) + text
	}
	return text[:len(text)-2] + "." + text[len(text)-2:]
}

// jsNumberText applies the decimal/exponent cutoffs of Number.toString.
// It is only used to render numbers; money arithmetic uses integer cents.
func jsNumberText(n float64, bits int) string {
	if n == 0 {
		return "0"
	}
	if abs := math.Abs(n); abs < 1e-6 || abs >= 1e21 {
		return strings.Replace(strconv.FormatFloat(n, 'e', -1, bits), "e-0", "e-", 1)
	}
	return strconv.FormatFloat(n, 'f', -1, bits)
}

func amountText(value any) string {
	// String(array) joins its elements with commas. Only a one-element
	// array can yield a valid amount; bound unwrapping for cyclic Go slices.
	for range 10000 {
		if n, ok := value.(json.Number); ok {
			f, err := n.Float64()
			if err != nil {
				return ""
			}
			return jsNumberText(f, 64)
		}
		v := reflect.ValueOf(value)
		switch v.Kind() {
		case reflect.String:
			return v.String()
		case reflect.Int, reflect.Int8, reflect.Int16, reflect.Int32, reflect.Int64:
			return strconv.FormatInt(v.Int(), 10)
		case reflect.Uint, reflect.Uint8, reflect.Uint16, reflect.Uint32, reflect.Uint64, reflect.Uintptr:
			return strconv.FormatUint(v.Uint(), 10)
		case reflect.Float32, reflect.Float64:
			return jsNumberText(v.Float(), v.Type().Bits())
		case reflect.Slice, reflect.Array:
			if v.Len() != 1 {
				return ""
			}
			value = v.Index(0).Interface()
		default:
			return ""
		}
	}
	return ""
}

func amountCents(v any) (*big.Int, bool) {
	return parseAmountCents(strings.TrimFunc(amountText(v), jsSpace))
}

func NormalizeAmount(v any) (string, bool) {
	cents, ok := amountCents(v)
	if !ok {
		return "", false
	}
	return formatAmountCents(cents), true
}

func AmountEquals(a, b any) bool {
	left, ok := amountCents(a)
	if !ok {
		return false
	}
	right, ok := amountCents(b)
	return ok && left.Cmp(right) == 0
}

type PagePayInput struct {
	OutTradeNo     string `json:"outTradeNo"`
	TotalAmount    string `json:"totalAmount"`
	Subject        string `json:"subject"`
	Body           string `json:"body,omitempty"`
	PassbackParams string `json:"passbackParams,omitempty"`
	TimeExpire     string `json:"timeExpire,omitempty"`
}

type parameter struct{ name, value string }

func gatewayParams(cfg *AlipayConfig, method, biz string) []parameter {
	return []parameter{
		{"app_id", cfg.AppID},
		{"method", method},
		{"format", "JSON"},
		{"charset", "utf-8"},
		{"sign_type", cfg.SignType},
		{"timestamp", AlipayTimestamp(time.Now())},
		{"version", "1.0"},
		{"biz_content", biz},
	}
}

func appendSignature(params []parameter, cfg *AlipayConfig) ([]parameter, error) {
	values := make(map[string]string, len(params))
	for _, p := range params {
		values[p.name] = p.value
	}
	sign, err := SignParams(values, cfg.PrivateKeyPEM, cfg.SignType)
	if err != nil {
		return nil, err
	}
	return append(params, parameter{"sign", sign}), nil
}

const lowerHex = "0123456789abcdef"

// writeJSONString uses JSON.stringify's escaping, without escaping HTML or
// U+2028/U+2029. The page form escapes HTML only after signing the JSON.
func writeJSONString(out *strings.Builder, text string) {
	out.WriteByte('"')
	for _, r := range text {
		switch r {
		case '"', '\\':
			out.WriteByte('\\')
			out.WriteRune(r)
		case '\b':
			out.WriteString(`\b`)
		case '\f':
			out.WriteString(`\f`)
		case '\n':
			out.WriteString(`\n`)
		case '\r':
			out.WriteString(`\r`)
		case '\t':
			out.WriteString(`\t`)
		default:
			if r < 0x20 {
				out.WriteString(`\u00`)
				out.WriteByte(lowerHex[r>>4])
				out.WriteByte(lowerHex[r&15])
			} else {
				out.WriteRune(r)
			}
		}
	}
	out.WriteByte('"')
}

// urlComponent implements encodeURIComponent (form=false) or the
// URLSearchParams application/x-www-form-urlencoded encoding (form=true).
func urlComponent(text string, form bool) string {
	const upperHex = "0123456789ABCDEF"
	safe := "-_.!~*'()"
	if form {
		safe = "-_.*"
	}
	var out strings.Builder
	for i := 0; i < len(text); i++ {
		b := text[i]
		switch {
		case form && b == ' ':
			out.WriteByte('+')
		case 'a' <= b && b <= 'z', 'A' <= b && b <= 'Z', '0' <= b && b <= '9', strings.IndexByte(safe, b) >= 0:
			out.WriteByte(b)
		default:
			out.WriteByte('%')
			out.WriteByte(upperHex[b>>4])
			out.WriteByte(upperHex[b&15])
		}
	}
	return out.String()
}

var htmlEscaper = strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;", `"`, "&quot;")

func BuildPagePayForm(cfg *AlipayConfig, in PagePayInput) (string, error) {
	if cfg == nil {
		return "", errors.New("支付宝配置为空")
	}
	fields := []parameter{
		{"out_trade_no", in.OutTradeNo},
		{"total_amount", in.TotalAmount},
		{"subject", in.Subject},
		{"product_code", "FAST_INSTANT_TRADE_PAY"},
	}
	if in.Body != "" {
		fields = append(fields, parameter{"body", in.Body})
	}
	if in.PassbackParams != "" {
		fields = append(fields, parameter{"passback_params", urlComponent(in.PassbackParams, false)})
	}
	if in.TimeExpire != "" {
		fields = append(fields, parameter{"time_expire", in.TimeExpire})
	}
	var biz strings.Builder
	biz.WriteByte('{')
	for i, field := range fields {
		if i > 0 {
			biz.WriteByte(',')
		}
		writeJSONString(&biz, field.name)
		biz.WriteByte(':')
		writeJSONString(&biz, field.value)
	}
	biz.WriteByte('}')

	params := gatewayParams(cfg, "alipay.trade.page.pay", biz.String())
	if cfg.NotifyURL != "" {
		params = append(params, parameter{"notify_url", cfg.NotifyURL})
	}
	if cfg.ReturnURL != "" {
		params = append(params, parameter{"return_url", cfg.ReturnURL})
	}
	params, err := appendSignature(params, cfg)
	if err != nil {
		return "", err
	}

	var out strings.Builder
	fmt.Fprintf(&out, "<form id=\"alipay-page-pay\" name=\"punchout_form\" method=\"post\" action=\"%s?charset=utf-8\">\n", htmlEscaper.Replace(cfg.Gateway))
	for _, p := range params {
		fmt.Fprintf(&out, "<input type=\"hidden\" name=\"%s\" value=\"%s\">\n", htmlEscaper.Replace(p.name), htmlEscaper.Replace(p.value))
	}
	out.WriteString(`<input type="submit" value="立即支付" style="display:none">` + "\n</form>\n<script>document.forms[0].submit();</script>")
	return out.String(), nil
}

// CallGateway posts a signed system API request and unwraps its JSON response.
func CallGateway(ctx context.Context, cfg *AlipayConfig, method string, biz map[string]any, timeout time.Duration) (map[string]any, error) {
	if cfg == nil {
		return nil, errors.New("支付宝配置为空")
	}
	var bizJSON strings.Builder
	encoder := json.NewEncoder(&bizJSON)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(biz); err != nil {
		return nil, err
	}
	params, err := appendSignature(gatewayParams(cfg, method, strings.TrimSuffix(bizJSON.String(), "\n")), cfg)
	if err != nil {
		return nil, err
	}

	var form strings.Builder
	for i, p := range params {
		if i > 0 {
			form.WriteByte('&')
		}
		form.WriteString(urlComponent(p.name, true))
		form.WriteByte('=')
		form.WriteString(urlComponent(p.value, true))
	}
	if timeout <= 0 {
		timeout = gatewayTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, cfg.Gateway, strings.NewReader(form.String()))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded;charset=utf-8")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	text, err := io.ReadAll(res.Body)
	if err != nil {
		return nil, err
	}
	text = bytes.TrimPrefix(text, []byte("\ufeff")) // fetch's response.text() strips a UTF-8 BOM.
	var decoded any
	if err := json.Unmarshal(text, &decoded); err != nil {
		return nil, fmt.Errorf("支付宝网关返回非 JSON（HTTP %d）：%s", res.StatusCode, prefixUTF16(string(text), 200))
	}
	payload, ok := decoded.(map[string]any)
	if !ok {
		return nil, fmt.Errorf("支付宝网关返回的 JSON 不是对象（HTTP %d）", res.StatusCode)
	}
	for _, key := range []string{strings.ReplaceAll(method, ".", "_") + "_response", "error_response"} {
		if selected := payload[key]; selected != nil {
			body, ok := selected.(map[string]any)
			if !ok {
				return nil, fmt.Errorf("支付宝网关响应 %s 不是对象", key)
			}
			return body, nil
		}
	}
	return payload, nil
}

func prefixUTF16(s string, units int) string {
	for i, r := range s {
		if units == 0 {
			return s[:i]
		}
		units -= utf16.RuneLen(r)
		if units < 0 {
			return s[:i] + "\ufffd"
		}
	}
	return s
}
