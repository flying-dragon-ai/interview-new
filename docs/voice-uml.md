# 群面语音链路 UML（历史 Node 实现）

> 历史记录：`server/realtime-proxy.ts` 已删除；Realtime WSS 代理现由 `backend/internal/realtime` 实现，前端契约不变。

> 依据代码：`src/services/realtimeClient.ts` · `src/services/realtimeVoiceRouter.ts` · `src/services/voiceLanes.ts` ·
> `src/services/realtimePlayback.ts` · `src/services/voiceBinding.ts` · `src/services/voiceService.ts` ·
> `src/session/sessionController.ts` · `src/session/voiceRoster.ts` · `server/realtime-proxy.ts` ·
> `api/realtime-token.ts` · `api/tts.ts` · `api/asr.ts` · `api/_lib/stepfun.ts`
>
> 图用 Mermaid，GitHub / VS Code / Typora 直接渲染。

---

## 0. 结构一句话

**1 条耳会话（只听）+ N 条嘴会话（按音色去重，只说）+ 本地播放队列。**
耳建连失败 → 整场退回按键说话 + TTS；某一把嘴失败 → 只有那把音色的台词降级 TTS。

---

## 1. 组件图

```mermaid
graph TB
  subgraph Browser["浏览器（React 19）"]
    UI["InterviewRoom / RoomStage"]
    SC["SessionController<br/>src/session/sessionController.ts"]
    RVR["RealtimeVoiceRouter<br/>1 耳 + 嘴池"]
    EAR["RealtimeClient<br/>channel='ear'"]
    POOL["VoiceLanePool<br/>按 realtime voice id 去重"]
    M1["RealtimeClient<br/>channel='mouth' voice=A"]
    M2["RealtimeClient<br/>channel='mouth' voice=B"]
    PB["RealtimePlayback<br/>AudioContext 队列 24kHz"]
    VS["VoiceService<br/>降级链路"]
    MIC["麦克风<br/>AudioWorklet → pcm16 24kHz"]
    SPK["扬声器"]
  end

  subgraph Server["服务端（Vercel / Node）"]
    TOK["POST /api/realtime-token<br/>HMAC 短效凭证 15min"]
    WSP["WS /api/realtime<br/>server/realtime-proxy.ts"]
    TTS["POST /api/tts<br/>SSE 透传"]
    ASR["POST /api/asr<br/>SSE 透传"]
  end

  subgraph Upstream["StepFun"]
    RT["wss://api.stepfun.com/v1/realtime<br/>stepaudio-3-realtime-preview"]
    T2["/v1/audio/speech<br/>stepaudio-3-tts"]
    A2["/v1/audio/asr/sse<br/>stepaudio-3-asr-max"]
  end

  UI --> SC
  SC --> RVR
  SC --> VS
  RVR --> EAR
  RVR --> POOL
  POOL --> M1
  POOL --> M2
  EAR --> MIC
  M1 --> PB
  M2 --> PB
  PB --> SPK
  EAR -. 转写 / VAD .-> SC
  M1 -. 播放态 .-> RVR
  M2 -. 播放态 .-> RVR

  EAR -->|"wss + token"| WSP
  M1 -->|"wss + token"| WSP
  M2 -->|"wss + token"| WSP
  SC -->|"POST 取 token"| TOK
  WSP -->|"Bearer STEPFUN_API_KEY"| RT
  VS -->|"降级 TTS"| TTS
  VS -->|"降级 ASR"| ASR
  TTS --> T2
  ASR --> A2
```

---

## 2. 类图

