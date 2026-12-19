/// <reference lib="webworker" />
// Go のコア（TinyGo の WASM）をメインスレッドの外で動かす。
// wasm_exec.js をそのまま importScripts で読むため、クラシックな Worker にしている
// （バンドルすると wasm_exec.js の Node 判定が崩れる）。
// 開発サーバーはこのファイルを ES モジュールとして変換するので、型の import を書くと export {} が、値の import を書くと import 文が残り、
// どちらもクラシックな Worker では構文エラーになる（本番のビルドは IIFE にまとめるので通る）。
// そのため import 文は書かず、型は import() の型で参照する
type GenerateResult = import("../core/types").GenerateResult;
type PlatePart = import("../core/types").PlatePart;
type WorkerRequest = import("../core/types").WorkerRequest;
type WorkerResponse = import("../core/types").WorkerResponse;

interface CoreApi {
  generate(paramsJSON: string, svg?: Uint8Array): unknown;
  version(): string;
}

declare const self: DedicatedWorkerGlobalScope & { plateForge?: CoreApi };

// どちらも make web-wasm が web/public/wasm/ に置く。
// サイトの最上位で配信する前提（vite.config.ts で base を変えたらここも直す）。
// クラシックな Worker では開発サーバーが import.meta を置き換えないので、import.meta.env.BASE_URL は使えない
const wasmExecUrl = "/wasm/wasm_exec.js";
const wasmUrl = "/wasm/core.wasm";
// wasm_exec.js と core.wasm は名前が固定なので、デプロイで消えることはない。無いのは make web-wasm を流さずに
// 開発サーバーを起こしたかビルドしたときくらいで、そのときは SPA のフォールバックで index.html が 200 で返る。
// 公開版での取得の失敗は、通信が途中で切れたときくらい。
// 版の食い違い（wasm_exec.js と core.wasm の TinyGo の版が違う）は名前で区別できず、instantiate の LinkError になる（loadHint は付かない）。
// デプロイで消えるのはハッシュ付きの Worker のスクリプトのほうで、その失敗は useCore の onerror で扱う
const loadHint = "開発中なら make web-wasm で web/public/wasm を作ってから再試行してください。公開版なら、しばらく待ってから再試行するか、ページを再読み込みしてください";
// コア（core/cmd/wasm/main.go）は recover できた panic を、この接頭辞の error として戻り値で返す。
// 標準 Go のビルドや recover が効く版の TinyGo（0.43 以上）ではこちらで返るので、入力エラーではなく panic として扱う
const internalErrorPrefix = "generate: internal error";

function post(msg: WorkerResponse, transfer: Transferable[] = []) {
  self.postMessage(msg, transfer);
}

function describe(e: unknown): string {
  if (!(e instanceof Error)) return String(e);
  // 自分で投げた Error は名前を付けず、RuntimeError や TypeError などは種類がわかるよう名前を残す
  return e.name === "Error" ? e.message : `${e.name}: ${e.message}`;
}

let go: Go | undefined;
let core: CoreApi | undefined;
let memory: WebAssembly.Memory | undefined;

// SPA のフォールバックで、消えた古い WASM の代わりに index.html が 200 で返ることがあるので、
// ステータスに加えて先頭のマジックバイト（\0asm）で確かめる。
// Content-Type は配信のしかたで application/wasm にならないこともあるので、エラー文に添えるだけにする
// 遅い回線でも、進んでいるあいだはメインスレッドの初期化のタイマーが切れないよう、読み込んだバイト数を送る。
// 送りすぎないよう間を空ける（ms）
const progressIntervalMs = 250;

// Content-Length がない（または圧縮されていて展開後の大きさとは比べられない）ときの上限（バイト）。
// 今の core.wasm は約 1.2 MB で、その数倍をとる。終わらない応答で読み込んだものを溜め続けないため
const maxWasmBytes = 8 * 1024 * 1024;

