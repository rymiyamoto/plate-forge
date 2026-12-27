import { describe, expect, it } from "vitest";

import { colorChoices } from "../src/model/plateColor";
import { readRepoFile } from "./repo-root.ts";

type Rgba = [red: number, green: number, blue: number, alpha: number];
interface Rule {
  selectors: string[];
  vars: [name: string, value: string][];
}

const darkMedia = "@media (prefers-color-scheme: dark) {";
const styleCss = readRepoFile("apps/web/src/style.css").replaceAll(/\/\*[\s\S]*?\*\//gu, "");
const start = styleCss.indexOf(darkMedia);
const end = styleCss.indexOf("\n}\n", start);
const lightCss = styleCss.slice(0, start) + styleCss.slice(end + 3);
const darkCss = styleCss.slice(start + darkMedia.length, end);
function rulesOf(css: string): Rule[] {
  return [...css.matchAll(/(?<selector>[^{};]+)\{(?<body>[^{}]*)\}/gu)].map(({ groups }) => ({
    selectors: (groups?.["selector"] ?? "").split(",").map((s) => s.trim()),
    vars: [...(groups?.["body"] ?? "").matchAll(/(?<name>--[\w-]+):(?<value>[^;]*)/gu)].map((m) => [
      m.groups?.["name"] ?? "",
      (m.groups?.["value"] ?? "").trim(),
    ]),
  }));
}

type Scheme = "light" | "dark";

// Element Plus も、画面と同じく style.css の @import の行のとおりに読む。
// media の条件は、暗い方だけのもの以外を使ったら落とす
const sheets = [...styleCss.matchAll(/@import "(?<path>[^"]+)"(?<media>[^;]*);/gu)].map(
  ({ groups }) => {
    const media = (groups?.["media"] ?? "").trim();
    if (media !== "" && media !== "(prefers-color-scheme: dark)") {
      throw new Error(`知らない media の条件: ${media}`);
    }
    return {
      darkOnly: media !== "",
      rules: rulesOf(readRepoFile(`apps/web/node_modules/${groups?.["path"] ?? ""}`)),
    };
  },
);

// 読み込む順に並べる。同じ強さの選択子なら、後のものが勝つ
const rules: Record<Scheme, Rule[]> = {
  light: [...sheets.filter((s) => !s.darkOnly).flatMap((s) => s.rules), ...rulesOf(lightCss)],
  dark: [...sheets.flatMap((s) => s.rules), ...rulesOf(lightCss), ...rulesOf(darkCss)],
};

// 弱い選択子から順に当てる。html の class="dark" は明るい方でも付いている
function varsOf(scheme: Scheme, selectors: string[] = []): Map<string, string> {
  return new Map(
    [":root", "html.dark", ...selectors].flatMap((s) =>
      rules[scheme].filter((r) => r.selectors.includes(s)).flatMap((r) => r.vars),
    ),
  );
}

function resolve(value: string, vars: Map<string, string>): Rgba {
  const { name, fallback } =
    /^var\((?<name>--[\w-]+)(?:,(?<fallback>.+))?\)$/u.exec(value)?.groups ?? {};
  if (name !== undefined) {
    return resolve(vars.get(name) ?? fallback ?? `${name} がない`, vars);
  }
  const hex = /^#(?<hex>[\da-f]{3,8})$/iu.exec(value)?.groups?.["hex"];
  if (hex === undefined) {
    throw new Error(`色を読めない: ${value}`);
  }
  const digits = hex.length < 6 ? [...hex].map((c) => c + c) : (hex.match(/../gu) ?? []);
  const [red = 0, green = 0, blue = 0, alpha = 255] = digits.map((d) => Number.parseInt(d, 16));
  return [red, green, blue, alpha / 255];
}

// 半透明の色は、下の色に重ねた色にする
function over([red, green, blue, alpha]: Rgba, under: Rgba): Rgba {
  const mix = (top: number, bottom: number) => top * alpha + bottom * (1 - alpha);
  return [mix(red, under[0]), mix(green, under[1]), mix(blue, under[2]), 1];
}

// WCAG の相対輝度とコントラスト比
function linear(channel: number): number {
  const v = channel / 255;
  return v <= 0.04045 ? v / 12.92 : ((v + 0.055) / 1.055) ** 2.4;
}

function luminance([red, green, blue]: Rgba): number {
  return 0.2126 * linear(red) + 0.7152 * linear(green) + 0.0722 * linear(blue);
}

