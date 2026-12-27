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
