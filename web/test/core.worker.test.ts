import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { WorkerResponse } from "../src/core/types";

// core.worker.ts は import も export もないスクリプトなので、Worker のグローバルを偽物にしてから読み込んで動かす。
// 型の検査は tsconfig.worker.json でするので、ここでは文字列で import する
const workerPath = "../src/worker/core.worker.ts";

const magic = [0x00, 0x61, 0x73, 0x6d, 0x01, 0x00, 0x00, 0x00];
// memory を 1 ページ持って "memory" の名前で書き出すだけのモジュール
const withMemory = new Uint8Array([
  ...magic,
  0x05, 0x03, 0x01, 0x00, 0x01,
  0x07, 0x0a, 0x01, 0x06, 0x6d, 0x65, 0x6d, 0x6f, 0x72, 0x79, 0x02, 0x00,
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
          g.plateForge = { version: () => "test", generate: (j: string, s?: Uint8Array) => env.generate(j, s) };
          return new Promise(() => {});
        }
      };
    },
    fetch: async () => new Response(new Uint8Array(magic)),
  };
  g.self = globalThis;
  g.postMessage = (msg: WorkerResponse, transfer: Transferable[] = []) => env.posted.push({ msg, transfer });
  g.importScripts = () => env.importScripts();
  vi.stubGlobal("fetch", () => env.fetch());
  vi.resetModules();
});

afterEach(() => {
  for (const k of ["self", "postMessage", "importScripts", "Go", "plateForge", "onmessage"]) delete g[k];
  vi.unstubAllGlobals();
});

async function load(): Promise<WorkerResponse> {
  await import(/* @vite-ignore */ workerPath);
  await vi.waitFor(() => {
    if (!env.posted.some((p) => p.msg.kind === "ready" || p.msg.kind === "init-error")) throw new Error("waiting");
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

  it("SPA のフォールバックの index.html はマジックバイトで弾く", async () => {
    env.fetch = async () => new Response("<!doctype html>", { headers: { "Content-Type": "text/html" } });
    const msg = await load();
    expect(msg.kind).toBe("init-error");
    expect(msg.kind === "init-error" && msg.message).toMatch(/WASM ではありません（Content-Type: text\/html）.*make web-wasm/);
  });

  it("4 バイトより短い応答も弾く", async () => {
    env.fetch = async () => new Response(new Uint8Array([0x00, 0x61]));
    expect((await load()).kind).toBe("init-error");
  });

  it("HTTP のエラーを返す", async () => {
    env.fetch = async () => new Response("nf", { status: 404 });
    const msg = await load();
    expect(msg.kind === "init-error" && msg.message).toContain("HTTP 404");
  });

  it("wasm_exec.js を読めなければ手がかりを付けて返す", async () => {
    env.importScripts = () => {
      throw new Error("NetworkError");
    };
    const msg = await load();
    expect(msg.kind === "init-error" && msg.message).toMatch(/wasm_exec\.js を読み込めませんでした.*make web-wasm/);
  });

  it("Content-Length を超えて読んだら止める", async () => {
    env.fetch = async () =>
      new Response(new Uint8Array([...magic, ...new Uint8Array(100)]), { headers: { "Content-Length": "10" } });
    const msg = await load();
    expect(msg.kind === "init-error" && msg.message).toContain("大きすぎます（10 バイト");
  });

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

  function noBody(size: number, headers: Record<string, string> = {}) {
    let read = false;
    const res = {
      ok: true,
      status: 200,
      body: null,
      headers: new Headers(headers),
      arrayBuffer: async () => {
        read = true;
        return new Uint8Array([...magic, ...new Uint8Array(size)]).buffer;
      },
    };
    return { res: res as unknown as Response, wasRead: () => read };
  }

  it("body のない応答は、Content-Length が上限を超えていれば読まずに止める", async () => {
    const r = noBody(0, { "Content-Length": String(9 << 20) });
    env.fetch = async () => r.res;
    const msg = await load();
    expect(msg.kind === "init-error" && msg.message).toContain(`${8 * 1024 * 1024} バイト`);
    expect(r.wasRead()).toBe(false);
  });

  it("body のない応答は、読んだ大きさが上限を超えていれば止める", async () => {
    env.fetch = async () => noBody(9 << 20).res;
    const msg = await load();
    expect(msg.kind === "init-error" && msg.message).toContain(`${8 * 1024 * 1024} バイト`);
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
    vi.spyOn(Date, "now").mockImplementation(() => 1e12 + ++wallCalls * 300 - (wallCalls > 1 ? 3_600_000 : 0));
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
    // 読み終えたときの 1 回のほか、途中でも送り続けている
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

  it("戻り値の error は入力エラー", async () => {
    await load();
    env.generate = () => ({ error: "generate: invalid params: widthMm must be a number" });
    expect(send().map((m) => m.kind)).toEqual(["started", "input-error"]);
  });

  it("接頭辞のあとにコロンが続かない error は入力エラー", async () => {
    await load();
    env.generate = () => ({ error: "generate: internal errors in params" });
    expect(send()[1]).toMatchObject({ kind: "input-error", message: "generate: internal errors in params" });
  });

  it("go.exited なら、戻り値が入力エラーでも panic", async () => {
    await load();
    env.generate = () => {
      env.exited = true;
      return { error: "generate: invalid params: widthMm must be a number" };
    };
    expect(send()[1]).toMatchObject({ kind: "panic", message: expect.stringContaining("Go のプログラムが終了しました") });
  });

  it("generate: internal error: で始まる error は panic", async () => {
    await load();
    env.generate = () => ({ error: "generate: internal error: index out of range" });
    expect(send()[1]).toMatchObject({ kind: "panic", message: "generate: internal error: index out of range" });
  });

  it("例外は種類の名前を付けて panic", async () => {
    await load();
    env.generate = () => {
      throw new WebAssembly.RuntimeError("unreachable");
    };
    expect(send()[1]).toMatchObject({ kind: "panic", message: "RuntimeError: unreachable" });
  });

  it("正しい形の結果でも go.exited なら panic", async () => {
    await load();
    env.generate = () => {
      env.exited = true;
      return plate(new Float32Array([1, 2, 3]));
    };
    expect(send()[1]).toMatchObject({ kind: "panic", message: expect.stringContaining("Go のプログラムが終了しました") });
  });

  it("戻り値の形が違えば panic", async () => {
    await load();
    env.generate = () => ({ parts: [{ name: "base", filament: 1, positions: [1, 2, 3] }], warnings: [] });
    expect(send()[1]).toMatchObject({ kind: "panic", message: expect.stringContaining("Float32Array") });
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
