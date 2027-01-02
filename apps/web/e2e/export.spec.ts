import {
  button,
  download,
  expectRanges,
  failFirstExport,
  gcode,
  line,
  pickPrinter,
  read3mf,
  readStl,
} from "./files";
import {
  chooseLogo,
  defaultPlate,
  draw,
  enter,
  expect,
  expectReady,
  field,
  framed,
  goodSvg,
  logoSize,
  mediumLogoSize,
  mediumPlate,
  openFields,
  option,
  pick,
  preview,
  previewName,
  staleNote,
  tabSwitch,
  test,
  warningTexts,
  warnings,
} from "./support";

test("土台だけを、STL と 3MF で保存する", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  const stl = await download(page, "stl");
  expect(stl.name).toBe("plate.stl");
  const { facets, ranges } = readStl(stl.data);
  expect(facets).toBe(12);
  expectRanges(ranges, [
    [-80, 80],
    [-80, 80],
    [0, 2.6],
  ]);
  const threemf = await download(page, "3mf");
  expect(threemf.name).toBe("plate.3mf");
  expect(read3mf(threemf.data)).toStrictEqual({ facets: [12], extruders: ["1"] });
  await expectReady(page, mediumPlate);
  // ロゴがなければ、色替えの行は出ない
  await pickPrinter(page, "stl");
  await expectReady(page);
  await expect(line(page)).toHaveCount(0);
  await expect(page.getByText("画像か文字を追加すると、ここに表示されます")).toBeVisible();
  // タブを付けなければ、台座は要らない
  await expect(button(page, "stand")).toHaveCount(0);
});

test("穴のあるロゴを、STL では 1 つに、3MF では部品ごとに分けて保存する", async ({ page }) => {
  await page.goto("/");
  // STL と 3MF で大きさをそろえる
  await pick(page, "サイズ", "中");
  await chooseLogo(page, "ring.v2.svg", goodSvg);
  await expectReady(page, mediumPlate, mediumLogoSize);
  const stl = await download(page, "stl");
  expect(stl.name).toBe("ring.v2.stl");
  const { facets, ranges } = readStl(stl.data);
  // 土台の 12 枚に、曲線と穴のあるロゴが加わる
  expect(facets).toBeGreaterThan(100);
  expectRanges(ranges, [
    [-65, 65],
    [-65, 65],
    [0, 4.2],
  ]);
  const threemf = await download(page, "3mf");
  expect(threemf.name).toBe("ring.v2.3mf");
  expect(read3mf(threemf.data)).toStrictEqual({ facets: [12, facets - 12], extruders: ["1", "2"] });
  // 多色なら、手で色を替える行は要らない
  await expect(line(page)).toHaveCount(0);
  await expect(page.getByRole("alert")).toHaveCount(0);
  await expect(preview(page)).toHaveAccessibleName(previewName(mediumPlate, mediumLogoSize));
});

test("多色にすると中になり、単色に戻すと大に戻る", async ({ page }) => {
  const hint = page.getByText(
    "A キー（全てをレイアウト）でプレートをプライムタワーから離してください",
  );
  await page.goto("/");
  await expectReady(page);
  await expect(hint).toHaveCount(0);
  await pickPrinter(page, "3mf");
  await expect(option(page, "サイズ", "中")).toBeChecked();
  await expectReady(page, mediumPlate);
  // ロゴも文字もなければ 1 色なので、案内は要らない
  await expect(hint).toHaveCount(0);
  await chooseLogo(page, "ring.svg", goodSvg);
  await expectReady(page, mediumPlate, mediumLogoSize);
  await expect(warnings(page)).toHaveCount(0);
  await expect(hint).toBeVisible();
  await pickPrinter(page, "stl");
  await expect(option(page, "サイズ", "大")).toBeChecked();
  await expectReady(page, defaultPlate, logoSize);
  await expect(hint).toHaveCount(0);
});

test("選んだ大は多色でも変えず、プライムタワーの注意を出して、すぐ直せる", async ({ page }) => {
  await page.goto("/");
  await pick(page, "サイズ", "小");
  await pick(page, "サイズ", "大");
  await expectReady(page);
  await expect(warnings(page)).toHaveCount(0);
  await pickPrinter(page, "3mf");
  await expect(option(page, "サイズ", "大")).toBeChecked();
  await expect(warnings(page)).toHaveCount(0);
  await chooseLogo(page, "ring.svg", goodSvg);
  await expect(warnings(page)).toHaveText([warningTexts.noTowerSpace]);
  await page.getByRole("button", { name: "サイズを 130 × 130 mm に変更" }).click();
  await expectReady(page, mediumPlate, mediumLogoSize);
  await expect(option(page, "サイズ", "中")).toBeChecked();
  await expect(warnings(page)).toHaveCount(0);
  // ボタンで直した大きさも、単色に戻したときに変えない
  await pickPrinter(page, "stl");
  await expect(option(page, "サイズ", "中")).toBeChecked();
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
      [-80, 80],
      [-80, 80],
      [0, 4.2],
    ]);
  });
}

