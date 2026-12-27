import { logFailure } from "../model/logFailure";
import type { Message } from "../model/message";

const complexHints = ["形が複雑すぎます", "図形を結合するか、パスを単純にしてください"];

const brokenHints = [
  "ファイルが破損している可能性があります",
  "もう一度書き出してから選択してください",
];

// コアの英語の文に含まれる語と、何が悪くどう直せばよいか
type Hints = readonly (readonly [word: string, details: string[]])[];

const svgHints: Hints = [
  [
    "not an SVG",
    ["SVG 形式のファイルではないようです", "SVG・PNG・JPG のいずれかのファイルを選択してください"],
  ],
  ["too complex", complexHints],
  ["does not settle", complexHints],
  ["could not be split", complexHints],
  [
    "out of range",
    [
      "図形が大きすぎるか、離れすぎた位置にあります",
      "図形を小さくして、原点の近くに配置してください",
    ],
  ],
  [
    "% needs a viewBox",
    ["% で指定された寸法を計算できません", "viewBox を設定して書き出してください"],
  ],
  [
    "unsupported unit",
    ["対応していない単位が使われています", "寸法を px か mm にして書き出してください"],
  ],
  ...[
    "is not closed",
    "unexpected <",
    "more than one root element",
    "malformed tag",
    "malformed end tag",
    "malformed attribute",
    "malformed value of",
    "malformed & reference",
    "duplicate attribute",
  ].map((word) => [word, brokenHints] as const),
];

const fineHints = [
  "画像が細かすぎます",
  "写真ではなく、白黒のはっきりした画像を選択するか、画像を縮小してください",
];

const imageHints: Hints = [
  ["too large", ["画像が大きすぎます", "縮小してから選択してください"]],
  ["too complex", fineHints],
  ["does not settle", fineHints],
  ["could not be split", fineHints],
];

const textHints: Hints = [["too complex", ["形が複雑すぎます", "文字を減らしてください"]]];

// prefix は packages/core/adapter/wasmapi の invalid と packages/core/cmd/wasm の generateError が付ける
const sources: readonly { prefix: string; title: string; hints: Hints; other: string[] }[] = [
  {
    prefix: "generate: invalid svg: ",
    title: "SVG を読み込めませんでした",
    hints: svgHints,
    other: [
      "対応していない内容が含まれています",
      "書き出しの設定を変更するか、別のアプリで書き出してください",
    ],
  },
  {
    prefix: "generate: invalid image: ",
    title: "画像を読み込めませんでした",
    hints: imageHints,
    other: brokenHints,
  },
  {
    prefix: "generate: invalid font: ",
    title: "フォントを読み込めませんでした",
    hints: [],
    other: ["別のフォントを選択してください"],
  },
  {
    prefix: "generate: invalid text: ",
    title: "文字を処理できませんでした",
    hints: textHints,
    other: ["別の文字か、別のフォントに変更してください"],
  },
];

// 上限と範囲は packages/core/domain/params/text.go と合わせる。params の全体が長すぎるのも、長い文字を貼ったときだけ
const paramsPrefix = "generate: invalid params: ";
const longText: Message = {
  title: "文字が長すぎます",
  details: ["空白と改行を含めて 200 文字以内で入力してください"],
};
const textParams: readonly (readonly [start: string, message: Message])[] = [
  ["text must be at most ", longText],
  ["params must be at most ", longText],
  ["textMm ", { title: "文字の大きさは、1〜1000 mm の数値で入力してください", details: [] }],
];

const unknownError: Message = {
  title: "うまく処理できませんでした",
  details: ["画像・文字・サイズのいずれかを変更してください"],
};

// コアが返した英語の文を、直し方を添えた知らせに替える。英語の文はコンソールに残すので、失敗 1 回につき 1 度だけ呼ぶ
export function coreErrorMessage(text: string): Message {
  const textParam = textParams.find(([start]) => text.startsWith(paramsPrefix + start));
  if (textParam) {
    return textParam[1];
  }
  // found の後ろは SVG の中の文字列なので、語を探さず、コンソールにも出さない
  const [reason = ""] = text.split(", found ", 1);
  logFailure("コアが入力を受け付けませんでした", reason);
  const source = sources.find(({ prefix }) => reason.startsWith(prefix));
  if (!source) {
    return unknownError;
  }
  return {
    title: source.title,
    details: source.hints.find(([word]) => reason.includes(word))?.[1] ?? source.other,
  };
}
