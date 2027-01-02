// @vitest-environment happy-dom

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { effectScope, watch } from "vue";
import type { EffectScope } from "vue";

import { useColorScheme } from "../../src/composables/useColorScheme";
import type { ColorScheme } from "../../src/composables/useColorScheme";
import { readRepoFile, runRepoScript } from "../support/repo-root.ts";

type Scheme = "light" | "dark";

const key = "color-scheme";
const html = document.documentElement;
const runHeadScript = () => runRepoScript("apps/web/public/color-scheme.js");
const indexHtml = readRepoFile("apps/web/index.html");

let scopes: EffectScope[];
let device: { scheme: Scheme; listeners: Set<() => void> };
// 端末が、動きを減らす設定
let calm: boolean;

beforeEach(() => {
  scopes = [];
  calm = false;
  device = { scheme: "light", listeners: new Set() };
  localStorage.clear();
  html.className = "";
  document.head.innerHTML = '<meta name="color-scheme" content="light dark" />';
  vi.stubGlobal("matchMedia", (query: string) => ({
    get matches() {
      return (
        query === `(prefers-color-scheme: ${device.scheme})` ||
        (calm && query === "(prefers-reduced-motion: reduce)")
      );
    },
    addEventListener: (type: string, listener: () => void) => {
      if (type === "change") {
        device.listeners.add(listener);
      }
    },
    removeEventListener: (type: string, listener: () => void) => {
      if (type === "change") {
        device.listeners.delete(listener);
      }
    },
  }));
});

