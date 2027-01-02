// @vitest-environment happy-dom

import { mount } from "@vue/test-utils";
import * as THREE from "three";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import PlatePreview from "../../src/components/PlatePreview.vue";
import { defaultColors } from "../../src/model/plateColor";
import { createDimensions } from "../../src/preview/dimensions";
import { framing } from "../../src/preview/plateView";
import { fakeText, texts } from "../support/fake-text";
import {
  bedGrid,
  camera,
  controls,
  dimensions,
  gl,
  meshes,
  must,
  part,
  resetPreview,
  restorePreview,
  scene,
  setup,
  wantView,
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

beforeEach(resetPreview);

afterEach(restorePreview);

const hex = () =>
  meshes().map((m) => (m.material as THREE.MeshStandardMaterial).color.getHexString());

describe("描画", () => {
  it("ベッドは 180 mm 四方で 10 mm ごとの格子を XY 平面に敷き、カメラの上は Z", () => {
    setup();
    const grid = bedGrid();
    const box = new THREE.Box3().setFromObject(grid);
    expect(box.max.x - box.min.x).toBeCloseTo(180);
    expect(box.max.y - box.min.y).toBeCloseTo(180);
    expect(box.max.z - box.min.z).toBeCloseTo(0);
    // 線は縦横 19 本ずつ、1 本 2 頂点
    expect(grid.geometry.getAttribute("position").count).toBe(19 * 2 * 2);
    expect(camera().up.toArray()).toStrictEqual([0, 0, 1]);
  });

  it("空と地面からの光と、斜め上からの光で照らす", () => {
    setup();
    const lights = scene().children.filter((c) => c instanceof THREE.Light);
    expect(lights.map((l) => l.type)).toStrictEqual(["HemisphereLight", "DirectionalLight"]);
  });

  it("滑らかに描き、画面の画素の比で描く", () => {
    vi.stubGlobal("devicePixelRatio", 2);
    setup();
    expect(gl.options).toStrictEqual({ antialias: true });
    expect(gl.setPixelRatio).toHaveBeenCalledWith(2);
  });

  it("部品ごとに名前と色を付けたメッシュを作る", () => {
    setup([part("base", 1), part("raise", 2), part("other", 9)]);
    expect(meshes().map((m) => m.name)).toStrictEqual(["base", "raise", "other"]);
    expect(
      meshes().map((m) => (m.material as THREE.MeshStandardMaterial).color.getHex()),
    ).toStrictEqual([0xf2f2f2, 0x2b6cb0, 0x888888]);
    const [{ geometry }] = meshes();
    expect(geometry.getAttribute("position").itemSize).toBe(3);
    expect(geometry.getAttribute("position").count).toBe(6);
    expect(geometry.getAttribute("normal")).toBeDefined();
  });

  it("部品が変わったら前のメッシュを捨てて作り直し、描き直す", async () => {
    const { wrapper } = setup([part("base", 1), part("logo", 2)]);
    const disposed: string[] = [];
    for (const old of meshes()) {
      old.geometry.addEventListener("dispose", () => disposed.push(`${old.name} geometry`));
      (old.material as THREE.Material).addEventListener("dispose", () =>
        disposed.push(`${old.name} material`),
      );
    }
    gl.render.mockClear();
    await wrapper.setProps({ parts: [part("base", 1)] });
    expect(disposed).toStrictEqual([
      "base geometry",
      "base material",
      "logo geometry",
      "logo material",
    ]);
    expect(meshes().map((m) => m.name)).toStrictEqual(["base"]);
    expect(gl.render).toHaveBeenCalledWith();
  });

  it.each([
    { name: "最初から部品がある", empty: false },
    { name: "空のあとで部品が届く", empty: true },
  ])("$name とき、部品が届いた最初の 1 回だけ視点を合わせる", async ({ empty }) => {
    const { wrapper } = setup(empty ? [] : [part("base", 1, 10)]);
    // 空で始めたときは、部品が届いて初めて視点が動く
    const before = camera().position.clone();
    if (empty) {
      await wrapper.setProps({ parts: [part("base", 1, 10)] });
    }
    expect(camera().position.equals(before)).toBe(!empty);
    const box = new THREE.Box3().setFromObject(meshes()[0] as THREE.Mesh);
    box.union(must(createDimensions([part("base", 1, 10)], applyStyle("light")), "寸法").box);
    const want = must(framing(box, camera().fov, camera().aspect), "視点");
    expect(camera().position.distanceTo(want.position)).toBeCloseTo(0);
    await wrapper.setProps({ parts: [part("base", 1, 100)] });
    expect(camera().position.distanceTo(want.position)).toBeCloseTo(0);
  });

  it("色を変えたら、形と視点はそのままで塗り直して描く", async () => {
    const { wrapper } = setup([part("base", 1), part("logo", 2), part("tab", 3)]);
    expect(hex()).toStrictEqual(["f2f2f2", "2b6cb0", "888888"]);
    const before = meshes();
    camera().position.set(1, 2, 3);
    gl.render.mockClear();
    await wrapper.setProps({ colors: { base: "#c8372d", raised: "#2f8f5b" } });
    expect(hex()).toStrictEqual(["c8372d", "2f8f5b", "888888"]);
    expect(meshes()).toStrictEqual(before);
    expect(camera().position.toArray()).toStrictEqual([1, 2, 3]);
    expect(gl.render).toHaveBeenCalledTimes(1);
    // 次に届いた部品も、選んだ色で塗る
    await wrapper.setProps({ parts: [part("base", 1)] });
    expect(hex()).toStrictEqual(["c8372d"]);
  });

  it("ロゴを付け外ししても、動かした視点を戻さない", async () => {
    const { wrapper } = setup([part("base", 1)]);
    const moved = new THREE.Vector3(12, 34, 56);
    camera().position.copy(moved);
    await wrapper.setProps({ parts: [part("base", 1), part("logo", 2, 50)] });
    expect(camera().position.toArray()).toStrictEqual(moved.toArray());
    await wrapper.setProps({ parts: [part("base", 1)] });
    expect(camera().position.toArray()).toStrictEqual(moved.toArray());
  });

  it("視点を動かしたら描き直す", () => {
    setup();
    gl.render.mockClear();
    controls().dispatchEvent({ type: "change" });
    expect(gl.render).toHaveBeenCalledTimes(1);
  });

  it("コンテナの大きさに合わせ、大きさが変わったら合わせ直す", () => {
    const { wrapper } = setup();
    const el = wrapper.element as HTMLElement;
    expect(gl.observed).toStrictEqual([el]);
    expect(gl.setSize).toHaveBeenCalledWith(0, 0);
    Object.defineProperty(el, "clientWidth", { value: 400 });
    Object.defineProperty(el, "clientHeight", { value: 200 });
    gl.render.mockClear();
    must(gl.resize, "大きさの通知")();
    expect(gl.setSize).toHaveBeenLastCalledWith(400, 200);
    expect(camera().aspect).toBe(2);
    // 縦横比を射影に反映している
    const m = camera().projectionMatrix.elements;
    expect(m[0]).toBeCloseTo(must(m[5], "射影の要素") / 2);
    expect(gl.render).toHaveBeenCalledTimes(1);
  });

  it("アンマウントしたらメッシュ・ベッド・操作・監視・描画を片付け、そのあとの知らせでは何もしない", () => {
    const { wrapper, canvas } = setup([part("base", 1)]);
    const disposed: string[] = [];
    const [mesh] = meshes();
    mesh?.geometry.addEventListener("dispose", () => disposed.push("mesh"));
    bedGrid().geometry.addEventListener("dispose", () => disposed.push("bed"));
    const controlsDispose = vi.spyOn(controls(), "dispose");
    wrapper.unmount();
    expect(disposed).toStrictEqual(["mesh", "bed"]);
    expect(meshes()).toHaveLength(0);
    expect(controlsDispose).toHaveBeenCalledTimes(1);
    expect(gl.disconnected).toBe(1);
    expect(gl.dispose).toHaveBeenCalledTimes(1);
    // アンマウントしたあとはコンテキストの知らせを受けない
    canvas.dispatchEvent(new Event("webglcontextlost"));
    expect(vi.getTimerCount()).toBe(0);
    gl.render.mockClear();
    canvas.dispatchEvent(new Event("webglcontextrestored"));
    expect(gl.render).not.toHaveBeenCalled();
    gl.setSize.mockClear();
    expect(must(gl.resize, "大きさの通知")).not.toThrow();
    expect(gl.setSize).not.toHaveBeenCalled();
  });
});

const scales = () =>
  [scene().children.find((c) => c instanceof THREE.Group), dimensions()[0]].map((c) =>
    c?.scale.toArray().map((v) => Number(v.toFixed(3))),
  );
// 始まりの時刻は、最初のコマで決まる
const frames = (ms: number) => vi.advanceTimersByTime(ms);
const both = (x: number, y = x) => [
  [x, y, 1],
  [x, y, 1],
];

describe("大きさの変化", () => {
  it("前の大きさから始めて次の大きさで終わり、終わったら描き続けない", async () => {
    fakeText();
    const { wrapper } = setup([part("base", 1, 100)]);
    expect(scales()).toStrictEqual(both(1));
    await wrapper.setProps({ parts: [part("base", 1, 50)] });
    expect(scales()).toStrictEqual(both(2));
    frames(100);
    const x = scales()[0]?.[0];
    expect(x).toBeGreaterThan(1);
    expect(x).toBeLessThan(2);
    expect(scales()).toStrictEqual(both(x ?? 0));
    frames(300);
    expect(scales()).toStrictEqual(both(1));
    expect(vi.getTimerCount()).toBe(0);
  });

  it.each([
    { name: "横だけ", next: part("base", 1, [50, 100]), x: 2, y: 1 },
    { name: "縦だけ", next: part("base", 1, [100, 50]), x: 1, y: 2 },
    { name: "横と縦", next: part("base", 1, [50, 200]), x: 2, y: 0.5 },
  ])("$name 変わったら、横 $x 倍・縦 $y 倍から始めて 1 倍で終わる", async ({ next, x, y }) => {
    fakeText();
    const { wrapper } = setup([part("base", 1, 100)]);
    await wrapper.setProps({ parts: [next] });
    expect(scales()).toStrictEqual(both(x, y));
    frames(300);
    expect(scales()).toStrictEqual(both(1));
  });

  it("途中でまた変わったら、見えている大きさから続ける", async () => {
    fakeText();
    const { wrapper } = setup([part("base", 1, 100)]);
    await wrapper.setProps({ parts: [part("base", 1, 50)] });
    await wrapper.setProps({ parts: [part("base", 1, 200)] });
    expect(scales()).toStrictEqual(both(0.5));
    expect(vi.getTimerCount()).toBe(1);
  });

  it("途中で色を替えても、寸法が部品とずれない", async () => {
    fakeText();
    const { wrapper } = setup([part("base", 1, 100)]);
    await wrapper.setProps({ parts: [part("base", 1, 50)] });
    applyStyle("dark");
    await wrapper.setProps({ dark: true });
    expect(scales()).toStrictEqual(both(2));
  });

  it.each([
    { name: "大きさが同じ", next: [part("base", 1, 100)], calm: false },
    { name: "土台がなくなった", next: [part("logo", 2, 50)], calm: false },
    { name: "動きを減らす設定", next: [part("base", 1, 50)], calm: true },
  ])("$name なら動かさない", async ({ next, calm }) => {
    vi.stubGlobal("matchMedia", (query: string) => ({
      matches: calm && query === "(prefers-reduced-motion: reduce)",
    }));
    const { wrapper } = setup([part("base", 1, 100)]);
    await wrapper.setProps({ parts: next });
    expect(scales()[0]).toStrictEqual([1, 1, 1]);
    expect(vi.getTimerCount()).toBe(0);
  });

  it.each([
    { name: "土台がなくなる", next: [part("logo", 2, 50)], calm: false },
    { name: "動きを減らす設定に変わる", next: [part("base", 1, 200)], calm: true },
  ])("途中で $name と、すぐ 1 倍に戻して止める", async ({ next, calm }) => {
    let reduced = false;
    vi.stubGlobal("matchMedia", (query: string) => ({
      matches: reduced && query === "(prefers-reduced-motion: reduce)",
    }));
    const { wrapper } = setup([part("base", 1, 100)]);
    await wrapper.setProps({ parts: [part("base", 1, 50)] });
    frames(100);
    expect(scales()[0]?.[0]).toBeGreaterThan(1);
    reduced = calm;
    await wrapper.setProps({ parts: next });
    expect(scales()[0]).toStrictEqual([1, 1, 1]);
    expect(vi.getTimerCount()).toBe(0);
  });

  it("途中でアンマウントしたら止める", async () => {
    const { wrapper } = setup([part("base", 1, 100)]);
    await wrapper.setProps({ parts: [part("base", 1, 50)] });
    wrapper.unmount();
    expect(vi.getTimerCount()).toBe(0);
  });

  it("前の部品は、次の部品を描いてから捨てる", async () => {
    const { wrapper } = setup([part("base", 1, 100)]);
    const old = must(meshes()[0], "部品");
    gl.render.mockClear();
    const drawnBefore: number[] = [];
    (old.material as THREE.Material).addEventListener("dispose", () =>
      drawnBefore.push(gl.render.mock.calls.length),
    );
    await wrapper.setProps({ parts: [part("base", 1, 100)] });
    expect(drawnBefore).toStrictEqual([1]);
  });
});

describe("視点をリセット", () => {
  const small = [part("base", 1, 50)];
  const large = [part("base", 1, 100)];

  it.each([
    { name: "同じ部品", next: undefined, ms: 0, scale: 1, size: [400, 400] },
    { name: "縦長の画面", next: undefined, ms: 0, scale: 1, size: [200, 400] },
    { name: "横長の画面", next: undefined, ms: 0, scale: 1, size: [400, 200] },
    { name: "大きくなり始め", next: large, ms: 0, scale: 0.5, size: [400, 400] },
    { name: "大きくなり終わり", next: large, ms: 300, scale: 1, size: [400, 400] },
  ] as const)(
    "$name でも、動かした視点を、いまの部品と画面に合う最初の向きに戻して描く",
    async ({ next, ms, scale, size: [width, height] }) => {
      fakeText();
      const { wrapper } = setup(small);
      Object.defineProperty(wrapper.element, "clientWidth", { value: width });
      Object.defineProperty(wrapper.element, "clientHeight", { value: height });
      must(gl.resize, "大きさの通知")();
      if (next) {
        await wrapper.setProps({ parts: next });
        frames(ms);
      }
      const { target } = controls();
      target.set(30, 20, 10);
      camera().position.set(12, 34, 56);
      controls().update();
      // 最後に描いたときの大きさ
      let drawn: unknown;
      gl.render.mockImplementation(() => (drawn = scales()));
      await wrapper.get("button").trigger("click");
      const want = wantView(next ?? small, width / height);
      expect(camera().position.distanceTo(want.position)).toBeCloseTo(0);
      expect(target.distanceTo(want.target)).toBeCloseTo(0);
      expect(scales()).toStrictEqual(both(scale));
      expect(drawn).toStrictEqual(both(scale));
      // 伸び縮みが終わっても、合わせた視点のまま
      frames(300);
      expect(scales()).toStrictEqual(both(1));
      expect(camera().position.distanceTo(want.position)).toBeCloseTo(0);
    },
  );

  it.each([
    { name: "部品がない", parts: [], fail: false, lost: false, shown: false },
    { name: "部品がある", parts: small, fail: false, lost: false, shown: true },
    { name: "WebGL を使えない", parts: small, fail: true, lost: false, shown: false },
    { name: "3D 表示が止まっている", parts: small, fail: false, lost: true, shown: false },
  ])("$name とき、ボタンを出すのは $shown", async ({ parts, fail, lost, shown }) => {
    vi.spyOn(console, "error").mockImplementation(() => {});
    gl.fail = fail ? new Error("no context") : undefined;
    const wrapper = mount(PlatePreview, {
      props: { parts, stale: false, dark: false, colors: defaultColors },
    });
    if (lost) {
      wrapper.get("canvas").element.dispatchEvent(new Event("webglcontextlost"));
    }
    await wrapper.vm.$nextTick();
    expect(wrapper.findAll("button").map((b) => b.text())).toStrictEqual(
      shown ? ["視点をリセット"] : [],
    );
  });
});

describe("寸法の表示", () => {
  it("描いた土台に合わせて作り直し、前のものを捨て、土台がなくなれば消す", async () => {
    const drawn = fakeText();
    const { wrapper } = setup([part("base", 1, 100), part("logo", 2, 50)]);
    expect(texts(drawn)).toStrictEqual(["100 mm", "100 mm"]);
    expect(dimensions()).toHaveLength(1);
    const disposed = vi.fn<() => void>();
    const lines = dimensions()[0]?.children[0] as THREE.LineSegments;
    lines.geometry.addEventListener("dispose", disposed);

    // 古い結果のあいだも、描いている形のまま
    await wrapper.setProps({ stale: true });
    expect(texts(drawn)).toHaveLength(2);
    expect(disposed).not.toHaveBeenCalled();

    await wrapper.setProps({ parts: [part("base", 1, 60)], stale: false });
    expect(disposed).toHaveBeenCalledTimes(1);
    expect(texts(drawn).slice(2)).toStrictEqual(["60 mm", "60 mm"]);
    expect(dimensions()).toHaveLength(1);

    await wrapper.setProps({ parts: [part("logo", 2)] });
    expect(dimensions()).toHaveLength(0);
    await wrapper.setProps({ parts: [] });
    expect(dimensions()).toHaveLength(0);
  });

  it("アンマウントしたら捨てる", () => {
    fakeText();
    const { wrapper } = setup([part("base", 1)]);
    const disposed = vi.fn<() => void>();
    const lines = dimensions()[0]?.children[0] as THREE.LineSegments;
    lines.geometry.addEventListener("dispose", disposed);
    wrapper.unmount();
    expect(disposed).toHaveBeenCalledTimes(1);
  });

  it.each([
    { width: 1020, height: 800 },
    { width: 381, height: 900 },
    { width: 375, height: 320 },
    { width: 100, height: 1000 },
  ])("$width × $height の画面の最初の視点で、数字が切れない", ({ width, height }) => {
    fakeText();
    vi.spyOn(HTMLElement.prototype, "clientWidth", "get").mockReturnValue(width);
    vi.spyOn(HTMLElement.prototype, "clientHeight", "get").mockReturnValue(height);
    setup([part("base", 1, 160)]);
    const view = camera();
    expect(view.aspect).toBe(width / height);
    view.updateMatrixWorld();
    const sprites = (dimensions()[0]?.children ?? []).filter((c) => c instanceof THREE.Sprite);
    expect(sprites).toHaveLength(2);
    for (const { position, scale } of sprites) {
      for (const [x, y] of [
        [-0.5, -0.5],
        [0.5, 0.5],
      ] as const) {
        // スプライトは、画面と平行な板として描かれる
        const corner = position.clone().applyMatrix4(view.matrixWorldInverse);
        corner.add(new THREE.Vector3(x * scale.x, y * scale.y, 0));
        corner.applyMatrix4(view.projectionMatrix);
        expect(Math.abs(corner.x)).toBeLessThan(1);
        expect(Math.abs(corner.y)).toBeLessThan(1);
      }
    }
  });
});
