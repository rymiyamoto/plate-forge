// @vitest-environment happy-dom

import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent, h, nextTick, ref } from "vue";

import App from "../src/App.vue";
import type { Core } from "../src/composables/useCore";
import { fonts } from "../src/model/font";
import type { Message } from "../src/model/message";
import { defaultParams } from "../src/model/plate";
import type { GenerateResult, PlateParams } from "../src/model/plate";
import { track, unmountAll } from "./support/mounted.ts";
import { stubPointer } from "./support/pointer.ts";

const core = vi.hoisted(() => ({}) as Partial<Core>);

vi.mock(import("../src/composables/useCore"), () => ({
  // 使う値だけを setup で入れる
  useCore: () => core as Core,
}));

beforeEach(() => {
  stubPointer(false);
  sessionStorage.clear();
});

afterEach(() => {
  unmountAll();
  vi.unstubAllGlobals();
});

// 3D は描かず、重ねるものだけを出す
const PlatePreview = defineComponent({
  name: "PlatePreview",
  props: ["parts", "colors", "stale", "dark"],
  setup:
    (_, { slots }) =>
    () =>
      h("div", [slots["notice"]?.(), slots["status"]?.()]),
});

async function setup(
  stale: boolean,
  extra: Partial<Record<keyof Core, unknown>> = {},
  warnings = ["exceeds_bed"],
) {
  const result: GenerateResult = { parts: [], warnings };
  Object.assign(core, {
    version: ref("v"),
    result: ref(result),
    error: ref<Message>(),
    fatal: ref<Message>(),
    stale: ref(stale),
    busy: ref(false),
    retryable: ref(false),
    retrying: ref(false),
    loadedBytes: ref<number>(),
    textOmitted: ref(false),
    current: ref(true),
    exportable: ref(true),
    exporting: ref<string>(),
    exportError: ref<Message>(),
    exportFile: vi.fn<Core["exportFile"]>(),
    generate: vi.fn<Core["generate"]>(),
    retry: vi.fn<() => void>(),
    ...extra,
  });
  return track(
    mount(App, {
      attachTo: document.body,
      // モックの transition だと、ElAlert に渡した role が中の要素に付かない
      global: { stubs: { PlatePreview, transition: false } },
    }),
  );
}

type Wrapper = Awaited<ReturnType<typeof setup>>;

const part = (wrapper: Wrapper, name: string) => wrapper.getComponent({ name });
const generate = () => vi.mocked(core.generate as Core["generate"]);
const message = (title: string): Message => ({ title, details: [] });
const alerts = (wrapper: Wrapper) =>
  wrapper.findAll("[role=alert]").map((e) => e.text().replaceAll(/\s+/gu, " "));
const svgFile = (text: string, name = "a.svg") => new File([text], name);
const png = "\u0089PNG\r\n\u001A\n";
const imageFile = (name: string) => new File([Buffer.from(png, "latin1")], name);

async function change(wrapper: Wrapper, values: Partial<PlateParams>) {
  part(wrapper, "ShapeFields").vm.$emit("change", values);
  await nextTick();
}

async function choose(wrapper: Wrapper, file: File) {
  part(wrapper, "LogoPicker").vm.$emit("select", file);
  await flushPromises();
}

async function clear(wrapper: Wrapper) {
  part(wrapper, "LogoPicker").vm.$emit("clear");
  await nextTick();
}

async function pickArea(wrapper: Wrapper, area: PlateParams["logoArea"]) {
  part(wrapper, "LogoPicker").vm.$emit("update:area", area);
  await nextTick();
}

async function write(wrapper: Wrapper, text: string) {
  part(wrapper, "TextEditor").vm.$emit("update:text", text);
  await nextTick();
}

async function openFolds(wrapper: Wrapper) {
  for (const fold of wrapper.findAll(".el-collapse-item__header")) {
    // 並べて押すと、開く動きが重なる
    // oxlint-disable-next-line eslint/no-await-in-loop -- 上のとおり、順に押す
    await fold.trigger("click");
  }
}

const notices = (wrapper: Wrapper) => wrapper.findAll(".notices li").map((li) => li.text());

