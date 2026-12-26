// @vitest-environment happy-dom

import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, test, vi } from "vitest";
import { nextTick, ref } from "vue";

import type { Core } from "../src/composables/useCore";
import { fonts } from "../src/model/font";
import type { GenerateResult } from "../src/model/plate";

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
    textOmitted: ref(false),
    current: ref(true),
    exportable: ref(true),
    exporting: ref<string>(),
    exportError: ref<string>(),
    exportFile: vi.fn<Core["exportFile"]>(),
    generate: vi.fn<Core["generate"]>(),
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
    {
      code: "exceeds_bed",
      want: "プレートが A1 mini のベッド（180 mm）より大きいです。スタンド用のタブを付けるときは、縦に 10 mm を足した大きさで見ます",
    },
    { code: "base_too_thin", want: "土台の厚さが推奨の 2.4〜3.0 mm より薄いです" },
    { code: "base_too_thick", want: "土台の厚さが推奨の 2.4〜3.0 mm より厚いです" },
    {
      code: "svg_multiple_colors",
      want: "SVG の色の違いは反映しません。白は土台のまま残し、ほかの色はどれも同じ 1 色で盛り上げます",
    },
    {
      code: "svg_style_element",
      want: "SVG の <style> は読めません。色や形が違うときは、スタイルを要素の属性にして書き出してください",
    },
    {
      code: "svg_stroke_only",
      want: "線だけの図形と、白い塗りに付いた線は省きました。線をアウトライン化して（塗りのパスにして）ください",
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
      want: "読めない画像は省きました。読めるのは、SVG に埋め込んだ PNG だけです。PNG を埋め込むか、トレースしてパスにしてください",
    },
    {
      code: "svg_image_too_large",
      want: "画像が大きすぎるか細かすぎるので省きました。画像を縮めるか、白と黒だけの絵にしてください",
    },
    {
      code: "svg_image_tones",
      want: "2 色以上か濃淡のある画像は、濃い所をどれも同じ 1 色で盛り上げ、薄い所は土台のまま残します。形が違うときは、盛り上げる所を黒、残す所を白にした画像を埋め込んでください",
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
      want: "ロゴにできる塗りの図形がないか、画像の濃い所が細かい点や薄い線だけか、白い塗りですべて隠れているか、プレートが小さすぎてつぶれるため、ロゴは載せていません。塗りのパスを SVG の表示範囲（viewBox）の中で白い塗りより手前に置くか、画像の濃い所を太くするか、プレートを大きくしてください",
    },
    {
      code: "image_tones",
      want: "2 色以上か濃淡のある画像です。盛り上げる所はどれも同じ 1 色になり、接した色の境目は出ません。盛り上がらない色があるかもしれません。形が違うときは「盛り上げる所」を切り替えるか、盛り上げる所を黒、残す所を白にした画像にしてください",
    },
    {
      code: "image_no_shapes",
      want: "画像がすべて透明か、盛り上げる所がないか、細かい点や薄い線だけか、プレートが小さすぎてつぶれるため、ロゴは載せていません。「盛り上げる所」を切り替えるか、絵を太くするか、プレートを大きくしてください",
    },
    {
      code: "base_off_layers",
      want: "土台の厚さが層の境目にそろわないので、色の境目がずれます。土台の厚さから初層の高さを引いた値が、積層ピッチで割り切れるようにしてください（例: 初層もピッチも 0.2 mm なら 2.4・2.6・2.8 mm）",
    },
    {
      code: "base_below_first_layer",
      want: "土台が初層より薄いので、色の境目がずれます。土台の厚さを初層の高さ以上にしてください",
    },
    {
      code: "raise_below_layer",
      want: "盛り上げが積層ピッチより薄いので、ロゴや文字が 1 層も刷られないことがあります。盛り上げを積層ピッチ以上にしてください（目安は 1.6 mm）",
    },
    {
      code: "tab_too_thick",
      want: "スタンド用のタブが厚く、台座のスロット（3.4 mm）に入らない見込みです。土台の厚さを 2.4〜3.2 mm にしてください",
    },
    {
      code: "tab_too_loose",
      want: "スタンド用のタブが薄く、台座のスロット（3.4 mm）に差してもぐらつく見込みです。土台の厚さを 2.4〜3.2 mm にしてください",
    },
    {
      code: "text_missing_glyphs",
      want: "選んだフォントにない文字は省きました（絵文字など）。別のフォントを選ぶか、ほかの文字に替えてください",
    },
    {
      code: "text_variation_ignored",
      want: "異体字の指定は反映できないので、普通の字形にしました。思った形と違うかもしれないので、プレビューで確かめてください",
    },
    {
      code: "text_no_shapes",
      want: "文字の形がないか、プレートが小さすぎてつぶれるため、文字は載せていません。別の文字にするか、プレートを大きくしてください",
    },
    {
      code: "text_shrunk",
      want: "指定の大きさでは入りきらないので、文字を縮めました。改行するか、文字を減らすか、文字の大きさを下げるか、プレートを大きくしてください",
    },
    {
      code: "text_too_small",
      want: "日本語の文字が 6 mm より小さいので、印刷でつぶれる見込みです。6 mm 以上になるよう、文字を大きくするか、減らすか、プレートを大きくしてください",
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
    { name: "widthMm", label: "横 (mm)", step: "1", value: 160 },
    { name: "heightMm", label: "縦 (mm)", step: "1", value: 160 },
    { name: "baseMm", label: "土台の厚さ (mm)", step: "0.1", value: 2.6 },
    { name: "raiseMm", label: "盛り上げ (mm)", step: "0.1", value: 1.6 },
    { name: "layerMm", label: "積層ピッチ (mm)", step: "0.02", value: 0.2 },
    { name: "firstLayerMm", label: "初層の高さ (mm)", step: "0.02", value: 0.2 },
    { name: "textMm", label: "文字の大きさ (mm)", step: "0.5", value: 10 },
  ])("$name は「$label」、刻み $step、初期値 $value", async ({ name, label, step, value }) => {
    const wrapper = await setup(false);
    const input = wrapper.get(`input[name=${name}]`);
    expect(input.element.closest("label")?.textContent?.trim()).toBe(label);
    expect(input.attributes("step")).toBe(step);
    expect((input.element as HTMLInputElement).valueAsNumber).toBe(value);
  });

  it("入力の順は横・縦・土台・盛り上げ・積層ピッチ・初層・文字", async () => {
    const wrapper = await setup(false);
    expect(wrapper.findAll("input[type=number]").map((i) => i.attributes("name"))).toStrictEqual([
      "widthMm",
      "heightMm",
      "baseMm",
      "raiseMm",
      "layerMm",
      "firstLayerMm",
      "textMm",
    ]);
  });

  it("開いたらすぐ初期値で生成し、入力を変えたら変えた値で生成する", async () => {
    const wrapper = await setup(false);
    const generate = core.generate as ReturnType<typeof vi.fn>;
    const initial = {
      widthMm: 160,
      baseMm: 2.6,
      raiseMm: 1.6,
      layerMm: 0.2,
      firstLayerMm: 0.2,
      tab: false,
      text: "",
      textMm: 10,
      logoArea: "auto",
    };
    expect(generate.mock.calls).toStrictEqual([
      [{ ...initial, heightMm: 160 }, undefined, undefined],
    ]);
    await wrapper.get("input[name=heightMm]").setValue("120");
    expect(generate.mock.lastCall).toStrictEqual([
      { ...initial, heightMm: 120 },
      undefined,
      undefined,
    ]);
  });
});

