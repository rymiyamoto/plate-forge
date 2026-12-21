// make web-mutation・web-mutation-diff の中身。Stryker を流し、mutation-per-file.ts でファイルごとの点を確かめる。
// 使い方: node apps/web/scripts/web-mutation.ts <all|diff> <npm のコマンド...>（リポジトリの最上位で流す）。
// diff を渡すと、環境変数 MUTATION_BASE と HEAD の分かれ目から HEAD までのコミット済みの差分にある apps/web/src の
// .ts・.vue だけを流す（MUTATION_BASE が進んでもその変更は入らず、コミットしていない変更は見ない）
import { realpathSync, rmSync, statSync } from "node:fs";
import path from "node:path";

import { execIn, gitIn, symlinkOn } from "./sys.ts";
import type { Exec, Git } from "./sys.ts";
import { stdPrinter } from "./ui.ts";
import type { Env, Printer } from "./ui.ts";

// 差分を見る範囲。web の下と、web の流し方を決めるファイル
export const diffPaths = [
  "apps/web",
  "Makefile",
  ".node-version",
  ".github/workflows/web-mutation.yml",
  ".github/workflows/actions.lock",
];

// テスト・Vitest と Stryker の設定・流し方（このスクリプトと、ファイルごとの検査などの scripts）・package の json・
// Makefile・.node-version・web-mutation.yml・actions.lock を変えた差分は、弱めたテストや流し方の変更が
// 通ってしまわないよう web 全体を流す
export const fullRun =
  /^apps\/web\/(?:test\/|scripts\/|vitest\.config\.ts$|stryker\.config\.ts$|package(?:-lock)?\.json$)|^(?:Makefile|\.node-version|\.github\/workflows\/(?:web-mutation\.yml|actions\.lock))$/u;
const target = /^apps\/web\/src\/.*\.(?:ts|vue)$/u;

// Stryker には 1 行 1 ファイルで渡すので改行を含む名前は渡せない。git が引用するほかの文字（制御文字・DEL・
// " と \）も、\ は Stryker が / に変え、残りはログで見分けにくいので、含む名前はすべて止める
export function unsafeName(name: string): boolean {
  return [...name].some((c) => {
    const code = c.codePointAt(0) ?? 0;
    return code < 0x20 || code === 0x7f || c === '"' || c === "\\";
  });
}

export type Plan = { kind: "all" } | { kind: "none" } | { kind: "files"; files: string[] };

// 差分の名前は最上位からの相対パスで受け取る。消えたファイルは流せないので、通常のファイルとして在るものだけを残す
export function plan(changed: string[], isFile: (rel: string) => boolean): Plan {
  if (changed.some((f) => fullRun.test(f))) {
    return { kind: "all" };
  }
  const files = changed
    .filter((f) => target.test(f) && !f.endsWith(".d.ts") && isFile(f))
    .map((f) => f.slice("apps/web/".length));
  return files.length === 0 ? { kind: "none" } : { kind: "files", files };
}

export interface Deps {
  root: string;
  env: Env;
  git: Git;
  exec: Exec;
  printer: Printer;
}

const shallow = "（浅い clone で取れていないことも）";

// 差分の一覧を返す。止めるときは undefined
function changedFiles(base: string, { git, printer }: Deps): string[] | undefined {
  const steps = printer.steps(3);
  const commit = git(["rev-parse", "--verify", "--quiet", "--end-of-options", `${base}^{commit}`]);
  const sha = commit.ok ? commit.out.trim() : "";
  if (
    !steps.report(
      "MUTATION_BASE をコミットに解決する",
      sha === "" ? [`MUTATION_BASE がコミットを指していない${shallow}: ${base}`] : [],
    )
  ) {
    return undefined;
  }
  const fork = git(["merge-base", sha, "HEAD"]);
  const forkSha = fork.ok ? fork.out.trim() : "";
  if (
    !steps.report(
      "HEAD との分かれ目を探す",
      forkSha === "" ? [`MUTATION_BASE と HEAD の分かれ目が無い${shallow}: ${base}`] : [],
    )
  ) {
    return undefined;
  }
  // どの文字を含む名前も落とさないよう NUL 区切りで読む
  const diff = git([
    "diff",
    "-z",
    "--no-renames",
    "--name-only",
    forkSha,
    "HEAD",
    "--",
    ...diffPaths,
  ]);
  if (!diff.ok) {
    steps.report("差分のファイルを読む", [
      `MUTATION_BASE からの差分のファイルを読めない: ${diff.why}`,
    ]);
    return undefined;
  }
  const changed = diff.out.split("\0").filter(Boolean);
  const bad = changed.filter((f) => unsafeName(f));
  if (
    !steps.report(
      "差分のファイルを読む",
      bad.map((f) => `改行や引用符を含むファイル名は扱えない: ${JSON.stringify(f)}`),
    )
  ) {
    return undefined;
  }
  return changed;
}

