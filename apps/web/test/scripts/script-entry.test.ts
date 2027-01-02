import type { readFileSync, readdirSync } from "node:fs";
import { mkdirSync, mkdtempSync, rmSync, symlinkSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import { noMutants } from "../../scripts/mutation-per-file.ts";
import type { Env } from "../../scripts/ui.ts";
import { childTestTimeout, runChild } from "./child.ts";

// make から呼ぶ入口として、別のプロセスで実行したときの終了コードと出力を確かめる。
// 標準出力・標準エラーはパイプなので、色と絵文字を外した形になる
const script = (name: string) => fileURLToPath(new URL(`../../scripts/${name}`, import.meta.url));

let cwd: string;

beforeEach(() => {
  cwd = mkdtempSync(path.join(tmpdir(), "script-entry-"));
});

function restore() {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
}

afterEach(() => {
  // 読み込みが返らずに時間切れになると、load の後始末まで進まない
  restore();
  rmSync(cwd, { recursive: true, force: true });
});

const env = { PATH: "/usr/bin:/bin" };

const cases = [
  {
    name: "web-clean.ts（引数なし）",
    args: ["web-clean.ts"],
    status: 0,
    out: "[1/3] OK 消す場所にシンボリックリンクが無い\n[2/3] OK 成果物と結果を消す\n[3/3] OK 空になったディレクトリを消す\nOK web の成果物と Stryker・Playwright の結果を消した\n",
    err: "",
  },
  {
    name: "web-clean.ts に引数",
    args: ["web-clean.ts", "x"],
    status: 2,
    out: "",
    err: "NG 使い方: node apps/web/scripts/web-clean.ts（引数なし）\n",
  },
  {
    name: "web-mutation.ts に引数なし",
    args: ["web-mutation.ts"],
    status: 2,
    out: "",
    err: "NG 使い方: node apps/web/scripts/web-mutation.ts <all|diff> <npm のコマンド...>、または merge\n",
  },
  {
    name: "web-mutation.ts の差分で MUTATION_BASE が無い",
    args: ["web-mutation.ts", "diff", "npm"],
    status: 1,
    out: "",
    err: "NG MUTATION_BASE が空\n",
  },
  {
    name: "web-mutation.ts の突き合わせで MUTATION_OUT が無い",
    args: ["web-mutation.ts", "merge"],
    status: 1,
    out: "",
    err: "NG MUTATION_OUT が空（make web-mutation-merge MUTATION_OUT=<シャードの結果を集めたディレクトリ>）\n",
  },
  {
    name: "dev-install.ts に引数",
    args: ["dev-install.ts", "make"],
    status: 2,
    out: "",
    err: "NG 使い方: node apps/web/scripts/dev-install.ts（引数なし）\n",
  },
  {
    name: "dev-install.ts でまだ入れていない",
    args: ["dev-install.ts"],
    status: 3,
    out: "[1/2] OK apps/web/node_modules がシンボリックリンクでない\n[2/2] OK 依存が package-lock.json と合わないので入れ直す\n理由: apps/web/node_modules/.package-lock.json が無い（まだ入れていない）\n",
    err: "",
  },
];

// Stryker の変異は別のプロセスに届かないので、入口は同じプロセスで読み込んでも確かめる。
// 入口は process だけを見て動くので、モックに差し替えて終了コードと出力を受け取る
const modules = {
  "check-folders.ts": () => import("../../scripts/check-folders.ts"),
  "check-lockfile.ts": () => import("../../scripts/check-lockfile.ts"),
  "check-tsconfig.ts": () => import("../../scripts/check-tsconfig.ts"),
  "dev-install.ts": () => import("../../scripts/dev-install.ts"),
  "mutation-per-file.ts": () => import("../../scripts/mutation-per-file.ts"),
  "web-clean.ts": () => import("../../scripts/web-clean.ts"),
  "web-mutation.ts": () => import("../../scripts/web-mutation.ts"),
};
type Name = keyof typeof modules;

async function load(name: Name, argv: string[], extraEnv: Env = {}) {
  let out = "";
  let err = "";
  const fake = {
    argv: [process.execPath, ...argv],
    cwd: () => cwd,
    env: { ...env, ...extraEnv },
    execArgv: [],
    execPath: process.execPath,
    exitCode: undefined as number | undefined,
    stdout: { write: (s: string) => (out += s) },
    stderr: { write: (s: string) => (err += s) },
  };
  vi.spyOn(console, "error").mockImplementation((line: string) => {
    err += `${line}\n`;
  });
  vi.stubGlobal("process", fake);
  vi.resetModules();
  try {
    await modules[name]();
  } finally {
    restore();
  }
  return { status: fake.exitCode, out, err };
}

describe("スクリプトの入口", () => {
  it.each(cases)(
    "$name なら $status で終わる",
    ({ args, status, out, err }) => {
      const [name = "", ...rest] = args;
      const r = runChild(process.execPath, [script(name), ...rest], { cwd, env });
      expect({ status: r.status, out: r.stdout, err: r.stderr }).toStrictEqual({
        status,
        out,
        err,
      });
    },
    childTestTimeout,
  );

  it.each(cases)(
    "同じプロセスで読み込んでも、$name なら $status で終わる",
    async ({ args, status, out, err }) => {
      const [name = "", ...rest] = args;
      await expect(load(name as Name, [script(name), ...rest])).resolves.toStrictEqual({
        status,
        out,
        err,
      });
    },
  );

  it("シンボリックリンク越しに呼ばれても入口として動く", async () => {
    const link = path.join(cwd, "link.ts");
    symlinkSync(script("web-clean.ts"), link);
    await expect(load("web-clean.ts", [link, "x"])).resolves.toMatchObject({ status: 2 });
  });

  it.each(
    (Object.keys(modules) as Name[]).flatMap((name) => [
      { name, how: "別のファイルが入口", argv: [import.meta.filename] },
      { name, how: "入口のファイルが無い", argv: [] },
    ]),
  )("$name は $how なら何もしない", async ({ name, argv }) => {
    await expect(load(name, argv)).resolves.toStrictEqual({ status: undefined, out: "", err: "" });
  });
});

describe("check-folders.ts の入口", () => {
  it.each([
    { name: "問題が無い", file: "src/components/A.vue", status: 0, err: "" },
    {
      name: "問題がある",
      file: "src/components/a.ts",
      status: 1,
      err: expect.stringMatching(/^src\/components\/a\.ts: .+\n.+\n$/u) as string,
    },
  ])("$name なら $status で終わる", async ({ file, status, err }) => {
    mkdirSync(path.join(cwd, "src/components"), { recursive: true });
    mkdirSync(path.join(cwd, "src/composables"));
    mkdirSync(path.join(cwd, "scripts"));
    mkdirSync(path.join(cwd, "test"));
    writeFileSync(path.join(cwd, file), "");
    await expect(
      load("check-folders.ts", [script("check-folders.ts"), cwd]),
    ).resolves.toStrictEqual({ status, out: "", err });
  });
});

describe("check-lockfile.ts の入口", () => {
  it.each([
    { name: "問題が無い", npm: ":", status: 0, err: "" },
    {
      name: "問題がある",
      npm: "echo bad >&2; exit 1",
      status: 1,
      err: expect.stringMatching(/^bad\n.+\n$/u) as string,
    },
  ])("$name なら $status で終わる", async ({ npm, status, err }) => {
    for (const f of ["package.json", "package-lock.json", ".npmrc"]) {
      writeFileSync(path.join(cwd, f), "");
    }
    await expect(
      load("check-lockfile.ts", [script("check-lockfile.ts"), cwd, "/bin/sh", "-c", npm]),
    ).resolves.toStrictEqual({ status, out: "", err });
  });
});

describe("check-tsconfig.ts の入口", () => {
  // 渡した場所の node_modules/.bin/tsc を使う
  it.each([
    {
      name: "問題が無い",
      tsc: `case "$*" in *--listFilesOnly*) echo /x/a.ts;; *) echo '{"references":[{"path":"./tsconfig.json"}]}';; esac`,
      status: 0,
      err: "",
    },
    {
      name: "問題がある",
      tsc: `echo '{"references":[{"path":"./a.json"},{"path":"./b.json"}]}'`,
      status: 1,
      err: "references の先が無い: ./a.json\nreferences の先が無い: ./b.json\n",
    },
  ])("$name なら $status で終わる", async ({ tsc, status, err }) => {
    mkdirSync(path.join(cwd, "node_modules/.bin"), { recursive: true });
    writeFileSync(path.join(cwd, "tsconfig.json"), "{}");
    writeFileSync(path.join(cwd, "node_modules/.bin/tsc"), `#!/bin/sh\n${tsc}\n`, { mode: 0o755 });
    await expect(
      load("check-tsconfig.ts", [script("check-tsconfig.ts"), cwd]),
    ).resolves.toStrictEqual({
      status,
      out: "",
      err,
    });
  });
});

const mutants = (...statuses: string[]) => ({ mutants: statuses.map((status) => ({ status })) });

describe("mutation-per-file.ts の入口", () => {
  afterEach(() => {
    vi.doUnmock("node:fs");
  });

  it.each([
    {
      name: "全体で break 以上",
      files: { "src/a.ts": mutants("Killed"), "src/b.ts": mutants("Ignored") },
      listed: {},
      status: 0,
      err: "src/b.ts: 変異が 0 件（すべて無効）\n",
    },
    {
      name: "全体で break を下回る",
      files: { "src/a.ts": mutants("Killed", "Survived"), "src/b.ts": mutants("Ignored") },
      listed: {},
      status: 1,
      err: "src/b.ts: 変異が 0 件（すべて無効）\nsrc/a.ts: 50.00（1/2）が break の 85 を下回る\n",
    },
    {
      name: "全体で、ディスクにあるファイルがレポートに無い",
      files: { "src/a.ts": mutants("Killed") },
      listed: {},
      status: 1,
      err: expect.stringMatching(/^変異が 0 件のファイルがある:\n {2}src\/b\.ts\n対象/u) as string,
    },
    {
      name: "差分で、対象にしたファイルがレポートに無い",
      files: { "src/main.ts": mutants("Killed") },
      listed: { STRYKER_MUTATE: "src/types.ts" },
      status: 1,
      err: expect.stringMatching(
        /^変異が 0 件のファイルがある:\n {2}src\/types\.ts\n対象/u,
      ) as string,
    },
    {
      name: "差分で、変異が無くてよいファイルを対象にした",
      files: { "src/main.ts": mutants("Killed") },
      listed: { STRYKER_MUTATE: "src/core/protocol.ts" },
      status: 0,
      err: "src/core/protocol.ts: 変異が 0 件\n",
    },
    {
      name: "static を外した差分で static が生き残る",
      files: {
        "src/main.ts": mutants("Killed"),
        "src/a.ts": { mutants: [{ status: "Killed" }, { status: "Survived", static: true }] },
      },
      listed: { STRYKER_MUTATE: "src/a.ts", STRYKER_IGNORE_STATIC: "true" },
      status: 0,
      err: "src/a.ts: static な変異 1 件はスコアに数えない（毎晩の全体で確かめる）。ほかの有効な変異は 1 件\n",
    },
    {
      name: "web 全体を実行した差分で、引数の変えたファイルの変異をすべて外した",
      files: { "src/a.ts": mutants("Killed"), "src/b.ts": mutants("Ignored") },
      changed: ["src/b.ts"],
      listed: { STRYKER_IGNORE_STATIC: "true" },
      status: 1,
      err: "src/b.ts: 変異が 0 件（すべて無効）。差分のファイルの変異をすべて外すとゲートの対象から外れるので、外す理由を見直す\n",
    },
    {
      name: "シャードに分けた担当で、変えていないファイルの変異をすべて外した",
      files: { "src/main.ts": mutants("Killed"), "src/b.ts": mutants("Ignored") },
      changed: ["--whole", "src/a.ts"],
      listed: { STRYKER_MUTATE: "src/b.ts" },
      status: 0,
      err: "src/b.ts: 変異が 0 件（すべて無効）\n",
    },
    {
      name: "シャードに分けた担当で、変えたファイルの変異をすべて外した",
      files: { "src/main.ts": mutants("Killed"), "src/b.ts": mutants("Ignored") },
      changed: ["--whole", "src/b.ts"],
      listed: { STRYKER_MUTATE: "src/b.ts" },
      status: 1,
      err: "src/b.ts: 変異が 0 件（すべて無効）。差分のファイルの変異をすべて外すとゲートの対象から外れるので、外す理由を見直す\n",
    },
  ])("$name なら $status で終わる", async ({ files, changed = [], listed, status, err }) => {
    // レポートと src・scripts の場所はスクリプトからの相対で決まり、手元の本物と重なるので、読むところだけ差し替える
    const read: string[] = [];
    const web = path.join(import.meta.dirname, "../..");
    const onDisk = ["src/a.ts", "src/b.ts", ...noMutants];
    vi.doMock(import("node:fs"), async (importOriginal) => ({
      ...(await importOriginal()),
      readFileSync: ((url: URL, encoding: string) => {
        read.push(`${url.href} ${encoding}`);
        return JSON.stringify({ files });
      }) as typeof readFileSync,
      readdirSync: ((dir: string) =>
        onDisk
          .map((f) => path.join(web, f))
          .filter((p) => p.startsWith(`${dir}/`))
          .map((p) => ({
            name: path.basename(p),
            parentPath: path.dirname(p),
            isDirectory: () => false,
          }))) as unknown as typeof readdirSync,
    }));
    const name = "mutation-per-file.ts";
    await expect(load(name, [script(name), ...changed], listed)).resolves.toStrictEqual({
      status,
      out: "",
      err,
    });
    expect(read).toStrictEqual([
      `${new URL("../../reports/mutation/mutation.json", import.meta.url).href} utf8`,
    ]);
  });
});
