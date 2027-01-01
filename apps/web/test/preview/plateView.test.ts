import * as THREE from "three";
import { describe, expect, it } from "vitest";

import { aspect, framing, partColor } from "../../src/preview/plateView";

function must<T>(v: T | undefined, what: string): T {
  if (v === undefined) {
    throw new Error(`${what}がない`);
  }
  return v;
}

describe("色・視点・縦横比", () => {
  it.each([
    { filament: 0, want: "#888888" },
    { filament: 1, want: "#c8372d" },
    { filament: 2, want: "#2f8f5b" },
    { filament: 3, want: "#888888" },
  ])("フィラメント $filament の色は $want", ({ filament, want }) => {
    expect(partColor(filament, { base: "#c8372d", raised: "#2f8f5b" })).toBe(want);
  });

  it("空の箱には視点を決めない", () => {
    expect(framing(new THREE.Box3(), 40, 1)).toBeUndefined();
  });

  // 外接球の半径 r が縦の画角 fov にちょうど収まる距離は r / sin(fov / 2)
  it.each([
    { fov: 30, center: [0, 0, 5] as const, size: 10 },
    { fov: 40, center: [0, 0, 5] as const, size: 10 },
    { fov: 90, center: [10, -20, 1] as const, size: 2 },
  ])("画角 $fov 度で中心 $center・一辺 $size の箱を斜め上から収める", ({ fov, center, size }) => {
    const c = new THREE.Vector3(...center);
    const box = new THREE.Box3().setFromCenterAndSize(c, new THREE.Vector3(size, size, size));
    const view = must(framing(box, fov, 1), "視点");
    const dist = (Math.sqrt(3) * size) / 2 / Math.sin(((fov / 2) * Math.PI) / 180);
    expect(view.target.toArray()).toStrictEqual(c.toArray());
    const off = view.position.clone().sub(c);
    expect(off.x).toBeCloseTo(0);
    expect(off.y).toBeCloseTo(-dist / Math.SQRT2);
    expect(off.z).toBeCloseTo(dist / Math.SQRT2);
  });

  // 画角 90 度なら、横の画角の半分の正接は縦横比になる。横長では縦の画角で決まる
  it.each([
    { ratio: 0, tan: 1 },
    { ratio: 0.1, tan: 0.1 },
    { ratio: 0.5, tan: 0.5 },
    { ratio: 1, tan: 1 },
    { ratio: 2, tan: 1 },
  ])("縦横比 $ratio なら、狭いほうの画角に収める", ({ ratio, tan }) => {
    const box = new THREE.Box3(new THREE.Vector3(-1, 0, 0), new THREE.Vector3(1, 0, 0));
    const { position } = must(framing(box, 90, ratio), "視点");
    expect(position.length()).toBeCloseTo(1 / Math.sin(Math.atan(tan)));
  });

  it.each([
    { h: 0, want: 300 },
    { h: 0.5, want: 300 },
    { h: 1, want: 300 },
    { h: 2, want: 150 },
    { h: 200, want: 1.5 },
  ])("幅 300 で高さ $h なら縦横比は $want", ({ h, want }) => {
    expect(aspect(300, h)).toBe(want);
  });
});
