// @vitest-environment happy-dom

import { mount } from "@vue/test-utils";
import type * as Three from "three";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import PlatePreview from "../src/components/PlatePreview.vue";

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
