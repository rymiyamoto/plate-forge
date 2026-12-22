// @vitest-environment happy-dom

import { mount } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";
import { ref } from "vue";

import type { Core } from "../src/composables/useCore";
import type { GenerateResult, PlateParams } from "../src/model/plate";

const core = vi.hoisted(() => ({}) as Partial<Core>);

vi.mock(import("../src/composables/useCore"), () => ({
  // 使う値だけを setup で入れる
  useCore: () => core as Core,
}));

async function setup(
  stale: boolean,
  extra: Partial<Record<keyof Core, unknown>> = {},
  warnings = ["exceeds_bed"],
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
      code: "svg_multiple_colors",
      want: "SVG の色の違いは反映しません。ロゴは 1 色として扱います",
    },
    {
      code: "svg_style_element",
      want: "SVG の <style> は読めません。色や形が違うときは、スタイルを要素の属性にして書き出してください",
    },
    {
      code: "svg_stroke_only",
      want: "線だけの図形は省きました。線をアウトライン化して（塗りのパスにして）ください",
    },
    {
      code: "svg_use",
      want: "複製した図形（use）は省きました。シンボルやクローンの参照を解除して書き出してください",
    },
    {
      code: "svg_clip",
      want: "クリップとマスクは反映していません。形が違うときは、パスそのものを切り抜いてください",
    },
    {
      code: "svg_text",
      want: "文字は省きました。文字をアウトライン化してください",
    },
    {
      code: "svg_image",
      want: "画像は省きました。トレースしてパスにしてください",
    },
    {
      code: "svg_paint_server",
      want: "グラデーションや模様は、図形全体を塗ったものとして扱います。形が違うときは、単色の塗りのパスにしてください",
    },
    {
      code: "svg_nested_svg",
      want: "入れ子の svg の位置と大きさは反映していません。形が違うときは、入れ子を解除して書き出してください",
    },
    {
      code: "svg_entity",
      want: "SVG の中の参照（&名前;）は読めません。形が違うときは、別の設定かツールで書き出し直してください",
    },
    {
      code: "svg_root_transform",
      want: "SVG 全体にかけた変形（transform）は反映していません。向きや形が違うときは、図形のほうを変形してください",
    },
    {
      code: "svg_css_geometry",
      want: "CSS で書いた変形・位置・寸法は反映していません。形が違うときは、要素の属性にして書き出してください",
    },
    {
      code: "svg_no_shapes",
      want: "ロゴにできる塗りの図形がないか、プレートが小さすぎてつぶれるため、土台だけを作りました。塗りのパスを SVG の表示範囲（viewBox）の中に置くか、プレートを大きくしてください",
    },
    { code: "unknown_code", want: "unknown_code" },
  ])("警告 $code は「$want」と出す", async ({ code, want }) => {
    const wrapper = await setup(false, {}, [code]);
    expect(wrapper.findAll(".warnings li").map((li) => li.text())).toStrictEqual([want]);
  });
});

describe("入力欄", () => {
  // 初期値は packages/core/domain/params の Default、平面の大きさは横と縦、厚みは土台と盛り上げで書く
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
