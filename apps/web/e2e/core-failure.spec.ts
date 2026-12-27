import type { Route } from "@playwright/test";

import {
  defaultPlate,
  enter,
  expect,
  expectReady,
  field,
  openFields,
  preview,
  staleNote,
  stalePreviewName,
  test,
} from "./support";

const loadFailed =
  "準備に失敗しました しばらく待ってから再試行するか、ページを再読み込みしてください再試行";

const loadFailures = [
  {
    name: "core.wasm が 404",
    url: "**/wasm/core.wasm",
    response: { status: 404, contentType: "text/plain", body: "not found" },
    cause: /\/wasm\/core\.wasm を取得できませんでした（Error: HTTP 404）/u,
  },
  {
    // SPA のフォールバックで index.html が返るときと同じ形
    name: "core.wasm の代わりに HTML が返る",
    url: "**/wasm/core.wasm",
    response: { status: 200, contentType: "text/html", body: "<!doctype html><html></html>" },
    cause: /\/wasm\/core\.wasm が WASM ではありません（Content-Type: text\/html）/u,
  },
  {
    name: "wasm_exec.js が 404",
    url: "**/wasm/wasm_exec.js",
    response: { status: 404, contentType: "text/plain", body: "not found" },
    cause: /\/wasm\/wasm_exec\.js を読み込めませんでした（/u,
  },
];

for (const f of loadFailures) {
  test(`コアの読み込みの失敗: ${f.name}を知らせ、再試行で戻る`, async ({
    page,
    expectedErrors,
  }) => {
    expectedErrors.push(f.cause);
    await page.route(f.url, (route) => route.fulfill(f.response));
    await page.goto("/");
    const alert = page.getByRole("alert");
    await expect(alert).toHaveText(loadFailed);
    await expect(preview(page)).toHaveAccessibleName("プレートのプレビュー（まだ形がありません）");

    await page.unroute(f.url);
    await page.getByRole("button", { name: "再試行" }).click();
    await expectReady(page);
  });
}

// 本物の応答の後ろに script を足して返す
async function fulfillWith(route: Route, script: string) {
  const res = await route.fetch();
  await route.fulfill({ response: res, body: (await res.text()) + script });
}

// 横が 124 mm のときだけ、生成の前に WASM のメモリを 513 MiB にする。本物の重い SVG で増やすと何十秒も掛かる
const growMemory = `
(() => {
  let memory;
  const { instantiate } = WebAssembly;
  WebAssembly.instantiate = async (...args) => {
    const r = await instantiate.apply(WebAssembly, args);
    memory = r.instance.exports.memory;
    return r;
  };
  let api;
  Object.defineProperty(self, "plateForge", {
    configurable: true,
    get: () => api,
    set: (v) => {
      const generate = v.generate;
      v.generate = function (json, svg) {
        if (JSON.parse(json).widthMm === 124) {
          memory.grow(513 * 16 - memory.buffer.byteLength / 65536);
        }
        return generate.call(this, json, svg);
      };
      api = v;
    },
  });
})();
`;

test("WASM のメモリが大きくなったら、結果を残したまま知らせずに作り直す", async ({ page }) => {
  let loads = 0;
  const held: Route[] = [];
  await page.route("**/wasm/wasm_exec.js", async (route) => {
    loads++;
    if (loads === 2) {
      held.push(route);
      return;
    }
    await fulfillWith(route, growMemory);
  });
  await page.goto("/");
  await expectReady(page);
  expect(loads).toBe(1);
  await openFields(page);

  await enter(field(page, "widthMm"), "124");
  await expect.poll(() => loads).toBe(2);
  // 作り直しの途中で止めてある
  await expectReady(page, { ...defaultPlate, widthMm: 124 });
  await expect(page.getByText("生成中…")).toHaveCount(0);

  await enter(field(page, "widthMm"), "125");
  await expect(page.getByText("生成中…")).toBeVisible();
  await enter(field(page, "widthMm"), "126");
  await Promise.all(held.map((route) => fulfillWith(route, growMemory)));
  await expectReady(page, { ...defaultPlate, widthMm: 126 });
  await expect(page.getByText("生成中…")).toHaveCount(0);
  expect(loads).toBe(2);
});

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

test("生成中にコアが落ちたら作り直し、入力を変えると戻る", async ({ page, expectedErrors }) => {
  expectedErrors.push(/e2e で起こした障害/u);
  let loads = 0;
  await page.route("**/wasm/wasm_exec.js", async (route) => {
    loads++;
    await fulfillWith(route, injectFault);
  });
  await page.goto("/");
  await expectReady(page);
  expect(loads).toBe(1);
  await openFields(page);

  await enter(field(page, "widthMm"), "123");
  const alert = page.getByRole("alert");
  const failed = "うまく処理できませんでした 入力内容を変更するか、再試行してください再試行";
  await expect(alert).toHaveText(failed);
  await expect(page.getByText(staleNote)).toBeVisible();
  await expect(preview(page)).toHaveAccessibleName(stalePreviewName(defaultPlate));
  // 作り直した Worker がもう一度 wasm_exec.js を読む
  await expect.poll(() => loads).toBe(2);

  // 同じ入力の再試行はまた落ちて、もう一度作り直す
  await page.getByRole("button", { name: "再試行" }).click();
  await expect.poll(() => loads).toBe(3);
  await expect(alert).toHaveText(failed);
  await expect(page.getByRole("button", { name: "再試行" })).toBeVisible();

  await enter(field(page, "widthMm"), "124");
  await expectReady(page, { ...defaultPlate, widthMm: 124 });
});
