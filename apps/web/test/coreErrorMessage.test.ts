import { describe, expect, it, test } from "vitest";

import { coreErrorMessage } from "../src/components/coreErrorMessage";
import { findRepoFiles, readRepoFile } from "./repo-root.ts";

const complex = "形が複雑すぎます。重なりを合体させるか、パスを単純化してください";
const broken = "ファイルが壊れているか、途中で切れています。書き出し直してください";
const unknown = "読めないところがあります。別の設定かツールで書き出し直してください";

const coreSource = () =>
  findRepoFiles("packages/core/**/*.go")
    .filter((f) => !f.endsWith("_test.go"))
    .map((f) => readRepoFile(f))
    .join("\n");

describe("SVG のエラー", () => {
  // detail はコアが返す文。word はコアのソースにある語で、変わったらここで気づく
  it.each([
    {
      detail: "line 2: <html>: not an SVG: the root element is <html>",
      word: "not an SVG",
      hint: "SVG ではないファイルのようです。SVG・PNG・JPG のどれかで書き出したファイルを選んでください",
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
    { detail: "line 1: unexpected </svg>", word: "unexpected <", hint: broken },
    { detail: "line 2: more than one root element", word: "more than one root", hint: broken },
    { detail: "line 1: <path>: malformed tag", word: "malformed tag", hint: broken },
    { detail: "line 1: malformed end tag", word: "malformed end tag", hint: broken },
    { detail: "line 1: <svg>: malformed attribute", word: "malformed attribute", hint: broken },
    { detail: "line 1: <svg>: malformed value of a", word: "malformed value of", hint: broken },
    {
      detail: "line 1: <svg>: malformed & reference in a",
      word: "malformed & reference in",
      hint: broken,
    },
    { detail: "line 1: <svg>: duplicate attribute a", word: "duplicate attribute", hint: broken },
    // ここから下は構文としては正しい SVG
    {
      detail: "line 1: elements are nested more than 256 deep",
      word: "elements are nested more than",
      hint: unknown,
    },
    {
      detail: "line 1: <path>: more than 128 attributes",
      word: "more than %d attributes",
      hint: unknown,
    },
    {
      detail: "line 1: <svg>: viewBox: width and height must be positive: 0 0",
      word: "width and height must be positive",
      hint: unknown,
    },
    {
      detail: 'line 1: <rect>: width: offset 0: expected a number, found "calc(1px + 2px)"',
      word: "expected a number",
      hint: unknown,
    },
    {
      detail: 'line 1: <g>: transform: offset 9: expected ), found "deg)"',
      word: "expected )",
      hint: unknown,
    },
    {
      detail: 'line 1: <g>: transform: offset 0: malformed transform, found "turn(1)"',
      word: "malformed transform",
      hint: unknown,
    },
    // found の後ろは SVG の中の文字列
    ...["out of range", "not an SVG", "is not closed"].map((found) => ({
      detail: `line 1: <path>: d: offset 5: expected a path command, found "${found}"`,
      word: "expected a path command",
      hint: unknown,
    })),
  ])("$detail", ({ detail, word, hint }) => {
    expect(coreErrorMessage(`generate: invalid svg: ${detail}`)).toBe(
      `SVG を読めませんでした。${hint}（詳細: ${detail}）`,
    );
    expect(coreSource()).toContain(word);
  });
});

describe("画像のエラー", () => {
  const fine =
    "絵が細かすぎます。写真や砂目のある絵ではなく、白と黒のはっきりした絵にするか、画像を縮めてください";

  it.each([
    {
      detail: "image is too large: 65537×1",
      word: "image is too large",
      hint: "画像が大きすぎます。縮めてから選んでください",
    },
    {
      detail: "trace: image is too complex to trace",
      word: "image is too complex to trace",
      hint: fine,
    },
    {
      detail: "place logo: outline does not settle on the grid",
      word: "outline does not settle on the grid",
      hint: fine,
    },
    {
      detail: "extrude logo: outline could not be split into triangles",
      word: "outline could not be split into triangles",
      hint: fine,
    },
    { detail: "decode: png is truncated", word: "png is truncated", hint: broken },
    {
      detail: "decode: png checksum does not match",
      word: "png checksum does not match",
      hint: broken,
    },
  ])("$detail", ({ detail, word, hint }) => {
    expect(coreErrorMessage(`generate: invalid image: ${detail}`)).toBe(
      `画像を読めませんでした。${hint}（詳細: ${detail}）`,
    );
    expect(coreSource()).toContain(word);
  });
});

describe("文字とフォントのエラー", () => {
  const longText = "文字が長すぎます。空白と改行も数えて、200 文字までにしてください";
  const badSize = "文字の大きさは、1〜1000 mm の数にしてください";

  it.each([
    {
      message: "invalid font: no font is set",
      word: "no font is set",
      want: "フォントを読めませんでした。別のフォントを選んでください（詳細: no font is set）",
    },
    {
      message: "invalid text: text is too complex: more than 60000 points",
      word: "text is too complex",
      want: "文字の形を読めませんでした。形が複雑すぎます。文字を減らしてください（詳細: text is too complex: more than 60000 points）",
    },
    {
      message: "invalid text: place text: outline does not settle on the grid",
      word: "place text",
      want: "文字の形を読めませんでした。別の文字か、別のフォントにしてください（詳細: place text: outline does not settle on the grid）",
    },
    {
      message: "invalid params: text must be at most 200 characters: 201",
      word: "text must be at most %d characters",
      want: longText,
    },
    {
      message: "invalid params: params must be at most 4096 bytes",
      word: "params must be at most %d bytes",
      want: longText,
    },
    {
      message: "invalid params: textMm must be between 1 and 1000 mm: 0.5",
      word: "textMm must be between %g and %g mm",
      want: badSize,
    },
    {
      message: "invalid params: textMm must be a number",
      word: "%s must be a number",
      want: badSize,
    },
  ])("$message", ({ message, word, want }) => {
    expect(coreErrorMessage(`generate: ${message}`)).toBe(want);
    expect(coreSource()).toContain(word);
  });

  it("案内する上限と範囲は、コアと同じ", () => {
    expect(coreSource()).toMatch(/\bmaxTextRunes\s+= 200\b/u);
    expect(coreSource()).toMatch(/\bminTextMM\s+= 1\.0\b/u);
    expect(coreSource()).toMatch(/\bmaxDimMM\s+= 1000\.0\b/u);
  });
});

test.each([
  "generate: invalid image",
  "generate: invalid params: widthMm must be a number",
  "コアが止まりました: generate: invalid svg: x",
])("直し方の決まっていないエラーはそのまま出す: %s", (message) => {
  expect(coreErrorMessage(message)).toBe(message);
});
