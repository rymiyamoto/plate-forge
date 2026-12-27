import { logFailure } from "../model/logFailure";
import type { Message } from "../model/message";

const complexHints = ["形が複雑すぎます", "図形を結合するか、パスを単純にしてください"];

const brokenHints = [
  "ファイルが破損している可能性があります",
  "もう一度書き出してから選択してください",
];

// コアの英語の文に含まれる決まった語と、何が悪くどう直せばよいか。
// コンソールにはこの語だけを残すので、入力の中身が混ざる所は書かない
type Phrases = readonly (readonly [phrase: string, details?: string[]])[];

const geometryPhrases: Phrases = [
  ["outline is outside the grid limit"],
  ["outline has no area"],
  ["outline has a coordinate that is not finite"],
  ["extrusion needs finite heights"],
  ["scale must be positive"],
  ["size to fit must be positive"],
];

const farHints = [
  "図形が大きすぎるか、離れすぎた位置にあります",
  "図形を小さくして、原点の近くに配置してください",
];

const svgPhrases: Phrases = [
  [
    "not an SVG",
    ["SVG 形式のファイルではないようです", "SVG・PNG・JPG のいずれかのファイルを選択してください"],
  ],
  ["svg is too complex", complexHints],
  ["outline does not settle on the grid", complexHints],
  ["outline could not be split into triangles", complexHints],
  ["coordinate out of range", farHints],
  ["number out of range", farHints],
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
  ].map((phrase) => [phrase, brokenHints] as const),
  ["elements are nested more than"],
  // 数は packages/core/adapter/svg の maxAttributes と maxNamespaces
  ["more than 128 attributes"],
  ["more than 128 namespaces"],
  ["svg must be at most"],
  ["width and height must be positive"],
  ["expected a number"],
  ["expected 4 numbers"],
  ["too many numbers"],
  ["expected ("],
  ["expected )"],
  ["malformed transform"],
  ["path must start with M"],
  ["expected a path command"],
  ["expected an arc flag 0 or 1"],
  ...geometryPhrases,
];

const fineHints = [
  "画像が細かすぎます",
  "写真ではなく、白黒のはっきりした画像を選択するか、画像を縮小してください",
];

const imagePhrases: Phrases = [
  ["image is too large", ["画像が大きすぎます", "縮小してから選択してください"]],
  ["image is too complex to trace", fineHints],
  ["outline does not settle on the grid", fineHints],
  ["outline could not be split into triangles", fineHints],
  ["not a PNG"],
  ["png is truncated"],
  ["png checksum does not match"],
  ["png data is not a valid zlib stream"],
  ["png has no header"],
  ["png has a bad size"],
  ["png has an unknown format"],
  ["png has an unknown filter"],
  ["png has a bad palette"],
  ["png has no palette"],
  ["png has bad transparency"],
  ...geometryPhrases,
];

const fontPhrases: Phrases = [
  ["no font is set"],
  ["find the glyph of"],
  ["read the width of glyph"],
  ["read the kerning of glyph"],
  ["glyph does not start with a move"],
  ["read glyph"],
  ["parse"],
];

const textPhrases: Phrases = [
  ["text is too complex", ["形が複雑すぎます", "文字を減らしてください"]],
  ["outline does not settle on the grid"],
  ["outline could not be split into triangles"],
  ...geometryPhrases,
];

const paramsPhrases: Phrases = [
  ...["widthMm", "heightMm", "baseMm", "raiseMm", "layerMm", "firstLayerMm"].flatMap((key) =>
    ["must be a number", "must be between", "is out of range"].map(
      (reason) => [`${key} ${reason}`] as const,
    ),
  ),
  ["raiseMm must be 0 or between"],
  ["tab must be true or false"],
  ["text must be a string"],
  ["logoArea must be a string"],
  ["logoArea must be auto, dark or different"],
  ["params must be a JSON object"],
  ["unexpected data after the JSON object"],
  ["invalid JSON"],
  ["duplicate key"],
  ["unknown key"],
];

const otherPhrases: Phrases = [
  ["paramsJSON (string) is required"],
  ["format (string) is required"],
  ["font (Uint8Array) is required"],
  ["must be a Uint8Array"],
  ["unknown format"],
  ["make the stand"],
  ["extrude base"],
];

const unknownError: Message = {
  title: "うまく処理できませんでした",
  details: ["画像・文字・サイズのいずれかを変更してください"],
};

// kind は packages/core/adapter/wasmapi の invalid と packages/core/cmd/wasm の generateError が付ける。上から順に当てる
const sources: readonly { kind: string; phrases: Phrases; other: Message }[] = [
  {
    kind: "generate: invalid svg",
    phrases: svgPhrases,
    other: {
      title: "SVG を読み込めませんでした",
      details: [
        "対応していない内容が含まれています",
        "書き出しの設定を変更するか、別のアプリで書き出してください",
      ],
    },
  },
  {
    kind: "generate: invalid image",
    phrases: imagePhrases,
    other: { title: "画像を読み込めませんでした", details: brokenHints },
  },
  {
    kind: "generate: invalid font",
    phrases: fontPhrases,
    other: {
      title: "フォントを読み込めませんでした",
      details: ["別のフォントを選択してください"],
    },
  },
  {
    kind: "generate: invalid text",
    phrases: textPhrases,
    other: {
      title: "文字を処理できませんでした",
      details: ["別の文字か、別のフォントに変更してください"],
    },
  },
  { kind: "generate: invalid params", phrases: paramsPhrases, other: unknownError },
  { kind: "generate", phrases: otherPhrases, other: unknownError },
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

const rejected = "コアが入力を受け付けませんでした";

// コアが返した英語の文を、直し方を添えた知らせに替える。失敗 1 回につき 1 度コンソールに残すので、1 度だけ呼ぶ
export function coreErrorMessage(text: string): Message {
  const textParam = textParams.find(([start]) => text.startsWith(paramsPrefix + start));
  if (textParam) {
    return textParam[1];
  }
  const source = sources.find(({ kind }) => text.startsWith(`${kind}: `));
  if (!source) {
    logFailure(rejected, "不明なエラー");
    return unknownError;
  }
  const { kind, phrases, other } = source;
  // found の後ろは SVG の中の文字列で、決まった語と同じこともあるので、探さない
  const [reason = ""] = text.slice(`${kind}: `.length).split(", found ", 1);
  const [line] = /^line \d+/u.exec(reason) ?? [];
  const [phrase, details = other.details] =
    phrases.find(([candidate]) => reason.includes(candidate)) ?? [];
  logFailure(rejected, [kind, line, phrase].filter((part) => part !== undefined).join(": "));
  return { title: other.title, details };
}