function contrast(front: string, back: string, selectors: string[] = []): number {
  const vars = varsOf("dark", selectors);
  const below = over(resolve(back, vars), resolve("var(--panel)", vars));
  const a = luminance(over(resolve(front, vars), below));
  const b = luminance(below);
  return (Math.max(a, b) + 0.05) / (Math.min(a, b) + 0.05);
}

describe("比の計算", () => {
  it.each([
    { front: "#fff", back: "#000", want: 21 },
    { front: "#000000", back: "#ffffff", want: 21 },
    { front: "#777", back: "#777", want: 1 },
    { front: "#777", back: "#fff", want: 4.48 },
    // 半分だけ透ける白は、黒の上では灰色になる
    { front: "#ffffff80", back: "#000", want: 5.32 },
    { front: "#fff0", back: "#000", want: 1 },
  ])("$back の上の $front は $want", ({ front, back, want }) => {
    expect(contrast(front, back)).toBeCloseTo(want, 1);
  });
});

const button = [".el-button", "html.dark .el-button"];
const primary = [
  ".el-button",
  ".el-button--primary",
  "html.dark .el-button",
  "html.dark .el-button--primary",
  "html.dark .el-button--primary:not(.is-link)",
];
const link = [
  ".el-button",
  ".el-button--primary",
  ".el-button--primary.is-link",
  "html.dark .el-button",
  "html.dark .el-button--primary",
];
const segmented = [".el-segmented", "html.dark .el-segmented"];
const switches = [".el-switch", "html.dark .el-switch"];
const input = [".el-input"];
const textarea = [".el-textarea"];
const select = [".el-select"];
const drawer = [".el-drawer"];
const popover = [".el-popper", ".el-popover"];
const collapse = [".el-collapse"];
const black = colorChoices.find((c) => c.name === "黒")?.hex ?? "";

