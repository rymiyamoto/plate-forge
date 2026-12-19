// @vitest-environment happy-dom
import { describe, expect, it, vi } from "vitest";
import { ref } from "vue";
import { mount } from "@vue/test-utils";
import type { GenerateResult } from "../src/core/types";

const core = vi.hoisted(() => ({}) as Record<string, unknown>);

vi.mock("../src/composables/useCore", () => ({ useCore: () => core }));

async function setup(stale: boolean) {
  const result: GenerateResult = { parts: [], warnings: ["svg_not_supported"] };
  Object.assign(core, {
    version: ref("v"),
    result: ref(result),
    error: ref(),
    fatal: ref(),
    stale: ref(stale),
    busy: ref(false),
    loadedBytes: ref(),
    generate: vi.fn(),
    retry: vi.fn(),
  });
  const { default: App } = await import("../src/App.vue");
  return mount(App, { global: { stubs: { PlatePreview: true } } });
}

describe("警告", () => {
  it("最新の結果なら出す", async () => {
    const wrapper = await setup(false);
    expect(wrapper.find(".warnings").exists()).toBe(true);
  });

  it("前の入力の結果を出しているあいだは隠す", async () => {
    const wrapper = await setup(true);
    expect(wrapper.find(".warnings").exists()).toBe(false);
  });
});

describe("入力欄", () => {
  it("平面の大きさは横と縦、厚みは土台と盛り上げで書く", async () => {
    const wrapper = await setup(false);
    const labels = wrapper.findAll("label").map((l) => l.text());
    expect(labels).toEqual(["横 (mm)", "縦 (mm)", "土台の厚さ (mm)", "盛り上げ (mm)"]);
  });
});
