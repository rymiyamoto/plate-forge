// @vitest-environment happy-dom

import { mount } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";
import { ref } from "vue";

import type { useCore } from "../src/composables/useCore";
import type { GenerateResult, PlateParams } from "../src/core/types";

const core = vi.hoisted(() => ({}) as Record<string, unknown>);

vi.mock(import("../src/composables/useCore"), () => ({
  // 使う値だけを setup で入れる
  useCore: () => core as unknown as ReturnType<typeof useCore>,
}));

async function setup(stale: boolean, extra: Record<string, unknown> = {}) {
  const result: GenerateResult = { parts: [], warnings: ["svg_not_supported"] };
  Object.assign(core, {
    version: ref("v"),
    result: ref(result),
    error: ref<string>(),
    fatal: ref<string>(),
    stale: ref(stale),
    busy: ref(false),
    retryable: ref(false),
    retrying: ref(false),
    loadedBytes: ref<number>(),
    generate: vi.fn<(params: PlateParams) => void>(),
    retry: vi.fn<() => void>(),
    ...extra,
  });
  const { default: App } = await import("../src/App.vue");
  return mount(App, { global: { stubs: { PlatePreview: true } } });
}

describe("警告", () => {
  it.each([
    { name: "最新の結果なら出す", stale: false, shown: true },
    { name: "前の入力の結果を出しているあいだは隠す", stale: true, shown: false },
  ])("$name", async ({ stale, shown }) => {
    const wrapper = await setup(stale);
    expect(wrapper.find(".warnings").exists()).toBe(shown);
  });
});

describe("入力欄", () => {
  it("平面の大きさは横と縦、厚みは土台と盛り上げで書く", async () => {
    const wrapper = await setup(false);
    const labels = wrapper.findAll("label").map((l) => l.text());
    expect(labels).toStrictEqual(["横 (mm)", "縦 (mm)", "土台の厚さ (mm)", "盛り上げ (mm)"]);
  });
});

describe("エラーの再試行", () => {
  it("再試行できるエラーにはボタンを出し、押すと retry を呼ぶ", async () => {
    const wrapper = await setup(true, {
      error: ref("止めました。入力を変えるか、再試行してください"),
      retryable: ref(true),
    });
    await wrapper.get("button").trigger("click");
    expect(core.retry).toHaveBeenCalledTimes(1);
  });

  it("fatal のときは、再試行できても再試行のボタンは 1 つ", async () => {
    const wrapper = await setup(true, {
      fatal: ref("止まりました"),
      error: ref("止めました"),
      retryable: ref(true),
    });
    expect(wrapper.findAll("button")).toHaveLength(1);
  });

  it("再試行中はエラーの枠でなく、進み具合の表示に出す", async () => {
    const wrapper = await setup(true, { retrying: ref(true), busy: ref(true) });
    expect(wrapper.find("[role=alert]").exists()).toBe(false);
    expect(wrapper.find(".meta").text()).toContain("再試行しています…");
    expect(wrapper.find(".meta").text()).not.toContain("生成中");
  });

  it("入力エラーにはボタンを出さない", async () => {
    const wrapper = await setup(true, { error: ref("widthMm is out of range") });
    expect(wrapper.find("button").exists()).toBe(false);
  });
});
