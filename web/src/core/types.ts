// core/plate/params.go の ParseParams が読むキー（mm）。空欄の "" もそのまま渡し、コアのエラーにする
export interface PlateParams {
  widthMm: number;
  heightMm: number;
  baseMm: number;
  raiseMm: number;
}

// core/plate/params.go の DefaultParams と合わせる
export const defaultParams: PlateParams = {
  widthMm: 170,
  heightMm: 100,
  baseMm: 2.6,
  raiseMm: 1.6,
};

export interface PlatePart {
  name: string;
  // 1 始まり（Bambu Studio の 3MF の extruder 番号）
  filament: number;
  // インデックスなしの三角形の並び。mm、Z が上、底面 z=0、xy の中心が原点
  positions: Float32Array;
}

export interface GenerateResult {
  parts: PlatePart[];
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
  // core.wasm の読み込んだバイト数（展開後）
  | { kind: "progress"; loaded: number }
  | { kind: "init-error"; message: string }
  // Worker の中のタイマーは同期の WASM 呼び出しの間は発火しないので、メインスレッドはこれを受けてからタイマーを張る
  | { kind: "started"; id: number }
  | { kind: "result"; id: number; result: GenerateResult }
  | { kind: "input-error"; id: number; message: string }
  // 入力エラー以外の失敗。WASM の状態が壊れているかもしれないので Worker を作り直す
  | { kind: "panic"; id: number; message: string };

export const warningMessages: Record<string, string> = {
  exceeds_bed: "プレートが A1 mini のベッド（180 mm）より大きいです",
  base_too_thin: "土台が 2.4 mm より薄いと反りやすくなります",
  base_too_thick: "土台が 3.0 mm より厚いと色替えまでの時間が長くなります",
  svg_not_supported: "ロゴ（SVG）の押し出しにはまだ対応していないため、土台だけを作りました",
};
