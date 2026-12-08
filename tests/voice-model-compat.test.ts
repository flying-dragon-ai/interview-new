import { test } from 'node:test';
import assert from 'node:assert/strict';
import { ROLE_CARDS } from '../src/data/roleCards.ts';
import { HOST_CARD } from '../src/data/interviewerCards.ts';
import { REALTIME_SYSTEM_VOICES, TTS_25_VOICES } from '../src/services/voiceBinding.ts';

/**
 * 语音复刻 id 不在官方系统音色清单里，按约定前缀放行。
 * 新增复刻音色时把前缀登记在这里；其余 voice_id 必须能在官方清单里查到。
 */
const CLONE_VOICE_PREFIXES = ['stepfun_voice_', 'clone_'];

const TTS_25_SET = new Set<string>(TTS_25_VOICES);
const REALTIME_SET = new Set<string>(REALTIME_SYSTEM_VOICES);

function isCloneVoice(voiceId: string): boolean {
  return CLONE_VOICE_PREFIXES.some((prefix) => voiceId.startsWith(prefix));
}

test('语音模型切换：角色卡音色同时被 Realtime 与 TTS 接受', () => {
  const cards = [...ROLE_CARDS, HOST_CARD];
  assert.ok(cards.length > 0);
  for (const card of cards) {
    const voiceId = card.voice.voice_id;
    if (isCloneVoice(voiceId)) continue;
    assert.ok(
      REALTIME_SET.has(voiceId),
      `${card.id} 的 voice_id=${voiceId} 不被 Realtime 模型接受（上游会 400）`,
    );
    assert.ok(
      TTS_25_SET.has(voiceId),
      `${card.id} 的 voice_id=${voiceId} 不在 stepaudio-2.5-tts 官方音色清单里`,
    );
  }
});

test('语音模型切换：Realtime 音色是 2.5-tts 清单的子集', () => {
  for (const voice of REALTIME_SYSTEM_VOICES) {
    assert.ok(TTS_25_SET.has(voice), `Realtime 音色 ${voice} 不在 stepaudio-2.5-tts 清单里`);
  }
});

test('语音模型切换：两个清单都无重复项', () => {
  assert.equal(new Set(TTS_25_VOICES).size, TTS_25_VOICES.length);
  assert.equal(new Set(REALTIME_SYSTEM_VOICES).size, REALTIME_SYSTEM_VOICES.length);
});

test('语音模型切换：一场 LGD 的 4 个说话人能拿到互不重复的音色', () => {
  const host = HOST_CARD.voice.voice_id;
  const candidatePool = new Set(ROLE_CARDS.map((c) => c.voice.voice_id));
  candidatePool.delete(host);
  assert.ok(
    candidatePool.size >= 3,
    `候选人可用音色只有 ${candidatePool.size} 个，凑不出 3 个与主持不同的音色`,
  );
});
