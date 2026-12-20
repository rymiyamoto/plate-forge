import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { WorkerResponse } from "../src/core/types";

// import も export もないスクリプトなので、Worker のグローバルを偽物にしてから core.worker.ts を読み込んで動かす。
// 型の検査は tsconfig.worker.json でするので、ここでは文字列で import する
const workerPath = "../src/worker/core.worker.ts";

const magic = [0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00];
// memory を 1 ページ持って "memory" の名前で書き出すだけのモジュール
const withMemory = new Uint8Array([
  ...magic,
  0x05,
  0x03,
  0x01,
  0x00,
  0x01,
  0x07,
  0x0a,
  0x01,
  0x06,
  0x6d,
  0x65,
  0x6d,
  0x6f,
  0x72,
  0x79,
  0x02,
  0x00,
]);

type Generate = (paramsJSON: string, svg?: Uint8Array) => unknown;

interface Env {
  posted: { msg: WorkerResponse; transfer: Transferable[] }[];
  generate: Generate;
  exited: boolean;
  memory?: WebAssembly.Memory;
  importScripts: () => void;
  fetch: () => Promise<Response>;
}

let env: Env;
const g = globalThis as Record<string, unknown>;

function plate(positions: Float32Array) {
  return { parts: [{ name: "base", filament: 1, positions }], warnings: [] };
}

beforeEach(() => {
  env = {
    posted: [],
    exited: false,
    generate: () => plate(new Float32Array([1, 2, 3])),
    importScripts: () => {
      g.Go = class {
        importObject = {};
        get exited() {
          return env.exited;
        }
        run(instance: WebAssembly.Instance) {
          const mem = instance.exports.memory;
          if (mem instanceof WebAssembly.Memory) env.memory = mem;
          g.plateForge = {
            version: () => "test",
            generate: (j: string, s?: Uint8Array) => env.generate(j, s),
          };
          return new Promise(() => {});
        }
      };
    },
    fetch: async () => new Response(new Uint8Array(magic)),
  };
  g.self = globalThis;
  g.postMessage = (msg: WorkerResponse, transfer: Transferable[] = []) =>
    env.posted.push({ msg, transfer });
  g.importScripts = () => env.importScripts();
  vi.stubGlobal("fetch", () => env.fetch());
  vi.resetModules();
});

afterEach(() => {
  for (const k of ["self", "postMessage", "importScripts", "Go", "plateForge", "onmessage"])
    delete g[k];
  vi.unstubAllGlobals();
});

async function load(): Promise<WorkerResponse> {
  await import(/* @vite-ignore */ workerPath);
  await vi.waitFor(() => {
    if (!env.posted.some((p) => p.msg.kind === "ready" || p.msg.kind === "init-error"))
      throw new Error("waiting");
  });
  return env.posted.find((p) => p.msg.kind === "ready" || p.msg.kind === "init-error")!.msg;
}

function send(widthMm: unknown = 100) {
  env.posted = [];
  const onmessage = g.onmessage as (ev: { data: unknown }) => void;
  onmessage({ data: { kind: "generate", id: 7, paramsJSON: JSON.stringify({ widthMm }) } });
  return env.posted.map((p) => p.msg);
}

