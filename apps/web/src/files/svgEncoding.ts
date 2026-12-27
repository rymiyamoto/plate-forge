// コアは ASCII を 1 バイトずつ読む（packages/core/adapter/svg/xml.go）ので、UTF-16 の SVG は UTF-8 に直して渡す。
// XML 宣言の encoding="UTF-16" は、コアが文字コードを見ないので残してよい

// 先頭の BOM か < で見分ける。UTF-8 の XML に 0 のバイトは現れない
const utf16Heads = [
  { head: [0xff, 0xfe], encoding: "utf-16le" },
  { head: [0xfe, 0xff], encoding: "utf-16be" },
  { head: [0x3c, 0x00], encoding: "utf-16le" },
  { head: [0x00, 0x3c], encoding: "utf-16be" },
] as const;

// UTF-16 でなければそのまま返す。途中で切れているなど、UTF-16 として読めなければ undefined
export function svgToUtf8(bytes: Uint8Array): Uint8Array | undefined {
  const encoding = utf16Heads.find(({ head }) => head.every((b, i) => bytes[i] === b))?.encoding;
  if (!encoding) {
    return bytes;
  }
  try {
    return new TextEncoder().encode(new TextDecoder(encoding, { fatal: true }).decode(bytes));
  } catch {
    return undefined;
  }
}
