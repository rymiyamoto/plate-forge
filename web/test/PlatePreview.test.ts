// @vitest-environment happy-dom

import { mount } from "@vue/test-utils";
import type * as Three from "three";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import PlatePreview from "../src/components/PlatePreview.vue";
import type { PlatePart } from "../src/core/types";

const renderer = vi.hoisted(() => ({ render: vi.fn<() => void>() }));

// happy-dom には WebGL がないので、描画するところだけ偽物にする
vi.mock(import("three"), async (importOriginal) => {
  const three = await importOriginal<typeof Three>();
  class WebGLRenderer {
    domElement = document.createElement("canvas");
    setPixelRatio() {}
    setSize() {}
    render() {
      renderer.render();
    }
    dispose() {}
  }
  return { ...three, WebGLRenderer: WebGLRenderer as unknown as typeof three.WebGLRenderer };
});

beforeEach(() => {
  vi.useFakeTimers();
  renderer.render.mockClear();
  vi.stubGlobal(
    "ResizeObserver",
    class {
      observe() {}
      disconnect() {}
    },
  );
});

afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

function setup() {
  const wrapper = mount(PlatePreview, { props: { parts: [] } });
  const canvas = wrapper.find("canvas").element;
  return { wrapper, canvas };
}

describe("WebGL のコンテキスト", () => {
  it("失われたら待つ案内を出す", async () => {
    const { wrapper, canvas } = setup();
    canvas.dispatchEvent(new Event("webglcontextlost"));
    await wrapper.vm.$nextTick();
    expect(wrapper.text()).toContain("戻るのを待っています");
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

  it("戻ったら案内を消して描き直し、次に失われたときはまた待つ案内から出す", async () => {
    const { wrapper, canvas } = setup();
    canvas.dispatchEvent(new Event("webglcontextlost"));
    renderer.render.mockClear();
    canvas.dispatchEvent(new Event("webglcontextrestored"));
    await wrapper.vm.$nextTick();
    expect(renderer.render).toHaveBeenCalledWith();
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

// 2 つの角を結ぶ線分だけを並べても、包む箱は直方体と同じになる
function partOf(filament: number, size: [number, number, number]): PlatePart {
  const [x, y, z] = size;
  return { name: "p", filament, positions: new Float32Array([-x / 2, -y / 2, 0, x / 2, y / 2, z]) };
}

describe("プレビューの読み上げ名", () => {
  it.each([
    { parts: [], label: "プレートのプレビュー（まだ形がありません）" },
    {
      parts: [partOf(1, [170, 100, 2.6])],
      label: "プレートのプレビュー（フィラメント 1: 170 × 100 × 2.6 mm）",
    },
    {
      // コアが受け付ける寸法の下限と上限。float32 の 0.1 は 0.10000000149 になる
      parts: [partOf(1, [0.1, 1000, 0.1])],
      label: "プレートのプレビュー（フィラメント 1: 0.1 × 1000 × 0.1 mm）",
    },
    {
      parts: [partOf(1, [170, 100, 2.6]), partOf(2, [20, 10, 1.6])],
      label:
        "プレートのプレビュー（フィラメント 1: 170 × 100 × 2.6 mm、フィラメント 2: 20 × 10 × 1.6 mm）",
    },
  ])("$label", async ({ parts, label }) => {
    const wrapper = mount(PlatePreview, { props: { parts: [partOf(1, [1, 1, 1])] } });
    await wrapper.setProps({ parts });
    const canvas = wrapper.find("canvas");
    expect(canvas.attributes("role")).toBe("img");
    expect(canvas.attributes("aria-label")).toBe(label);
  });
});