describe("注意", () => {
  const bed = "プレートが A1 mini のベッド（180 mm）より大きいです";
  const notRaised = "ロゴ・文字の厚さが 0 mm のため、ロゴや文字は表示されません";

  it.each([
    { name: "最新の結果なら出す", stale: false, extra: {}, want: [bed] },
    { name: "前の入力の結果を出しているあいだは隠す", stale: true, extra: {}, want: [] },
    {
      name: "まだ結果がなければ出さない",
      stale: false,
      extra: { result: ref<GenerateResult>() },
      want: [],
    },
  ])("$name", async ({ stale, extra, want }) => {
    const wrapper = await setup(stale, extra);
    expect(notices(wrapper)).toStrictEqual(want);
  });

  it.each([
    { name: "ロゴ", fill: (w: Wrapper) => choose(w, svgFile("<svg/>")), want: [bed, notRaised] },
    { name: "文字", fill: (w: Wrapper) => write(w, "あ"), want: [bed, notRaised] },
    { name: "空白だけの文字", fill: (w: Wrapper) => write(w, " "), want: [bed] },
  ])("盛り上げが 0 mm で$nameがあれば $want", async ({ fill, want }) => {
    vi.stubGlobal("fetch", () => Promise.withResolvers<never>().promise);
    const wrapper = await setup(false);
    await change(wrapper, { raiseMm: 0 });
    expect(notices(wrapper)).toStrictEqual([bed]);
    await fill(wrapper);
    expect(notices(wrapper)).toStrictEqual(want);
  });

  it("すぐ直すを押すと、その値で生成する", async () => {
    const wrapper = await setup(false, {}, ["base_too_thin"]);
    await change(wrapper, { baseMm: 1 });
    await wrapper.get(".notices button").trigger("click");
    expect(generate().mock.lastCall?.[0]).toStrictEqual(defaultParams);
  });
});

describe("入力欄", () => {
  // 初期値は packages/core/domain/params の Default
  it("たたんだ中も含め、上から順に並べる", async () => {
    vi.stubGlobal("fetch", () => Promise.withResolvers<never>().promise);
    const wrapper = await setup(false);
    expect(wrapper.findAll("aside h2").map((h2) => h2.text().replace(/\s*\?$/u, ""))).toStrictEqual(
      ["画像", "文字", "色", "サイズ", "スタンドを付ける", "プリンター"],
    );
    expect(wrapper.findAll(".el-collapse-item__header").map((b) => b.text())).toStrictEqual([
      "厚さ (mm)",
      "積層の設定 (mm)",
    ]);
    expect(wrapper.findAll(".el-collapse-item.is-active")).toHaveLength(0);
    await write(wrapper, "あ");
    await openFolds(wrapper);
    expect(wrapper.findAll(".el-collapse-item.is-active")).toHaveLength(2);
    expect(
      wrapper
        .findAllComponents({ name: "NumberField" })
        .map((f) => [f.props("label"), f.props("modelValue"), f.props("tip"), f.props("controls")]),
    ).toStrictEqual([
      ["文字の大きさ", 10, "6 mm 以上がおすすめ", true],
      ["土台の厚さ", 2.6, "おすすめ 2.4〜3.0", true],
      ["ロゴ・文字の厚さ", 1.6, "おすすめ 1.6", true],
      ["積層ピッチ", 0.2, "おすすめ 0.2", false],
      ["1層目の高さ", 0.2, "おすすめ 0.2", false],
    ]);
  });

  it("開いたらすぐ初期値で生成し、入力を変えたら変えた値で生成する", async () => {
    const wrapper = await setup(false);
    expect(generate().mock.calls).toStrictEqual([
      [{ ...defaultParams, heightMm: 160, widthMm: 160 }, undefined, undefined],
    ]);
    await openFolds(wrapper);
    const fields = wrapper.findAllComponents({ name: "NumberField" });
    for (const [i, mm] of [2.8, 2, 0.28, 0.32].entries()) {
      fields[i]?.vm.$emit("update:modelValue", mm);
    }
    part(wrapper, "SizePicker").vm.$emit("change", { widthMm: 100, heightMm: 120 });
    await nextTick();
    expect(generate()).toHaveBeenCalledTimes(2);
    expect(generate().mock.lastCall).toStrictEqual([
      {
        ...defaultParams,
        widthMm: 100,
        heightMm: 120,
        baseMm: 2.8,
        raiseMm: 2,
        layerMm: 0.28,
        firstLayerMm: 0.32,
      },
      undefined,
      undefined,
    ]);
  });

  it("色は 3D に渡すだけで、生成し直さない", async () => {
    const wrapper = await setup(false);
    const view = part(wrapper, "PlatePreview");
    expect(view.props("colors")).toStrictEqual({ base: "#f2f2f2", raised: "#2b6cb0" });
    const colors = { base: "#2a2d31", raised: "#e9b824" };
    part(wrapper, "ColorPicker").vm.$emit("update:colors", colors);
    await nextTick();
    expect(view.props("colors")).toStrictEqual(colors);
    expect(part(wrapper, "ColorPicker").props("colors")).toStrictEqual(colors);
    expect(generate()).toHaveBeenCalledTimes(1);
  });
});

