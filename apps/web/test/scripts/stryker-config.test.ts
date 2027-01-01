import { existsSync, readFileSync } from "node:fs";

import { afterEach, describe, expect, it, vi } from "vitest";

import { canary, ignoreStaticFrom, incrementalFrom, mutateFrom } from "../../stryker.config.ts";

describe(mutateFrom, () => {
  it.each([
    { name: "渡されない", raw: undefined, want: undefined },
    { name: "1 つ", raw: "src/a.ts", want: ["src/a.ts"] },
    { name: "空行を挟む", raw: "src/a.ts\n\nsrc/b.vue\n", want: ["src/a.ts", "src/b.vue"] },
    { name: "空白入り", raw: "src/a b.ts", want: ["src/a b.ts"] },
    { name: "途中に . と - と _", raw: "src/a.b-c_d.ts", want: ["src/a.b-c_d.ts"] },
  ])("一覧が $name なら $want", ({ raw, want }) => {
    expect(mutateFrom(raw)).toStrictEqual(want);
  });

  it.each([
    { name: "空", raw: "", want: "STRYKER_MUTATE が空" },
    { name: "改行だけ", raw: "\n", want: "STRYKER_MUTATE が空" },
    ...["*", "?", "[", "]", "{", "}", "(", ")", "!", "+", "@", "\\"].map((c) => ({
      name: `記号 ${c}`,
      raw: `src/a${c}b.ts`,
      want: "glob の記号か",
    })),
    { name: ". で始まる名前", raw: "src/.a.ts", want: "glob の記号か" },
    { name: ". で始まるディレクトリ", raw: ".x/a.ts", want: "glob の記号か" },
  ])("一覧が $name なら止める", ({ raw, want }) => {
    expect(() => mutateFrom(raw)).toThrow(want);
  });
});

describe(ignoreStaticFrom, () => {
  it.each([
    { raw: undefined, want: false },
    { raw: "true", want: true },
  ])("$raw なら $want", ({ raw, want }) => {
    expect(ignoreStaticFrom(raw)).toBe(want);
  });

  it.each(["", "false", "1", "TRUE"])("%j なら止める", (raw) => {
    expect(() => ignoreStaticFrom(raw)).toThrow("STRYKER_IGNORE_STATIC は true だけ");
  });
});

describe(incrementalFrom, () => {
  it.each([undefined, "reuse", "fresh"])("%j はそのまま返す", (raw) => {
    expect(incrementalFrom(raw)).toBe(raw);
  });

  it.each(["", "true", "Fresh"])("%j なら止める", (raw) => {
    expect(() => incrementalFrom(raw)).toThrow("STRYKER_INCREMENTAL は reuse か fresh だけ");
  });
});

describe("Stryker の設定", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.resetModules();
  });

  it.each([
    { raw: undefined, want: { ignoreStatic: false, thresholds: { break: 85 } } },
    { raw: "true", want: { ignoreStatic: true, thresholds: { break: null } } },
  ])("STRYKER_IGNORE_STATIC が $raw なら $want", async ({ raw, want }) => {
    vi.stubEnv("STRYKER_IGNORE_STATIC", raw);
    vi.resetModules();
    const { default: config } = await import("../../stryker.config.ts");
    expect(config).toMatchObject(want);
  });

  it.each([
    { raw: undefined, want: { incremental: false, force: false } },
    { raw: "reuse", want: { incremental: true, force: false } },
    { raw: "fresh", want: { incremental: true, force: true } },
  ])("STRYKER_INCREMENTAL が $raw なら $want", async ({ raw, want }) => {
    vi.stubEnv("STRYKER_INCREMENTAL", raw);
    vi.resetModules();
    const { default: config } = await import("../../stryker.config.ts");
    expect(config).toMatchObject(want);
  });
});

describe("canary のファイル", () => {
  // 消えたり変異が 0 件になったりすると、差分版がどれにも当たらなかったとして毎回落ちる
  it("ファイルが在り、変異になる文字列（import の外）を持つ", () => {
    const url = new URL(`../../${canary}`, import.meta.url);
    expect(existsSync(url)).toBe(true);
    const code = readFileSync(url, "utf8")
      .split("\n")
      .filter((l) => !l.startsWith("import "));
    expect(code.some((l) => /"[^"]+"/u.test(l))).toBe(true);
  });
});
