import type { Page } from "@playwright/test";

import { chooseLogo, expect, expectReady, preview, staleNote, test } from "./support";

// 期待する色は src/style.css の変数の値
const looks = {
  light: {
    page: "rgb(233, 237, 242)",
    panel: "rgb(255, 255, 255)",
    ink: "rgb(29, 39, 51)",
    input: "rgb(255, 255, 255)",
    button: "rgb(64, 158, 255)",
    scene: [233, 237, 242],
  },
  dark: {
    page: "rgb(15, 19, 24)",
    panel: "rgb(27, 33, 41)",
    ink: "rgb(230, 235, 241)",
    input: "rgb(27, 33, 41)",
    button: "rgb(47, 115, 187)",
    scene: [15, 19, 24],
  },
} as const;

// 3D の右下の隅の色。形も寸法も掛からない
async function corner(page: Page): Promise<number[]> {
  const png = [...(await preview(page).screenshot())];
  return page.evaluate(async (bytes) => {
    const image = await createImageBitmap(new Blob([new Uint8Array(bytes)]));
    const context = new OffscreenCanvas(image.width, image.height).getContext("2d");
    context?.drawImage(image, 0, 0);
    const { data } = context?.getImageData(image.width - 5, image.height - 5, 1, 1) ?? {};
    return [...(data ?? [])].slice(0, 3);
  }, png);
}

async function expectLook(page: Page, look: (typeof looks)[keyof typeof looks]): Promise<void> {
  await expect(page.locator("html")).toHaveCSS("background-color", look.page);
  await expect(page.getByRole("banner")).toHaveCSS("background-color", look.panel);
  await expect(page.getByRole("heading", { name: "plate-forge" })).toHaveCSS("color", look.ink);
  await expect(page.getByRole("textbox", { name: "文字" })).toHaveCSS(
    "background-color",
    look.input,
  );
  await expect(page.getByRole("button", { name: "plate.stl を保存" })).toHaveCSS(
    "background-color",
    look.button,
  );
  await expect.poll(() => corner(page)).toStrictEqual(look.scene);
}

for (const { from, to } of [
  { from: "light", to: "dark" },
  { from: "dark", to: "light" },
] as const) {
  test.describe(`端末の設定が ${from}`, () => {
    test.use({ colorScheme: from });

    test(`${from} の色で開き、${to} に変えると画面も 3D も替わり、戻すと元の絵になる`, async ({
      page,
    }) => {
      const response = await page.goto("/");
      expect(response?.headers()["content-security-policy"]).toContain("style-src 'self';");
      await expectReady(page);
      await expectLook(page, looks[from]);
      const before = await preview(page).screenshot();

      await page.emulateMedia({ colorScheme: to });
      await expectLook(page, looks[to]);
      await expectReady(page);

      await page.emulateMedia({ colorScheme: from });
      await expectLook(page, looks[from]);
      const after = await preview(page).screenshot();
      expect(after.equals(before)).toBe(true);
    });
  });
}

for (const { scheme, opacity } of [
  { scheme: "light", opacity: "0.35" },
  { scheme: "dark", opacity: "0.7" },
] as const) {
  test.describe(`端末の設定が ${scheme} の、変更前の 3D`, () => {
    test.use({ colorScheme: scheme });

    test(`濃さを ${opacity} に落とす`, async ({ page, expectedErrors }) => {
      expectedErrors.push(/generate: invalid svg: line 1: not an SVG @/u);
      await page.goto("/");
      await expectReady(page);
      await expect(preview(page)).toHaveCSS("opacity", "1");
      await chooseLogo(page, "broken.svg", "x");
      await expect(page.getByText(staleNote)).toBeVisible();
      await expect(preview(page)).toHaveCSS("opacity", opacity);
    });
  });
}

test.describe("暗い方のヘルプ", () => {
  test.use({ colorScheme: "dark" });

  test("body の直下に出る引き出しと吹き出しも暗い", async ({ page }) => {
    await page.goto("/");
    await expectReady(page);
    await page.getByRole("button", { name: "サイズのヘルプ" }).click();
    const tip = page.getByRole("dialog", { name: "サイズの選び方" });
    await expect(tip).toHaveCSS("background-color", looks.dark.panel);
    await page.keyboard.press("Escape");
    await expect(tip).toBeHidden();
    await page.getByRole("button", { name: "ヘルプ", exact: true }).click();
    await expect(page.getByRole("dialog", { name: "ヘルプ" })).toHaveCSS(
      "background-color",
      looks.dark.panel,
    );
  });
});

const schemeButton = (page: Page, to: keyof typeof looks) =>
  page.getByRole("button", {
    name: to === "dark" ? "ダークモードに切り替え" : "ライトモードに切り替え",
  });
const saved = (page: Page) => page.evaluate(() => localStorage.getItem("color-scheme"));

