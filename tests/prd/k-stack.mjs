import assert from 'node:assert/strict';
import { load, need, read } from './_helpers.mjs';

const area = 'stack';

export const checks = [
  {
    id: 'K1', area, title: 'DeepSeek 负责题目生成、角色发言与面后分析',
    async run() {
      const m = await load('src/services/geminiService.ts');
      need(m, 'generateTopicStream', 'generateAIReply', 'generateInterviewReport');
      const src = read('src/services/geminiService.ts');
      assert.ok(/\/api\/llm/.test(src), 'LLM 未走服务端代理');
    },
  },
  {
    id: 'K2', area, title: 'StepFun 负责 ASR 语音识别',
    async run() {
      const src = read('src/services/voiceService.ts');
      assert.ok(/\/api\/asr/.test(src), 'ASR 未走服务端代理');
    },
  },
  {
    id: 'K3', area, title: 'StepFun 负责 TTS 语音合成',
    async run() {
      const src = read('src/services/voiceService.ts');
      assert.ok(/\/api\/tts/.test(src), 'TTS 未走服务端代理');
    },
  },
  {
    id: 'K4', area, title: 'StepFun Realtime 全双工语音',
    async run() {
      const src = read('src/services/realtimeClient.ts');
      assert.ok(/\/api\/realtime/.test(src), '缺少 Realtime 通道');
      const m = await load('src/engine/inputMode.ts');
      assert.equal(m.INPUT_MODE_CHAIN[0], 'realtime');
    },
  },
  {
    id: 'K5', area, title: '浏览器 Web Speech API 兜底',
    async run() {
      const src = read('src/services/voiceService.ts');
      assert.ok(/webkitSpeechRecognition|SpeechRecognition/.test(src), '缺少 Web Speech 兜底');
    },
  },
  {
    id: 'K6', area, title: '每位角色独立音色',
    async run() {
      const m = await load('src/data/roleCards.ts');
      const roles = m.generateCandidates({ company: '字节跳动', jobTitle: '产品经理', seed: 9 });
      const voices = roles.map((r) => r.voice.voice_id);
      assert.equal(new Set(voices).size, 3, `候选人音色重复: ${voices}`);
      const iv = await load('src/data/interviewers.ts');
      const host = iv.hostInterviewerFor({ company: '字节跳动', jobTitle: '产品经理' });
      assert.ok(host.voiceId && !voices.includes(host.voiceId), '主持面试官音色与候选人重复');
    },
  },
];
