/// <reference lib="webworker" />
// wasm_exec.js をバンドルすると Node の判定が崩れるので、importScripts で読むクラシックな Worker にしている。
// 開発サーバーは import 文（型だけでも export {} が）を残して構文エラーになるので、import 文は書かない
type GenerateResult = import("../model/plate").GenerateResult;
type PlatePart = import("../model/plate").PlatePart;
type WorkerRequest = import("../core/protocol").WorkerRequest;
type WorkerResponse = import("../core/protocol").WorkerResponse;

interface CoreApi {
  generate: (paramsJSON: string, logo?: Uint8Array) => unknown;
  export: (format: string, paramsJSON: string, logo?: Uint8Array) => unknown;
  setFont: (font: Uint8Array) => unknown;
  version: () => string;
}

declare const self: DedicatedWorkerGlobalScope & { plateForge?: CoreApi };

// サイトの最上位で配信する前提。開発サーバーはクラシックな Worker の import.meta.env を置き換えない
const wasmExecUrl = "/wasm/wasm_exec.js";
const wasmUrl = "/wasm/core.wasm";
// 名前が固定なので、ファイルが無いのは make web-wasm を流していないときくらい（SPA のフォールバックで index.html が返る）。
// wasm_exec.js と core.wasm の TinyGo の版が食い違うと、読み込みで落ちることがある（版は見ていない）
const loadHints = [
  "開発中なら make web-wasm で apps/web/public/wasm を作ってから再試行してください",
  "公開版なら、しばらく待ってから再試行するか、ページを再読み込みしてください",
];
// packages/core/adapter/wasmapi の Recover と packages/core/cmd/wasm の generate・export・setFont が panic を error で返すときの接頭辞
const internalErrorPrefix = "generate: internal error:";

function post(msg: WorkerResponse, transfer: Transferable[] = []) {
  self.postMessage(msg, transfer);
}

// 自分で投げる型の誤り。画面には英語の名前を付けず、日本語の文だけを出す
class PlainTypeError extends TypeError {
  override name = "PlainTypeError";
}

// 取りに行ったファイルが使えなかった。直し方（loadHints）を添える
class LoadError extends Error {
  override name = "LoadError";
}

function describe(e: unknown): string {
  if (!(e instanceof Error)) {
    return String(e);
  }
  if (e instanceof PlainTypeError || e instanceof LoadError) {
    return e.message;
  }
  if (!e.message.trim()) {
    return e.name === "Error" ? "" : e.name;
  }
  return e.name === "Error" ? e.message : `${e.name}: ${e.message}`;
}

// 文が空だと「: 」だけが残るので、見出しだけにする（panic や onerror と同じ）
function withDetail(head: string, detail: string): string {
  const d = detail.trim();
  return d ? `${head}: ${d}` : head;
}

let go: Go | undefined;
let core: CoreApi | undefined;
let memory: WebAssembly.Memory | undefined;

const progressIntervalMs = 250;

// 終わらない応答を溜め続けないための上限（バイト）
const maxWasmBytes = 8 * 1024 * 1024;

function tooLarge(limit: number): Error {
  return new Error(`応答が大きすぎます（${limit} バイトを超えました）`);
}

async function discard(reader: ReadableStreamDefaultReader<Uint8Array>) {
  try {
    await reader.cancel();
  } catch {
    // 取り消しの失敗は、上限を超えたことより先に知らせることがない
  }
}

async function readWithProgress(res: Response): Promise<ArrayBuffer> {
  // 圧縮されていると Content-Length は圧縮後の大きさになるので、圧縮されていないときだけ使う
  const encoding = res.headers.get("Content-Encoding");
  const length = Number(res.headers.get("Content-Length"));
  const limit =
    (!encoding || encoding === "identity") && length > 0
      ? Math.min(length, maxWasmBytes)
      : maxWasmBytes;
  if (!res.body) {
    if (length > limit) {
      throw tooLarge(limit);
    }
    const buf = await res.arrayBuffer();
    if (buf.byteLength > limit) {
      throw tooLarge(limit);
    }
    return buf;
  }
  const reader = res.body.getReader();
  const chunks: Uint8Array[] = [];
  let loaded = 0;
  // 最初のかたまりから送るため
  let lastPost = -Infinity;
  for (;;) {
    // oxlint-disable-next-line eslint/no-await-in-loop -- ストリームは前のかたまりを受け取ってから次を読むしかない
    const { done, value } = await reader.read();
    if (done) {
      break;
    }
    chunks.push(value);
    loaded += value.byteLength;
    if (loaded > limit) {
      break;
    }
    const now = performance.now();
    if (now - lastPost >= progressIntervalMs) {
      lastPost = now;
      post({ kind: "progress", loaded });
    }
  }
  if (loaded > limit) {
    // 残りを捨てる。取り消しの決着は待たず（決着しないこともある）、失敗しても上限を超えたことをすぐ返す
    discard(reader);
    throw tooLarge(limit);
  }
  const out = new Uint8Array(loaded);
  let offset = 0;
  for (const c of chunks) {
    out.set(c, offset);
    offset += c.byteLength;
  }
  post({ kind: "progress", loaded });
  return out.buffer;
}

// SPA のフォールバックの index.html が 200 で返りうるので、マジックバイト（\0asm）で確かめる
async function fetchWasm(): Promise<ArrayBuffer> {
  let res: Response;
  let buf: ArrayBuffer;
  try {
    res = await fetch(wasmUrl);
    if (!res.ok) {
      throw new Error(`HTTP ${res.status}`);
    }
    buf = await readWithProgress(res);
  } catch (error) {
    throw new LoadError(`${wasmUrl} を取得できませんでした（${describe(error)}）`, {
      cause: error,
    });
  }
  const type = res.headers.get("Content-Type") ?? "なし";
  // 4 バイトに足りない分は undefined になり、どのバイトとも一致しない
  const head = new Uint8Array(buf, 0, Math.min(4, buf.byteLength));
  if (head[0] !== 0x00 || head[1] !== 0x61 || head[2] !== 0x73 || head[3] !== 0x6d) {
    throw new LoadError(`${wasmUrl} が WASM ではありません（Content-Type: ${type}）`);
  }
  return buf;
}

