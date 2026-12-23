// packages/core/adapter/wasmapi の invalidSVG と packages/core/cmd/wasm の generateError が付ける
const svgErrorPrefix = "generate: invalid svg: ";

const complexHint = "形が複雑すぎます。重なりを合体させるか、パスを単純化してください";

const brokenHint = "ファイルが壊れているか、途中で切れています。書き出し直してください";

// コアの英語の文に含まれる語と、どう直せばよいか
const svgHints: readonly (readonly [string, string])[] = [
  ["not an SVG", "SVG ではないファイルのようです。SVG で書き出したファイルを選んでください"],
  ["too complex", complexHint],
  ["does not settle", complexHint],
  ["could not be split", complexHint],
  ["out of range", "座標が大きすぎます。図形を小さくして、原点の近くに置いてください"],
  ["% needs a viewBox", "% の寸法が決まりません。viewBox を付けて書き出してください"],
  ["unsupported unit", "読めない単位があります。寸法を px か mm にして書き出してください"],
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
  ].map((word) => [word, brokenHint] as const),
];

const unknownHint = "読めないところがあります。別の設定かツールで書き出し直してください";

export function coreErrorMessage(message: string): string {
  if (!message.startsWith(svgErrorPrefix)) {
    return message;
  }
  const detail = message.slice(svgErrorPrefix.length);
  // found の後ろは SVG の中の文字列なので、語を探さない
  const [reason = ""] = detail.split(", found ", 1);
  const hint = svgHints.find(([word]) => reason.includes(word))?.[1] ?? unknownHint;
  return `SVG を読めませんでした。${hint}（詳細: ${detail}）`;
}
