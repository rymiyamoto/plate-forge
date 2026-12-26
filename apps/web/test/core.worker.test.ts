import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import type { WorkerResponse } from "../src/core/protocol";

// import も export もないスクリプトなので、Worker のグローバルを偽物にしてから core.worker.ts を読み込んで動かす。
// 型の検査は tsconfig.worker.json でするので、ここでは文字列で import する
const workerPath = "../src/worker/core.worker.ts";

const magic = [0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00];
// memory を 1 ページ持って "memory" の名前で書き出すだけのモジュール。バイト列はセクション（memory、export）ごとに 1 行にする
// oxfmt-ignore
const withMemory = new Uint8Array([
  ...magic,
  0x05, 0x03, 0x01, 0x00, 0x01,
  0x07, 0x0a, 0x01, 0x06, 0x6d, 0x65, 0x6d, 0x6f, 0x72, 0x79, 0x02, 0x00,
]);

type Generate = (paramsJSON: string, logo?: Uint8Array) => unknown;

interface Env {
  posted: { msg: WorkerResponse; transfer: Transferable[] }[];
  generate: Generate;
  export: (format: string, paramsJSON: string, logo?: Uint8Array) => unknown;
  setFont: (font: Uint8Array) => unknown;
  exited: boolean;
  memory?: WebAssembly.Memory;
  importScripts: () => void;
  fetch: () => Promise<Response>;
  // Go の run が置くかどうか、run が reject する値
  setsCore: boolean;
  runError?: Error;
}

let env: Env;
// importScripts と fetch に渡された URL
let requested: string[];
const g = globalThis as Record<string, unknown>;

function plate(positions: Float32Array) {
  return { parts: [{ name: "base", filament: 1, positions }], warnings: [] };
}

const tooLarge = (n: number) => `大きすぎます（${n} バイトを超えました）`;

// generate のあいだに Go のプログラムが終わったことにする
const exitedWith = (ret: unknown) => () => {
  env.exited = true;
  return ret;
};

function memoryBuffer() {
  if (!env.memory) {
    throw new Error("WASM のメモリを受け取っていない");
  }
  return env.memory.buffer;
}

beforeEach(() => {
  requested = [];
  env = {
    posted: [],
    exited: false,
    generate: () => plate(new Float32Array([1, 2, 3])),
    export: () => ({ data: new Uint8Array([1, 2, 3]) }),
    setFont: () => ({}),
    importScripts: () => {
      g.Go = class {
        importObject = {};
        get exited() {
          return env.exited;
        }
        run(instance: WebAssembly.Instance) {
          const mem = instance.exports.memory ?? instance.exports.mem;
          if (mem instanceof WebAssembly.Memory) {
            env.memory = mem;
          }
          if (env.runError) {
            return Promise.reject(env.runError);
          }
          if (!env.setsCore) {
            return Promise.withResolvers<never>().promise;
          }
          g.plateForge = {
            version: () => "test",
            generate: (j: string, s?: Uint8Array) => env.generate(j, s),
            export: (f: string, j: string, s?: Uint8Array) => env.export(f, j, s),
            setFont: (f: Uint8Array) => env.setFont(f),
          };
          return Promise.withResolvers<never>().promise;
        }
      };
    },
    fetch: async () => new Response(new Uint8Array(magic)),
    setsCore: true,
  };
  g.self = globalThis;
  g.postMessage = (msg: WorkerResponse, transfer: Transferable[] = []) =>
    env.posted.push({ msg, transfer });
  g.importScripts = (url: string) => {
    requested.push(url);
    env.importScripts();
  };
  vi.stubGlobal("fetch", (url: string) => {
    requested.push(url);
    return env.fetch();
  });
  vi.resetModules();
});

afterEach(() => {
  for (const k of ["self", "postMessage", "importScripts", "Go", "plateForge", "onmessage"]) {
    Reflect.deleteProperty(g, k);
  }
  vi.unstubAllGlobals();
});

