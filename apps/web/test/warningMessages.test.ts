import { describe, expect, it, test } from "vitest";

import { warningMessages } from "../src/components/warningMessages";
import { findRepoFiles, readRepoFile } from "./repo-root.ts";

// Go の Warn で始まる名前の宣言から、警告のコードを読む。読めない書き方は見落とさずに落とす
function warningCodes(source: string): string[] {
  return source
    .split("\n")
    .filter((line) => /^(?:(?:const|var)\s+|\s+)(?:\w+,\s*)*Warn[A-Z]\w*(?:[\s,].*)?$/u.test(line))
    .map((line) => {
      const code =
        /^(?:const)?\s+Warn\w+(?:\s+string)?\s*=\s*(?:"(?<quoted>[^"\\]+)"|`(?<raw>[^`]+)`)\s*(?:\/\/.*)?$/u.exec(
          line,
        )?.groups;
      if (!code) {
        throw new Error(`警告のコードを読めない宣言: ${line.trim()}`);
      }
      return code.quoted ?? code.raw ?? "";
    });
}

describe("警告のコードの読み取り", () => {
  it.each([
    { name: "1 行の const", source: 'const WarnA = "a"', want: ["a"] },
    {
      name: "まとめた const",
      source: 'const (\n\tWarnA  = "a"\n\tWarnBC = "b"\n)',
      want: ["a", "b"],
    },
    { name: "型つき", source: 'const WarnA string = "a"\n\tWarnB string = "b"', want: ["a", "b"] },
    { name: "バッククォート", source: "const WarnA = `a`", want: ["a"] },
    { name: "後ろのコメント", source: '\tWarnA = "a" // 説明', want: ["a"] },
    {
      name: "宣言でない行",
      source: '\t// WarnA = "a"\n\tWarnings []string\n\td.warn(WarnA)\n\treturn append(w, WarnA)',
      want: [],
    },
  ])("$name", ({ source, want }) => {
    expect(warningCodes(source)).toStrictEqual(want);
  });

  it.each([
    { name: "2 つをまとめた宣言", source: 'const WarnA, WarnB = "a", "b"' },
    { name: "後ろの名前だけが Warn", source: 'const other, WarnB = "a", "b"' },
    { name: "連結", source: 'const WarnA = "a" + suffix' },
    { name: "別の型", source: 'const WarnA Code = "a"' },
    { name: "値のない宣言", source: "const (\n\tWarnA\n)" },
    { name: "var", source: 'var WarnA = "a"' },
  ])("$name は落とす", ({ source }) => {
    expect(() => warningCodes(source)).toThrow("警告のコードを読めない宣言");
  });
});

// 文言のないコードは、画面にそのまま出てしまう
test("コアの警告のコードと画面の文言が過不足なくそろう", () => {
  const codes = findRepoFiles("packages/core/**/*.go")
    .filter((f) => !f.endsWith("_test.go"))
    .flatMap((f) => warningCodes(readRepoFile(f)));
  expect(new Set(codes)).toStrictEqual(new Set(Object.keys(warningMessages)));
});