for (const { device, other } of [
  { device: "light", other: "dark" },
  { device: "dark", other: "light" },
] as const) {
  test.describe(`端末の設定が ${device} のときの切り替えボタン`, () => {
    test.use({ colorScheme: device });

    test(`押すと ${other} になって開き直しても残り、もう一度押すと端末に従う`, async ({ page }) => {
      await page.goto("/");
      await expectReady(page);
      await expectLook(page, looks[device]);

      await schemeButton(page, other).click();
      await expectLook(page, looks[other]);
      await expect(page.locator("html")).toHaveCSS("color-scheme", other);
      expect(await saved(page)).toBe(other);

      await page.reload();
      await expectReady(page);
      await expectLook(page, looks[other]);

      await schemeButton(page, device).click();
      await expectLook(page, looks[device]);
      await expect(page.locator("html")).toHaveCSS("color-scheme", device);
      expect(await saved(page)).toBeNull();
      await page.emulateMedia({ colorScheme: other });
      await expectLook(page, looks[other]);
    });

    test(`${other} を覚えていれば、画面のスクリプトが届く前から ${other} の色になる`, async ({
      page,
    }) => {
      await page.addInitScript((to) => localStorage.setItem("color-scheme", to), other);
      const arrived = Promise.withResolvers();
      await page.route(/\/assets\/[^/]+\.js$/u, async (route) => {
        await arrived.promise;
        await route.continue();
      });
      await page.goto("/", { waitUntil: "commit" });
      const html = page.locator("html");
      await expect(html).toHaveCSS("background-color", looks[other].page);
      await expect(html).toHaveCSS("color-scheme", other);
      await expect(page.locator("head script").first()).toHaveAttribute("src", "/color-scheme.js");
      // CSS より前にあるので、CSS が当たるときには class が決まっている
      await expect(
        page.locator('script[src="/color-scheme.js"] ~ link[rel=stylesheet]'),
      ).toHaveCount(1);
      await expect(page.getByRole("banner")).toHaveCount(0);

      arrived.resolve(true);
      await expectReady(page);
      await expectLook(page, looks[other]);
    });
  });
}

// 待つ確かめ方だと、遅れて替わっても通ってしまうので、押した直後から 3 回の描画のあいだ、ページの中で数える
const transitionsAfterPress = (page: Page) =>
  page.evaluate(async () => {
    document.querySelector<HTMLElement>("header .scheme")?.click();
    const counts: number[] = [];
    for (let i = 0; i < 3; i++) {
      counts.push(document.getAnimations().filter((a) => a instanceof CSSTransition).length);
      const next = Promise.withResolvers();
      requestAnimationFrame(next.resolve);
      await next.promise;
    }
    return counts;
  });

test("切り替えた直後から、どの部品の色も遅れて動かない", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  expect(await transitionsAfterPress(page)).toStrictEqual([0, 0, 0]);
  await expect(page.locator("html")).toHaveClass("dark");
  expect(await transitionsAfterPress(page)).toStrictEqual([0, 0, 0]);
  await expect(page.locator("html")).toHaveClass("");
  // 止めずに替えれば動くものがあり、数え方が空振りしていない
  const unguarded = await page.evaluate(() => {
    document.documentElement.classList.add("dark");
    return document.getAnimations().filter((a) => a instanceof CSSTransition).length;
  });
  expect(unguarded).toBeGreaterThan(0);
});

test.describe("最初の明暗を決める script の不調", () => {
  test.use({ colorScheme: "dark" });

  test("取れなくても、画面が明暗を決める", async ({ page, expectedErrors }) => {
    expectedErrors.push(/Failed to load resource.*\/color-scheme\.js$/u);
    await page.route("**/color-scheme.js", (route) => route.fulfill({ status: 404 }));
    await page.goto("/");
    await expectReady(page);
    await expectLook(page, looks.dark);
    await schemeButton(page, "light").click();
    await expectLook(page, looks.light);
  });

  test("遅れているあいだは画面を出さず、届いたら端末の設定の色で開く", async ({ page }) => {
    const arrived = Promise.withResolvers();
    await page.route("**/color-scheme.js", async (route) => {
      await arrived.promise;
      await route.continue();
    });
    await page.goto("/", { waitUntil: "commit" });
    await expect(page.locator("meta[name=color-scheme]")).toHaveAttribute("content", "light dark");
    // 待っているあいだは body も画面も無い
    await expect(page.locator("body")).toHaveCount(0);
    arrived.resolve(true);
    await expectReady(page);
    await expectLook(page, looks.dark);
  });
});

async function size(page: Page, name: RegExp) {
  const box = await page.getByRole("banner").getByRole("button", { name }).boundingBox();
  return { width: box?.width, height: box?.height };
}

test.describe("切り替えボタンの大きさ", () => {
  test("パソコンでは、ヘルプのボタンと同じ高さで左に並ぶ", async ({ page }) => {
    await page.goto("/");
    const scheme = await size(page, /モードに切り替え$/u);
    const help = await size(page, /^ヘルプ$/u);
    expect(scheme.height).toBeGreaterThan(0);
    expect(scheme.height).toBe(help.height);
    await expect(page.getByRole("banner").getByRole("button").first()).toHaveAccessibleName(
      "ダークモードに切り替え",
    );
  });

  test.describe("タッチ端末", () => {
    test.use({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true });

    test("44px 四方にする", async ({ page }) => {
      await page.goto("/");
      expect(await size(page, /モードに切り替え$/u)).toStrictEqual({ width: 44, height: 44 });
    });
  });
});