describe("エラーの再試行", () => {
  it("再試行できるエラーにはボタンを出し、押すと retry を呼ぶ", async () => {
    const wrapper = await setup(true, {
      error: ref("止めました。入力を変えるか、再試行してください"),
      retryable: ref(true),
    });
    await wrapper.get(".error button").trigger("click");
    expect(core.retry).toHaveBeenCalledTimes(1);
  });

  it("fatal のときは、再試行できても再試行のボタンは 1 つ", async () => {
    const wrapper = await setup(true, {
      fatal: ref("止まりました"),
      error: ref("止めました"),
      retryable: ref(true),
    });
    expect(wrapper.findAll(".error button")).toHaveLength(1);
  });

  it("再試行中はエラーの枠でなく、進み具合の表示に出す", async () => {
    const wrapper = await setup(true, { retrying: ref(true), busy: ref(true) });
    expect(wrapper.find("[role=alert]").exists()).toBe(false);
    expect(wrapper.find(".meta").text()).toContain("再試行しています…");
    expect(wrapper.find(".meta").text()).not.toContain("生成中");
  });

  it("入力エラーにはボタンを出さない", async () => {
    const wrapper = await setup(true, { error: ref("widthMm is out of range") });
    expect(wrapper.find(".error button").exists()).toBe(false);
  });

  it("SVG のエラーは直し方を添えて出す", async () => {
    const wrapper = await setup(true, {
      error: ref("generate: invalid svg: line 1: <svg> is not closed"),
    });
    expect(wrapper.get("[role=alert]").text()).toMatch(/^SVG を読めませんでした。/u);
  });
});

