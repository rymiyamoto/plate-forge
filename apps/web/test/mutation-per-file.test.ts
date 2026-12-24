import { existsSync, readFileSync } from "node:fs";

import { afterEach, describe, expect, it, vi } from "vitest";

import { check } from "../scripts/mutation-per-file.ts";
import type { Mode, Report } from "../scripts/mutation-per-file.ts";
import { canary, ignoreStaticFrom, incrementalFrom, mutateFrom } from "../stryker.config.ts";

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

// Stryker 10.2 の mutant-test-planner.js が付ける形
const isStatic = {
  status: "Ignored",
  static: true,
  statusReason: 'Static mutant (and "ignoreStatic" was enabled)',
};
const disabled = { status: "Ignored", statusReason: "Ignored using a comment" };
// 読み込み時とテスト中の両方で動き、一部のテストだけで流れた変異
const hybrid = (status: string) => ({ status, static: true });
const times = <T>(n: number, m: T): T[] => Array.from({ length: n }, () => m);
const note = (name: string, statics: number, valid: number) =>
  `${name}: static な変異 ${statics} 件は点に数えない（毎晩の全体で確かめる）。ほかの有効な変異は ${valid} 件`;
const allInvalid = (name: string) =>
  expect.stringContaining(`${name}: 変異が 0 件（すべて無効）。`) as string;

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
    const { errors, notes } = check(report({}), 85, { files: ["src/a.ts"] });
    expect(errors).toHaveLength(1);
    expect(errors[0]).toContain(`${canary} がレポートに無い。`);
    expect(errors[0]).toContain("名前が変わった");
    expect(notes).toStrictEqual([]);
  });

  it("差分で canary があれば、レポートに無いファイルは変異が 0 件として通す", () => {
    const { errors, notes } = check(report({ [canary]: file(1, 0), "src/a.ts": file(1, 0) }), 85, {
      files: ["src/a.ts", "src/types-only.ts"],
    });
    expect(errors).toStrictEqual([]);
    expect(notes).toStrictEqual(["src/types-only.ts: 変異が 0 件"]);
  });

  it("差分でも break を下回るファイルは落とす", () => {
    const { errors } = check(report({ [canary]: file(1, 0), "src/a.ts": file(1, 1) }), 85, {
      files: ["src/a.ts"],
    });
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
      { files: ["src/b.ts"] },
    );
    expect(errors).toHaveLength(1);
    expect(errors[0]).toMatch(/^src\/b\.ts: 変異が 0 件（すべて無効）。.*門から外れる/u);
  });

  it("差分で canary の変異がすべて無効なら、canary を確かめるよう落とす", () => {
    const { errors } = check(report({ [canary]: file(0, 0, ["Ignored"]) }), 85, {
      files: ["src/a.ts"],
    });
    expect(errors).toHaveLength(1);
    expect(errors[0]).toMatch(/^src\/main\.ts: 変異が 0 件（すべて無効）。canary は/u);
  });

  describe.each([
    {
      target: "ふつうのファイル",
      name: "src/a.ts",
      others: { [canary]: file(1, 0) } as Report["files"],
    },
    { target: "canary", name: canary, others: {} as Report["files"] },
  ])("static を外した差分で流した$target", ({ name, others }) => {
    it.each([
      { mix: "流れなかった static だけ", mutants: [isStatic], statics: 1, valid: 0 },
      { mix: "生き残った static だけ", mutants: [hybrid("Survived")], statics: 1, valid: 0 },
      { mix: "殺した static だけ", mutants: [hybrid("Killed")], statics: 1, valid: 0 },
      {
        mix: "static とエラー",
        mutants: [isStatic, { status: "CompileError" }],
        statics: 1,
        valid: 0,
      },
      {
        mix: "検出と static と無効化コメント",
        mutants: [{ status: "Killed" }, isStatic, disabled],
        statics: 1,
        valid: 1,
      },
      {
        mix: "検出と、いろいろな結果の static",
        mutants: [
          { status: "Killed" },
          isStatic,
          ...["Killed", "Timeout", "Survived", "NoCoverage"].map((s) => hybrid(s)),
        ],
        statics: 5,
        valid: 1,
      },
    ])("変異が$mix なら、件数を知らせて通す", ({ mutants, statics, valid }) => {
      expect(
        check(report({ ...others, [name]: { mutants } }), 85, {
          files: [name],
          ignoreStatic: true,
        }),
      ).toStrictEqual({ errors: [], notes: [note(name, statics, valid)] });
    });

    it.each([
      { mix: "無効化コメントだけ", mutants: [disabled] },
      { mix: "static な行の無効化コメントだけ", mutants: [{ ...disabled, static: true }] },
      { mix: "static のエラーだけ", mutants: [{ ...isStatic, status: "CompileError" }] },
      { mix: "static でないのに理由が同じものだけ", mutants: [{ ...isStatic, static: false }] },
    ])("変異が$mix なら落とす", ({ mutants }) => {
      expect(
        check(report({ ...others, [name]: { mutants } }), 85, {
          files: [name],
          ignoreStatic: true,
        }),
      ).toStrictEqual({ errors: [allInvalid(name)], notes: [] });
    });

    it.each([isStatic, hybrid("Killed"), hybrid("Survived")])(
      "%j のほかの変異をすべて無効化コメントで外したら、件数を知らせて落とす",
      (m) => {
        expect(
          check(report({ ...others, [name]: { mutants: [disabled, m] } }), 85, {
            files: [name],
            ignoreStatic: true,
          }),
        ).toStrictEqual({ errors: [allInvalid(name)], notes: [note(name, 1, 0)] });
      },
    );
  });

  it("static を外して web 全体を流したときは、ほかの変異をすべてコメントで外したファイルを知らせる", () => {
    const files = { "src/a.ts": file(1, 0), "src/b.ts": { mutants: [isStatic, disabled] } };
    expect(check(report(files), 85, { ignoreStatic: true })).toStrictEqual({
      errors: [],
      notes: [note("src/b.ts", 1, 0), "src/b.ts: 変異が 0 件（すべて無効）"],
    });
  });

  // src/a.ts のほかに、変異をすべて外した src/b.ts がある
  it.each([
    { name: "変えたファイル", changed: ["src/b.ts"], mutants: [disabled], fails: true },
    { name: "変えていないファイル", changed: ["src/a.ts"], mutants: [disabled], fails: false },
    {
      name: "変えたファイルで、static のほか",
      changed: ["src/b.ts"],
      mutants: [isStatic, disabled],
      fails: true,
    },
    {
      name: "変えたファイルで、static だけなら",
      changed: ["src/b.ts"],
      mutants: [isStatic],
      fails: false,
    },
  ])(
    "web 全体を流した差分で、変異をすべて外したのが$name なら落とすのは $fails",
    ({ changed, mutants, fails }) => {
      const files = { "src/a.ts": file(1, 0), "src/b.ts": { mutants } };
      const { errors } = check(report(files), 85, { changed, ignoreStatic: true });
      expect(errors).toStrictEqual(fails ? [allInvalid("src/b.ts")] : []);
    },
  );

  it("web 全体を流した差分で、変えたファイルがレポートに無ければ知らせる", () => {
    const mode = { changed: ["src/a.ts", "src/types.ts"], ignoreStatic: true };
    expect(check(report({ "src/a.ts": file(1, 0) }), 85, mode)).toStrictEqual({
      errors: [],
      notes: ["src/types.ts: 変異が 0 件"],
    });
  });

  it("static を外して web 全体を流したときも、static だけのファイルは落とさずに知らせる", () => {
    expect(
      check(report({ "src/a.ts": file(1, 0), "src/b.ts": { mutants: [isStatic] } }), 85, {
        ignoreStatic: true,
      }),
    ).toStrictEqual({ errors: [], notes: [note("src/b.ts", 1, 0)] });
  });

  // static 以外の 100 件に、数えれば点が動く static を 100 件混ぜる
  it.each([
    { name: "ちょうど 85", killed: 85, statics: "Survived", errors: [] },
    {
      name: "少し下",
      killed: 84,
      statics: "Killed",
      errors: [
        "src/a.ts: 84.00（84/100）が break の 85 を下回る",
        "合計: 84.00（84/100）が break の 85 を下回る",
      ],
    },
  ])("static を外した点が$name なら $errors", ({ killed, statics, errors }) => {
    const mutants = [...file(killed, 100 - killed).mutants, ...times(100, hybrid(statics))];
    expect(check(report({ "src/a.ts": { mutants } }), 85, { ignoreStatic: true })).toStrictEqual({
      errors,
      notes: [note("src/a.ts", 100, 100)],
    });
  });

  it.each([
    { name: "ちょうど 85", b: file(75, 25), total: [] },
    {
      name: "少し下",
      b: file(74, 26),
      total: ["合計: 84.50（169/200）が break の 85 を下回る"],
    },
  ])("static を外したときは、ファイルをまたいだ合計が$name かも見る", ({ b, total }) => {
    const { errors } = check(report({ "src/a.ts": file(95, 5), "src/b.ts": b }), 85, {
      ignoreStatic: true,
    });
    expect(errors).toStrictEqual([expect.stringMatching(/^src\/b\.ts: 7[45]\.00/u), ...total]);
  });

  it("static を外さない全体では、static の生き残りも数え、合計は Stryker に任せる", () => {
    const mutants = [...times(84, hybrid("Killed")), ...times(16, hybrid("Survived"))];
    expect(check(report({ "src/a.ts": { mutants } }), 85)).toStrictEqual({
      errors: ["src/a.ts: 84.00（84/100）が break の 85 を下回る"],
      notes: [],
    });
  });

  it("static を外しても、知らない状態があれば合計は出さずに、その理由だけで落とす", () => {
    const mutants = [{ status: "Pending", static: true }];
    const files = { "src/a.ts": { mutants }, "src/b.ts": file(1, 0) };
    expect(check(report(files), 85, { ignoreStatic: true }).errors).toStrictEqual([
      "src/a.ts: 知らない状態 Pending があり、数え方が決まらない",
    ]);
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
      { files },
    );
    expect(errors).toStrictEqual([
      "src/a.ts: 知らない状態 Pending・Gone があり、数え方が決まらない",
    ]);
  });
});

