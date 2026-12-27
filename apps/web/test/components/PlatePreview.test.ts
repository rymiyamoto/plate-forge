// @vitest-environment happy-dom

import { mount } from "@vue/test-utils";
import * as THREE from "three";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import PlatePreview from "../../src/components/PlatePreview.vue";
import type { PlatePart } from "../../src/model/plate";
import { defaultColors } from "../../src/model/plateColor";
import { createDimensions } from "../../src/preview/dimensions";
import { aspect, framing, partColor } from "../../src/preview/plateView";
import { fakeText } from "../support/fake-text";
import { applyStyle } from "../support/scene-style.ts";

const gl = vi.hoisted(() => ({
  // 投げる値。undefined なら作れる
  fail: undefined as unknown,
  options: undefined as unknown,
  render: vi.fn<() => void>(),
  setSize: vi.fn<(w: number, h: number) => void>(),
  setPixelRatio: vi.fn<(r: number) => void>(),
  dispose: vi.fn<() => void>(),
  scene: undefined as THREE.Scene | undefined,
  camera: undefined as THREE.PerspectiveCamera | undefined,
  controls: undefined as
    | {
        dispatchEvent: (e: { type: "change" }) => void;
        dispose: () => void;
        target: THREE.Vector3;
        update: () => void;
      }
    | undefined,
  observed: [] as Element[],
  disconnected: 0,
  resize: undefined as (() => void) | undefined,
}));

// happy-dom には WebGL がないので、描画するところだけ偽物にする
vi.mock(import("three"), async (importOriginal) => {
  const three = await importOriginal<typeof THREE>();
  class WebGLRenderer {
    domElement = document.createElement("canvas");
    constructor(options: unknown) {
      if (gl.fail !== undefined) {
        throw gl.fail;
      }
      gl.options = options;
    }
    setPixelRatio(r: number) {
      gl.setPixelRatio(r);
    }
    setSize(w: number, h: number) {
      gl.setSize(w, h);
    }
    render(scene: THREE.Scene, camera: THREE.PerspectiveCamera) {
      gl.scene = scene;
      gl.camera = camera;
      gl.render();
    }
    dispose() {
      gl.dispose();
    }
  }
  return { ...three, WebGLRenderer: WebGLRenderer as unknown as typeof three.WebGLRenderer };
});

vi.mock(import("three/addons/controls/OrbitControls.js"), async (importOriginal) => {
  const mod = await importOriginal();
  class OrbitControls extends mod.OrbitControls {
    constructor(...args: ConstructorParameters<typeof mod.OrbitControls>) {
      super(...args);
      gl.controls = this as unknown as typeof gl.controls;
    }
  }
  return { OrbitControls: OrbitControls as typeof mod.OrbitControls };
});

