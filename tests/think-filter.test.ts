import { test } from 'node:test';
import assert from 'node:assert/strict';
import { createThinkStreamFilter, stripThinkBlocks } from '../api/_lib/thinkFilter.ts';

/**
 * 内联推理块过滤（`<think>…</think>`）
 *
 * MiniMax M2.7 / M3 把思考链直接写在 content 里。不过滤的话：
 *   - 流式 reply 会把英文推理当台词推给前端；
 *   - topic 的 cleanTopicText 会把 `<think>…</think>` 拼成 `think…/think` 混进题目；
 *   - feedback/analyze 的 JSON 可能从思考链里的 `{` 开始截取。
 *
 * 两条路径（一次性 / 流式）必须给出同样的可见文本，且流式要扛住标签被切在 chunk 之间。
 */

const SAMPLE =
  '<think>We need output JSON one line Chinese <=100. First speaker no history.</think>\n\n' +
  '{"content":"先定义 all-in 是资源集中","emotion":"neutral"}';

test('stripThinkBlocks：去掉完整 think 块，保留正文', () => {
  assert.equal(
    stripThinkBlocks(SAMPLE),
    '{"content":"先定义 all-in 是资源集中","emotion":"neutral"}'
  );
});

test('stripThinkBlocks：没有 think 时原样返回（仅去首尾空白）', () => {
  assert.equal(stripThinkBlocks('  你好  '), '你好');
  assert.equal(stripThinkBlocks(''), '');
});

test('stripThinkBlocks：未闭合的 think 整段丢弃（宁可不显示，也不播半截推理）', () => {
  assert.equal(stripThinkBlocks('正文在前面 <think>这里被 max_tokens 截断'), '正文在前面');
  assert.equal(stripThinkBlocks('<think>全是推理，没有正文'), '');
});

test('stripThinkBlocks：多个 think 块都去掉', () => {
  assert.equal(
    stripThinkBlocks('A<think>x</think>B<think>y</think>C'),
    'ABC'
  );
});

test('stripThinkBlocks：大小写不敏感', () => {
  assert.equal(stripThinkBlocks('<THINK>reasoning</THINK>answer'), 'answer');
});

test('stream：标签被切在 chunk 之间也能过滤', () => {
  const filter = createThinkStreamFilter();
  const chunks = ['<thi', 'nk>We need out', 'put JSON', '</thi', 'nk>\n\n{"content":"先定义', ' all-in"}'];
  const out = chunks.map((c) => filter.push(c)).join('') + filter.flush();
  assert.equal(out, '{"content":"先定义 all-in"}');
});

test('stream：不是标签的半个 "<" 会原样放出', () => {
  const filter = createThinkStreamFilter();
  let out = filter.push('a <thi');
  out += filter.push('s');
  out += filter.flush();
  assert.equal(out, 'a <this');
});

test('stream：累计输出与一次性过滤一致（逐字符喂）', () => {
  const filter = createThinkStreamFilter();
  let out = '';
  for (const ch of SAMPLE) out += filter.push(ch);
  out += filter.flush();
  assert.equal(out, stripThinkBlocks(SAMPLE));
});

test('stream：未闭合 think 在 flush 时不吐内容', () => {
  const filter = createThinkStreamFilter();
  let out = filter.push('正文');
  out += filter.push('<think>推理被截断');
  out += filter.flush();
  assert.equal(out, '正文');
});

test('stream：空 delta 不产生输出', () => {
  const filter = createThinkStreamFilter();
  assert.equal(filter.push(''), '');
  assert.equal(filter.push('ok'), 'ok');
  assert.equal(filter.flush(), '');
});
