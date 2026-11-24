import { test } from 'node:test';
import assert from 'node:assert/strict';
import fs from 'node:fs';
import path from 'node:path';
import { ROLE_CARDS, generateCandidates } from '../src/data/roleCards.ts';
import { INTERVIEWERS } from '../src/data/interviewers.ts';
import { HOST_CARD } from '../src/data/interviewerCards.ts';

/**
 * 选择卡片 × 3D 模型：**下线护栏**
 *
 * 背景：卡片曾经把角色形象换成 GLB 渲染出来的缩略图，并挂「3D」按钮打开检视台。
 * 文生 3D 的出图密度太低（13 个角色才凑齐一次），维护成本远大于收益，功能下线：
 *   形象位回到姓名首字占位，卡片本身（含「换一批」）保留。
 *
 * 这个文件守两件事：
 *   1. 3D 卡片接线不许偷偷回来（组件 / 样式 / 缩略图产物 / 解析层）
 *   2. 卡片区没被顺手删掉（候选人照旧生成、面试官照旧可解析）
 */

const ROOT = path.resolve(import.meta.dirname, '..');
const read = (rel: string) => fs.readFileSync(path.join(ROOT, rel), 'utf8');

test('3D 卡片组件与解析层已删除', () => {
  for (const rel of [
    'src/components/Avatar3dThumb.tsx',
    'src/components/Avatar3dModal.tsx',
    'src/data/avatarModelMap.ts',
  ]) {
    assert.ok(!fs.existsSync(path.join(ROOT, rel)), `${rel} 应已删除`);
  }
});

test('缩略图产物与生成脚本已删除', () => {
  assert.ok(!fs.existsSync(path.join(ROOT, 'public', 'avatars', '3d', 'thumbs')), '缩略图目录应已删除');
  assert.ok(!fs.existsSync(path.join(ROOT, 'public', 'avatars', '3d', 'thumb.html')), 'thumb.html 应已删除');
  assert.ok(!fs.existsSync(path.join(ROOT, 'scripts', 'gen-avatar-thumbs.mjs')), '缩略图脚本应已删除');
});

test('配置页不再引用 3D 卡片接线', () => {
  const src = read('src/components/SetupForm.tsx');
  for (const kw of ['Avatar3dThumb', 'Avatar3dModal', 'persona-3d', 'avatarThumbUrl', 'avatarViewerUrl', 'avatarModelMap']) {
    assert.ok(!src.includes(kw), `SetupForm 仍引用 ${kw}`);
  }
  assert.ok(!/setPreview/.test(src), 'SetupForm 仍保留 3D 弹窗状态');
});

test('3D 卡片样式已从样式表移除', () => {
  const css = read('src/index.css');
  for (const kw of ['.persona-media', '.persona-thumb', '.persona-3d', '.avatar3d-']) {
    assert.ok(!css.includes(kw), `index.css 仍残留 ${kw}`);
  }
});

test('卡片区保留：候选人照旧生成 3 位、面试官照旧可选', () => {
  const src = read('src/components/SetupForm.tsx');
  assert.ok(src.includes('群面伙伴'), 'LGD 群面伙伴卡片区被误删');
  assert.ok(src.includes('persona-grid'), '卡片网格被误删');
  assert.ok(src.includes('persona-avatar'), '首字占位被误删');
  assert.ok(src.includes('换一批'), '「换一批」被误删');

  assert.equal(ROLE_CARDS.length, 12);
  assert.equal(INTERVIEWERS.length, 6);
  assert.equal(HOST_CARD.avatar.preset_id, 'host_01');
  const roles = generateCandidates({ company: '字节跳动', jobTitle: '产品经理', seed: 1 });
  assert.equal(roles.length, 3);
  for (const role of roles) {
    assert.ok(role.name.trim().length > 0, '候选人缺姓名（首字占位会空）');
  }
});