```mermaid
classDiagram
  class SessionController {
    -router: RealtimeVoiceRouter
    -realtime: RealtimeClient
    -voice: VoiceService
    -realtimeTried: bool
    -realtimeGeneration: number
    -realtimeSpeakingCharId: string
    -turnEpoch: number
    +initRealtime()
    +isRealtimeActive() bool
    +isRealtimeVoiceActive() bool
    +onUserVadStart()
    +onUserVadStop()
    +startUserAsr(onPartial, onFinal)
    +stopUserAsr() string
    +getRealtimePlaybackAnalyser() AnalyserNode
    -connectRouter(generation)
    -attachRouter(router, generation)
    -failRealtime(generation, err)
    -handleEarClosed(generation)
    -onMouthPlayback(roleId, speaking)
    -armPlaybackFallback(charId, text)
    -stopRealtimeSpeech()
  }

  class RealtimeVoiceRouter {
    +ear: RealtimeClient
    -pool: VoiceLanePool
    -roleToVoice: Map
    -roleNames: Map
    -activeRoleId: string
    -armed: bool
    +connect(opts)$ RealtimeVoiceRouter
    +start()
    +speak(roleId, text, instruction) bool
    +isAIPlaying() bool
    +disarm(roleId)
    +stopAll()
    +voiceForRole(roleId) string
    +mouthCount: number
    +getPlaybackAnalyser() AnalyserNode
    +dispose()
    -openMouths()
    -onLanePlayback(voiceId, speaking)
    -failLane(voiceId)
  }

  class VoiceLanePool {
    -lanes: Map
    -activeVoiceId: string
    +create(opts)$ VoiceLanePool
    +start()
    +speak(voiceId, text, opts) bool
    +cancelAll()
    +releasePending(voiceId)
    +isPlaying() bool
    +drop(voiceId)
    +dispose()
    -open(voices)
    -laneEvents(voiceId) RealtimeEvents
    -flush(voiceId)
    -emit(lane, text, opts)
  }

  class RealtimeClient {
    -ws: WsLike
    -mic: MicHandle
    -playback: RealtimePlayback
    -channel: RealtimeChannel
    -state: RealtimeState
    -muted: bool
    -reconnectAttempt: number
    -vadConfirmTimer: timer
    +create(opts)$ RealtimeClient
    +start()
    +stop()
    +dispose()
    +setMuted(muted)
    +setLocalBargeHandler(fn)
    +speak(text, delivery)
    +isAIPlaying() bool
    +stopAISpeech()
    +getPlaybackAnalyser() AnalyserNode
    -connect()
    -handleMessage(data)
    -handleVadStart()
    -handleVadStop()
    -startMic()
    -sendJson(obj)
  }

  class RealtimePlayback {
    -ctx: AudioContext
    -queue: AudioBufferSourceNode
    -nextStartTime: number
    -playing: bool
    +enqueue(base64)
    +stop()
    +setOnDrain(cb)
    +getPlaybackAnalyser() AnalyserNode
    +dispose()
  }

  class VoiceService {
    -inputMode: InputMode
    -outputMode: OutputMode
    -recognition: any
    -mediaRecorder: MediaRecorder
    -audioQueue: AudioBufferSourceNode
    +init() VoiceCapabilities
    +startAsr(onPartial, onFinal)
    +stopAsr() string
    +speak(text, opts)
    +bargeIn()
    +onSpeakingChange(cb)
    +getPlaybackAnalyser() AnalyserNode
    +dispose()
  }

  class VoiceBinding {
    <<interface>>
    +voiceId: string
    +realtimeVoiceId: string
    +cloned: bool
    +source: string
  }

  SessionController "1" --> "1" RealtimeVoiceRouter : 主链路
  SessionController "1" --> "1" VoiceService : 降级链路
  RealtimeVoiceRouter "1" o-- "1" RealtimeClient : ear
  RealtimeVoiceRouter "1" o-- "0..1" VoiceLanePool : mouth 池
  VoiceLanePool "1" o-- "1..n" RealtimeClient : 每音色一条
  RealtimeClient "1" *-- "1" RealtimePlayback
  RealtimeVoiceRouter ..> VoiceBinding : resolveVoiceBinding()
```

---

## 3. 通道矩阵

| 维度 | `ear`（耳） | `mouth`（嘴） | `duplex`（旧单连接） |
|---|---|---|---|
| 开麦克风 | 是，`input_audio_buffer.append` | 否 | 是 |
| `turn_detection` | `server_vad`（prefix 500ms / silence 100ms / threshold 2500） | 关闭 | `server_vad` |
| `response.audio.delta` | **丢弃**（防双声道齐播） | 入播放队列 | 入播放队列 |
| 转写 | `conversation.item.input_audio_transcription.completed` → `onUserTranscript` | 无 | 有 |
| 抑制模型自答 | `speech_stopped` 与 `response.created` 各发一次 `response.cancel` | 不适用 | 不适用 |
| 人设 | `DEFAULT_EAR_INSTRUCTIONS`（只做听写） | `DEFAULT_BROADCAST_INSTRUCTIONS`（只念【台词播报】） | 同嘴 |
| 数量 | 1 | 按 `realtime_voice_id` 去重，LGD ≤ 4 | 0（当前群面不用） |

**并发账**：StepFun 上限 5 路 = 1 耳 + 4 嘴。LGD 出声角色是 3 位候选人 + 主持（`collectVoiceSpeakers` 把 `HOST_CARD` 加进去），音色去重后正好 ≤ 4 条嘴。

---

## 4. 时序图

### 4.1 建连与预热

