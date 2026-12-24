import { describe, expect, it } from "vitest";

import { logoFormat } from "../src/composables/logoFormat";

const bytes = (text: string) => new Uint8Array(Buffer.from(text, "latin1"));
const png = "\u0089PNG\r\n\u001A\n";

describe("先頭のバイトで形式を見分ける", () => {
  it.each([
    { name: "PNG", head: png, want: "png" },
    { name: "PNG の途中まで", head: png.slice(0, -1), want: "svg" },
    { name: "改行が変わった PNG", head: png.replace("\r\n", "\n"), want: "svg" },
    { name: "前に 1 バイトある PNG", head: ` ${png}`, want: "svg" },
    { name: "JPEG（JFIF）", head: "\u00FF\u00D8\u00FF\u00E0", want: "jpeg" },
    { name: "JPEG（EXIF）", head: "\u00FF\u00D8\u00FF\u00E1", want: "jpeg" },
    { name: "JPEG の途中まで", head: "\u00FF\u00D8", want: "svg" },
    { name: "GIF（87a）", head: "GIF87a", want: undefined },
    { name: "GIF（89a）", head: "GIF89a", want: undefined },
    { name: "WebP", head: "RIFF\u0010\0\0\0WEBPVP8 ", want: undefined },
    { name: "HEIC", head: "\0\0\0\u0018ftypheic", want: undefined },
    { name: "AVIF", head: "\0\0\0\u0020ftypavif", want: undefined },
    { name: "BMP", head: "BM6\0\0\0", want: undefined },
    { name: "TIFF（リトルエンディアン）", head: "II*\0", want: undefined },
    { name: "TIFF（ビッグエンディアン）", head: "MM\0*", want: undefined },
    { name: "PDF", head: "%PDF-1.5", want: undefined },
    { name: "SVG", head: "<svg/>", want: "svg" },
    { name: "XML 宣言", head: '<?xml version="1.0"?>', want: "svg" },
    { name: "UTF-16 LE", head: "\u00FF\u00FE<\0", want: "svg" },
    { name: "UTF-16 BE", head: "\u00FE\u00FF\0<", want: "svg" },
    { name: "空", head: "", want: "svg" },
  ])("$name は $want", ({ head, want }) => {
    expect(logoFormat(bytes(head))).toBe(want);
  });
});
