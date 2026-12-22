import { expect, test } from "vitest";

import { warningMessages } from "../src/components/warningMessages";
import { findRepoFiles, readRepoFile } from "./repo-root.ts";

// 文言のないコードは、画面にそのまま出てしまう。コアの警告のコードは、Warn で始まる名前の定数にそろえている
test("コアの警告のコードと画面の文言が過不足なくそろう", () => {
  const source = findRepoFiles("packages/core/**/*.go")
    .filter((f) => !f.endsWith("_test.go"))
    .map((f) => readRepoFile(f))
    .join("\n");
  const codes = source.matchAll(/^(?:const)?\s+Warn\w+\s*=\s*"(?<code>[^"]+)"/gmu);
  expect(new Set(Array.from(codes, (m) => m.groups?.code))).toStrictEqual(
    new Set(Object.keys(warningMessages)),
  );
});
