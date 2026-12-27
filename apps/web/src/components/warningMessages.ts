import type { Message } from "../model/message";

// コアが返す警告のコードごとの文言
export const warningMessages: Record<string, Message> = {
  exceeds_bed: {
    title: "プレートが A1 mini のベッド（180 mm）より大きいです",
    details: ["スタンドを付ける場合は、縦に 10 mm を加えた大きさで判定します"],
  },
  base_too_thin: { title: "土台の厚さが推奨の 2.4〜3.0 mm より薄いです", details: [] },
  base_too_thick: { title: "土台の厚さが推奨の 2.4〜3.0 mm より厚いです", details: [] },
  base_off_layers: {
    title: "土台の厚さが層の境目と合わないため、色の境目がずれます",
    details: [
      "土台の厚さから1層目の高さを引いた値が、積層ピッチで割り切れるようにしてください",
      "例: 1層目の高さも積層ピッチも 0.2 mm なら 2.4・2.6・2.8 mm",
    ],
  },
  base_below_first_layer: {
    title: "土台が1層目より薄いため、色の境目がずれます",
    details: ["土台の厚さを1層目の高さ以上にしてください"],
  },
  raise_below_layer: {
    title: "ロゴ・文字の厚さが積層ピッチより薄いため、1 層も印刷されないことがあります",
    details: ["ロゴ・文字の厚さを積層ピッチ以上にしてください（目安は 1.6 mm）"],
  },
  tab_too_thick: {
    title: "プレートのタブが厚く、スタンドの差し込み口（3.4 mm）に入らない可能性があります",
    details: ["土台の厚さを 2.4〜3.2 mm にしてください"],
  },
  tab_too_loose: {
    title: "プレートのタブが薄く、スタンドの差し込み口（3.4 mm）に差してもぐらつく可能性があります",
    details: ["土台の厚さを 2.4〜3.2 mm にしてください"],
  },
  svg_multiple_colors: {
    title: "SVG の色の違いは反映されません",
    details: ["白は土台のまま残り、ほかの色はすべて同じ 1 色で盛り上がります"],
  },
  svg_style_element: {
    title: "SVG の <style> は反映されません",
    details: ["色や形が違う場合は、スタイルを要素の属性に変換して書き出してください"],
  },
  svg_stroke_only: {
    title: "線だけの図形と、白い塗りに付いた線は除外しました",
    details: ["線をアウトライン化（塗りのパスに変換）してください"],
  },
  svg_use: {
    title: "複製した図形（use）は除外しました",
    details: ["シンボルやクローンの参照を解除して書き出してください"],
  },
  svg_clip: {
    title: "クリップとマスクは反映されません",
    details: ["形が違う場合は、パス自体を切り抜いてください"],
  },
  svg_text: {
    title: "SVG の中の文字は除外しました",
    details: ["文字をアウトライン化してください"],
  },
  svg_image: {
    title: "読み込めない画像は除外しました",
    details: [
      "対応しているのは、SVG に埋め込んだ PNG だけです",
      "PNG を埋め込むか、トレースしてパスに変換してください",
    ],
  },
  svg_image_too_large: {
    title: "画像が大きすぎるか細かすぎるため、除外しました",
    details: ["画像を縮小するか、白黒の画像に変更してください"],
  },
  svg_image_tones: {
    title: "2 色以上か濃淡のある画像は、濃い部分だけを同じ 1 色で盛り上げます",
    details: [
      "薄い部分は土台のまま残ります",
      "形が違う場合は、ロゴにする部分を黒、残す部分を白にした画像を埋め込んでください",
    ],
  },
  svg_paint_server: {
    title: "グラデーションや模様は、図形全体の塗りとして扱います",
    details: ["形が違う場合は、単色の塗りのパスに変更してください"],
  },
  svg_nested_svg: {
    title: "入れ子になった svg の位置とサイズは反映されません",
    details: ["形が違う場合は、入れ子を解除して書き出してください"],
  },
  svg_entity: {
    title: "SVG の中の参照（&名前;）は反映されません",
    details: ["形が違う場合は、書き出しの設定を変更するか、別のアプリで書き出してください"],
  },
  svg_root_transform: {
    title: "SVG 全体に適用した変形（transform）は反映されません",
    details: ["向きや形が違う場合は、図形自体を変形してください"],
  },
  svg_css_geometry: {
    title: "CSS で指定した変形・位置・寸法は反映されません",
    details: ["形が違う場合は、要素の属性に変換して書き出してください"],
  },
  svg_no_shapes: {
    title: "ロゴにできる形がないため、ロゴは追加されていません",
    details: [
      "塗りの図形がない、白い塗りで隠れている、画像の濃い部分が細かい点や薄い線だけ、プレートが小さすぎる、のいずれかです",
      "塗りのパスを SVG の表示範囲（viewBox）の中で白い塗りより手前に配置するか、画像の濃い部分を太くするか、プレートを大きくしてください",
    ],
  },
  image_tones: {
    title: "2 色以上か濃淡のある画像です",
    details: [
      "ロゴにする部分はすべて同じ 1 色になり、接した色の境目は表示されません",
      "盛り上がらない色が含まれる場合があります",
      "形が違う場合は「ロゴにする部分」を切り替えるか、ロゴにする部分を黒、残す部分を白にした画像に変更してください",
    ],
  },
  image_no_shapes: {
    title: "ロゴにできる形がないため、ロゴは追加されていません",
    details: [
      "画像がすべて透明、ロゴにする部分がない、細かい点や薄い線だけ、プレートが小さすぎる、のいずれかです",
      "「ロゴにする部分」を切り替えるか、絵を太くするか、プレートを大きくしてください",
    ],
  },
  text_missing_glyphs: {
    title: "選択したフォントにない文字は除外しました（絵文字など）",
    details: ["別のフォントを選択するか、ほかの文字に変更してください"],
  },
  text_variation_ignored: {
    title: "異体字の指定は反映できないため、標準の字形にしました",
    details: ["思った形と違う可能性があるため、プレビューで確認してください"],
  },
  text_no_shapes: {
    title: "表示できる文字がないか、プレートが小さすぎるため、文字は追加されていません",
    details: ["別の文字に変更するか、プレートを大きくしてください"],
  },
  text_shrunk: {
    title: "指定した大きさでは入りきらないため、文字を縮小しました",
    details: [
      "改行する、文字を減らす、文字を小さくする、プレートを大きくする、のいずれかを行ってください",
    ],
  },
  text_too_small: {
    title: "日本語の文字が 6 mm より小さいため、印刷でつぶれるおそれがあります",
    details: [
      "6 mm 以上になるよう、文字を大きくするか、文字数を減らすか、プレートを大きくしてください",
    ],
  },
};

// warningMessages に無いコードのとき
export const unknownWarning: Message = {
  title: "思った形と違う可能性があります",
  details: ["プレビューで確認してください"],
};

// 0 mm はコアが「盛り上げなし」として受け付けて警告も返さないので、画面が足す。
// 下限の 0.1 mm は packages/core/domain/params/params.go の minDimMM と合わせる。目安は docs/printing.md の値
export const notRaisedCode = "not_raised";
export const notRaised: Message = {
  title: "ロゴ・文字の厚さが 0 mm のため、ロゴや文字は表示されません",
  details: [
    "0.1 mm 以上で表示されますが、印刷するには積層ピッチより厚くしてください（目安は 1.6 mm）",
  ],
};

// コアはプリンターの種類を知らないので、画面が足す
export const noTowerSpaceCode = "no_tower_space";
export const noTowerSpace: Message = {
  title: "プライムタワーを置く空きがないため、Bambu Studio でオフにしてください",
  details: [
    "「その他」タブの「プライムタワー」にある「有効化」のチェックを外して、スライスしてください",
    "仕上がりが少し落ちることがあります",
    "サイズを小さくすると、オフにしなくても印刷できます",
  ],
};
