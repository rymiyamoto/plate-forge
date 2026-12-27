// @vitest-environment happy-dom

import { mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import NumberField from "../../src/components/NumberField.vue";
import ScaleFigure from "../../src/components/ScaleFigure.vue";
import SizePicker from "../../src/components/SizePicker.vue";
import { defaultParams } from "../../src/model/plate";
import type { PlateParams } from "../../src/model/plate";
import { stubPointer } from "../support/pointer.ts";

function setup(params: Partial<PlateParams> = {}) {
  const wrapper = mount(SizePicker, {
    props: {
      params: { ...defaultParams, ...params },
      onChange: (change: Partial<PlateParams>) =>
        wrapper.setProps({ params: { ...wrapper.props("params"), ...change } }),
    },
  });
  const radios = () => wrapper.findAll<HTMLInputElement>("input[type=radio]");
  const chosen = () => radios().findIndex((r) => r.element.checked);
  const fields = () =>
    wrapper.findAllComponents(NumberField).map((f) => [f.props("label"), f.props("tip")]);
  const choose = (i: number) => radios()[i]?.setValue();
  return { wrapper, chosen, fields, choose };
}

beforeEach(() => stubPointer(false));

afterEach(() => vi.unstubAllGlobals());

describe("選ぶ", () => {
  it("小・中・大・自由を 1 つのまとまりで出す", () => {
    const { wrapper } = setup();
    const group = wrapper.get("[role=radiogroup]");
    expect(group.attributes("aria-label")).toBe("サイズ");
    expect(
      group.findAll("label").map((l) => [l.get("b").text(), l.get("small").text()]),
    ).toStrictEqual([
      ["小", "100 mm"],
      ["中", "130 mm"],
      ["大", "160 mm"],
      ["自由", "mm で指定"],
    ]);
  });

  it.each([
    { index: 0, mm: 100, like: "CD ケースよりひとまわり小さい" },
    { index: 1, mm: 130, like: "CD ケースと同じくらい" },
    { index: 2, mm: 160, like: "CD ケースよりひとまわり大きい" },
  ])("$mm mm を選ぶと、横と縦だけを変えて比べを添える", async ({ index, mm, like }) => {
    const { wrapper, chosen, fields, choose } = setup({ widthMm: 50, heightMm: 60 });
    expect(chosen()).toBe(3);
    await choose(index);
    expect(wrapper.emitted("change")).toStrictEqual([[{ widthMm: mm, heightMm: mm }]]);
    expect(chosen()).toBe(index);
    expect(fields()).toStrictEqual([]);
    expect(wrapper.get(".hint").text()).toBe(`横 ${mm} × 縦 ${mm} mm${like}`);
    expect(wrapper.find(".hint br").exists()).toBe(true);
  });

  it("自由を選ぶと今の寸法のまま知らせ、小・中・大と同じ寸法になっても自由のまま", async () => {
    const { wrapper, chosen, fields, choose } = setup({ widthMm: 130, heightMm: 130 });
    expect(chosen()).toBe(1);
    expect(fields()).toStrictEqual([]);
    await choose(3);
    expect(wrapper.emitted("change")).toStrictEqual([[{ widthMm: 130, heightMm: 130 }]]);
    expect(chosen()).toBe(3);
    await wrapper.setProps({ params: { ...defaultParams, widthMm: 100, heightMm: 100 } });
    expect(chosen()).toBe(3);
    expect(wrapper.get(".hint").text()).toBe("横と縦を自由に指定できます");
    await choose(0);
    expect(chosen()).toBe(0);
  });
});

describe("自由な寸法", () => {
  it.each([
    { tab: false, tip: "最大 180", max: 180 },
    { tab: true, tip: "最大 170（タブの分を除く）", max: 170 },
  ])("タブが $tab なら、縦は $tip", ({ tab, tip, max }) => {
    const { wrapper, fields } = setup({ widthMm: 101, heightMm: 102, tab });
    expect(fields()).toStrictEqual([
      ["横", "最大 180"],
      ["縦", tip],
    ]);
    const [width, height] = wrapper.findAllComponents(NumberField);
    expect(width?.props()).toMatchObject({ modelValue: 101, controls: false });
    expect(width?.props("range").max).toBe(180);
    expect(height?.props()).toMatchObject({ modelValue: 102, controls: false });
    expect(height?.props("range").max).toBe(max);
  });

  it("横と縦を別々に変える", () => {
    const { wrapper } = setup({ widthMm: 101, heightMm: 102 });
    const [width, height] = wrapper.findAllComponents(NumberField);
    width?.vm.$emit("update:modelValue", 90);
    height?.vm.$emit("update:modelValue", 80);
    expect(wrapper.emitted("change")).toStrictEqual([[{ widthMm: 90 }], [{ heightMm: 80 }]]);
  });
});

describe("大きさの比べ", () => {
  it("描いたものを読み上げの名前で伝え、寸法を文字で添える", () => {
    const wrapper = mount(ScaleFigure, { props: { widthMm: 160, heightMm: 80 } });
    const svg = wrapper.get("svg");
    expect(svg.attributes("role")).toBe("img");
    expect(svg.attributes("aria-label")).toBe("プレート・CD・文庫本を同じ縮尺で並べた図");
    expect(svg.attributes("viewBox")).toBe("0 -1 228 74");
    expect(wrapper.findAll("rect")).toHaveLength(3);
    expect(wrapper.findAll(".plate")).toHaveLength(1);
    expect(Number(wrapper.get(".plate").attributes("width"))).toBeCloseTo(72);
    expect(Number(wrapper.get(".plate").attributes("height"))).toBeCloseTo(36);
    expect(wrapper.findAll("figcaption span").map((s) => s.text())).toStrictEqual([
      "プレート160 × 80",
      "CD直径 120",
      "文庫本105 × 148",
      "同じ縮尺、単位は mm",
    ]);
  });
});
