import { expect, test } from "vitest";

import { coreText } from "../src/model/text";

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
])("$name", ({ text, want }) => {
  expect(coreText(text)).toBe(want);
});
