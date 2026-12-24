// 濁点や半濁点、アクセントの記号が分かれた文字（mac のファイル名など）を 1 文字に合わせ、字形なしになるのを避ける。
// 全体を NFC にすると、名前に使う旧字体（U+FA19 の「神」など）が黙って新字体に変わるので、記号の付いた文字だけを直す
const decomposed = /\P{M}[\u0300-\u036F\u3099\u309A]+/gu;

// コアに渡す文字。空白だけなら、コアが文字なしとみなすのに合わせて空にする
export function coreText(text: string): string {
  if (!text.trim()) {
    return "";
  }
  return text.toWellFormed().replaceAll(decomposed, (c) => c.normalize("NFC"));
}
