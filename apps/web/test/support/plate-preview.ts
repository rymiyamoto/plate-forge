import { mount } from "@vue/test-utils";
import type { VueWrapper } from "@vue/test-utils";
import * as THREE from "three";
import { vi } from "vitest";

import PlatePreview from "../../src/components/PlatePreview.vue";
import type { PlatePart } from "../../src/model/plate";
import { defaultColors } from "../../src/model/plateColor";
import { createDimensions } from "../../src/preview/dimensions";
import { framing } from "../../src/preview/plateView";
import { gl } from "./fake-webgl.ts";
import { applyStyle } from "./scene-style.ts";

export { gl } from "./fake-webgl.ts";

export function resetPreview(): void {
  applyStyle("light");
  vi.useFakeTimers();
  gl.fail = undefined;
  gl.options = undefined;
  gl.scene = undefined;
  gl.camera = undefined;
  gl.controls = undefined;
  gl.observed = [];
  gl.disconnected = 0;
  gl.resize = undefined;
  gl.render.mockReset();
  for (const f of [gl.setSize, gl.setPixelRatio, gl.dispose]) {
    f.mockClear();
  }
  vi.stubGlobal(
    "ResizeObserver",
    class {
      constructor(onResize: () => void) {
        gl.resize = onResize;
      }
      observe(el: Element) {
        gl.observed.push(el);
      }
      disconnect() {
        gl.disconnected++;
      }
    },
  );
}

export function restorePreview(): void {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
}

// 底面 z=0 の斜めの面（三角形 2 つ）。size は mm で、横と縦を変えるなら [横, 縦]。高さは横と同じ
export function part(
  name: string,
  filament: number,
  size: number | [number, number] = 10,
): PlatePart {
  const [x, y] = typeof size === "number" ? [size, size] : size;
  const [w, h] = [x / 2, y / 2];
  // prettier-ignore
  const positions = new Float32Array([
    -w, -h, 0, w, -h, 0, w, h, x,
    -w, -h, 0, w, h, x, -w, h, x,
  ]);
  return { name, filament, positions };
}

interface Preview {
  wrapper: VueWrapper<InstanceType<typeof PlatePreview>>;
  canvas: HTMLCanvasElement;
}

export function setup(parts: PlatePart[] = [], stale = false): Preview {
  const dark = document.documentElement.classList.contains("dark");
  const wrapper = mount(PlatePreview, { props: { parts, stale, dark, colors: defaultColors } });
  const canvas = wrapper.find("canvas").element;
  return { wrapper, canvas };
}

export function must<T>(v: T | undefined, what: string): T {
  if (v === undefined) {
    throw new Error(`${what}がない`);
  }
  return v;
}

export const scene = (): THREE.Scene => must(gl.scene, "描いたシーン");
export const camera = (): THREE.PerspectiveCamera => must(gl.camera, "描いたカメラ");
export const controls = (): NonNullable<typeof gl.controls> => must(gl.controls, "視点の操作");

export function meshes(): THREE.Mesh[] {
  const group = must(
    scene().children.find((c) => c instanceof THREE.Group),
    "部品のグループ",
  );
  return group.children as THREE.Mesh[];
}

export function bedGrid(): THREE.GridHelper {
  return must(
    scene().children.find((c) => c instanceof THREE.GridHelper),
    "ベッドの格子",
  );
}

export const dimensions = (): THREE.Object3D[] =>
  scene().children.filter((c) => c.children.some((d) => d instanceof THREE.LineSegments));

// 部品と寸法の表示が収まる、最初の視点
export function wantView(
  parts: PlatePart[],
  ratio: number,
): NonNullable<ReturnType<typeof framing>> {
  const box = new THREE.Box3();
  for (const { positions } of parts) {
    box.union(new THREE.Box3().setFromArray(positions));
  }
  box.union(must(createDimensions(parts, applyStyle("light")), "寸法").box);
  return must(framing(box, 40, ratio), "視点");
}
