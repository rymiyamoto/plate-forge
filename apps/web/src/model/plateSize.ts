// 大は、タブの 10 mm を足しても A1 mini のベッド（180 mm）に余裕を残す
export const plateSizes = [
  { label: "小", mm: 100 },
  { label: "中", mm: 130 },
  { label: "大", mm: 160, note: "A1 mini 向けの最大級" },
] as const satisfies { label: string; mm: number; note?: string }[];

export type PlateSizeMm = (typeof plateSizes)[number]["mm"];

// 空欄の "" も渡ってくる。どれとも合わなければ undefined
export function plateSizeOf(widthMm: number, heightMm: number): PlateSizeMm | undefined {
  return plateSizes.find(({ mm }) => mm === widthMm && mm === heightMm)?.mm;
}
