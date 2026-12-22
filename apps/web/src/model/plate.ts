// packages/core/adapter/paramsjson の Parse が読むキー（mm）。空欄の "" もそのまま渡し、コアのエラーにする
export interface PlateParams {
  widthMm: number;
  heightMm: number;
  baseMm: number;
  raiseMm: number;
}

// packages/core/domain/params/params.go の Default と合わせる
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
  // インデックスなしの三角形の並び。mm、Z が上、土台の底面が z=0、xy の中心が原点
  positions: Float32Array;
}

export interface GenerateResult {
  parts: PlatePart[];
  warnings: string[];
}