describe("3D", () => {
  it.each([
    { name: "結果があれば形を渡す", result: { parts: [], warnings: [] }, stale: true },
    { name: "まだなければ空で渡す", result: undefined, stale: false },
  ])("$name", async ({ result, stale }) => {
    const wrapper = await setup(stale, { result: ref(result) });
    expect(part(wrapper, "PlatePreview").props()).toMatchObject({ parts: [], stale });
  });

  it.each([
    { name: "何もしていない", extra: {}, status: "", busy: false },
    { name: "生成中", extra: { busy: ref(true) }, status: "", busy: true },
    {
      name: "読み込みの始め",
      extra: { version: ref<string>() },
      status: "準備しています…",
      busy: false,
    },
    {
      name: "読み込みの途中で、入力が待っている",
      extra: { version: ref<string>(), loadedBytes: ref(1024 * 300 + 600), busy: ref(true) },
      status: "準備しています…（301 KiB）",
      busy: false,
    },
    {
      name: "読み込めずに止まった",
      extra: { version: ref<string>(), fatal: ref(message("止まりました")) },
      status: "",
      busy: false,
    },
    {
      name: "再試行中",
      extra: { retrying: ref(true), busy: ref(true) },
      status: "再試行しています…",
      busy: false,
    },
  ])("$nameなら、状態は「$status」、生成中は $busy", async ({ extra, status, busy }) => {
    const wrapper = await setup(false, extra);
    const [progress, generating] = wrapper.findAll(".note");
    expect(progress?.text()).toBe(status);
    expect(progress?.attributes("role")).toBe("status");
    expect(progress?.classes("empty")).toBe(status === "");
    expect(generating?.text()).toBe(busy ? "生成中…" : undefined);
  });
});

const retries = (wrapper: Wrapper) =>
  wrapper.findAll(".notices button").filter((b) => b.text() === "再試行");

describe("失敗と再試行", () => {
  it.each([
    { name: "再試行できる失敗", extra: { error: ref(message("a")), retryable: ref(true) }, n: 1 },
    { name: "止まった", extra: { fatal: ref(message("b")), retryable: ref(true) }, n: 1 },
    {
      name: "止まる前の失敗もある",
      extra: { fatal: ref(message("b")), error: ref(message("a")), retryable: ref(true) },
      n: 1,
    },
    { name: "入力の誤り", extra: { error: ref(message("a")) }, n: 0 },
  ])("$nameなら、再試行は $n 個", async ({ extra, n }) => {
    const wrapper = await setup(true, extra);
    expect(alerts(wrapper)).toHaveLength(Number("fatal" in extra) + Number("error" in extra));
    expect(retries(wrapper)).toHaveLength(n);
    await retries(wrapper)[0]?.trigger("click");
    expect(core.retry).toHaveBeenCalledTimes(n);
  });

  it("SVG のエラーは直し方を添えて出す", async () => {
    const wrapper = await setup(true, {
      error: ref(message("SVG を読み込めませんでした")),
    });
    expect(alerts(wrapper)[0]).toMatch(/^SVG を読み込めませんでした/u);
  });
});

describe("ロゴ", () => {
  it("選ぶとそのバイト列で生成し、寸法だけ変えると同じ配列を渡し、外すと渡さない", async () => {
    const wrapper = await setup(false);
    await choose(wrapper, svgFile("<svg/>"));
    expect(wrapper.text()).toContain("a.svg");
    expect(generate()).toHaveBeenCalledTimes(2);
    const svg = generate().mock.lastCall?.[1];
    expect(new TextDecoder().decode(svg)).toBe("<svg/>");

    await change(wrapper, { widthMm: 120 });
    expect(generate()).toHaveBeenCalledTimes(3);
    expect(generate().mock.lastCall?.[0].widthMm).toBe(120);
    expect(generate().mock.lastCall?.[1]).toBe(svg);

    await clear(wrapper);
    expect(generate()).toHaveBeenCalledTimes(4);
    expect(generate().mock.lastCall?.[1]).toBeUndefined();
  });

  it("中身が同じファイルを選び直しても、新しい配列で生成し直す", async () => {
    const wrapper = await setup(false);
    const file = svgFile("<svg/>");
    await choose(wrapper, file);
    const first = generate().mock.lastCall?.[1];
    await choose(wrapper, file);
    expect(generate()).toHaveBeenCalledTimes(3);
    expect(generate().mock.lastCall?.[1]).toStrictEqual(first);
    expect(generate().mock.lastCall?.[1]).not.toBe(first);
  });

  it("読み終わるまでは、読んでいるファイルの名前を出す", async () => {
    const wrapper = await setup(false);
    const { promise, resolve } = Promise.withResolvers<ArrayBuffer>();
    await choose(wrapper, { name: "slow.svg", size: 1, arrayBuffer: () => promise } as File);
    expect(wrapper.get("aside [role=status]").text()).toBe("slow.svg を読み込んでいます…");
    resolve(new ArrayBuffer(1));
    await flushPromises();
    expect(wrapper.get("aside [role=status]").text()).toBe("slow.svg");
  });

  it("読めないファイルは画像の欄に理由を出し、生成し直さない", async () => {
    const wrapper = await setup(false);
    await choose(wrapper, svgFile("", "empty.svg"));
    expect(wrapper.get("aside [role=alert]").text()).toContain("empty.svg は空のファイルです");
    expect(generate()).toHaveBeenCalledTimes(1);
  });
});

