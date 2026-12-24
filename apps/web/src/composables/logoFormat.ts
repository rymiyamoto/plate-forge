type LogoFormat = "png" | "jpeg" | "svg";

const latin1 = (text: string) => Array.from(text, (c) => c.codePointAt(0));

// 拡張子は中身と食い違うことがあるので、先頭のバイトで見分ける
const heads: readonly { at: number; head: string; format?: LogoFormat }[] = [
  { at: 0, head: "\u0089PNG\r\n\u001A\n", format: "png" },
  { at: 0, head: "\u00FF\u00D8\u00FF", format: "jpeg" },
  // ここから下は読めない形式。SVG として読むと、XML の誤りとして案内してしまう
  { at: 0, head: "GIF8" },
  { at: 8, head: "WEBP" },
  // HEIC と AVIF
  { at: 4, head: "ftyp" },
  { at: 0, head: "BM" },
  { at: 0, head: "II*\0" },
  { at: 0, head: "MM\0*" },
  // Illustrator のファイルも、中身は PDF
  { at: 0, head: "%PDF" },
];

// 読めない形式なら undefined。どれでもなければ SVG とみなし、違えばコアが断る
export function logoFormat(bytes: Uint8Array): LogoFormat | undefined {
  const found = heads.find(({ at, head }) => latin1(head).every((b, i) => bytes[at + i] === b));
  return found ? found.format : "svg";
}