const svgFile = (text: string, name = "a.svg") => new File([text], name);

async function choose(wrapper: Awaited<ReturnType<typeof setup>>, file: File) {
  wrapper.getComponent({ name: "LogoPicker" }).vm.$emit("select", file);
  await flushPromises();
}

describe("ロゴ", () => {
  it("選ぶとそのバイト列で生成し、寸法だけ変えると同じ配列を渡し、外すと渡さない", async () => {
    const wrapper = await setup(false);
    const generate = vi.mocked(core.generate as Core["generate"]);
    await choose(wrapper, svgFile("<svg/>"));
    expect(wrapper.text()).toContain("a.svg");
    expect(generate).toHaveBeenCalledTimes(2);
    const svg = generate.mock.lastCall?.[1];
    expect(new TextDecoder().decode(svg)).toBe("<svg/>");

    await wrapper.get("input[name=widthMm]").setValue("120");
    expect(generate).toHaveBeenCalledTimes(3);
    expect(generate.mock.lastCall?.[0].widthMm).toBe(120);
    expect(generate.mock.lastCall?.[1]).toBe(svg);

    wrapper.getComponent({ name: "LogoPicker" }).vm.$emit("clear");
    await nextTick();
    expect(generate).toHaveBeenCalledTimes(4);
    expect(generate.mock.lastCall?.[1]).toBeUndefined();
  });

  it("中身が同じファイルを選び直しても、新しい配列で生成し直す", async () => {
    const wrapper = await setup(false);
    const generate = vi.mocked(core.generate as Core["generate"]);
    const file = svgFile("<svg/>");
    await choose(wrapper, file);
    const first = generate.mock.lastCall?.[1];
    await choose(wrapper, file);
    expect(generate).toHaveBeenCalledTimes(3);
    expect(generate.mock.lastCall?.[1]).toStrictEqual(first);
    expect(generate.mock.lastCall?.[1]).not.toBe(first);
  });

  it("読み終わるまでは、読んでいるファイルの名前を出す", async () => {
    const wrapper = await setup(false);
    const { promise, resolve } = Promise.withResolvers<ArrayBuffer>();
    await choose(wrapper, { name: "slow.svg", size: 1, arrayBuffer: () => promise } as File);
    expect(wrapper.get("[role=status]").text()).toBe("slow.svg を読み込んでいます…");
    resolve(new ArrayBuffer(1));
    await flushPromises();
    expect(wrapper.get("[role=status]").text()).toBe("slow.svg");
  });

  it("読めないファイルは理由を出し、生成し直さない", async () => {
    const wrapper = await setup(false);
    await choose(wrapper, svgFile("", "empty.svg"));
    expect(wrapper.get("[role=alert]").text()).toContain("empty.svg は空のファイルです");
    expect(core.generate).toHaveBeenCalledTimes(1);
  });
});

