import { afterEach, describe, expect, it, vi } from "vitest";

import {
  convertToPng,
  fitPixels,
  jpegSize,
  maxPixels,
  pngSize,
} from "../src/composables/logoImage";
import { fakeCanvas } from "./fake-canvas";
import { cutJpeg, frame, jpegOf, pngOf, segment } from "./image-bytes";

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

describe("PNG の寸法", () => {
  it.each([
    { name: "ふつうの寸法", png: pngOf(300, 200), want: { width: 300, height: 200 } },
    {
      name: "32 ビットの端",
      png: pngOf(2 ** 32 - 1, 1),
      want: { width: 2 ** 32 - 1, height: 1 },
    },
    { name: "幅が 0", png: pngOf(0, 200), want: { width: 0, height: 200 } },
    { name: "寸法の途中で切れている", png: pngOf(300, 200).slice(0, -1), want: undefined },
    { name: "先頭が IHDR でない", png: pngOf(300, 200, "CgBI"), want: undefined },
    { name: "空", png: new Uint8Array(), want: undefined },
  ])("$name なら $want", ({ png, want }) => {
    expect(pngSize(png)).toStrictEqual(want);
  });
});

describe("JPEG の寸法", () => {
  const size = { width: 300, height: 200 };
  const sof = frame(300, 200);
  const hidden = frame(8193, 8192);
  const thumbnail = segment(0xe1, jpegOf(frame(16, 12), [0xff, 0xd9]));

  it.each([
    ...[0xc0, 0xc1, 0xc2, 0xc3, 0xc5, 0xc6, 0xc7, 0xc9, 0xca, 0xcb, 0xcd, 0xce, 0xcf].map(
      (marker) => ({
        name: `SOF${marker - 0xc0}`,
        jpeg: jpegOf(frame(300, 200, marker)),
        want: size,
      }),
    ),
    ...[0x02, 0xc4, 0xc8, 0xcc, 0xbf, 0xdb, 0xe0, 0xef, 0xfe].map((marker) => ({
      name: `SOF でない ${marker.toString(16)} が前にある`,
      jpeg: jpegOf(frame(16, 12, marker), sof),
      want: size,
    })),
    {
      name: "一辺が最大",
      jpeg: jpegOf(frame(65_535, 65_535)),
      want: { width: 65_535, height: 65_535 },
    },
    { name: "1 画素", jpeg: jpegOf(frame(1, 1)), want: { width: 1, height: 1 } },
    { name: "幅が 0", jpeg: jpegOf(frame(0, 200)), want: undefined },
    { name: "高さが 0", jpeg: jpegOf(frame(300, 0)), want: undefined },
    { name: "サムネイルに別の寸法がある", jpeg: jpegOf(thumbnail, sof), want: size },
    {
      name: "いちばん長い APPn が続く",
      jpeg: jpegOf(
        ...Array.from({ length: 3 }, () => segment(0xe2, Buffer.alloc(65_533, 0xff))),
        sof,
      ),
      want: size,
    },
    { name: "中身のない区切りがある", jpeg: jpegOf([0xff, 0xe0, 0, 2], sof), want: size },
    { name: "0xFF が余分に続く", jpeg: jpegOf([0xff, 0xff, 0xff], sof), want: size },
    { name: "区切りの間にごみがある", jpeg: jpegOf([0x00, 0xc0, 0x12], sof), want: size },
    ...[0x00, 0x01, 0xd0, 0xd7, 0xd8, 0xd9].map((marker) => ({
      name: `長さのない ${marker.toString(16)} が前にある`,
      jpeg: jpegOf(segment(marker, []), sof),
      want: undefined,
    })),
    {
      name: "長さがあると読むブラウザにだけ、別の SOF が見える",
      jpeg: jpegOf([0xff, 0x01, 0, 6, 0xff, 0xe1, 0, 2 + hidden.length], hidden, sof),
      want: undefined,
    },
    { name: "SOF が 2 つある", jpeg: jpegOf(frame(16, 12), sof), want: undefined },
    {
      name: "画素のデータの後ろに別の SOF がある",
      jpeg: jpegOf(sof, segment(0xda, []), frame(16, 12)),
      want: size,
    },
    ...[0xd8, 0xd9].map((marker) => ({
      name: `${marker.toString(16)} が途中にある`,
      jpeg: jpegOf(sof, segment(marker, [])),
      want: undefined,
    })),
    { name: "SOF がない", jpeg: jpegOf(segment(0xe0, [1, 2])), want: undefined },
    { name: "画素のデータがない", jpeg: cutJpeg(sof), want: undefined },
    { name: "寸法の途中で切れている", jpeg: cutJpeg(sof.slice(0, 8)), want: undefined },
    { name: "長さの途中で切れている", jpeg: cutJpeg([0xff, 0xe0, 0]), want: undefined },
    { name: "0xFF で切れている", jpeg: cutJpeg(sof, [0xff]), want: undefined },
    { name: "SOI だけ", jpeg: cutJpeg(), want: undefined },
    { name: "長さが 0", jpeg: jpegOf([0xff, 0xe0, 0, 0], sof), want: undefined },
    { name: "長さが 1", jpeg: jpegOf([0xff, 0xe0, 0, 1], sof), want: undefined },
    {
      name: "長さがファイルの終わりを超える",
      jpeg: jpegOf(sof, [0xff, 0xe0, 0xff, 0xff]),
      want: undefined,
    },
  ])("$name なら $want", ({ jpeg, want }) => {
    expect(jpegSize(jpeg)).toStrictEqual(want);
  });

  it("区切りが上限の大きさまで続いても終わる", () => {
    const empty = [0xff, 0xe0, 0, 2];
    const jpeg = new Uint8Array(10 * 1024 * 1024).map((_, i) => empty[i % 4] ?? 0);
    expect(jpegSize(jpeg)).toBeUndefined();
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