const reportDir = "apps/web/reports/mutation";

function removeReport(root: string): string[] {
  const link = symlinkOn(root, reportDir);
  if (link !== undefined) {
    return [`${link} がシンボリックリンク`];
  }
  try {
    rmSync(path.join(root, reportDir), { recursive: true, force: true });
  } catch (error) {
    return [`${reportDir} を消せない: ${(error as Error).message}`];
  }
  return [];
}

// files を渡したときはその一覧だけを、渡さなければ web 全体を流す
function runStryker(npm: string[], files: string[] | undefined, d: Deps): number {
  const steps = d.printer.steps(3);
  // 前のレポートが残っていると今回のものと取り違えるので、流す前に消す
  if (!steps.report("前のレポートを消す", removeReport(d.root))) {
    return 1;
  }
  // 外から渡ると全体でなくその一覧だけを流すので、ここで置くとき以外は外す。
  // Stryker と、流した一覧を確かめるファイルごとの検査の両方に同じものを渡す
  const env = { ...d.env };
  delete env.STRYKER_MUTATE;
  if (files !== undefined) {
    env.STRYKER_MUTATE = files.join("\n");
  }
  const stryker = d.exec([...npm, "run", "mutation", "--prefix", "./apps/web"], env);
  if (!steps.report("Stryker を流す", stryker.ok ? [] : [stryker.why])) {
    return 1;
  }
  const perFile = d.exec([process.execPath, "apps/web/scripts/mutation-per-file.ts"], env);
  if (!steps.report("ファイルごとの点を確かめる", perFile.ok ? [] : [perFile.why])) {
    return 1;
  }
  d.printer.succeed(
    files === undefined
      ? "web 全体のミューテーションテストが通った"
      : "差分のミューテーションテストが通った",
  );
  return 0;
}

// flag と同じく、使い方の誤りは 2 で終わる
const exitUsage = 2;

export function main(args: string[], d: Deps): number {
  const [mode, ...npm] = args;
  if ((mode !== "all" && mode !== "diff") || npm.length === 0) {
    d.printer.fail("使い方: node apps/web/scripts/web-mutation.ts <all|diff> <npm のコマンド...>");
    return exitUsage;
  }
  if (mode === "all") {
    return runStryker(npm, undefined, d);
  }
  const base = d.env.MUTATION_BASE ?? "";
  if (base === "") {
    d.printer.fail("MUTATION_BASE が空");
    return 1;
  }
  const changed = changedFiles(base, d);
  if (changed === undefined) {
    return 1;
  }
  const p = plan(
    changed,
    (rel) => statSync(path.join(d.root, rel), { throwIfNoEntry: false })?.isFile() === true,
  );
  switch (p.kind) {
    case "all": {
      d.printer.say("テスト・設定・流し方を変えたので web 全体を流す");
      return runStryker(npm, undefined, d);
    }
    case "none": {
      d.printer.succeed("差分に変異の対象の web のファイルがないので流さない");
      return 0;
    }
    default: {
      for (const f of p.files) {
        d.printer.say(`流す: ${f}`);
      }
      return runStryker(npm, p.files, d);
    }
  }
}

// シンボリックリンク越しに呼ばれても入口と分かるよう、実体のパスで比べる
const [, entry, ...args] = process.argv;
if (entry && realpathSync(entry) === realpathSync(import.meta.filename)) {
  // oxlint-disable-next-line node/no-process-env -- 比べるコミットは make から環境変数で受け取り、Stryker にも環境を引き継ぐ
  const { env } = process;
  const root = process.cwd();
  process.exitCode = main(args, {
    root,
    env,
    git: gitIn(root, env),
    exec: execIn(root),
    printer: stdPrinter(env),
  });
}
