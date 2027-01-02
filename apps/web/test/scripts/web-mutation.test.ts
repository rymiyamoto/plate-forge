import {
  chmodSync,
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

import { afterEach, beforeEach, describe, expect, it } from "vitest";

import type { Run } from "../../scripts/sys.ts";
import type { Env } from "../../scripts/ui.ts";
import { printer } from "../../scripts/ui.ts";
import { diffPaths, fullRun, main, plan, unsafeName } from "../../scripts/web-mutation.ts";

describe(unsafeName, () => {
  // git が引用する文字の境目（0x1f・0x20、0x7e・0x7f）と、" と \
  it.each([
    { name: "ふつう", f: "apps/web/src/a.ts", want: false },
    { name: "空白（0x20）", f: "apps/web/src/a b.ts", want: false },
    { name: "日本語", f: "apps/web/src/あ.ts", want: false },
    { name: "~（0x7e）", f: "apps/web/src/a~.ts", want: false },
    { name: "' は通す", f: "apps/web/src/a'b.ts", want: false },
    { name: "改行", f: "apps/web/src/a\nb.ts", want: true },
    { name: "タブ", f: "apps/web/src/a\tb.ts", want: true },
    { name: "NUL の次の 0x01", f: "apps/web/src/a\u0001.ts", want: true },
    { name: "0x1f", f: "apps/web/src/a\u001F.ts", want: true },
    { name: "DEL（0x7f）", f: "apps/web/src/a\u007F.ts", want: true },
    { name: '"', f: 'apps/web/src/a"b.ts', want: true },
    { name: "\\", f: String.raw`apps/web/src/a\b.ts`, want: true },
  ])("$name なら $want", ({ f, want }) => {
    expect(unsafeName(f)).toBe(want);
  });
});

describe("web 全体を実行する差分", () => {
  it.each([
    ["apps/web/test/a.test.ts", true],
    ["apps/web/test/sub/x.ts", true],
    ["apps/web/scripts/web-mutation.ts", true],
    ["apps/web/scripts/mutation-per-file.ts", true],
    ["apps/web/vitest.config.ts", true],
    ["apps/web/stryker.config.ts", true],
    ["apps/web/package.json", true],
    ["apps/web/package-lock.json", true],
    ["Makefile", true],
    ["mise.lock", true],
    [".github/workflows/web-mutation.yml", true],
    [".github/workflows/actions.lock", true],
    ["apps/web/src/a.ts", false],
    ["apps/web/vitest.config.ts.bak", false],
    ["apps/web/package.jsonx", false],
    ["apps/web/testx/a.ts", false],
    ["apps/web/src/test/a.ts", false],
    ["sub/Makefile", false],
    ["sub/apps/web/test/a.test.ts", false],
    ["apps/web/stryker.config.ts.bak", false],
    ["Makefile.local", false],
    ["mise.toml", false],
    ["mise.lock.bak", false],
    [".github/workflows/web-lint.yml", false],
    ["apps/web/vite.config.ts", false],
  ])("%s なら %s", (f, want) => {
    expect(fullRun.test(f)).toBe(want);
  });

  it("全体を実行する条件のファイルは、差分を見る範囲に入っている", () => {
    const outside = [
      "Makefile",
      "mise.lock",
      ".github/workflows/web-mutation.yml",
      ".github/workflows/actions.lock",
    ];
    expect(outside.every((f) => diffPaths.includes(f))).toBe(true);
    expect(diffPaths).toContain("apps/web");
  });
});

const all = () => true;

describe(plan, () => {
  it.each([
    { name: "差分なし", changed: [], isFile: all, want: { kind: "none" } },
    {
      name: "src 以外だけ",
      changed: ["apps/web/index.html", "apps/web/e2e/a.spec.ts"],
      isFile: all,
      want: { kind: "none" },
    },
    {
      name: "src の .ts と .vue",
      changed: ["apps/web/src/a.ts", "apps/web/src/c/B.vue"],
      isFile: all,
      want: { kind: "files", files: ["src/a.ts", "src/c/B.vue"] },
    },
    {
      name: ".d.ts と別の拡張子は除く",
      changed: [
        "apps/web/src/a.d.ts",
        "apps/web/src/a.css",
        "apps/web/src/a.tsx",
        "apps/web/src/b.ts",
      ],
      isFile: all,
      want: { kind: "files", files: ["src/b.ts"] },
    },
    {
      name: "消えたファイルは除く",
      changed: ["apps/web/src/gone.ts", "apps/web/src/b.ts"],
      isFile: (f: string) => f !== "apps/web/src/gone.ts",
      want: { kind: "files", files: ["src/b.ts"] },
    },
    {
      name: "消えたファイルだけ",
      changed: ["apps/web/src/gone.ts"],
      isFile: () => false,
      want: { kind: "none" },
    },
    {
      name: "src の外の .ts",
      changed: ["apps/web/srcx/a.ts", "apps/web/a.ts", "src/a.ts", "x/apps/web/src/a.ts"],
      isFile: all,
      want: { kind: "none" },
    },
    {
      name: "src と一緒にテストを変えたら全体で、変えた src も返す",
      changed: ["apps/web/src/a.ts", "apps/web/src/gone.ts", "apps/web/test/a.test.ts"],
      isFile: (f: string) => f !== "apps/web/src/gone.ts",
      want: { kind: "all", changed: ["src/a.ts"] },
    },
    {
      name: "消えたテストでも全体",
      changed: ["apps/web/test/gone.test.ts"],
      isFile: () => false,
      want: { kind: "all", changed: [] },
    },
  ])("$name", ({ changed, isFile, want }) => {
    expect(plan(changed, isFile)).toStrictEqual(want);
  });
});

let root: string;

beforeEach(() => {
  root = mkdtempSync(path.join(tmpdir(), "web-mutation-"));
});

afterEach(() => {
  rmSync(root, { recursive: true, force: true });
});

const sha = (c: string) => c.repeat(40);
const ok = (o: string): Run => ({ ok: true, out: o });

interface Fake {
  revParse?: Run;
  mergeBase?: Run;
  diff?: Run;
  // 引数の先頭（npm か node）ごとの結果
  exec?: Partial<Record<string, Run>>;
  env?: Env;
}

function arrange(fake: Fake, files: string[] = []) {
  for (const f of files) {
    mkdirSync(path.dirname(path.join(root, f)), { recursive: true });
    writeFileSync(path.join(root, f), "");
  }
  const gitCalls: string[][] = [];
  const execCalls: { argv: string[]; env: Env }[] = [];
  const out: string[] = [];
  const err: string[] = [];
  const deps = {
    root,
    env: fake.env ?? { MUTATION_BASE: "origin/main", PATH: "/bin" },
    git: (args: string[]): Run => {
      gitCalls.push(args);
      switch (args[0]) {
        case "rev-parse": {
          return fake.revParse ?? ok(`${sha("b")}\n`);
        }
        case "merge-base": {
          return fake.mergeBase ?? ok(`${sha("m")}\n`);
        }
        default: {
          return fake.diff ?? ok("");
        }
      }
    },
    exec: (argv: string[], env: Env): Run => {
      execCalls.push({ argv, env });
      return fake.exec?.[argv[0] === process.execPath ? "node" : (argv[0] ?? "")] ?? ok("");
    },
    printer: printer(
      (s) => out.push(s),
      (s) => err.push(s),
      false,
    ),
    execArgv: ["--flag"],
  };
  return { deps, gitCalls, execCalls, out, err };
}

const strykerArgv = ["npm", "run", "mutation", "--prefix", "./apps/web"];
const perFileArgv = [process.execPath, "--flag", "apps/web/scripts/mutation-per-file.ts"];

describe(main, () => {
  it.each([
    { name: "引数なし", args: [] },
    { name: "npm が無い", args: ["diff"] },
    { name: "知らない実行方法", args: ["some", "npm"] },
    { name: "突き合わせに npm", args: ["merge", "npm"] },
  ])("$name なら使い方を出して 2 で終わる", ({ args }) => {
    const a = arrange({});
    expect(main(args, a.deps)).toBe(2);
    expect(a.err[0]).toMatch(/^NG 使い方: /u);
    expect(a.gitCalls).toStrictEqual([]);
    expect(a.execCalls).toStrictEqual([]);
  });

  it("全体は前のレポートを消し、STRYKER_ で始まる外からの指定を外して実行する", () => {
    const a = arrange(
      {
        env: {
          STRYKER_MUTATE: "src/x.ts",
          STRYKER_IGNORE_STATIC: "true",
          STRYKER_INCREMENTAL: "reuse",
          PATH: "/bin",
        },
      },
      ["apps/web/reports/mutation/mutation.json"],
    );
    expect(main(["all", "npm"], a.deps)).toBe(0);
    expect(existsSync(path.join(root, "apps/web/reports/mutation"))).toBe(false);
    expect(a.execCalls).toStrictEqual([
      { argv: strykerArgv, env: { PATH: "/bin" } },
      { argv: perFileArgv, env: { PATH: "/bin" } },
    ]);
    expect(a.gitCalls).toStrictEqual([]);
    expect(a.out).toStrictEqual([
      "[1/3] OK 前のレポートを消す\n",
      "[2/3] OK Stryker を実行する\n",
      "[3/3] OK ファイルごとのスコアを確かめる\n",
      "OK web 全体のミューテーションテストが通った\n",
    ]);
  });

  it("npm のコマンドは分けて渡したまま前に付ける", () => {
    const a = arrange({});
    expect(main(["all", "mise", "exec", "--", "npm"], a.deps)).toBe(0);
    expect(a.execCalls[0]?.argv).toStrictEqual(["mise", "exec", "--", ...strykerArgv]);
  });

  it("前のレポートを消せなければ、実行せずに止める", () => {
    const a = arrange({}, ["apps/web/reports/mutation/mutation.json"]);
    chmodSync(path.join(root, "apps/web/reports/mutation"), 0o555);
    try {
      expect(main(["all", "npm"], a.deps)).toBe(1);
    } finally {
      chmodSync(path.join(root, "apps/web/reports/mutation"), 0o755);
    }
    expect(a.execCalls).toStrictEqual([]);
    expect(a.out).toStrictEqual(["[1/3] NG 前のレポートを消す\n"]);
    expect(a.err[0]).toMatch(/^ {6}apps\/web\/reports\/mutation を消せない: \S/u);
  });

  it.each([
    { name: "途中", link: "apps/web/reports" },
    { name: "最後", link: "apps/web/reports/mutation" },
  ])("レポートの置き場所の $name がシンボリックリンクなら、消さずに止める", ({ link }) => {
    const a = arrange({}, ["elsewhere/keep"]);
    mkdirSync(path.dirname(path.join(root, link)), { recursive: true });
    symlinkSync(path.join(root, "elsewhere"), path.join(root, link));
    expect(main(["all", "npm"], a.deps)).toBe(1);
    expect(existsSync(path.join(root, "elsewhere/keep"))).toBe(true);
    expect(a.execCalls).toStrictEqual([]);
    expect(a.err).toStrictEqual([`      ${link} がシンボリックリンク\n`]);
  });

  it.each([
    {
      name: "Stryker",
      exec: { npm: { ok: false, why: "npm が終了コード 1 で終わった" } as Run },
      calls: 1,
      step: "[2/3] NG Stryker を実行する\n",
    },
    {
      name: "ファイルごとの検査",
      exec: { node: { ok: false, why: "node が終了コード 1 で終わった" } as Run },
      calls: 2,
      step: "[3/3] NG ファイルごとのスコアを確かめる\n",
    },
  ])("$name が落ちたら 1 で止める", ({ exec, calls, step }) => {
    const a = arrange({ exec });
    expect(main(["all", "npm"], a.deps)).toBe(1);
    expect(a.execCalls).toHaveLength(calls);
    expect(a.out.at(-1)).toBe(step);
  });

  it.each([
    { name: "無い", env: { PATH: "/bin" } },
    { name: "空", env: { MUTATION_BASE: "" } },
  ])("差分で MUTATION_BASE が $name なら git を呼ばずに止める", ({ env }) => {
    const a = arrange({ env });
    expect(main(["diff", "npm"], a.deps)).toBe(1);
    expect(a.err).toStrictEqual(["NG MUTATION_BASE が空\n"]);
    expect(a.gitCalls).toStrictEqual([]);
  });

  it("差分は MUTATION_BASE をコミットにし、分かれ目から HEAD までの範囲を NUL 区切りで読む", () => {
    const a = arrange({});
    expect(main(["diff", "npm"], a.deps)).toBe(0);
    expect(a.gitCalls).toStrictEqual([
      ["rev-parse", "--verify", "--quiet", "--end-of-options", "origin/main^{commit}"],
      ["merge-base", sha("b"), "HEAD"],
      ["diff", "-z", "--no-renames", "--name-only", sha("m"), "HEAD", "--", ...diffPaths],
    ]);
  });

  it.each([
    {
      name: "コミットを指さない",
      fake: {
        revParse: { ok: false, why: "git が終了コード 1 で終わった", status: 1, said: "" } as Run,
      },
      step: "[1/6] NG MUTATION_BASE をコミットに解決する\n",
      want: "MUTATION_BASE がコミットを指していない（浅い clone で取れていないことも）: origin/main\n",
      notWant: "git が終了コード",
    },
    {
      name: "rev-parse が空を返す",
      fake: { revParse: { ok: true, out: "\n" } as Run },
      step: "[1/6] NG MUTATION_BASE をコミットに解決する\n",
      want: "MUTATION_BASE がコミットを指していない（浅い clone で取れていないことも）: origin/main\n",
      notWant: "git が終了コード",
    },
    {
      name: "分かれ目が無い",
      fake: {
        mergeBase: { ok: false, why: "git が終了コード 1 で終わった", status: 1, said: "" } as Run,
      },
      step: "[2/6] NG HEAD との分かれ目を探す\n",
      want: "MUTATION_BASE と HEAD の分かれ目が無い（浅い clone で取れていないことも）: origin/main\n",
      notWant: "git が終了コード",
    },
    {
      name: "分かれ目が空",
      fake: { mergeBase: { ok: true, out: "" } as Run },
      step: "[2/6] NG HEAD との分かれ目を探す\n",
      want: "MUTATION_BASE と HEAD の分かれ目が無い（浅い clone で取れていないことも）: origin/main\n",
      notWant: "git が終了コード",
    },
    {
      name: "差分を読めない",
      fake: { diff: { ok: false, why: "git が終了コード 128 で終わった" } as Run },
      step: "[3/6] NG 差分のファイルを読む\n",
      want: "差分のファイルを読めない: git が終了コード 128",
      notWant: "浅い clone",
    },
    ...[
      { name: "git が無い", why: "git が見つからない" },
      {
        name: "リポジトリでない",
        why: "git が終了コード 128 で終わった: fatal: not a git repository",
        status: 128,
        said: "fatal: not a git repository",
      },
      {
        name: "128 で理由を書かずに終わった",
        why: "git が終了コード 128 で終わった",
        status: 128,
        said: "",
      },
      { name: "signal で止まった", why: "git が SIGTERM で止まった", said: "" },
      {
        name: "1 で終わったが理由を書いた",
        why: "git が終了コード 1 で終わった: fatal: x",
        status: 1,
        said: "fatal: x",
      },
    ].flatMap(({ name, ...r }) => [
      {
        name: `rev-parse で${name}`,
        fake: { revParse: { ok: false, ...r } as Run },
        step: "[1/6] NG MUTATION_BASE をコミットに解決する\n",
        want: `      ${r.why}\n`,
        notWant: "浅い clone",
      },
      {
        name: `merge-base で${name}`,
        fake: { mergeBase: { ok: false, ...r } as Run },
        step: "[2/6] NG HEAD との分かれ目を探す\n",
        want: `      ${r.why}\n`,
        notWant: "浅い clone",
      },
    ]),
    {
      name: "改行を含む名前がある",
      fake: { diff: { ok: true, out: "apps/web/src/a.ts\0apps/web/src/b\nc.ts\0" } as Run },
      step: "[3/6] NG 差分のファイルを読む\n",
      want: String.raw`改行や引用符を含むファイル名は扱えない: "apps/web/src/b\nc.ts"`,
      notWant: "浅い clone",
    },
  ])("$name なら Stryker を実行せずに止める", ({ fake, step, want, notWant }) => {
    const a = arrange(fake, ["apps/web/src/a.ts"]);
    expect(main(["diff", "npm"], a.deps)).toBe(1);
    expect(a.out.at(-1)).toBe(step);
    expect(a.err).toHaveLength(1);
    expect(a.err[0]).toContain(want);
    expect(a.err[0]).not.toContain(notWant);
    expect(a.execCalls).toStrictEqual([]);
  });

  it("差分に対象が無ければ実行せずに 0 で終わる", () => {
    const a = arrange({ diff: { ok: true, out: "apps/web/index.html\0apps/web/src/gone.ts\0" } });
    expect(main(["diff", "npm"], a.deps)).toBe(0);
    expect(a.execCalls).toStrictEqual([]);
    expect(a.out.at(-1)).toBe(
      "OK 差分に変異の対象の web のファイルがないので、残りの手順（4〜6: Stryker）は実行しない\n",
    );
  });

  it("差分の在るファイルだけを STRYKER_MUTATE に 1 行ずつ渡し、static を外す", () => {
    const a = arrange(
      {
        diff: {
          ok: true,
          out: "apps/web/src/a.ts\0apps/web/src/gone.ts\0apps/web/src/x y/B.vue\0",
        },
      },
      ["apps/web/src/a.ts", "apps/web/src/x y/B.vue"],
    );
    expect(main(["diff", "npm"], a.deps)).toBe(0);
    const env = {
      MUTATION_BASE: "origin/main",
      PATH: "/bin",
      STRYKER_MUTATE: "src/a.ts\nsrc/x y/B.vue",
      STRYKER_IGNORE_STATIC: "true",
    };
    expect(a.execCalls).toStrictEqual([
      { argv: strykerArgv, env },
      { argv: perFileArgv, env },
    ]);
    expect(a.out).toContain("実行対象: src/x y/B.vue\n");
    expect(a.out.at(-1)).toBe("OK 差分のミューテーションテストが通った\n");
  });

  it("差分の手順と Stryker の手順を通しで数える", () => {
    const a = arrange({ diff: { ok: true, out: "apps/web/src/a.ts\0" } }, ["apps/web/src/a.ts"]);
    expect(main(["diff", "npm"], a.deps)).toBe(0);
    expect(a.out.filter((l) => l.startsWith("["))).toStrictEqual([
      "[1/6] OK MUTATION_BASE をコミットに解決する\n",
      "[2/6] OK HEAD との分かれ目を探す\n",
      "[3/6] OK 差分のファイルを読む\n",
      "[4/6] OK 前のレポートを消す\n",
      "[5/6] OK Stryker を実行する\n",
      "[6/6] OK ファイルごとのスコアを確かめる\n",
    ]);
  });

  it("途中が通常のファイルになった名前は対象にしない", () => {
    const a = arrange({ diff: { ok: true, out: "apps/web/src/f/x.ts\0" } }, ["apps/web/src/f"]);
    expect(main(["diff", "npm"], a.deps)).toBe(0);
    expect(a.execCalls).toStrictEqual([]);
  });

  it("レポートの置き場所の途中が通常のファイルなら、実行せずに止める", () => {
    const a = arrange({}, ["apps/web/reports"]);
    expect(main(["all", "npm"], a.deps)).toBe(1);
    expect(a.execCalls).toStrictEqual([]);
    expect(a.err[0]).toMatch(/^ {6}apps\/web\/reports\/mutation を調べられない: ENOTDIR/u);
  });

  it("差分のファイルを調べられなければ、無いとみなさずに止める", () => {
    const a = arrange({ diff: { ok: true, out: "apps/web/src/a.ts\0" } }, ["apps/web/src/a.ts"]);
    chmodSync(path.join(root, "apps/web/src"), 0o000);
    try {
      expect(main(["diff", "npm"], a.deps)).toBe(1);
    } finally {
      chmodSync(path.join(root, "apps/web/src"), 0o755);
    }
    expect(a.execCalls).toStrictEqual([]);
    expect(a.err).toStrictEqual([
      expect.stringMatching(/^NG 差分のファイルを調べられない: EACCES/u),
    ]);
  });

  it("ディレクトリになった名前は対象にしない", () => {
    const a = arrange({ diff: { ok: true, out: "apps/web/src/d.ts\0" } }, [
      "apps/web/src/d.ts/inner",
    ]);
    expect(main(["diff", "npm"], a.deps)).toBe(0);
    expect(a.execCalls).toStrictEqual([]);
  });

  it("テストを変えた差分は STRYKER_MUTATE を外して全体を実行し、変えた src を検査に渡す", () => {
    const a = arrange(
      {
        diff: { ok: true, out: "apps/web/src/a.ts\0apps/web/test/a.test.ts\0" },
        env: { MUTATION_BASE: "main", STRYKER_MUTATE: "src/a.ts" },
      },
      ["apps/web/src/a.ts"],
    );
    expect(main(["diff", "npm"], a.deps)).toBe(0);
    expect(a.out).toContain("テスト・設定・実行方法を変えたので web 全体を実行する\n");
    expect(a.execCalls.map((c) => c.argv)).toStrictEqual([
      strykerArgv,
      [...perFileArgv, "src/a.ts"],
    ]);
    expect(a.execCalls.map((c) => c.env)).toStrictEqual([
      { MUTATION_BASE: "main", STRYKER_IGNORE_STATIC: "true" },
      { MUTATION_BASE: "main", STRYKER_IGNORE_STATIC: "true" },
    ]);
  });
});

describe("web 全体を実行する差分で変えた src の名前", () => {
  it.each(["src/.b.ts", "src/.x/b.ts", "src/[id].ts"])("%s なら実行せずに止める", (name) => {
    const a = arrange(
      { diff: ok(`apps/web/test/a.test.ts\0apps/web/src/a.ts\0apps/web/${name}\0`) },
      ["apps/web/src/a.ts", `apps/web/${name}`],
    );
    expect(main(["diff", "npm"], a.deps)).toBe(1);
    expect(a.execCalls).toStrictEqual([]);
    expect(a.err).toStrictEqual([
      `NG glob の記号か . で始まる名前を含むファイルは扱えない: ${name}\n`,
    ]);
  });

  it("変えた src が無ければ、確かめずに実行する", () => {
    const a = arrange({ diff: ok("apps/web/test/a.test.ts\0") });
    expect(main(["diff", "npm"], a.deps)).toBe(0);
    expect(a.execCalls.map((c) => c.argv)).toStrictEqual([strykerArgv, perFileArgv]);
  });
});

const resultsFile = "apps/web/reports/stryker-incremental.json";

const results = (source: string) =>
  JSON.stringify({
    files: { "src/a.ts": { source, mutants: [{ status: "Killed" }] } },
    testFiles: {},
  });
const dropped = JSON.stringify({ files: {}, testFiles: {} });

// 前の結果を置いて実行し、残った中身と Stryker への指定を返す。src/a.ts の今の中身は空
function runWith(args: string[], incremental: string | undefined, before?: string) {
  const env: Env = { MUTATION_BASE: "main" };
  if (incremental !== undefined) {
    env.MUTATION_INCREMENTAL = incremental;
  }
  const a = arrange({ env, diff: ok("apps/web/src/a.ts\0") }, ["apps/web/src/a.ts"]);
  const p = path.join(root, resultsFile);
  if (before !== undefined) {
    mkdirSync(path.dirname(p), { recursive: true });
    writeFileSync(p, before);
  }
  const code = main(args, a.deps);
  return {
    ...a,
    code,
    after: existsSync(p) ? readFileSync(p, "utf8") : undefined,
    given: a.execCalls.map((c) => c.env.STRYKER_INCREMENTAL),
  };
}

describe("前の結果", () => {
  it.each([
    { name: "無い", incremental: undefined },
    { name: "空", incremental: "" },
  ])("MUTATION_INCREMENTAL が$name なら、読みも消しもせずに全部実行する", ({ incremental }) => {
    for (const mode of ["all", "diff"]) {
      const r = runWith([mode, "npm"], incremental, "x");
      expect(r).toMatchObject({ code: 0, after: "x", given: [undefined, undefined] });
    }
  });

  it.each(["false", "1", "TRUE"])("MUTATION_INCREMENTAL が %j なら止める", (incremental) => {
    const r = runWith(["all", "npm"], incremental, "x");
    expect(r).toMatchObject({ code: 1, after: "x", given: [] });
    expect(r.err).toStrictEqual([
      `NG MUTATION_INCREMENTAL は true だけを受け付ける: "${incremental}"\n`,
    ]);
  });

  it("全体は前の結果を消し、fresh で実行する", () => {
    const r = runWith(["all", "npm"], "true", results(""));
    expect(r).toMatchObject({ code: 0, given: ["fresh", "fresh"] });
    expect(r.after).toBeUndefined();
    expect(r.out.slice(0, 3)).toStrictEqual([
      "[1/4] OK 前のレポートを消す\n",
      "[2/4] OK 前の結果を消す\n",
      "[3/4] OK Stryker を実行する\n",
    ]);
  });

  it.each([
    { name: "無い", before: undefined, want: undefined },
    { name: "壊れている", before: "{", want: undefined },
    { name: "今の中身と同じ", before: results(""), want: results("") },
    { name: "今の中身と違う", before: results("old"), want: dropped },
    {
      name: "消えたファイルのもの",
      before: results("").replace("src/a.ts", "src/gone.ts"),
      want: dropped,
    },
  ])("差分は前の結果が$name なら、使えるものだけを残して reuse で実行する", ({ before, want }) => {
    const r = runWith(["diff", "npm"], "true", before);
    expect(r).toMatchObject({ code: 0, given: ["reuse", "reuse"] });
    expect(r.after).toBe(want);
    expect(r.out).toContain("[5/7] OK 前の結果のうち使えるものを残す\n");
  });

  it("対象が無ければ、増えた手順も省いたと言う", () => {
    const a = arrange({ env: { MUTATION_BASE: "main", MUTATION_INCREMENTAL: "true" } });
    expect(main(["diff", "npm"], a.deps)).toBe(0);
    expect(a.out.at(-1)).toContain("残りの手順（4〜7: Stryker）");
  });

  it.each(["all", "diff"])("%s で前の結果がシンボリックリンクなら、実行せずに止める", (mode) => {
    const a = arrange(
      {
        env: { MUTATION_BASE: "main", MUTATION_INCREMENTAL: "true" },
        diff: ok("apps/web/src/a.ts\0"),
      },
      ["apps/web/src/a.ts", "keep.json", "apps/web/reports/x"],
    );
    symlinkSync(path.join(root, "keep.json"), path.join(root, resultsFile));
    expect(main([mode, "npm"], a.deps)).toBe(1);
    expect(a.execCalls).toStrictEqual([]);
    expect(a.err).toStrictEqual([`      ${resultsFile} がシンボリックリンク\n`]);
    expect(existsSync(path.join(root, "keep.json"))).toBe(true);
  });

  it("前の結果を消せなければ、実行せずに止める", () => {
    const a = arrange({ env: { MUTATION_INCREMENTAL: "true" } }, [`${resultsFile}/x`]);
    expect(main(["all", "npm"], a.deps)).toBe(1);
    expect(a.execCalls).toStrictEqual([]);
    expect(a.err[0]).toContain(`${resultsFile} を整えられない: `);
  });
});

describe("ファイルごとの検査の子", () => {
  // 止まるフラグや値を次の引数に取るフラグも、選ばずにそのまま渡す
  it("親の execArgv をそのまま付ける", () => {
    const a = arrange({});
    a.deps.execArgv = ["--inspect-brk", "--watch-kill-signal", "SIGINT", "--no-warnings"];
    expect(main(["all", "npm"], a.deps)).toBe(0);
    expect(a.execCalls[1]?.argv).toStrictEqual([
      process.execPath,
      "--inspect-brk",
      "--watch-kill-signal",
      "SIGINT",
      "--no-warnings",
      "apps/web/scripts/mutation-per-file.ts",
    ]);
  });
});

// 文字数の順に c・a・b・main なので、2 シャードなら [c, main] と [a, b]。a は c より文字は少なくバイトは多い
const sizes: Record<string, string> = {
  "src/a.ts": "あいう",
  "src/b.ts": "bb",
  "src/main.ts": "m",
  "scripts/c.ts": "cccc",
};
const shardTargets = { "scripts/c.ts": 4, "src/a.ts": 3, "src/b.ts": 2, "src/main.ts": 1 };

function arrangeShard(fake: Fake & { env: Env }, more: Record<string, string> = {}) {
  const a = arrange(fake);
  for (const [f, content] of Object.entries({ ...sizes, ...more })) {
    const p = path.join(root, "apps/web", f);
    mkdirSync(path.dirname(p), { recursive: true });
    writeFileSync(p, content);
  }
  return a;
}

describe("シャードに分けて実行する", () => {
  it.each([
    { shard: "1/2", mine: "scripts/c.ts\nsrc/main.ts" },
    { shard: "2/2", mine: "src/a.ts\nsrc/b.ts" },
    { shard: "1/4", mine: "scripts/c.ts" },
    { shard: "4/4", mine: "src/main.ts" },
  ])("全体の $shard は担当だけを渡し、全体の一部として確かめる", ({ shard, mine }) => {
    const a = arrangeShard({ env: { MUTATION_SHARD: shard } });
    expect(main(["all", "npm"], a.deps)).toBe(0);
    const env = { MUTATION_SHARD: shard, STRYKER_MUTATE: mine };
    expect(a.execCalls).toStrictEqual([
      { argv: strykerArgv, env },
      { argv: [...perFileArgv, "--whole"], env },
    ]);
  });

  it("分け方と担当を出し、手順に数える", () => {
    const a = arrangeShard({ env: { MUTATION_SHARD: "1/2" } });
    expect(main(["all", "npm"], a.deps)).toBe(0);
    expect(a.out).toStrictEqual([
      "対象は 4 ファイル。シャードごとの文字数: 5・5\n",
      "シャード 1/2 の担当は 2 ファイル\n",
      "  scripts/c.ts (4)\n",
      "  src/main.ts (1)\n",
      "[1/4] OK 対象のファイルをシャードに分ける\n",
      "[2/4] OK 前のレポートを消す\n",
      "[3/4] OK Stryker を実行する\n",
      "[4/4] OK ファイルごとのスコアを確かめる\n",
      "OK web 全体（シャード 1/2 の担当）のミューテーションテストが通った\n",
    ]);
  });

  it.each(["", "1/1"])("MUTATION_SHARD が %j なら分けない", (shard) => {
    const a = arrange({ env: { MUTATION_SHARD: shard } });
    expect(main(["all", "npm"], a.deps)).toBe(0);
    expect(a.execCalls.map((c) => c.argv)).toStrictEqual([strykerArgv, perFileArgv]);
    expect(a.execCalls.map((c) => c.env)).toStrictEqual([
      { MUTATION_SHARD: shard },
      { MUTATION_SHARD: shard },
    ]);
  });

  it("テストを変えた差分は、担当だけを渡し、変えた src をすべて検査に渡す", () => {
    const a = arrangeShard({
      env: { MUTATION_BASE: "main", MUTATION_SHARD: "2/2" },
      diff: ok("apps/web/src/b.ts\0apps/web/src/main.ts\0apps/web/test/a.test.ts\0"),
    });
    expect(main(["diff", "npm"], a.deps)).toBe(0);
    expect(a.execCalls.map((c) => c.argv)).toStrictEqual([
      strykerArgv,
      [...perFileArgv, "--whole", "src/b.ts", "src/main.ts"],
    ]);
    expect(a.execCalls[0]?.env).toMatchObject({
      STRYKER_MUTATE: "src/a.ts\nsrc/b.ts",
      STRYKER_IGNORE_STATIC: "true",
    });
  });

  it("差分だけのときは、対象のすべてから決めた担当のうち、変えたものだけを渡す", () => {
    const a = arrangeShard({
      env: { MUTATION_BASE: "main", MUTATION_SHARD: "2/2" },
      diff: ok("apps/web/src/b.ts\0apps/web/src/main.ts\0"),
    });
    expect(main(["diff", "npm"], a.deps)).toBe(0);
    expect(a.execCalls.map((c) => c.argv)).toStrictEqual([strykerArgv, perFileArgv]);
    expect(a.execCalls[0]?.env.STRYKER_MUTATE).toBe("src/b.ts");
    expect(a.out.filter((l) => l.startsWith("実行対象: "))).toStrictEqual(["実行対象: src/b.ts\n"]);
    expect(a.out.at(-1)).toBe("OK 差分（シャード 2/2 の担当）のミューテーションテストが通った\n");
  });

  it.each([
    {
      name: "担当に変えたものが無い",
      mode: "diff",
      shard: "1/2",
      diff: "apps/web/src/b.ts\0",
      want: "OK シャード 1/2 の担当に変異の対象のファイルがないので、残りの手順（5〜8: Stryker）は実行しない\n",
    },
    {
      name: "差分に対象が無い",
      mode: "diff",
      shard: "1/2",
      diff: "",
      want: "OK 差分に変異の対象の web のファイルがないので、残りの手順（5〜8: Stryker）は実行しない\n",
    },
    {
      name: "対象がシャード数より少なくて担当が無い",
      mode: "all",
      shard: "5/5",
      diff: "",
      want: "OK シャード 5/5 の担当に変異の対象のファイルがないので、残りの手順（2〜5: Stryker）は実行しない\n",
    },
  ])("$name なら実行せず、前の結果に触らずに 0 で終わる", ({ mode, shard, diff, want }) => {
    const out = path.join(root, "out");
    const env = {
      MUTATION_BASE: "main",
      MUTATION_SHARD: shard,
      MUTATION_INCREMENTAL: "true",
      MUTATION_OUT: out,
    };
    const a = arrangeShard({ env, diff: ok(diff) }, { "reports/stryker-incremental.json": "x" });
    expect(main([mode, "npm"], a.deps)).toBe(0);
    expect(a.execCalls).toStrictEqual([]);
    expect(a.out.at(-1)).toBe(want);
    expect(readFileSync(path.join(root, resultsFile), "utf8")).toBe("x");
    // 実行しないシャードも、突き合わせのために結果を書く
    expect(existsSync(path.join(out, `web-shard-${shard[0]}.json`))).toBe(true);
  });

  it("対象のすべてと担当を MUTATION_OUT に書く", () => {
    const out = path.join(root, "deep/out");
    const a = arrangeShard({ env: { MUTATION_SHARD: "2/2", MUTATION_OUT: out } });
    expect(main(["all", "npm"], a.deps)).toBe(0);
    expect(JSON.parse(readFileSync(path.join(out, "web-shard-2.json"), "utf8"))).toStrictEqual({
      index: 2,
      total: 2,
      targets: shardTargets,
      mine: ["src/a.ts", "src/b.ts"],
    });
  });

  it.each([
    {
      name: "形が違う",
      env: { MUTATION_SHARD: "5/4" },
      want: "MUTATION_SHARD は <番号>/<シャード数>",
    },
    {
      name: "MUTATION_OUT だけ",
      env: { MUTATION_OUT: "/out" },
      want: "MUTATION_OUT は、MUTATION_SHARD で 2 シャード以上に分けたときだけ使える",
    },
    {
      name: "1/1 で MUTATION_OUT",
      env: { MUTATION_SHARD: "1/1", MUTATION_OUT: "/out" },
      want: "MUTATION_OUT は、MUTATION_SHARD で 2 シャード以上に分けたときだけ使える",
    },
    {
      name: "MUTATION_OUT が相対パス",
      env: { MUTATION_SHARD: "1/2", MUTATION_OUT: "out" },
      want: 'MUTATION_OUT は絶対パスで渡す（渡された値は "out"）',
    },
  ])("$name なら実行せずに止める", ({ env, want }) => {
    const a = arrangeShard({ env });
    expect(main(["all", "npm"], a.deps)).toBe(1);
    expect(a.execCalls).toStrictEqual([]);
    expect(a.out).toStrictEqual([]);
    expect(a.err).toStrictEqual([expect.stringContaining(`NG ${want}`)]);
  });

  it.each([
    { name: "改行", file: "src/x\ny.ts", want: "改行や引用符を含むファイル名は扱えない" },
    { name: "glob の記号", file: "src/[id].ts", want: "glob の記号か . で始まる名前" },
    { name: "頭の .", file: "src/.x.ts", want: "glob の記号か . で始まる名前" },
  ])("対象の名前に$name があれば、担当でないシャードでも実行せずに止める", ({ file, want }) => {
    for (const shard of ["1/2", "2/2"]) {
      const a = arrangeShard({ env: { MUTATION_SHARD: shard } }, { [file]: "" });
      expect(main(["all", "npm"], a.deps)).toBe(1);
      expect(a.execCalls).toStrictEqual([]);
      expect(a.out).toStrictEqual(["[1/4] NG 対象のファイルをシャードに分ける\n"]);
      expect(a.err).toStrictEqual([expect.stringContaining(want)]);
    }
  });

  it("結果を書けなければ、実行せずに止める", () => {
    const out = path.join(root, "apps/web/src/a.ts");
    const a = arrangeShard({ env: { MUTATION_SHARD: "1/2", MUTATION_OUT: out } });
    expect(main(["all", "npm"], a.deps)).toBe(1);
    expect(a.execCalls).toStrictEqual([]);
    expect(a.err).toStrictEqual([expect.stringContaining("EEXIST")]);
  });

  it("差分のファイルが対象に無ければ、どのシャードも担当しないので止める", () => {
    // 在るが、対象をたどったときの名前と違う
    const a = arrangeShard({
      env: { MUTATION_BASE: "main", MUTATION_SHARD: "2/2" },
      diff: ok("apps/web/src/b.ts\0apps/web/src/./a.ts\0"),
    });
    expect(main(["diff", "npm"], a.deps)).toBe(1);
    expect(a.execCalls).toStrictEqual([]);
    expect(a.err).toStrictEqual(["NG 差分のファイルが、シャードに分けた対象に無い: src/./a.ts\n"]);
  });
});

// 実際に実行して書かせた結果を突き合わせる
function runShards(shards: string[]) {
  const out = path.join(root, "out");
  for (const shard of shards) {
    const a = arrangeShard({ env: { MUTATION_SHARD: shard, MUTATION_OUT: out } });
    expect(main(["all", "npm"], a.deps)).toBe(0);
  }
  return arrange({ env: { MUTATION_OUT: out } });
}

describe("シャードの結果の突き合わせ", () => {
  it("全シャードがそろい、担当を合わせて全体になれば通る", () => {
    const a = runShards(["1/2", "2/2"]);
    expect(main(["merge"], a.deps)).toBe(0);
    expect(a.execCalls).toStrictEqual([]);
    expect(a.out).toStrictEqual([
      "[1/2] OK シャードの結果を読む\n",
      "[2/2] OK シャードどうしの対象と担当を突き合わせる\n",
      "OK 2 シャードの担当を合わせると、対象の 4 ファイルになる\n",
    ]);
  });

  it("シャードが足りなければ落とす", () => {
    const a = runShards(["1/2"]);
    expect(main(["merge"], a.deps)).toBe(1);
    expect(a.err).toStrictEqual([
      "      シャード 2/2 の結果が 0 個ある\n",
      "NG どのシャードも担当していないファイルがありうる\n",
    ]);
  });

  it("読めない結果が混ざれば、残りがそろっていても落とす", () => {
    const a = runShards(["1/2", "2/2"]);
    writeFileSync(path.join(root, "out/web-shard-3.json"), "[]");
    expect(main(["merge"], a.deps)).toBe(1);
    expect(a.out).toStrictEqual([
      "[1/2] NG シャードの結果を読む\n",
      "[2/2] OK シャードどうしの対象と担当を突き合わせる\n",
    ]);
  });

  it.each([
    { name: "空", out: "", want: "NG MUTATION_OUT が空" },
    { name: "相対パス", out: "out", want: "NG MUTATION_OUT は絶対パスで渡す" },
  ])("MUTATION_OUT が$name なら止める", ({ out, want }) => {
    const a = arrange({ env: { MUTATION_OUT: out } });
    expect(main(["merge"], a.deps)).toBe(1);
    expect(a.err).toStrictEqual([expect.stringContaining(want)]);
    expect(a.out).toStrictEqual([]);
  });
});
