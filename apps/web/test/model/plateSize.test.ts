import { describe, expect, it, test } from "vitest";

import { defaultParams } from "../../src/model/plate";
import { fitsPrimeTower, initialSize, plateSizeOf, plateSizes } from "../../src/model/plateSize";

test("小・中・大は 100・130・160 mm で、CD ケースとの比較を添える", () => {
  expect(plateSizes).toStrictEqual([
    { label: "小", mm: 100, like: "CD ケースよりひとまわり小さい" },
    { label: "中", mm: 130, like: "CD ケースと同じくらい" },
    { label: "大", mm: 160, like: "CD ケースよりひとまわり大きい" },
  ]);
});

test("既定は大で、単色の最初のサイズと同じ", () => {
  expect(plateSizeOf(defaultParams.widthMm, defaultParams.heightMm)).toBe(initialSize(false));
});

describe(initialSize, () => {
  it.each([
    { ams: false, label: "大", mm: 160 },
    { ams: true, label: "中", mm: 130 },
  ])("多色が $ams なら $label", ({ ams, label, mm }) => {
    expect(initialSize(ams)).toMatchObject({ label, mm });
  });

  it.each([false, true])("多色の最初のサイズは、タブが %s でもプライムタワーを置ける", (tab) => {
    const { mm } = initialSize(true);
    expect(fitsPrimeTower({ widthMm: mm, heightMm: mm, tab })).toBe(true);
  });
});

describe(fitsPrimeTower, () => {
  it.each([
    { width: 130, height: 130, tab: false, want: true },
    { width: 131, height: 131, tab: false, want: true },
    { width: 132, height: 132, tab: false, want: false },
    { width: 160, height: 160, tab: false, want: false },
    // 短い辺だけで決まる
    { width: 180, height: 131, tab: false, want: true },
    { width: 180, height: 132, tab: false, want: false },
    { width: 131, height: 180, tab: false, want: true },
    { width: 132, height: 180, tab: false, want: false },
    // タブは縦にだけ足す
    { width: 170, height: 120, tab: true, want: true },
    { width: 170, height: 121, tab: true, want: true },
    { width: 170, height: 122, tab: true, want: false },
    { width: 131, height: 160, tab: true, want: true },
    { width: 132, height: 160, tab: true, want: false },
  ])("横 $width・縦 $height・タブ $tab なら $want", ({ width, height, tab, want }) => {
    expect(fitsPrimeTower({ widthMm: width, heightMm: height, tab })).toBe(want);
  });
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
  ])("横 $width・縦 $height なら $want", ({ width, height, want }) => {
    expect(plateSizeOf(width, height)?.mm).toBe(want);
  });
});