async function load(): Promise<WorkerResponse> {
  await import(/* @vite-ignore */ workerPath);
  await vi.waitFor(() => {
    if (!env.posted.some((p) => p.msg.kind === "ready" || p.msg.kind === "init-error")) {
      throw new Error("waiting");
    }
  });
  const done = env.posted.find((p) => p.msg.kind === "ready" || p.msg.kind === "init-error");
  if (!done) {
    throw new Error("ready も init-error も届いていない");
  }
  return done.msg;
}

function send(widthMm: unknown = 100) {
  env.posted = [];
  const onmessage = g.onmessage as (ev: { data: unknown }) => void;
  onmessage({ data: { kind: "generate", id: 7, paramsJSON: JSON.stringify({ widthMm }) } });
  return env.posted.map((p) => p.msg);
}

const loadHints = [
  "開発中なら make web-wasm で apps/web/public/wasm を作ってから再試行してください",
  "公開版なら、しばらく待ってから再試行するか、ページを再読み込みしてください",
];

describe("読み込み", () => {
  it("WASM を読めたら ready を送る", async () => {
    await expect(load()).resolves.toStrictEqual({ kind: "ready", version: "test" });
    expect(env.posted.some((p) => p.msg.kind === "progress")).toBe(true);
  });

  it.each([
    {
      name: "SPA のフォールバックの index.html はマジックバイトで弾く",
      arrange: () => {
        env.fetch = async () =>
          new Response("<!doctype html>", { headers: { "Content-Type": "text/html" } });
      },
      pattern: /WASM ではありません（Content-Type: text\/html）$/u,
      hints: loadHints,
    },
    {
      name: "4 バイトより短い応答も弾く",
      arrange: () => {
        env.fetch = async () => new Response(new Uint8Array([0x00, 0x61]));
      },
      pattern: /WASM ではありません/u,
      hints: loadHints,
    },
    {
      name: "HTTP のエラーを返す",
      arrange: () => {
        env.fetch = async () => new Response("nf", { status: 404 });
      },
      pattern: /HTTP 404/u,
      hints: loadHints,
    },
    {
      name: "Error でない失敗も文字列にして返す",
      arrange: () => {
        // oxlint-disable-next-line eslint/prefer-promise-reject-errors -- Error でない失敗の扱いを確かめる
        env.fetch = () => Promise.reject("offline");
      },
      pattern: /core\.wasm を取得できませんでした（offline）/u,
      hints: loadHints,
    },
    {
      name: "Content-Type がなければ「なし」と返す",
      arrange: () => {
        env.fetch = async () => new Response(new Uint8Array([0x3c, 0x21, 0x64, 0x6f]));
      },
      pattern: /WASM ではありません（Content-Type: なし）/u,
      hints: loadHints,
    },
    {
      name: "wasm_exec.js を読めなければ手がかりを付けて返す",
      arrange: () => {
        env.importScripts = () => {
          throw new Error("NetworkError");
        };
      },
      pattern: /wasm_exec\.js を読み込めませんでした（NetworkError）$/u,
      hints: loadHints,
    },
    {
      name: "wasm_exec.js が Go を定義しなければ返す",
      arrange: () => {
        env.importScripts = () => {};
      },
      pattern: /wasm_exec\.js が Go を定義しませんでした/u,
      hints: [],
    },
    {
      name: "Go の run が投げたら返す",
      arrange: () => {
        env.runError = new Error("_start で落ちた");
      },
      pattern: /コアの読み込みに失敗しました: _start で落ちた/u,
      hints: [],
    },
    {
      name: "Go の run が空の文で投げたら見出しだけを返す",
      arrange: () => {
        // oxlint-disable-next-line unicorn/error-message -- 文が空のときを確かめる
        env.runError = new Error("");
      },
      pattern: /^コアの読み込みに失敗しました$/u,
      hints: [],
    },
    {
      name: "Go の run が空白だけの文で投げたら見出しだけを返す",
      arrange: () => {
        env.runError = new Error(" ");
      },
      pattern: /^コアの読み込みに失敗しました$/u,
      hints: [],
    },
    {
      name: "Go の run の文の前後の空白は落とす",
      arrange: () => {
        env.runError = new Error(" _start で落ちた ");
      },
      pattern: /^コアの読み込みに失敗しました: _start で落ちた$/u,
      hints: [],
    },
    {
      name: "Go の run が文の無い TypeError を投げたら名前を返す",
      arrange: () => {
        // oxlint-disable-next-line unicorn/error-message -- 文が空のときを確かめる
        env.runError = new TypeError("");
      },
      pattern: /^コアの読み込みに失敗しました: TypeError$/u,
      hints: [],
    },
    {
      name: "コアが plateForge を置かなければ返す",
      arrange: () => {
        env.setsCore = false;
      },
      pattern: /plateForge を置きませんでした/u,
      hints: [],
    },
  ])("$name", async ({ arrange, pattern, hints }) => {
    arrange();
    const msg = await load();
    expect(msg.kind).toBe("init-error");
    expect(msg.kind === "init-error" && msg.message).toMatch(pattern);
    expect(msg.kind === "init-error" && msg.hints).toStrictEqual(hints);
  });

  const flip = (i: number) => magic.map((b, j) => (j === i ? b ^ 0xff : b));

  // 4 バイトの \0asm だけなら検査を通り、instantiate で落ちる
  it.each([
    { name: "0 バイト", body: [], notWasm: true },
    { name: "3 バイト", body: magic.slice(0, 3), notWasm: true },
    { name: String.raw`4 バイトの \0asm だけ`, body: magic.slice(0, 4), notWasm: false },
    { name: "1 バイト目だけ違う", body: flip(0), notWasm: true },
    { name: "2 バイト目だけ違う", body: flip(1), notWasm: true },
    { name: "3 バイト目だけ違う", body: flip(2), notWasm: true },
    { name: "4 バイト目だけ違う", body: flip(3), notWasm: true },
  ])("マジックバイト: $name なら WASM でないとするのは $notWasm", async ({ body, notWasm }) => {
    env.fetch = async () => new Response(new Uint8Array(body));
    const msg = await load();
    expect(msg.kind).toBe("init-error");
    expect(msg.kind === "init-error" && msg.message.includes("WASM ではありません")).toBe(notWasm);
  });

  it.each([
    { name: "すぐ決着する", cancel: async () => {} },
    { name: "決着しない", cancel: () => Promise.withResolvers<never>().promise },
    {
      name: "失敗する",
      cancel: async () => {
        throw new Error("x");
      },
    },
  ])(
    "Content-Length が 8 MiB より大きくても 8 MiB で止める（取り消しが $name）",
    async ({ cancel }) => {
      let sent = 0;
      env.fetch = async () =>
        new Response(
          new ReadableStream({
            cancel,
            pull(c) {
              if (sent >= 16 << 20) {
                return c.error(new Error("テストのストリームが 16 MiB に達した"));
              }
              sent += 1 << 20;
              c.enqueue(new Uint8Array(1 << 20));
            },
          }),
          { headers: { "Content-Length": String(100 << 20) } },
        );
      const msg = await load();
      expect(msg.kind === "init-error" && msg.message).toContain(`${8 * 1024 * 1024} バイト`);
    },
  );

  function noBody(total: number, headers: Record<string, string> = {}) {
    let read = false;
    const res = {
      ok: true,
      status: 200,
      body: null,
      headers: new Headers(headers),
      arrayBuffer: async () => {
        read = true;
        const buf = new Uint8Array(total);
        buf.set(magic);
        return buf.buffer;
      },
    };
    return { res: res as unknown as Response, wasRead: () => read };
  }

  const limit = 8 * 1024 * 1024;

  it.each([
    { name: "中ほど", total: limit / 2, over: false },
    { name: "上限の 1 バイト下", total: limit - 1, over: false },
    { name: "上限ちょうど", total: limit, over: false },
    { name: "上限の 1 バイト上", total: limit + 1, over: true },
    { name: "上限を大きく超える", total: magic.length + (9 << 20), over: true },
  ])(
    "body のない応答で読んだ大きさが $name なら、上限を超えたのは $over",
    async ({ total, over }) => {
      env.fetch = async () => noBody(total).res;
      const msg = await load();
      expect(msg.kind === "init-error" && msg.message.includes(tooLarge(limit))).toBe(over);
    },
  );

  it.each([
    { name: "中ほど", length: limit / 2, read: true },
    { name: "上限の 1 バイト下", length: limit - 1, read: true },
    { name: "上限ちょうど", length: limit, read: true },
    { name: "上限の 1 バイト上", length: limit + 1, read: false },
    { name: "上限を大きく超える", length: 9 << 20, read: false },
  ])("body のない応答で Content-Length が $name なら、読むのは $read", async ({ length, read }) => {
    const r = noBody(magic.length, { "Content-Length": String(length) });
    env.fetch = async () => r.res;
    const msg = await load();
    expect(r.wasRead()).toBe(read);
    expect(msg.kind === "init-error" && msg.message.includes(tooLarge(limit))).toBe(!read);
  });

  it.each([
    { name: "最小の 8 バイト", length: 16, total: 8, over: false },
    { name: "中ほど", length: 16, total: 12, over: false },
    { name: "1 バイト下", length: 16, total: 15, over: false },
    { name: "ちょうど", length: 16, total: 16, over: false },
    { name: "1 バイト上", length: 16, total: 17, over: true },
    { name: "大きく超える", length: 10, total: 108, over: true },
  ])(
    "Content-Length の $length バイトに対して読んだ大きさが $name なら、超えたのは $over",
    async ({ length, total, over }) => {
      const body = new Uint8Array(total);
      body.set(magic);
      env.fetch = async () => new Response(body, { headers: { "Content-Length": String(length) } });
      const msg = await load();
      expect(msg.kind === "init-error" && msg.message.includes(tooLarge(length))).toBe(over);
    },
  );

  it("読んだ大きさが Content-Length を超えたら、残りを取り消して上限を超えたと返す", async () => {
    const body = new Uint8Array(17);
    body.set(magic);
    let cancels = 0;
    // 閉じずに置き、取り消さなければ次のかたまりを待ち続けるかたちにする
    const stream = new ReadableStream<Uint8Array>({
      start: (c) => c.enqueue(body),
      cancel: () => {
        cancels++;
      },
    });
    env.fetch = async () => new Response(stream, { headers: { "Content-Length": "16" } });
    const msg = await load();
    expect(msg.kind === "init-error" && msg.message.includes(tooLarge(16))).toBe(true);
    expect(cancels).toBe(1);
  });

  // 圧縮されていると Content-Length は圧縮後の大きさなので上限に使わない
  it.each([
    { name: "なし", headers: {} as Record<string, string>, over: true },
    { name: "identity", headers: { "Content-Encoding": "identity" }, over: true },
    { name: "gzip", headers: { "Content-Encoding": "gzip" }, over: false },
  ])(
    "Content-Encoding が $name なら Content-Length の 10 バイトを超えたとするのは $over",
    async ({ headers, over }) => {
      env.fetch = async () =>
        new Response(withMemory, { headers: { ...headers, "Content-Length": "10" } });
      const msg = await load();
      expect(msg.kind === "init-error" && msg.message.includes(tooLarge(10))).toBe(over);
      expect(msg.kind).toBe(over ? "init-error" : "ready");
    },
  );

  // 2 つ目のかたまりが 1 つ目から gap ms 後に届く。最後の 1 回は読み終わりに必ず送る
  it.each([
    { gap: 0, sent: false },
    { gap: 125, sent: false },
    { gap: 249, sent: false },
    { gap: 250, sent: true },
    { gap: 251, sent: true },
  ])("2 つ目のかたまりが $gap ms 後なら progress を送るのは $sent", async ({ gap, sent }) => {
    vi.spyOn(performance, "now").mockReturnValueOnce(0).mockReturnValue(gap);
    let n = 0;
    env.fetch = async () =>
      new Response(
        new ReadableStream({
          pull(c) {
            if (n === 2) {
              return c.close();
            }
            c.enqueue(n++ === 0 ? new Uint8Array(magic) : new Uint8Array(10));
          },
        }),
      );
    await load();
    vi.restoreAllMocks();
    const loaded = env.posted.flatMap((p) => (p.msg.kind === "progress" ? [p.msg.loaded] : []));
    expect(loaded).toStrictEqual(sent ? [8, 18, 18] : [8, 18]);
  });

  it("最初のかたまりから progress を送る", async () => {
    let calls = 0;
    vi.spyOn(performance, "now").mockImplementation(() => calls++);
    let n = 0;
    env.fetch = async () =>
      new Response(
        new ReadableStream({
          pull(c) {
            if (n === 2) {
              return c.close();
            }
            c.enqueue(n++ === 0 ? new Uint8Array(magic) : new Uint8Array(10));
          },
        }),
      );
    await load();
    vi.restoreAllMocks();
    const loaded = env.posted.flatMap((p) => (p.msg.kind === "progress" ? [p.msg.loaded] : []));
    expect(loaded[0]).toBe(magic.length);
  });

  it("時計が戻っても progress を送り続ける", async () => {
    // 呼ぶたびに 300 ms 進む。Date.now だけは 2 回目から 1 時間戻る
    let calls = 0;
    vi.spyOn(performance, "now").mockImplementation(() => ++calls * 300);
    let wallCalls = 0;
    vi.spyOn(Date, "now").mockImplementation(
      () => 1e12 + ++wallCalls * 300 - (wallCalls > 1 ? 3_600_000 : 0),
    );
    let n = 0;
    env.fetch = async () =>
      new Response(
        new ReadableStream({
          pull(c) {
            if (n === 4) {
              return c.close();
            }
            c.enqueue(n++ === 0 ? new Uint8Array(magic) : new Uint8Array(10));
          },
        }),
      );
    await load();
    vi.restoreAllMocks();
    expect(env.posted.filter((p) => p.msg.kind === "progress").length).toBeGreaterThanOrEqual(4);
  });

  it("Content-Length がなければ 8 MiB で止める", async () => {
    let sent = 0;
    env.fetch = async () =>
      new Response(
        new ReadableStream({
          pull(c) {
            // 上限が効かなくても溜め続けないよう、16 MiB に達したらこちらで打ち切る
            if (sent >= 16 << 20) {
              return c.error(new Error("テストのストリームが 16 MiB に達した"));
            }
            sent += 1 << 20;
            c.enqueue(new Uint8Array(1 << 20));
          },
        }),
      );
    const msg = await load();
    expect(msg.kind === "init-error" && msg.message).toContain(`${8 * 1024 * 1024} バイト`);
    expect(sent).toBeLessThanOrEqual(10 << 20);
  });
});

