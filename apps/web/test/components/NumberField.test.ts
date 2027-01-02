// @vitest-environment happy-dom

import { mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { nextTick } from "vue";

import NumberField from "../../src/components/NumberField.vue";
import NumberPicker from "../../src/components/NumberPicker.vue";
import { selectAll } from "../../src/input/selectAll";
import { rangeOf } from "../../src/model/plateRange";
import type { NumberKey } from "../../src/model/plateRange";
import { stubPointer } from "../support/pointer.ts";

function setup(
  modelValue: number,
  key: NumberKey = "baseMm",
  { tab = false, controls = true } = {},
) {
  const wrapper = mount(NumberField, {
    props: {
      modelValue,
      label: "土台の厚さ",
      range: rangeOf(key, tab),
      tip: "おすすめ 2.4〜3.0",
      controls,
      "onUpdate:modelValue": (mm: number) => wrapper.setProps({ modelValue: mm }),
    },
    attachTo: document.body,
  });
  const input = wrapper.find("input");
  const changes = () => (wrapper.emitted("update:modelValue") ?? []).flat();
  const problem = () => wrapper.get("[aria-live=polite]").text();
  // setValue は change も起こし、欄から離れたことになる
  const type = async (text: string) => {
    input.element.value = text;
    await input.trigger("input");
    await nextTick();
  };
  // ブラウザは、Enter でも欄を離れたときでも change を起こす
  const commit = async () => {
    await input.trigger("change");
    await nextTick();
  };
  const leave = async () => {
    await commit();
    await input.trigger("blur");
    await input.trigger("focusout");
    await nextTick();
  };
  return { wrapper, input, changes, problem, type, commit, leave };
}

const press = async (button: ReturnType<ReturnType<typeof setup>["wrapper"]["get"]>) => {
  await button.trigger("mousedown");
  document.dispatchEvent(new MouseEvent("mouseup"));
  await nextTick();
};

beforeEach(() => stubPointer(false));

afterEach(() => {
  document.body.innerHTML = "";
  vi.unstubAllGlobals();
});

describe("パソコンの欄", () => {
  it("名前・おすすめ・いまの値を出し、出しただけでは知らせない", async () => {
    const { wrapper, input, changes, problem } = setup(2.6);
    await nextTick();
    expect(wrapper.get("span").text()).toMatch(/^土台の厚さ\s*mm\s*おすすめ 2\.4〜3\.0$/u);
    expect(input.attributes("aria-label")).toBe("土台の厚さ (mm)");
    expect(input.element.value).toBe("2.6");
    expect(problem()).toBe("");
    expect(changes()).toStrictEqual([]);
    expect(wrapper.findComponent(NumberPicker).exists()).toBe(false);
  });

  it.each([
    { key: "baseMm" as const, value: 2.6, mode: "decimal", shown: "2.6" },
    { key: "widthMm" as const, value: 160, mode: "numeric", shown: "160" },
    { key: "layerMm" as const, value: 0.2, mode: "decimal", shown: "0.20" },
  ])("$key には、$mode のキーボードと桁をそろえた $shown を出す", (c) => {
    const { input } = setup(c.value, c.key);
    expect(input.attributes("inputmode")).toBe(c.mode);
    expect(input.element.value).toBe(c.shown);
  });

  it.each([
    { typed: "1", want: [1] },
    { typed: "3.1", want: [3.1] },
    { typed: "２．８", want: [2.8] },
    { typed: "6", want: [6] },
  ])("「$typed」は、決めたときに $want を知らせる", async ({ typed, want }) => {
    const { input, changes, problem, type, commit } = setup(2.6);
    await type(typed);
    expect(changes()).toStrictEqual([]);
    await commit();
    expect(changes()).toStrictEqual(want);
    expect(input.element.value).toBe(want[0]?.toFixed(1));
    expect(problem()).toBe("");
    expect(input.attributes("aria-invalid")).not.toBe("true");
  });

  it.each([
    { typed: "0.9", want: "1〜6 mm で入力してください" },
    { typed: "6.1", want: "1〜6 mm で入力してください" },
    { typed: "2.65", want: "小数点以下は 1 桁までです" },
    { typed: "", want: "数字を入力してください" },
    { typed: "abc", want: "数字だけを入力してください" },
  ])("「$typed」は理由を出して知らせず、離れると元の値に戻す", async ({ typed, want }) => {
    const { wrapper, input, changes, problem, type, commit, leave } = setup(2.6);
    await type(typed);
    expect(problem()).toBe(want);
    expect(input.attributes("aria-invalid")).toBe("true");
    expect(input.attributes("aria-describedby")).toBe(
      wrapper.get("[aria-live=polite]").attributes("id"),
    );
    // Enter では、打った文字と理由を残す
    await commit();
    expect(input.element.value).toBe(typed);
    expect(problem()).toBe(want);
    await leave();
    expect(changes()).toStrictEqual([]);
    expect(problem()).toBe("");
    expect(input.attributes("aria-invalid")).toBe("false");
    expect(input.element.value).toBe("2.6");
  });

  it.each([
    { key: "widthMm", from: 160, typed: "200", kept: "160", want: [] },
    { key: "heightMm", from: 160, typed: "1000", kept: "160", want: [] },
    { key: "widthMm", from: 160, typed: "1800", kept: "160", want: [] },
    { key: "widthMm", from: 160, typed: "150", kept: "150", want: [150] },
    { key: "baseMm", from: 2.6, typed: "65", kept: "2.6", want: [] },
    { key: "baseMm", from: 2.6, typed: "3.05", kept: "2.6", want: [] },
    { key: "raiseMm", from: 1.6, typed: "10", kept: "1.6", want: [] },
    { key: "layerMm", from: 0.2, typed: "0.28", kept: "0.28", want: [0.28] },
    { key: "textMm", from: 10, typed: "65", kept: "10", want: [] },
  ] as const)(
    "$key の $from に「$typed」と 1 文字ずつ打つと、途中の桁は値にせず $want を知らせる",
    async ({ key, from, typed, kept, want }) => {
      const { input, changes, type, leave } = setup(from, key);
      for (let n = 1; n <= typed.length; n++) {
        // oxlint-disable-next-line eslint/no-await-in-loop -- 打つ順にイベントを起こす
        await type(typed.slice(0, n));
        expect(input.element.value).toBe(typed.slice(0, n));
      }
      expect(changes()).toStrictEqual([]);
      await leave();
      expect(changes()).toStrictEqual(want);
      expect(input.element.value).toBe(kept);
    },
  );

  it("打たずに離れても、値を知らせない", async () => {
    const { changes, input, leave } = setup(2.6);
    await leave();
    expect(changes()).toStrictEqual([]);
    expect(input.element.value).toBe("2.6");
  });

  it("決めずに離れても、理由を残さない", async () => {
    const { input, problem, type } = setup(2.6);
    await type("9");
    await input.trigger("focusout");
    expect(problem()).toBe("");
  });

  it("変換を確定するまでは見ない", async () => {
    const { input, changes, problem, commit } = setup(2.6);
    await input.trigger("compositionstart");
    input.element.value = "あ";
    await input.trigger("input", { isComposing: true });
    await nextTick();
    expect(problem()).toBe("");
    input.element.value = "３";
    await input.trigger("compositionend");
    await nextTick();
    expect(changes()).toStrictEqual([]);
    await commit();
    expect(changes()).toStrictEqual([3]);
  });

  it.each([
    { name: "＋", selector: ".el-input-number__increase", from: 2.6, want: [2.8] },
    { name: "−", selector: ".el-input-number__decrease", from: 2.6, want: [2.4] },
    { name: "上限の手前の＋", selector: ".el-input-number__increase", from: 5.9, want: [6] },
    { name: "下限の手前の−", selector: ".el-input-number__decrease", from: 1.1, want: [1] },
    { name: "上限の＋", selector: ".el-input-number__increase", from: 6, want: [] },
    { name: "下限の−", selector: ".el-input-number__decrease", from: 1, want: [] },
  ])("$name で $from から $want", async ({ selector, from, want }) => {
    const { wrapper, changes } = setup(from);
    await press(wrapper.get(selector));
    expect([...new Set(changes())]).toStrictEqual(want);
  });

  it("矢印キーでも動く", async () => {
    const { input, changes } = setup(2.6);
    await input.trigger("keydown", { key: "ArrowUp", code: "ArrowUp" });
    await nextTick();
    expect(changes().at(-1)).toBe(2.8);
  });

  it("打ったあとの＋は、打った値から進む", async () => {
    const { wrapper, changes, type } = setup(2.6);
    await type("3");
    await press(wrapper.get(".el-input-number__increase"));
    expect(changes()).toStrictEqual([3.2]);
  });

  it("受け付けない値を打ったあとの＋は、黙って上限に丸めず、元の値に戻す", async () => {
    const { wrapper, changes, problem, type } = setup(2.6);
    await type("99");
    await press(wrapper.get(".el-input-number__increase"));
    expect(changes()).toStrictEqual([]);
    expect(problem()).toBe("");
  });

  it("−/＋を出さないこともできる", () => {
    const { wrapper } = setup(160, "widthMm", { controls: false });
    expect(wrapper.find(".el-input-number__increase").exists()).toBe(false);
  });

  it("タブを付けて上限が下がっても、いまの値を黙って変えない", async () => {
    const { wrapper, input, changes, problem, type, commit } = setup(180, "heightMm");
    await wrapper.setProps({ range: rangeOf("heightMm", true) });
    await nextTick();
    expect(input.element.value).toBe("180");
    expect(changes()).toStrictEqual([]);
    await type("175");
    expect(problem()).toBe("20〜170 mm で入力してください");
    await type("170");
    await commit();
    expect(changes()).toStrictEqual([170]);
  });

  it("押すと、すぐ打ち替えられるよう全部を選ぶ", async () => {
    const { input } = setup(2.6);
    const select = vi.spyOn(input.element, "select");
    await nextTick();
    input.element.focus();
    await nextTick();
    await input.trigger("click");
    await input.trigger("click");
    // 触れたときと、最初に離したとき。続けて押したらカーソルを置ける
    expect(select).toHaveBeenCalledTimes(2);
  });

  it.each([
    { name: "input", target: "input", want: 1 },
    { name: "欄の余白", target: ".el-input", want: 1 },
    { name: "input のない欄", target: ".empty", want: 0 },
    { name: "欄の外", target: "p", want: 0 },
  ])("$nameに触れたら、選ぶのは $want 回", ({ target, want }) => {
    const box = document.createElement("div");
    box.innerHTML =
      '<p></p><div class="el-input"><input /></div><div class="el-input empty"></div>';
    const select = vi.spyOn(HTMLInputElement.prototype, "select");
    const element = box.querySelector(target);
    element?.addEventListener("focus", (event) => selectAll(event as FocusEvent));
    element?.dispatchEvent(new FocusEvent("focus"));
    expect(select).toHaveBeenCalledTimes(want);
    select.mockRestore();
  });
});

describe("タッチ", () => {
  it("打ち込む欄の代わりにピッカーを出し、選んだ値を知らせる", async () => {
    stubPointer(true);
    const { wrapper, changes, input } = setup(2.6);
    expect(input.exists()).toBe(false);
    const picker = wrapper.getComponent(NumberPicker);
    expect(picker.props()).toStrictEqual({
      label: "土台の厚さ",
      modelValue: 2.6,
      range: rangeOf("baseMm", false),
      tip: "おすすめ 2.4〜3.0",
    });
    picker.vm.$emit("update:modelValue", 2.8);
    await nextTick();
    expect(changes()).toStrictEqual([2.8]);
  });
});
