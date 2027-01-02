import type { Locator, Page } from "@playwright/test";

import { expect, pick, press } from "./support";

// プレートの名前はロゴのファイル名に合わせて変わる
const labels = {
  stl: /^(?!stand\.).*\.stl を保存$/u,
  "3mf": /\.3mf を保存$/u,
  stand: "stand.stl を保存",
} as const;
type Format = keyof typeof labels;

export const button = (page: Page, format: Format): Locator =>
  page.getByRole("button", { name: labels[format] });
export const line = (page: Page): Locator =>
  page.getByRole("region", { name: "出力" }).locator("code");
export const gcode = (above: string, below: string): string =>
  `{if layer_z > ${above} and layer_z < ${below}}M400 U1{endif}`;

// 単色なら STL、多色なら 3MF を出す
export async function pickPrinter(page: Page, format: "stl" | "3mf"): Promise<void> {
  await pick(page, "プリンター", format === "stl" ? "単色" : "多色");
}

export async function download(
  page: Page,
  format: Format,
): Promise<{ name: string; data: Buffer }> {
  if (format !== "stand") {
    await pickPrinter(page, format);
  }
  const started = page.waitForEvent("download");
  await press(button(page, format));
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

export function readStl(data: Buffer): { facets: number; ranges: Range[] } {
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
export function read3mf(data: Buffer): { facets: number[]; extruders: (string | undefined)[] } {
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

export function expectRanges(got: Range[], want: Range[]): void {
  for (const [axis, [min, max]] of want.entries()) {
    expect(got[axis]?.[0]).toBeCloseTo(min, 4);
    expect(got[axis]?.[1]).toBeCloseTo(max, 4);
  }
}

// 最初の書き出しだけ投げさせる
export const failFirstExport = `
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