async function load(): Promise<string> {
  try {
    self.importScripts(wasmExecUrl);
  } catch (error) {
    throw new LoadError(`${wasmExecUrl} を読み込めませんでした（${describe(error)}）`, {
      cause: error,
    });
  }
  if (typeof Go !== "function") {
    throw new PlainTypeError(`${wasmExecUrl} が Go を定義しませんでした`);
  }
  const buf = await fetchWasm();
  go = new Go();
  const { instance } = await WebAssembly.instantiate(buf, go.importObject);
  const mem = instance.exports.memory ?? instance.exports.mem;
  if (mem instanceof WebAssembly.Memory) {
    memory = mem;
  }
  // Go の main が select {} で終わらないので run の終わりは待たない。_start は同期で走り、投げたら run は
  // reject 済みで返る。決着済みの約束は並べた順に先に決まるので、そのときだけ reject を受け取る
  await Promise.race([go.run(instance), Promise.resolve()]);
  if (!self.plateForge) {
    throw new Error("コアが plateForge を置きませんでした");
  }
  core = self.plateForge;
  return core.version();
}

// クラシックな Worker は top-level await を使えない
async function start() {
  try {
    post({ kind: "ready", version: await load() });
  } catch (error) {
    post({
      kind: "init-error",
      message: withDetail("コアの読み込みに失敗しました", describe(error)),
      hints: error instanceof LoadError ? loadHints : [],
    });
  }
}

start();

function memoryBytes(): number {
  return memory?.buffer.byteLength ?? 0;
}

function toResult(raw: unknown): GenerateResult {
  // null のままだと parts を読むところで落ち、形が違うときと同じ文にならない
  const r = (raw ?? {}) as Partial<GenerateResult>;
  if (!Array.isArray(r.parts) || !Array.isArray(r.warnings)) {
    throw new PlainTypeError("コアの戻り値の形が想定と違います");
  }
  const parts: PlatePart[] = r.parts.map((p: PlatePart) => {
    if (!(p.positions instanceof Float32Array)) {
      throw new PlainTypeError("positions が Float32Array ではありません");
    }
    // WebAssembly.Memory の buffer は転送できない（DataCloneError）
    const positions =
      p.positions.buffer === memory?.buffer ? new Float32Array(p.positions) : p.positions;
    return { name: String(p.name), filament: Number(p.filament), positions };
  });
  const result: GenerateResult = { parts, warnings: r.warnings.map(String) };
  if (r.colorChange) {
    const { heightMm, gcode } = r.colorChange;
    result.colorChange = { heightMm: Number(heightMm), gcode: String(gcode) };
  }
  return result;
}

function toFile(raw: unknown): Uint8Array<ArrayBuffer> {
  const { data } = (raw ?? {}) as { data?: unknown };
  if (!(data instanceof Uint8Array)) {
    throw new PlainTypeError("書き出したファイルが Uint8Array ではありません");
  }
  // positions と同じく、WASM のメモリのままでは転送できない
  return data.buffer instanceof ArrayBuffer && data.buffer !== memory?.buffer
    ? (data as Uint8Array<ArrayBuffer>)
    : new Uint8Array(data);
}

// コアの戻り値から入力エラーの文を取り出す。なければ undefined。panic の印があれば投げる
function inputError(raw: unknown): string | undefined {
  // 標準 Go では recover されなかった panic は投げずに戻り、go.exited が true になる
  if (go?.exited) {
    throw new Error("Go のプログラムが終了しました（panic）");
  }
  if (raw === null || typeof raw !== "object" || !("error" in raw)) {
    return undefined;
  }
  const message = String(raw.error);
  if (message.startsWith(internalErrorPrefix)) {
    throw new Error(message);
  }
  return message;
}

self.onmessage = (ev: MessageEvent<WorkerRequest>) => {
  let id = -1;
  try {
    const { data: req } = ev;
    ({ id } = req);
    const { kind } = req;
    if (kind !== "generate" && kind !== "export") {
      throw new Error(`知らない要求: ${String(kind)}`);
    }
    if (!core) {
      throw new Error("コアの読み込みが終わる前に要求が来ました");
    }
    post({ kind: "started", id });
    const fontError = req.font && inputError(core.setFont(req.font));
    if (fontError !== undefined) {
      post({ kind: "input-error", id, message: fontError, memoryBytes: memoryBytes() });
      return;
    }
    if (req.font) {
      post({ kind: "font-set", id });
    }
    const raw =
      req.kind === "export"
        ? core.export(req.format, req.paramsJSON, req.logo)
        : core.generate(req.paramsJSON, req.logo);
    const message = inputError(raw);
    if (message !== undefined) {
      post({ kind: "input-error", id, message, memoryBytes: memoryBytes() });
      return;
    }
    if (kind === "export") {
      const data = toFile(raw);
      post({ kind: "exported", id, data, memoryBytes: memoryBytes() }, [data.buffer]);
      return;
    }
    const result = toResult(raw);
    post(
      { kind: "result", id, result, memoryBytes: memoryBytes() },
      result.parts.map((p) => p.positions.buffer),
    );
  } catch (error) {
    post({ kind: "panic", id, message: describe(error) });
  }
};
