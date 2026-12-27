// @vitest-environment happy-dom

import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import ColorPicker from "../../src/components/ColorPicker.vue";
import { colorChoices, defaultColors } from "../../src/model/plateColor";

function setup() {
  const wrapper = mount(ColorPicker, { props: { colors: defaultColors } });
  const row = (i: number) => {
    const group = wrapper.findAll("[role=radiogroup]")[i];
    if (!group) {
      throw new Error(`${i} 行目がない`);
    }
    return group;
  };
  const checked = (i: number) =>
    row(i)
      .findAll<HTMLInputElement>("input")
      .filter((r) => r.element.checked)
      .map((r) => r.attributes("aria-label"));
  return { wrapper, row, checked };
}

describe("色", () => {
  it.each([
    { index: 0, label: "土台の色", now: "白", key: "base" },
    { index: 1, label: "ロゴ・文字の色", now: "青", key: "raised" },
  ])("$label は $now から始まり、選ぶとその色だけを変える", async ({ index, label, now, key }) => {
    const { wrapper, row, checked } = setup();
    expect(row(index).attributes("aria-label")).toBe(label);
    expect(checked(index)).toStrictEqual([now]);
    expect(
      row(index)
        .findAll("input")
        .map((r) => r.attributes("aria-label")),
    ).toStrictEqual(colorChoices.map(({ name }) => name));
    await row(index).get("input[aria-label=赤]").setValue();
    const colors = { ...defaultColors, [key]: "#c8372d" };
    expect(wrapper.emitted("update:colors")).toStrictEqual([[colors]]);
    await wrapper.setProps({ colors });
    expect(checked(index)).toStrictEqual(["赤"]);
  });

  it("土台と盛り上げは、別々に選べる", () => {
    const { row } = setup();
    const names = [0, 1].map(
      (i) =>
        new Set(
          row(i)
            .findAll("input")
            .map((r) => r.attributes("name")),
        ),
    );
    expect(names.map((n) => n.size)).toStrictEqual([1, 1]);
    expect(names[0]).not.toStrictEqual(names[1]);
  });
});
