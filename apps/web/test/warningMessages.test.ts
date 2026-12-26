import { describe, expect, it, test } from "vitest";

import { notRaised, warningMessages } from "../src/components/warningMessages";
import { findRepoFiles, readRepoFile } from "./repo-root.ts";

// Go の Warn で始まる名前の宣言から、警告のコードを読む。読めない書き方は見落とさずに落とす
function warningCodes(source: string): string[] {
  return source
    .split("\n")
    .filter((line) => /^(?:(?:const|var)\s+|\s+)(?:\w+,\s*)*Warn[A-Z]\w*(?:[\s,].*)?$/u.test(line))
    .map((line) => {
      const code =
        /^(?:const)?\s+Warn\w+(?:\s+string)?\s*=\s*(?:"(?<quoted>[^"\\]+)"|`(?<raw>[^`]+)`)\s*(?:\/\/.*)?$/u.exec(
          line,
        )?.groups;
      if (!code) {
        throw new Error(`警告のコードを読めない宣言: ${line.trim()}`);
      }
      return code.quoted ?? code.raw ?? "";
    });
}

describe("警告のコードの読み取り", () => {
  it.each([
    { name: "1 行の const", source: 'const WarnA = "a"', want: ["a"] },
    {
      name: "まとめた const",
      source: 'const (\n\tWarnA  = "a"\n\tWarnBC = "b"\n)',
      want: ["a", "b"],
    },
    { name: "型つき", source: 'const WarnA string = "a"\n\tWarnB string = "b"', want: ["a", "b"] },
    { name: "バッククォート", source: "const WarnA = `a`", want: ["a"] },
    { name: "後ろのコメント", source: '\tWarnA = "a" // 説明', want: ["a"] },
    {
      name: "宣言でない行",
      source: '\t// WarnA = "a"\n\tWarnings []string\n\td.warn(WarnA)\n\treturn append(w, WarnA)',
      want: [],
    },
  ])("$name", ({ source, want }) => {
    expect(warningCodes(source)).toStrictEqual(want);
  });

  it.each([
    { name: "2 つをまとめた宣言", source: 'const WarnA, WarnB = "a", "b"' },
    { name: "後ろの名前だけが Warn", source: 'const other, WarnB = "a", "b"' },
    { name: "連結", source: 'const WarnA = "a" + suffix' },
    { name: "別の型", source: 'const WarnA Code = "a"' },
    { name: "値のない宣言", source: "const (\n\tWarnA\n)" },
    { name: "var", source: 'var WarnA = "a"' },
  ])("$name は落とす", ({ source }) => {
    expect(() => warningCodes(source)).toThrow("警告のコードを読めない宣言");
  });
});

// 文言のないコードは、画面にそのまま出てしまう
test("コアの警告のコードと画面の文言が過不足なくそろう", () => {
  const codes = findRepoFiles("packages/core/**/*.go")
    .filter((f) => !f.endsWith("_test.go"))
    .flatMap((f) => warningCodes(readRepoFile(f)));
  expect(new Set(codes)).toStrictEqual(new Set(Object.keys(warningMessages)));
});

