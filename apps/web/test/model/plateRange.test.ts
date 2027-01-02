import { describe, expect, it, test } from "vitest";

import { defaultParams } from "../../src/model/plate";
import { bedMm, choices, isGood, rangeOf, tabMm } from "../../src/model/plateRange";
import type { NumberKey } from "../../src/model/plateRange";
import { findRepoFiles, readRepoFile } from "../support/repo-root.ts";

test("ベッドとタブの大きさは、コアと同じ", () => {
  const source = findRepoFiles("packages/core/domain/params/*.go")
    .map((f) => readRepoFile(f))
    .join("\n");
  expect(source).toMatch(new RegExp(String.raw`\bBedSizeMM\s*=\s*${bedMm}(?:\.0)?\b`, "u"));
  expect(source).toMatch(new RegExp(String.raw`\bTabLengthMM\s*=\s*${tabMm}(?:\.0)?\b`, "u"));
});

describe(rangeOf, () => {
  it.each<{ key: NumberKey; tab?: boolean; want: ReturnType<typeof rangeOf> }>([
    { key: "widthMm", want: { min: 20, max: 180, step: 5, digits: 0 } },
    { key: "widthMm", tab: true, want: { min: 20, max: 180, step: 5, digits: 0 } },
    { key: "heightMm", want: { min: 20, max: 180, step: 5, digits: 0 } },
    { key: "heightMm", tab: true, want: { min: 20, max: 170, step: 5, digits: 0 } },
    { key: "baseMm", want: { min: 1, max: 6, step: 0.2, digits: 1, good: [2.4, 3] } },
    { key: "raiseMm", want: { min: 0, max: 5, step: 0.2, digits: 1, good: [1.6, 1.6] } },
    { key: "layerMm", want: { min: 0.08, max: 0.6, step: 0.04, digits: 2, good: [0.2, 0.2] } },
    {
      key: "firstLayerMm",
      want: { min: 0.08, max: 0.6, step: 0.04, digits: 2, good: [0.2, 0.2] },
    },
    { key: "textMm", want: { min: 6, max: 60, step: 1, digits: 0, good: [6, 60] } },
  ])("$key、タブ $tab", ({ key, tab = false, want }) => {
    expect(rangeOf(key, tab)).toStrictEqual(want);
    expect(defaultParams[key]).toBeGreaterThanOrEqual(want.min);
    expect(defaultParams[key]).toBeLessThanOrEqual(want.max);
  });
});

describe(choices, () => {
  it.each<{ key: NumberKey; count: number; head: number[]; tail: number[] }>([
    { key: "widthMm", count: 33, head: [20, 25], tail: [175, 180] },
    { key: "baseMm", count: 26, head: [1, 1.2, 1.4], tail: [5.8, 6] },
    { key: "layerMm", count: 14, head: [0.08, 0.12, 0.16, 0.2], tail: [0.56, 0.6] },
    { key: "textMm", count: 55, head: [6, 7], tail: [59, 60] },
  ])("$key は両端を含む $count 個を、端数なしで並べる", ({ key, count, head, tail }) => {
    const list = choices(rangeOf(key, false), defaultParams[key]);
    expect(list).toHaveLength(count);
    expect(list.slice(0, head.length)).toStrictEqual(head);
    expect(list.slice(-tail.length)).toStrictEqual(tail);
  });

  it.each([
    { name: "下限より小さい", current: 10, want: [10, 20, 25, 30] },
    { name: "刻みの上", current: 25, want: [20, 25, 30] },
    { name: "刻みのあいだ", current: 27, want: [20, 25, 27, 30] },
    { name: "上限より大きい", current: 31, want: [20, 25, 30, 31] },
  ])("いまの値が$nameなら、順を守って 1 つだけ並べる", ({ current, want }) => {
    expect(choices({ min: 20, max: 30, step: 5, digits: 0 }, current)).toStrictEqual(want);
  });
});

describe(isGood, () => {
  it.each([
    { mm: 2.3, want: false },
    { mm: 2.4, want: true },
    { mm: 2.7, want: true },
    { mm: 3, want: true },
    { mm: 3.1, want: false },
  ])("土台の $mm mm は $want", ({ mm, want }) => {
    expect(isGood(rangeOf("baseMm", false), mm)).toBe(want);
  });

  it("おすすめのない項目では、どの値もおすすめにしない", () => {
    expect(isGood(rangeOf("widthMm", false), 160)).toBe(false);
  });
});