const area = (wrapper: Wrapper) => part(wrapper, "LogoPicker").props("area") as unknown;

describe("ロゴにする部分", () => {
  it.each([
    { name: "ロゴがなければ出さない", file: undefined, want: undefined },
    { name: "SVG なら出さない", file: svgFile("<svg/>"), want: undefined },
    { name: "画像なら自動から始める", file: imageFile("a.png"), want: "auto" },
  ])("$name", async ({ file, want }) => {
    const wrapper = await setup(false);
    if (file) {
      await choose(wrapper, file);
    }
    expect(area(wrapper)).toBe(want);
  });

  it("選び直すと、選んだ見方で作り直す", async () => {
    const wrapper = await setup(false);
    await choose(wrapper, imageFile("a.png"));
    expect(generate()).toHaveBeenCalledTimes(2);
    await pickArea(wrapper, "different");
    expect(area(wrapper)).toBe("different");
    expect(generate()).toHaveBeenCalledTimes(3);
    expect(generate().mock.lastCall?.[0].logoArea).toBe("different");
  });

  it.each([
    { name: "別の画像に替えたら", file: imageFile("b.png"), want: "auto" },
    { name: "SVG に替えたら", file: svgFile("<svg/>"), want: undefined },
    { name: "外したら", file: undefined, want: undefined },
  ])("$name、自動に戻して 1 回だけ作り直す", async ({ file, want }) => {
    const wrapper = await setup(false);
    // 渡す params は毎回同じオブジェクトなので、呼んだ時点の値を残す
    const areas: string[] = [];
    generate().mockImplementation((params) => {
      areas.push(params.logoArea);
    });
    await choose(wrapper, imageFile("a.png"));
    await pickArea(wrapper, "dark");
    await (file ? choose(wrapper, file) : clear(wrapper));
    expect(areas).toStrictEqual(["auto", "dark", "auto"]);
    expect(area(wrapper)).toBe(want);
  });

  it("読めないファイルを選んでも、前の画像と選び方を残す", async () => {
    const wrapper = await setup(false);
    await choose(wrapper, imageFile("a.png"));
    await pickArea(wrapper, "dark");
    await choose(wrapper, new File([], "b.png"));
    expect(area(wrapper)).toBe("dark");
  });
});

// 中身を読む間に、いくつもの Promise を待つ
const loaded = (wrapper: Wrapper) =>
  vi.waitFor(() => {
    if (wrapper.text().includes("フォントを読み込んでいます…")) {
      throw new Error("waiting");
    }
  });

const calls = () => generate().mock.calls;

const emit = async (wrapper: Wrapper, event: string, value: unknown) => {
  part(wrapper, "TextEditor").vm.$emit(event, value);
  await nextTick();
};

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

  const urls = () => fetched.mock.calls.map(([url]) => url);

  it("文字がないあいだは、大きさとフォントを変えても、空白を入れても、取りに行かず作り直さない", async () => {
    const wrapper = await setup(false);
    await emit(wrapper, "update:textMm", 20);
    await emit(wrapper, "update:font", "notoSansJp");
    await write(wrapper, " \n");
    await write(wrapper, "\u200B \u{E0100}");
    expect(calls()).toHaveLength(1);
    expect(fetched).not.toHaveBeenCalled();
    expect(part(wrapper, "TextEditor").props("hasText")).toBe(false);
  });

  it("文字を入れたら選んだフォントを読み、届いたら渡し、同じフォントなら同じ配列を使う", async () => {
    const wrapper = await setup(false);
    await write(wrapper, "あ");
    expect(urls()).toStrictEqual([fonts.mplusRounded1c.url]);
    expect(calls().at(-1)?.[0].text).toBe("あ");
    expect(calls().at(-1)?.[2]).toBeUndefined();
    await loaded(wrapper);
    const font = calls().at(-1)?.[2];
    expect(font?.byteLength).toBe(fonts.mplusRounded1c.size);

    await write(wrapper, "あい");
    await emit(wrapper, "update:textMm", 7);
    expect(calls().at(-1)?.[0]).toMatchObject({ text: "あい", textMm: 7 });
    expect(calls().at(-1)?.[2]).toBe(font);

    await emit(wrapper, "update:font", "zenMaruGothic");
    expect(calls().at(-1)?.[2]).toBeUndefined();
    await loaded(wrapper);
    expect(calls().at(-1)?.[2]?.byteLength).toBe(fonts.zenMaruGothic.size);
    await emit(wrapper, "update:font", "mplusRounded1c");
    expect(calls().at(-1)?.[2]).toBe(font);
    expect(urls()).toStrictEqual([fonts.mplusRounded1c.url, fonts.zenMaruGothic.url]);

    await write(wrapper, "");
    expect(calls().at(-1)?.[2]).toBeUndefined();
  });

  it("フォントを読めなければ、文字を消せば保存できることも出し、再試行で読む", async () => {
    const logged = vi.spyOn(console, "error").mockImplementation(() => {});
    fetched.mockResolvedValueOnce(new Response("", { status: 404 }));
    const wrapper = await setup(false);
    await write(wrapper, "あ");
    await loaded(wrapper);
    expect(alerts(wrapper)[0]).toMatch(/文字を削除すると、文字なしで保存できます ?再試行$/u);
    expect(logged.mock.calls).toStrictEqual([
      ["フォントを読み込めませんでした:", new Error("HTTP 404")],
    ]);
    logged.mockRestore();
    await wrapper.get("[role=alert] button").trigger("click");
    await loaded(wrapper);
    expect(alerts(wrapper)).toStrictEqual([]);
    expect(calls().at(-1)?.[2]?.byteLength).toBe(fonts.mplusRounded1c.size);
    expect(core.retry).not.toHaveBeenCalled();
  });
});

