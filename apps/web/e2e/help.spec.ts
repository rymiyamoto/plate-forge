import { expect, expectReady, preview, test } from "./support";

test("ヘルプの吹き出しは、3D・外側・Esc のどれでも閉じる", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  const button = page.getByRole("button", { name: "サイズのヘルプ" });
  const tip = page.getByRole("dialog", { name: "サイズの選び方" });
  for (const close of [
    () => preview(page).click(),
    // 吹き出しの高さは字の高さで変わるので、横に離れた所を押す
    () => page.getByRole("heading", { name: "生成ファイル" }).click(),
    () => page.keyboard.press("Escape"),
  ]) {
    await button.click();
    await expect(tip).toBeVisible();
    await expect(button).toHaveAttribute("aria-expanded", "true");
    await expect(
      tip.getByRole("img", { name: "プレート・CD・文庫本を同じ縮尺で並べた図" }),
    ).toBeVisible();
    await close();
    await expect(tip).toBeHidden();
    await expect(button).toHaveAttribute("aria-expanded", "false");
  }
});

test("ヘルプの項目は、キーボードだけで開閉でき、フォーカスの枠が見える", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await page.getByRole("button", { name: "ヘルプ", exact: true }).press("Enter");
  const help = page.getByRole("dialog", { name: "ヘルプ" });
  await help.getByRole("button", { name: "閉じる" }).press("Tab");
  const first = help.getByRole("button", { name: "単色のプリンターでの色替え" });
  await expect(first).toBeFocused();
  await expect(first).toHaveCSS("outline", "2px solid rgb(43, 108, 176)");
  for (const { key, expanded } of [
    { key: "Enter", expanded: "true" },
    { key: "Space", expanded: "false" },
  ]) {
    await page.keyboard.press(key);
    await expect(first).toHaveAttribute("aria-expanded", expanded);
  }
});

test("右上のヘルプから、印刷の案内・問い合わせ先・更新の日を読める", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await page.getByRole("button", { name: "ヘルプ", exact: true }).click();
  const help = page.getByRole("dialog", { name: "ヘルプ" });
  await expect(help.getByRole("heading", { name: "お問い合わせ" })).toBeVisible();
  await expect(help.getByText(/^更新 \d{4}-\d{2}-\d{2}（[\da-f]{7,}(?:-dirty)?）$/u)).toBeVisible();
  for (const { title, line } of [
    { title: "プリンターの選び方", line: /A キー（全てをレイアウト）/u },
    { title: "スタンドの印刷方法", line: "使うときは、傾斜の短い側を手前にして置く" },
    { title: "単色のプリンターでの色替え", line: /^印刷が終わったら、追加した行だけを削除する/u },
  ]) {
    await help.getByText(title, { exact: true }).click();
    await expect(help.getByText(line)).toBeVisible();
  }
  await page.keyboard.press("Escape");
  await expect(help).toBeHidden();
  await expect(page.getByRole("button", { name: "ヘルプ", exact: true })).toBeFocused();
});

test("画面とコアに入るソフトウェアの著作権表示を開ける", async ({ page }) => {
  await page.goto("/");
  const opened = page.waitForEvent("popup");
  await page.getByRole("button", { name: "ヘルプ", exact: true }).click();
  await page.getByRole("link", { name: "使用しているソフトウェアのライセンス" }).click();
  const licenses = await opened;
  for (const text of [
    "Yuxi (Evan) You",
    "© 2010-2026 three.js authors",
    "The TinyGo Authors",
    "Element Plus",
  ]) {
    await expect(licenses.getByText(text)).toBeVisible();
  }
});
