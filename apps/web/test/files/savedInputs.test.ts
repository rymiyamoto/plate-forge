import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import {
  beginGeneration,
  endGeneration,
  loadInputs,
  saveInputs,
  saveLogo,
} from "../../src/files/savedInputs";
import type { Inputs } from "../../src/files/savedInputs";
import { defaultFont } from "../../src/model/font";
import { defaultParams } from "../../src/model/plate";
import { defaultColors } from "../../src/model/plateColor";

const defaults = {
  params: defaultParams,
  ams: false,
  sizeChosen: false,
  fontId: defaultFont,
  colors: defaultColors,
  logo: undefined,
};

// どれも既定値と違う
const inputs: Inputs = {
  params: {
    widthMm: 120,
    heightMm: 100,
    baseMm: 2.8,
    raiseMm: 2,
    layerMm: 0.28,
    firstLayerMm: 0.32,
    tab: true,
    text: '幅😀\n"a"\uD83D',
    textMm: 12,
    logoArea: "different",
  },
  ams: true,
  sizeChosen: true,
  fontId: "notoSansJp",
  colors: { base: "#2a2d31", raised: "#e9b824" },
};

let stored: Map<string, string>;
// 全部のキーで使える文字の数
let quota: number;

beforeEach(() => {
  stored = new Map();
  quota = Infinity;
  vi.stubGlobal("sessionStorage", {
    getItem: (key: string) => stored.get(key) ?? null,
    setItem: (key: string, value: string) => {
      const next = new Map(stored).set(key, value);
      if ([...next.values()].join("").length > quota) {
        throw new DOMException("full", "QuotaExceededError");
      }
      stored = next;
    },
    removeItem: (key: string) => stored.delete(key),
  });
});

afterEach(() => vi.unstubAllGlobals());

const store = (value: unknown) => stored.set("inputs", JSON.stringify(value));

describe("残して戻す", () => {
  const everyByte = Uint8Array.from({ length: 256 }, (_, i) => i);

  it("何も残っていなければ、既定値にする", () => {
    expect(loadInputs()).toStrictEqual(defaults);
  });

  it.each([
    { name: "無し", logoName: undefined, bytes: undefined },
    { name: "1 バイト", logoName: "a.svg", bytes: new Uint8Array([0]) },
    { name: "すべてのバイト", logoName: "会社 ロゴ.png", bytes: everyByte },
    // 32 KiB ごとに分けて文字にする
    { name: "32 KiB ちょうど", logoName: "a.png", bytes: new Uint8Array(32_768).fill(200) },
    { name: "32 KiB と 1 バイト", logoName: "a.png", bytes: new Uint8Array(32_769).fill(200) },
    {
      name: "100 kB",
      logoName: "a.png",
      bytes: Uint8Array.from({ length: 1e5 }, (_, i) => i % 251),
    },
  ])("入力と、$nameの画像", ({ logoName, bytes }) => {
    saveLogo(bytes);
    saveInputs(inputs, logoName);
    const { logo, ...rest } = loadInputs();
    expect(rest).toStrictEqual(inputs);
    expect(logo).toStrictEqual(logoName === undefined ? undefined : { name: logoName, bytes });
  });

  it.each([
    { name: "無い", text: undefined },
    { name: "空", text: "" },
  ])("画像が$nameなら、名前だけを返す", ({ text }) => {
    saveInputs(inputs, "a.svg");
    if (text !== undefined) {
      stored.set("logo", text);
    }
    expect(loadInputs().logo).toStrictEqual({ name: "a.svg", lost: "large" });
  });
});