const saves = (wrapper: Wrapper) =>
  wrapper.findAll(".files .output button").map((b) => b.attributes("aria-label"));

async function pickPrinter(wrapper: Wrapper, ams: boolean) {
  await wrapper.findAll("[aria-label=プリンター] input")[Number(ams)]?.setValue();
}

const pickSize = async (wrapper: Wrapper, label: string) => {
  const radio = wrapper
    .findAll("[aria-label=サイズ] label")
    .find((l) => l.text().startsWith(label))
    ?.find("input");
  await radio?.setValue();
};
const sizeOf = (wrapper: Wrapper) => {
  const { widthMm, heightMm } = part(wrapper, "SizePicker").props("params") as PlateParams;
  return [widthMm, heightMm];
};

describe("プリンターとサイズ", () => {
  const towerFix = "サイズを 130 × 130 mm に変更";
  const fix = async (wrapper: Wrapper) => {
    const found = wrapper.findAll(".notices button").find((b) => b.text() === towerFix);
    await found?.trigger("click");
  };

  it.each<{ name: string; act: (w: Wrapper) => Promise<void> }>([
    { name: "何も変えていない", act: async () => {} },
    { name: "タブを付けた", act: (w) => change(w, { tab: true }) },
    { name: "厚さを変えた", act: (w) => change(w, { baseMm: 2.8 }) },
    { name: "文字を消した", act: (w) => write(w, "") },
  ])("$nameだけなら、多色で中、単色で大になる", async ({ act }) => {
    const wrapper = await setup(false, {}, []);
    await act(wrapper);
    expect(sizeOf(wrapper)).toStrictEqual([160, 160]);
    await pickPrinter(wrapper, true);
    expect(sizeOf(wrapper)).toStrictEqual([130, 130]);
    expect(generate().mock.lastCall?.[0]).toMatchObject({ widthMm: 130, heightMm: 130 });
    await act(wrapper);
    await pickPrinter(wrapper, false);
    expect(sizeOf(wrapper)).toStrictEqual([160, 160]);
  });

  it.each<{ name: string; ams?: boolean; act: (w: Wrapper) => Promise<void>; want: number[] }>([
    { name: "小を選んだ", act: (w) => pickSize(w, "小"), want: [100, 100] },
    { name: "中を選んだ", act: (w) => pickSize(w, "中"), want: [130, 130] },
    { name: "多色で大を選んだ", ams: true, act: (w) => pickSize(w, "大"), want: [160, 160] },
    { name: "単色で自由を選んだ", act: (w) => pickSize(w, "自由"), want: [160, 160] },
    { name: "多色で自由を選んだ", ams: true, act: (w) => pickSize(w, "自由"), want: [130, 130] },
    { name: "横だけ変えた", act: (w) => change(w, { widthMm: 120 }), want: [120, 160] },
    { name: "縦だけ変えた", act: (w) => change(w, { heightMm: 120 }), want: [160, 120] },
    {
      name: "注意のボタンで直した",
      ams: true,
      act: async (w) => {
        await choose(w, svgFile("<svg/>"));
        await pickSize(w, "大");
        await fix(w);
      },
      want: [130, 130],
    },
  ])("$nameあとは、プリンターを切り替えても変えない", async ({ ams = false, act, want }) => {
    const wrapper = await setup(false, {}, []);
    await pickPrinter(wrapper, ams);
    await act(wrapper);
    expect(sizeOf(wrapper)).toStrictEqual(want);
    await pickPrinter(wrapper, !ams);
    expect(sizeOf(wrapper)).toStrictEqual(want);
    await pickPrinter(wrapper, ams);
    expect(sizeOf(wrapper)).toStrictEqual(want);
  });

  it("自由を選んだだけでは、生成し直さない", async () => {
    const wrapper = await setup(false, {}, []);
    await pickSize(wrapper, "自由");
    expect(generate()).toHaveBeenCalledTimes(1);
  });

  it.each([
    { ams: false, size: "大", tab: false, notice: false, hint: false },
    { ams: false, size: "中", tab: false, notice: false, hint: false },
    { ams: true, size: "大", tab: false, notice: true, hint: false },
    { ams: true, size: "中", tab: false, notice: false, hint: true },
    { ams: true, size: "大", tab: true, notice: true, hint: false },
    { ams: true, size: "中", tab: true, notice: false, hint: true },
  ])(
    "ロゴがあり、多色 $ams・$size・タブ $tab なら、注意は $notice、離す案内は $hint",
    async ({ ams, size, tab, notice, hint }) => {
      const wrapper = await setup(false, {}, []);
      await choose(wrapper, svgFile("<svg/>"));
      await pickSize(wrapper, "小");
      await pickSize(wrapper, size);
      await change(wrapper, { tab });
      await pickPrinter(wrapper, ams);
      expect(notices(wrapper)).toHaveLength(Number(notice));
      expect(part(wrapper, "FileList").props("towerHint")).toBe(hint);
      // 注意のボタンを押せば、注意が消えて案内に替わる
      await fix(wrapper);
      expect(notices(wrapper)).toStrictEqual([]);
      expect(part(wrapper, "FileList").props("towerHint")).toBe(ams);
    },
  );

  it.each([
    { size: "大", fill: "なし", notice: false, hint: false },
    { size: "中", fill: "なし", notice: false, hint: false },
    { size: "大", fill: "文字", notice: true, hint: false },
    { size: "中", fill: "文字", notice: false, hint: true },
  ])(
    "多色の$sizeで、ロゴがなく文字が「$fill」なら、注意は $notice、離す案内は $hint",
    async ({ size, fill, notice, hint }) => {
      vi.stubGlobal("fetch", () => Promise.withResolvers<never>().promise);
      const wrapper = await setup(false, {}, []);
      await pickSize(wrapper, "小");
      await pickSize(wrapper, size);
      await pickPrinter(wrapper, true);
      await write(wrapper, fill === "文字" ? "あ" : "");
      expect(notices(wrapper)).toHaveLength(Number(notice));
      expect(part(wrapper, "FileList").props("towerHint")).toBe(hint);
    },
  );
});

