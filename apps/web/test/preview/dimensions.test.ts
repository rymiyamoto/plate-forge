// @vitest-environment happy-dom

import * as THREE from "three";
import { afterEach, describe, expect, it, vi } from "vitest";

import type { PlatePart } from "../../src/model/plate";
import { createDimensions, plateExtent } from "../../src/preview/dimensions";
import type { SceneColors } from "../../src/preview/sceneColors";
import { fakeText } from "../support/fake-text";

const colors: SceneColors = {
  background: "#010101",
  bedAxis: "#020202",
  bedGrid: "#030303",
  dimensionLine: "#040404",
  dimensionInk: "#050505",
  dimensionHalo: "#060606",
  baseEdge: undefined,
};

afterEach(() => {
  vi.restoreAllMocks();
});

interface Size {
  width: number;
  height: number;
  tab?: boolean;
}

// 土台の頂点だけを並べる。タブは 80×10 mm で、下辺の中央から -Y に伸びる
function base({ width, height, tab = false }: Size): PlatePart {
  const [x, y] = [width / 2, height / 2];
  // prettier-ignore
  const plate = [-x, -y, 0, x, -y, 0, x, y, 0, -x, y, 2.6, x, y, 2.6, x, -y, 2.6];
  // prettier-ignore
  const tabbed = [-40, -y, 0, 40, -y, 2.6, 40, -y - 10, 0];
  return {
    name: "base",
    filament: 1,
    positions: new Float32Array(tab ? [...tabbed, ...plate] : plate),
  };
}

const logo: PlatePart = {
  name: "logo",
  filament: 2,
  positions: new Float32Array([-200, -200, 2.6, 200, 200, 4.2, 0, 0, 4.2]),
};

function must<T>(v: T | undefined): T {
  if (v === undefined) {
    throw new Error("寸法がない");
  }
  return v;
}

const linesOf = (group: THREE.Group) => group.children[0] as THREE.LineSegments;
const spritesOf = (group: THREE.Group) => group.children.slice(1) as THREE.Sprite[];

describe(plateExtent, () => {
  it.each([
    { size: { width: 160, height: 160 }, want: [80, 80, 80] },
    { size: { width: 160, height: 160, tab: true }, want: [80, 80, 80] },
    // タブより狭ければ、右端はタブの端
    { size: { width: 79, height: 50, tab: true }, want: [39.5, 25, 40] },
    { size: { width: 80, height: 50, tab: true }, want: [40, 25, 40] },
    { size: { width: 81, height: 50, tab: true }, want: [40.5, 25, 40.5] },
    { size: { width: 0.1, height: 1000 }, want: [0.05, 500, 0.05] },
  ])("$size の本体の半分の幅・半分の高さ・右端は $want", ({ size, want }) => {
    const got = must(plateExtent([logo, base(size)]));
    for (const [i, v] of [got.halfWidth, got.halfHeight, got.right].entries()) {
      expect(v).toBeCloseTo(want[i] ?? Number.NaN, 5);
    }
    expect(got.top).toBeCloseTo(2.6, 5);
  });

  it.each([
    { name: "部品がない", parts: [] },
    { name: "土台がない", parts: [logo] },
    { name: "土台に頂点がない", parts: [{ ...logo, name: "base", positions: new Float32Array() }] },
  ])("$name なら寸法を出さない", ({ parts }) => {
    expect(plateExtent(parts)).toBeUndefined();
    expect(createDimensions(parts, colors)).toBeUndefined();
  });
});

