import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { AVATAR_MODELS } from '../data/avatarModels.ts';
import { ROLE_CARDS, generateCandidates } from '../data/roleCards.ts';
import { INTERVIEWERS } from '../data/interviewers.ts';
import { HOST_CARD } from '../data/interviewerCards.ts';
import {
  avatarThumbUrl,
  avatarViewerUrl,
  hasAvatarModel,
  modelIdForInterviewer,
  modelIdForRoleCard,
} from '../data/avatarModelMap.ts';

/**
 * 选择卡片 × 3D 模型 的接线测试
 *
 * 守的是「卡片上显示的形象，一定是仓库里真有的那个模型」：
 *   角色卡 / 面试官卡 / 主持卡 / 生成的候选人 → 都能解析出 AVATAR_MODELS 里的 id，
 *   每个 id 都有 GLB、都有渲染好的缩略图 PNG，
 *   配置页真的把缩略图和 3D 弹窗接上了。
 */

const ROOT = path.resolve(import.meta.dirname, '..');
const MODEL_IDS = Object.keys(AVATAR_MODELS);

test('12 张角色卡都能解析出 3D 模型', () => {
  assert.equal(ROLE_CARDS.length, 12);
  for (const card of ROLE_CARDS) {
    const id = modelIdForRoleCard(card);
    assert.ok(id, `角色卡 ${card.id} 没有对应模型（preset=${card.avatar.preset_id}）`);
    assert.ok(hasAvatarModel(id), `模型 ${id} 不在 AVATAR_MODELS 里`);
  }
});

test('6 位面试官 + 主持卡都能解析出 3D 模型', () => {
  assert.equal(INTERVIEWERS.length, 6);
  for (const card of INTERVIEWERS) {
    const id = modelIdForInterviewer(card);
    assert.ok(id, `面试官 ${card.id} 没有对应模型（avatar=${card.avatar}）`);
  }
  assert.equal(modelIdForRoleCard(HOST_CARD), 'host_01');
});

test('面试官形象互不重复，且与候选人形象不重叠', () => {
  const interviewerModels = INTERVIEWERS.map((i) => modelIdForInterviewer(i));
  assert.equal(new Set(interviewerModels).size, interviewerModels.length, '面试官撞形象');
  const candidateModels = new Set(
    Array.from({ length: 20 }, (_, i) => generateCandidates({ company: '字节跳动', jobTitle: '产品经理', seed: i + 1 }))
      .flat()
      .map((c) => modelIdForRoleCard(c))
  );
  for (const id of candidateModels) {
    assert.ok(id, '生成的候选人没有对应模型');
    assert.ok(!interviewerModels.includes(id), `候选人形象 ${id} 与面试官撞了`);
  }
});

test('生成的候选人每场 3 人形象互不相同', () => {
  for (let seed = 1; seed <= 30; seed += 1) {
    const roles = generateCandidates({ company: '字节跳动', jobTitle: '产品经理', seed });
    const ids = roles.map((r) => modelIdForRoleCard(r));
    assert.equal(new Set(ids).size, 3, `seed=${seed} 形象重复：${ids.join(',')}`);
  }
});

test('每个模型都有 GLB 和渲染好的缩略图', () => {
  assert.equal(MODEL_IDS.length, 13);
  for (const id of MODEL_IDS) {
    const glb = path.join(ROOT, 'public', 'avatars', '3d', `${id}.glb`);
    const thumb = path.join(ROOT, 'public', 'avatars', '3d', 'thumbs', `${id}.png`);
    assert.ok(fs.existsSync(glb), `缺 GLB：${id}.glb`);
    assert.ok(fs.existsSync(thumb), `缺缩略图：thumbs/${id}.png（跑 node scripts/gen-avatar-thumbs.mjs）`);
    assert.ok(fs.statSync(thumb).size > 10_000, `缩略图 ${id}.png 太小，可能是空图`);
  }
});

test('缩略图与检视台地址按模型 id 拼装', () => {
  assert.equal(avatarThumbUrl('host_01'), '/avatars/3d/thumbs/host_01.png');
  assert.equal(avatarViewerUrl('host_01'), '/avatars/3d/viewer.html?id=host_01');
});

test('配置页把模型接进了面试官卡与群面伙伴卡', () => {
  const src = fs.readFileSync(path.join(ROOT, 'components', 'SetupForm.tsx'), 'utf8');
  assert.ok(/Avatar3dThumb/.test(src), '配置页没有用 Avatar3dThumb');
  assert.ok(/Avatar3dModal/.test(src), '配置页没有接 3D 弹窗');
  assert.ok(/群面伙伴/.test(src), 'LGD 没有群面伙伴卡片区');
  assert.ok(/modelIdForInterviewer/.test(src), '面试官卡没有解析模型');
  assert.ok(/modelIdForRoleCard/.test(src), '候选人卡没有解析模型');
});
