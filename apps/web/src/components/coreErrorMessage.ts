import type { Message } from "../model/message";

const complexHints = ["形が複雑すぎます", "重なりを合体させるか、パスを単純化してください"];

const brokenHints = ["ファイルが壊れているか、途中で切れています", "書き出し直してください"];

// コアの英語の文に含まれる語と、何が悪くどう直せばよいか
type Hints = readonly (readonly [word: string, details: string[]])[];

const svgHints: Hints = [
  [
    "not an SVG",
    [
      "SVG ではないファイルのようです",
      "SVG・PNG・JPG のどれかで書き出したファイルを選んでください",
    ],
  ],
  ["too complex", complexHints],
  ["does not settle", complexHints],
  ["could not be split", complexHints],
  ["out of range", ["座標が大きすぎます", "図形を小さくして、原点の近くに置いてください"]],
  ["% needs a viewBox", ["% の寸法が決まりません", "viewBox を付けて書き出してください"]],
  ["unsupported unit", ["読めない単位があります", "寸法を px か mm にして書き出してください"]],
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
  "絵が細かすぎます",
  "写真や砂目のある絵ではなく、白と黒のはっきりした絵にするか、画像を縮めてください",
];

const imageHints: Hints = [
  ["too large", ["画像が大きすぎます", "縮めてから選んでください"]],
  ["too complex", fineHints],
  ["does not settle", fineHints],
  ["could not be split", fineHints],
];

const textHints: Hints = [["too complex", ["形が複雑すぎます", "文字を減らしてください"]]];

// prefix は packages/core/adapter/wasmapi の invalid と packages/core/cmd/wasm の generateError が付ける
const sources: readonly { prefix: string; name: string; hints: Hints; other: string[] }[] = [
  {
    prefix: "generate: invalid svg: ",
    name: "SVG ",
    hints: svgHints,
    other: ["読めないところがあります", "別の設定かツールで書き出し直してください"],
  },
  { prefix: "generate: invalid image: ", name: "画像", hints: imageHints, other: brokenHints },
  {
    prefix: "generate: invalid font: ",
    name: "フォント",
    hints: [],
    other: ["別のフォントを選んでください"],
  },
  {
    prefix: "generate: invalid text: ",
    name: "文字の形",
    hints: textHints,
    other: ["別の文字か、別のフォントにしてください"],
  },
];

// 上限と範囲は packages/core/domain/params/text.go と合わせる。params の全体が長すぎるのも、長い文字を貼ったときだけ
const paramsPrefix = "generate: invalid params: ";
const longText: Message = {
  title: "文字が長すぎます",
  details: ["空白と改行も数えて、200 文字までにしてください"],
};
const textParams: readonly (readonly [start: string, message: Message])[] = [
  ["text must be at most ", longText],
  ["params must be at most ", longText],
  ["textMm ", { title: "文字の大きさは、1〜1000 mm の数にしてください", details: [] }],
];

// コアが返した英語の文を、直し方を添えた知らせに替える。画面の側で作った知らせや、決めていない文はそのまま返す
export function coreErrorMessage(message: Message): Message {
  const { title } = message;
  const textParam = textParams.find(([start]) => title.startsWith(paramsPrefix + start));
  if (textParam) {
    return textParam[1];
  }
  const source = sources.find(({ prefix }) => title.startsWith(prefix));
  if (!source) {
    return message;
  }
  const detail = title.slice(source.prefix.length);
  // found の後ろは SVG の中の文字列なので、語を探さない
  const [reason = ""] = detail.split(", found ", 1);
  const hints = source.hints.find(([word]) => reason.includes(word))?.[1] ?? source.other;
  return {
    title: `${source.name}を読めませんでした`,
    details: [...hints, `詳細: ${detail}`],
  };
}
