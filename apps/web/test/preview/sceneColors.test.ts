// @vitest-environment happy-dom

import * as THREE from "three";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { readSceneColors } from "../../src/preview/sceneColors";
import { fakeText, texts } from "../support/fake-text";
import {
  bedGrid,
  camera,
  dimensions,
  gl,
  meshes,
  must,
  part,
  resetPreview,
  restorePreview,
  scene,
  setup,
} from "../support/plate-preview.ts";
import { applyStyle } from "../support/scene-style.ts";

vi.mock(import("three"), async (importOriginal) => {
  const { fakeThree } = await import("../support/fake-webgl.ts");
  return fakeThree(await importOriginal());
});
vi.mock(import("three/addons/controls/OrbitControls.js"), async (importOriginal) => {
  const { fakeControls } = await import("../support/fake-webgl.ts");
  return fakeControls(await importOriginal());
});

describe(readSceneColors, () => {
  it.each([
    { key: "background", light: "#e9edf2", dark: "#0f1318" },
    { key: "bedAxis", light: "#8c959f", dark: "#5a6673" },
    { key: "bedGrid", light: "#c8d1da", dark: "#2c353f" },
    { key: "dimensionLine", light: "#57606a", dark: "#9aa7b5" },
    { key: "dimensionInk", light: "#1f2328", dark: "#f0f4f8" },
    { key: "dimensionHalo", light: "#fff", dark: "#0f1318" },
    { key: "baseEdge", light: undefined, dark: "#93a1b0" },
  ] as const)("$key は、明るい方が $light、暗い方が $dark", ({ key, light, dark }) => {
    applyStyle("light");
    expect(readSceneColors()[key]).toBe(light);
    applyStyle("dark");
    expect(readSceneColors()[key]).toBe(dark);
  });
});

const hexOf = (material: unknown) =>
  `#${(material as THREE.LineBasicMaterial).color.getHexString()}`;

function baseEdges(): THREE.LineSegments[] {
  return scene().children.filter(
    (c) => c instanceof THREE.LineSegments && !(c instanceof THREE.GridHelper),
  ) as THREE.LineSegments[];
}

// 頂点ごとに色を持つ。端の線の色、中央の 2 本の色の順になる
function gridColors(): string[] {
  const color = bedGrid().geometry.getAttribute("color");
  const found = Array.from(
    { length: color.count },
    (_, i) => `#${new THREE.Color().fromBufferAttribute(color, i).getHexString()}`,
  );
  return [...new Set(found)];
}

const lightLook = {
  background: "#e9edf2",
  grid: ["#c8d1da", "#8c959f"],
  line: "#57606a",
  halo: "#fff",
  ink: "#1f2328",
  edges: [] as string[],
};
const darkLook: typeof lightLook = {
  background: "#0f1318",
  grid: ["#2c353f", "#5a6673"],
  line: "#9aa7b5",
  halo: "#0f1318",
  ink: "#f0f4f8",
  edges: ["#93a1b0"],
};

function look(drawn: ReturnType<typeof fakeText>): typeof lightLook {
  const [stroke, fill] = drawn.slice(-2);
  const lines = dimensions()[0]?.children[0] as THREE.LineSegments;
  return {
    background: `#${(scene().background as THREE.Color).getHexString()}`,
    grid: gridColors(),
    line: hexOf(lines.material),
    halo: stroke?.style ?? "",
    ink: fill?.style ?? "",
    edges: baseEdges().map((e) => hexOf(e.material)),
  };
}