describe("盛り上げる所", () => {
  const png = "\u0089PNG\r\n\u001A\n";
  const imageFile = (name: string) => new File([Buffer.from(png, "latin1")], name);
  const area = "select[name=logoArea]";

  it.each([
    { name: "ロゴがなければ出さない", file: undefined, shown: false },
    { name: "SVG なら出さない", file: svgFile("<svg/>"), shown: false },
    { name: "画像なら出す", file: imageFile("a.png"), shown: true },
  ])("$name", async ({ file, shown }) => {
    const wrapper = await setup(false);
    if (file) {
      await choose(wrapper, file);
    }
    expect(wrapper.find("select[name=logoArea]").exists()).toBe(shown);
  });

  it("選び直すと、選んだ見方で作り直す", async () => {
    const wrapper = await setup(false);
    const generate = vi.mocked(core.generate as Core["generate"]);
    await choose(wrapper, imageFile("a.png"));
    expect(generate).toHaveBeenCalledTimes(2);
    expect(generate.mock.lastCall?.[0].logoArea).toBe("auto");

    await wrapper.get(area).setValue("different");
    expect(generate).toHaveBeenCalledTimes(3);
    expect(generate.mock.lastCall?.[0].logoArea).toBe("different");
  });

  it.each([
    { name: "別の画像に替えたら", file: imageFile("b.png"), shown: true },
    { name: "SVG に替えたら", file: svgFile("<svg/>"), shown: false },
    { name: "外したら", file: undefined, shown: false },
  ])("$name、自動に戻して 1 回だけ作り直す", async ({ file, shown }) => {
    const wrapper = await setup(false);
    // 渡す寸法は同じ入れ物なので、呼んだ時点の値を残す
    const areas: string[] = [];
    vi.mocked(core.generate as Core["generate"]).mockImplementation((params) => {
      areas.push(params.logoArea);
    });
    await choose(wrapper, imageFile("a.png"));
    await wrapper.get(area).setValue("dark");
    if (file) {
      await choose(wrapper, file);
    } else {
      wrapper.getComponent({ name: "LogoPicker" }).vm.$emit("clear");
      await nextTick();
    }
    expect(areas).toStrictEqual(["auto", "dark", "auto"]);
    expect(wrapper.find("select[name=logoArea]").exists()).toBe(shown);
  });

  it("読めないファイルを選んでも、前の画像と選び方を残す", async () => {
    const wrapper = await setup(false);
    await choose(wrapper, imageFile("a.png"));
    await wrapper.get(area).setValue("dark");
    await choose(wrapper, new File([], "b.png"));
    expect(wrapper.get<HTMLSelectElement>(area).element.value).toBe("dark");
  });
});

describe("盛り上げが 0 mm の警告", () => {
  const text =
    "盛り上げが 0 mm なので、ロゴや文字は出ません。0.1 mm 以上で画面に出ますが、刷るには層の高さより厚くしてください（目安は 1.6 mm）";
  const bed =
    "プレートが A1 mini のベッド（180 mm）より大きいです。スタンド用のタブを付けるときは、縦に 10 mm を足した大きさで見ます";

  it.each([
    { name: "0 なら、コアの警告の後ろに出す", raise: "0", want: [bed, text] },
    { name: "0 のすぐ上なら出さない", raise: "0.01", want: [bed] },
    { name: "下限なら出さない", raise: "0.1", want: [bed] },
    { name: "0 のすぐ下なら出さない", raise: "-0.01", want: [bed] },
    { name: "空欄なら出さない", raise: "", want: [bed] },
    { name: "0 でもロゴがなければ出さない", raise: "0", logo: false, want: [bed] },
    { name: "0 でも前の入力の結果なら出さない", raise: "0", stale: true, want: [] },
    {
      name: "0 でもまだ結果がなければ出さない",
      raise: "0",
      extra: { result: ref<GenerateResult>() },
      want: [],
    },
  ])("$name", async ({ raise, logo = true, stale = false, extra = {}, want }) => {
    const wrapper = await setup(stale, extra);
    if (logo) {
      await choose(wrapper, svgFile("<svg/>"));
    }
    await wrapper.get("input[name=raiseMm]").setValue(raise);
    expect(wrapper.findAll(".warnings li").map((li) => li.text())).toStrictEqual(want);
  });
});

const buttons = (wrapper: Awaited<ReturnType<typeof setup>>) =>
  wrapper.getComponent({ name: "ExportPanel" }).findAll("button");

describe("スタンド用のタブ", () => {
  it("初めは付けず、チェックすると付けて生成し、台座を保存できるようにする", async () => {
    const wrapper = await setup(false);
    const generate = vi.mocked(core.generate as Core["generate"]);
    const input = wrapper.get<HTMLInputElement>("input[type=checkbox]");
    expect(input.element.closest("label")?.textContent?.trim()).toBe("スタンド用のタブを付ける");
    expect(input.attributes("name")).toBe("tab");
    expect(input.element.checked).toBe(false);
    expect(buttons(wrapper)).toHaveLength(2);

    await input.setValue(true);
    expect(generate).toHaveBeenCalledTimes(2);
    expect(generate.mock.lastCall?.[0].tab).toBe(true);
    await buttons(wrapper)[2]?.trigger("click");
    expect(vi.mocked(core.exportFile as Core["exportFile"]).mock.calls).toStrictEqual([
      ["stand", undefined],
    ]);

    await input.setValue(false);
    expect(generate.mock.lastCall?.[0].tab).toBe(false);
    expect(buttons(wrapper)).toHaveLength(2);
  });
});