describe("壊れた値", () => {
  it.each(["", "{", "null", "1", '"a"', "[]", "[1]", "{}", '{"params":null,"colors":1}'])(
    "全体が %s なら、既定値にする",
    (json) => {
      stored.set("inputs", json);
      expect(loadInputs()).toStrictEqual(defaults);
    },
  );

  const numbers = [
    { key: "widthMm", ok: [20, 100, 180], bad: [19, 181, 100.5] },
    // タブを後から付けると、上限の 170 を超えたまま残る
    { key: "heightMm", ok: [20, 171, 180], bad: [19, 181, 100.5] },
    { key: "baseMm", ok: [1, 3.1, 6], bad: [0.9, 6.1, 2.55] },
    { key: "raiseMm", ok: [0, 2.5, 5], bad: [-0.1, 5.1, 2.55] },
    { key: "layerMm", ok: [0.08, 0.25, 0.6], bad: [0.07, 0.61, 0.255] },
    { key: "firstLayerMm", ok: [0.08, 0.25, 0.6], bad: [0.07, 0.61, 0.255] },
    { key: "textMm", ok: [6, 30, 60], bad: [5, 61, 30.5] },
  ].flatMap(({ key, ok, bad }) => {
    // NaN と Infinity は JSON では null になる
    const wrong = [...bad, String(ok[1]), null, [ok[1]], true];
    return [
      ok.map((value) => ({ key, value, used: true })),
      wrong.map((value) => ({ key, value, used: false })),
    ].flat();
  });

  const others = [
    { key: "tab", value: "true", used: false },
    { key: "tab", value: 1, used: false },
    { key: "tab", value: null, used: false },
    { key: "text", value: "", used: true },
    { key: "text", value: 1, used: false },
    { key: "text", value: null, used: false },
    { key: "text", value: ["a"], used: false },
    { key: "logoArea", value: "auto", used: true },
    { key: "logoArea", value: "dark", used: true },
    { key: "logoArea", value: "light", used: false },
    { key: "logoArea", value: 0, used: false },
  ];

  it.each([...numbers, ...others])(
    "寸法の $key が $value なら、使うのは $used で、ほかは残す",
    ({ key, value, used }) => {
      store({ ...inputs, params: { ...inputs.params, [key]: value } });
      const fallback: unknown = Reflect.get(defaultParams, key);
      expect(loadInputs()).toStrictEqual({
        ...inputs,
        params: { ...inputs.params, [key]: used ? value : fallback },
        logo: undefined,
      });
    },
  );

  it.each([
    { key: "params", value: "a", want: defaultParams },
    { key: "ams", value: "true", want: false },
    { key: "ams", value: 1, want: false },
    { key: "sizeChosen", value: "true", want: false },
    { key: "sizeChosen", value: 1, want: false },
    { key: "fontId", value: "zenMaruGothic", want: "zenMaruGothic" },
    { key: "fontId", value: "unknown", want: defaultFont },
    { key: "fontId", value: "toString", want: defaultFont },
    { key: "fontId", value: 0, want: defaultFont },
    { key: "colors", value: "#2a2d31", want: defaultColors },
    { key: "colors", value: { base: "#2a2d31" }, want: { ...defaultColors, base: "#2a2d31" } },
    {
      key: "colors",
      value: { base: "red", raised: "#2a2d31" },
      want: { ...defaultColors, raised: "#2a2d31" },
    },
    { key: "logoName", value: 1, want: undefined },
    { key: "unknown", value: 1, want: undefined },
  ])("$key が $value なら $want にし、ほかは残す", ({ key, value, want }) => {
    stored.set("logo", "<svg/>");
    store({ ...inputs, [key]: value });
    const known = key in inputs ? { [key]: want } : {};
    expect(loadInputs()).toStrictEqual({ ...inputs, ...known, logo: undefined });
  });

  it.each(Object.keys(defaultParams))("前のバージョンに %s が無ければ、既定値にする", (key) => {
    store({ ...inputs, params: { ...inputs.params, [key]: undefined } });
    const { params } = loadInputs();
    expect(params).toStrictEqual({ ...inputs.params, [key]: Reflect.get(defaultParams, key) });
  });
});

