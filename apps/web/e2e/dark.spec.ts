import type { Page } from "@playwright/test";

import {
  chooseLogo,
  expect,
  expectReady,
  expectStill,
  preview,
  staleNote,
  stillPreview,
  test,
} from "./support";

// 期待する色は src/style.css の変数の値
const looks = {
  light: {
    page: "rgb(233, 237, 242)",
    panel: "rgb(255, 255, 255)",
    ink: "rgb(29, 39, 51)",
    input: "rgb(255, 255, 255)",
    button: "rgb(47, 115, 187)",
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

// 3D の右下の隅の色。形も寸法も重ならない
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
      const before = await stillPreview(page);

      await page.emulateMedia({ colorScheme: to });
      await expectLook(page, looks[to]);
      await expectReady(page);

      await page.emulateMedia({ colorScheme: from });
      await expectLook(page, looks[from]);
      const after = await stillPreview(page);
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

  test("body の直下に出るドロワーと吹き出しも暗い", async ({ page }) => {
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

const schemeSwitch = (page: Page) => page.getByRole("switch", { name: "ダークモード" });
const saved = (page: Page) => page.evaluate(() => localStorage.getItem("color-scheme"));

for (const { device, other } of [
  { device: "light", other: "dark" },
  { device: "dark", other: "light" },
] as const) {
  test.describe(`端末の設定が ${device} のときのスイッチ`, () => {
    test.use({ colorScheme: device });

    test(`押すと ${other} になって開き直しても残り、もう一度押すと端末に従う`, async ({ page }) => {
      await page.goto("/");
      await expectReady(page);
      await expectLook(page, looks[device]);

      await schemeSwitch(page).click();
      await expectLook(page, looks[other]);
      await expect(page.locator("html")).toHaveCSS("color-scheme", other);
      await expect(schemeSwitch(page)).toBeChecked({ checked: other === "dark" });
      expect(await saved(page)).toBe(other);

      await page.reload();
      await expectReady(page);
      await expect(schemeSwitch(page)).toBeChecked({ checked: other === "dark" });
      await expectLook(page, looks[other]);

      await schemeSwitch(page).click();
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

// 待ってから確かめると、遅れて替わっても通ってしまうので、押した直後から、明暗が替わって 3 回描くまでのあいだ、
// 動いているものをページの中で集める。明暗は View Transitions で替わるので、押してから何コマか後になる
async function transitionsAfterPress(page: Page): Promise<string[]> {
  // 押す前からの動きを数えない
  await expectStill(page);
  return page.evaluate(async () => {
    const html = document.documentElement;
    const isDark = () => html.classList.contains("dark");
    const before = isDark();
    const deadline = performance.now() + 10_000;
    const moving = new Set<string>();
    document.querySelector<HTMLElement>("header .scheme")?.click();
    for (let drawn = 0; drawn <= 3;) {
      if (performance.now() > deadline) {
        throw new Error("押しても明暗が替わらない");
      }
      for (const animation of document.getAnimations()) {
        if (animation instanceof CSSTransition) {
          const { target } = animation.effect as KeyframeEffect;
          moving.add(`${target?.className} ${animation.transitionProperty}`);
        }
      }
      if (isDark() !== before) {
        drawn++;
      }
      const next = Promise.withResolvers();
      requestAnimationFrame(next.resolve);
      await next.promise;
    }
    return [...moving];
  });
}
const thumb = (page: Page) => schemeSwitch(page).locator(".thumb");

test("切り替えた直後に動くのは、スイッチのつまみの位置だけ", async ({ page }) => {
  // 開いたときに滑ったら、数える
  await page.addInitScript(() => {
    document.addEventListener("transitionrun", (e) => {
      if ((e.target as Element).className === "thumb") {
        document.documentElement.dataset["slid"] = "true";
      }
    });
  });
  await page.goto("/");
  await expectReady(page);
  const left = await thumb(page).boundingBox();
  for (const { look, moved } of [
    { look: "dark", moved: 22 },
    { look: "light", moved: 0 },
  ]) {
    expect(await transitionsAfterPress(page)).toStrictEqual(["thumb transform"]);
    await expect(page.locator("html")).toHaveClass(look === "dark" ? "dark" : "");
    await expect
      .poll(async () => {
        const box = await thumb(page).boundingBox();
        return (box?.x ?? 0) - (left?.x ?? 0);
      })
      .toBe(moved);
  }
  await expect(page.locator("html")).toHaveAttribute("data-slid", "true");

  await schemeSwitch(page).press("Space");
  await expect(schemeSwitch(page)).toBeChecked();
  await page.reload();
  await expectReady(page);
  await expect(schemeSwitch(page)).toBeChecked();
  await expect(page.locator("html")).not.toHaveAttribute("data-slid");

  // 止めずに替えれば色も動き、集め方が空振りしていない
  const unguarded = await page.evaluate(() => {
    document.documentElement.classList.remove("dark");
    return document.getAnimations().filter((a) => a instanceof CSSTransition).length;
  });
  expect(unguarded).toBeGreaterThan(0);
});

test("動きを減らす設定なら、つまみも滑らせない", async ({ page }) => {
  await page.emulateMedia({ reducedMotion: "reduce" });
  await page.goto("/");
  await expectReady(page);
  expect(await transitionsAfterPress(page)).toStrictEqual([]);
  await expect(schemeSwitch(page)).toBeChecked();
});

test.describe("最初の明暗を決める script の不調", () => {
  test.use({ colorScheme: "dark" });

  test("取れなくても、画面が明暗を決める", async ({ page, expectedErrors }) => {
    expectedErrors.push(/Failed to load resource.*\/color-scheme\.js$/u);
    await page.route("**/color-scheme.js", (route) => route.fulfill({ status: 404 }));
    await page.goto("/");
    await expectReady(page);
    await expectLook(page, looks.dark);
    await schemeSwitch(page).click();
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

const middle = (box: { y: number; height: number } | null) => box && box.y + box.height / 2;

test.describe("スイッチの置き場所と大きさ", () => {
  test("パソコンでは、ヘルプの左に、縦の中央をそろえて並ぶ", async ({ page }) => {
    await page.goto("/");
    const scheme = await schemeSwitch(page).boundingBox();
    const help = await page.getByRole("button", { name: "ヘルプ", exact: true }).boundingBox();
    expect(scheme).toMatchObject({ width: 52, height: 26 });
    expect(middle(scheme)).toBe(middle(help));
    expect((scheme?.x ?? Infinity) + 52).toBeLessThan(help?.x ?? 0);
  });

  test.describe("タッチ端末", () => {
    test.use({ viewport: { width: 360, height: 740 }, hasTouch: true, isMobile: true });

    test("44px 四方より広く押せて、見た目の大きさは変わらない", async ({ page }) => {
      await page.goto("/");
      expect(await schemeSwitch(page).boundingBox()).toMatchObject({ width: 52, height: 44 });
      expect(await schemeSwitch(page).locator(".track").boundingBox()).toMatchObject({
        width: 48,
        height: 26,
      });
      const wide = await page.evaluate(() => document.documentElement.scrollWidth);
      expect(wide).toBe(360);
    });
  });
});
