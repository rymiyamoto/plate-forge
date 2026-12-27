import type { Message } from "../model/message";

// コアが返す警告のコードごとの文言
export const warningMessages: Record<string, Message> = {
  exceeds_bed: {
    title: "プレートが A1 mini のベッド（180 mm）より大きいです",
    details: ["スタンドに立てるときは、縦に 10 mm を足した大きさで見ます"],
  },
  base_too_thin: { title: "土台の厚さが推奨の 2.4〜3.0 mm より薄いです", details: [] },
  base_too_thick: { title: "土台の厚さが推奨の 2.4〜3.0 mm より厚いです", details: [] },
  base_off_layers: {
    title: "土台の厚さが層の境目にそろわないので、色の境目がずれます",
    details: [
      "土台の厚さから初層の高さを引いた値が、積層ピッチで割り切れるようにしてください",
      "例: 初層もピッチも 0.2 mm なら 2.4・2.6・2.8 mm",
    ],
  },
  base_below_first_layer: {
    title: "土台が初層より薄いので、色の境目がずれます",
    details: ["土台の厚さを初層の高さ以上にしてください"],
  },
  raise_below_layer: {
    title: "盛り上げが積層ピッチより薄いので、ロゴや文字が 1 層も刷られないことがあります",
    details: ["盛り上げを積層ピッチ以上にしてください（目安は 1.6 mm）"],
  },
  tab_too_thick: {
    title: "スタンド用のタブが厚く、台座のスロット（3.4 mm）に入らない見込みです",
    details: ["土台の厚さを 2.4〜3.2 mm にしてください"],
  },
  tab_too_loose: {
    title: "スタンド用のタブが薄く、台座のスロット（3.4 mm）に差してもぐらつく見込みです",
    details: ["土台の厚さを 2.4〜3.2 mm にしてください"],
  },
  svg_multiple_colors: {
    title: "SVG の色の違いは反映しません",
    details: ["白は土台のまま残し、ほかの色はどれも同じ 1 色で盛り上げます"],
  },
  svg_style_element: {
    title: "SVG の <style> は読めません",
    details: ["色や形が違うときは、スタイルを要素の属性にして書き出してください"],
  },
  svg_stroke_only: {
    title: "線だけの図形と、白い塗りに付いた線は省きました",
    details: ["線をアウトライン化して（塗りのパスにして）ください"],
  },
  svg_use: {
    title: "複製した図形（use）は省きました",
    details: ["シンボルやクローンの参照を解除して書き出してください"],
  },
  svg_clip: {
    title: "クリップとマスクは反映していません",
    details: ["形が違うときは、パスそのものを切り抜いてください"],
  },
  svg_text: { title: "文字は省きました", details: ["文字をアウトライン化してください"] },
  svg_image: {
    title: "読めない画像は省きました",
    details: [
      "読めるのは、SVG に埋め込んだ PNG だけです",
      "PNG を埋め込むか、トレースしてパスにしてください",
    ],
  },
  svg_image_too_large: {
    title: "画像が大きすぎるか細かすぎるので省きました",
    details: ["画像を縮めるか、白と黒だけの絵にしてください"],
  },
  svg_image_tones: {
    title:
      "2 色以上か濃淡のある画像は、濃い部分をどれも同じ 1 色で盛り上げ、薄い部分は土台のまま残します",
    details: ["形が違うときは、ロゴにする部分を黒、残す部分を白にした画像を埋め込んでください"],
  },
  svg_paint_server: {
    title: "グラデーションや模様は、図形全体を塗ったものとして扱います",
    details: ["形が違うときは、単色の塗りのパスにしてください"],
  },
  svg_nested_svg: {
    title: "入れ子の svg の位置と大きさは反映していません",
    details: ["形が違うときは、入れ子を解除して書き出してください"],
  },
  svg_entity: {
    title: "SVG の中の参照（&名前;）は読めません",
    details: ["形が違うときは、別の設定かツールで書き出し直してください"],
  },
  svg_root_transform: {
    title: "SVG 全体にかけた変形（transform）は反映していません",
    details: ["向きや形が違うときは、図形のほうを変形してください"],
  },
  svg_css_geometry: {
    title: "CSS で書いた変形・位置・寸法は反映していません",
    details: ["形が違うときは、要素の属性にして書き出してください"],
  },
  svg_no_shapes: {
    title: "ロゴにできる形がないので、ロゴは載せていません",
    details: [
      "塗りの図形がないか、画像の濃い部分が細かい点や薄い線だけか、白い塗りですべて隠れているか、プレートが小さすぎてつぶれています",
      "塗りのパスを SVG の表示範囲（viewBox）の中で白い塗りより手前に置くか、画像の濃い部分を太くするか、プレートを大きくしてください",
    ],
  },
  image_tones: {
    title: "2 色以上か濃淡のある画像です",
    details: [
      "ロゴにする部分はどれも同じ 1 色になり、接した色の境目は出ません",
      "盛り上がらない色があるかもしれません",
      "形が違うときは「ロゴにする部分」を切り替えるか、ロゴにする部分を黒、残す部分を白にした画像にしてください",
    ],
  },
  image_no_shapes: {
    title: "ロゴにできる形がないので、ロゴは載せていません",
    details: [
      "画像がすべて透明か、ロゴにする部分がないか、細かい点や薄い線だけか、プレートが小さすぎてつぶれています",
      "「ロゴにする部分」を切り替えるか、絵を太くするか、プレートを大きくしてください",
    ],
  },
  text_missing_glyphs: {
    title: "選んだフォントにない文字は省きました（絵文字など）",
    details: ["別のフォントを選ぶか、ほかの文字に替えてください"],
  },
  text_variation_ignored: {
    title: "異体字の指定は反映できないので、普通の字形にしました",
    details: ["思った形と違うかもしれないので、プレビューで確かめてください"],
  },
  text_no_shapes: {
    title: "文字の形がないか、プレートが小さすぎてつぶれるため、文字は載せていません",
    details: ["別の文字にするか、プレートを大きくしてください"],
  },
  text_shrunk: {
    title: "指定の大きさでは入りきらないので、文字を縮めました",
    details: ["改行するか、文字を減らすか、文字の大きさを下げるか、プレートを大きくしてください"],
  },
  text_too_small: {
    title: "日本語の文字が 6 mm より小さいので、印刷でつぶれる見込みです",
    details: ["6 mm 以上になるよう、文字を大きくするか、減らすか、プレートを大きくしてください"],
  },
};

// warningMessages に無いコードのとき
export const unknownWarning: Message = {
  title: "思った形と違うところがあるかもしれません",
  details: ["プレビューで確認してください"],
};

// 0 mm はコアが「盛り上げなし」として受け付けて警告も返さないので、画面が足す。
// 下限の 0.1 mm は packages/core/domain/params/params.go の minDimMM と合わせる。目安は docs/printing.md の値
export const notRaisedCode = "not_raised";
export const notRaised: Message = {
  title: "盛り上げが 0 mm なので、ロゴや文字は出ません",
  details: ["0.1 mm 以上で画面に出ますが、刷るには層の高さより厚くしてください（目安は 1.6 mm）"],
};
