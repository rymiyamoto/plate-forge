import { setDeadline } from "../core/deadline";
import type { Font } from "../model/font";

// 受信が進まない時間で判断する。5 MB は 1 Mbit/s でも 40 秒かかり、全体の時間で切ると遅い回線で使えなくなる
const idleTimeoutMs = 15_000;

// コアが読めるもの。TTF は 00 01 00 00、OTF は "OTTO"
const heads = [
  [0x00, 0x01, 0x00, 0x00],
  [0x4f, 0x54, 0x54, 0x4f],
];

// SPA のフォールバックの index.html が 200 で返りうるので、先頭のバイトと大きさで確かめる。
// 期限が来たら abort を呼ぶ。理由は abort.signal.reason に入る
export async function fetchFont(
  { url, size }: Font,
  cache: RequestCache,
  abort: AbortController,
): Promise<Uint8Array> {
  const arm = () =>
    setDeadline(idleTimeoutMs, () =>
      abort.abort(new Error(`${idleTimeoutMs / 1000} 秒進まなかったため止めました`)),
    );
  let idle = arm();
  try {
    const res = await fetch(url, { cache, signal: abort.signal });
    if (!res.ok || !res.body) {
      throw new Error(`HTTP ${res.status}`);
    }
    const reader = res.body.getReader();
    const bytes = new Uint8Array(size);
    let loaded = 0;
    for (;;) {
      // oxlint-disable-next-line eslint/no-await-in-loop -- ストリームは前のチャンクを受け取ってから次を読むしかない
      const { done, value } = await reader.read();
      if (done) {
        break;
      }
      idle.cancel();
      idle = arm();
      if (loaded + value.byteLength > size) {
        abort.abort(new Error(`大きさが ${size} バイトを超えました`));
        break;
      }
      bytes.set(value, loaded);
      loaded += value.byteLength;
    }
    abort.signal.throwIfAborted();
    if (!heads.some((head) => head.every((b, i) => bytes[i] === b))) {
      throw new Error("フォントではないものが返りました");
    }
    if (loaded < size) {
      throw new Error(`${size} バイトのうち ${loaded} バイトで切れています`);
    }
    return bytes;
  } finally {
    idle.cancel();
  }
}