describe("終わらなかった生成", () => {
  const bytes = new Uint8Array([1, 200]);
  const kept = { name: "a.svg", bytes };
  const halted = { name: "a.svg", lost: "halted" };

  beforeEach(() => {
    saveLogo(bytes);
    saveInputs(inputs, "a.svg");
  });

  it.each([
    { count: undefined, logo: kept },
    { count: "0", logo: kept },
    { count: "1", logo: kept },
    { count: "2", logo: halted },
    { count: "3", logo: halted },
    // 壊れた値は 0 とみなす
    { count: "", logo: kept },
    { count: "a", logo: kept },
    { count: "-2", logo: kept },
    { count: "2.5", logo: kept },
    { count: "2a", logo: kept },
    { count: "a2", logo: kept },
    { count: "Infinity", logo: kept },
  ])("回数が $count なら、画像は $logo で、ほかの入力は戻す", ({ count, logo }) => {
    if (count !== undefined) {
      stored.set("unfinished", count);
    }
    expect(loadInputs()).toStrictEqual({ ...inputs, logo });
  });

  it("始めるたびに数え、増やす前の回数を返す", () => {
    expect(beginGeneration()).toBe(0);
    expect(loadInputs().logo).toStrictEqual(kept);
    expect(beginGeneration()).toBe(1);
    expect(loadInputs().logo).toStrictEqual(halted);
  });

  it.each([
    { left: 0, want: undefined },
    { left: 1, want: "1" },
    { left: 2, want: "2" },
  ])("終わりに $left 回を残すと、残るのは $want", ({ left, want }) => {
    beginGeneration();
    endGeneration(left);
    expect(stored.get("unfinished")).toBe(want);
  });

  it("壊れた値からは、1 回目として数える", () => {
    stored.set("unfinished", "a");
    beginGeneration();
    expect(stored.get("unfinished")).toBe("1");
  });

  it("外したら画像も回数も残さず、同じ画像を選び直せる", () => {
    stored.set("unfinished", "2");
    loadInputs();
    expect([...stored.keys()]).toStrictEqual(["inputs"]);
    expect(loadInputs()).toStrictEqual({ ...inputs, logo: undefined });
    saveLogo(bytes);
    saveInputs(inputs, "a.svg");
    beginGeneration();
    expect(loadInputs().logo).toStrictEqual(kept);
  });

  it("画像がなければ、入力をそのまま戻す", () => {
    store(inputs);
    stored.set("unfinished", "2");
    expect(loadInputs()).toStrictEqual({ ...inputs, logo: undefined });
  });
});

describe("書けないとき", () => {
  const size = JSON.stringify({ ...inputs, logoName: "b.svg" }).length;
  const changed = { ...inputs, params: { ...inputs.params, text: `${inputs.params.text}!` } };
  const big = new Uint8Array(100).fill(1);

  it.each([
    { name: "ちょうど入る", room: 100, kept: { bytes: big } },
    { name: "1 文字ぶん足りない", room: 99, kept: { lost: "large" } },
  ])("画像が$nameなら、前の画像は残さず、入力は残す", ({ room, kept }) => {
    quota = size + room;
    saveLogo(new Uint8Array([9]));
    saveInputs(inputs, "a.svg");
    saveLogo(big);
    saveInputs(inputs, "b.svg");
    expect(loadInputs()).toStrictEqual({ ...inputs, logo: { name: "b.svg", ...kept } });
  });

  it("回数を書けなくても、入力と画像は残す", () => {
    quota = size + 100;
    saveLogo(big);
    saveInputs(inputs, "b.svg");
    expect(beginGeneration).not.toThrow();
    expect(loadInputs()).toStrictEqual({ ...inputs, logo: { name: "b.svg", bytes: big } });
  });

  it("文字を足して入らなくなったら、画像をあきらめて入力を残す", () => {
    quota = size + 100;
    saveLogo(big);
    saveInputs(inputs, "b.svg");
    saveInputs(changed, "b.svg");
    expect(loadInputs()).toStrictEqual({ ...changed, logo: { name: "b.svg", lost: "large" } });
  });

  it.each([
    {
      name: "触るだけで投げる",
      stub: () =>
        Object.defineProperty(globalThis, "sessionStorage", {
          configurable: true,
          get: () => {
            throw new DOMException("denied", "SecurityError");
          },
        }),
    },
    { name: "無い", stub: () => Reflect.deleteProperty(globalThis, "sessionStorage") },
  ])("sessionStorage が$nameブラウザでも、既定値で動く", ({ stub }) => {
    stub();
    expect(() => {
      saveLogo(big);
      saveInputs(inputs, "a.svg");
      beginGeneration();
      endGeneration(0);
      endGeneration(1);
    }).not.toThrow();
    expect(loadInputs()).toStrictEqual(defaults);
  });
});
