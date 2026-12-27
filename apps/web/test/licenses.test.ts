import { expect, test } from "vitest";

import { readRepoFile } from "./support/repo-root.ts";

const { dependencies } = JSON.parse(readRepoFile("apps/web/package.json")) as {
  dependencies: Record<string, string>;
};

// element-plus を通して、画面のバンドルに入るもの（Vite の generateBundle で modules を見て調べた）。
// 使う部品を足すと増えることがある
const bundled = [
  "@ctrl/tinycolor/LICENSE",
  "@element-plus/icons-vue/LICENSE",
  "@floating-ui/dom/LICENSE",
  "@floating-ui/utils/LICENSE",
  "@popperjs/core/LICENSE.md",
  "@vueuse/core/LICENSE",
  "@vueuse/shared/LICENSE",
  "lodash-es/LICENSE",
];

// 依存を足すか、上げて年などが変わったら、配る表示も直す
test.each([...Object.keys(dependencies).map((name) => `${name}/LICENSE`), ...bundled])(
  "配る表示に %s の著作権と許諾の全文がある",
  (file) => {
    const license = readRepoFile(`apps/web/node_modules/${file}`).trim();
    expect(license).toMatch(/copyright/iu);
    expect(readRepoFile("apps/web/public/THIRD_PARTY_LICENSES.txt")).toContain(license);
  },
);
