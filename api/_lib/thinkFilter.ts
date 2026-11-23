/**
 * 内联推理块过滤（`<think>…</think>`）
 *
 * 为什么要这一层：MiniMax M2.7 / M3 这类模型的思考链**直接写在 content 里**
 * （不是独立的 reasoning_content 字段）：
 *
 *   <think>We need output JSON one line Chinese <=100…</think>
 *   {"content":"先定义…","emotion":"neutral"}
 *
 * 不过滤的后果：
 * - 流式 reply：思考链被当成角色的台词逐字推给前端，房间字幕里出现英文推理；
 * - 非流式 topic：`cleanTopicText` 会把 `<>` 删掉，`<think>…</think>` 变成
 *   `think…/think` 混进题目正文；
 * - feedback / analyze：`safeJsonParse` 从第一个 `{` 截取，思考链里只要出现 `{`
 *   就会解析错位。
 *
 * 两条路径都要过：
 * - `stripThinkBlocks(text)`：一次性文本（非流式响应、完整缓冲）
 * - `createThinkStreamFilter()`：增量文本（流式 delta），要能扛住标签被切在两个 chunk 之间
 *
 * 未闭合的 `<think>`（被 max_tokens 截断）按「整段丢弃」处理：宁可不显示，
 * 也不能把半截推理当台词播出去。
 */

const OPEN = '<think>';
const CLOSE = '</think>';

/** buf 末尾有多长的后缀是 tag 的前缀（大小写不敏感）——用于把半个标签扣住等下一块 */
function partialTagTail(buf: string, tag: string): number {
  const lower = buf.toLowerCase();
  const max = Math.min(buf.length, tag.length - 1);
  for (let len = max; len > 0; len -= 1) {
    if (lower.endsWith(tag.slice(0, len))) return len;
  }
  return 0;
}

/** 一次性过滤：去掉所有 `<think>…</think>`；未闭合的尾部整段丢弃 */
export function stripThinkBlocks(text: string): string {
  if (!text) return '';
  let out = '';
  let rest = text;
  for (;;) {
    const lower = rest.toLowerCase();
    const start = lower.indexOf(OPEN);
    if (start < 0) {
      out += rest;
      break;
    }
    out += rest.slice(0, start);
    const end = lower.indexOf(CLOSE, start + OPEN.length);
    if (end < 0) break; // 未闭合：后面的全部丢弃
    rest = rest.slice(end + CLOSE.length);
  }
  return out.replace(/^\s+/, '').trimEnd();
}

export interface ThinkStreamFilter {
  /** 追加增量，返回本次可见文本（可能为空串） */
  push(delta: string): string;
  /** 流结束：返回残留可见文本（未闭合的思考块不会吐出） */
  flush(): string;
}

/**
 * 增量过滤：状态机 + 半个标签的扣留窗口。
 * 只会扣住 `<` / `<t` / `<th` … 这类**可能是标签前缀**的尾巴（最多 6 字符），
 * 正常文本不会因此被延迟。
 */
export function createThinkStreamFilter(): ThinkStreamFilter {
  let buf = '';
  let inThink = false;
  let started = false;

  /** 吃掉首个可见字符之前的空白（`</think>\n\n{` 里的换行不该进 UI） */
  const emit = (chunk: string): string => {
    if (!chunk) return '';
    if (started) return chunk;
    const trimmed = chunk.replace(/^\s+/, '');
    if (!trimmed) return '';
    started = true;
    return trimmed;
  };

  const drain = (): string => {
    let out = '';
    for (;;) {
      if (inThink) {
        const lower = buf.toLowerCase();
        const end = lower.indexOf(CLOSE);
        if (end < 0) {
          // 扣住可能是半个闭合标签的尾巴
          const keep = Math.min(buf.length, CLOSE.length - 1);
          buf = keep > 0 ? buf.slice(buf.length - keep) : '';
          return out;
        }
        buf = buf.slice(end + CLOSE.length);
        inThink = false;
        continue;
      }
      const lower = buf.toLowerCase();
      const start = lower.indexOf(OPEN);
      if (start >= 0) {
        out += buf.slice(0, start);
        buf = buf.slice(start + OPEN.length);
        inThink = true;
        continue;
      }
      const keep = partialTagTail(buf, OPEN);
      out += buf.slice(0, buf.length - keep);
      buf = keep > 0 ? buf.slice(buf.length - keep) : '';
      return out;
    }
  };

  return {
    push(delta) {
      if (!delta) return '';
      buf += delta;
      return emit(drain());
    },
    flush() {
      return emit(drain());
    },
  };
}
