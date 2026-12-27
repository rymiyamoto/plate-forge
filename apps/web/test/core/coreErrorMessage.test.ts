import { afterEach, beforeEach, describe, expect, it, test, vi } from "vitest";
import type { MockInstance } from "vitest";

import { coreErrorMessage } from "../../src/core/coreErrorMessage";
import { lines } from "../support/message-lines.ts";
import { findRepoFiles, readRepoFile } from "../support/repo-root.ts";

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
  "読み込めない内容が含まれています\n書き出しの設定を変更するか、別のアプリで書き出してください";

const coreSource = () =>
  findRepoFiles("packages/core/**/*.go")
    .filter((f) => !f.endsWith("_test.go"))
    .map((f) => readRepoFile(f))
    .join("\n");

// ロゴでも文字でも起きうる、形の計算の失敗
const geometry = [
  "outline is outside the grid limit",
  "outline has no area",
  "outline has a coordinate that is not finite",
  "extrusion needs finite heights",
  "scale must be positive",
  "size to fit must be positive",
];

describe("SVG のエラー", () => {
  // detail はコアが返す文。word はコアのソースにある語で、変わったらここで気づく。
  // コンソールには行番号と word だけを残す（コアのソースでは数が %d のものは left）
  it.each<{ detail: string; word: string; left?: string; hint: string }>([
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
      word: "outline does not settle on the grid",
      hint: complex,
    },
    {
      detail: "extrude logo: outline could not be split into triangles",
      word: "outline could not be split into triangles",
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
    {
      detail: "line 2: more than one root element",
      word: "more than one root element",
      hint: broken,
    },
    { detail: "line 1: <path>: malformed tag", word: "malformed tag", hint: broken },
    { detail: "line 1: malformed end tag", word: "malformed end tag", hint: broken },
    { detail: "line 1: <svg>: malformed attribute", word: "malformed attribute", hint: broken },
    { detail: "line 1: <svg>: malformed value of a", word: "malformed value of", hint: broken },
    {
      detail: "line 1: <svg>: malformed & reference in a",
      word: "malformed & reference",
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
      left: "more than 128 attributes",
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
    {
      detail: "line 1: <svg>: more than 128 namespaces",
      word: "more than %d namespaces",
      left: "more than 128 namespaces",
      hint: unknown,
    },
    {
      detail: 'line 1: <path>: d: offset 1: number out of range, found "1e99"',
      word: "number out of range",
      hint: "図形が大きすぎるか、離れすぎた位置にあります\n図形を小さくして、原点の近くに配置してください",
    },
    { detail: "svg must be at most 10485760 bytes", word: "svg must be at most", hint: unknown },
    ...[
      "expected 4 numbers",
      "too many numbers",
      "expected (",
      "path must start with M",
      "expected an arc flag 0 or 1",
    ].map((word) => ({
      detail: `line 3: <path>: d: offset 7: ${word}, found end of data`,
      word,
      hint: unknown,
    })),
    ...geometry.map((word) => ({ detail: `place logo: ${word}`, word, hint: unknown })),
    // found の後ろは SVG の中の文字列
    ...["out of range", "not an SVG", "is not closed"].map((found) => ({
      detail: `line 1: <path>: d: offset 5: expected a path command, found "${found}"`,
      word: "expected a path command",
      hint: unknown,
    })),
  ])("$detail", ({ detail, word, left, hint }) => {
    expect(converted(`generate: invalid svg: ${detail}`)).toBe(
      `SVG を読み込めませんでした\n${hint}`,
    );
    const line = /^line \d+: /u.exec(detail)?.[0] ?? "";
    expect(causes()).toStrictEqual([`generate: invalid svg: ${line}${left ?? word}`]);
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
    { detail: "open: png has a bad size: 0 0", word: "png has a bad size", hint: broken },
    ...[
      "not a PNG",
      "png is truncated",
      "png checksum does not match",
      "png data is not a valid zlib stream",
      "png has no header",
      "png has an unknown format",
      "png has an unknown filter",
      "png has a bad palette",
      "png has no palette",
      "png has bad transparency",
      ...geometry,
    ].map((word) => ({ detail: `decode: ${word}`, word, hint: broken })),
  ])("$detail", ({ detail, word, hint }) => {
    expect(converted(`generate: invalid image: ${detail}`)).toBe(
      `画像を読み込めませんでした\n${hint}`,
    );
    expect(causes()).toStrictEqual([`generate: invalid image: ${word}`]);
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

describe("コンソールに残す文", () => {
  const params = ["widthMm", "heightMm", "baseMm", "raiseMm", "layerMm", "firstLayerMm"];

  // word はコアのソースにある語
  it.each<{ kind: string; detail: string; left: string; word?: string }>([
    { kind: "invalid font", detail: "no font is set", left: "no font is set" },
    { kind: "invalid font", detail: "parse: sfnt: invalid font", left: "parse" },
    {
      kind: "invalid font",
      detail: "find the glyph of U+5BAE: sfnt: invalid cmap table",
      left: "find the glyph of",
    },
    {
      kind: "invalid font",
      detail: "read the width of glyph 12: sfnt: invalid hmtx table",
      left: "read the width of glyph",
    },
    {
      kind: "invalid font",
      detail: "read the kerning of glyph 12: sfnt: invalid GPOS table",
      left: "read the kerning of glyph",
    },
    {
      kind: "invalid font",
      detail: "read glyph 12: sfnt: invalid glyph data",
      left: "read glyph",
    },
    {
      kind: "invalid font",
      detail: "read glyph 12: glyph does not start with a move",
      left: "glyph does not start with a move",
    },
    {
      kind: "invalid text",
      detail: "text is too complex: more than 60000 points",
      left: "text is too complex",
    },
    ...[
      "outline does not settle on the grid",
      "outline could not be split into triangles",
      ...geometry,
    ].map((left) => ({ kind: "invalid text", detail: `place text: ${left}`, left })),
    ...params.flatMap((key) => [
      {
        kind: "invalid params",
        detail: `${key} must be a number, got null`,
        left: `${key} must be a number`,
        word: "%s must be a number",
      },
      {
        kind: "invalid params",
        detail: `${key} must be between 0.1 and 1000 mm: 12345`,
        left: `${key} must be between`,
        word: "%s must be between",
      },
      {
        kind: "invalid params",
        detail: `${key} is out of range`,
        left: `${key} is out of range`,
        word: "%s is out of range",
      },
    ]),
    {
      kind: "invalid params",
      detail: "raiseMm must be 0 or between 0.1 and 1000 mm: 12345",
      left: "raiseMm must be 0 or between",
    },
    {
      kind: "invalid params",
      detail: "tab must be true or false",
      left: "tab must be true or false",
      word: "%s must be true or false",
    },
    ...["text", "logoArea"].map((key) => ({
      kind: "invalid params",
      detail: `${key} must be a string`,
      left: `${key} must be a string`,
      word: "%s must be a string",
    })),
    {
      kind: "invalid params",
      detail: 'logoArea must be auto, dark or different: "秘密"',
      left: "logoArea must be auto, dark or different",
    },
    ...["params must be a JSON object", "unexpected data after the JSON object"].map((left) => ({
      kind: "invalid params",
      detail: left,
      left,
    })),
    {
      kind: "invalid params",
      detail: "invalid JSON at offset 3: expected ':'",
      left: "invalid JSON",
    },
    { kind: "invalid params", detail: 'duplicate key "秘密"', left: "duplicate key" },
    { kind: "invalid params", detail: 'unknown key "秘密"', left: "unknown key" },
  ])("$kind: $detail", ({ kind, detail, left, word = left }) => {
    coreErrorMessage(`generate: ${kind}: ${detail}`);
    expect(causes()).toStrictEqual([`generate: ${kind}: ${left}`]);
    expect(coreSource()).toContain(word);
  });

  it("文に入る数は、コアの上限と同じ", () => {
    expect(coreSource()).toMatch(/\bmaxAttributes = 128\b/u);
    expect(coreSource()).toMatch(/\bmaxNamespaces = 128\b/u);
  });

  // コアは名前を 32 文字まで載せる。名前には空白と > が入らないが、入っても残さない
  it.each([
    { detail: "line 4: <秘密> is not closed", left: "line 4: is not closed" },
    { detail: "line 4: <a>: b\nline 9: 秘密> is not closed", left: "line 4: is not closed" },
    { detail: "line 2: unexpected </秘密>", left: "line 2: unexpected <" },
    { detail: "line 1: <秘密>: malformed attribute", left: "line 1: malformed attribute" },
    { detail: "line 1: <svg>: malformed value of 秘密", left: "line 1: malformed value of" },
    {
      detail: "line 1: <svg>: malformed & reference in 秘密",
      left: "line 1: malformed & reference",
    },
    { detail: "line 1: <svg>: duplicate attribute 秘密", left: "line 1: duplicate attribute" },
    {
      detail: "line 1: <秘密>: not an SVG: the root element is <秘密>",
      left: "line 1: not an SVG",
    },
    {
      detail: "line 1: <svg>: viewBox: width and height must be positive: 12345 -12345",
      left: "line 1: width and height must be positive",
    },
    {
      detail: 'line 1: <秘密>: d: offset 5: expected a path command, found "秘密, found 秘密"',
      left: "line 1: expected a path command",
    },
    { detail: "line 7: <秘密>: 決めていない文 12345", left: "line 7" },
    { detail: "<秘密>: line 7: 決めていない文", left: undefined },
  ])("SVG の中の文字列は残さない: $detail", ({ detail, left }) => {
    coreErrorMessage(`generate: invalid svg: ${detail}`);
    expect(causes()).toStrictEqual([
      ["generate: invalid svg", left].filter((part) => part !== undefined).join(": "),
    ]);
    expect(String(causes())).not.toMatch(/秘密|12345/u);
  });
});

test.each([
  {
    text: "generate: invalid params: widthMm must be a number",
    cause: "generate: invalid params: widthMm must be a number",
  },
  ...[
    "paramsJSON (string) is required",
    "format (string) is required",
    "font (Uint8Array) is required",
  ].map((left) => ({ text: `generate: ${left}`, cause: `generate: ${left}` })),
  { text: "generate: logo must be a Uint8Array", cause: "generate: must be a Uint8Array" },
  { text: 'generate: unknown format "秘密"', cause: "generate: unknown format" },
  {
    text: "generate: make the stand: loft stand: loft needs two or more levels",
    cause: "generate: make the stand",
  },
  { text: "generate: extrude base: outline has no area", cause: "generate: extrude base" },
  { text: "generate: 秘密", cause: "generate" },
  { text: "generate: invalid image", cause: "generate" },
  { text: "bad: generate: invalid svg: 秘密", cause: "不明なエラー" },
])("直し方の決まっていない文は画面に出さず、コンソールに残す: $text", ({ text, cause }) => {
  expect(converted(text)).toBe(
    "うまく処理できませんでした\n画像・文字・サイズのいずれかを変更してください",
  );
  expect(logged.mock.calls).toStrictEqual([["コアが入力を受け付けませんでした:", cause]]);
});
