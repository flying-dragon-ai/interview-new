# 真 key 实测记录（2026-11）

> **2026-12 更新（逐模型实测）**：账号当前只有 `step-audio-2-mini`（实时语音）和 `step-gui`（GUI agent）
> 有额度，其余 35 个模型全部 `402 quota_exceeded` —— 包括 `stepaudio-2.5-asr` / `stepaudio-2.5-tts` /
> `stepaudio-2.5-realtime` 和所有文本模型。代码默认值因此是：Realtime = `step-audio-2-mini`，
> ASR / TTS 保留 2.5（额度恢复后直接生效，未恢复时前端降级 Web Speech）。
> `step-audio-2-mini` 只接受 4 个音色：`qingchunshaonv` / `wenrounansheng` / `livelybreezy-female` /
> `elegantgentle-female`；并发上限 6 条连接。下面基于 `step-audio-2-mini` 与 `stepaudio-3-*`
> 的历史结论保留原样不改写。

> 历史记录：文中 `api/_lib` 等 Node/TS 实现与对应测试已随旧后端删除；现行后端为 `backend/`（Go），前端契约不变。

> 目的：把「离线可证」和「必须真 key 才能证」分开。所有密钥只写在 `.env.local`
> （gitignored，0600），不进仓库、不进日志、不进前端 bundle。
>
> 环境：node v24.21.0 · `vite --port 3111`（dev 中间件加载 `.env.local`）
>
> 用的是**两把** StepFun key：第一把实时全线 `402 quota_exceeded`；第二把只有
> `step-audio-2-mini` 有实时额度（其余模型仍 402 / 404）。所以下面的实时结论全部基于
> `step-audio-2-mini`，用 `STEPFUN_REALTIME_MODEL` 切换。

## 1. 文本模型：MiniMax（`https://api.minimax.chat/v1`）

| 探测 | 结果 |
|---|---|
| `GET /v1/models` | **200**，9 个模型：M3.1-Flash / M3 / M2.7 / M2.7-highspeed / M2.5 / M2.5-highspeed / M2.1 / M2.1-highspeed / M2 |
| `POST /v1/chat/completions`（M2.7-highspeed） | **200**，1.5s，64 token 里 63 个是 `reasoning_tokens` |
| `POST /v1/chat/completions`（M2） | **404** `not_found_error: no longer available (2069)` |
| 应用 `/api/llm` `action=topic` | **200**，13.2s，完整商业案例题面，无 `<think>` |
| 应用 `/api/llm` `action=reply`（流式） | **200**，2.1s，7 个 delta，无 `<think>` |
| 应用 `/api/settings?action=list-models` | **200**，54ms，`keySource=env`，9 个模型 |

### 发现的两个真问题

1. **内联推理块污染正文**。MiniMax M2.7/M3 把思考链写在 `content` 里
   （`<think>…</think>` 后才是 JSON）。不过滤时流式 reply 会把英文推理当台词逐字推给前端；
   topic 会被 `cleanTopicText` 拼成 `think…/think`。
   **修复**：`api/_lib/thinkFilter.ts`（一次性 + 流式，扛得住标签跨 chunk），
   接在 `api/_lib/llm.ts` 两条出口；`tests/think-filter.test.ts`（10 条）。
2. **`/models` 会列出已下线的模型**。`MiniMax-M2` 在列表里但 chat 404。
   **修复**：厂商表兜底候选只放 M2.5+。

## 2. 实时语音：StepFun

### 2.1 额度矩阵（同一把 key 逐模型握手）

| 模型 | 结果 |
|---|---|
| `step-audio-2-mini` | **OPEN** ✅ |
| `stepaudio-3-realtime-preview` / `stepaudio-2.5-realtime` / `stepaudio-2.5-chat` / `step-audio-2` / `step-1o-audio` | `402 quota_exceeded` |
| `stepaudio-3-chat-preview` | `404 does not exist or you do not have access` |
| `POST /v1/audio/speech`（TTS，`step-tts-mini`） | `402 quota_exceeded` |

同一把 key 的 `POST /step_plan/v1/chat/completions`（`step-3.5-flash`）**200** —— key 有效，
是**按模型开通**的额度差异，不是代码问题。

### 2.2 完整会话（经我们的 `/api/realtime` 代理）

```
POST /api/realtime-token            → 200, model=step-audio-2-mini, ws=proxy
WS /api/realtime?token=…            → WS_OPEN（代理持 key 连上游）
session.update（voice+server_vad）   → session.created → session.updated
conversation.item.create + response.create
                                    → conversation.item.created
                                    → response.created
                                    → response.audio.delta ×5（163,200 B）
                                    → response.audio_transcript.delta ×12
                                    → response.audio_transcript.done
                                    → response.done
```

- `163,200 B / 2 = 81,600 samples`，按 24k 单声道 ≈ **3.4s**，与台词长度吻合 →
  `REALTIME_OUTPUT_SAMPLE_RATE = 24000` 正确（文档的播放示例也写死 24000 单声道）。
- `session.update` 的字段（`modalities` / `instructions` / `voice` / `input_audio_format` /
  `output_audio_format` / `turn_detection`）与官方 API 参考逐字一致，全部被接受。

### 2.3 输入侧：24k + 自动转写（2026-12 复核）

