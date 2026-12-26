import { describe, expect, it, test } from "vitest";

import { defaultParams } from "../src/model/plate";
import { plateSizeOf, plateSizes } from "../src/model/plateSize";

test("小・中・大は 100・130・160 mm で、大だけに A1 mini 向けの説明が付く", () => {
  expect(plateSizes).toStrictEqual([
    { label: "小", mm: 100 },
    { label: "中", mm: 130 },
    { label: "大", mm: 160, note: "A1 mini 向けの最大級" },
  ]);
});

test("既定は大", () => {
  expect(plateSizeOf(defaultParams.widthMm, defaultParams.heightMm)).toBe(160);
});

describe(plateSizeOf, () => {
  it.each([
    { width: 99, height: 99, want: undefined },
    { width: 100, height: 100, want: 100 },
    { width: 100.1, height: 100.1, want: undefined },
    { width: 130, height: 130, want: 130 },
    { width: 160, height: 160, want: 160 },
    { width: 161, height: 161, want: undefined },
    // 片方だけ合う、別々の大きさに合う
    { width: 100, height: 101, want: undefined },
    { width: 101, height: 100, want: undefined },
    { width: 100, height: 160, want: undefined },
    { width: 0, height: 0, want: undefined },
    { width: Number.NaN, height: Number.NaN, want: undefined },
    // 空欄の v-model.number の値
    { width: "" as unknown as number, height: "" as unknown as number, want: undefined },
  ])("横 $width・縦 $height なら $want", ({ width, height, want }) => {
    expect(plateSizeOf(width, height)).toBe(want);
  });
});