test("スタンド用のタブを付けたプレートと、差す台座を、別々に保存する", async ({ page }) => {
  // タブは土台とひと続きで、縦に 10 mm 伸びる
  const tabbedPlate = { ...defaultPlate, heightMm: 170 };
  await page.goto("/");
  await expectReady(page);
  await tabSwitch(page).press("Space");
  await expect(preview(page)).toHaveAccessibleName(previewName(tabbedPlate));
  await expect(warnings(page)).toHaveCount(0);
  const stl = await download(page, "stl");
  const tabbed = readStl(stl.data);
  expect(tabbed.facets).toBe(28);
  expectRanges(tabbed.ranges, [
    [-80, 80],
    [-90, 80],
    [0, 2.6],
  ]);

  await chooseLogo(page, "ring.svg", goodSvg);
  await expect(preview(page)).toHaveAccessibleName(previewName(tabbedPlate, logoSize));
  const threemf = await download(page, "3mf");
  expect(read3mf(threemf.data).extruders).toStrictEqual(["1", "2"]);
  // 台座の奥行きはプレートの縦で決まるので、大に戻す
  await pickPrinter(page, "stl");
  await expect(preview(page)).toHaveAccessibleName(previewName(tabbedPlate, logoSize));
  const stand = await download(page, "stand");
  expect(stand.name).toBe("stand.stl");
  expectRanges(readStl(stand.data).ranges, [
    [-47.5, 47.5],
    [-12, 40],
    [0, 12.5],
  ]);

  await tabSwitch(page).press("Space");
  await expectReady(page, defaultPlate, logoSize);
  await expect(button(page, "stand")).toHaveCount(0);
});

test("タブが台座に合わない寸法を知らせ、すぐ直せる", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await tabSwitch(page).press("Space");
  await openFields(page);
  for (const { key, value, want } of [
    { key: "baseMm", value: "2.3", want: [warningTexts.baseTooThin, warningTexts.tabTooLoose] },
    { key: "baseMm", value: "3.3", want: [warningTexts.baseTooThick, warningTexts.tabTooThick] },
    { key: "baseMm", value: "3.2", want: [warningTexts.baseTooThick] },
    { key: "baseMm", value: "2.4", want: [] },
    { key: "raiseMm", value: "0", want: [] },
    { key: "heightMm", value: "170", want: [] },
    { key: "baseMm", value: "2.3", want: [warningTexts.baseTooThin, warningTexts.tabTooLoose] },
  ] as const) {
    await enter(field(page, key), value);
    await expect(warnings(page)).toHaveText([...want]);
  }
  await page.getByRole("button", { name: "土台を 2.6 mm に変更" }).click();
  await expect(warnings(page)).toHaveCount(0);
  await expect(field(page, "baseMm")).toHaveValue("2.6");
});

test("タブの分だけ縦の上限を下げ、後から付けて超えたら知らせて、すぐ直せる", async ({ page }) => {
  await page.goto("/");
  await expectReady(page);
  await openFields(page);
  const height = field(page, "heightMm");
  await enter(height, "180");
  await expectReady(page, { ...defaultPlate, heightMm: 180 });
  await expect(warnings(page)).toHaveCount(0);

  await tabSwitch(page).press("Space");
  await expect(warnings(page)).toHaveText([warningTexts.exceedsBed]);
  // 入れてあった値は、黙って変えない
  await expect(height).toHaveValue("180");
  await height.fill("171");
  await expect(page.getByText("20〜170 mm で入力してください")).toBeVisible();
  await height.blur();
  await expect(height).toHaveValue("180");

  await page.getByRole("button", { name: "縦を 170 mm に変更" }).click();
  await expect(height).toHaveValue("170");
  await expect(warnings(page)).toHaveCount(0);
  await expectReady(page, { ...defaultPlate, heightMm: 180 });
});

test("今の入力の結果でないあいだは保存できず、直すと保存できる", async ({
  page,
  expectedErrors,
}) => {
  expectedErrors.push(/generate: invalid svg: line \d+: is not closed @/u);
  await page.goto("/");
  await expectReady(page);
  let downloads = 0;
  page.on("download", () => downloads++);
  await chooseLogo(page, "ring.svg", goodSvg.replace("</svg>", ""));
  await expect(page.getByText(staleNote)).toBeVisible();
  for (const format of ["3mf", "stl"] as const) {
    await pickPrinter(page, format);
    await expect(button(page, format)).toHaveAttribute("aria-disabled", "true");
    // aria-disabled のボタンは click() が待ち続けるので、キーボードで押す
    await button(page, format).press("Enter");
  }
  await chooseLogo(page, "ring.svg", goodSvg);
  await expectReady(page, defaultPlate, logoSize);
  const { data } = await download(page, "stl");
  expectRanges(readStl(data).ranges, [[-80, 80]]);
  expect(downloads).toBe(1);
});

