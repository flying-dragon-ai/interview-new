# 实时语音对话模块排查报告

> 结论先行：实时语音（StepFun Realtime 全双工）**不是一处坏掉，而是四处**——两处让它
> 根本进不去，两处让它在失败后不肯承认。全部已在本次改动里修掉，并留了离线回归。
>
> 排查对象：`src/services/realtimeClient.ts` · `src/services/realtimeVoiceRouter.ts` ·
> `src/services/voiceLanes.ts` · `server/realtime-proxy.ts` · `api/realtime-token.ts` ·
> `src/session/sessionController.ts` · `src/engine/deviceCheck.ts` · `src/engine/inputMode.ts` ·
> `src/components/RoomStage.tsx`

## 0. 链路事实（先说清楚它本来该怎么跑）

```
设备检测（components/DeviceCheck.tsx）
  → resolveDegradation() 决定 inputMode（realtime / asr / webspeech / text）
进房（SessionController.init）
  → initRealtime() → RealtimeVoiceRouter.connect()
      → POST /api/realtime-token      签发 15min 短时凭证
      → WS /api/realtime?token=…      服务端持 key 连 wss://api.stepfun.com/v1/realtime
      → session.update{modalities, pcm16, server_vad}
      → 麦克风 16k pcm16 → input_audio_buffer.append
      → 转写 conversation.item.input_audio_transcription.completed → sendUserSpeech()
      → 台词：conversation.item.create + response.create（按音色分路，1 耳 + N 嘴）
失败 → realtimeStatus = 'fallback' → 按键说话（/api/asr）→ 浏览器识别 → 纯文字
```

这条链路的每一段单看都写对了。坏的是**段与段之间**：谁来决定「进不进 realtime」，
以及失败之后 UI 怎么收敛。

## 1. 根因

### 根因 A：网络探测打了一个不存在的路由（`src/engine/deviceCheck.ts:116`，改前）

```ts
const res = await fetcher('/api/health');   // 改前
```

全仓没有任何地方挂过 `/api/health`：

- `server/local-api.ts` 的 `STATIC_ROUTES` 没有它；
- `server/prod-api.ts` 的 `STATIC_ROUTES` 没有它（生产健康检查是 `/healthz`，
  在 `server/prod-api.ts:255`，且不在 `/api` 前缀下）；
- `api/` 目录下也没有 `health.ts`（Vercel 上每个 .ts 就是一个函数，Hobby 上限 12 个，
  当初就是靠不加函数省名额的）。

后果：`probeNetwork()` 永远拿到 404 → `{ ok: false }` → `resolveDegradation()` 走
`networkDown` 分支 → `inputMode: 'webspeech'`、`degraded: true`、理由「网络不可用」。
**任何调用它的地方都会把每一场都判成弱网**，realtime 连候选都进不去。

当前线上没爆，是因为 `src/components/DeviceCheck.tsx` 自己另写了一份探测
（`fetch('/api/avatars/presets')`），绕过了这个函数——所以这是一个**已经在仓库里、
只等下一个调用者踩的雷**，不是"没坏"。修法：探测目标改成路由表里真实存在的
`/api/avatars/presets`（GET、无鉴权、无外部依赖），并导出成常量 `NETWORK_PROBE_PATH`
（`src/engine/deviceCheck.ts:136`），让断言能直接对着生产路由表校验。

### 根因 B：设备检测阶段无法判断「实时链路可不可用」（`src/engine/deviceCheck.ts`）

`resolveDegradation()` 的输入只有 mic / camera / speaker / network。它能判断
「麦克风有没有声」「网络通不通」，但判断不了两件真正决定 realtime 的事：

1. 服务端有没有 StepFun 语音 key（没有 → `/api/realtime-token` 返回 503）；
2. 这次部署有没有 WebSocket 代理（Vercel serverless 跑不了 `upgrade`）。

于是 `inputMode` 在「麦克风 OK + 网络 OK」时恒为 `'realtime'`，哪怕服务端压根没配
语音。进房后必然失败一次，再降级。用户看到的是：设备检测全绿 → 进房 → 没声音。