```mermaid
sequenceDiagram
  autonumber
  participant SC as SessionController
  participant R as RealtimeVoiceRouter
  participant C as RealtimeClient
  participant T as /api/realtime-token
  participant P as VoiceLanePool
  participant W as /api/realtime (WS)

  SC->>SC: initRealtime()（realtimeTried 置位，generation 快照）
  SC->>R: connect({speakers, createClient, earEvents})
  R->>C: createClient({channel:'ear', events})
  C->>T: POST /api/realtime-token
  alt 未配置 STEPFUN_API_KEY
    T-->>C: 503 {fallback:'push-to-talk'}
    C-->>R: throw RealtimeUnavailableError
    R-->>SC: throw
    SC->>SC: realtimeStatus='fallback'（整场按键说话）
  else 正常
    T-->>C: {token, endpoint, model}
    C->>W: new WebSocket(wss://host/api/realtime?token=…)
    W->>W: verifyToken(HMAC+过期) → 401 或放行
    W->>W: UpstreamWebSocket(StepFun, Bearer key)
    C->>W: session.update{modalities, instructions, pcm16, server_vad}
    C->>C: startMic()（AudioWorklet → 24k pcm16）
    R->>R: ear.setLocalBargeHandler(() => stopAll())
    R->>P: openMouths()（并行预热，失败只记 warn）
    P->>C: createClient({channel:'mouth', voice}) × N
    R-->>SC: router
    SC->>R: start()（ear.start + pool.start）
    SC->>SC: realtimeStatus='active'
  end
```

### 4.2 一句台词播报

```mermaid
sequenceDiagram
  autonumber
  participant SC as SessionController
  participant R as RealtimeVoiceRouter
  participant P as VoiceLanePool
  participant L as RealtimeClient(mouth)
  participant PB as RealtimePlayback
  participant SF as StepFun Realtime

  SC->>R: speak(roleId, content, stepfun_tts_instruction)
  R->>R: roleToVoice.get(roleId) → voiceId
  R->>P: speak(voiceId, line, {speakerName, instruction})
  P->>P: 其它分路 pending=null + stopAISpeech()（同一时刻只一个人说）
  alt lane.state === 'open'
    P->>L: speak(buildLaneScript(...), 'verbatim')
    L->>SF: conversation.item.create(input_text)
    L->>SF: response.create
  else 尚未 open
    P->>P: lane.pending = {text, opts}（onOpen 时 flush）
  end
  R->>R: activeRoleId=roleId, armed=true
  R-->>SC: true → markRealtimeSpeaking + armPlaybackFallback
  SF-->>L: response.audio.delta（base64 pcm16 24k）
  L->>PB: enqueue(delta)
  L-->>R: onPlaybackChange(true)
  R-->>SC: onMouthPlayback(roleId, true)
  SF-->>L: response.done
  PB-->>L: onDrain
  L-->>R: onPlaybackChange(false)
  R-->>SC: onMouthPlayback(roleId, false) → closeSpeakWindowIfOwner
```

### 4.3 用户打断（barge-in）

```mermaid
sequenceDiagram
  autonumber
  participant MIC as 麦克风
  participant E as RealtimeClient(ear)
  participant SF as StepFun
  participant R as RealtimeVoiceRouter
  participant P as VoiceLanePool
  participant SC as SessionController

  MIC->>E: input_audio_buffer.append
  E->>SF: append
  SF-->>E: input_audio_buffer.speech_started
  E->>SF: response.cancel
  E->>R: localBargeHandler() → stopAll()
  R->>P: cancelAll()（各嘴 response.cancel + 清 pending）
  E->>E: playback.stop()（本地队列清空）
  Note over E: 400ms 确认窗（confirmWindowMs）
  alt 窗内 speech_stopped（假开口）
    E->>E: clearVadConfirm()，不上报
  else 确认是真开口
    E-->>SC: onVadStart()
    SC->>SC: turnEpoch++ / 清 scheduled / userSpeaking=true
    SC->>R: stopRealtimeSpeech()（幂等）
    SC->>SC: recordUserBargeIn(interruptedCharId)
  end
  SF-->>E: input_audio_buffer.speech_stopped
  E->>SF: response.cancel（掐掉句尾自动回复）
  E-->>SC: onVadStop()
  SF-->>E: conversation.item.input_audio_transcription.completed
  E-->>SC: onUserTranscript(final) → sendUserSpeech()
```

### 4.4 降级链