describe("暗い方の文字は 4.5:1 以上", () => {
  it.each([
    { what: "本文", front: "--ink", back: "--panel" },
    { what: "本文（3D の地）", front: "--ink", back: "--view" },
    { what: "補足", front: "--sub", back: "--panel" },
    { what: "G-code", front: "--ink", back: "--field" },
    { what: "リンク", front: "--accent", back: "--panel" },
    { what: "おすすめの値", front: "--good", back: "--panel" },
    { what: "帯の上のおすすめの値", front: "--good", back: "--picked-bg" },
    { what: "帯の上の値", front: "--ink", back: "--picked-bg" },
    { what: "帯の上の単位", front: "--sub", back: "--picked-bg" },
    { what: "注意", front: "--warn-ink", back: "--warn-bg" },
    { what: "注意の直し方", front: "--ink", back: "--el-color-warning-light-9" },
    { what: "注意の見出し", front: "--warn-ink", back: "--el-color-warning-light-9" },
    { what: "注意のボタン", front: "--warn-ink", back: "--panel" },
    { what: "注意の数の印", front: "--panel", back: "--el-color-warning" },
    { what: "エラー", front: "--error-ink", back: "--error-bg" },
    { what: "エラーの見出し", front: "--error-ink", back: "--el-color-error-light-9" },
    { what: "エラーの直し方", front: "--ink", back: "--el-color-error-light-9" },
    { what: "入力の誤り", front: "--error-ink", back: "--panel" },
    { what: "3D の数字", front: "--dimension-ink", back: "--view" },
    { what: "3D の数字と縁", front: "--dimension-ink", back: "--dimension-halo" },
    {
      what: "ボタン",
      front: "--el-button-text-color",
      back: "--el-button-bg-color",
      scope: button,
    },
    {
      what: "ボタン hover",
      front: "--el-button-hover-text-color",
      back: "--el-button-hover-bg-color",
      scope: button,
    },
    {
      what: "ボタン active",
      front: "--el-button-active-text-color",
      back: "--el-button-active-bg-color",
      scope: button,
    },
    {
      what: "主ボタン",
      front: "--el-button-text-color",
      back: "--el-button-bg-color",
      scope: primary,
    },
    {
      what: "主ボタン hover",
      front: "--el-button-hover-text-color",
      back: "--el-button-hover-bg-color",
      scope: primary,
    },
    {
      what: "主ボタン active",
      front: "--el-button-active-text-color",
      back: "--el-button-active-bg-color",
      scope: primary,
    },
    { what: "文字だけのボタン", front: "--el-button-text-color", back: "--panel", scope: link },
    {
      what: "文字だけのボタン hover",
      front: "--el-button-hover-link-text-color",
      back: "--panel",
      scope: link,
    },
    {
      what: "文字だけのボタン active",
      front: "--el-button-active-color",
      back: "--panel",
      scope: link,
    },
    {
      what: "選択肢",
      front: "--el-segmented-color",
      back: "--el-segmented-bg-color",
      scope: segmented,
    },
    {
      what: "選択肢 hover",
      front: "--el-segmented-item-hover-color",
      back: "--el-segmented-item-hover-bg-color",
      scope: segmented,
    },
    {
      what: "選択肢 active",
      front: "--el-segmented-item-hover-color",
      back: "--el-segmented-item-active-bg-color",
      scope: segmented,
    },
    {
      what: "選ばれた選択肢",
      front: "--el-segmented-item-selected-color",
      back: "--el-segmented-item-selected-bg-color",
      scope: segmented,
    },
    { what: "入力欄", front: "--el-input-text-color", back: "--el-input-bg-color", scope: input },
    {
      what: "プレースホルダー",
      front: "--el-input-placeholder-color",
      back: "--el-input-bg-color",
      scope: input,
    },
    {
      what: "文字欄のプレースホルダー",
      front: "--el-input-placeholder-color",
      back: "--el-input-bg-color",
      scope: textarea,
    },
    {
      what: "セレクトの一覧",
      front: "--el-text-color-regular",
      back: "--el-bg-color-overlay",
      scope: select,
    },
    {
      what: "セレクトの一覧 hover",
      front: "--el-text-color-regular",
      back: "--el-fill-color-light",
      scope: select,
    },
    {
      what: "セレクトで選ばれたもの",
      front: "--el-color-primary",
      back: "--el-fill-color-light",
      scope: select,
    },
    { what: "引き出し", front: "--ink", back: "--el-drawer-bg-color", scope: drawer },
    { what: "吹き出し", front: "--ink", back: "--el-popover-bg-color", scope: popover },
    { what: "吹き出しの補足", front: "--sub", back: "--el-popover-bg-color", scope: popover },
    {
      what: "開く見出し",
      front: "--el-collapse-header-text-color",
      back: "--el-collapse-header-bg-color",
      scope: collapse,
    },
  ])("$what", ({ front, back, scope }) => {
    expect(contrast(`var(${front})`, `var(${back})`, scope)).toBeGreaterThanOrEqual(4.5);
  });
});

