// @vitest-environment happy-dom

import { mount } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";
import { ref } from "vue";

import type { useCore } from "../src/composables/useCore";
import type { GenerateResult, PlateParams } from "../src/core/types";

const core = vi.hoisted(() => ({}) as Record<string, unknown>);

vi.mock(import("../src/composables/useCore"), () => ({
  // 使う値だけを setup で入れる
  useCore: () => core as ReturnType<typeof useCore>,
}));

async function setup(
  stale: boolean,
  extra: Record<string, unknown> = {},
  warnings = ["svg_not_supported"],
) {
  const result: GenerateResult = { parts: [], warnings };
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
  // 定数（初期値や警告の文言）も読み込み直し、ミューテーションテストの変異をテストごとに効かせる
  vi.resetModules();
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

  // 文言はコアの警告のコードに合わせて画面が持つ
  it.each([
    { code: "exceeds_bed", want: "プレートが A1 mini のベッド（180 mm）より大きいです" },
    { code: "base_too_thin", want: "土台の厚さが推奨の 2.4〜3.0 mm より薄いです" },
    { code: "base_too_thick", want: "土台の厚さが推奨の 2.4〜3.0 mm より厚いです" },
    {
      code: "svg_not_supported",
      want: "ロゴ（SVG）の押し出しにはまだ対応していないため、土台だけを作りました",
    },
    { code: "unknown_code", want: "unknown_code" },
  ])("警告 $code は「$want」と出す", async ({ code, want }) => {
    const wrapper = await setup(false, {}, [code]);
    expect(wrapper.findAll(".warnings li").map((li) => li.text())).toStrictEqual([want]);
  });
});

describe("入力欄", () => {
  // 初期値は core/params の Default、平面の大きさは横と縦、厚みは土台と盛り上げで書く
  it.each([
    { name: "widthMm", label: "横 (mm)", step: "1", value: 170 },
    { name: "heightMm", label: "縦 (mm)", step: "1", value: 100 },
    { name: "baseMm", label: "土台の厚さ (mm)", step: "0.1", value: 2.6 },
    { name: "raiseMm", label: "盛り上げ (mm)", step: "0.1", value: 1.6 },
  ])("$name は「$label」、刻み $step、初期値 $value", async ({ name, label, step, value }) => {
    const wrapper = await setup(false);
    const input = wrapper.get(`input[name=${name}]`);
    expect(input.element.closest("label")?.textContent?.trim()).toBe(label);
    expect(input.attributes("step")).toBe(step);
    expect((input.element as HTMLInputElement).valueAsNumber).toBe(value);
  });

  it("入力の順は横・縦・土台・盛り上げ", async () => {
    const wrapper = await setup(false);
    expect(wrapper.findAll("input").map((i) => i.attributes("name"))).toStrictEqual([
      "widthMm",
      "heightMm",
      "baseMm",
      "raiseMm",
    ]);
  });

  it("開いたらすぐ初期値で生成し、入力を変えたら変えた値で生成する", async () => {
    const wrapper = await setup(false);
    const generate = core.generate as ReturnType<typeof vi.fn>;
    expect(generate.mock.calls).toStrictEqual([
      [{ widthMm: 170, heightMm: 100, baseMm: 2.6, raiseMm: 1.6 }],
    ]);
    await wrapper.get("input[name=heightMm]").setValue("120");
    expect(generate).toHaveBeenLastCalledWith({
      widthMm: 170,
      heightMm: 120,
      baseMm: 2.6,
      raiseMm: 1.6,
    });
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
