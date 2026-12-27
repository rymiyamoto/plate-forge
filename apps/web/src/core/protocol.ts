import type { ExportFormat, GenerateResult } from "../model/plate";

export interface CoreInput {
  paramsJSON: string;
  // SVG か PNG
  logo?: Uint8Array;
  // paramsJSON に文字があるときに使う TTF か OTF
  font?: Uint8Array;
}

// font は、いまの Worker のコアにまだ渡していないときだけ付ける
export type WorkerRequest = CoreInput & { id: number } & (
    | { kind: "generate" }
    | { kind: "export"; format: ExportFormat }
  );

export type StartupResponse =
  | { kind: "ready"; version: string }
  // core.wasm の読み込んだバイト数（展開後）
  | { kind: "progress"; loaded: number }
  // init-error と panic の message は原因調べのためのもので、画面に出さない
  | { kind: "init-error"; message: string };

export type RequestResponse =
  // Worker の中のタイマーは同期の WASM 呼び出しの間は発火しないので、メインスレッドはこれを受けてからタイマーを張る
  | { kind: "started"; id: number }
  // コアが要求のフォントを受け取った。次に別のフォントを渡すまで使い続ける
  | { kind: "font-set"; id: number }
  // memoryBytes は要求を終えたあとの WASM のメモリの大きさ
  | { kind: "result"; id: number; result: GenerateResult; memoryBytes: number }
  | { kind: "exported"; id: number; data: Uint8Array<ArrayBuffer>; memoryBytes: number }
  | { kind: "input-error"; id: number; message: string; memoryBytes: number }
  // 入力エラー以外の失敗。WASM の状態が壊れているかもしれないので Worker を作り直す
  | { kind: "panic"; id: number; message: string };

export type WorkerResponse = StartupResponse | RequestResponse;
