// packages/core/adapter/paramsjson の Parse が読むキー（数は mm）
export interface PlateParams {
  widthMm: number;
  heightMm: number;
  baseMm: number;
  raiseMm: number;
  layerMm: number;
  firstLayerMm: number;
  // 台座に差すタブをプレートの下辺に付ける
  tab: boolean;
  // 空白と目に見えない文字だけなら文字なし
  text: string;
  // 1 em（全角 1 文字ぶん）の大きさ
  textMm: number;
  // PNG・JPG のロゴだけに効く
  logoArea: LogoArea;
}

// 画像のうち、ロゴにする部分。dark は濃い部分、different は背景以外、auto はコアが絵から決める
export const logoAreas = ["auto", "dark", "different"] as const;
export type LogoArea = (typeof logoAreas)[number];

// packages/core/domain/params/params.go の Default と合わせる
export const defaultParams: PlateParams = {
  widthMm: 160,
  heightMm: 160,
  baseMm: 2.6,
  raiseMm: 1.6,
  layerMm: 0.2,
  firstLayerMm: 0.2,
  tab: false,
  text: "",
  textMm: 10,
  logoArea: "auto",
};

// packages/core/adapter/wasmapi の Export が読む形式。stand はタブを差す台座の STL で、縦（heightMm）に合わせて奥行きが変わる
export type ExportFormat = "stl" | "3mf" | "stand";

export interface PlatePart {
  name: string;
  // 1 始まり（Bambu Studio の 3MF の extruder 番号）
  filament: number;
  // インデックスなしの三角形の並び。mm、Z が上、土台の底面が z=0、xy の中心が原点
  positions: Float32Array;
}

// 単色機で、盛り上げ（ロゴと文字）の色に替える層
export interface ColorChange {
  // 層の上面の高さ（mm）
  heightMm: number;
  // Bambu Studio の「積層変更時のG-code」に足す行
  gcode: string;
}

export interface GenerateResult {
  parts: PlatePart[];
  warnings: string[];
  // ロゴと文字のどちらの部品もなければ無い
  colorChange?: ColorChange;
}
