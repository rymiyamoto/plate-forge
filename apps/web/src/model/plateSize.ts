import type { PlateParams } from "./plate";
import { tabMm } from "./plateRange";

// 大は、タブの 10 mm を足しても A1 mini のベッド（180 mm）に余裕を残す。
// like は CD ケース（横 142 × 縦 125 mm）との比べ
export const plateSizes = [
  { label: "小", mm: 100, like: "CD ケースよりひとまわり小さい" },
  { label: "中", mm: 130, like: "CD ケースと同じくらい" },
  { label: "大", mm: 160, like: "CD ケースよりひとまわり大きい" },
] as const;

export type PlateSize = (typeof plateSizes)[number];

const [, medium, large] = plateSizes;

// サイズを自分で選ぶまでの大きさ。多色（AMS）では、大だとプライムタワーを置けない
export function initialSize(ams: boolean): PlateSize {
  return ams ? medium : large;
}

// プライムタワー（色替えのときに横に立つ塔）を置ける、プレートの短い辺の上限（mm）。
// Bambu Studio 2.9.2 の A1 mini・0.4 mm ノズル・0.20mm Standard で、自動レイアウトをしてスライスした結果
const towerMaxShortSideMm = 131;

// タブの両脇が空くので 132〜135 mm でも置ける形はあるが、安全側に倒して区別しない
export function fitsPrimeTower({
  widthMm,
  heightMm,
  tab,
}: Pick<PlateParams, "widthMm" | "heightMm" | "tab">): boolean {
  return Math.min(widthMm, heightMm + (tab ? tabMm : 0)) <= towerMaxShortSideMm;
}

// どれとも合わなければ undefined
export function plateSizeOf(widthMm: number, heightMm: number): PlateSize | undefined {
  return plateSizes.find(({ mm }) => mm === widthMm && mm === heightMm);
}
