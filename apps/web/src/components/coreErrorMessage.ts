// packages/core/adapter/wasmapi の invalidSVG と packages/core/cmd/wasm の generateError が付ける
const svgErrorPrefix = "generate: invalid svg: ";

const complexHint = "形が複雑すぎます。重なりを合体させるか、パスを単純化してください";

// コアの英語の文に含まれる語と、どう直せばよいか
const svgHints: readonly (readonly [string, string])[] = [
  ["not an SVG", "SVG ではないファイルのようです。SVG で書き出したファイルを選んでください"],
  ["too complex", complexHint],
  ["does not settle", complexHint],
  ["could not be split", complexHint],
  ["out of range", "座標が大きすぎます。図形を小さくして、原点の近くに置いてください"],
  ["% needs a viewBox", "% の寸法が決まりません。viewBox を付けて書き出してください"],
  ["unsupported unit", "読めない単位があります。寸法を px か mm にして書き出してください"],
];

const brokenHint = "ファイルが壊れているか、途中で切れています。書き出し直してください";

export function coreErrorMessage(message: string): string {
  if (!message.startsWith(svgErrorPrefix)) {
    return message;
  }
  const detail = message.slice(svgErrorPrefix.length);
  const hint = svgHints.find(([word]) => detail.includes(word))?.[1] ?? brokenHint;
  return `SVG を読めませんでした。${hint}（詳細: ${detail}）`;
}