describe("読み込み", () => {
  it("WASM を読めたら ready を送る", async () => {
    expect(await load()).toEqual({ kind: "ready", version: "test" });
    expect(env.posted.some((p) => p.msg.kind === "progress")).toBe(true);
  });

  it.each([
    {
      name: "SPA のフォールバックの index.html はマジックバイトで弾く",
      arrange: () => {
        env.fetch = async () =>
          new Response("<!doctype html>", { headers: { "Content-Type": "text/html" } });
      },
      pattern: /WASM ではありません（Content-Type: text\/html）.*make web-wasm/,
    },
    {
      name: "4 バイトより短い応答も弾く",
      arrange: () => {
        env.fetch = async () => new Response(new Uint8Array([0x00, 0x61]));
      },
      pattern: /WASM ではありません/,
    },
    {
      name: "HTTP のエラーを返す",
      arrange: () => {
        env.fetch = async () => new Response("nf", { status: 404 });
      },
      pattern: /HTTP 404/,
    },
    {
      name: "wasm_exec.js を読めなければ手がかりを付けて返す",
      arrange: () => {
        env.importScripts = () => {
          throw new Error("NetworkError");
        };
      },
      pattern: /wasm_exec\.js を読み込めませんでした.*make web-wasm/,
    },
  ])("$name", async ({ arrange, pattern }) => {
    arrange();
    const msg = await load();
    expect(msg.kind).toBe("init-error");
    expect(msg.kind === "init-error" && msg.message).toMatch(pattern);
  });

  // 4 バイトの \0asm だけなら検査を通り、instantiate で落ちる
  it.each([
    { name: "3 バイト", body: magic.slice(0, 3), notWasm: true },
    { name: "4 バイトの \\0asm だけ", body: magic.slice(0, 4), notWasm: false },
  ])(
    "マジックバイトの下限: $name なら WASM でないとするのは $notWasm",
    async ({ body, notWasm }) => {
      env.fetch = async () => new Response(new Uint8Array(body));
      const msg = await load();
      expect(msg.kind).toBe("init-error");
      expect(msg.kind === "init-error" && msg.message.includes("WASM ではありません")).toBe(
        notWasm,
      );
    },
  );

  it("圧縮された応答では Content-Length を上限に使わない", async () => {
    env.fetch = async () =>
      new Response(withMemory, {
        headers: { "Content-Encoding": "gzip", "Content-Length": "10" },
      });
    expect(await load()).toEqual({ kind: "ready", version: "test" });
  });

  it("Content-Length が 8 MiB より大きくても 8 MiB で止める", async () => {
    let sent = 0;
    env.fetch = async () =>
      new Response(
        new ReadableStream({
          pull(c) {
            if (sent >= 16 << 20) return c.error(new Error("テストのストリームが 16 MiB に達した"));
            sent += 1 << 20;
            c.enqueue(new Uint8Array(1 << 20));
          },
        }),
        { headers: { "Content-Length": String(100 << 20) } },
      );
    const msg = await load();
    expect(msg.kind === "init-error" && msg.message).toContain(`${8 * 1024 * 1024} バイト`);
  });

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
  const tooLarge = (n: number) => `大きすぎます（${n} バイトを超えました）`;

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

  // 2 つ目のかたまりが 1 つ目から gap ms 後に届く。最後の 1 回は読み終わりに必ず送る
  it.each([
    { gap: 0, sent: false },
    { gap: 125, sent: false },
    { gap: 249, sent: false },
    { gap: 250, sent: true },
    { gap: 251, sent: true },
  ])("2 つ目のかたまりが $gap ms 後なら progress を送るのは $sent", async ({ gap, sent }) => {
    const times = [0, gap];
    vi.spyOn(performance, "now").mockImplementation(() => times.shift() ?? gap);
    let n = 0;
    env.fetch = async () =>
      new Response(
        new ReadableStream({
          pull(c) {
            if (n === 2) return c.close();
            c.enqueue(n++ === 0 ? new Uint8Array(magic) : new Uint8Array(10));
          },
        }),
      );
    await load();
    vi.restoreAllMocks();
    const loaded = env.posted.flatMap((p) => (p.msg.kind === "progress" ? [p.msg.loaded] : []));
    expect(loaded).toEqual(sent ? [8, 18, 18] : [8, 18]);
  });

  it("最初のかたまりから progress を送る", async () => {
    let calls = 0;
    vi.spyOn(performance, "now").mockImplementation(() => calls++);
    let n = 0;
    env.fetch = async () =>
      new Response(
        new ReadableStream({
          pull(c) {
            if (n === 2) return c.close();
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
            if (n === 4) return c.close();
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
            if (sent >= 16 << 20) return c.error(new Error("テストのストリームが 16 MiB に達した"));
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
    const msgs = send();
    expect(msgs.map((m) => m.kind)).toEqual(["started", "result"]);
    expect(env.posted[1]!.transfer).toHaveLength(1);
  });

  const exitedWith = (ret: unknown) => () => {
    env.exited = true;
    return ret;
  };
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
    expect(msgs.map((m) => m.kind)).toEqual(["started", want.kind]);
    expect(msgs[1]).toMatchObject({ ...want, id: 7 });
  });

  it("WASM のメモリのビューはコピーして転送する", async () => {
    env.fetch = async () => new Response(withMemory);
    await load();
    expect(env.memory).toBeInstanceOf(WebAssembly.Memory);
    env.generate = () => plate(new Float32Array(env.memory!.buffer, 0, 3));
    const [, res] = send();
    expect(res?.kind).toBe("result");
    const positions = res?.kind === "result" ? res.result.parts[0]!.positions : undefined;
    expect(positions?.buffer).not.toBe(env.memory!.buffer);
    expect(env.posted[1]!.transfer).not.toContain(env.memory!.buffer);
  });
});