const reload = async () => {
  unmountAll();
  return setup(false, {}, []);
};
const saved = () => JSON.parse(sessionStorage.getItem("inputs") ?? "null") as unknown;

describe("再読み込み", () => {
  it("何も変えなければ、何も残さない", async () => {
    await setup(false);
    await nextTick();
    expect(sessionStorage).toHaveLength(0);
  });

  it("入力と画像を戻し、1 回だけ生成する", async () => {
    vi.stubGlobal("fetch", () => Promise.withResolvers<never>().promise);
    const before = await setup(false);
    const colors = { base: "#2a2d31", raised: "#e9b824" };
    await choose(before, imageFile("a.png"));
    await pickArea(before, "dark");
    await pickPrinter(before, true);
    await change(before, { widthMm: 120, tab: true });
    await write(before, "あ");
    await emit(before, "update:font", "notoSansJp");
    part(before, "ColorPicker").vm.$emit("update:colors", colors);
    await nextTick();
    const last = generate().mock.lastCall;

    const wrapper = await reload();
    await flushPromises();
    expect(generate().mock.calls).toStrictEqual([last]);
    expect(last?.[0]).toStrictEqual({
      ...defaultParams,
      widthMm: 120,
      heightMm: 130,
      tab: true,
      text: "あ",
      logoArea: "dark",
    });
    expect(area(wrapper)).toBe("dark");
    expect(part(wrapper, "LogoPicker").props()).toMatchObject({ name: "a.png", error: undefined });
    expect(part(wrapper, "TextEditor").props("font")).toBe("notoSansJp");
    expect(part(wrapper, "PlatePreview").props("colors")).toStrictEqual(colors);
    expect(part(wrapper, "PrinterPicker").props("ams")).toBe(true);
  });

  it.each<{ name: string; act: (w: Wrapper) => Promise<void>; want: number[] }>([
    { name: "選んでいなければ、多色で中になる", act: (w) => write(w, " "), want: [130, 130] },
    // 寸法は変わらず、自分で選んだことだけが変わる
    { name: "自由を選んでいれば、変えない", act: (w) => pickSize(w, "自由"), want: [160, 160] },
  ])("サイズを$name", async ({ act, want }) => {
    await act(await setup(false));
    const wrapper = await reload();
    await pickPrinter(wrapper, true);
    expect(sizeOf(wrapper)).toStrictEqual(want);
  });

  it("画像は、変わったときだけ書く", async () => {
    const wrapper = await setup(false);
    await choose(wrapper, svgFile("<svg/>"));
    expect(sessionStorage.getItem("logo")).toBe("<svg/>");
    sessionStorage.setItem("logo", "書き直す前の値");
    await change(wrapper, { widthMm: 120 });
    expect(saved()).toMatchObject({ params: { widthMm: 120 }, logoName: "a.svg" });
    expect(sessionStorage.getItem("logo")).toBe("書き直す前の値");
    // 名前が同じでも、選び直したら書く
    await choose(wrapper, svgFile("<svg></svg>"));
    expect(sessionStorage.getItem("logo")).toBe("<svg></svg>");
    await clear(wrapper);
    expect(sessionStorage.getItem("logo")).toBeNull();
    expect(alerts(await reload())).toStrictEqual([]);
  });

  const notRestored =
    "a.svg を復元できませんでした 画像が大きいため、ページの再読み込みで選択が解除されましたもう一度選択してください";

  it("画像を残せなかったお知らせは、選択に失敗しても再読み込みでまた出し、閉じたら出さない", async () => {
    await choose(await setup(false), svgFile("<svg/>"));
    sessionStorage.removeItem("logo");
    expect(alerts(await reload())).toStrictEqual([notRestored]);
    const failed = await reload();
    expect(alerts(failed)).toStrictEqual([notRestored]);
    await choose(failed, svgFile("", "empty.svg"));
    expect(alerts(failed)).toStrictEqual([
      "empty.svg は空のファイルです もう一度書き出してから選択してください",
    ]);
    const wrapper = await reload();
    expect(alerts(wrapper)).toStrictEqual([notRestored]);
    await wrapper.get("[aria-label=お知らせを閉じる]").trigger("click");
    expect(alerts(wrapper)).toStrictEqual([]);
    expect(alerts(await reload())).toStrictEqual([]);
  });

  it("画像を残せなかったら、選び直すよう知らせ、選ぶと消える", async () => {
    await choose(await setup(false), svgFile("<svg/>"));
    sessionStorage.removeItem("logo");
    const wrapper = await reload();
    expect(alerts(wrapper)).toStrictEqual([notRestored]);
    expect(generate().mock.calls).toStrictEqual([[defaultParams, undefined, undefined]]);
    await choose(wrapper, svgFile("<svg/>"));
    expect(alerts(wrapper)).toStrictEqual([]);
  });
});

