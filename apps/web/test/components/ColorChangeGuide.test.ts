// @vitest-environment happy-dom

import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import ColorChangeGuide from "../../src/components/ColorChangeGuide.vue";

const gcode = "{if layer_z > 2.7 and layer_z < 2.9}M400 U1{endif}";
const failed =
  "コピーできませんでした選択されている行を、キーボードか右クリックでコピーしてください";
const writeText = vi.fn<(text: string) => Promise<void>>();
const change = { heightMm: 2.8, gcode };

function setup({
  ready = true,
  thin = false,
  needed = true,
  filled = true,
  none = false,
}: Partial<Record<"ready" | "thin" | "needed" | "filled" | "none", boolean>> = {}) {
  return mount(ColorChangeGuide, {
    props: { change: none ? undefined : change, needed, filled, thin, ready },
    attachTo: document.body,
  });
}

const copyButton = (wrapper: ReturnType<typeof setup>) =>
  wrapper.get("[aria-label='G-code をコピー']");
const status = (wrapper: ReturnType<typeof setup>) => wrapper.get("[aria-live=polite]").text();

beforeEach(() => {
  writeText.mockReset().mockResolvedValue();
  vi.stubGlobal("navigator", { clipboard: { writeText } });
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("案内", () => {
  it("行と、止まる高さを出す", () => {
    const wrapper = setup();
    expect(wrapper.get("h2").text()).toContain("色替えの G-code");
    expect(wrapper.get("code").text()).toBe(gcode);
    expect(wrapper.get("p").text()).toBe(
      "高さ 2.8 mm の層の前で一時停止し、フィラメントを交換できます",
    );
    wrapper.unmount();
  });

  it.each([
    { props: { needed: false }, want: "多色で印刷するときは不要です" },
    { props: { needed: false, none: true }, want: "多色で印刷するときは不要です" },
    { props: { none: true }, want: "色替えの高さが決まると、ここに表示されます" },
    { props: { none: true, filled: false }, want: "画像か文字を追加すると、ここに表示されます" },
  ])("$props なら、行の代わりに「$want」", ({ props, want }) => {
    const wrapper = setup(props);
    expect(wrapper.find("code").exists()).toBe(false);
    expect(wrapper.find("[aria-label='G-code をコピー']").exists()).toBe(false);
    expect(wrapper.findAll("p").map((p) => p.text())).toStrictEqual([want]);
    wrapper.unmount();
  });

  it.each([true, false])("止まらないことがあると知らせるのは、薄い（%s）とき", (thin) => {
    const wrapper = setup({ thin });
    expect(wrapper.text().includes("この行でも一時停止しないことがあります")).toBe(thin);
    wrapper.unmount();
  });
});

describe("コピー", () => {
  it("行をコピーしたと知らせ、行が変わったら知らせを消す", async () => {
    const wrapper = setup();
    expect(status(wrapper)).toBe("");
    await copyButton(wrapper).trigger("click");
    await flushPromises();
    expect(writeText.mock.calls).toStrictEqual([[gcode]]);
    expect(status(wrapper)).toBe("コピーしました");
    await wrapper.setProps({ change: { ...change, gcode: "b" } });
    expect(status(wrapper)).toBe("");
    wrapper.unmount();
  });

  it.each([
    { name: "断られた", arrange: () => writeText.mockRejectedValue(new Error("denied")) },
    { name: "使えない", arrange: () => vi.stubGlobal("navigator", {}) },
  ])("$name ときは、行を選んで手動でコピーできるようにする", async ({ arrange }) => {
    arrange();
    const wrapper = setup();
    await copyButton(wrapper).trigger("click");
    await flushPromises();
    expect(status(wrapper)).toBe(failed);
    const { element } = wrapper.get("code");
    expect(document.activeElement).toBe(element);
    expect(getSelection()?.toString()).toBe(gcode);
    wrapper.unmount();
  });

  it("結果が古いあいだはコピーしない", async () => {
    const wrapper = setup({ ready: false });
    const button = copyButton(wrapper);
    expect(button.attributes("aria-disabled")).toBe("true");
    await button.trigger("click");
    await flushPromises();
    expect(writeText).not.toHaveBeenCalled();
    expect(status(wrapper)).toBe("");
    wrapper.unmount();
  });

  it("コピーが終わる前に行が変わったら、コピーしたとは言わない", async () => {
    const { promise, resolve } = Promise.withResolvers<string>();
    writeText.mockImplementation(async () => {
      await promise;
    });
    const wrapper = setup();
    await copyButton(wrapper).trigger("click");
    await wrapper.setProps({ change: { ...change, gcode: "b" } });
    resolve("");
    await flushPromises();
    expect(status(wrapper)).toBe("");
    wrapper.unmount();
  });
});