describe("暗い方の枠と記号は 3:1 以上", () => {
  it.each([
    { what: "ヘルプのボタンの枠", front: "--control-line", back: "--panel" },
    { what: "「?」の枠", front: "--line-strong", back: "--panel" },
    { what: "入力の誤りの枠", front: "--error-line", back: "--panel" },
    { what: "フォーカスの枠", front: "--accent", back: "--panel" },
    { what: "フォーカスの枠（3D の地）", front: "--accent", back: "--view" },
    { what: "色の選択の印", front: "--accent", back: "--panel" },
    { what: "色の丸の枠", front: "--swatch-line", back: "--panel" },
    { what: "大きさ比べの図", front: "--sub", back: "--field" },
    { what: "大きさ比べの図のプレート", front: "--accent", back: "--picked-bg" },
    { what: "注意の枠", front: "--el-color-warning-light-5", back: "--view" },
    { what: "注意の数の枠", front: "--el-color-warning-light-5", back: "--warn-bg" },
    { what: "注意の記号", front: "--el-color-warning", back: "--el-color-warning-light-9" },
    { what: "注意を閉じる hover", front: "--warn-ink", back: "--el-color-warning-light-8" },
    { what: "エラーの記号", front: "--el-color-error", back: "--el-color-error-light-9" },
    { what: "方眼の中央の線", front: "--bed-axis", back: "--view" },
    { what: "寸法線", front: "--dimension-line", back: "--view" },
    { what: "土台の輪郭線", front: "--base-edge", back: "--view" },
    { what: "ボタンの枠", front: "--el-button-border-color", back: "--panel", scope: button },
    {
      what: "ボタンの枠 hover",
      front: "--el-button-hover-border-color",
      back: "--panel",
      scope: button,
    },
    {
      what: "ボタンの枠 active",
      front: "--el-button-active-border-color",
      back: "--panel",
      scope: button,
    },
    {
      what: "ボタンのフォーカス",
      front: "--el-button-outline-color",
      back: "--panel",
      scope: button,
    },
    { what: "主ボタンの枠", front: "--el-button-border-color", back: "--panel", scope: primary },
    {
      what: "主ボタンの枠 hover",
      front: "--el-button-hover-border-color",
      back: "--panel",
      scope: primary,
    },
    {
      what: "主ボタンの枠 active",
      front: "--el-button-active-border-color",
      back: "--panel",
      scope: primary,
    },
    {
      what: "主ボタンのフォーカス",
      front: "--el-button-outline-color",
      back: "--panel",
      scope: primary,
    },
    {
      what: "選択の印",
      front: "--el-segmented-item-selected-bg-color",
      back: "--el-segmented-bg-color",
      scope: segmented,
    },
    // 線は選択肢の並びの地からはみ出し、外の面にも掛かる
    {
      what: "選択肢のフォーカスの線",
      front: "--el-segmented-item-selected-bg-color",
      back: "--panel",
      scope: segmented,
    },
    { what: "入の切り替え", front: "--el-switch-on-color", back: "--panel", scope: switches },
    {
      what: "入の切り替えのつまみ",
      front: "--el-color-white",
      back: "--el-switch-on-color",
      scope: switches,
    },
    { what: "切の切り替え", front: "--el-switch-off-color", back: "--panel", scope: switches },
    {
      what: "切の切り替えのつまみ",
      front: "--el-color-white",
      back: "--el-switch-off-color",
      scope: switches,
    },
    { what: "入力欄の枠", front: "--el-input-border-color", back: "--panel", scope: input },
    {
      what: "入力欄の枠 hover",
      front: "--el-input-hover-border-color",
      back: "--panel",
      scope: input,
    },
    {
      what: "入力欄のフォーカス",
      front: "--el-input-focus-border-color",
      back: "--panel",
      scope: input,
    },
    { what: "−/+", front: "--el-text-color-regular", back: "--el-fill-color-light" },
    { what: "−/+ hover", front: "--el-color-primary", back: "--el-fill-color-light" },
    { what: "−/+ の枠", front: "--el-border-color", back: "--el-fill-color-light" },
    { what: "セレクトの矢印", front: "--el-select-input-color", back: "--panel", scope: select },
  ])("$what", ({ front, back, scope }) => {
    expect(contrast(`var(${front})`, `var(${back})`, scope)).toBeGreaterThanOrEqual(3);
  });

  it.each(["--base-edge", "--swatch-line"])("黒いフィラメントに重なる %s", (line) => {
    expect(contrast(`var(${line})`, black)).toBeGreaterThanOrEqual(3);
  });
});

const rootNames = (css: string) =>
  new Set(
    rulesOf(css)
      .filter((r) => r.selectors.includes(":root"))
      .flatMap((r) => r.vars.map(([name]) => name)),
  );

describe("明暗の組", () => {
  // Element Plus の暗い値が明るい方に漏れず、暗い方には届いている
  it.each([
    { name: "--el-color-primary-light-3", light: "#79bbff", dark: "#3375b9" },
    { name: "--el-text-color-regular", light: "#606266", dark: "#cfd3dc" },
    { name: "--el-bg-color", light: "#fff", dark: "var(--panel)" },
    { name: "--stale-opacity", light: "0.35", dark: "0.7" },
  ])("$name は、明るい方が $light、暗い方が $dark", ({ name, light, dark }) => {
    expect(varsOf("light").get(name)).toBe(light);
    expect(varsOf("dark").get(name)).toBe(dark);
  });

  it("スクロールバーなどブラウザの部品も、端末の設定に合わせる", () => {
    expect(lightCss).toMatch(/:root \{\s*color-scheme: light dark;/u);
    expect(readRepoFile("apps/web/index.html")).toContain(
      '<meta name="color-scheme" content="light dark" />',
    );
  });

  it("明るい方の色は、すべて暗い方にもある", () => {
    const [light, dark] = [rootNames(lightCss), rootNames(darkCss)];
    expect(light.size).toBeGreaterThan(0);
    expect([...light].filter((name) => !dark.has(name))).toStrictEqual([]);
  });

  it("3D の背景は、面と見分けられる", () => {
    expect(contrast("var(--view)", "var(--panel)")).toBeGreaterThan(1.1);
  });
});
