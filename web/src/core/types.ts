// メインスレッドと Web Worker（src/worker/core.worker.ts）の間で使う型

// core/plate/params.go の ParseParams が読むキー。単位は mm。
// 入力欄を空にすると v-model.number は "" を入れる。それもそのままコアへ渡し、コアのエラーとして表示する
export interface PlateParams {
  widthMm: number;
  heightMm: number;
  baseMm: number;
  raiseMm: number;
}

// core/plate/params.go の DefaultParams と同じ値
export const defaultParams: PlateParams = {
  widthMm: 170,
  heightMm: 100,
  baseMm: 2.6,
  raiseMm: 1.6,
};

export interface PlatePart {
  name: string;
  // 1 始まり。Bambu Studio の 3MF の extruder 番号に合わせている
  filament: number;
  // インデックスなしの三角形の並び（頂点ごとに x, y, z）。mm、Z が上、底面 z=0、xy の中心が原点
  positions: Float32Array;
}

export interface GenerateResult {
  parts: PlatePart[];
  // core/plate/params.go の警告コード
  warnings: string[];
}

export type WorkerRequest = {
  kind: "generate";
  id: number;
  paramsJSON: string;
  svg?: Uint8Array;
};

export type WorkerResponse =
  | { kind: "ready"; version: string }
  // 初期化のあいだの進み。core.wasm の取得で読み込んだバイト数（展開後）。メインスレッドは受けるたびに初期化のタイマーを延ばす
  | { kind: "progress"; loaded: number }
  // WASM・wasm_exec.js の取得や初期化に失敗した。この Worker は使えない
  | { kind: "init-error"; message: string }
  // 生成を始める直前に送る。メインスレッドはこれを受けてからタイムアウトのタイマーを張る
  | { kind: "started"; id: number }
  | { kind: "result"; id: number; result: GenerateResult }
  // コアが戻り値の error で返した入力の誤り。Worker はそのまま使える
  | { kind: "input-error"; id: number; message: string }
  // 入力エラー以外の失敗（例外、Go の終了、"generate: internal error" で始まる戻り値の error）。
  // WASM の状態が壊れているかもしれないので Worker を作り直す
  | { kind: "panic"; id: number; message: string };

export const warningMessages: Record<string, string> = {
  exceeds_bed: "プレートが A1 mini のベッド（180 mm）より大きいです",
  base_too_thin: "土台が 2.4 mm より薄いと反りやすくなります",
  base_too_thick: "土台が 3.0 mm より厚いと色替えまでの時間が長くなります",
  svg_not_supported: "ロゴ（SVG）の押し出しにはまだ対応していないため、土台だけを作りました",
};
