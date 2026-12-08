import type { RoleVoice } from '../types.ts';

/**
 * 角色音色绑定。
 *
 * Realtime 一条连接在产出音频之后不能再改 voice（见 docs/stepfun-realtime-notes.md §2）。
 * 因此「这个角色用哪把声音」必须在建会话前解析完毕，并且换克隆音色不需要改调用方。
 *
 * 解析顺序：
 * 1. 显式 realtime_voice_id
 * 2. voice_id 已是当前 Realtime 模型接受的系统音色 → 原样使用
 * 3. voice_id 是历史音色 id → 映射到当前可用音色（保证默认可播）
 * 4. 其余 ID 视为语音复刻 ID，原样透传给 session.update.voice 和 TTS
 *
 * REALTIME_SYSTEM_VOICES 是 2026-12 对 `step-audio-2-mini` 的真 key 逐音色握手结果：
 * 24 个候选里只有 4 个被接受，其余返回 `400 voice X is not valid`。
 * 账号额度恢复、换回 stepaudio-2.5-realtime 后可以扩回更大的集合。
 *
 * TTS 侧以 TTS_25_VOICES 为准 —— 官方清单里支持 `stepaudio-2.5-tts` 的全集。
 * 角色卡的 voice_id 必须同时落在两个集合里（Realtime 主路径 + TTS 降级路径）。
 * 若上游改名，只改本文件。
 */

export const REALTIME_SYSTEM_VOICES = [
  'elegantgentle-female',
  'livelybreezy-female',
  'qingchunshaonv',
  'wenrounansheng',
] as const;

export type RealtimeSystemVoice = (typeof REALTIME_SYSTEM_VOICES)[number];

/**
 * 官方音色清单里支持 `stepaudio-2.5-tts` 的全集（66 个，按官方表格顺序）。
 * 角色卡的 voice_id 必须落在这个集合里，否则 TTS 会 400 并降级到浏览器语音。
 * tests/voice-model-compat.test.ts 守着这条约束。
 */
export const TTS_25_VOICES = [
  'qingjuannvsheng',
  'xiaoyue',
  'elegantgentle-female',
  'livelybreezy-female',
  'zixinnansheng',
  'wenroushunv',
  'jingdiannvsheng',
  'tianmeinvsheng',
  'yinhejingling',
  'qingchunshaonv',
  'dushexiaoyu',
  'wenrounansheng',
  'wenrougongzi',
  'naishengtuanzi',
  'wenxiuxiaozhe',
  'chenwenxiaoyan',
  'ruanmengzaizai',
  'zhaoqixiaoduo',
  'boyinnansheng',
  'jilingshaonv',
  'linjiameimei',
  'ruanmengnvsheng',
  'yuanqishaonv',
  'lengyanyujie',
  'qinqienvsheng',
  'wenrounvsheng',
  'youyanvsheng',
  'cixingnansheng',
  'zhengpaiqingnian',
  'qingniandaxuesheng',
  'ruyananshi',
  'shenchennanyin',
  'yuanqinansheng',
  'zhixingjiejie',
  'shuangkuaijiejie',
  'tianfeifei',
  'xiaoyuer',
  'sujinyan',
  'linjiajiejie',
  'wenjingxuejie',
  'shuangkuainansheng',
  'huolinvsheng',
  'qinhenvsheng',
  'ganliannvsheng',
  'xiaoqi',
  'shanghaifemale',
  'shanghaimale',
  'Lisa',
  'Nick',
  'velvet-youth',
  'Jake',
  'Dacey',
  'candid-girl',
  'noble-cast',
  'vibrant-youth',
  'lively-girl',
  'soft-spoken-gentleman',
  'magnetic-voiced-male',
  'energeticconfident-female',
  'yingwennvsheng',
  'yingwennansheng',
  'Edward',
  'Emily',
  'Kaye',
  'Matthew',
  'soft-girl',
] as const;

/**
 * 历史音色 id → 当前可用音色。
 *
 * 2026-12 收敛到 `step-audio-2-mini` 接受的 4 个音色后，角色卡以前用过的 id 全部失效
 * （上游返回 400）。这里保留映射，让历史会话、克隆配置或外部传入的旧 id 仍能出声。
 */
export const LEGACY_TTS_TO_REALTIME: Record<string, RealtimeSystemVoice> = {
  zhengpaiqingnian: 'wenrounansheng',
  shenchennanyin: 'wenrounansheng',
  shuangkuainansheng: 'wenrounansheng',
  ganliannvsheng: 'livelybreezy-female',
  zhixingjiejie: 'livelybreezy-female',
  linjiajiejie: 'elegantgentle-female',
};

export type VoiceBindingSource = 'explicit' | 'system' | 'legacy-map' | 'clone';

export interface VoiceBinding {
  /** 角色卡上的 voice_id（TTS 降级与落库配置都用它） */
  voiceId: string;
  /** 写入 Realtime session.update.voice 的 ID */
  realtimeVoiceId: string;
  /** 未知 ID，按复刻音色透传 */
  cloned: boolean;
  source: VoiceBindingSource;
}

const SYSTEM_SET = new Set<string>(REALTIME_SYSTEM_VOICES);

export function isRealtimeSystemVoice(voiceId: string): voiceId is RealtimeSystemVoice {
  return SYSTEM_SET.has(voiceId);
}

export function resolveVoiceBinding(voice: Pick<RoleVoice, 'voice_id'> & { realtime_voice_id?: string }): VoiceBinding {
  const voiceId = voice.voice_id.trim();
  const explicit = voice.realtime_voice_id?.trim();
  if (explicit) {
    return {
      voiceId,
      realtimeVoiceId: explicit,
      cloned: !isRealtimeSystemVoice(explicit),
      source: 'explicit',
    };
  }
  if (isRealtimeSystemVoice(voiceId)) {
    return { voiceId, realtimeVoiceId: voiceId, cloned: false, source: 'system' };
  }
  const mapped = LEGACY_TTS_TO_REALTIME[voiceId];
  if (mapped) {
    return { voiceId, realtimeVoiceId: mapped, cloned: false, source: 'legacy-map' };
  }
  return { voiceId, realtimeVoiceId: voiceId, cloned: true, source: 'clone' };
}
