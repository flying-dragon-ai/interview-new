/**
 * EchoSuppressor —— 全双工上行回声抑制（应用层 AEC 兜底）
 *
 * 为什么需要：实时对话是**全双工**的——麦克风常开，AI 的声音从扬声器出来又被麦克风
 * 收回去。浏览器自带的 AEC（`getUserMedia({echoCancellation:true})`）在桌面 Chrome +
 * 扬声器场景能压掉 ~20dB，但下面三种情况它靠不住：
 *
 *   1. iOS Safari / 部分 Android WebView 直接忽略 `echoCancellation` 约束（getSettings 回 false）；
 *   2. 用户戴耳机但外放切换、蓝牙设备重连时 AEC 参考信号会短暂错位；
 *   3. 音量开得很大时残余回声仍然高于服务端 VAD 的唤醒阈值。
 *
 * 残余回声一旦被 StepFun 的 server_vad 判成用户开口，就会走 `speech_started` →
 * `response.cancel`：AI 被自己的声音打断，一句话说不到一半。这不是"回声听起来烦"，
 * 是**功能不可用**。
 *
 * 做法（双讲检测 + 自适应回声底噪）：
 * - AI 正在出声（含 250ms 尾音窗）时，把上行帧先过一遍能量判决：
 *   低于「回声底噪 × 倍数」→ 判为回声，**整帧丢弃**（服务端收到的就是静音，VAD 不触发）；
 * - 明显高于底噪（真人抢话 / double-talk）→ 放行，抢话链路不受影响；
 * - 回声底噪用播放期的帧能量做 EMA 自适应：AEC 开着时底噪很低，关着时底噪很高，
 *   判决门限跟着走，不需要为每台设备调参；
 * - 播放刚起的前几帧先"只学不放"（bootstrap），否则 AEC 关闭时第一帧就是满幅回声，
 *   会被误判成抢话。
 *
 * 纯函数式判决，无副作用、无 DOM 依赖 → 可单测、可注入 `now`。
 */

/** 一帧的判决结果 */
export type FrameVerdict = 'pass' | 'echo' | 'double-talk';

export interface EchoSuppressorOptions {
  /** 播放结束后继续按"在播"处理的尾音窗（ms）。蓝牙/扬声器尾音通常 < 200ms */
  tailMs?: number;
  /** 判定双讲：帧能量必须高于回声底噪的倍数（2.5 ≈ +8dB） */
  doubleTalkRatio?: number;
  /** 双讲门限的绝对上限（0..1 满量程 RMS）：超过它一定是近端语音，避免 AEC 关闭时抢话失效 */
  maxThreshold?: number;
  /** 绝对门限（0..1 满量程 RMS）。低于它一律当回声，避免静音底噪被算成双讲 */
  absoluteFloor?: number;
  /** 回声底噪 EMA 系数（越大越跟手，越小越稳） */
  floorAlpha?: number;
  /** 播放起始的 bootstrap 帧数：只学底噪、不放行 */
  bootstrapFrames?: number;
  /** 注入时钟（测试用） */
  now?: () => number;
}

export interface EchoSuppressorStats {
  /** 判为回声丢掉的帧数 */
  suppressed: number;
  /** 判为双讲放行的帧数（播放期间） */
  doubleTalk: number;
  /** 放行的总帧数 */
  passed: number;
}

const DEFAULTS = {
  tailMs: 250,
  doubleTalkRatio: 2.5,
  maxThreshold: 0.5,
  absoluteFloor: 0.008,
  floorAlpha: 0.15,
  bootstrapFrames: 3,
};

/**
 * Int16 PCM 的 RMS（0..1）
 *
 * 先在整数域累加平方再统一除以 32768：省掉每样本一次浮点除法。
 * 1024 个样本的平方和最大 1.1e12，远在 2^53 以内，整数累加不丢精度。
 */
export function frameRms(pcm: Int16Array): number {
  const n = pcm.length;
  if (n === 0) return 0;
  let sum = 0;
  for (let i = 0; i < n; i += 1) {
    const v = pcm[i];
    sum += v * v;
  }
  return Math.sqrt(sum / n) / 32768;
}

