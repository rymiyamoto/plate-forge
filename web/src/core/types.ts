// Types shared by the main thread and the core Web Worker.

/** Mirrors plate.Params in core/plate/params.go. */
export interface PlateParams {
  widthMm: number;
  heightMm: number;
  baseMm: number;
  raiseMm: number;
}

export const defaultParams: PlateParams = {
  widthMm: 170,
  heightMm: 100,
  baseMm: 2.6,
  raiseMm: 1.6,
};

export interface PlatePart {
  name: string;
  /** 1-based filament (AMS slot) number. */
  filament: number;
  /** Non-indexed triangle list in mm. */
  positions: Float32Array;
}

export interface GenerateResult {
  parts: PlatePart[];
  /** Warning codes from core/plate/params.go. */
  warnings: string[];
}

export type WorkerRequest = {
  type: "generate";
  id: number;
  params: PlateParams;
  svg?: Uint8Array;
};

export type WorkerResponse =
  | { type: "ready"; version: string }
  | { type: "result"; id: number; result: GenerateResult }
  | { type: "error"; id?: number; message: string };

export const warningMessages: Record<string, string> = {
  exceeds_bed: "プレートが A1 mini のベッド（180mm）より大きいです",
  base_too_thin: "土台が 2.4mm より薄いと反りやすくなります",
  base_too_thick: "土台が 3.0mm より厚いと色替えまでの時間が長くなります",
};
