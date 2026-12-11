/**
 * 二进制 → base64（前端共用：voiceService / realtimeClient）
 *
 * 麦克风上行是 23 帧/秒的常驻负载，这里的每一次多余分配都会摊到整场会话上。
 *
 * 走过的路（都在 1024 样本 / 1368 字符的帧上实测）：
 *  1. `String.fromCharCode(...chunk)` 用展开语法传参，V8 会为每个字节建一个
 *     实参槽位，2048 字节一帧要 41 µs；换成 `apply(null, chunk)` 只要 6 µs。
 *  2. 手写查表 + 字符串拼接反而更慢（11 µs）：rope 开销盖过查表收益。
 *  3. 现在：查表写进复用的 Uint8Array，再用 TextDecoder('latin1') 一次性转字符串。
 *     8.8 µs → 4.0 µs。TextDecoder 是原生实现，比 btoa 的 latin1 校验路径便宜一半。
 *
 * 'latin1' 在浏览器里是 windows-1252 的别名，两者只在 0x80–0x9F 有分歧；
 * base64 字母表全部 < 0x80，所以这里等价。
 */

const B64_CHARS = 'ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789+/';
const B64_CODES = new Uint8Array(64);
for (let i = 0; i < 64; i += 1) B64_CODES[i] = B64_CHARS.charCodeAt(i);
/** '=' */
const PAD = 61;

/** 复用输出缓冲：base64 输出长度 = ceil(n/3)*4，按需扩容 */
let scratch = new Uint8Array(4096);
const latin1 = typeof TextDecoder === 'undefined' ? null : new TextDecoder('latin1');

/** 分块大小：实测 512–16384 都在同一档，取 4096 兼顾大帧与小帧 */
const CHUNK = 4096;

/** 老路径：没有 TextDecoder 的环境（理论上不存在，留作兜底） */
function bytesToBase64Legacy(bytes: Uint8Array): string {
  const n = bytes.length;
  if (n <= CHUNK) return btoa(String.fromCharCode.apply(null, bytes as unknown as number[]));
  let binary = '';
  for (let i = 0; i < n; i += CHUNK) {
    binary += String.fromCharCode.apply(null, bytes.subarray(i, i + CHUNK) as unknown as number[]);
  }
  return btoa(binary);
}

export function bytesToBase64(bytes: Uint8Array): string {
  const n = bytes.length;
  if (n === 0) return '';
  if (!latin1) return bytesToBase64Legacy(bytes);

  const outLen = ((n + 2) / 3 | 0) * 4;
  if (scratch.length < outLen) scratch = new Uint8Array(outLen);
  const out = scratch;
  const tbl = B64_CODES;

  let i = 0;
  let j = 0;
  const full = n - (n % 3);
  for (; i < full; i += 3) {
    const b0 = bytes[i];
    const b1 = bytes[i + 1];
    const b2 = bytes[i + 2];
    out[j] = tbl[b0 >> 2];
    out[j + 1] = tbl[((b0 & 3) << 4) | (b1 >> 4)];
    out[j + 2] = tbl[((b1 & 15) << 2) | (b2 >> 6)];
    out[j + 3] = tbl[b2 & 63];
    j += 4;
  }
  const rem = n - full;
  if (rem === 1) {
    const b0 = bytes[i];
    out[j] = tbl[b0 >> 2];
    out[j + 1] = tbl[(b0 & 3) << 4];
    out[j + 2] = PAD;
    out[j + 3] = PAD;
  } else if (rem === 2) {
    const b0 = bytes[i];
    const b1 = bytes[i + 1];
    out[j] = tbl[b0 >> 2];
    out[j + 1] = tbl[((b0 & 3) << 4) | (b1 >> 4)];
    out[j + 2] = tbl[(b1 & 15) << 2];
    out[j + 3] = PAD;
  }
  return latin1.decode(out.subarray(0, outLen));
}

export function arrayBufferToBase64(buf: ArrayBuffer): string {
  return bytesToBase64(new Uint8Array(buf));
}

/** Int16 PCM → base64（realtime 上行帧） */
export function int16ArrayToBase64(pcm: Int16Array): string {
  return bytesToBase64(new Uint8Array(pcm.buffer, pcm.byteOffset, pcm.byteLength));
}

/** base64 → Int16 PCM（回声抑制的能量判决用；奇数尾字节截掉） */
export function base64ToInt16Array(base64: string): Int16Array {
  if (!base64) return new Int16Array(0);
  const binary = atob(base64);
  const bytes = new Uint8Array(binary.length);
  for (let i = 0; i < binary.length; i += 1) bytes[i] = binary.charCodeAt(i);
  return new Int16Array(bytes.buffer, 0, bytes.length >> 1);
}
