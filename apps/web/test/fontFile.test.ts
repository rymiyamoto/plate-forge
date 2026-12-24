import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { fetchFont } from "../src/composables/fontFile";

const font = { label: "見本", url: "/fonts/a.ttf", size: 8 };
const ttf = [0x00, 0x01, 0x00, 0x00];
const otf = [0x4f, 0x54, 0x54, 0x4f];
const rest = [5, 6, 7, 8];

type Stream = ReadableStreamDefaultController<Uint8Array>;

// 本物の fetch と同じく、止めたら応答の中身も失敗させる
function serve(start: (body: Stream) => void, init: ResponseInit = {}) {
  const fetched = vi.fn<typeof fetch>(async (_url, options) => {
    const body = new ReadableStream<Uint8Array>({
      start(controller) {
        options?.signal?.addEventListener("abort", () => controller.error(options.signal?.reason));
        start(controller);
      },
    });
    return new Response(body, init);
  });
  vi.stubGlobal("fetch", fetched);
  return fetched;
}

const chunks =
  (...parts: number[][]) =>
  (body: Stream) => {
    for (const part of parts) {
      body.enqueue(new Uint8Array(part));
    }
    body.close();
  };

beforeEach(() => {
  vi.useFakeTimers();
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("取得", () => {
  it.each([
    { name: "TTF", parts: [[...ttf, ...rest]] },
    { name: "OTF", parts: [[...otf, ...rest]] },
    { name: "分かれて届いたもの", parts: [ttf.slice(0, 1), [...ttf.slice(1), 5], [6, 7, 8]] },
  ])("$name をつないで返し、期限を残さない", async ({ parts }) => {
    const fetched = serve(chunks(...parts));
    const abort = new AbortController();
    await expect(fetchFont(font, "reload", abort)).resolves.toStrictEqual(
      new Uint8Array(parts.flat()),
    );
    expect(fetched.mock.calls).toStrictEqual([
      ["/fonts/a.ttf", { cache: "reload", signal: abort.signal }],
    ]);
    expect(vi.getTimerCount()).toBe(0);
  });

  const notFont = "フォントではないものが返りました";

  it.each([
    { name: "HTTP のエラー", parts: [[...ttf, ...rest]], status: 404, want: "HTTP 404" },
    { name: "index.html", parts: [[0x3c, 0x21, 0x64, 0x6f]], want: notFont },
    { name: "大きさだけ同じもの", parts: [[...rest, ...rest]], want: notFont },
    { name: "3 バイト目までは同じもの", parts: [[0, 1, 0, 1, ...rest]], want: notFont },
    { name: "空", parts: [], want: notFont },
    {
      name: "1 バイト足りないもの",
      parts: [ttf, rest.slice(1)],
      want: "8 バイトのうち 7 バイトで切れています",
    },
    { name: "1 バイト多いもの", parts: [ttf, rest, [9]], want: "大きさが 8 バイトを超えました" },
  ])("$name は断り、期限を残さない", async ({ parts, status = 200, want }) => {
    serve(chunks(...parts), { status });
    await expect(fetchFont(font, "default", new AbortController())).rejects.toThrow(want);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("大きすぎるものは、続きを待たずに止める", async () => {
    serve((body) => body.enqueue(new Uint8Array(9)));
    const abort = new AbortController();
    await expect(fetchFont(font, "default", abort)).rejects.toThrow("8 バイトを超えました");
    expect(abort.signal.aborted).toBe(true);
  });

  it("中身のない応答は断り、期限を残さない", async () => {
    vi.stubGlobal("fetch", async () => new Response(null));
    await expect(fetchFont(font, "default", new AbortController())).rejects.toThrow("HTTP 200");
    expect(vi.getTimerCount()).toBe(0);
  });

  it("通信の失敗はそのまま投げる", async () => {
    vi.stubGlobal("fetch", async () => {
      throw new TypeError("Failed to fetch");
    });
    await expect(fetchFont(font, "default", new AbortController())).rejects.toThrow(
      "Failed to fetch",
    );
    expect(vi.getTimerCount()).toBe(0);
  });
});

describe("進まないときの期限", () => {
  it.each([
    { ms: 14_999, stopped: false },
    { ms: 15_000, stopped: true },
  ])("応答が $ms ms 来なければ、止めるのは $stopped", async ({ ms, stopped }) => {
    vi.stubGlobal("fetch", () => Promise.withResolvers<Response>().promise);
    const abort = new AbortController();
    fetchFont(font, "default", abort);
    await vi.advanceTimersByTimeAsync(ms);
    expect(abort.signal.aborted).toBe(stopped);
    expect(abort.signal.reason?.message).toBe(
      stopped ? "15 秒進まなかったため止めました" : undefined,
    );
  });

  it("少しずつでも届くあいだは止めず、届かなくなったら止める", async () => {
    let body: Stream | undefined;
    serve((controller) => {
      body = controller;
    });
    const abort = new AbortController();
    const settled = vi.fn<(error: Error) => void>();
    // oxlint-disable-next-line promise/prefer-await-to-then -- 時計を進めるあいだに失敗を受け取る
    fetchFont(font, "default", abort).catch(settled);
    for (const byte of ttf) {
      // oxlint-disable-next-line eslint/no-await-in-loop -- 時計を順に進める
      await vi.advanceTimersByTimeAsync(14_000);
      body?.enqueue(new Uint8Array([byte]));
    }
    await vi.advanceTimersByTimeAsync(14_999);
    expect(abort.signal.aborted).toBe(false);
    await vi.advanceTimersByTimeAsync(1);
    expect(settled.mock.calls).toStrictEqual([[new Error("15 秒進まなかったため止めました")]]);
  });
});
