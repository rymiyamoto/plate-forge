import { describe, expect, it } from "vitest";

import { halfWidth, readNumber } from "../../src/input/readNumber";
import { rangeOf } from "../../src/model/plateRange";
import type { NumberKey } from "../../src/model/plateRange";

const empty = "数字を入力してください";
const letters = "数字だけを入力してください";

interface Case {
  key: NumberKey;
  tab?: boolean;
  range: string;
  fine: string;
  // 下限の少し下・上限の少し上・細かすぎる小数
  bad: [under: string, over: string, tooFine: string];
  good: [text: string, value: number][];
}

const cases: Case[] = [
  {
    key: "widthMm",
    range: "20〜180 mm で入力してください",
    fine: "整数で入力してください",
    bad: ["19", "181", "100.5"],
    good: [
      ["20", 20],
      ["101", 101],
      ["180", 180],
      ["１２０", 120],
    ],
  },
  {
    key: "heightMm",
    range: "20〜180 mm で入力してください",
    fine: "整数で入力してください",
    bad: ["19", "181", "20.1"],
    good: [
      ["20", 20],
      ["180", 180],
    ],
  },
  {
    key: "heightMm",
    tab: true,
    range: "20〜170 mm で入力してください",
    fine: "整数で入力してください",
    bad: ["19", "171", "169.9"],
    good: [["170", 170]],
  },
  {
    key: "baseMm",
    range: "1〜6 mm で入力してください",
    fine: "小数点以下は 1 桁までです",
    bad: ["0.9", "6.1", "2.65"],
    good: [
      ["1", 1],
      ["2.5", 2.5],
      ["6.0", 6],
      ["２．８", 2.8],
    ],
  },
  {
    key: "raiseMm",
    range: "0〜5 mm で入力してください",
    fine: "小数点以下は 1 桁までです",
    bad: ["-0.1", "5.1", "1.65"],
    good: [
      ["0", 0],
      [".5", 0.5],
      ["5", 5],
    ],
  },
  ...(["layerMm", "firstLayerMm"] as const).map((key): Case => ({
    key,
    range: "0.08〜0.6 mm で入力してください",
    fine: "小数点以下は 2 桁までです",
    bad: ["0.07", "0.61", "0.205"],
    good: [
      ["0.08", 0.08],
      ["0.15", 0.15],
      ["0.6", 0.6],
      ["０.２８", 0.28],
    ],
  })),
  {
    key: "textMm",
    range: "6〜60 mm で入力してください",
    fine: "整数で入力してください",
    bad: ["5", "61", "10.5"],
    good: [
      ["6", 6],
      [" 33 ", 33],
      ["60.", 60],
    ],
  },
];

// 1 つの項目の入力と、期待する結果
const inputs = cases.flatMap(({ range, fine, bad: [under, over, tooFine], good, ...field }) =>
  [
    { text: under, want: { problem: range } },
    { text: over, want: { problem: range } },
    { text: tooFine, want: { problem: fine } },
    { text: "", want: { problem: empty } },
    { text: " 　", want: { problem: empty } },
    { text: "abc", want: { problem: letters } },
    ...good.map(([text, value]) => ({ text, want: { value } })),
  ].map((input) => Object.assign(input, field)),
);

describe(readNumber, () => {
  it.each(inputs)("$key（タブ $tab）に「$text」なら $want", ({ key, tab = false, text, want }) => {
    // いまの値は、どの入力とも違う
    expect(readNumber(text, rangeOf(key, tab), 1000)).toStrictEqual(want);
  });

  it.each(["1e1", "1.2.3", ".", "-", "--1", "+1", "1 2", "0x10", "1,5", "二", "1mm", "Infinity"])(
    "数字と小数点だけでない「%s」は受け付けない",
    (text) => {
      expect(readNumber(text, rangeOf("widthMm", false), 160)).toStrictEqual({ problem: letters });
    },
  );

  it.each([
    { text: "180", want: { value: 180 } },
    { text: "179", want: { problem: "20〜170 mm で入力してください" } },
  ])("上限を超えたいまの値 180 に「$text」と打つと $want", ({ text, want }) => {
    expect(readNumber(text, rangeOf("heightMm", true), 180)).toStrictEqual(want);
  });
});

describe(halfWidth, () => {
  it.each([
    { text: "１２．５", want: "12.5" },
    { text: "　3 ", want: "3" },
    { text: "", want: "" },
  ])("「$text」は「$want」", ({ text, want }) => {
    expect(halfWidth(text)).toBe(want);
  });
});
