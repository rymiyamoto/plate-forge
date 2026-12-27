import { expect, test } from "vitest";

import { partLabels } from "../../src/preview/plateLabel";
import { readRepoFile } from "../support/repo-root.ts";

test("コアの部品の名前と読み上げの名前が過不足なくそろう", () => {
  const source = readRepoFile("packages/core/domain/plate/plate.go");
  const names = source.matchAll(/^\s+Part\w+\s*=\s*"(?<name>[^"]+)"/gmu);
  expect(new Set(Array.from(names, (m) => m.groups?.name))).toStrictEqual(
    new Set(Object.keys(partLabels)),
  );
});
