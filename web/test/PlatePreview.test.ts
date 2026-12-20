// @vitest-environment happy-dom
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { mount } from "@vue/test-utils";
import * as THREE from "three";
import PlatePreview from "../src/components/PlatePreview.vue";
import { aspect, framing, partColor } from "../src/components/plateView";
import type { PlatePart } from "../src/core/types";

const gl = vi.hoisted(() => ({
  // 投げる値。undefined なら作れる
  fail: undefined as unknown,
  options: undefined as unknown,
  render: vi.fn(),
  setSize: vi.fn(),
  setPixelRatio: vi.fn(),
  dispose: vi.fn(),
  scene: undefined as import("three").Scene | undefined,
  camera: undefined as import("three").PerspectiveCamera | undefined,
  controls: undefined as
    | { dispatchEvent(e: { type: "change" }): void; dispose(): void }
    | undefined,
  observed: [] as Element[],
  disconnected: 0,
  resize: undefined as (() => void) | undefined,
}));

// happy-dom には WebGL がないので、描画するところだけ偽物にする
vi.mock("three", async (importOriginal) => {
  const three = await importOriginal<typeof import("three")>();
  class WebGLRenderer {
    domElement = document.createElement("canvas");
    constructor(options: unknown) {
      if (gl.fail !== undefined) throw gl.fail;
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
  return { ...three, WebGLRenderer };
});

vi.mock("three/addons/controls/OrbitControls.js", async (importOriginal) => {
  const mod = await importOriginal<typeof import("three/addons/controls/OrbitControls.js")>();
  class OrbitControls extends mod.OrbitControls {
    constructor(...args: ConstructorParameters<typeof mod.OrbitControls>) {
      super(...args);
      gl.controls = this as unknown as typeof gl.controls;
    }
  }
  return { OrbitControls };
});

beforeEach(() => {
  vi.useFakeTimers();
  gl.fail = undefined;
  gl.options = undefined;
  gl.scene = undefined;
  gl.camera = undefined;
  gl.controls = undefined;
  gl.observed = [];
  gl.disconnected = 0;
  gl.resize = undefined;
  for (const f of [gl.render, gl.setSize, gl.setPixelRatio, gl.dispose]) f.mockClear();
  vi.stubGlobal(
    "ResizeObserver",
    class {
      constructor(cb: () => void) {
        gl.resize = cb;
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
});

// 底面 z=0 から高さ size mm の斜めの面（三角形 2 つ）
function part(name: string, filament: number, size = 10): PlatePart {
  const h = size / 2;
  // prettier-ignore
  const positions = new Float32Array([
    -h, -h, 0, h, -h, 0, h, h, size,
    -h, -h, 0, h, h, size, -h, h, size,
  ]);
  return { name, filament, positions };
}

function setup(parts: PlatePart[] = [], stale = false) {
  const wrapper = mount(PlatePreview, { props: { parts, stale } });
  const canvas = wrapper.find("canvas").element;
  return { wrapper, canvas };
}

function meshes(): THREE.Mesh[] {
  const group = gl.scene!.children.find((c) => c instanceof THREE.Group)!;
  return group.children as THREE.Mesh[];
}

describe("色・視点・縦横比", () => {
  it.each([
    { filament: 0, want: 0x888888 },
    { filament: 1, want: 0xf2f2f2 },
    { filament: 2, want: 0x2b6cb0 },
    { filament: 3, want: 0x888888 },
  ])("フィラメント $filament の色は $want", ({ filament, want }) => {
    expect(partColor(filament)).toBe(want);
  });

  it("空の箱には視点を決めない", () => {
    expect(framing(new THREE.Box3(), 40)).toBeUndefined();
  });

  // 外接球の半径 r が縦の画角 fov にちょうど収まる距離は r / sin(fov / 2)
  it.each([
    { fov: 30, center: [0, 0, 5] as const, size: 10 },
    { fov: 40, center: [0, 0, 5] as const, size: 10 },
    { fov: 90, center: [10, -20, 1] as const, size: 2 },
  ])("画角 $fov 度で中心 $center・一辺 $size の箱を斜め上から収める", ({ fov, center, size }) => {
    const c = new THREE.Vector3(...center);
    const box = new THREE.Box3().setFromCenterAndSize(c, new THREE.Vector3(size, size, size));
    const view = framing(box, fov)!;
    const dist = (Math.sqrt(3) * size) / 2 / Math.sin(((fov / 2) * Math.PI) / 180);
    expect(view.target.toArray()).toEqual(c.toArray());
    const off = view.position.clone().sub(c);
    expect(off.x).toBeCloseTo(0);
    expect(off.y).toBeCloseTo(-dist / Math.SQRT2);
    expect(off.z).toBeCloseTo(dist / Math.SQRT2);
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
    const grid = gl.scene!.children.find((c) => c instanceof THREE.GridHelper)!;
    const box = new THREE.Box3().setFromObject(grid);
    expect(box.max.x - box.min.x).toBeCloseTo(180);
    expect(box.max.y - box.min.y).toBeCloseTo(180);
    expect(box.max.z - box.min.z).toBeCloseTo(0);
    // 線は縦横 19 本ずつ、1 本 2 頂点
    expect(grid.geometry.getAttribute("position").count).toBe(19 * 2 * 2);
    expect(gl.camera!.up.toArray()).toEqual([0, 0, 1]);
  });

  it("滑らかに描き、画面の画素の比で描く", () => {
    vi.stubGlobal("devicePixelRatio", 2);
    setup();
    expect(gl.options).toEqual({ antialias: true });
    expect(gl.setPixelRatio).toHaveBeenCalledWith(2);
  });

  it("部品ごとに名前と色を付けたメッシュを作る", () => {
    setup([part("base", 1), part("raise", 2), part("other", 9)]);
    expect(meshes().map((m) => m.name)).toEqual(["base", "raise", "other"]);
    expect(meshes().map((m) => (m.material as THREE.MeshStandardMaterial).color.getHex())).toEqual([
      0xf2f2f2, 0x2b6cb0, 0x888888,
    ]);
    const geometry = meshes()[0]!.geometry;
    expect(geometry.getAttribute("position").itemSize).toBe(3);
    expect(geometry.getAttribute("position").count).toBe(6);
    expect(geometry.getAttribute("normal")).toBeDefined();
  });

  it("部品が変わったら前のメッシュを捨てて作り直し、描き直す", async () => {
    const { wrapper } = setup([part("base", 1)]);
    const old = meshes()[0]!;
    const disposed: string[] = [];
    old.geometry.addEventListener("dispose", () => disposed.push("geometry"));
    (old.material as THREE.Material).addEventListener("dispose", () => disposed.push("material"));
    gl.render.mockClear();
    await wrapper.setProps({ parts: [part("raise", 2)] });
    expect(disposed).toEqual(["geometry", "material"]);
    expect(meshes().map((m) => m.name)).toEqual(["raise"]);
    expect(gl.render).toHaveBeenCalled();
  });

  it.each([
    { name: "最初から部品がある", empty: false },
    { name: "空のあとで部品が届く", empty: true },
  ])("$name とき、部品が届いた最初の 1 回だけ視点を合わせる", async ({ empty }) => {
    const { wrapper } = setup(empty ? [] : [part("base", 1, 10)]);
    if (empty) {
      const before = gl.camera!.position.clone();
      await wrapper.setProps({ parts: [part("base", 1, 10)] });
      expect(gl.camera!.position.equals(before)).toBe(false);
    }
    const want = framing(new THREE.Box3().setFromObject(meshes()[0]!), gl.camera!.fov)!;
    expect(gl.camera!.position.distanceTo(want.position)).toBeCloseTo(0);
    await wrapper.setProps({ parts: [part("base", 1, 100)] });
    expect(gl.camera!.position.distanceTo(want.position)).toBeCloseTo(0);
  });

  it("視点を動かしたら描き直す", () => {
    setup();
    gl.render.mockClear();
    gl.controls!.dispatchEvent({ type: "change" });
    expect(gl.render).toHaveBeenCalledOnce();
  });

  it("入れ物の大きさに合わせ、大きさが変わったら合わせ直す", () => {
    const { wrapper } = setup();
    const el = wrapper.element as HTMLElement;
    expect(gl.observed).toEqual([el]);
    expect(gl.setSize).toHaveBeenCalledWith(0, 0);
    Object.defineProperty(el, "clientWidth", { value: 400 });
    Object.defineProperty(el, "clientHeight", { value: 200 });
    gl.render.mockClear();
    gl.resize!();
    expect(gl.setSize).toHaveBeenLastCalledWith(400, 200);
    expect(gl.camera!.aspect).toBe(2);
    // 縦横比を射影に反映している
    const m = gl.camera!.projectionMatrix.elements;
    expect(m[0]).toBeCloseTo(m[5]! / 2);
    expect(gl.render).toHaveBeenCalledOnce();
  });

  it("外したら片付け、そのあとに大きさの通知が来ても何もしない", () => {
    const { wrapper, canvas } = setup([part("base", 1)]);
    const disposed: string[] = [];
    meshes()[0]!.geometry.addEventListener("dispose", () => disposed.push("mesh"));
    const grid = gl.scene!.children.find((c) => c instanceof THREE.GridHelper)!;
    grid.geometry.addEventListener("dispose", () => disposed.push("bed"));
    const controlsDispose = vi.spyOn(gl.controls!, "dispose");
    wrapper.unmount();
    expect(disposed).toEqual(["mesh", "bed"]);
    expect(meshes()).toHaveLength(0);
    expect(controlsDispose).toHaveBeenCalledOnce();
    expect(gl.disconnected).toBe(1);
    expect(gl.dispose).toHaveBeenCalledOnce();
    // 外したあとはコンテキストの知らせを受けない
    canvas.dispatchEvent(new Event("webglcontextlost"));
    expect(vi.getTimerCount()).toBe(0);
    gl.render.mockClear();
    canvas.dispatchEvent(new Event("webglcontextrestored"));
    expect(gl.render).not.toHaveBeenCalled();
    gl.setSize.mockClear();
    expect(() => gl.resize!()).not.toThrow();
    expect(gl.setSize).not.toHaveBeenCalled();
  });

  it.each([
    { name: "Error", thrown: new Error("no context"), want: "no context" },
    { name: "文字列", thrown: "denied", want: "denied" },
  ])(
    "WebGL を使えない（$name）なら理由を出し、部品が届いても投げない",
    async ({ thrown, want }) => {
      gl.fail = thrown;
      const wrapper = mount(PlatePreview, { props: { parts: [] } });
      await wrapper.vm.$nextTick();
      expect(wrapper.get("[role=alert]").text()).toBe(`3D の表示（WebGL）を使えません: ${want}`);
      await wrapper.setProps({ parts: [part("base", 1)] });
      expect(gl.render).not.toHaveBeenCalled();
      expect(() => wrapper.unmount()).not.toThrow();
    },
  );
});

describe("前の入力の表示", () => {
  it.each([
    { stale: false, n: 0, shown: false },
    { stale: true, n: 0, shown: false },
    { stale: false, n: 1, shown: false },
    { stale: true, n: 1, shown: true },
  ])("stale が $stale で部品が $n 個なら案内を出すのは $shown", ({ stale, n, shown }) => {
    const { wrapper } = setup(n ? [part("base", 1)] : [], stale);
    expect(wrapper.text().includes("前の入力の結果を表示しています")).toBe(shown);
    expect(wrapper.classes().includes("stale")).toBe(shown);
  });
});

describe("WebGL のコンテキスト", () => {
  it("失われる前は案内を出さず、失われたら待つ案内を出す", async () => {
    const { wrapper, canvas } = setup();
    expect(wrapper.find(".stale-note").exists()).toBe(false);
    canvas.dispatchEvent(new Event("webglcontextlost"));
    await wrapper.vm.$nextTick();
    expect(wrapper.text()).toContain("戻るのを待っています");
  });

  it.each([
    { elapsed: 0, hint: false },
    { elapsed: 5_000, hint: false },
    { elapsed: 9_999, hint: false },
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
      vi.advanceTimersByTime(5_000);
      canvas.dispatchEvent(new Event("webglcontextlost"));
      vi.advanceTimersByTime(elapsed - 5_000);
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
    expect(gl.render).toHaveBeenCalled();
    expect(wrapper.find(".stale-note").exists()).toBe(false);
    vi.advanceTimersByTime(60_000);
    canvas.dispatchEvent(new Event("webglcontextlost"));
    await wrapper.vm.$nextTick();
    expect(wrapper.text()).toContain("戻るのを待っています");
  });

  it("戻らない案内を出したあとに戻り、また失われたら待つ案内から出す", async () => {
    const { wrapper, canvas } = setup();
    canvas.dispatchEvent(new Event("webglcontextlost"));
    vi.advanceTimersByTime(10_000);
    await wrapper.vm.$nextTick();
    expect(wrapper.text()).toContain("戻りません");
    canvas.dispatchEvent(new Event("webglcontextrestored"));
    canvas.dispatchEvent(new Event("webglcontextlost"));
    await wrapper.vm.$nextTick();
    expect(wrapper.text()).toContain("戻るのを待っています");
  });

  it("外したあとはタイマーが残らない", () => {
    const { wrapper, canvas } = setup();
    canvas.dispatchEvent(new Event("webglcontextlost"));
    wrapper.unmount();
    expect(vi.getTimerCount()).toBe(0);
  });
});
