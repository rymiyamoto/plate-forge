import { afterEach, describe, expect, it, vi } from "vitest";

import { convertToPng, fitPixels, maxPixels, pngPixels } from "../src/composables/logoImage";
import { fakeCanvas } from "./fake-canvas";

afterEach(() => vi.unstubAllGlobals());

describe("縮めた寸法", () => {
  it.each([
    { size: [1, 1], want: [1, 1] },
    { size: [300, 200], want: [300, 200] },
    { size: [2048, 2047], want: [2048, 2047] },
    { size: [2048, 2048], want: [2048, 2048] },
    { size: [2048, 2049], want: [2047, 2048] },
    { size: [4096, 4096], want: [2048, 2048] },
    { size: [8192, 2048], want: [4096, 1024] },
    { size: [2048, 8192], want: [1024, 4096] },
    // 一辺の上限
    { size: [16_384, 256], want: [16_384, 256] },
    { size: [16_385, 100], want: [16_384, 99] },
    { size: [100, 32_768], want: [50, 16_384] },
    // 縮めると 1 画素に満たない
    { size: [65_535, 1], want: [16_384, 1] },
    { size: [1, 65_535], want: [1, 16_384] },
  ])("$size は $want", ({ size, want }) => {
    const [width = 0, height = 0] = size;
    const got = fitPixels({ width, height });
    expect([got.width, got.height]).toStrictEqual(want);
    expect(got.width * got.height).toBeLessThanOrEqual(maxPixels);
  });
});

const header = (width: number, height: number) => {
  const bytes = Buffer.alloc(24);
  bytes.writeUInt32BE(width, 16);
  bytes.writeUInt32BE(height, 20);
  return new Uint8Array(bytes);
};

describe("PNG の画素数", () => {
  it.each([
    { name: "ふつうの寸法", png: header(300, 200), want: 60_000 },
    { name: "32 ビットに収まらない積", png: header(2 ** 31, 4), want: 2 ** 33 },
    { name: "寸法の途中で切れている", png: header(300, 200).slice(0, -1), want: 0 },
    { name: "空", png: new Uint8Array(), want: 0 },
  ])("$name なら $want", ({ png, want }) => {
    expect(pngPixels(png)).toBe(want);
  });
});

describe("PNG への変換", () => {
  const image = new Blob([new Uint8Array([7])], { type: "image/jpeg" });
  const decode = ["decode", "image/jpeg", [7], { imageOrientation: "from-image" }];
  const encode = ["encode", { type: "image/png" }];

  it("向きを直し、縮めて PNG にする", async () => {
    const calls = fakeCanvas({ width: 4096, height: 4096, png: new Uint8Array([8, 9]) });
    await expect(convertToPng(image)).resolves.toStrictEqual(new Uint8Array([8, 9]));
    expect(calls).toStrictEqual([
      decode,
      ["canvas", 2048, 2048],
      ["draw", true, "high", 0, 0, 2048, 2048],
      encode,
      ["close"],
    ]);
  });

  it.each([
    { fail: "decode", want: "壊れている", calls: [decode] },
    {
      fail: "context",
      want: "canvas を使えません",
      calls: [decode, ["canvas", 3, 2], ["close"]],
    },
    {
      fail: "encode",
      want: "書き出せない",
      calls: [decode, ["canvas", 3, 2], ["draw", true, "high", 0, 0, 3, 2], encode, ["close"]],
    },
  ] as const)("$fail に失敗したら投げ、読んだ画像は閉じる", async ({ fail, want, calls }) => {
    const got = fakeCanvas({ width: 3, height: 2, fail });
    await expect(convertToPng(image)).rejects.toThrow(want);
    expect(got).toStrictEqual(calls);
  });
});
