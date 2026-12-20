// 失敗の経路ではブラウザが読み込みの失敗をコンソールに出すので、support の test（エラーを咎める）は使わない
import { expect, test } from "@playwright/test";

import { defaultPlate, expectReady, field, preview, previewName, staleNote } from "./support";

const loadHint = "開発中なら make web-wasm で web/public/wasm を作ってから再試行してください";

const loadFailures = [
  {
    name: "core.wasm が 404",
    url: "**/wasm/core.wasm",
    response: { status: 404, contentType: "text/plain", body: "not found" },
    message: "コアの読み込みに失敗しました: /wasm/core.wasm を取得できませんでした（HTTP 404）。",
  },
  {
    // SPA のフォールバックで index.html が返るときと同じ形
    name: "core.wasm の代わりに HTML が返る",
    url: "**/wasm/core.wasm",
    response: { status: 200, contentType: "text/html", body: "<!doctype html><html></html>" },
    message:
      "コアの読み込みに失敗しました: /wasm/core.wasm が WASM ではありません（Content-Type: text/html）。",
  },
  {
    name: "wasm_exec.js が 404",
    url: "**/wasm/wasm_exec.js",
    response: { status: 404, contentType: "text/plain", body: "not found" },
    message: "コアの読み込みに失敗しました: /wasm/wasm_exec.js を読み込めませんでした（",
  },
];

for (const f of loadFailures) {
  test(`コアの読み込みの失敗: ${f.name}を知らせ、再試行で戻る`, async ({ page }) => {
    await page.route(f.url, (route) => route.fulfill(f.response));
    await page.goto("/");
    const alert = page.getByRole("alert");
    await expect(alert).toContainText(f.message);
    await expect(alert).toContainText(loadHint);
    await expect(page.getByText("core 読み込み中…")).toBeVisible();
    await expect(preview(page)).toHaveAccessibleName("プレートのプレビュー（まだ形がありません）");

    await page.unroute(f.url);
    await page.getByRole("button", { name: "再試行" }).click();
    await expectReady(page);
  });
}

// 本物の wasm_exec.js の後ろに足し、コアが置く generate を包んで、横が 123 mm のときだけ投げさせる。
// 入力からはコアの panic を起こせないので、Worker の中の例外の扱いをこれで確かめる
const injectFault = `
(() => {
  let api;
  Object.defineProperty(self, "plateForge", {
    configurable: true,
    get: () => api,
    set: (v) => {
      const generate = v.generate;
      v.generate = function (json, svg) {
        if (JSON.parse(json).widthMm === 123) {
          throw new Error("e2e で起こした障害");
        }
        return generate.call(this, json, svg);
      };
      api = v;
    },
  });
})();
`;

test("生成中にコアが落ちたら作り直し、入力を変えると戻る", async ({ page }) => {
  let loads = 0;
  await page.route("**/wasm/wasm_exec.js", async (route) => {
    loads++;
    const res = await route.fetch();
    await route.fulfill({ response: res, body: (await res.text()) + injectFault });
  });
  await page.goto("/");
  await expectReady(page);
  expect(loads).toBe(1);

  await field(page, "widthMm").fill("123");
  const alert = page.getByRole("alert");
  await expect(alert).toContainText(
    "コアの内部でエラーが起きたため作り直しました: e2e で起こした障害。入力を変えるか、再試行してください",
  );
  await expect(page.getByText(staleNote)).toBeVisible();
  await expect(preview(page)).toHaveAccessibleName(previewName(defaultPlate));
  // 作り直した Worker がもう一度 wasm_exec.js を読む
  await expect.poll(() => loads).toBe(2);

  // 同じ入力の再試行はまた落ちて、もう一度作り直す
  await page.getByRole("button", { name: "再試行" }).click();
  await expect.poll(() => loads).toBe(3);
  await expect(alert).toContainText("e2e で起こした障害");
  await expect(page.getByRole("button", { name: "再試行" })).toBeVisible();

  await field(page, "widthMm").fill("124");
  await expectReady(page, { ...defaultPlate, widthMm: 124 });
});