describe("前の結果を使って流したとき", () => {
  const weak = file(1, 1);

  it.each([
    {
      name: "差分では、流す一覧に無いファイルの前の結果を数えない",
      files: { [canary]: file(1, 0), "src/a.ts": file(1, 0), "src/old.ts": weak },
      mode: { files: ["src/a.ts"] },
      errors: [],
    },
    {
      name: "差分では、canary が無ければほかのファイルの前の結果が在っても落とす",
      files: { "src/a.ts": file(1, 0), "src/old.ts": file(1, 0) },
      mode: { files: ["src/a.ts"] },
      errors: [expect.stringMatching(/^src\/main\.ts がレポートに無い/u)],
    },
    {
      name: "web 全体では、どのファイルも数える",
      files: { [canary]: file(1, 0), "src/old.ts": weak },
      mode: {},
      errors: ["src/old.ts: 50.00（1/2）が break の 85 を下回る"],
    },
    {
      name: "web 全体でも、canary が無ければ落とす",
      files: { "src/a.ts": file(1, 0) },
      mode: {},
      errors: [expect.stringMatching(/^src\/main\.ts がレポートに無い/u)],
    },
  ] as { name: string; files: Report["files"]; mode: Mode; errors: unknown[] }[])(
    "$name",
    ({ files, mode, errors }) => {
      expect(check(report(files), 85, { ...mode, reused: true })).toStrictEqual({
        errors,
        notes: [],
      });
    },
  );

  it("差分の合計にも、流す一覧に無いファイルを入れない", () => {
    const files = { [canary]: file(1, 0), "src/a.ts": file(90, 10), "src/old.ts": file(0, 100) };
    const mode = { files: ["src/a.ts"], ignoreStatic: true, reused: true };
    expect(check(report(files), 85, mode)).toStrictEqual({ errors: [], notes: [] });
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
    const { default: config } = await import("../stryker.config.ts");
    expect(config).toMatchObject(want);
  });

  it.each([
    { raw: undefined, want: { incremental: false, force: false } },
    { raw: "reuse", want: { incremental: true, force: false } },
    { raw: "fresh", want: { incremental: true, force: true } },
  ])("STRYKER_INCREMENTAL が $raw なら $want", async ({ raw, want }) => {
    vi.stubEnv("STRYKER_INCREMENTAL", raw);
    vi.resetModules();
    const { default: config } = await import("../stryker.config.ts");
    expect(config).toMatchObject(want);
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