修法：
- `src/engine/deviceCheck.ts` 新增 `probeRealtime()`（`src/engine/deviceCheck.ts:168`）：
  POST `/api/realtime-token`，503 → 不可用；200 + `ws:'unavailable'` → 不可用；
- `DeviceState` 增加可选 `realtime?: CheckStatus`；
- `resolveDegradation()` 在弱网分支之后、默认分支之前加一条
  `state.realtime === 'failed'` → `inputMode: 'asr'` + `degraded: true` + 具体理由
  （`src/engine/deviceCheck.ts:108`）；
- `src/components/DeviceCheck.tsx` 进房前并行探一次，检测页直接显示
  「实时语音不可用：<原因> · 本场用按键说话」。

### 根因 C：失败之后 UI 不收敛，输入模式是死的（`src/components/RoomStage.tsx`）

`SessionController` 会把 `realtimeStatus` 从 `'connecting'` 推到 `'active'` 或
`'fallback'`（`src/session/sessionController.ts:338/896/904/913`），但 `RoomStage`
**从来没有读过这个字段**——它渲染的是 App 传下来的 `inputMode` prop，那个值在进房后
就再也不会变。

两个直接后果：

1. 链路已降级，按钮标题还写着「实时全双工语音（免按键）」（`INPUT_MODE_LABELS.realtime`），
   用户以为可以张嘴说话；
2. 反过来，链路**正常**时按一下麦克风会走进 ASR 分支：
   `handleVoiceInput()` → `controller.startUserAsr()`，而
   `SessionController.startUserAsr()` 第一行是
   `if (!this.voice || this.isRealtimeActive()) return;` —— 直接返回，
   但 UI 已经把 `listening` 置成 `true`。**按钮卡在"正在听"，麦克风什么都没录。**

修法（`src/components/RoomStage.tsx:79-105`）：
- `realtimeActive = snapshot.realtimeStatus === 'active'` → 按键语义改为纯抢话
  （`controller.bargeIn()` 后立刻返回，不进入 listening）；
- `mode = effectiveInputMode(inputMode, snapshot.realtimeStatus, caps)`
  （`src/engine/inputMode.ts:71`）：`fallback` 时按 asr → webspeech → text 逐级降级，
  `off/connecting/active` 不改写（connecting 期间不许闪降级）；
- `buildRoomView({ inputMode: mode })`，界面标题与实际通道一致。

### 根因 D：serverless 部署在"假装有实时语音"（`api/realtime-token.ts` + `src/services/realtimeClient.ts`）

Vercel 上 `api/realtime-token` 会正常签凭证（key 配了的话），但 `/api/realtime` 的
`upgrade` 请求没有任何进程接管——`server/prod-api.ts:277` 的 upgrade 处理只在
自建 Node 服务里存在。客户端于是：连一次 → 握手失败 → `everOpened === false` →
400ms 后再试一次 → `REALTIME_RECONNECT_FAILED` → fallback。每次进房白付两次握手。

修法：
- `api/realtime-token.ts:24` 增加 `ws: process.env.VERCEL ? 'unavailable' : 'proxy'`；
- `src/services/realtimeClient.ts:146` 见到 `ws === 'unavailable'` 直接抛
  `RealtimeUnavailableError`，一次握手都不发；
- 与根因 B 的 `probeRealtime()` 配合，进房前就已经知道结果。

## 2. 未能离线证实的点（如实记录）

`RealtimeClient` 依赖 `conversation.item.input_audio_transcription.completed` 拿用户
语音的最终转写（`src/services/realtimeClient.ts:381`），但 `session.update` 里**没有**
`input_audio_transcription` 字段（`src/services/realtimeClient.ts:232`）。

- OpenAI Realtime 协议里这个字段是必须显式开启的；
- `docs/stepfun-realtime-notes.md` §2 的 `session.update` 可配置项清单里**没有**它，
  说明 StepFun 可能默认开启。

