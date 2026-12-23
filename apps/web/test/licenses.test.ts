import { expect, test } from "vitest";

import { readRepoFile } from "./repo-root.ts";

const { dependencies } = JSON.parse(readRepoFile("apps/web/package.json")) as {
  dependencies: Record<string, string>;
};

// 依存を足すか、上げて年などが変わったら、配る表示も直す
test.each(Object.keys(dependencies))("配る表示に %s の著作権と許諾の全文がある", (name) => {
  const license = readRepoFile(`apps/web/node_modules/${name}/LICENSE`).trim();
  expect(license).toContain("Copyright");
  expect(readRepoFile("apps/web/public/THIRD_PARTY_LICENSES.txt")).toContain(license);
});