const calls = () => vi.mocked(core.generate as Core["generate"]).mock.calls;
// 中身を読む間に、いくつもの Promise を待つ
const loaded = (wrapper: Awaited<ReturnType<typeof setup>>) =>
  vi.waitFor(() => {
    if (wrapper.text().includes("フォントを読み込んでいます…")) {
      throw new Error("waiting");
    }
  });

describe("文字", () => {
  const fetched = vi.fn<typeof fetch>();

  beforeEach(() => {
    fetched.mockReset().mockImplementation(async (url) => {
      const font = Object.values(fonts).find((f) => f.url === url);
      const bytes = new Uint8Array(font?.size ?? 0);
      bytes.set([0, 1, 0, 0]);
      return new Response(bytes);
    });
    vi.stubGlobal("fetch", fetched);
  });

  afterEach(() => vi.unstubAllGlobals());

  const urls = () => fetched.mock.calls.map(([url]) => url);

  it("文字がないあいだは、大きさとフォントを変えても、空白を入れても、取りに行かず作り直さない", async () => {
    const wrapper = await setup(false);
    await wrapper.get("input[name=textMm]").setValue("");
    await wrapper.get("select").setValue("notoSansJp");
    await wrapper.get("textarea[name=text]").setValue(" \n");
    await wrapper.get("textarea[name=text]").setValue("\u200B \u{E0100}");
    expect(calls()).toHaveLength(1);
    expect(fetched).not.toHaveBeenCalled();
  });

  it("文字を入れたら選んだフォントを読み、届いたら渡し、同じフォントなら同じ配列を使う", async () => {
    const wrapper = await setup(false);
    const area = wrapper.get("textarea[name=text]");
    await area.setValue("あ");
    expect(urls()).toStrictEqual([fonts.mplusRounded1c.url]);
    expect(calls().at(-1)?.[0].text).toBe("あ");
    expect(calls().at(-1)?.[2]).toBeUndefined();
    await loaded(wrapper);
    const font = calls().at(-1)?.[2];
    expect(font?.byteLength).toBe(fonts.mplusRounded1c.size);

    await area.setValue("あい");
    await wrapper.get("input[name=textMm]").setValue("6.5");
    expect(calls().at(-1)?.[0]).toMatchObject({ text: "あい", textMm: 6.5 });
    expect(calls().at(-1)?.[2]).toBe(font);

    await wrapper.get("select").setValue("zenMaruGothic");
    expect(calls().at(-1)?.[2]).toBeUndefined();
    await loaded(wrapper);
    expect(calls().at(-1)?.[2]?.byteLength).toBe(fonts.zenMaruGothic.size);
    await wrapper.get("select").setValue("mplusRounded1c");
    expect(calls().at(-1)?.[2]).toBe(font);
    expect(urls()).toStrictEqual([fonts.mplusRounded1c.url, fonts.zenMaruGothic.url]);

    await area.setValue("");
    expect(calls().at(-1)?.[2]).toBeUndefined();
  });

  it("フォントを読めなければ理由を出し、再試行で読む", async () => {
    fetched.mockResolvedValueOnce(new Response("", { status: 404 }));
    const wrapper = await setup(false);
    await wrapper.get("textarea[name=text]").setValue("あ");
    await loaded(wrapper);
    const alert = wrapper.get("[role=alert]");
    expect(alert.text()).toContain("（HTTP 404）");
    await alert.get("button").trigger("click");
    await loaded(wrapper);
    expect(wrapper.find("[role=alert]").exists()).toBe(false);
    expect(calls().at(-1)?.[2]?.byteLength).toBe(fonts.mplusRounded1c.size);
    expect(core.retry).not.toHaveBeenCalled();
  });

  it("盛り上げが 0 mm なら、文字だけでも知らせる", async () => {
    const wrapper = await setup(false, {}, []);
    await wrapper.get("input[name=raiseMm]").setValue("0");
    expect(wrapper.find(".warnings").exists()).toBe(false);
    await wrapper.get("textarea[name=text]").setValue("あ");
    expect(wrapper.get(".warnings").text()).toContain("ロゴや文字は出ません");
  });
});

