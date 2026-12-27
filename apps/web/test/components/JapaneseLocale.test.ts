// @vitest-environment happy-dom

import { flushPromises, mount } from "@vue/test-utils";
import { ElSelect } from "element-plus";
import { afterEach, beforeEach, expect, test, vi } from "vitest";
import { h } from "vue";

import HelpDrawer from "../../src/components/HelpDrawer.vue";
import JapaneseLocale from "../../src/components/JapaneseLocale.vue";
import NumberField from "../../src/components/NumberField.vue";
import { rangeOf } from "../../src/model/plateRange";
import { track, unmountAll } from "../support/mounted.ts";
import { stubPointer } from "../support/pointer.ts";

beforeEach(() => stubPointer(false));

afterEach(() => {
  unmountAll();
  vi.unstubAllGlobals();
});

const drawer = () => h(HelpDrawer, { open: true });
const number = () =>
  h(NumberField, {
    modelValue: 2.6,
    label: "土台の厚さ",
    range: rangeOf("baseMm", false),
    tip: "",
    controls: true,
  });

async function show(part: () => ReturnType<typeof h>) {
  track(mount(JapaneseLocale, { slots: { default: part }, attachTo: document.body }));
  await flushPromises();
}

test.each([
  { name: "ヘルプの閉じるボタン", part: drawer, at: ".el-drawer__close-btn", want: "閉じる" },
  { name: "数字の欄の −", part: number, at: ".el-input-number__decrease", want: "減らす" },
  { name: "数字の欄の ＋", part: number, at: ".el-input-number__increase", want: "増やす" },
])("$name の読み上げの名前は「$want」", async ({ part, at, want }) => {
  await show(part);
  expect(document.querySelector(at)?.getAttribute("aria-label")).toBe(want);
});

test("上書きしていない文言は、Element Plus の日本語のまま出す", async () => {
  await show(() => h(ElSelect));
  expect(document.querySelector(".el-select__placeholder")?.textContent).toBe("選択してください");
});