describe(createDimensions, () => {
  // unit は、160 mm のプレートでの長さに掛ける割合
  it.each([
    { size: { width: 100, height: 60 }, right: 50, unit: 1 },
    { size: { width: 160, height: 160, tab: true }, right: 80, unit: 1 },
    { size: { width: 40, height: 100, tab: true }, right: 40, unit: 1 },
    { size: { width: 320, height: 100 }, right: 160, unit: 2 },
    { size: { width: 100, height: 320 }, right: 50, unit: 2 },
  ])("$size の奥と右に、両端に短い線の付いた寸法線を引く", ({ size, right, unit }) => {
    fakeText();
    const { group } = must(createDimensions([base(size)], colors));
    const [x, y, top] = [size.width / 2, size.height / 2, Math.fround(2.6)];
    const [lineX, lineY, tick] = [right + 8 * unit, y + 8 * unit, 3 * unit];
    const lines = linesOf(group);
    expect(lines).toBeInstanceOf(THREE.LineSegments);
    expect((lines.material as THREE.LineBasicMaterial).color.getHex()).toBe(0x040404);
    const position = lines.geometry.getAttribute("position");
    expect(position.itemSize).toBe(3);
    // prettier-ignore
    expect([...position.array]).toStrictEqual([
      -x, lineY, top, x, lineY, top,
      -x, lineY - tick, top, -x, lineY + tick, top,
      x, lineY - tick, top, x, lineY + tick, top,
      lineX, -y, top, lineX, y, top,
      lineX - tick, -y, top, lineX + tick, -y, top,
      lineX - tick, y, top, lineX + tick, y, top,
    ]);
  });

  it.each([
    { size: { width: 160, height: 100, tab: true }, texts: ["160 mm", "100 mm"], unit: 1 },
    { size: { width: 0.1, height: 180.1 }, texts: ["0.1 mm", "180.1 mm"], unit: 180.1 / 160 },
    { size: { width: 1000, height: 1000 }, texts: ["1000 mm", "1000 mm"], unit: 6.25 },
  ])("$size の数字は $texts で、線の外側に置く", ({ size, texts, unit }) => {
    const drawn = fakeText();
    const { group, box } = must(createDimensions([base(size)], colors));
    expect(drawn.filter((d) => d.op === "fill").map((d) => d.text)).toStrictEqual(texts);
    const right = Math.max(size.width / 2, size.tab ? 40 : 0);
    for (const [i, sprite] of spritesOf(group).entries()) {
      const width = ((texts[i]?.length ?? 0) * 40 + 24) * ((16 * unit) / 96);
      expect(sprite.scale.x).toBeCloseTo(width, 3);
      expect(sprite.scale.y).toBeCloseTo(16 * unit, 3);
      // 数字の幅の半分と、すき間の分だけ線から離す
      const off = 11 * unit + width / 2;
      const want = i === 0 ? [0, size.height / 2 + off, 2.6] : [right + off, 0, 2.6];
      for (const [axis, v] of sprite.position.toArray().entries()) {
        expect(v).toBeCloseTo(want[axis] ?? Number.NaN, 3);
      }
      // どちらを向いても、視点を合わせる範囲に収まる
      const reach = new THREE.Vector3(width / 2, width / 2, 8 * unit).multiplyScalar(0.999);
      expect(box.containsPoint(sprite.position.clone().add(reach))).toBe(true);
      expect(box.containsPoint(sprite.position.clone().sub(reach))).toBe(true);
    }
    expect(box.containsBox(new THREE.Box3().setFromObject(linesOf(group)))).toBe(true);
    expect(box.max.z).toBeCloseTo(2.6 + 8 * unit, 3);
  });

  it("数字は縁を付けて中央に描き、プレートの陰でも最後に描く", () => {
    const drawn = fakeText();
    const { group } = must(createDimensions([base({ width: 160, height: 100 })], colors));
    const common = {
      text: "160 mm",
      at: [132, 48],
      font: "600 72px system-ui, sans-serif",
      align: "center",
      baseline: "middle",
      lineWidth: 12,
      lineJoin: "round",
    };
    expect(drawn.slice(0, 2)).toStrictEqual([
      { op: "stroke", style: "#060606", ...common },
      { op: "fill", style: "#050505", ...common },
    ]);
    const sprites = spritesOf(group);
    expect(sprites).toHaveLength(2);
    for (const sprite of sprites) {
      expect(sprite).toBeInstanceOf(THREE.Sprite);
      expect(sprite.renderOrder).toBe(1);
      expect(sprite.material.depthTest).toBe(false);
      expect(sprite.material.map?.colorSpace).toBe(THREE.SRGBColorSpace);
    }
  });

  it("2D の描画を使えなければ、線だけを出す", () => {
    vi.spyOn(HTMLCanvasElement.prototype, "getContext").mockReturnValue(null);
    const { group, dispose } = must(createDimensions([base({ width: 160, height: 100 })], colors));
    expect(group.children).toStrictEqual([linesOf(group)]);
    expect(dispose).not.toThrow();
  });

  it("線と数字の、形・材質・テクスチャをすべて捨てる", () => {
    fakeText();
    const { group, dispose } = must(createDimensions([base({ width: 160, height: 100 })], colors));
    const disposed: string[] = [];
    const lines = linesOf(group);
    lines.geometry.addEventListener("dispose", () => disposed.push("線の形"));
    (lines.material as THREE.Material).addEventListener("dispose", () => disposed.push("線の材質"));
    for (const { material } of spritesOf(group)) {
      material.map?.addEventListener("dispose", () => disposed.push("数字のテクスチャ"));
      material.addEventListener("dispose", () => disposed.push("数字の材質"));
    }
    dispose();
    expect(disposed).toStrictEqual([
      "線の形",
      "線の材質",
      "数字のテクスチャ",
      "数字の材質",
      "数字のテクスチャ",
      "数字の材質",
    ]);
  });
});
