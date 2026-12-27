import { describe, expect, it, test } from "vitest";

import { noTowerSpace, notRaised, warningMessages } from "../../src/content/warningMessages";
import { findRepoFiles, readRepoFile } from "../support/repo-root.ts";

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
        "スタンドを付ける場合は、縦に 10 mm を加えた大きさで判定します",
      ],
    },
    { code: "base_too_thin", want: ["土台の厚さが推奨の 2.4〜3.0 mm より薄いです"] },
    { code: "base_too_thick", want: ["土台の厚さが推奨の 2.4〜3.0 mm より厚いです"] },
    {
      code: "base_off_layers",
      want: [
        "土台の厚さが層の境目と合わないため、色の境目がずれます",
        "土台の厚さから1層目の高さを引いた値が、積層ピッチで割り切れるようにしてください",
        "例: 1層目の高さも積層ピッチも 0.2 mm なら 2.4・2.6・2.8 mm",
      ],
    },
    {
      code: "base_below_first_layer",
      want: [
        "土台が1層目より薄いため、色の境目がずれます",
        "土台の厚さを1層目の高さ以上にしてください",
      ],
    },
    {
      code: "raise_below_layer",
      want: [
        "ロゴ・文字の厚さが積層ピッチより薄いため、1 層も印刷されないことがあります",
        "ロゴ・文字の厚さを積層ピッチ以上にしてください（目安は 1.6 mm）",
      ],
    },
    {
      code: "tab_too_thick",
      want: [
        "プレートのタブが厚く、スタンドの差し込み口（3.4 mm）に入らない可能性があります",
        "土台の厚さを 2.4〜3.2 mm にしてください",
      ],
    },
    {
      code: "tab_too_loose",
      want: [
        "プレートのタブが薄く、スタンドの差し込み口（3.4 mm）に差してもぐらつく可能性があります",
        "土台の厚さを 2.4〜3.2 mm にしてください",
      ],
    },
    {
      code: "svg_multiple_colors",
      want: [
        "SVG の色の違いは反映されません",
        "白は土台のまま残り、ほかの色はすべて同じ 1 色で盛り上がります",
      ],
    },
    {
      code: "svg_style_element",
      want: [
        "SVG の <style> は反映されません",
        "色や形が違う場合は、スタイルを要素の属性に変換して書き出してください",
      ],
    },
    {
      code: "svg_stroke_only",
      want: [
        "線だけの図形と、白い塗りに付いた線は除外しました",
        "線をアウトライン化（塗りのパスに変換）してください",
      ],
    },
    {
      code: "svg_use",
      want: [
        "複製した図形（use）は除外しました",
        "シンボルやクローンの参照を解除して書き出してください",
      ],
    },
    {
      code: "svg_clip",
      want: ["クリップとマスクは反映されません", "形が違う場合は、パス自体を切り抜いてください"],
    },
    {
      code: "svg_text",
      want: ["SVG の中の文字は除外しました", "文字をアウトライン化してください"],
    },
    {
      code: "svg_image",
      want: [
        "読み込めない画像は除外しました",
        "対応しているのは、SVG に埋め込んだ PNG だけです",
        "PNG を埋め込むか、トレースしてパスに変換してください",
      ],
    },
    {
      code: "svg_image_too_large",
      want: [
        "画像が大きすぎるか細かすぎるため、除外しました",
        "画像を縮小するか、白黒の画像に変更してください",
      ],
    },
    {
      code: "svg_image_tones",
      want: [
        "2 色以上か濃淡のある画像は、濃い部分だけを同じ 1 色で盛り上げます",
        "薄い部分は土台のまま残ります",
        "形が違う場合は、ロゴにする部分を黒、残す部分を白にした画像を埋め込んでください",
      ],
    },
    {
      code: "svg_paint_server",
      want: [
        "グラデーションや模様は、図形全体の塗りとして扱います",
        "形が違う場合は、単色の塗りのパスに変更してください",
      ],
    },
    {
      code: "svg_nested_svg",
      want: [
        "入れ子になった svg の位置とサイズは反映されません",
        "形が違う場合は、入れ子を解除して書き出してください",
      ],
    },
    {
      code: "svg_entity",
      want: [
        "SVG の中の参照（&名前;）は反映されません",
        "形が違う場合は、書き出しの設定を変更するか、別のアプリで書き出してください",
      ],
    },
    {
      code: "svg_root_transform",
      want: [
        "SVG 全体に適用した変形（transform）は反映されません",
        "向きや形が違う場合は、図形自体を変形してください",
      ],
    },
    {
      code: "svg_css_geometry",
      want: [
        "CSS で指定した変形・位置・寸法は反映されません",
        "形が違う場合は、要素の属性に変換して書き出してください",
      ],
    },
    {
      code: "svg_no_shapes",
      want: [
        "ロゴにできる形がないため、ロゴは追加されていません",
        "塗りの図形がない、白い塗りで隠れている、画像の濃い部分が細かい点や薄い線だけ、プレートが小さすぎる、のいずれかです",
        "塗りのパスを SVG の表示範囲（viewBox）の中で白い塗りより手前に配置するか、画像の濃い部分を太くするか、プレートを大きくしてください",
      ],
    },
    {
      code: "image_tones",
      want: [
        "2 色以上か濃淡のある画像です",
        "ロゴにする部分はすべて同じ 1 色になり、接した色の境目は表示されません",
        "盛り上がらない色が含まれる場合があります",
        "形が違う場合は「ロゴにする部分」を切り替えるか、ロゴにする部分を黒、残す部分を白にした画像に変更してください",
      ],
    },
    {
      code: "image_no_shapes",
      want: [
        "ロゴにできる形がないため、ロゴは追加されていません",
        "画像がすべて透明、ロゴにする部分がない、細かい点や薄い線だけ、プレートが小さすぎる、のいずれかです",
        "「ロゴにする部分」を切り替えるか、絵を太くするか、プレートを大きくしてください",
      ],
    },
    {
      code: "text_missing_glyphs",
      want: [
        "選択したフォントにない文字は除外しました（絵文字など）",
        "別のフォントを選択するか、ほかの文字に変更してください",
      ],
    },
    {
      code: "text_variation_ignored",
      want: [
        "異体字の指定は反映できないため、標準の字形にしました",
        "思った形と違う可能性があるため、プレビューで確認してください",
      ],
    },
    {
      code: "text_no_shapes",
      want: [
        "表示できる文字がないか、プレートが小さすぎるため、文字は追加されていません",
        "別の文字に変更するか、プレートを大きくしてください",
      ],
    },
    {
      code: "text_shrunk",
      want: [
        "指定した大きさでは入りきらないため、文字を縮小しました",
        "改行する、文字を減らす、文字を小さくする、プレートを大きくする、のいずれかを行ってください",
      ],
    },
    {
      code: "text_too_small",
      want: [
        "日本語の文字が 6 mm より小さいため、印刷でつぶれるおそれがあります",
        "6 mm 以上になるよう、文字を大きくするか、文字数を減らすか、プレートを大きくしてください",
      ],
    },
    {
      code: "notRaised",
      want: [
        "ロゴ・文字の厚さが 0 mm のため、ロゴや文字は表示されません",
        "0.1 mm 以上で表示されますが、印刷するには積層ピッチより厚くしてください（目安は 1.6 mm）",
      ],
    },
    {
      code: "noTowerSpace",
      want: [
        "プライムタワーを置く空きがないため、Bambu Studio でオフにしてください",
        "「その他」タブの「プライムタワー」にある「有効化」のチェックを外して、スライスしてください",
        "仕上がりが少し落ちることがあります",
        "中か小にすると、プライムタワーを置けます",
      ],
    },
  ])("$code は $want", ({ code, want }) => {
    const { title, details } = { ...warningMessages, notRaised, noTowerSpace }[code] ?? {};
    expect([title, ...(details ?? [])]).toStrictEqual(want);
    expect(want.join("")).not.toContain("。");
  });
});