```mermaid
sequenceDiagram
  autonumber
  participant SC as SessionController
  participant R as RealtimeVoiceRouter
  participant V as VoiceService
  participant API as /api/tts 或 /api/asr
  participant SF as StepFun

  alt 耳建连失败（token 503 / WS 不可达 / 重连耗尽）
    R-->>SC: throw
    SC->>SC: realtimeStatus='fallback'
    SC->>V: startAsr()（MediaRecorder → POST /api/asr）
    API->>SF: /v1/audio/asr/sse
    SF-->>API: transcript.text.delta / done
    API-->>V: SSE
    SC->>V: speak(text, {voiceId, rate, instruction})
    V->>API: POST /api/tts
    API->>SF: /v1/audio/speech（stream_format=sse, pcm 24k）
    SF-->>API: speech.audio.delta
    API-->>V: SSE delta
    V->>V: enqueuePcm16 → AudioBuffer 队列
  else 耳正常、某把嘴失败（LANE_UNAVAILABLE / 音色被拒 / 断线）
    SC->>R: speak(roleId, …)
    R-->>SC: false
    SC->>V: playWithFallbackTts(card, spoken)（只降这一句）
  end
```

---

## 5. RealtimeClient 状态机

```mermaid
stateDiagram-v2
  [*] --> idle
  idle --> connecting: start()
  connecting --> open: ws.onopen + session.update
  connecting --> connecting: 首连失败 → initialRetryDelaysMs(400/1000/2000)，首败即切备用端口
  connecting --> error: 重试耗尽仍不可达 → REALTIME_RECONNECT_FAILED
  open --> connecting: onclose（非主动）→ 退避 500 / 1000 / 2000
  open --> closed: stop() / dispose()
  connecting --> closed: stop() / dispose()
  error --> [*]: onClose → 上层 fallback
  closed --> [*]
```

---

## 6. 音色解析（`resolveVoiceBinding`）

```mermaid
flowchart LR
  A["角色卡 voice"] --> B{"realtime_voice_id 显式?"}
  B -->|是| C["source=explicit<br/>cloned = 不在系统音色表"]
  B -->|否| D{"voice_id 在 REALTIME_SYSTEM_VOICES?"}
  D -->|是| E["source=system<br/>cloned=false"]
  D -->|否| F{"命中 LEGACY_TTS_TO_REALTIME?"}
  F -->|是| G["source=legacy-map<br/>cloned=false"]
  F -->|否| H["source=clone<br/>cloned=true"]
```

系统音色表 22 个（`boyinnansheng` / `cixingnansheng` / `linjiajiejie` / `shenchennanyin` …）。
主持卡用 `linjiajiejie`，刻意避开候选人那 5 个 `voice_id`，保证主持独占一条嘴分路。

---

## 7. 关键常量

| 常量 | 值 | 位置 |
|---|---|---|
| 输入采样率 | 24000 Hz pcm16 | `REALTIME_INPUT_SAMPLE_RATE` |
| 输出采样率 | 24000 Hz pcm16 | `REALTIME_OUTPUT_SAMPLE_RATE` |
| VAD 确认窗 | 400 ms | `confirmWindowMs` |
| 打断冷却 | 800 ms | `cooldownMs` |
| 重连退避 | 500 / 1000 / 2000 ms | `reconnectDelaysMs` |
| 首连重试 | 400 / 1000 / 2000 ms（首败切备用端口） | `initialRetryDelaysMs` |
| 凭证有效期 | 15 min（HMAC 签名） | `api/_lib/stepfun.ts` |
| StepFun 并发上限 | 5 路（1 耳 + 4 嘴） | `server/realtime-proxy.ts` 注释 |
| TTS 单句上限 | 1000 字 | `api/tts.ts` |
| ASR 音频上限 | ≈10 MB base64 | `api/asr.ts` |

---

## 8. 设计约束（读代码时容易踩的点）

1. **耳会话必须丢弃 `response.audio.delta`**，否则模型会用默认音色把用户的话答回去，和嘴会话双声道齐播。
2. **嘴会话关 VAD、不开麦**：`channel === 'mouth'` 时既不发 `turn_detection` 也不 `startMic()`，避免空转推理。
3. **`speech_stopped` 与 `response.created` 各 cancel 一次**：前者当下响应往往还没创建，只发一次会漏。
4. **`armed` 标志**：`speak()` 已提交但首包音频未到时也算「在播」，否则调度器会立刻叠下一位角色。
5. **`armPlaybackFallback`**：按文本估算时长兜底清 `speakingCharId`，防止上游不回 `response.done` 时房间永久卡在「某人正在说」。
6. **非致命错误不摘分路**：`isFatalLaneError` 之外的错误交给客户端自身重连，摘掉等于该角色中途换人说话。
7. **上游 close code 要消毒**：`sanitizeCloseFrame` 处理 1006 等保留值，原样转发会抛 TypeError 杀死进程。
8. **升级失败要关上游**：`socket.once('close')` 里 `abortUpstream()`，否则每漏一个就永久占一个并发槽。
