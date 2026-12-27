import type { PlateParams } from "../model/plate";
import { rangeOf } from "../model/plateRange";
import { initialSize } from "../model/plateSize";
import { noTowerSpaceCode, notRaisedCode } from "./warningMessages";

export interface QuickFix {
  label: string;
  change: Partial<PlateParams>;
}

const micron = (mm: number) => Math.round(mm * 1000);

// 推奨の範囲（2.4〜3.0 mm）で、層の境目にそろう厚さ。既定の 2.6 mm に近い順に見る。
// 数え方は packages/core/domain/params/colorchange.go と合わせる
function alignedBase({ firstLayerMm, layerMm }: PlateParams): number | undefined {
  return [2.6, 2.5, 2.7, 2.4, 2.8, 2.9, 3].find(
    (mm) => (micron(mm) - micron(firstLayerMm)) % micron(layerMm) === 0,
  );
}

const baseCodes = [
  "base_too_thin",
  "base_too_thick",
  "base_off_layers",
  "base_below_first_layer",
  "tab_too_thick",
  "tab_too_loose",
];
// 積層ピッチの上限（0.6 mm）より厚いので、どのピッチでも警告が消える
const raiseMm = 1.6;

// 押せば警告が消えるものだけを返す
export function quickFixes(codes: readonly string[], params: PlateParams): QuickFix[] {
  const fixes: QuickFix[] = [];
  const baseMm = alignedBase(params);
  if (baseMm !== undefined && baseCodes.some((code) => codes.includes(code))) {
    fixes.push({ label: `土台を ${baseMm} mm に変更`, change: { baseMm } });
  }
  if (codes.includes("raise_below_layer") || codes.includes(notRaisedCode)) {
    fixes.push({ label: `ロゴ・文字の厚さを ${raiseMm} mm に変更`, change: { raiseMm } });
  }
  const { max } = rangeOf("heightMm", params.tab);
  if (codes.includes("exceeds_bed") && params.heightMm > max) {
    fixes.push({ label: `縦を ${max} mm に変更`, change: { heightMm: max } });
  }
  if (codes.includes(noTowerSpaceCode)) {
    const { mm } = initialSize(true);
    fixes.push({
      label: `サイズを ${mm} × ${mm} mm に変更`,
      change: { widthMm: mm, heightMm: mm },
    });
  }
  return fixes;
}