describe("明暗", () => {
  beforeEach(resetPreview);

  afterEach(restorePreview);

  it.each([
    { from: "light", to: "dark", before: lightLook, after: darkLook },
    { from: "dark", to: "light", before: darkLook, after: lightLook },
  ] as const)(
    "$from で開いて $to に変わったら、形と視点はそのままで 3D の色だけを替える",
    async ({ from, to, before, after }) => {
      applyStyle(from);
      const drawn = fakeText();
      const { wrapper } = setup([part("base", 1, 100), part("logo", 2, 50)]);
      expect(look(drawn)).toStrictEqual(before);

      camera().position.set(1, 2, 3);
      const shapes = [...meshes()];
      const size = dimensions()[0]?.children.length;
      gl.render.mockClear();
      applyStyle(to);
      await wrapper.setProps({ dark: to === "dark" });
      expect(look(drawn)).toStrictEqual(after);
      expect(gl.render).toHaveBeenCalledTimes(1);
      expect(camera().position.toArray()).toStrictEqual([1, 2, 3]);
      expect(meshes()).toStrictEqual(shapes);
      expect(meshes().map((m) => hexOf(m.material))).toStrictEqual(["#f2f2f2", "#2b6cb0"]);
      expect(scene().children.filter((c) => c instanceof THREE.GridHelper)).toHaveLength(1);
      expect(bedGrid().rotation.x).toBe(Math.PI / 2);
      expect(dimensions()).toHaveLength(1);
      expect(dimensions()[0]?.children).toHaveLength(size ?? Number.NaN);
      expect(texts(drawn)).toStrictEqual(["100 mm", "100 mm", "100 mm", "100 mm"]);
    },
  );

  it.each([
    { how: "明るい方に変わったら", unmounts: false },
    { how: "アンマウントしたら", unmounts: true },
  ])("$how、前の方眼・寸法・輪郭線を捨てる", async ({ unmounts }) => {
    applyStyle("dark");
    fakeText();
    const { wrapper } = setup([part("base", 1)]);
    const disposed: string[] = [];
    const watch = (name: string, target: unknown) =>
      (target as THREE.Material).addEventListener("dispose", () => disposed.push(name));
    const [lines, ...sprites] = dimensions()[0]?.children ?? [];
    for (const [name, { geometry, material }] of [
      ["方眼", bedGrid()],
      ["寸法線", lines as THREE.LineSegments],
      ["輪郭線", must(baseEdges()[0], "輪郭線")],
    ] as const) {
      watch(`${name}の形`, geometry);
      watch(`${name}の材質`, material);
    }
    for (const { material } of sprites as THREE.Sprite[]) {
      watch("数字のテクスチャ", material.map);
      watch("数字の材質", material);
    }
    if (unmounts) {
      wrapper.unmount();
    } else {
      applyStyle("light");
      await wrapper.setProps({ dark: false });
    }
    expect(disposed).toHaveLength(10);
    expect(new Set(disposed)).toStrictEqual(
      new Set([
        "方眼の形",
        "方眼の材質",
        "寸法線の形",
        "寸法線の材質",
        "輪郭線の形",
        "輪郭線の材質",
        "数字のテクスチャ",
        "数字の材質",
      ]),
    );
    expect(baseEdges()).toHaveLength(0);
  });

  it.each([
    { name: "方眼", find: () => bedGrid() },
    { name: "寸法線", find: () => dimensions()[0]?.children[0] as THREE.LineSegments },
    { name: "輪郭線", find: () => must(baseEdges()[0], "輪郭線") },
  ])("前の $name は、次の色で描いてから捨てる", async ({ find }) => {
    applyStyle("dark");
    fakeText();
    const { wrapper } = setup([part("base", 1)]);
    const drawnBefore: number[] = [];
    (find().material as THREE.Material).addEventListener("dispose", () =>
      drawnBefore.push(gl.render.mock.calls.length),
    );
    gl.render.mockClear();
    applyStyle("light");
    await wrapper.setProps({ dark: false });
    expect(drawnBefore).toStrictEqual([1]);
  });

  it.each([
    { name: "土台", parts: [part("base", 1)], want: 1 },
    { name: "土台とロゴ", parts: [part("logo", 2, 200), part("base", 1)], want: 1 },
    { name: "ロゴだけ", parts: [part("logo", 2)], want: 0 },
    { name: "空", parts: [], want: 0 },
  ])("暗い方の輪郭線は土台だけに引く: $name なら $want 本", async ({ parts, want }) => {
    applyStyle("dark");
    const { wrapper } = setup([part("base", 1)]);
    await wrapper.setProps({ parts });
    expect(baseEdges()).toHaveLength(want);
    expect(meshes()).toHaveLength(parts.length);
    for (const { geometry } of baseEdges()) {
      geometry.computeBoundingBox();
      expect(geometry.boundingBox?.max.toArray()).toStrictEqual([5, 5, 10]);
    }
  });

  // 2 枚の面が、共有する辺でなす角度
  it.each([
    { angle: 0, lines: 4 },
    { angle: 29, lines: 4 },
    { angle: 31, lines: 5 },
    { angle: 90, lines: 5 },
  ])("面が $angle 度で折れる土台の輪郭線は $lines 本", ({ angle, lines }) => {
    applyStyle("dark");
    const rad = (angle * Math.PI) / 180;
    const [y, z] = [10 * Math.cos(rad), 10 * Math.sin(rad)];
    // prettier-ignore
    const positions = new Float32Array([0, 0, 0, 0, -10, 0, 10, 0, 0, 0, 0, 0, 10, 0, 0, 0, y, z]);
    setup([{ name: "base", filament: 1, positions }]);
    expect(baseEdges()[0]?.geometry.getAttribute("position").count).toBe(lines * 2);
  });

  it("輪郭線は、最初の視点を変えない", () => {
    const positions = (["light", "dark"] as const).map((scheme) => {
      applyStyle(scheme);
      const { wrapper } = setup([part("base", 1)]);
      const at = camera().position.toArray();
      wrapper.unmount();
      return at;
    });
    expect(positions[1]).toStrictEqual(positions[0]);
  });
});
