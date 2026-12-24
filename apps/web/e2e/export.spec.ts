import type { Page } from "@playwright/test";

import {
  button,
  download,
  expectRanges,
  failFirstExport,
  gcode,
  line,
  read3mf,
  readStl,
} from "./files";
import {
  chooseLogo,
  defaultPlate,
  draw,
  expect,
  expectReady,
  field,
  framed,
  goodSvg,
  logoSize,
  preview,
  previewName,
  staleNote,
  test,
  warningTexts,
} from "./support";

test("土台だけを、STL と 3MF で保存する", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  const stl = await download(page, "stl");
  expect(stl.name).toBe("plate.stl");
  const { facets, ranges } = readStl(stl.data);
  expect(facets).toBe(12);
  expectRanges(ranges, [
    [-50, 50],
    [-50, 50],
    [0, 2.6],
  ]);
  const threemf = await download(page, "3mf");
  expect(threemf.name).toBe("plate.3mf");
  expect(read3mf(threemf.data)).toStrictEqual({ facets: [12], extruders: ["1"] });
  // ロゴがなければ、色替えとプライムタワーの案内は出ない
  await expect(line(page)).toHaveCount(0);
  await expect(button(page, "3mf")).toHaveAccessibleDescription("");
  // タブを付けなければ、台座は要らない
  await expect(button(page, "stand")).toHaveCount(0);
});

test("穴のあるロゴを、STL では 1 つに、3MF では部品ごとに分けて保存する", async ({ page }) => {
  await page.goto("/");
  await chooseLogo(page, "ring.v2.svg", goodSvg);
  await expectReady(page, defaultPlate, logoSize);
  const stl = await download(page, "stl");
  expect(stl.name).toBe("ring.v2.stl");
  const { facets, ranges } = readStl(stl.data);
  // 土台の 12 枚に、曲線と穴のあるロゴが加わる
  expect(facets).toBeGreaterThan(100);
  expectRanges(ranges, [
    [-50, 50],
    [-50, 50],
    [0, 4.2],
  ]);
  await expect(button(page, "3mf")).toHaveAccessibleDescription(/プライムタワーが近すぎる/u);
  const threemf = await download(page, "3mf");
  expect(threemf.name).toBe("ring.v2.3mf");
  expect(read3mf(threemf.data)).toStrictEqual({ facets: [12, facets - 12], extruders: ["1", "2"] });
  await expect(page.getByRole("alert")).toHaveCount(0);
  await expect(preview(page)).toHaveAccessibleName(previewName(defaultPlate, logoSize));
});

for (const { file, type } of [
  { file: "box.png", type: "image/png" },
  { file: "box.jpg", type: "image/jpeg" },
] as const) {
  test(`${file} のロゴを、2 色の 3MF で保存する`, async ({ page }) => {
    await page.goto("/");
    await chooseLogo(page, file, await draw(page, { ...framed, type }));
    await expectReady(page, defaultPlate, logoSize);
    const threemf = await download(page, "3mf");
    expect(threemf.name).toBe("box.3mf");
    expect(read3mf(threemf.data).extruders).toStrictEqual(["1", "2"]);
    const stl = await download(page, "stl");
    expectRanges(readStl(stl.data).ranges, [
      [-50, 50],
      [-50, 50],
      [0, 4.2],
    ]);
  });
}

const tabCheckbox = (page: Page) =>
  page.getByRole("checkbox", { name: "スタンド用のタブを付ける", exact: true });

test("スタンド用のタブを付けたプレートと、差す台座を、別々に保存する", async ({ page }) => {
  // タブは土台とひと続きで、縦に 10 mm 伸びる
  const tabbedPlate = { ...defaultPlate, heightMm: 110 };
  await page.goto("/");
  await expectReady(page);
  await tabCheckbox(page).press("Space");
  await expect(preview(page)).toHaveAccessibleName(previewName(tabbedPlate));
  await expect(page.getByRole("listitem")).toHaveCount(0);
  const stl = await download(page, "stl");
  const tabbed = readStl(stl.data);
  expect(tabbed.facets).toBe(28);
  expectRanges(tabbed.ranges, [
    [-50, 50],
    [-60, 50],
    [0, 2.6],
  ]);

  await chooseLogo(page, "ring.svg", goodSvg);
  await expect(preview(page)).toHaveAccessibleName(previewName(tabbedPlate, logoSize));
  const threemf = await download(page, "3mf");
  expect(read3mf(threemf.data).extruders).toStrictEqual(["1", "2"]);
  await expect(button(page, "stand")).toHaveAccessibleDescription(
    /プレートとは別に刷ってください。.*その行を消してください。/u,
  );
  const stand = await download(page, "stand");
  expect(stand.name).toBe("stand.stl");
  const { facets, ranges } = readStl(stand.data);
  expect(facets).toBe(28);
  expectRanges(ranges, [
    [-50, 50],
    [-20, 20],
    [0, 13.5],
  ]);

  await tabCheckbox(page).uncheck();
  await expectReady(page, defaultPlate, logoSize);
  await expect(button(page, "stand")).toHaveCount(0);
});

