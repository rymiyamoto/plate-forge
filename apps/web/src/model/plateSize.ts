// 大は、タブの 10 mm を足しても A1 mini のベッド（180 mm）に余裕を残す。
// like は CD ケース（横 142 × 縦 125 mm）との比べ
export const plateSizes = [
  { label: "小", mm: 100, like: "CD ケースよりひとまわり小さい" },
  { label: "中", mm: 130, like: "CD ケースと同じくらい" },
  { label: "大", mm: 160, like: "CD ケースよりひとまわり大きい" },
] as const;

export type PlateSize = (typeof plateSizes)[number];

// どれとも合わなければ undefined
export function plateSizeOf(widthMm: number, heightMm: number): PlateSize | undefined {
  return plateSizes.find(({ mm }) => mm === widthMm && mm === heightMm);
}
