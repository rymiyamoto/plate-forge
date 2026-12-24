import { existsSync, readFileSync } from "node:fs";

import { afterEach, describe, expect, it, vi } from "vitest";

import { check } from "../scripts/mutation-per-file.ts";
import type { Report } from "../scripts/mutation-per-file.ts";
import { canary, ignoreStaticFrom, mutateFrom } from "../stryker.config.ts";

// 検出 killed 件と生き残り survived 件、ほかの状態を others に並べる
function file(killed: number, survived: number, others: string[] = []) {
  return {
    mutants: [
      ...Array.from({ length: killed }, () => ({ status: "Killed" })),
      ...Array.from({ length: survived }, () => ({ status: "Survived" })),
      ...others.map((status) => ({ status })),
    ],
  };
}

const report = (files: Report["files"]): Report => ({ files });

describe(check, () => {
  // break 85 に対して、下・ちょうど・上・満点
  it.each([
    { name: "84.99（8499/10000）", killed: 8499, survived: 1501, below: true },
    { name: "84.995（16999/20000）", killed: 16_999, survived: 3001, below: true },
    { name: "ちょうど 85", killed: 85, survived: 15, below: false },
    { name: "85.01（8501/10000）", killed: 8501, survived: 1499, below: false },
    { name: "100", killed: 1, survived: 0, below: false },
  ])("スコアが $name なら下回るのは $below", ({ killed, survived, below }) => {
    const { errors } = check(report({ "src/a.ts": file(killed, survived) }), 85);
    expect(errors).toHaveLength(below ? 1 : 0);
  });

  it("下回ったら切り捨てたスコアと件数を出す", () => {
    const { errors } = check(report({ "src/a.ts": file(16_999, 3001) }), 85);
    expect(errors).toStrictEqual(["src/a.ts: 84.99（16999/20000）が break の 85 を下回る"]);
  });

  it.each([
    { name: "Timeout は検出に数える", others: ["Timeout"], want: [] },
    {
      name: "NoCoverage は生き残りに数える",
      others: ["NoCoverage"],
      want: ["src/a.ts: 90.00（9/10）が break の 95 を下回る"],
    },
    {
      name: "Ignored・CompileError・RuntimeError は数えない",
      others: ["Ignored", "CompileError", "RuntimeError"],
      want: [],
    },
  ])("$name", ({ others, want }) => {
    // 9 件の検出に 1 件足して 90 か 100 かを、break 95 で見分ける
    const { errors } = check(report({ "src/a.ts": file(9, 0, others) }), 95);
    expect(errors).toStrictEqual(want);
  });

  it.each([
    { name: "ファイルが無い", files: {} as Report["files"] },
    { name: "有効な変異が無い", files: { "src/a.ts": file(0, 0, ["Ignored"]) } },
  ])("全体で $name なら落とす", ({ files }) => {
    const { errors } = check(report(files), 85);
    expect(errors).toStrictEqual([
      "変異が 0 件。mutate や除外の設定と、置き場所のパスの glob の記号を確かめる",
    ]);
  });

  it("差分で canary がレポートに無ければ、どれにも当たらなかったとして落とす", () => {
    const { errors, notes } = check(report({}), 85, ["src/a.ts"]);
    expect(errors).toHaveLength(1);
    expect(errors[0]).toContain(`${canary} がレポートに無い。`);
    expect(errors[0]).toContain("名前が変わった");
    expect(notes).toStrictEqual([]);
  });

  it("差分で canary があれば、レポートに無いファイルは変異が 0 件として通す", () => {
    const { errors, notes } = check(report({ [canary]: file(1, 0), "src/a.ts": file(1, 0) }), 85, [
      "src/a.ts",
      "src/types-only.ts",
    ]);
    expect(errors).toStrictEqual([]);
    expect(notes).toStrictEqual(["src/types-only.ts: 変異が 0 件"]);
  });

  it("差分でも break を下回るファイルは落とす", () => {
    const { errors } = check(report({ [canary]: file(1, 0), "src/a.ts": file(1, 1) }), 85, [
      "src/a.ts",
    ]);
    expect(errors).toStrictEqual(["src/a.ts: 50.00（1/2）が break の 85 を下回る"]);
  });

  it("全体では、変異がすべて無効なファイルを落とさずに知らせる", () => {
    const { errors, notes } = check(
      report({ "src/a.ts": file(1, 0), "src/b.ts": file(0, 0, ["Ignored", "CompileError"]) }),
      85,
    );
    expect(errors).toStrictEqual([]);
    expect(notes).toStrictEqual(["src/b.ts: 変異が 0 件（すべて無効）"]);
  });

  it("差分で流したファイルの変異がすべて無効なら、門から外れたとして落とす", () => {
    const { errors } = check(
      report({ [canary]: file(1, 0), "src/b.ts": file(0, 0, ["Ignored"]) }),
      85,
      ["src/b.ts"],
    );
    expect(errors).toHaveLength(1);
    expect(errors[0]).toMatch(/^src\/b\.ts: 変異が 0 件（すべて無効）。.*門から外れる/u);
  });

  it("差分で canary の変異がすべて無効なら、canary を確かめるよう落とす", () => {
    const { errors } = check(report({ [canary]: file(0, 0, ["Ignored"]) }), 85, ["src/a.ts"]);
    expect(errors).toHaveLength(1);
    expect(errors[0]).toMatch(/^src\/main\.ts: 変異が 0 件（すべて無効）。canary は/u);
  });

  // Stryker 10 の実物のレポートにある Ignored の変異の形
  const isStatic = {
    status: "Ignored",
    statusReason: 'Static mutant (and "ignoreStatic" was enabled)',
  };
  const disabled = { status: "Ignored", statusReason: "Ignored using a comment" };
  const killed = { status: "Killed" };
  const survived = { status: "Survived" };
  const staticNote = "static のほかに有効な変異が 0 件（static は毎晩の全体で確かめる）";

  describe.each([
    {
      target: "ふつうのファイル",
      name: "src/a.ts",
      others: { [canary]: file(1, 0) } as Report["files"],
    },
    { target: "canary", name: canary, others: {} as Report["files"] },
  ])("差分で流した$target", ({ name, others }) => {
    it.each([
      { mix: "static だけ", mutants: [isStatic], errors: [], notes: [`${name}: ${staticNote}`] },
      {
        mix: "static と無効化コメント",
        mutants: [disabled, isStatic],
        errors: [],
        notes: [`${name}: ${staticNote}`],
      },
      { mix: "static と検出", mutants: [isStatic, killed], errors: [], notes: [] },
      {
        mix: "static と生き残り",
        mutants: [isStatic, survived],
        errors: [`${name}: 0.00（0/1）が break の 85 を下回る`],
        notes: [],
      },
      {
        mix: "無効化コメントだけ",
        mutants: [disabled],
        errors: [expect.stringContaining(`${name}: 変異が 0 件（すべて無効）。`)],
        notes: [],
      },
      {
        // Ignored でなければ理由の文言が同じでも static とみなさない
        mix: "理由だけ static と同じエラー",
        mutants: [{ ...isStatic, status: "CompileError" }],
        errors: [expect.stringContaining(`${name}: 変異が 0 件（すべて無効）。`)],
        notes: [],
      },
    ])("変異が$mix の場合", ({ mutants, errors, notes }) => {
      expect(check(report({ ...others, [name]: { mutants } }), 85, [name])).toStrictEqual({
        errors,
        notes,
      });
    });
  });

  it("差分で web 全体を流したとき、static だけのファイルは落とさずに知らせる", () => {
    expect(
      check(report({ "src/a.ts": file(1, 0), "src/b.ts": { mutants: [isStatic] } }), 85),
    ).toStrictEqual({ errors: [], notes: [`src/b.ts: ${staticNote}`] });
  });

  it.each([
    {
      name: "状態の無い変異がある",
      mutants: [{ status: "Killed" }, {}],
      want: "src/a.ts: 知らない状態 （状態なし） があり、数え方が決まらない",
    },
    {
      name: "知らない状態のファイルしか無い",
      mutants: [{ status: "Pending" }],
      want: "src/a.ts: 知らない状態 Pending があり、数え方が決まらない",
    },
  ])("全体で $name なら、その理由だけで落とす", ({ mutants, want }) => {
    const { errors } = check(report({ "src/a.ts": { mutants } }), 85);
    expect(errors).toStrictEqual([want]);
  });

  it.each([
    { name: "全体", files: undefined },
    { name: "差分", files: ["src/a.ts"] },
  ])("$name で知らない状態があれば、数から外さずに落とす", ({ files }) => {
    const { errors } = check(
      report({ [canary]: file(1, 0), "src/a.ts": file(9, 0, ["Pending", "Pending", "Gone"]) }),
      85,
      files,
    );
    expect(errors).toStrictEqual([
      "src/a.ts: 知らない状態 Pending・Gone があり、数え方が決まらない",
    ]);
  });
});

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

describe("Stryker の設定", () => {
  afterEach(() => {
    vi.unstubAllEnvs();
    vi.resetModules();
  });

  it.each([
    { raw: undefined, want: false },
    { raw: "true", want: true },
  ])("STRYKER_IGNORE_STATIC が $raw なら ignoreStatic は $want", async ({ raw, want }) => {
    vi.stubEnv("STRYKER_IGNORE_STATIC", raw);
    vi.resetModules();
    const { default: config } = await import("../stryker.config.ts");
    expect(config.ignoreStatic).toBe(want);
  });
});

describe("canary のファイル", () => {
  // 消えたり変異が 0 件になったりすると、差分版がどれにも当たらなかったとして毎回落ちる
  it("ファイルが在り、変異になる文字列（import の外）を持つ", () => {
    const url = new URL(`../${canary}`, import.meta.url);
    expect(existsSync(url)).toBe(true);
    const code = readFileSync(url, "utf8")
      .split("\n")
      .filter((l) => !l.startsWith("import "));
    expect(code.some((l) => /"[^"]+"/u.test(l))).toBe(true);
  });
});