test("タブが台座に合わない寸法と、タブを足してベッドを超える縦を知らせる", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await tabCheckbox(page).check();
  for (const { key, value, warnings } of [
    { key: "baseMm", value: "2.3", warnings: [warningTexts.baseTooThin, warningTexts.tabTooLoose] },
    {
      key: "baseMm",
      value: "3.3",
      warnings: [warningTexts.baseTooThick, warningTexts.tabTooThick],
    },
    { key: "baseMm", value: "3.2", warnings: [warningTexts.baseTooThick] },
    { key: "baseMm", value: "2.4", warnings: [] },
    { key: "raiseMm", value: "0", warnings: [] },
    { key: "heightMm", value: "170.1", warnings: [warningTexts.exceedsBed] },
    { key: "heightMm", value: "170", warnings: [] },
  ] as const) {
    await field(page, key).fill(value);
    await expect(page.getByRole("listitem")).toHaveText([...warnings]);
  }
});

test("今の入力の結果でないあいだは保存できず、直すと保存できる", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  let downloads = 0;
  page.on("download", () => downloads++);
  await field(page, "widthMm").fill("0");
  await expect(page.getByText(staleNote)).toBeVisible();
  for (const format of ["stl", "3mf"] as const) {
    await expect(button(page, format)).toHaveAttribute("aria-disabled", "true");
    // aria-disabled のボタンは click() が待ち続けるので、キーボードで押す
    await button(page, format).press("Enter");
  }
  await field(page, "widthMm").fill("60");
  await expectReady(page, { ...defaultPlate, widthMm: 60 });
  const { data } = await download(page, "stl");
  expectRanges(readStl(data).ranges, [[-30, 30]]);
  expect(downloads).toBe(1);
});

test("色替えの行は、土台・積層ピッチ・初層の高さに追う", async ({ page }) => {
  await page.goto("/");
  await chooseLogo(page, "ring.svg", goodSvg);
  await expectReady(page, defaultPlate, logoSize);
  await expect(line(page)).toHaveValue(gcode("2.7", "2.9"));
  await expect(page.getByText("高さ 2.8 mm の層から")).toBeVisible();
  await expect(page.getByRole("listitem")).toHaveCount(0);

  for (const { key, value, want, warnings } of [
    { key: "baseMm", value: "3", want: gcode("3.1", "3.3"), warnings: [] },
    { key: "baseMm", value: "2.4", want: gcode("2.5", "2.7"), warnings: [] },
    // 2.4 = 0.2 + 0.1 × 22
    { key: "layerMm", value: "0.1", want: gcode("2.45", "2.55"), warnings: [] },
    // 0.25 + 0.1 × 21 = 2.35 の次の層は 2.35〜2.45 で、中央がちょうど土台の上面なので、その次から
    {
      key: "firstLayerMm",
      value: "0.25",
      want: gcode("2.5", "2.6"),
      warnings: [warningTexts.baseOffLayers],
    },
  ] as const) {
    await field(page, key).fill(value);
    await expect(line(page)).toHaveValue(want);
    await expect(page.getByRole("listitem")).toHaveText([...warnings]);
  }

  await field(page, "firstLayerMm").fill("0");
  await expect(page.getByRole("alert")).toContainText("firstLayerMm must be between 0.05 and 1 mm");
  await expect(line(page)).toHaveCount(0);
});

test.describe("行のコピー", () => {
  for (const { name, permissions, message } of [
    { name: "許されていれば写す", permissions: ["clipboard-write"], message: "コピーしました" },
    { name: "断られたら行を選ぶ", permissions: [], message: "コピーできませんでした。" },
  ]) {
    test(name, async ({ page, context }) => {
      await context.grantPermissions(permissions);
      if (permissions.length === 0) {
        await page.addInitScript(() => {
          navigator.clipboard.writeText = () => Promise.reject(new Error("denied"));
        });
      }
      await page.goto("/");
      await chooseLogo(page, "ring.svg", goodSvg);
      await expectReady(page, defaultPlate, logoSize);
      await page.getByRole("button", { name: "行をコピー" }).press("Enter");
      await expect(page.getByText(message)).toBeVisible();
      if (permissions.length === 0) {
        await expect(line(page)).toBeFocused();
        const selected = await page.evaluate(() => getSelection()?.toString());
        expect(selected).toBe(gcode("2.7", "2.9"));
      }
    });
  }
});

test("書き出し中にコアが落ちても、プレビューを残して作り直し、また保存できる", async ({ page }) => {
  let loads = 0;
  await page.route("**/wasm/wasm_exec.js", async (route) => {
    const res = await route.fetch();
    const script = loads++ === 0 ? failFirstExport : "";
    await route.fulfill({ response: res, body: (await res.text()) + script });
  });
  await page.goto("/");
  await expectReady(page);
  await button(page, "stl").click();
  await expect(page.getByRole("alert")).toHaveText(
    "コアの内部でエラーが起きたため作り直しました: e2e で起こした障害。もう一度ダウンロードするか、入力を変えてください",
  );
  await expect(preview(page)).toHaveAccessibleName(previewName(defaultPlate));
  await expect(page.getByText(staleNote)).toHaveCount(0);
  const { data } = await download(page, "stl");
  expect(readStl(data).facets).toBe(12);
  expect(loads).toBe(2);
  await expectReady(page);
});

test("低い画面では、パネルの中をスクロールして案内の最後まで届く", async ({ page }) => {
  await page.setViewportSize({ width: 1024, height: 400 });
  await page.goto("/");
  await chooseLogo(page, "ring.svg", goodSvg);
  await expectReady(page, defaultPlate, logoSize);
  const last = page.getByRole("link", { name: "使っているソフトウェアのライセンス" });
  await expect(last).not.toBeInViewport();
  await page.getByRole("heading", { name: "plate-forge" }).hover();
  await page.mouse.wheel(0, 5000);
  await expect(last).toBeInViewport();
  // プレビューは画面に残る
  await expect(preview(page)).toBeInViewport({ ratio: 1 });
});
