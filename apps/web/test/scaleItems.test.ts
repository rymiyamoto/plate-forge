import { describe, expect, it } from "vitest";

import { boxSize, columnWidth, scaleItems } from "../src/components/scaleItems";

const empty = "" as unknown as number;

describe(scaleItems, () => {
  // 160 mm までは 1 mm が 0.45、それより大きければ長いほうの辺が 72 になる縮尺
  it.each([
    { width: 0.1, height: 0.1, scale: 0.45 },
    { width: 100, height: 100, scale: 0.45 },
    { width: 130, height: 130, scale: 0.45 },
    { width: 160, height: 160, scale: 0.45 },
    { width: 160, height: 40, scale: 0.45 },
    { width: 180, height: 90, scale: 0.4 },
    { width: 90, height: 180, scale: 0.4 },
    { width: 1000, height: 1000, scale: 0.072 },
    { width: 1000, height: 0.1, scale: 0.072 },
  ])("$width × $height mm のプレートを、1 mm = $scale で並べる", ({ width, height, scale }) => {
    const items = scaleItems(width, height);
    expect(items.map(({ name, size }) => [name, size])).toStrictEqual([
      ["プレート", `${width} × ${height}`],
      ["CD", "直径 120"],
      ["文庫本", "105 × 148"],
    ]);
    for (const [i, want] of [
      { width, height, radius: 0 },
      { width: 120, height: 120, radius: 60 },
      { width: 105, height: 148, radius: 0 },
    ].entries()) {
      const shape = items[i]?.shape;
      expect(shape?.width).toBeCloseTo(want.width * scale);
      expect(shape?.height).toBeCloseTo(want.height * scale);
      expect(shape?.radius).toBeCloseTo(want.radius * scale);
      // 列の中央にあり、下の端がそろう
      expect((shape?.x ?? 0) + (want.width * scale) / 2).toBeCloseTo((i + 0.5) * columnWidth);
      expect((shape?.y ?? 0) + want.height * scale).toBeCloseTo(boxSize);
      // 図からはみ出さず、隣の列に入らない
      expect(shape?.y).toBeGreaterThanOrEqual(0);
      expect(want.width * scale).toBeLessThan(columnWidth);
    }
  });

  it.each([
    { width: empty, height: 160 },
    { width: 160, height: empty },
    { width: 0, height: 1000 },
    { width: 1000, height: 0 },
    { width: -1, height: 100 },
    { width: 100, height: -1 },
    { width: Number.NaN, height: 100 },
    { width: 100, height: Infinity },
  ])("横 $width・縦 $height なら、プレートだけを描かない", ({ width, height }) => {
    const [plate, ...others] = scaleItems(width, height);
    expect(plate).toStrictEqual({ name: "プレート", size: "—" });
    expect(others).toStrictEqual(scaleItems(100, 100).slice(1));
  });
});
