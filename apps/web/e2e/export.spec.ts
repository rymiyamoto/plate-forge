import type { Page } from "@playwright/test";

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

const labels = {
  stl: "STL をダウンロード（単色機向け）",
  "3mf": "3MF をダウンロード（AMS 向け）",
  stand: "台座の STL をダウンロード",
} as const;
type Format = keyof typeof labels;

const button = (page: Page, format: Format) =>
  page.getByRole("button", { name: labels[format], exact: true });
const line = (page: Page) => page.getByRole("textbox", { name: "Layer change G-code に足す行" });
const gcode = (above: string, below: string) =>
  `{if layer_z > ${above} and layer_z < ${below}}M400 U1{endif}`;

async function download(page: Page, format: Format) {
  const started = page.waitForEvent("download");
  await button(page, format).click();
  const file = await started;
  const chunks: Buffer[] = [];
  for await (const chunk of await file.createReadStream()) {
    chunks.push(chunk as Buffer);
  }
  return { name: file.suggestedFilename(), data: Buffer.concat(chunks) };
}

type Range = [min: number, max: number];

function rangesOf(points: number[][]): Range[] {
  return [0, 1, 2].map((axis) => {
    let range: Range = [Infinity, -Infinity];
    for (const p of points) {
      const v = p[axis] ?? Number.NaN;
      range = [Math.min(range[0], v), Math.max(range[1], v)];
    }
    return range;
  });
}

function readStl(data: Buffer) {
  const facets = data.readUInt32LE(80);
  expect(data).toHaveLength(84 + 50 * facets);
  const points = Array.from({ length: facets * 3 }, (_, i) => {
    const at = 84 + 50 * Math.floor(i / 3) + 12 * (1 + (i % 3));
    return [0, 4, 8].map((offset) => data.readFloatLE(at + offset));
  });
  return { facets, ranges: rangesOf(points) };
}

// 中身は無圧縮なので、ローカルヘッダーを順にたどれば読める
function readZip(data: Buffer) {
  const files = new Map<string, string>();
  let at = 0;
  while (data.readUInt32LE(at) === 0x04_03_4b_50) {
    expect(data.readUInt16LE(at + 8)).toBe(0);
    const size = data.readUInt32LE(at + 18);
    const name = at + 30;
    const body = name + data.readUInt16LE(at + 26) + data.readUInt16LE(at + 28);
    files.set(
      data.toString("utf8", name, name + data.readUInt16LE(at + 26)),
      data.toString("utf8", body, body + size),
    );
    at = body + size;
  }
  return files;
}

// 部品ごとの三角形の数と、使うフィラメントの番号
function read3mf(data: Buffer) {
  const files = readZip(data);
  expect([...files.keys()]).toStrictEqual([
    "[Content_Types].xml",
    "_rels/.rels",
    "3D/3dmodel.model",
    "Metadata/model_settings.config",
  ]);
  const model = files.get("3D/3dmodel.model") ?? "";
  const settings = files.get("Metadata/model_settings.config") ?? "";
  return {
    facets: [...model.matchAll(/<mesh>.*?<\/mesh>/gsu)].map(
      ([mesh]) => [...mesh.matchAll(/<triangle /gu)].length,
    ),
    extruders: [...settings.matchAll(/<part .*?<\/part>/gsu)].map(
      ([part]) => /key="extruder" value="(?<n>\d+)"/u.exec(part)?.groups?.["n"],
    ),
  };
}

function expectRanges(got: Range[], want: Range[]) {
  for (const [axis, [min, max]] of want.entries()) {
    expect(got[axis]?.[0]).toBeCloseTo(min, 4);
    expect(got[axis]?.[1]).toBeCloseTo(max, 4);
  }
}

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

// 最初の書き出しだけ投げさせる
const failFirstExport = `
(() => {
  let api;
  Object.defineProperty(self, "plateForge", {
    configurable: true,
    get: () => api,
    set: (v) => {
      v.export = () => {
        throw new Error("e2e で起こした障害");
      };
      api = v;
    },
  });
})();
`;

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
