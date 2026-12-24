// 濁点や半濁点、アクセントの記号が分かれた文字（mac のファイル名など）を 1 文字に合わせ、字形なしになるのを避ける。
// 全体を NFC にすると、名前に使う旧字体（U+FA19 の「神」など）が黙って新字体に変わるので、記号の付いた文字だけを直す。
// U+034F は、記号でなく合成を止める指定なので外す
const decomposed = /\P{M}[\u0300-\u034E\u0350-\u036F\u3099\u309A]+/gu;

// 空白と目に見えない文字だけ。packages/core/domain/params/text.go の Blank と合わせる。
// \s は U+FEFF を含み、Go が空白とみなす U+0085 を含まない
const blank =
  /^[\u034F\uFE00-\uFE0F\u{E0100}-\u{E01EF}\s\u0085\u00AD\u200B-\u200F\u202A-\u202E\u2060-\u2064\u2066-\u2069]*$/u;

// コアに渡す文字。コアが文字なしとみなすものは空にする
export function coreText(text: string): string {
  if (blank.test(text)) {
    return "";
  }
  return text.toWellFormed().replaceAll(decomposed, (c) => c.normalize("NFC"));
}
