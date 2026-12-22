import { describe, expect, it, test } from "vitest";

import { coreErrorMessage } from "../src/components/coreErrorMessage";
import { findRepoFiles, readRepoFile } from "./repo-root.ts";

const complex = "形が複雑すぎます。重なりを合体させるか、パスを単純化してください";
const broken = "ファイルが壊れているか、途中で切れています。書き出し直してください";

describe("SVG のエラー", () => {
  // detail はコアが返す文。word はコアのソースにある語で、変わったらここで気づく
  it.each([
    {
      detail: "line 2: <html>: not an SVG: the root element is <html>",
      word: "not an SVG",
      hint: "SVG ではないファイルのようです。SVG で書き出したファイルを選んでください",
    },
    {
      detail: "line 1: <path>: d: offset 9: svg is too complex: more than 200000 points",
      word: "svg is too complex",
      hint: complex,
    },
    {
      detail: "place logo: outline does not settle on the grid",
      word: "outline does not settle",
      hint: complex,
    },
    {
      detail: "extrude logo: outline could not be split into triangles",
      word: "outline could not be split",
      hint: complex,
    },
    {
      detail: "line 1: <polygon>: points: coordinate out of range",
      word: "coordinate out of range",
      hint: "座標が大きすぎます。図形を小さくして、原点の近くに置いてください",
    },
    {
      detail: "line 1: <circle>: r: % needs a viewBox",
      word: "% needs a viewBox",
      hint: "% の寸法が決まりません。viewBox を付けて書き出してください",
    },
    {
      detail: 'line 1: <rect>: width: offset 1: unsupported unit, found "em"',
      word: "unsupported unit",
      hint: "読めない単位があります。寸法を px か mm にして書き出してください",
    },
    { detail: "line 2: <svg> is not closed", word: "is not closed", hint: broken },
  ])("$detail", ({ detail, word, hint }) => {
    expect(coreErrorMessage(`generate: invalid svg: ${detail}`)).toBe(
      `SVG を読めませんでした。${hint}（詳細: ${detail}）`,
    );
    const source = findRepoFiles("packages/core/**/*.go")
      .filter((f) => !f.endsWith("_test.go"))
      .map((f) => readRepoFile(f))
      .join("\n");
    expect(source).toContain(word);
  });
});

test.each([
  "generate: invalid params: widthMm must be a number",
  "コアが止まりました: generate: invalid svg: x",
])("SVG のエラーでなければそのまま出す: %s", (message) => {
  expect(coreErrorMessage(message)).toBe(message);
});
