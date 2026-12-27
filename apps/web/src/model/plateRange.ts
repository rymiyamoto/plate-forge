import type { PlateParams } from "./plate";

// packages/core/domain/params の BedSizeMM と TabLengthMM に合わせる（mm）。超えるとコアが exceeds_bed で警告する
export const bedMm = 180;
export const tabMm = 10;

export interface NumberRange {
  // 単位は mm
  min: number;
  max: number;
  step: number;
  // 受け付ける小数の桁
  digits: number;
  // おすすめの範囲（両端を含む）
  good?: readonly [from: number, to: number];
}

export type NumberKey = {
  [K in keyof PlateParams]: PlateParams[K] extends number ? K : never;
}[keyof PlateParams];

// 画面で選べる範囲。コアが受け付ける範囲より狭く、刷れる見込みのある値にしてある
export function rangeOf(key: NumberKey, tab: boolean): NumberRange {
  const plate = { min: 20, max: bedMm, step: 5, digits: 0 };
  const layer = { min: 0.08, max: 0.6, step: 0.04, digits: 2, good: [0.2, 0.2] } as const;
  const ranges: Record<NumberKey, NumberRange> = {
    widthMm: plate,
    heightMm: { ...plate, max: tab ? bedMm - tabMm : bedMm },
    baseMm: { min: 1, max: 6, step: 0.2, digits: 1, good: [2.4, 3] },
    // 0 は盛り上げなし
    raiseMm: { min: 0, max: 5, step: 0.2, digits: 1, good: [1.6, 1.6] },
    layerMm: layer,
    firstLayerMm: layer,
    textMm: { min: 6, max: 60, step: 1, digits: 0, good: [6, 60] },
  };
  return ranges[key];
}

// 刻みごとの候補。刻みから外れた値や範囲の外の値も、開いただけで変わらないように current を混ぜる
export function choices({ min, max, step, digits }: NumberRange, current: number): number[] {
  // 0.52 / 0.04 が 13 をわずかに下回るような誤差で、上端を落とさない
  const count = Math.round((max - min) / step) + 1;
  const list = Array.from({ length: count }, (_, i) => Number((min + i * step).toFixed(digits)));
  return [...list.filter((mm) => mm < current), current, ...list.filter((mm) => mm > current)];
}

export function isGood({ good }: NumberRange, mm: number): boolean {
  return good !== undefined && mm >= good[0] && mm <= good[1];
}
