import {
  existsSync,
  mkdirSync,
  mkdtempSync,
  readFileSync,
  rmSync,
  symlinkSync,
  writeFileSync,
} from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { check, noMutants, sourcesIn } from "../../scripts/mutation-per-file.ts";
import type { Mode, Report } from "../../scripts/mutation-per-file.ts";
import { canary, ignoreStaticFrom, incrementalFrom, mutateFrom } from "../../stryker.config.ts";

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

  it("分けずに流した全体では、canary の変異がすべて無効でも知らせるだけ", () => {
    const files = { [canary]: file(0, 0, ["Ignored"]), "src/a.ts": file(1, 0) };
    expect(check(report(files), 85)).toStrictEqual({
      errors: [],
      notes: [`${canary}: 変異が 0 件（すべて無効）`],
    });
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
    const files = { [canary]: file(0, 0, ["Ignored"]), "src/a.ts": file(1, 0) };
    const { errors } = check(report(files), 85, { files: ["src/a.ts"] });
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

  it("web 全体を流した差分で、変異が無くてよいファイルを変えたら知らせる", () => {
    const files = ["src/a.ts", "src/types.ts"];
    const mode = { changed: files, sources: files, exempt: ["src/types.ts"], ignoreStatic: true };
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

const missing = (...names: string[]) =>
  `変異が 0 件のファイルがある:\n${names.map((n) => `  ${n}\n`).join("")}` +
  "対象から抜けたのなら、stryker.config.ts の mutate・除外の設定と、ファイルの名前（. で始まるものは拾われない）を直す。" +
  "型だけのファイルなら、scripts/mutation-per-file.ts の noMutants に理由を付けて足す";
const hasSome = (name: string) =>
  `${name}: 変異があるので、scripts/mutation-per-file.ts の noMutants から外す`;
const notFound = (name: string) =>
  `${name}: ファイルが無いので、scripts/mutation-per-file.ts の noMutants から外す`;

describe("門に掛かるはずのファイル", () => {
  const one = file(1, 0);
  const types = "src/types.ts";

  it.each([
    { name: "抜けなし", files: { "src/a.ts": one, "scripts/b.ts": one }, errors: [] },
    { name: "1 つ抜け", files: { "src/a.ts": one }, errors: [missing("scripts/b.ts")] },
    {
      name: "複数抜け",
      files: { "src/c.ts": one },
      errors: [missing("src/a.ts", "scripts/b.ts")],
    },
    {
      name: "変異が空のまま載る",
      files: { "src/a.ts": one, "scripts/b.ts": file(0, 0) },
      errors: [missing("scripts/b.ts")],
      notes: ["scripts/b.ts: 変異が 0 件（すべて無効）"],
    },
    {
      name: "一覧のファイルに変異がある",
      files: { "src/a.ts": one, "scripts/b.ts": one, [types]: one },
      errors: [hasSome(types)],
    },
  ] as { name: string; files: Report["files"]; errors: string[]; notes?: string[] }[])(
    "全体で$name",
    ({ files, errors, notes = [] }) => {
      const mode = { sources: ["src/a.ts", "scripts/b.ts", types], exempt: [types] };
      expect(check(report(files), 85, mode)).toStrictEqual({ errors, notes });
    },
  );

  it("全体で、変えていないファイルの抜けも落とし、変えたファイルに絞らない", () => {
    const mode = { sources: ["src/a.ts", "src/b.ts"], changed: ["src/a.ts"], ignoreStatic: true };
    expect(check(report({ "src/a.ts": one }), 85, mode)).toStrictEqual({
      errors: [missing("src/b.ts")],
      notes: [],
    });
  });

  it("全体で、一覧のファイルが無ければ落とす", () => {
    const mode = { sources: ["src/a.ts"], exempt: ["src/gone.ts"] };
    expect(check(report({ "src/a.ts": one }), 85, mode).errors).toStrictEqual([
      notFound("src/gone.ts"),
    ]);
  });

  it.each([
    { name: "変異が 1 つも無い", files: {}, reused: false, want: /^変異が 0 件。/u },
    {
      name: "canary が無い",
      files: { "src/a.ts": one },
      reused: true,
      want: /^src\/main\.ts がレポートに無い/u,
    },
  ] as { name: string; files: Report["files"]; reused: boolean; want: RegExp }[])(
    "全体で$name なら、抜けたファイルは並べない",
    ({ files, reused, want }) => {
      const mode = { sources: ["src/a.ts", "src/b.ts"], reused };
      expect(check(report(files), 85, mode).errors).toStrictEqual([expect.stringMatching(want)]);
    },
  );

  it.each([
    { name: "抜けなし", listed: ["src/a.ts"], files: { "src/a.ts": one }, errors: [] },
    {
      name: "1 つ抜け",
      listed: ["src/a.ts", "src/b.ts"],
      files: { "src/a.ts": one },
      errors: [missing("src/b.ts")],
    },
    {
      name: "複数抜け",
      listed: ["src/a.ts", "src/b.ts"],
      files: {},
      errors: [missing("src/a.ts", "src/b.ts")],
    },
    {
      name: "一覧にあるファイルを流した",
      listed: [types],
      files: {},
      errors: [],
      notes: [`${types}: 変異が 0 件`],
    },
    {
      name: "一覧にあるファイルに変異がある",
      listed: [types],
      files: { [types]: one },
      errors: [hasSome(types)],
    },
    {
      name: "流していない一覧のファイルに前の結果がある",
      listed: ["src/a.ts"],
      files: { "src/a.ts": one, [types]: one },
      errors: [],
    },
  ] as {
    name: string;
    listed: string[];
    files: Report["files"];
    errors: string[];
    notes?: string[];
  }[])("差分で$name", ({ listed, files, errors, notes = [] }) => {
    // src/other.ts は流していないので、レポートに無くてもよい
    const mode = { files: listed, sources: [...listed, "src/other.ts"], exempt: [types] };
    expect(check(report({ [canary]: one, ...files }), 85, mode)).toStrictEqual({ errors, notes });
  });

  // 並び順はそのまま出力に出る。src/empty.ts は変異の無い一覧のファイル、src/gone.ts は消えた一覧のファイル
  it.each([
    {
      name: "全体では、点・合計・一覧・抜け・消えたファイルの順",
      files: {
        "src/a.ts": file(1, 1),
        "src/c.ts": file(1, 3),
        "src/off.ts": file(0, 0, ["Ignored"]),
        [types]: one,
      },
      mode: { changed: ["src/empty.ts"] },
      errors: [
        "src/a.ts: 50.00（1/2）が break の 85 を下回る",
        "src/c.ts: 25.00（1/4）が break の 85 を下回る",
        "合計: 42.85（3/7）が break の 85 を下回る",
        hasSome(types),
        missing("src/b.ts"),
        notFound("src/gone.ts"),
      ],
      notes: ["src/off.ts: 変異が 0 件（すべて無効）", "src/empty.ts: 変異が 0 件"],
    },
    {
      name: "全体で当たっていなければ、変異が 0 件・canary・消えたファイルの順",
      files: {},
      mode: { reused: true },
      errors: [
        expect.stringMatching(/^変異が 0 件。/u),
        expect.stringMatching(/^src\/main\.ts がレポートに無い/u),
        notFound("src/gone.ts"),
      ],
      notes: [],
    },
    {
      name: "差分では、点・合計・一覧・抜けの順",
      files: {
        [canary]: { mutants: [...one.mutants, isStatic] },
        "src/a.ts": file(1, 2),
        [types]: one,
      },
      mode: { files: ["src/a.ts", "src/b.ts", types, "src/empty.ts"] },
      errors: [
        "src/a.ts: 33.33（1/3）が break の 85 を下回る",
        "合計: 60.00（3/5）が break の 85 を下回る",
        hasSome(types),
        missing("src/b.ts"),
      ],
      notes: [note(canary, 1, 1), "src/empty.ts: 変異が 0 件"],
    },
    {
      name: "差分で canary が無ければ、点・合計・canary の順",
      files: { "src/a.ts": file(1, 1) },
      mode: { files: ["src/a.ts", "src/b.ts", "src/empty.ts"] },
      errors: [
        "src/a.ts: 50.00（1/2）が break の 85 を下回る",
        "合計: 50.00（1/2）が break の 85 を下回る",
        expect.stringMatching(/^src\/main\.ts がレポートに無い/u),
      ],
      notes: [],
    },
  ] as { name: string; files: Report["files"]; mode: Mode; errors: unknown[]; notes: string[] }[])(
    "$name に並べる",
    ({ files, mode, errors, notes }) => {
      const common = {
        sources: ["src/a.ts", "src/b.ts", "src/c.ts", "src/off.ts", "src/empty.ts", types],
        exempt: [types, "src/empty.ts", "src/gone.ts"],
        ignoreStatic: true,
      };
      expect(check(report(files), 85, { ...common, ...mode })).toStrictEqual({ errors, notes });
    },
  );
});

describe("web 全体を台に分けたうちの担当", () => {
  const one = file(1, 0);
  const off = file(0, 0, ["Ignored"]);
  const types = "src/types.ts";
  const sources = ["src/a.ts", "src/b.ts", "src/other.ts", types];
  const statics = { mutants: [isStatic] };

  it.each([
    {
      name: "ほかの台のファイルは、レポートに無くてよい",
      files: { "src/a.ts": one, "src/b.ts": one },
    },
    {
      name: "担当がレポートに無ければ落とす",
      files: { "src/a.ts": one },
      errors: [missing("src/b.ts")],
    },
    {
      name: "担当が break を下回れば落とす",
      files: { "src/a.ts": one, "src/b.ts": file(84, 16) },
      errors: ["src/b.ts: 84.00（84/100）が break の 85 を下回る"],
    },
    {
      name: "担当でないファイルの前の結果は数えない",
      files: { "src/a.ts": one, "src/b.ts": one, "src/other.ts": file(0, 9) },
      mode: { reused: true },
    },
    {
      name: "変えていないファイルの変異がすべて無効なら、知らせるだけ",
      files: { "src/a.ts": one, "src/b.ts": off },
      mode: { changed: ["src/a.ts"] },
      notes: ["src/b.ts: 変異が 0 件（すべて無効）"],
    },
    {
      name: "変えたファイルの変異がすべて無効なら落とす",
      files: { "src/a.ts": one, "src/b.ts": off },
      mode: { changed: ["src/b.ts"] },
      errors: [allInvalid("src/b.ts")],
    },
    {
      name: "変異が無くてよいファイルは、変えていなければ知らせない",
      listed: ["src/a.ts", types],
      files: { "src/a.ts": one },
    },
    {
      name: "変異が無くてよいファイルを変えたら知らせる",
      listed: ["src/a.ts", types],
      files: { "src/a.ts": one },
      mode: { changed: [types] },
      notes: [`${types}: 変異が 0 件`],
    },
    {
      name: "変異が無くてよいファイルを変えても、担当でなければ知らせない",
      listed: ["src/a.ts"],
      files: { "src/a.ts": one },
      mode: { changed: [types] },
    },
    {
      name: "変異が無くてよいファイルに変異があれば落とす",
      listed: ["src/a.ts", types],
      files: { "src/a.ts": one, [types]: one },
      errors: [hasSome(types)],
    },
    {
      name: "一覧のファイルが無ければ、どの台でも落とす",
      files: { "src/a.ts": one, "src/b.ts": one },
      mode: { exempt: [types, "src/gone.ts"] },
      errors: [notFound("src/gone.ts")],
    },
    {
      name: "canary が無ければ、前の結果を使っていなくても落とす",
      files: { [canary]: undefined, "src/a.ts": one, "src/b.ts": one },
      errors: [expect.stringMatching(/^src\/main\.ts がレポートに無い/u)],
    },
    // canary が当たっていれば、有効な変異が 0 件の担当でも、分けずに流したときと同じく通す
    {
      name: "担当も canary も static だけなら通す",
      files: { [canary]: statics, "src/a.ts": statics, "src/b.ts": statics },
      mode: { ignoreStatic: true },
      notes: [canary, "src/a.ts", "src/b.ts"].map((f) => note(f, 1, 0)),
    },
    {
      name: "担当がコメントで外したものだけで、canary が static だけなら通す",
      files: { [canary]: statics, "src/a.ts": off, "src/b.ts": off },
      mode: { ignoreStatic: true },
      notes: [
        note(canary, 1, 0),
        "src/a.ts: 変異が 0 件（すべて無効）",
        "src/b.ts: 変異が 0 件（すべて無効）",
      ],
    },
    {
      name: "担当が変異の無くてよいファイルだけで、canary が static だけなら通す",
      listed: [types],
      files: { [canary]: statics },
      mode: { ignoreStatic: true },
      notes: [note(canary, 1, 0)],
    },
    // 除外の設定ですべての変異が無効になったときは、どの台の canary も無効になる
    {
      name: "canary も担当もすべて無効なら落とす",
      files: { [canary]: off, "src/a.ts": off, "src/b.ts": off },
      errors: [allInvalid(canary)],
      notes: ["src/a.ts", "src/b.ts"].map((f) => `${f}: 変異が 0 件（すべて無効）`),
    },
    {
      name: "どのファイルにも当たらなければ、canary が無いとして落とす",
      files: { [canary]: undefined },
      errors: [expect.stringMatching(/^src\/main\.ts がレポートに無い/u)],
    },
  ] as {
    name: string;
    listed?: string[];
    files: Record<string, Report["files"][string] | undefined>;
    mode?: Mode;
    errors?: unknown[];
    notes?: string[];
  }[])(
    "$name",
    ({ listed = ["src/a.ts", "src/b.ts"], files, mode = {}, errors = [], notes = [] }) => {
      const all = Object.entries({ [canary]: one, ...files }).filter(([, f]) => f !== undefined);
      expect(
        check(report(Object.fromEntries(all) as Report["files"]), 85, {
          files: listed,
          whole: true,
          sources,
          exempt: [types],
          ...mode,
        }),
      ).toStrictEqual({ errors, notes });
    },
  );
});

describe(sourcesIn, () => {
  let web: string;

  beforeEach(() => {
    web = mkdtempSync(path.join(tmpdir(), "sources-in-"));
  });

  afterEach(() => {
    rmSync(web, { recursive: true, force: true });
  });

  function put(name: string) {
    mkdirSync(path.dirname(path.join(web, name)), { recursive: true });
    writeFileSync(path.join(web, name), "");
  }

  it("サブディレクトリと隠しファイルを含む .ts・.vue だけを、名前の順に返す", () => {
    const want = [
      "scripts/.hidden/b.ts",
      "scripts/a.ts",
      "src/.hidden.ts",
      "src/App.vue",
      "src/a [1].ts",
      "src/d.ts",
      "src/deep/er/x.vue",
    ];
    for (const name of [
      ...want,
      "src/go.d.ts",
      "src/deep/env.d.ts",
      "src/style.css",
      "src/a.tsx",
      "src/ts",
      "src/dir.ts/readme.md",
      "test/a.test.ts",
      "vite.config.ts",
    ]) {
      put(name);
    }
    expect(sourcesIn(web)).toStrictEqual(want);
  });

  it("リンクのファイルも返す", () => {
    put("scripts/a.ts");
    put("src/a.ts");
    symlinkSync("a.ts", path.join(web, "src/link.ts"));
    expect(sourcesIn(web)).toStrictEqual(["scripts/a.ts", "src/a.ts", "src/link.ts"]);
  });

  it("src か scripts が無ければ止める", () => {
    put("src/a.ts");
    expect(() => sourcesIn(web)).toThrow("ENOENT");
  });

  it("このリポジトリの一覧のファイルと canary が在る", () => {
    expect(sourcesIn(path.join(import.meta.dirname, "../.."))).toStrictEqual(
      expect.arrayContaining([...noMutants, canary]),
    );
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
