import { afterEach, beforeEach, describe, expect, it, test, vi } from "vitest";
import type { MockInstance } from "vitest";

import { coreErrorMessage } from "../src/core/coreErrorMessage";
import { lines } from "./message-lines.ts";
import { findRepoFiles, readRepoFile } from "./repo-root.ts";

let logged: MockInstance<typeof console.error>;

beforeEach(() => {
  logged = vi.spyOn(console, "error").mockImplementation(() => {});
});

afterEach(() => {
  logged.mockRestore();
});

const converted = (text: string) => lines(coreErrorMessage(text));
// コンソールに残した中身
const causes = () => logged.mock.calls.map(([, cause]) => cause as unknown);

const complex = "形が複雑すぎます\n図形を結合するか、パスを単純にしてください";
const broken = "ファイルが破損している可能性があります\nもう一度書き出してから選択してください";
const unknown =
  "対応していない内容が含まれています\n書き出しの設定を変更するか、別のアプリで書き出してください";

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
      hint: "SVG 形式のファイルではないようです\nSVG・PNG・JPG のいずれかのファイルを選択してください",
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
      hint: "図形が大きすぎるか、離れすぎた位置にあります\n図形を小さくして、原点の近くに配置してください",
    },
    {
      detail: "line 1: <circle>: r: % needs a viewBox",
      word: "% needs a viewBox",
      hint: "% で指定された寸法を計算できません\nviewBox を設定して書き出してください",
    },
    {
      detail: 'line 1: <rect>: width: offset 1: unsupported unit, found "em"',
      word: "unsupported unit",
      hint: "対応していない単位が使われています\n寸法を px か mm にして書き出してください",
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
    expect(converted(`generate: invalid svg: ${detail}`)).toBe(
      `SVG を読み込めませんでした\n${hint}`,
    );
    // SVG の中の文字列は残さない
    expect(causes()).toStrictEqual([
      `generate: invalid svg: ${detail.replace(/, found .*$/u, "")}`,
    ]);
    expect(coreSource()).toContain(word);
  });
});

describe("画像のエラー", () => {
  const fine =
    "画像が細かすぎます\n写真ではなく、白黒のはっきりした画像を選択するか、画像を縮小してください";

  it.each([
    {
      detail: "image is too large: 65537×1",
      word: "image is too large",
      hint: "画像が大きすぎます\n縮小してから選択してください",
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
    expect(converted(`generate: invalid image: ${detail}`)).toBe(
      `画像を読み込めませんでした\n${hint}`,
    );
    expect(causes()).toStrictEqual([`generate: invalid image: ${detail}`]);
    expect(coreSource()).toContain(word);
  });
});

describe("文字とフォントのエラー", () => {
  const longText = "文字が長すぎます\n空白と改行を含めて 200 文字以内で入力してください";
  const badSize = "文字の大きさは、1〜1000 mm の数値で入力してください";

  it.each([
    {
      message: "invalid font: no font is set",
      word: "no font is set",
      want: "フォントを読み込めませんでした\n別のフォントを選択してください",
    },
    {
      message: "invalid text: text is too complex: more than 60000 points",
      word: "text is too complex",
      want: "文字を処理できませんでした\n形が複雑すぎます\n文字を減らしてください",
    },
    {
      message: "invalid text: place text: outline does not settle on the grid",
      word: "place text",
      want: "文字を処理できませんでした\n別の文字か、別のフォントに変更してください",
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
    expect(converted(`generate: ${message}`)).toBe(want);
    expect(coreSource()).toContain(word);
  });

  it("案内する上限と範囲は、コアと同じ", () => {
    expect(coreSource()).toMatch(/\bmaxTextRunes\s+= 200\b/u);
    expect(coreSource()).toMatch(/\bminTextMM\s+= 1\.0\b/u);
    expect(coreSource()).toMatch(/\bmaxDimMM\s+= 1000\.0\b/u);
  });
});

test.each([
  { text: "generate: invalid image", cause: "generate: invalid image" },
  {
    text: "generate: invalid params: widthMm must be a number",
    cause: "generate: invalid params: widthMm must be a number",
  },
  { text: "bad: generate: invalid svg: x", cause: "bad: generate: invalid svg: x" },
  { text: 'bad: offset 1: x, found "a, found b"', cause: "bad: offset 1: x" },
])("直し方の決まっていない文は画面に出さず、コンソールに残す: $text", ({ text, cause }) => {
  expect(converted(text)).toBe(
    "うまく処理できませんでした\n画像・文字・サイズのいずれかを変更してください",
  );
  expect(logged.mock.calls).toStrictEqual([["コアが入力を受け付けませんでした:", cause]]);
});