beforeEach(() => {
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
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

// 底面 z=0 の斜めの面（三角形 2 つ）。size は mm で、横と縦を変えるなら [横, 縦]。高さは横と同じ
function part(name: string, filament: number, size: number | [number, number] = 10): PlatePart {
  const [x, y] = typeof size === "number" ? [size, size] : size;
  const [w, h] = [x / 2, y / 2];
  // prettier-ignore
  const positions = new Float32Array([
    -w, -h, 0, w, -h, 0, w, h, x,
    -w, -h, 0, w, h, x, -w, h, x,
  ]);
  return { name, filament, positions };
}

function setup(parts: PlatePart[] = [], stale = false) {
  const dark = document.documentElement.classList.contains("dark");
  const wrapper = mount(PlatePreview, { props: { parts, stale, dark, colors: defaultColors } });
  const canvas = wrapper.find("canvas").element;
  return { wrapper, canvas };
}

function must<T>(v: T | undefined, what: string): T {
  if (v === undefined) {
    throw new Error(`${what}がない`);
  }
  return v;
}

const scene = () => must(gl.scene, "描いたシーン");
const camera = () => must(gl.camera, "描いたカメラ");
const controls = () => must(gl.controls, "視点の操作");

function meshes(): THREE.Mesh[] {
  const group = must(
    scene().children.find((c) => c instanceof THREE.Group),
    "部品のグループ",
  );
  return group.children as THREE.Mesh[];
}

function bedGrid() {
  return must(
    scene().children.find((c) => c instanceof THREE.GridHelper),
    "ベッドの格子",
  );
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
    const hex = () =>
      meshes().map((m) => (m.material as THREE.MeshStandardMaterial).color.getHexString());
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

  it("注意と状態を、3D に重ねる", () => {
    const wrapper = mount(PlatePreview, {
      props: { parts: [], stale: false, dark: false, colors: defaultColors },
      slots: { notice: "注意", status: "生成中" },
    });
    expect(wrapper.get(".overlay").text()).toMatch(/^注意\s*生成中$/u);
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

  it("入れ物の大きさに合わせ、大きさが変わったら合わせ直す", () => {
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

  it("外したらメッシュ・ベッド・操作・監視・描画を片付け、そのあとの知らせでは何もしない", () => {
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
    // 外したあとはコンテキストの知らせを受けない
    canvas.dispatchEvent(new Event("webglcontextlost"));
    expect(vi.getTimerCount()).toBe(0);
    gl.render.mockClear();
    canvas.dispatchEvent(new Event("webglcontextrestored"));
    expect(gl.render).not.toHaveBeenCalled();
    gl.setSize.mockClear();
    expect(must(gl.resize, "大きさの通知")).not.toThrow();
    expect(gl.setSize).not.toHaveBeenCalled();
  });

  it.each([
    { name: "Error", thrown: new Error("no context") },
    { name: "文字列", thrown: "denied" },
  ])(
    "WebGL を使えない（$name）なら、理由はコンソールに残し、部品が届いても投げない",
    async ({ thrown }) => {
      const logged = vi.spyOn(console, "error").mockImplementation(() => {});
      gl.fail = thrown;
      const wrapper = mount(PlatePreview, {
        props: { parts: [], stale: false, dark: false, colors: defaultColors },
      });
      await wrapper.vm.$nextTick();
      expect(wrapper.get("[role=alert]").text()).toBe(
        "3D 表示を利用できませんブラウザを更新するか、別のブラウザで開いてください",
      );
      await wrapper.setProps({ parts: [part("base", 1)] });
      expect(gl.render).not.toHaveBeenCalled();
      expect(() => wrapper.unmount()).not.toThrow();
      expect(logged.mock.calls).toStrictEqual([["WebGL を使えません:", thrown]]);
      logged.mockRestore();
    },
  );
});

const dimensions = () =>
  scene().children.filter((c) => c.children.some((d) => d instanceof THREE.LineSegments));
const texts = (drawn: ReturnType<typeof fakeText>) =>
  drawn.filter((d) => d.op === "fill").map((d) => d.text);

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

  it("途中で外したら止める", async () => {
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

// 部品と寸法の表示が収まる、最初の視点
function wantView(parts: PlatePart[], ratio: number) {
  const box = new THREE.Box3();
  for (const { positions } of parts) {
    box.union(new THREE.Box3().setFromArray(positions));
  }
  box.union(must(createDimensions(parts, applyStyle("light")), "寸法").box);
  return must(framing(box, 40, ratio), "視点");
}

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

  it("外したら捨てる", () => {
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
    { how: "外したら", unmounts: true },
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
      watch("数字の絵", material.map);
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
        "数字の絵",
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

describe("前の入力の表示", () => {
  it.each([
    { stale: false, n: 0, shown: false },
    { stale: true, n: 0, shown: false },
    { stale: false, n: 1, shown: false },
    { stale: true, n: 1, shown: true },
  ])("stale が $stale で部品が $n 個なら案内を出すのは $shown", ({ stale, n, shown }) => {
    const { wrapper } = setup(n ? [part("base", 1)] : [], stale);
    expect(wrapper.text().includes("変更前の内容を表示しています")).toBe(shown);
    expect(wrapper.classes().includes("stale")).toBe(shown);
  });
});

describe("WebGL のコンテキスト", () => {
  it("失われる前は案内を出さず、失われたら待つ案内を出す", async () => {
    const { wrapper, canvas } = setup();
    expect(wrapper.find(".stale-note").exists()).toBe(false);
    canvas.dispatchEvent(new Event("webglcontextlost"));
    await wrapper.vm.$nextTick();
    expect(wrapper.text()).toContain("復帰を待っています");
  });

  it.each([
    { elapsed: 0, hint: false },
    { elapsed: 5000, hint: false },
    { elapsed: 9999, hint: false },
    { elapsed: 10_000, hint: true },
    { elapsed: 10_001, hint: true },
  ])("失われて $elapsed ms で再読み込みを勧めるのは $hint", async ({ elapsed, hint }) => {
    const { wrapper, canvas } = setup();
    canvas.dispatchEvent(new Event("webglcontextlost"));
    vi.advanceTimersByTime(elapsed);
    await wrapper.vm.$nextTick();
    expect(wrapper.text().includes("ページを再読み込みしてください")).toBe(hint);
  });

  // 5 秒後にもう一度失われたら、そこから数え直す
  it.each([
    { elapsed: 10_000, hint: false },
    { elapsed: 14_999, hint: false },
    { elapsed: 15_000, hint: true },
  ])(
    "続けて失われたら、最初から $elapsed ms で再読み込みを勧めるのは $hint",
    async ({ elapsed, hint }) => {
      const { wrapper, canvas } = setup();
      canvas.dispatchEvent(new Event("webglcontextlost"));
      vi.advanceTimersByTime(5000);
      canvas.dispatchEvent(new Event("webglcontextlost"));
      vi.advanceTimersByTime(elapsed - 5000);
      await wrapper.vm.$nextTick();
      expect(wrapper.text().includes("ページを再読み込みしてください")).toBe(hint);
    },
  );

  it("戻ったら案内を消して描き直し、次に失われたときはまた待つ案内から出す", async () => {
    const { wrapper, canvas } = setup();
    canvas.dispatchEvent(new Event("webglcontextlost"));
    gl.render.mockClear();
    canvas.dispatchEvent(new Event("webglcontextrestored"));
    await wrapper.vm.$nextTick();
    expect(gl.render).toHaveBeenCalledWith();
    expect(wrapper.find(".stale-note").exists()).toBe(false);
    vi.advanceTimersByTime(60_000);
    canvas.dispatchEvent(new Event("webglcontextlost"));
    await wrapper.vm.$nextTick();
    expect(wrapper.text()).toContain("復帰を待っています");
  });

  it("戻らない案内を出したあとに戻り、また失われたら待つ案内から出す", async () => {
    const { wrapper, canvas } = setup();
    canvas.dispatchEvent(new Event("webglcontextlost"));
    vi.advanceTimersByTime(10_000);
    await wrapper.vm.$nextTick();
    expect(wrapper.text()).toContain("3D 表示が停止しました");
    canvas.dispatchEvent(new Event("webglcontextrestored"));
    canvas.dispatchEvent(new Event("webglcontextlost"));
    await wrapper.vm.$nextTick();
    expect(wrapper.text()).toContain("復帰を待っています");
  });

  it("外したあとはタイマーが残らない", () => {
    const { wrapper, canvas } = setup();
    canvas.dispatchEvent(new Event("webglcontextlost"));
    wrapper.unmount();
    expect(vi.getTimerCount()).toBe(0);
  });
});

// 2 つの角を結ぶ線分だけを並べても、包む箱は直方体と同じになる
function partOf(
  filament: number,
  size: [number, number, number],
  name = filament === 1 ? "base" : "logo",
): PlatePart {
  const [x, y, z] = size;
  return { name, filament, positions: new Float32Array([-x / 2, -y / 2, 0, x / 2, y / 2, z]) };
}

describe("プレビューの読み上げ名", () => {
  const plate = "土台・フィラメント 1: 170 × 100 × 2.6 mm";

  it.each([
    {
      parts: [],
      stale: false,
      result: "最新の結果",
      label: "プレートのプレビュー（まだ形がありません）",
    },
    // 形がないときは古い結果の案内も出ない
    {
      parts: [],
      stale: true,
      result: "古い結果",
      label: "プレートのプレビュー（まだ形がありません）",
    },
    {
      parts: [partOf(1, [170, 100, 2.6])],
      stale: false,
      result: "最新の結果",
      label: `プレートのプレビュー（${plate}）`,
    },
    {
      parts: [partOf(1, [170, 100, 2.6])],
      stale: true,
      result: "古い結果",
      label: `プレートのプレビュー（${plate}）（変更前の内容）`,
    },
    {
      // コアが受け付ける寸法の下限と上限。float32 の 0.1 は 0.10000000149 になる
      parts: [partOf(1, [0.1, 1000, 0.1])],
      stale: false,
      result: "最新の結果",
      label: "プレートのプレビュー（土台・フィラメント 1: 0.1 × 1000 × 0.1 mm）",
    },
    {
      parts: [partOf(1, [170, 100, 2.6]), partOf(2, [20, 10, 1.6])],
      stale: false,
      result: "最新の結果",
      label: `プレートのプレビュー（${plate}、ロゴ・フィラメント 2: 20 × 10 × 1.6 mm）`,
    },
    {
      // 日本語の名前を決めていない部品
      parts: [partOf(3, [1, 1, 1], "tab")],
      stale: false,
      result: "最新の結果",
      label: "プレートのプレビュー（部品・フィラメント 3: 1 × 1 × 1 mm）",
    },
  ])("形 $parts.length 個の$result は「$label」", async ({ parts, stale, label }) => {
    const { wrapper } = setup([partOf(1, [1, 1, 1])]);
    await wrapper.setProps({ parts, stale });
    const canvas = wrapper.find("canvas");
    expect(canvas.attributes("role")).toBe("img");
    expect(canvas.attributes("aria-label")).toBe(label);
  });

  it("形が変わらなくても、古さが変わったら言い直す", async () => {
    const { wrapper } = setup([partOf(1, [170, 100, 2.6])]);
    const canvas = () => wrapper.find("canvas").attributes("aria-label");
    await wrapper.setProps({ stale: true });
    expect(canvas()).toBe(`プレートのプレビュー（${plate}）（変更前の内容）`);
    await wrapper.setProps({ stale: false });
    expect(canvas()).toBe(`プレートのプレビュー（${plate}）`);
  });
});
