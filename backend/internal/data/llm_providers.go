package data

// LlmProvider 描述一个 OpenAI 兼容厂商及其离线兜底模型。
type LlmProvider struct {
	ID      string   `json:"id"`
	Label   string   `json:"label"`
	BaseURL string   `json:"baseUrl"`
	Models  []string `json:"models"`
	KeyURL  string   `json:"keyUrl,omitempty"`
	Note    string   `json:"note,omitempty"`
}

// CustomProviderID 表示由用户填写 base URL 的自定义厂商。
const CustomProviderID = "custom"

// LlmProviders 是 src/data/llmProviders.ts 的厂商注册表。
var LlmProviders = []LlmProvider{
	{
		ID:      "deepseek",
		Label:   "DeepSeek 官方",
		BaseURL: "https://api.deepseek.com/v1",
		Models:  []string{"deepseek-chat", "deepseek-reasoner"},
		KeyURL:  "https://platform.deepseek.com/api_keys",
	},
	{
		ID:      "moonshot",
		Label:   "Moonshot / Kimi",
		BaseURL: "https://api.moonshot.cn/v1",
		Models:  []string{"kimi-k3", "kimi-k2.6", "kimi-k2.7-code", "kimi-k2.7-code-highspeed"},
		KeyURL:  "https://platform.moonshot.cn/console/api-keys",
		Note:    "推理模型只接受 temperature=1；思考链长，必要时配 DEEPSEEK_REASONING=low",
	},
	{
		ID:      "minimax",
		Label:   "MiniMax",
		BaseURL: "https://api.minimax.chat/v1",
		Models:  []string{"MiniMax-M2.7-highspeed", "MiniMax-M3", "MiniMax-M2.5-highspeed"},
		KeyURL:  "https://platform.minimax.chat/",
		Note:    "思考链直接写在 content 里（<think>…</think>），服务端已过滤；M2 已下线，用 M2.5 以上",
	},
	{
		ID:      "stepfun",
		Label:   "StepFun 阶跃星辰",
		BaseURL: "https://api.stepfun.com/step_plan/v1",
		Models:  []string{"step-5-preview"},
		KeyURL:  "https://platform.stepfun.com/interface-key",
		Note:    "文本走 /step_plan/v1，与语音共用同一把 key",
	},
	{
		ID:      "zhipu",
		Label:   "智谱 GLM",
		BaseURL: "https://open.bigmodel.cn/api/paas/v4",
		Models:  []string{},
		KeyURL:  "https://bigmodel.cn/usercenter/apikeys",
	},
	{
		ID:      "dashscope",
		Label:   "阿里云百炼 / 通义千问",
		BaseURL: "https://dashscope.aliyuncs.com/compatible-mode/v1",
		Models:  []string{},
		KeyURL:  "https://bailian.console.aliyun.com/",
		Note:    "必须走 compatible-mode 兼容层",
	},
	{
		ID:      "volcengine",
		Label:   "火山方舟（豆包）",
		BaseURL: "https://ark.cn-beijing.volces.com/api/v3",
		Models:  []string{},
		KeyURL:  "https://console.volcengine.com/ark",
		Note:    "模型名是控制台创建的推理接入点 ID（ep-…）",
	},
	{
		ID:      "siliconflow",
		Label:   "硅基流动 SiliconFlow",
		BaseURL: "https://api.siliconflow.cn/v1",
		Models:  []string{},
		KeyURL:  "https://cloud.siliconflow.cn/account/ak",
	},
	{
		ID:      "openrouter",
		Label:   "OpenRouter",
		BaseURL: "https://openrouter.ai/api/v1",
		Models:  []string{},
		KeyURL:  "https://openrouter.ai/keys",
		Note:    "模型名带厂商前缀（vendor/model）",
	},
	{
		ID:      "openai",
		Label:   "OpenAI",
		BaseURL: "https://api.openai.com/v1",
		Models:  []string{},
		KeyURL:  "https://platform.openai.com/api-keys",
	},
	{
		ID:      CustomProviderID,
		Label:   "自定义 / 其它 OpenAI 兼容端点",
		BaseURL: "",
		Models:  []string{},
		Note:    "填到 /v1 的 base URL，必须支持 GET /models 才能导入",
	},
}