async function readWithProgress(res: Response): Promise<ArrayBuffer> {
  if (!res.body) return res.arrayBuffer();
  // reader が返すのは展開後のバイトで、Content-Length は圧縮後の大きさなので、圧縮されていないときだけ上限に使う
  const encoding = res.headers.get("Content-Encoding");
  const length = Number(res.headers.get("Content-Length"));
  const limit = (!encoding || encoding === "identity") && length > 0 ? length : maxWasmBytes;
  const reader = res.body.getReader();
  const chunks: Uint8Array[] = [];
  let loaded = 0;
  let lastPost = 0;
  for (;;) {
    const { done, value } = await reader.read();
    if (done) break;
    chunks.push(value);
    loaded += value.byteLength;
    if (loaded > limit) {
      void reader.cancel();
      throw new Error(`応答が大きすぎます（${limit} バイトを超えました）`);
    }
    const now = Date.now();
    if (now - lastPost >= progressIntervalMs) {
      lastPost = now;
      post({ kind: "progress", loaded });
    }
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

async function fetchWasm(): Promise<ArrayBuffer> {
  let res: Response;
  let buf: ArrayBuffer;
  try {
    res = await fetch(wasmUrl);
    if (!res.ok) throw new Error(`HTTP ${res.status}`);
    buf = await readWithProgress(res);
  } catch (e) {
    throw new Error(`${wasmUrl} を取得できませんでした（${describe(e)}）。${loadHint}`);
  }
  const type = res.headers.get("Content-Type") ?? "なし";
  const head = new Uint8Array(buf, 0, Math.min(4, buf.byteLength));
  if (head.length < 4 || head[0] !== 0x00 || head[1] !== 0x61 || head[2] !== 0x73 || head[3] !== 0x6d) {
    throw new Error(`${wasmUrl} が WASM ではありません（Content-Type: ${type}）。${loadHint}`);
  }
  return buf;
}

async function load(): Promise<string> {
  // importScripts はブラウザが Content-Type を確かめ、JavaScript でなければ投げる
  try {
    self.importScripts(wasmExecUrl);
  } catch (e) {
    throw new Error(`${wasmExecUrl} を読み込めませんでした（${describe(e)}）。${loadHint}`);
  }
  if (typeof Go !== "function") throw new Error(`${wasmExecUrl} が Go を定義しませんでした`);
  const buf = await fetchWasm();
  go = new Go();
  const { instance } = await WebAssembly.instantiate(buf, go.importObject);
  const mem = instance.exports.memory ?? instance.exports.mem;
  if (mem instanceof WebAssembly.Memory) memory = mem;
  // main は select {} で終わらないので run の完了は待たない。
  // _start は同期で走り、main が plateForge を置いてから run は待ちに入る。_start が投げたら run が reject する
  let runError: unknown;
  go.run(instance).catch((e: unknown) => {
    runError = e;
  });
  await Promise.resolve();
  if (runError !== undefined) throw runError;
  if (!self.plateForge) throw new Error("コアが plateForge を置きませんでした");
  core = self.plateForge;
  return core.version();
}

load().then(
  (version) => post({ kind: "ready", version }),
  (e: unknown) => post({ kind: "init-error", message: `コアの読み込みに失敗しました: ${describe(e)}` }),
);

function toResult(raw: unknown): GenerateResult {
  const r = raw as { parts?: unknown; warnings?: unknown };
  if (!Array.isArray(r.parts) || !Array.isArray(r.warnings)) throw new Error("コアの戻り値の形が想定と違います");
  const parts: PlatePart[] = r.parts.map((p: PlatePart) => {
    if (!(p.positions instanceof Float32Array)) throw new Error("positions が Float32Array ではありません");
    // WebAssembly.Memory の buffer は転送できない（DataCloneError）ので、WASM のメモリのビューならコピーして渡す
    const positions = p.positions.buffer === memory?.buffer ? p.positions.slice() : p.positions;
    return { name: String(p.name), filament: Number(p.filament), positions };
  });
  return { parts, warnings: r.warnings.map(String) };
}

self.onmessage = (ev: MessageEvent<WorkerRequest>) => {
  let id = -1;
  try {
    const req = ev.data;
    id = req.id;
    if (req.kind !== "generate") throw new Error(`知らない要求: ${String(req.kind)}`);
    if (!core || !go) throw new Error("コアの読み込みが終わる前に要求が来ました");
    post({ kind: "started", id });
    const raw = core.generate(req.paramsJSON, req.svg);
    // recover されなかった panic（generate の外の goroutine など）では、標準 Go のビルドは投げずに戻り、go.exited が true になる
    if (go.exited) throw new Error("Go のプログラムが終了しました（panic）");
    if (raw !== null && typeof raw === "object" && "error" in raw) {
      const message = String((raw as { error: unknown }).error);
      if (message.startsWith(internalErrorPrefix)) throw new Error(message);
      post({ kind: "input-error", id, message });
      return;
    }
    const result = toResult(raw);
    post({ kind: "result", id, result }, result.parts.map((p) => p.positions.buffer));
  } catch (e) {
    // 入力エラー以外の失敗（RuntimeError・RangeError などの例外、go.exited、"generate: internal error" で始まる戻り値の error）は、
    // 種類によらず panic として扱う
    post({ kind: "panic", id, message: describe(e) });
  }
};
