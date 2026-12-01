# 全双工回声消除

> 历史记录：`scripts/acceptance.mjs` 已随旧后端删除；回声消除断言保留在 `tests/echo-suppressor.test.ts`。

> 一句话：全双工不是"把麦克风一直开着"就完事——AI 的声音会从扬声器回到麦克风。
> 残余回声一旦被服务端 VAD 判成用户开口，就会触发 `response.cancel`：**AI 打断自己**。
> 这不是音质问题，是功能不可用。

## 1. 为什么浏览器 AEC 不够

`getUserMedia({ audio: { echoCancellation: true } })` 是**请求**，不是保证：

| 场景 | 浏览器 AEC 表现 | 后果 |
|---|---|---|
| 桌面 Chrome + 扬声器 | 压掉约 20dB，残余低于 VAD 阈值 | 正常 |
| iOS Safari | 常忽略该约束（`getSettings().echoCancellation === false`） | 回声直接上行 |
| 蓝牙耳机重连 / 输出设备切换 | AEC 参考信号短暂错位（几十到几百 ms） | 窗口内回声漏过去 |
| 音量拉满 | 残余仍高于 `energy_awakeness_threshold` | 误触发 |

而且 StepFun 的 `server_vad` 是**服务端**判定的：它只能看我们上行的那串 pcm16。
只要我们不把回声发上去，它就永远不会误判。这是应用层唯一能 100% 掌控的环节。

## 2. 实现

`src/services/echoSuppressor.ts` —— 纯判决器（无 DOM、无副作用、时钟可注入）：

```
每帧上行前：
  rms = frameRms(pcm16)
  若不在播放期（含 250ms 尾音窗）        → pass
  若本轮播放的前 3 帧（bootstrap）        → echo（只学底噪，不放行）
  若 rms ≥ absoluteFloor 且 rms > min(floor × 2.5, 0.5) → double-talk（放行）
  否则                                    → echo（整帧丢弃）
  floor ← floor × 0.85 + rms × 0.15      （仅在被判为回声时学习）
```

接线在 `src/services/realtimeClient.ts` 的麦克风回调里：

```ts
const verdict = this.echo.process(base64ToInt16Array(pcm16Base64), this.playback.playing);
if (verdict === 'echo') return;                       // 不上行 = 服务端看到静音 = VAD 不触发
this.sendJson({ type: 'input_audio_buffer.append', audio: pcm16Base64 });
```

关键点：

- **丢帧而不是发静音**：少发字节即可，服务端拿到的就是一段静音，VAD 不会唤醒。
- **播放态来自播放器本身**（`RealtimePlayback.playing`），不是"模型开始回复"——后者比真实出声早。
- **尾音窗 250ms**：播放队列排空后扬声器/蓝牙还有余音，继续吞一小段。
- **自适应底噪**：AEC 开时底噪 ~0.01，关时可能 ~0.4；门限跟着走，一套阈值覆盖两种设备。
- **门限封顶 0.5**：AEC 关闭 + 外放很响时 `floor × 2.5` 会超过满量程，真人喊话也过不去 →
  抢话彻底失效。封顶保证"半幅以上一定是近端语音"。

## 3. 参数与调法

| 参数 | 默认 | 含义 | 什么时候改 |
|---|---|---|---|
| `tailMs` | 250 | 播放结束后的静音窗 | 蓝牙耳机尾音长 → 400 |
| `doubleTalkRatio` | 2.5 | 双讲门限（≈ +8dB） | 用户反馈"抢话要喊"→ 降到 2.0 |
| `maxThreshold` | 0.5 | 门限绝对上限（满量程 RMS） | 一般不动；降它会让回声更容易被放行 |
| `absoluteFloor` | 0.008 | 低于它一律算回声 | 安静环境误吞正常说话 → 降到 0.004 |
| `floorAlpha` | 0.15 | 底噪 EMA 系数 | 回声忽大忽小（人走动）→ 提到 0.25 |
| `bootstrapFrames` | 3 | 播放起始只学不放的帧数 | 首句总被吞掉前几个字 → 降到 1 |

诊断：`client.echoStats` 给 `{ suppressed, doubleTalk, passed }`，`client.echoCancellationActive`
给浏览器 AEC 的真实生效值（`false` = 只有应用层在兜底，应提示用户戴耳机或调低音量）。

## 4. 能力边界（如实记录）

- **同等响度的双讲分辨不了**：用户说话音量 ≈ 回声音量时，能量法无法区分，帧会被吞。
  这是无参考信号（没有真正的 AEC 参考通道）的物理上限。浏览器 AEC 开着时不会遇到。
- **不做真正的自适应滤波**：没引 WebRTC 的 AEC3。真要做需要在页面里跑一条
  `RTCPeerConnection` 回环把播放音频作为参考送进 `getUserMedia` 的 AEC——成本高、
  iOS 支持参差，当前收益不匹配。
- **不改变服务端 VAD 参数**：`energy_awakeness_threshold` 仍是 2500。上行已经干净，
  调它只会影响"用户多小声算开口"。

## 5. 验证

离线（无需 key）：

```bash
node --test tests/echo-suppressor.test.ts
```

覆盖：回声被吞 / 抢话放行 / 尾音窗 / AEC 关闭时的自适应 / 静音不上行 / 采集约束读回。

带真 key 的现场验证：

1. 外放，让 AI 连说 3 句长台词：**不应**出现 `speech_started`，AI 不该中途断句；
2. 台词播报中喊一句"等一下"：应在 ~400ms 确认窗内停声（抢话照常）；
3. iOS Safari 上重复 1：`client.echoCancellationActive === false`，仍不应自我打断；
4. 戴耳机重复 1、2：行为不变（耳机下没有回声，判决器基本不介入）。