**已用真 key 验证（2026-11）**：拿有实时额度的 key 跑通整条链路后，
`conversation.item.input_audio_transcription.completed` 在**没有**任何
`input_audio_transcription` 字段的情况下照发，转写文本与喂进去的语音逐字一致
（官方 API 参考的 `session.update` schema 里也确实没有这个字段）。
证据见 `docs/live-verification.md` §2.3 —— 这条开放问题**关闭**，代码不需要改。

同一轮实测还发现两处需要调的地方（已修）：

- **VAD 阈值 2500 会吞掉开口前 2.5 秒**（同段语音只转出后半句），默认改成 1200；
- **上游并发上限 5**（第 6 条 429），`VoiceLanePool` 遇到 429 延迟重开一次，
  不再把该音色整场摘掉。

## 3. 修复清单

| 文件 | 改动 |
|---|---|
| `src/engine/deviceCheck.ts` | 探测目标改真实路由（导出 `NETWORK_PROBE_PATH`）；新增 `probeRealtime()`；`DeviceState.realtime`；`resolveDegradation` 增加实时不可用分支 |
| `src/engine/inputMode.ts` | 新增 `effectiveInputMode(base, realtimeStatus, caps)` 与 `RealtimeStatus` |
| `src/components/DeviceCheck.tsx` | 进房前并行探测网络与实时链路；检测页显示实时语音可用性；`onReady` 带上 `realtime` |
| `src/components/RoomStage.tsx` | 消费 `snapshot.realtimeStatus`；`realtimeActive` 时按键=抢话；渲染实际可用的 `mode` |
| `api/realtime-token.ts` | 下发 `ws: 'proxy' \| 'unavailable'` |
| `src/services/realtimeClient.ts` | 识别 `ws:'unavailable'`，不再白付两次握手 |
| `tests/realtime-diagnosis.test.ts` | 新增：探测目标必须在路由表里、降级链、UI 接线、token 契约 |

## 4. 验证

离线（无需任何 key）：

```bash
node --test tests/realtime-diagnosis.test.ts
node --test tests/realtime-client.test.ts tests/realtime-voice-router.test.ts tests/realtime-proxy.test.ts
node scripts/acceptance.mjs     # voice_probe_routed / realtime_capability_probe /
                                # realtime_mode_degrade / realtime_status_wiring / realtime_ws_signal
```

`tests/realtime-diagnosis.test.ts` 用 stub fetch 覆盖三种上游：

| 场景 | stub | 期望 |
|---|---|---|
| 服务端未配语音 key | 503 `{error:'STEPFUN_NOT_CONFIGURED'}` | `probeRealtime().available === false`，reason 指向 key |
| serverless 部署 | 200 `{token,ws:'unavailable'}` | 不可用，reason 指向 WS 代理；客户端不建连 |
| 正常部署 | 200 `{token,ws:'proxy'}` | 可用；`effectiveInputMode` 保持 realtime |

带真 key 的现场验证（有 `STEPFUN_API_KEY` 时）：

1. `POST /api/realtime-token` → 200 且 `ws:'proxy'`（自建 Node）或 `'unavailable'`（Vercel）；
2. 进房 → 控制台无 `REALTIME_RECONNECT_FAILED`，`realtimeStatus` 停在 `active`；
3. 对着麦克风说话 → `speech_started` 在 400ms 确认窗后触发 `onVadStart`，
   `conversation.item.input_audio_transcription.completed` 产生一条用户消息；
4. AI 发言时按麦克风 → 立即停声（抢话），按钮**不进入** listening 态；
5. 断开网络 3 秒再恢复 → 重连耗尽后 `realtimeStatus` 变 `fallback`，
   按钮标题变为「按键说话（StepFun ASR）」。

## 5. 后续：全双工回声消除

链路打通之后暴露的下一个问题是**回声自打断**：AI 的声音从扬声器回到麦克风，被
`server_vad` 判成用户开口 → `response.cancel`。设计、参数与能力边界见
`docs/voice-echo-cancellation.md`，回归在 `tests/echo-suppressor.test.ts`。
