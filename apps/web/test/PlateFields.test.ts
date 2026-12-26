// @vitest-environment happy-dom

import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";
import { nextTick, reactive } from "vue";

import PlateFields from "../src/components/PlateFields.vue";
import { defaultParams } from "../src/model/plate";

function setup() {
  const params = reactive({ ...defaultParams });
  const wrapper = mount(PlateFields, { props: { modelValue: params } });
  const checked = () =>
    wrapper
      .findAll<HTMLInputElement>("input[type=radio]")
      .filter((r) => r.element.checked)
      .map((r) => r.element.value);
  return { params, wrapper, checked };
}

describe("プレートの大きさ", () => {
  it("小・中・大を 1 つのまとまりで出し、最初は大を選んでいる", () => {
    const { wrapper, checked } = setup();
    const group = wrapper.get("fieldset");
    expect(group.get("legend").text()).toBe("プレートの大きさ");
    expect(group.findAll("label").map((l) => l.text())).toStrictEqual([
      "小 100 × 100 mm",
      "中 130 × 130 mm",
      "大 160 × 160 mmA1 mini 向けの最大級",
    ]);
    expect(new Set(group.findAll("input").map((r) => r.attributes("name")))).toStrictEqual(
      new Set(["plateSize"]),
    );
    expect(checked()).toStrictEqual(["160"]);
  });

  it.each([100, 130, 160])("%d mm を選ぶと、横と縦だけが変わる", async (mm) => {
    const { params, wrapper, checked } = setup();
    Object.assign(params, { widthMm: 50, heightMm: 60 });
    await nextTick();
    expect(checked()).toStrictEqual([]);
    await wrapper.get(`input[type=radio][value="${mm}"]`).setValue();
    expect(params).toStrictEqual({ ...defaultParams, widthMm: mm, heightMm: mm });
    for (const key of ["widthMm", "heightMm"]) {
      expect(wrapper.get<HTMLInputElement>(`input[name=${key}]`).element.value).toBe(String(mm));
    }
    expect(checked()).toStrictEqual([String(mm)]);
  });

  it.each([
    { name: "widthMm", value: "161" },
    { name: "heightMm", value: "159" },
    { name: "widthMm", value: "" },
    { name: "heightMm", value: "0" },
  ])("$name を「$value」にすると選択が外れ、戻すと大に戻る", async ({ name, value }) => {
    const { wrapper, checked } = setup();
    const input = wrapper.get(`input[name=${name}]`);
    await input.setValue(value);
    expect(checked()).toStrictEqual([]);
    await input.setValue("160");
    expect(checked()).toStrictEqual(["160"]);
  });
});