describe("文言", () => {
  // 見出しは何が起きたかの 1 文で、続きは直し方や説明を 1 行ずつ
  it.each([
    {
      code: "exceeds_bed",
      want: [
        "プレートが A1 mini のベッド（180 mm）より大きいです",
        "スタンドに立てるときは、縦に 10 mm を足した大きさで見ます",
      ],
    },
    { code: "base_too_thin", want: ["土台の厚さが推奨の 2.4〜3.0 mm より薄いです"] },
    { code: "base_too_thick", want: ["土台の厚さが推奨の 2.4〜3.0 mm より厚いです"] },
    {
      code: "base_off_layers",
      want: [
        "土台の厚さが層の境目にそろわないので、色の境目がずれます",
        "土台の厚さから初層の高さを引いた値が、積層ピッチで割り切れるようにしてください",
        "例: 初層もピッチも 0.2 mm なら 2.4・2.6・2.8 mm",
      ],
    },
    {
      code: "base_below_first_layer",
      want: [
        "土台が初層より薄いので、色の境目がずれます",
        "土台の厚さを初層の高さ以上にしてください",
      ],
    },
    {
      code: "raise_below_layer",
      want: [
        "盛り上げが積層ピッチより薄いので、ロゴや文字が 1 層も刷られないことがあります",
        "盛り上げを積層ピッチ以上にしてください（目安は 1.6 mm）",
      ],
    },
    {
      code: "tab_too_thick",
      want: [
        "スタンド用のタブが厚く、台座のスロット（3.4 mm）に入らない見込みです",
        "土台の厚さを 2.4〜3.2 mm にしてください",
      ],
    },
    {
      code: "tab_too_loose",
      want: [
        "スタンド用のタブが薄く、台座のスロット（3.4 mm）に差してもぐらつく見込みです",
        "土台の厚さを 2.4〜3.2 mm にしてください",
      ],
    },
    {
      code: "svg_multiple_colors",
      want: [
        "SVG の色の違いは反映しません",
        "白は土台のまま残し、ほかの色はどれも同じ 1 色で盛り上げます",
      ],
    },
    {
      code: "svg_style_element",
      want: [
        "SVG の <style> は読めません",
        "色や形が違うときは、スタイルを要素の属性にして書き出してください",
      ],
    },
    {
      code: "svg_stroke_only",
      want: [
        "線だけの図形と、白い塗りに付いた線は省きました",
        "線をアウトライン化して（塗りのパスにして）ください",
      ],
    },
    {
      code: "svg_use",
      want: [
        "複製した図形（use）は省きました",
        "シンボルやクローンの参照を解除して書き出してください",
      ],
    },
    {
      code: "svg_clip",
      want: [
        "クリップとマスクは反映していません",
        "形が違うときは、パスそのものを切り抜いてください",
      ],
    },
    { code: "svg_text", want: ["文字は省きました", "文字をアウトライン化してください"] },
    {
      code: "svg_image",
      want: [
        "読めない画像は省きました",
        "読めるのは、SVG に埋め込んだ PNG だけです",
        "PNG を埋め込むか、トレースしてパスにしてください",
      ],
    },
    {
      code: "svg_image_too_large",
      want: [
        "画像が大きすぎるか細かすぎるので省きました",
        "画像を縮めるか、白と黒だけの絵にしてください",
      ],
    },
    {
      code: "svg_image_tones",
      want: [
        "2 色以上か濃淡のある画像は、濃い部分をどれも同じ 1 色で盛り上げ、薄い部分は土台のまま残します",
        "形が違うときは、ロゴにする部分を黒、残す部分を白にした画像を埋め込んでください",
      ],
    },
    {
      code: "svg_paint_server",
      want: [
        "グラデーションや模様は、図形全体を塗ったものとして扱います",
        "形が違うときは、単色の塗りのパスにしてください",
      ],
    },
    {
      code: "svg_nested_svg",
      want: [
        "入れ子の svg の位置と大きさは反映していません",
        "形が違うときは、入れ子を解除して書き出してください",
      ],
    },
    {
      code: "svg_entity",
      want: [
        "SVG の中の参照（&名前;）は読めません",
        "形が違うときは、別の設定かツールで書き出し直してください",
      ],
    },
    {
      code: "svg_root_transform",
      want: [
        "SVG 全体にかけた変形（transform）は反映していません",
        "向きや形が違うときは、図形のほうを変形してください",
      ],
    },
    {
      code: "svg_css_geometry",
      want: [
        "CSS で書いた変形・位置・寸法は反映していません",
        "形が違うときは、要素の属性にして書き出してください",
      ],
    },
    {
      code: "svg_no_shapes",
      want: [
        "ロゴにできる形がないので、ロゴは載せていません",
        "塗りの図形がないか、画像の濃い部分が細かい点や薄い線だけか、白い塗りですべて隠れているか、プレートが小さすぎてつぶれています",
        "塗りのパスを SVG の表示範囲（viewBox）の中で白い塗りより手前に置くか、画像の濃い部分を太くするか、プレートを大きくしてください",
      ],
    },
    {
      code: "image_tones",
      want: [
        "2 色以上か濃淡のある画像です",
        "ロゴにする部分はどれも同じ 1 色になり、接した色の境目は出ません",
        "盛り上がらない色があるかもしれません",
        "形が違うときは「ロゴにする部分」を切り替えるか、ロゴにする部分を黒、残す部分を白にした画像にしてください",
      ],
    },
    {
      code: "image_no_shapes",
      want: [
        "ロゴにできる形がないので、ロゴは載せていません",
        "画像がすべて透明か、ロゴにする部分がないか、細かい点や薄い線だけか、プレートが小さすぎてつぶれています",
        "「ロゴにする部分」を切り替えるか、絵を太くするか、プレートを大きくしてください",
      ],
    },
    {
      code: "text_missing_glyphs",
      want: [
        "選んだフォントにない文字は省きました（絵文字など）",
        "別のフォントを選ぶか、ほかの文字に替えてください",
      ],
    },
    {
      code: "text_variation_ignored",
      want: [
        "異体字の指定は反映できないので、普通の字形にしました",
        "思った形と違うかもしれないので、プレビューで確かめてください",
      ],
    },
    {
      code: "text_no_shapes",
      want: [
        "文字の形がないか、プレートが小さすぎてつぶれるため、文字は載せていません",
        "別の文字にするか、プレートを大きくしてください",
      ],
    },
    {
      code: "text_shrunk",
      want: [
        "指定の大きさでは入りきらないので、文字を縮めました",
        "改行するか、文字を減らすか、文字の大きさを下げるか、プレートを大きくしてください",
      ],
    },
    {
      code: "text_too_small",
      want: [
        "日本語の文字が 6 mm より小さいので、印刷でつぶれる見込みです",
        "6 mm 以上になるよう、文字を大きくするか、減らすか、プレートを大きくしてください",
      ],
    },
    {
      code: "notRaised",
      want: [
        "盛り上げが 0 mm なので、ロゴや文字は出ません",
        "0.1 mm 以上で画面に出ますが、刷るには層の高さより厚くしてください（目安は 1.6 mm）",
      ],
    },
  ])("$code は $want", ({ code, want }) => {
    const { title, details } = { ...warningMessages, notRaised }[code] ?? {};
    expect([title, ...(details ?? [])]).toStrictEqual(want);
    expect(want.join("")).not.toContain("。");
  });
});
