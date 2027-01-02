// @vitest-environment happy-dom

import { mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import PlatePreview from "../../src/components/PlatePreview.vue";
import type { PlatePart } from "../../src/model/plate";
import { defaultColors } from "../../src/model/plateColor";
import { gl, part, resetPreview, restorePreview, setup } from "../support/plate-preview.ts";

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

describe("描画", () => {
  it("注意と状態を、3D に重ねる", () => {
    const wrapper = mount(PlatePreview, {
      props: { parts: [], stale: false, dark: false, colors: defaultColors },
      slots: { notice: "注意", status: "生成中" },
    });
    expect(wrapper.get(".overlay").text()).toMatch(/^注意\s*生成中$/u);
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

  it("アンマウントしたあとはタイマーが残らない", () => {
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