官方 Realtime cookbook 明确输入/输出都用 **24kHz 单声道 PCM16**。用 `/api/tts` 生成一段
3.76s 的 24k PCM，按 100ms 一帧实时喂给耳会话：

```
input_audio_buffer.append ×24k（3.76s 语音）+ 1s 尾静音
  → input_audio_buffer.speech_started
  → conversation.item.input_audio_transcription.delta ×N
  → input_audio_buffer.speech_stopped
  → input_audio_buffer.committed
  → conversation.item.input_audio_transcription.completed
     transcript = "实时语音输入测试，请转写这句话。"
```

- **24k 输入正确**：转写与喂进去的语音逐字一致。
- **16k 输入已不可用**：同一段音频按 16k 送入只收到 `transcription.delta` 后超时，
  因此 `REALTIME_INPUT_SAMPLE_RATE` 固定 24000；旧版 16k 结论作废。
- **转写是自动的**：`session.update` 里没有任何 `input_audio_transcription` 字段
  （官方 schema 里也没有），事件照发 —— 之前报告里的开放问题**关闭**。
- 耳会话也会 `response.audio.delta`（模型想回答用户）→ 证实客户端在
  `speech_started` / `response.created` 发 `response.cancel` 是必需的。

### 2.4 VAD 阈值：2500 会吃掉开口前 2.5 秒

同一段 4.6s 语音，只改 `energy_awakeness_threshold`：

| 阈值 | 转写结果 |
|---|---|
| 2500（上游默认） | `"我们今天讨论一下产品增长。"` ← 前 2.5 秒没了 |
| **1200** | `"你好，我是本场面试官。我们今天讨论一下产品增长。"` ← 完整 |

**修复**：`RealtimeClient` 默认改成 `DEFAULT_VAD_THRESHOLD = 1200`，可用
`vadThreshold` 覆盖。面试场景第一句话就是观点，被吞掉等于没听见。
噪声环境误触发还有 400ms 确认窗 + 800ms 冷却兜底。

### 2.5 并发上限：5（第 6 条 429）

6 条连接同时握手：前 5 条 `session.updated`，第 6 条 `close 1011 upstream http 429`。
与代理注释里的「1 耳 + 4 嘴」假设一致（LGD 恰好 4 嘴 + 1 耳 = 5，没有余量）。

**修复**：`VoiceLanePool` 收到 429 时延迟 1.5s **重开一次**，不把这条音色整场摘掉
（否则该角色整场退回 TTS，听起来像中途换了个人）。

### 2.6 其他协议事实（来自官方文档，已对照代码）

| 事实 | 代码现状 |
|---|---|
| 输出 pcm16 **单声道 24000Hz** | `REALTIME_OUTPUT_SAMPLE_RATE = 24000` ✅ |
| 输入/输出格式字段只有 `pcm16` | ✅ |
| 没有 `input_audio_transcription` 配置项，转写自动触发 | ✅ 无需改动 |
| `server_vad` 开启时**禁止**手动 `input_audio_buffer.commit`（实测报 `commit when server vad`） | 客户端只 append，不 commit ✅ |
| 音色按模型：`step-audio-2-mini` 只支持 `qingchunshaonv` / `wenrounansheng`，且要在 instructions 末尾写「请使用默认男声/女声与用户交流」 | `REALTIME_SYSTEM_VOICES`（22 个中文音色）只对 `stepaudio-3-realtime-preview` 成立；换小模型要换音色 |
| 生成过音频后 `voice` 不可再改 | 每把音色一条连接（`VoiceLanePool`）✅ |

## 3. 本轮修复

| 文件 | 改动 |
|---|---|
| `api/_lib/thinkFilter.ts` | **新增**：内联推理块过滤（一次性 + 流式） |
| `api/_lib/llm.ts` | 两条出口都过滤 `<think>` |
| `api/_lib/stepfun.ts` | 新增 `realtimeTarget()`（延迟求值，支持 `STEPFUN_REALTIME_MODEL` / `_ENDPOINT`） |
| `src/services/realtimeClient.ts` | VAD 阈值默认 1200；`vadThreshold` 可覆盖；关闭原因带进 `onError` |
| `src/services/voiceLanes.ts` | 429 → 1.5s 后重开一次 |
| `src/data/llmProviders.ts` | 新增 MiniMax（`api.minimax.chat/v1`，兜底 M2.5+） |
| `tests/think-filter.test.ts` | **新增** 10 条 |
| `tests/realtime-diagnosis.test.ts` | +4 条（模型切换 / 429 重开 / VAD 阈值 / 关闭原因） |

## 4. 复现方式

```bash
# .env.local（不要提交）
STEPFUN_API_KEY=…                       # 需要有实时额度的 key
STEPFUN_REALTIME_MODEL=step-audio-2-mini
LLM_PROVIDER=minimax
DEEPSEEK_API_KEY=…
DEEPSEEK_BASE_URL=https://api.minimax.chat/v1
DEEPSEEK_MODEL=MiniMax-M2.7-highspeed

node_modules/.bin/vite --port 3111
# 文本：POST /api/llm {action:'topic', payload:{company,jobTitle}}
# 模型：POST /api/settings?action=list-models {provider:'minimax'}
# 实时：POST /api/realtime-token → ws://127.0.0.1:3111/api/realtime?token=…
```
