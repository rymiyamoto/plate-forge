// @vitest-environment happy-dom

import { mount } from "@vue/test-utils";
import { ElOption, ElSelect } from "element-plus";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import NumberField from "../../src/components/NumberField.vue";
import TextEditor from "../../src/components/TextEditor.vue";
import { rangeOf } from "../../src/model/plateRange";
import { stubPointer } from "../support/pointer.ts";

function setup(hasText = true) {
  return mount(TextEditor, {
    props: { text: "あ", textMm: 10, font: "mplusRounded1c", hasText },
  });
}

beforeEach(() => stubPointer(false));

afterEach(() => vi.unstubAllGlobals());

describe("文字", () => {
  it("今の値を出し、渡された値が変わったら欄も変える", async () => {
    const wrapper = setup();
    expect(wrapper.get("h2").text()).toBe("文字");
    expect(wrapper.get("textarea").attributes("aria-label")).toBe("文字");
    expect(wrapper.get("textarea").element.value).toBe("あ");
    await wrapper.setProps({ text: "い" });
    expect(wrapper.get("textarea").element.value).toBe("い");
  });

  it("改行もそのまま知らせる", () => {
    const wrapper = setup();
    wrapper.get("textarea").element.value = "あ\nい";
    wrapper.get("textarea").element.dispatchEvent(new Event("input"));
    expect(wrapper.emitted("update:text")).toStrictEqual([["あ\nい"]]);
  });

  it("変換を確定するまでは知らせない", async () => {
    const wrapper = setup();
    const area = wrapper.get("textarea");
    await area.trigger("compositionstart");
    area.element.value = "にほん";
    await area.trigger("input");
    expect(wrapper.emitted("update:text")).toBeUndefined();
    area.element.value = "日本";
    await area.trigger("compositionend");
    await vi.waitFor(() => expect(wrapper.emitted("update:text")).toStrictEqual([["日本"]]));
  });
});

describe("フォントと大きさ", () => {
  it("文字がないあいだは出さない", () => {
    const wrapper = setup(false);
    expect(wrapper.findComponent(ElSelect).exists()).toBe(false);
    expect(wrapper.findComponent(NumberField).exists()).toBe(false);
  });

  it("フォントを名前で選べる", () => {
    const wrapper = setup();
    const select = wrapper.getComponent(ElSelect);
    expect(select.props("modelValue")).toBe("mplusRounded1c");
    expect(wrapper.get("input[role=combobox]").attributes("aria-label")).toBe("フォント");
    expect(
      wrapper.findAllComponents(ElOption).map((o) => [o.props("value"), o.props("label")]),
    ).toStrictEqual([
      ["mplusRounded1c", "M PLUS Rounded 1c"],
      ["zenMaruGothic", "Zen Maru Gothic"],
      ["notoSansJp", "Noto Sans JP"],
    ]);
    select.vm.$emit("update:modelValue", "notoSansJp");
    expect(wrapper.emitted("update:font")).toStrictEqual([["notoSansJp"]]);
  });

  it("大きさを変えられる", () => {
    const wrapper = setup();
    const field = wrapper.getComponent(NumberField);
    expect(field.props()).toStrictEqual({
      modelValue: 10,
      label: "文字の大きさ",
      range: rangeOf("textMm", false),
      tip: "6 mm 以上がおすすめ",
      controls: true,
    });
    field.vm.$emit("update:modelValue", 12);
    expect(wrapper.emitted("update:textMm")).toStrictEqual([[12]]);
  });
});