describe("書き出し", () => {
  it.each([
    { ams: false, format: "stl" },
    { ams: true, format: "3mf" },
  ])("多色が $ams なら $format だけを出し、ロゴの名前で書き出す", async ({ ams, format }) => {
    const wrapper = await setup(false);
    await pickPrinter(wrapper, ams);
    expect(saves(wrapper)).toStrictEqual([`plate.${format} を保存`]);
    await wrapper.get(".files .output button").trigger("click");
    await choose(wrapper, svgFile("<svg/>"));
    expect(saves(wrapper)).toStrictEqual([`a.${format} を保存`]);
    await wrapper.get(".files .output button").trigger("click");
    expect(vi.mocked(core.exportFile as Core["exportFile"]).mock.calls).toStrictEqual([
      [format, undefined],
      [format, "a.svg"],
    ]);
  });

  it("初めは単色で、多色に変えて戻せる", async () => {
    const wrapper = await setup(false);
    const checked = () =>
      wrapper
        .findAll<HTMLInputElement>("[aria-label=プリンター] input")
        .map((r) => r.element.checked);
    expect(wrapper.findAll("[aria-label=プリンター] label").map((l) => l.text())).toStrictEqual([
      "単色（手動で色替え）",
      "多色（AMS）",
    ]);
    expect(checked()).toStrictEqual([true, false]);
    await pickPrinter(wrapper, true);
    expect(checked()).toStrictEqual([false, true]);
    expect(wrapper.text()).toContain("多色で印刷するときは不要です");
    await pickPrinter(wrapper, false);
    expect(saves(wrapper)).toStrictEqual(["plate.stl を保存"]);
  });

  it("スタンドを付けるなら、タブを付けて生成し、台座も保存できるようにする", async () => {
    const wrapper = await setup(false);
    const toggle = wrapper.get("aside [role=switch]");
    expect(toggle.attributes("aria-label")).toBe("スタンドを付ける");
    expect(toggle.attributes("aria-checked")).toBe("false");
    await toggle.trigger("change");
    part(wrapper, "ElSwitch").vm.$emit("update:modelValue", true);
    await nextTick();
    expect(generate().mock.lastCall?.[0].tab).toBe(true);
    expect(saves(wrapper)).toStrictEqual(["plate.stl を保存", "stand.stl を保存"]);
    await wrapper.findAll(".files .output button")[1]?.trigger("click");
    expect(core.exportFile).toHaveBeenCalledWith("stand", undefined);
    part(wrapper, "ElSwitch").vm.$emit("update:modelValue", false);
    await nextTick();
    expect(generate().mock.lastCall?.[0].tab).toBe(false);
    expect(saves(wrapper)).toHaveLength(1);
  });

  it("書き出せないあいだは、押しても書き出さない", async () => {
    const wrapper = await setup(false, { exportable: ref(false) });
    await wrapper.get(".files .output button").trigger("click");
    expect(core.exportFile).not.toHaveBeenCalled();
  });

  it("失敗を出す", async () => {
    const wrapper = await setup(false, { exportError: ref(message("停止しました")) });
    expect(wrapper.get(".files [role=alert]").text()).toBe("停止しました");
  });

  it("書き出しているファイルの名前を出す", async () => {
    const wrapper = await setup(false, { exporting: ref("ring.stl") });
    expect(wrapper.text()).toContain("ring.stl を書き出しています…");
  });
});

