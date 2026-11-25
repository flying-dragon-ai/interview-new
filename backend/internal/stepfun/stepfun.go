// Package stepfun 签发/校验 StepFun 短时连接凭证（HMAC-SHA256 + base64url）。
// 前端永不持 key（C9）；凭证 15 分钟短效。
package stepfun

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

const TokenTTLSeconds = 15 * 60

// Config 是 StepFun 接入规格（附录 G）。
var Config = struct {
	TTS struct {
		Endpoint       string
		Model          string
		FallbackModels []string
	}
	ASR struct {
		Endpoint string
		Model    string
	}
	Realtime struct {
		Endpoint string
		Model    string
	}
}{
	TTS: struct {
		Endpoint       string
		Model          string
		FallbackModels []string
	}{
		Endpoint:       "wss://api.stepfun.com/v1/realtime/audio",
		Model:          "stepaudio-3-tts",
		FallbackModels: []string{"step-tts-mini", "step-audio-2"},
	},
	ASR: struct {
		Endpoint string
		Model    string
	}{
		Endpoint: "https://api.stepfun.com/v1/audio/asr/sse",
		Model:    "stepaudio-3-asr-max",
	},
	Realtime: struct {
		Endpoint string
		Model    string
	}{
		Endpoint: "wss://api.stepfun.com/v1/realtime",
		Model:    "stepaudio-3-realtime-preview",
	},
}

// IssuedToken 与 TS IssuedToken JSON 对齐。
type IssuedToken struct {
	Token     string `json:"token"`
	ExpiresIn int64  `json:"expires_in"`
	ExpiresAt int64  `json:"expires_at"`
}

func sign(payload, secret string) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(payload))
	return base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

// IssueToken 签发短时凭证。secret 为 STEPFUN_API_KEY（trim 后）。
func IssueToken(secret, scope string, extra map[string]string) (IssuedToken, error) {
	secret = strings.TrimSpace(secret)
	if secret == "" {
		return IssuedToken{}, fmt.Errorf("STEPFUN_API_KEY 未配置（服务端环境变量）")
	}
	now := time.Now().Unix()
	body := map[string]any{"scope": scope, "iat": now, "exp": now + TokenTTLSeconds}
	for k, v := range extra {
		body[k] = v
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return IssuedToken{}, err
	}
	encoded := base64.RawURLEncoding.EncodeToString(raw)
	return IssuedToken{
		Token:     encoded + "." + sign(encoded, secret),
		ExpiresIn: TokenTTLSeconds,
		ExpiresAt: now + TokenTTLSeconds,
	}, nil
}

// VerifyToken 校验凭证（常数时间比较 + 过期检查）。
func VerifyToken(secret, token string) (bool, map[string]any) {
	secret = strings.TrimSpace(secret)
	if secret == "" || token == "" {
		return false, nil
	}
	parts := strings.SplitN(token, ".", 2)
	if len(parts) != 2 || parts[0] == "" || parts[1] == "" {
		return false, nil
	}
	expected := sign(parts[0], secret)
	if subtle.ConstantTimeCompare([]byte(expected), []byte(parts[1])) != 1 {
		return false, nil
	}
	raw, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil {
		return false, nil
	}
	var payload map[string]any
	if err := json.Unmarshal(raw, &payload); err != nil {
		return false, nil
	}
	if exp, ok := payload["exp"].(float64); ok && int64(exp) < time.Now().Unix() {
		return false, nil
	}
	return true, payload
}

// RealtimeTarget 运行时解析实时模型/端点（env 覆盖优先）。
func RealtimeTarget(getenv func(string) string) (endpoint, model string) {
	endpoint = strings.TrimSpace(getenv("STEPFUN_REALTIME_ENDPOINT"))
	if endpoint == "" {
		endpoint = Config.Realtime.Endpoint
	}
	model = strings.TrimSpace(getenv("STEPFUN_REALTIME_MODEL"))
	if model == "" {
		model = Config.Realtime.Model
	}
	return endpoint, model
}