test("色替えの行は、土台・積層ピッチ・1層目の高さに合わせて変わる", async ({ page }) => {
  await page.goto("/");
  await chooseLogo(page, "ring.svg", goodSvg);
  await expectReady(page, defaultPlate, logoSize);
  await openFields(page);
  await expect(line(page)).toHaveText(gcode("2.7", "2.9"));
  await expect(page.getByText("高さ 2.8 mm の層の前で一時停止し")).toBeVisible();
  await expect(warnings(page)).toHaveCount(0);

  for (const { key, value, want, shown } of [
    { key: "baseMm", value: "3", want: gcode("3.1", "3.3"), shown: [] },
    { key: "baseMm", value: "2.4", want: gcode("2.5", "2.7"), shown: [] },
    // 2.4 = 0.2 + 0.1 × 22
    { key: "layerMm", value: "0.1", want: gcode("2.45", "2.55"), shown: [] },
    // 0.25 + 0.1 × 21 = 2.35 の次の層は 2.35〜2.45 で、中央がちょうど土台の上面なので、その次から
    {
      key: "firstLayerMm",
      value: "0.25",
      want: gcode("2.5", "2.6"),
      shown: [warningTexts.baseOffLayers],
    },
  ] as const) {
    await enter(field(page, key), value);
    await expect(line(page)).toHaveText(want);
    await expect(warnings(page)).toHaveText([...shown]);
  }

  // 受け付けない値では、行を変えない
  await enter(field(page, "firstLayerMm"), "0");
  await expect(page.getByText("0.08〜0.6 mm で入力してください")).toBeVisible();
  await expect(line(page)).toHaveText(gcode("2.5", "2.6"));
});

test.describe("行のコピー", () => {
  for (const { name, permissions, message } of [
    {
      name: "許可されていればコピーする",
      permissions: ["clipboard-write"],
      message: "コピーしました",
    },
    { name: "拒否されたら行を選ぶ", permissions: [], message: "コピーできませんでした" },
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
      await page.getByRole("button", { name: "G-code をコピー" }).press("Enter");
      await expect(page.getByText(message)).toBeVisible();
      if (permissions.length === 0) {
        await expect(line(page)).toBeFocused();
        const selected = await page.evaluate(() => getSelection()?.toString());
        expect(selected).toBe(gcode("2.7", "2.9"));
      }
    });
  }
});

test("書き出し中にコアが落ちても、プレビューを残して作り直し、また保存できる", async ({
  page,
  expectedErrors,
}) => {
  expectedErrors.push(/e2e で起こした障害/u);
  let loads = 0;
  await page.route("**/wasm/wasm_exec.js", async (route) => {
    const res = await route.fetch();
    const script = loads++ === 0 ? failFirstExport : "";
    await route.fulfill({ response: res, body: (await res.text()) + script });
  });
  await page.goto("/");
  await expectReady(page);
  await button(page, "stl").click();
  const alert = page.getByRole("alert");
  await expect(alert).toHaveText(
    "ファイルを書き出せませんでした もう一度保存するか、入力内容を変更してください",
  );
  await expect(preview(page)).toHaveAccessibleName(previewName(defaultPlate));
  await expect(page.getByText(staleNote)).toHaveCount(0);
  const { data } = await download(page, "stl");
  expect(readStl(data).facets).toBe(12);
  expect(loads).toBe(2);
  await expectReady(page);
});

for (const { name, height } of [
  { name: "設定だけをスクロールして", height: 600 },
  { name: "低い画面では、ページごとスクロールして", height: 400 },
]) {
  test(`${name}設定の最後まで届き、3D は画面に残る`, async ({ page }) => {
    await page.setViewportSize({ width: 1024, height });
    await page.goto("/");
    await chooseLogo(page, "ring.svg", goodSvg);
    await expectReady(page, defaultPlate, logoSize);
    const last = page.getByRole("button", { name: "積層の設定 (mm)" });
    await expect(last).not.toBeInViewport();
    await page.getByRole("heading", { name: "画像", exact: true }).hover();
    await expect(async () => {
      await page.mouse.wheel(0, 200);
      await expect(last).toBeInViewport({ ratio: 1, timeout: 200 });
    }).toPass();
    await expect(preview(page)).toBeInViewport({ ratio: 0.9 });
    // 保存と色替えの行まで届く
    await page.getByRole("button", { name: "G-code をコピー" }).scrollIntoViewIfNeeded();
    await expect(line(page)).toBeInViewport();
  });
}