afterEach(() => {
  for (const scope of scopes) {
    scope.stop();
  }
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

function changeDevice(scheme: Scheme) {
  device.scheme = scheme;
  for (const listener of device.listeners) {
    listener();
  }
}

// ブラウザの設定で止められていると、localStorage に触れただけで投げる
function denyStorage() {
  vi.stubGlobal("localStorage", {
    getItem: () => {
      throw new Error("denied");
    },
    setItem: () => {
      throw new Error("denied");
    },
    removeItem: () => {
      throw new Error("denied");
    },
  });
}

function open(): ColorScheme & { scope: EffectScope } {
  const scope = effectScope();
  scopes.push(scope);
  const scheme = scope.run(useColorScheme);
  if (!scheme) {
    throw new Error("useColorScheme の戻り値が無い");
  }
  return { ...scheme, scope };
}

// 画面に出ている明暗。class と meta がずれていたら、どちらでもない値になる
function shown(): string {
  const byClass = html.classList.contains("dark") ? "dark" : "light";
  const byMeta = document.querySelector("meta")?.getAttribute("content") ?? "";
  return byClass === byMeta ? byClass : `class は ${byClass}、meta は ${byMeta}`;
}

const denied = Symbol("読めない");

describe("開いたときの明暗", () => {
  const cases = [
    { scheme: "light", saved: undefined, want: "light" },
    { scheme: "light", saved: "light", want: "light" },
    { scheme: "light", saved: "dark", want: "dark" },
    { scheme: "light", saved: "", want: "light" },
    { scheme: "light", saved: "DARK", want: "light" },
    { scheme: "light", saved: denied, want: "light" },
    { scheme: "dark", saved: undefined, want: "dark" },
    { scheme: "dark", saved: "light", want: "light" },
    { scheme: "dark", saved: "dark", want: "dark" },
    { scheme: "dark", saved: "", want: "dark" },
    { scheme: "dark", saved: "LIGHT", want: "dark" },
    { scheme: "dark", saved: denied, want: "dark" },
  ] as const;
  const readers = [
    { by: "head の script", run: runHeadScript },
    { by: "useColorScheme", run: open },
  ];

  // 同じ判断を 2 か所に書いているので、同じ表で両方を確かめる
  describe.each(readers)("$by", ({ run }) => {
    it.each(cases)("端末が $scheme で、覚えた値が $saved なら $want", ({ scheme, saved, want }) => {
      device.scheme = scheme;
      if (saved === denied) {
        denyStorage();
      } else if (saved !== undefined) {
        localStorage.setItem(key, saved);
      }
      // 前の class が残っていても、付け直すか外す
      html.className = want === "dark" ? "" : "dark";
      run();
      expect(shown()).toBe(want);
    });
  });

  it.each(["light", "dark"] as const)("%s を選んで覚えた値を、head の script が読む", (to) => {
    device.scheme = to === "dark" ? "light" : "dark";
    open().toggle();
    html.className = "";
    runHeadScript();
    expect(shown()).toBe(to);
  });

  it("head の script は、描画を待たせる形で、meta の後に読む", () => {
    expect(indexHtml).toMatch(
      /<html lang="ja">[\s\S]*<meta name="color-scheme" content="light dark" \/>[\s\S]*<script src="\/color-scheme\.js"><\/script>[\s\S]*<\/head>/u,
    );
  });
});

describe("切り替え", () => {
  it.each([
    { scheme: "light", saved: undefined, shows: ["dark", "light"], keeps: ["dark", null] },
    { scheme: "dark", saved: undefined, shows: ["light", "dark"], keeps: ["light", null] },
    { scheme: "light", saved: "dark", shows: ["light", "dark"], keeps: [null, "dark"] },
    { scheme: "dark", saved: "light", shows: ["dark", "light"], keeps: [null, "light"] },
    // 覚えたあとに、端末の設定が同じ方に変わっていた
    { scheme: "light", saved: "light", shows: ["dark", "light"], keeps: ["dark", null] },
    { scheme: "dark", saved: "dark", shows: ["light", "dark"], keeps: ["light", null] },
    { scheme: "light", saved: "x", shows: ["dark", "light"], keeps: ["dark", null] },
  ] as const)(
    "端末が $scheme、覚えた値が $saved のとき、押すたびに $shows になり、記憶は $keeps",
    ({ scheme, saved, shows, keeps }) => {
      device.scheme = scheme;
      if (saved !== undefined) {
        localStorage.setItem(key, saved);
      }
      const { dark, toggle } = open();
      for (const [i, want] of shows.entries()) {
        toggle();
        expect(shown()).toBe(want);
        expect(dark.value).toBe(want === "dark");
        expect(localStorage.getItem(key)).toBe(keeps[i]);
      }
    },
  );

  it.each([
    { scheme: "light", other: "dark" },
    { scheme: "dark", other: "light" },
  ] as const)("端末が $scheme で書けなくても、そのあいだは押した方になる", ({ scheme, other }) => {
    device.scheme = scheme;
    denyStorage();
    const { toggle } = open();
    toggle();
    expect(shown()).toBe(other);
    // 端末の設定が変わっても、選んだ方のまま
    changeDevice(other);
    changeDevice(scheme);
    expect(shown()).toBe(other);
    toggle();
    expect(shown()).toBe(scheme);
  });

  it.each([
    { how: "押した", act: (toggle: () => void) => toggle() },
    { how: "端末の設定が変わった", act: () => changeDevice("dark") },
  ])("$how ときは、transition を止めたまま新しい色を計算させ、知らせる前に戻す", ({ act }) => {
    const { dark, toggle, scope } = open();
    const steps: string[] = [];
    vi.spyOn(html, "getBoundingClientRect").mockImplementation(() => {
      steps.push(`計算: ${html.className}`);
      return new DOMRect();
    });
    scope.run(() => watch(dark, () => steps.push(`知らせ: ${html.className}`), { flush: "sync" }));
    act(toggle);
    expect(steps).toStrictEqual(["計算: switching dark", "知らせ: dark"]);
    expect(html.className).toBe("dark");
  });

  it("知らせたときには、class も meta も変わっている", () => {
    const { dark, toggle, scope } = open();
    const seen: string[] = [];
    scope.run(() => watch(dark, () => seen.push(shown()), { flush: "sync" }));
    toggle();
    toggle();
    changeDevice("dark");
    expect(seen).toStrictEqual(["dark", "light", "dark"]);
  });
});

describe("画面ごと重ねて替える", () => {
  let updates: (() => Promise<void>)[];

  beforeEach(() => {
    updates = [];
    // ブラウザは、いまの画面をキャプチャしてから、後で update を呼ぶ
    Object.assign(document, {
      startViewTransition: (update: () => Promise<void>) => {
        updates.push(update);
        return { ready: Promise.reject(new Error("skipped")) };
      },
    });
  });

  afterEach(() => {
    Reflect.deleteProperty(document, "startViewTransition");
  });

  it("押したら、画面をキャプチャした後に替え、3D が描き直すまで待たせる", async () => {
    const { dark, toggle, scope } = open();
    const drawn: boolean[] = [];
    scope.run(() => watch(dark, (value) => drawn.push(value)));
    toggle();
    expect(shown()).toBe("light");
    await updates[0]?.();
    expect(shown()).toBe("dark");
    expect(drawn).toStrictEqual([true]);
  });

  it("替わる前に続けて押したら、元に戻す", async () => {
    const { toggle } = open();
    toggle();
    toggle();
    await Promise.all(updates.map((update) => update()));
    expect(updates).toHaveLength(2);
    expect(shown()).toBe("light");
  });

  it.each([
    { how: "動きを減らす設定で押した", act: (toggle: () => void) => toggle(), reduce: true },
    { how: "端末の設定が変わった", act: () => changeDevice("dark"), reduce: false },
  ])("$how ときは、すぐに替える", ({ act, reduce }) => {
    calm = reduce;
    const { toggle } = open();
    act(toggle);
    expect(updates).toStrictEqual([]);
    expect(shown()).toBe("dark");
  });
});

describe("途中で端末の設定が変わる", () => {
  it.each([
    { from: "light", to: "dark", saved: undefined, want: "dark" },
    { from: "dark", to: "light", saved: undefined, want: "light" },
    { from: "light", to: "dark", saved: "light", want: "light" },
    { from: "dark", to: "light", saved: "light", want: "light" },
    { from: "light", to: "dark", saved: "dark", want: "dark" },
    { from: "dark", to: "light", saved: "dark", want: "dark" },
  ] as const)("$from から $to で、覚えた値が $saved なら $want", ({ from, to, saved, want }) => {
    device.scheme = from;
    if (saved !== undefined) {
      localStorage.setItem(key, saved);
    }
    const { dark } = open();
    changeDevice(to);
    expect(shown()).toBe(want);
    expect(dark.value).toBe(want === "dark");
    expect(localStorage.getItem(key)).toBe(saved ?? null);
  });

  it.each([
    { presses: 1, want: "dark" },
    { presses: 2, want: "light" },
    { presses: 3, want: "dark" },
  ])("$presses 回押したあとに暗い方から明るい方へ戻すと $want", ({ presses, want }) => {
    const { toggle } = open();
    for (let i = 0; i < presses; i++) {
      toggle();
    }
    changeDevice("dark");
    expect(shown()).toBe("dark");
    changeDevice("light");
    expect(shown()).toBe(want);
  });

  it("スコープを閉じたら、変化を監視しない", () => {
    const { scope } = open();
    expect(device.listeners.size).toBe(1);
    scope.stop();
    expect(device.listeners.size).toBe(0);
  });
});