describe("書き出し", () => {
  it.each([
    { button: 0, format: "stl" },
    { button: 1, format: "3mf" },
  ])("$format のボタンは、ロゴがなければ名前なしで、あればその名前で書き出す", async (c) => {
    const wrapper = await setup(false);
    await buttons(wrapper)[c.button]?.trigger("click");
    await choose(wrapper, svgFile("<svg/>"));
    await buttons(wrapper)[c.button]?.trigger("click");
    expect(vi.mocked(core.exportFile as Core["exportFile"]).mock.calls).toStrictEqual([
      [c.format, undefined],
      [c.format, "a.svg"],
    ]);
  });

  it("書き出せないあいだは、押しても書き出さない", async () => {
    const wrapper = await setup(false, { exportable: ref(false) });
    await buttons(wrapper)[0]?.trigger("click");
    expect(core.exportFile).not.toHaveBeenCalled();
  });

  it.each([
    { name: "そのまま", error: "止めました", want: /^止めました$/u },
    {
      name: "SVG のエラーは直し方を添えて",
      error: "generate: invalid svg: line 1: <svg> is not closed",
      want: /^SVG を読めませんでした。/u,
    },
  ])("失敗を$name出す", async ({ error, want }) => {
    const wrapper = await setup(false, { exportError: ref(error) });
    expect(wrapper.get("[role=alert]").text()).toMatch(want);
  });

  it("書き出しているファイルの名前を出す", async () => {
    const wrapper = await setup(false, { exporting: ref("ring.stl") });
    expect(wrapper.text()).toContain("ring.stl を書き出しています…");
  });
});

describe("色替えの案内", () => {
  const withLogo: GenerateResult = {
    parts: [],
    warnings: [],
    colorChange: { heightMm: 2.8, gcode: "GCODE" },
  };

  it.each([
    { name: "色を替える結果なら出す", result: withLogo, stale: false, shown: true },
    { name: "前の入力の結果なら隠す", result: withLogo, stale: true, shown: false },
    {
      name: "色を替えない結果なら出さない",
      result: { parts: [], warnings: [] },
      stale: false,
      shown: false,
    },
    { name: "まだ結果がなければ出さない", result: undefined, stale: false, shown: false },
    {
      name: "文字を抜いた結果なら出さない",
      result: withLogo,
      stale: false,
      omitted: true,
      shown: false,
    },
  ])("$name", async ({ result, stale, omitted = false, shown }) => {
    const wrapper = await setup(stale, { result: ref(result), textOmitted: ref(omitted) });
    expect(wrapper.find("textarea[readonly]").exists()).toBe(shown);
    expect(wrapper.text().includes("プライムタワー")).toBe(shown);
  });

  it.each([
    { warnings: [], thin: false },
    { warnings: ["base_off_layers"], thin: false },
    { warnings: ["base_off_layers", "raise_below_layer"], thin: true },
  ])("警告が $warnings なら、盛り上げが薄いかは $thin", async ({ warnings, thin }) => {
    const wrapper = await setup(false, { result: ref({ ...withLogo, warnings }) });
    expect(wrapper.getComponent({ name: "ColorChangeGuide" }).props("thin")).toBe(thin);
  });

  it.each([true, false])(
    "高さと行を渡し、写せるかは結果が最新か（%s）で決める",
    async (current) => {
      const wrapper = await setup(false, { result: ref(withLogo), current: ref(current) });
      expect(wrapper.getComponent({ name: "ColorChangeGuide" }).props()).toStrictEqual({
        heightMm: 2.8,
        thin: false,
        gcode: "GCODE",
        ready: current,
      });
    },
  );
});

test("配信しているソフトウェアの著作権表示へのリンクを、別のタブで開く", async () => {
  const wrapper = await setup(false);
  const link = wrapper.get(".meta a");
  expect(link.attributes()).toMatchObject({
    href: "/THIRD_PARTY_LICENSES.txt",
    target: "_blank",
  });
  expect(link.text()).toBe("使っているソフトウェアのライセンス");
});
