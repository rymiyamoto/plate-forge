import { expect, test } from "vitest";

import { coreText } from "../../src/model/text";

test.each([
  { name: "空", text: "", want: "" },
  { name: "空白・タブ・改行・全角の空白だけ", text: " \t\n\u3000", want: "" },
  { name: "前後の空白と改行は残す", text: " a\nb\n", want: " a\nb\n" },
  { name: "分かれた濁点", text: "か\u3099き", want: "\u304Cき" },
  { name: "分かれた半濁点", text: "は\u309A", want: "\u3071" },
  { name: "続けて 2 文字", text: "か\u3099は\u309A", want: "\u304C\u3071" },
  { name: "分かれたアクセント", text: "cafe\u0301", want: "caf\u00E9" },
  { name: "2 つ重なったアクセント", text: "e\u0302\u0301", want: "\u1EBF" },
  { name: "旧字体は新字体に変えない", text: "\uFA19\uFA1B", want: "\uFA19\uFA1B" },
  { name: "旧字体のそばの濁点だけを合わせる", text: "\uFA19か\u3099", want: "\uFA19\u304C" },
  { name: "濁点だけ", text: "\u3099", want: "\u3099" },
  { name: "BMP の外の文字", text: "\u{20BB7}", want: "\u{20BB7}" },
  { name: "片割れのサロゲート", text: "a\uD842b\uDFB7", want: "a\uFFFDb\uFFFD" },
  { name: "異体字の指定", text: "\u845B\u{E0100}\u57CE", want: "\u845B\u{E0100}\u57CE" },
  {
    name: "旧字体と異体字の指定",
    text: "\uFA19\u{E0100}\uFA19\uFE00",
    want: "\uFA19\u{E0100}\uFA19\uFE00",
  },
  { name: "旧字体と、記号でない U+034F", text: "\uFA19\u034F", want: "\uFA19\u034F" },
  {
    name: "U+034F の前後の記号",
    text: "\uFA19\u034E\uFA19\u0350",
    want: "\u795E\u034E\u795E\u0350",
  },
  {
    name: "異体字の指定のそばの濁点",
    text: "\uFA19\u{E0100}か\u3099",
    want: "\uFA19\u{E0100}\u304C",
  },
  { name: "見えない文字と空白だけ", text: "\uFEFF \u200B\n\u{E0100}", want: "" },
  { name: "見えない文字に挟まれた文字は残す", text: "\u200Ba\u200B", want: "\u200Ba\u200B" },
])("$name", ({ text, want }) => {
  expect(coreText(text)).toBe(want);
});

const filled = (codes: number[]) =>
  codes.filter((code) => coreText(String.fromCodePoint(code)) !== "");

// packages/core/domain/params の TestInvisible と同じ境目
test.each([
  { name: "U+0085", outside: [0x84, 0x86], inside: [0x85] },
  { name: "U+00AD", outside: [0xac, 0xae], inside: [0xad] },
  { name: "U+034F", outside: [0x34e, 0x350], inside: [0x34f] },
  { name: "U+200B〜200F", outside: [0x2010], inside: [0x200b, 0x200d, 0x200f] },
  { name: "U+202A〜202E", outside: [0x2030], inside: [0x202a, 0x202c, 0x202e] },
  { name: "U+2060〜2064", outside: [0x2065], inside: [0x2060, 0x2062, 0x2064] },
  { name: "U+2066〜2069", outside: [0x2065, 0x206a], inside: [0x2066, 0x2067, 0x2069] },
  { name: "U+FE00〜FE0F", outside: [0xfdff, 0xfe10], inside: [0xfe00, 0xfe07, 0xfe0d, 0xfe0f] },
  { name: "U+FEFF", outside: [0xfefe, 0xff00], inside: [0xfeff] },
  { name: "U+E0100〜E01EF", outside: [0xe00ff, 0xe01f0], inside: [0xe0100, 0xe0177, 0xe01ef] },
])("$name だけなら空にする", ({ outside, inside }) => {
  expect(filled(outside)).toStrictEqual(outside);
  expect(filled(inside)).toStrictEqual([]);
});