describe("生成", () => {
  it("started を先に送り、結果の positions を転送する", async () => {
    await load();
    const positions = new Float32Array([1, 2, 3]);
    env.generate = () => plate(positions);
    const msgs = send();
    expect(msgs.map((m) => m.kind)).toStrictEqual(["started", "result"]);
    expect(env.posted[0]?.transfer).toStrictEqual([]);
    // WASM のメモリでないビューはコピーせずに転送する
    expect(env.posted[1]?.transfer).toStrictEqual([positions.buffer]);
    const [, res] = msgs;
    expect(res?.kind === "result" && res.result.parts[0]?.positions).toBe(positions);
  });

  it("決まった場所から wasm_exec.js と core.wasm を読み、ready は何も転送しない", async () => {
    await expect(load()).resolves.toStrictEqual({ kind: "ready", version: "test" });
    expect(requested).toStrictEqual(["/wasm/wasm_exec.js", "/wasm/core.wasm"]);
    expect(env.posted.find((p) => p.msg.kind === "ready")?.transfer).toStrictEqual([]);
  });

  it.each([
    { name: "あれば写す", colorChange: { heightMm: 2.8, gcode: "G" }, extra: { x: 1 } },
    { name: "なければ付けない", colorChange: undefined, extra: {} },
  ])("色替えが$name", async ({ colorChange, extra }) => {
    await load();
    const ret = plate(new Float32Array(3));
    env.generate = () =>
      colorChange ? { ...ret, colorChange: { ...colorChange, ...extra } } : ret;
    const [, res] = send();
    expect(res?.kind === "result" && res.result).toStrictEqual({
      ...ret,
      ...(colorChange && { colorChange }),
    });
  });

  it.each([
    {
      name: "戻り値の error は入力エラー",
      generate: () => ({ error: "generate: invalid params: widthMm must be a number" }),
      want: { kind: "input-error", message: "generate: invalid params: widthMm must be a number" },
    },
    {
      name: "接頭辞のあとにコロンが続かない error は入力エラー",
      generate: () => ({ error: "generate: internal errors in params" }),
      want: { kind: "input-error", message: "generate: internal errors in params" },
    },
    {
      name: "go.exited なら、戻り値が入力エラーでも panic",
      generate: exitedWith({ error: "generate: invalid params: widthMm must be a number" }),
      want: { kind: "panic", message: expect.stringContaining("Go のプログラムが終了しました") },
    },
    {
      name: "generate: internal error: で始まる error は panic",
      generate: () => ({ error: "generate: internal error: index out of range" }),
      want: { kind: "panic", message: "generate: internal error: index out of range" },
    },
    {
      name: "例外は種類の名前を付けて panic",
      generate: () => {
        throw new WebAssembly.RuntimeError("unreachable");
      },
      want: { kind: "panic", message: "RuntimeError: unreachable" },
    },
    {
      name: "正しい形の結果でも go.exited なら panic",
      generate: exitedWith(plate(new Float32Array([1, 2, 3]))),
      want: { kind: "panic", message: expect.stringContaining("Go のプログラムが終了しました") },
    },
    {
      name: "parts が配列でなければ panic",
      generate: () => ({ parts: null, warnings: [] }),
      want: { kind: "panic", message: "コアの戻り値の形が想定と違います" },
    },
    {
      name: "warnings が配列でなければ panic",
      generate: () => ({ parts: [], warnings: null }),
      want: { kind: "panic", message: "コアの戻り値の形が想定と違います" },
    },
    {
      name: "空白だけの文の例外は種類の名前だけで panic",
      generate: () => {
        throw new TypeError(" ");
      },
      want: { kind: "panic", message: "TypeError" },
    },
    {
      name: "null の戻り値は panic",
      generate: () => null,
      want: { kind: "panic", message: "コアの戻り値の形が想定と違います" },
    },
    {
      name: "undefined の戻り値は panic",
      generate: () => {},
      want: { kind: "panic", message: "コアの戻り値の形が想定と違います" },
    },
    {
      name: "オブジェクトでない戻り値は panic",
      generate: () => "x",
      want: { kind: "panic", message: "コアの戻り値の形が想定と違います" },
    },
    {
      name: "戻り値の形が違えば panic",
      generate: () => ({
        parts: [{ name: "base", filament: 1, positions: [1, 2, 3] }],
        warnings: [],
      }),
      want: { kind: "panic", message: expect.stringContaining("Float32Array") },
    },
  ])("$name", async ({ generate, want }) => {
    await load();
    env.generate = generate;
    const msgs = send();
    expect(msgs.map((m) => m.kind)).toStrictEqual(["started", want.kind]);
    expect(msgs[1]).toMatchObject({ ...want, id: 7 });
  });

  it.each([
    {
      name: "知らない種類の要求",
      before: false,
      data: { kind: "nope", id: 7 },
      want: { id: 7, message: "知らない要求: nope" },
    },
    {
      name: "読み込みが終わる前の要求",
      before: true,
      data: { kind: "generate", id: 7, paramsJSON: "{}" },
      want: { id: 7, message: "コアの読み込みが終わる前に要求が来ました" },
    },
    {
      name: "id を読めない要求",
      before: false,
      data: null,
      want: { id: -1, message: expect.stringContaining("TypeError") },
    },
  ])("$name には started を送らず panic を返す", async ({ before, data, want }) => {
    await (before ? import(/* @vite-ignore */ workerPath) : load());
    env.posted = [];
    (g.onmessage as (ev: { data: unknown }) => void)({ data });
    expect(env.posted.map((p) => p.msg)).toStrictEqual([{ kind: "panic", ...want }]);
    // 読み込みを終わらせ、次のテストに持ち越さない
    if (before) {
      await load();
    }
  });

  it("WASM のメモリのビューはコピーして転送する", async () => {
    env.fetch = async () => new Response(withMemory);
    await load();
    expect(env.memory).toBeInstanceOf(WebAssembly.Memory);
    env.generate = () => plate(new Float32Array(memoryBuffer(), 0, 3));
    const [, res] = send();
    expect(res?.kind).toBe("result");
    const positions = res?.kind === "result" ? res.result.parts[0]?.positions : undefined;
    expect(positions?.buffer).not.toBe(memoryBuffer());
    expect(env.posted[1]?.transfer).not.toContain(memoryBuffer());
  });

  // 書き出す名前は TinyGo が memory、標準 Go が mem
  // oxfmt-ignore
  const withMem = new Uint8Array([
    ...magic,
    0x05, 0x03, 0x01, 0x00, 0x01,
    0x07, 0x07, 0x01, 0x03, 0x6d, 0x65, 0x6d, 0x02, 0x00,
  ]);
  const page = 64 * 1024;

  it.each(
    [
      { name: "memory", wasm: withMemory, before: page, after: 3 * page },
      { name: "mem", wasm: withMem, before: page, after: 3 * page },
      { name: "なし", wasm: new Uint8Array(magic), before: 0, after: 0 },
    ].flatMap((c) => [
      { ...c, kind: "result", ret: plate(new Float32Array(3)) },
      { ...c, kind: "input-error", ret: { error: "generate: x" } },
    ]),
  )(
    "書き出したメモリの名前が $name のとき、$kind に生成のあとのメモリの大きさを付ける",
    async ({ wasm, before, after, kind, ret }) => {
      env.fetch = async () => new Response(wasm);
      await load();
      env.generate = () => ret;
      expect(send()[1]).toMatchObject({ kind, memoryBytes: before });
      env.generate = () => {
        env.memory?.grow(2);
        return ret;
      };
      expect(send()[1]).toMatchObject({ kind, memoryBytes: after });
    },
  );
});