describe("色替えの案内", () => {
  const colorChange = { heightMm: 2.8, gcode: "GCODE" };
  const withLogo: GenerateResult = { parts: [], warnings: [], colorChange };

  it.each([
    { name: "色を替える結果", result: withLogo, want: colorChange },
    { name: "前の入力の結果", result: withLogo, stale: true, want: undefined },
    { name: "色を替えない結果", result: { parts: [], warnings: [] }, want: undefined },
    { name: "まだ結果がない", result: undefined, want: undefined },
    { name: "文字を抜いた結果", result: withLogo, omitted: true, want: undefined },
  ])("$nameなら、行は $want", async ({ result, stale = false, omitted = false, want }) => {
    const wrapper = await setup(stale, { result: ref(result), textOmitted: ref(omitted) });
    expect(part(wrapper, "ColorChangeGuide").props("change")).toStrictEqual(want);
  });

  it.each([
    { warnings: [], thin: false },
    { warnings: ["base_off_layers"], thin: false },
    { warnings: ["base_off_layers", "raise_below_layer"], thin: true },
  ])("警告が $warnings なら、盛り上げが薄いかは $thin", async ({ warnings, thin }) => {
    const wrapper = await setup(false, { result: ref({ ...withLogo, warnings }) });
    expect(part(wrapper, "ColorChangeGuide").props("thin")).toBe(thin);
  });

  it.each([true, false])("コピーできるかは、結果が最新か（%s）で決める", async (current) => {
    const wrapper = await setup(false, { result: ref(withLogo), current: ref(current) });
    expect(part(wrapper, "ColorChangeGuide").props()).toStrictEqual({
      change: colorChange,
      needed: true,
      filled: false,
      thin: false,
      ready: current,
    });
    await choose(wrapper, svgFile("<svg/>"));
    expect(part(wrapper, "ColorChangeGuide").props("filled")).toBe(true);
  });
});

describe("明暗のスイッチ", () => {
  afterEach(() => {
    localStorage.clear();
    document.documentElement.className = "";
  });

  it("押すたびに、画面と 3D の明暗と、オン・オフと記号が替わる", async () => {
    const wrapper = await setup(false);
    const button = wrapper.get("header [role=switch]");
    const look = () => [
      button.attributes("aria-checked"),
      document.documentElement.classList.contains("dark"),
      part(wrapper, "PlatePreview").props("dark") as unknown,
      // 太陽だけが丸を持つ
      button.find("circle").exists(),
    ];
    const light = ["false", false, false, true];
    expect(look()).toStrictEqual(light);
    await button.trigger("click");
    expect(look()).toStrictEqual(["true", true, true, false]);
    await button.trigger("click");
    expect(look()).toStrictEqual(light);
    expect(button.attributes("aria-label")).toBe("ダークモード");
    expect(button.text()).toBe("");
  });
});

describe("ヘルプ", () => {
  it("右上のボタンで開き、閉じるよう頼まれたら閉じる", async () => {
    const wrapper = await setup(false);
    const drawer = part(wrapper, "HelpDrawer");
    expect(drawer.props()).toStrictEqual({ open: false });
    await wrapper.get("header .help").trigger("click");
    expect(drawer.props("open")).toBe(true);
    drawer.vm.$emit("close");
    await nextTick();
    expect(drawer.props("open")).toBe(false);
  });

  it("Element Plus の読み上げの名前を、日本語にする", async () => {
    const wrapper = await setup(false);
    const { locale } = part(wrapper, "ElConfigProvider").props() as { locale: { name: string } };
    expect(locale.name).toBe("ja");
  });
});
