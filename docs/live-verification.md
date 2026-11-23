# 真 key 实测记录（2026-11）

> 目的：把「离线可证」和「必须真 key 才能证」分开。所有密钥只写在 `.env.local`
> （gitignored，0600），不进仓库、不进日志、不进前端 bundle。
>
> 环境：node v24.21.0 · `vite --port 3111`（dev 中间件加载 `.env.local`）

## 1. 文本模型：MiniMax（`https://api.minimax.chat/v1`）

| 探测 | 结果 |
|---|---|
| `GET /v1/models` | **200**，9 个模型：M3.1-Flash / M3 / M2.7 / M2.7-highspeed / M2.5 / M2.5-highspeed / M2.1 / M2.1-highspeed / M2 |
| `POST /v1/chat/completions`（M2.7-highspeed） | **200**，1.5s，`finish_reason=length`，64 token 里 63 个是 `reasoning_tokens` |
| `POST /v1/chat/completions`（M3） | **200**，1.2s，同样吃推理 token |
| `POST /v1/chat/completions`（M2） | **404** `not_found_error: The model "MiniMax-M2" is no longer available (2069)` |
| 应用 `/api/llm` `action=topic`（非流式） | **200**，13.2s，返回完整商业案例题面，**无 `<think>`** |
| 应用 `/api/llm` `action=reply`（流式） | **200**，2.1s，7 个 delta，**无 `<think>`**，中文台词自然 |
| 应用 `/api/settings?action=list-models` | **200**，54ms，`keySource=env`，9 个模型 |

### 发现的两个真问题

1. **内联推理块污染正文**。MiniMax M2.7/M3 把思考链直接写在 `content` 里：

   ```
   <think>We need output JSON one line Chinese <=100…</think>

   {"content":"先定义 all-in…","emotion":"neutral"}
   ```

   不过滤时：流式 reply 会把英文推理当角色台词逐字推给前端；topic 会被
   `cleanTopicText` 拼成 `think…/think` 混进题目；feedback/analyze 的 JSON 可能从
   思考链里的 `{` 开始截取。

   **修复**：`api/_lib/thinkFilter.ts`（一次性 `stripThinkBlocks` + 流式
   `createThinkStreamFilter`，扛得住标签被切在 chunk 之间），接在
   `api/_lib/llm.ts` 的两条出口上。回归 `tests/think-filter.test.ts`（10 条）+
   验收断言 `no_inline_reasoning`。修复后实测两条路径都干净。

2. **`/models` 会列出已下线的模型**。`MiniMax-M2` 在列表里，但 chat 直接 404。
   **修复**：厂商表的离线兜底只放 M2.5+，不把 M2 当默认候选。

## 2. 实时语音：StepFun

| 探测 | 结果 |
|---|---|
| `POST /api/realtime-token` | **200**，`model=stepaudio-3-realtime-preview`，`ws=proxy`，凭证 15min |
| `WS /api/realtime?token=…`（经我们的代理） | 代理建连上游 → 上游握手 **HTTP 402** → 代理按设计 `client.close(1011, 'upstream http 402')` |
| 直连 `wss://api.stepfun.com/v1/realtime?model=…`（带 key） | 同样 **402**，body：`{"error":{"message":"You exceeded your current quota, please check your plan and billing details","type":"quota_exceeded"}}` |
| `POST /step_plan/v1/chat/completions`（`step-3.5-flash`） | **200**，说明 key 有效、文本额度正常 |

### 结论

- **代码路径通到了厂商的额度墙**：凭证签发 → 同源 WS → 服务端代理持 key 建连上游 →
  上游拒绝 → 代理把失败如实映射给浏览器。这一段以前只有 mock 测试，现在是真链路。
- **`quota_exceeded` 是账号侧**（实时语音模型没有额度/未开通），不是代码问题。
  同一把 key 的文本模型可用，说明 key 本身没问题。
- 因此下面这些**仍然只能等额度**：
  - `session.update` 是否被接受（`session.updated` 回显）；
  - `conversation.item.input_audio_transcription.completed` 是否需要显式开
    `input_audio_transcription`（`docs/voice-realtime-diagnosis.md` §2 的开放问题）；
  - `response.audio.delta` 的真实采样率（`REALTIME_OUTPUT_SAMPLE_RATE` 目前按 24k 猜）；
  - 回声消除在真机（外放 / iOS / 蓝牙）上的表现。

## 3. 复现方式

```bash
# .env.local（不要提交）
STEPFUN_API_KEY=…
LLM_PROVIDER=minimax
DEEPSEEK_API_KEY=…
DEEPSEEK_BASE_URL=https://api.minimax.chat/v1
DEEPSEEK_MODEL=MiniMax-M2.7-highspeed

node_modules/.bin/vite --port 3111
# 文本：POST /api/llm {action:'topic', payload:{company,jobTitle}}
# 模型：POST /api/settings?action=list-models {provider:'minimax'}
# 实时：POST /api/realtime-token → ws://127.0.0.1:3111/api/realtime?token=…
```