function sendExport(logo?: Uint8Array) {
  env.posted = [];
  const data = { kind: "export", id: 8, format: "3mf", paramsJSON: "{}", logo };
  (g.onmessage as (ev: { data: unknown }) => void)({ data });
  return env.posted.map((p) => p.msg);
}

describe("書き出し", () => {
  const wrongShape = "書き出したファイルが Uint8Array ではありません";

  it("形式と入力をコアに渡し、バイト列を写さずに転送する", async () => {
    await load();
    const data = new Uint8Array([1, 2, 3]);
    const logo = new Uint8Array([9]);
    const got: unknown[][] = [];
    env.export = (...args) => {
      got.push(args);
      return { data };
    };
    expect(sendExport(logo)).toStrictEqual([
      { kind: "started", id: 8 },
      { kind: "exported", id: 8, data, memoryBytes: 0 },
    ]);
    expect(got).toStrictEqual([["3mf", "{}", logo]]);
    expect(env.posted.map((p) => p.transfer)).toStrictEqual([[], [data.buffer]]);
    const res = env.posted[1]?.msg;
    expect(res?.kind === "exported" && res.data).toBe(data);
  });

  it("WASM のメモリのビューはコピーして転送し、メモリの大きさを付ける", async () => {
    env.fetch = async () => new Response(withMemory);
    await load();
    new Uint8Array(memoryBuffer()).set([4, 5, 6]);
    env.export = () => ({ data: new Uint8Array(memoryBuffer(), 0, 3) });
    const [, res] = sendExport();
    expect(res).toStrictEqual({
      kind: "exported",
      id: 8,
      data: new Uint8Array([4, 5, 6]),
      memoryBytes: 64 * 1024,
    });
    expect(res?.kind === "exported" && res.data.buffer).not.toBe(memoryBuffer());
    expect(env.posted[1]?.transfer).not.toContain(memoryBuffer());
  });

  it.each([
    {
      name: "戻り値の error は入力エラー",
      run: () => ({ error: "generate: x" }),
      want: { kind: "input-error", message: "generate: x", memoryBytes: 0 },
    },
    {
      name: "内部エラーは panic",
      run: () => ({ error: "generate: internal error: x" }),
      want: { kind: "panic", message: "generate: internal error: x" },
    },
    {
      name: "例外は panic",
      run: () => {
        throw new WebAssembly.RuntimeError("unreachable");
      },
      want: { kind: "panic", message: "RuntimeError: unreachable" },
    },
    {
      name: "go.exited なら panic",
      run: exitedWith({ data: new Uint8Array(1) }),
      want: { kind: "panic", message: expect.stringContaining("Go のプログラムが終了しました") },
    },
    { name: "null は panic", run: () => null, want: { kind: "panic", message: wrongShape } },
    { name: "data なしは panic", run: () => ({}), want: { kind: "panic", message: wrongShape } },
    {
      name: "data が配列なら panic",
      run: () => ({ data: [1] }),
      want: { kind: "panic", message: wrongShape },
    },
  ])("$name", async ({ run, want }) => {
    await load();
    env.export = run;
    expect(sendExport()).toStrictEqual([
      { kind: "started", id: 8 },
      { ...want, id: 8 },
    ]);
  });
});