export class EchoSuppressor {
  private readonly tailMs: number;
  private readonly ratio: number;
  private readonly maxThreshold: number;
  private readonly absoluteFloor: number;
  private readonly alpha: number;
  private readonly bootstrapFrames: number;
  private readonly now: () => number;

  /** 回声底噪（RMS，0..1） */
  private floor = 0;
  /** 播放截止时刻（含尾音窗）；0 = 没在播 */
  private playingUntil = 0;
  /** 本轮播放已学过的帧数（bootstrap 计数） */
  private bootstrap = 0;
  private wasPlaying = false;
  private readonly stats: EchoSuppressorStats = { suppressed: 0, doubleTalk: 0, passed: 0 };

  constructor(options: EchoSuppressorOptions = {}) {
    this.tailMs = options.tailMs ?? DEFAULTS.tailMs;
    this.ratio = options.doubleTalkRatio ?? DEFAULTS.doubleTalkRatio;
    this.absoluteFloor = options.absoluteFloor ?? DEFAULTS.absoluteFloor;
    this.alpha = options.floorAlpha ?? DEFAULTS.floorAlpha;
    this.maxThreshold = options.maxThreshold ?? DEFAULTS.maxThreshold;
    this.bootstrapFrames = options.bootstrapFrames ?? DEFAULTS.bootstrapFrames;
    this.now = options.now ?? (() => Date.now());
  }

  get echoFloor(): number {
    return this.floor;
  }

  get counters(): Readonly<EchoSuppressorStats> {
    return this.stats;
  }

  /** 播放状态变化时喂进来（RealtimePlayback.playing / onPlaybackChange） */
  setPlaying(playing: boolean): void {
    if (playing) {
      if (!this.wasPlaying) this.bootstrap = 0; // 新一轮播放重新 bootstrap
      this.playingUntil = this.now() + this.tailMs;
      this.wasPlaying = true;
      return;
    }
    this.wasPlaying = false;
    // 不立刻清零：保留尾音窗，让扬声器余音继续被吞掉
    this.playingUntil = Math.min(this.playingUntil, this.now() + this.tailMs);
  }

  /**
   * 判决一帧是否上行。
   * @param pcm16 24k 单声道 PCM16（StepFun Realtime 上行）
   * @param playing 播放器当前是否在出声（可每帧传入，等价于 setPlaying）
   */
  process(pcm16: Int16Array, playing: boolean): FrameVerdict {
    this.setPlaying(playing);
    const rms = frameRms(pcm16);
    const inPlayback = playing || this.now() < this.playingUntil;

    if (!inPlayback) {
      this.stats.passed += 1;
      return 'pass';
    }

    // bootstrap：先学底噪，不放行（AEC 关闭时首帧就是满幅回声）
    if (this.bootstrap < this.bootstrapFrames) {
      this.bootstrap += 1;
      this.learn(rms);
      this.stats.suppressed += 1;
      return 'echo';
    }

    const floor = Math.max(this.floor, 1e-6);
    const isLoud = rms >= this.absoluteFloor;
    // 门限封顶：AEC 关闭 + 外放很响时 floor×ratio 会超过满量程，真人喊话也永远过不去
    // → 抢话彻底失效。封顶保证「半幅以上一定是近端语音」；同等响度的双讲仍会被吞
    //   （能量法分辨不了，只能靠浏览器 AEC，所以采集侧必须继续要求 AEC）。
    const aboveFloor = rms > Math.min(floor * this.ratio, this.maxThreshold);
    if (isLoud && aboveFloor) {
      this.stats.doubleTalk += 1;
      this.stats.passed += 1;
      return 'double-talk';
    }

    this.learn(rms);
    this.stats.suppressed += 1;
    return 'echo';
  }

  reset(): void {
    this.floor = 0;
    this.playingUntil = 0;
    this.bootstrap = 0;
    this.wasPlaying = false;
    this.stats.suppressed = 0;
    this.stats.doubleTalk = 0;
    this.stats.passed = 0;
  }

  private learn(rms: number): void {
    this.floor = this.floor === 0 ? rms : this.floor * (1 - this.alpha) + rms * this.alpha;
  }
}