describe("フォント", () => {
  const font = new Uint8Array([1]);

  function sendWithFont(kind: "generate" | "export") {
    env.posted = [];
    const data = { kind, id: 9, format: "stl", paramsJSON: "{}", font };
    (g.onmessage as (ev: { data: unknown }) => void)({ data });
    return env.posted.map((p) => p.msg);
  }

  it.each([
    { kind: "generate", done: "result" },
    { kind: "export", done: "exported" },
  ] as const)("$kind に付いていれば、先に渡してから作る", async ({ kind, done }) => {
    await load();
    const order: unknown[] = [];
    env.setFont = (f) => {
      order.push(f);
      return {};
    };
    const { generate, export: write } = env;
    env.generate = (...args) => {
      order.push("generate");
      return generate(...args);
    };
    env.export = (...args) => {
      order.push("export");
      return write(...args);
    };
    expect(sendWithFont(kind).map((m) => [m.kind, "id" in m && m.id])).toStrictEqual([
      ["started", 9],
      ["font-set", 9],
      [done, 9],
    ]);
    expect(order).toStrictEqual([font, kind]);
  });

  it("付いていなければ渡さない", async () => {
    await load();
    const setFont = vi.spyOn(env, "setFont");
    expect(send().map((m) => m.kind)).toStrictEqual(["started", "result"]);
    expect(setFont).not.toHaveBeenCalled();
  });

  it.each([
    {
      name: "読めなければ入力エラー",
      run: () => ({ error: "generate: invalid font: x" }),
      want: { kind: "input-error", message: "generate: invalid font: x", memoryBytes: 0 },
    },
    {
      name: "内部エラーは panic",
      run: () => ({ error: "generate: internal error: x" }),
      want: { kind: "panic", message: "generate: internal error: x" },
    },
    {
      name: "go.exited なら panic",
      run: exitedWith({}),
      want: { kind: "panic", message: "Go のプログラムが終了しました（panic）" },
    },
  ])("$nameにし、渡したとは知らせず、作りもしない", async ({ run, want }) => {
    await load();
    env.setFont = run;
    const generate = vi.spyOn(env, "generate");
    expect(sendWithFont("generate")).toStrictEqual([
      { kind: "started", id: 9 },
      { ...want, id: 9 },
    ]);
    expect(generate).not.toHaveBeenCalled();
  });
});
