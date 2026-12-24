// make web-mutation・web-mutation-diff の中身。Stryker を流し、mutation-per-file.ts でファイルごとの点を確かめる。
// 使い方: node apps/web/scripts/web-mutation.ts <all|diff> <npm のコマンド...>（リポジトリの最上位で流す）。
// diff を渡すと、環境変数 MUTATION_BASE と HEAD の分かれ目から HEAD までのコミット済みの差分にある apps/web/src の
// .ts・.vue だけを流す（MUTATION_BASE が進んでもその変更は入らず、コミットしていない変更は見ない）。
// diff では、web 全体を流すときも static な変異を外す（理由は stryker.config.ts の ignoreStaticFrom）。
// 環境変数 MUTATION_INCREMENTAL=true を渡したときだけ、diff は前の結果（Stryker の incremental）を使って
// 変わった分だけを流し、all はすべて流して次に使う結果を残す
import { readFileSync, realpathSync, rmSync, statSync, writeFileSync } from "node:fs";
import path from "node:path";

import { incrementalFile, mutateFrom } from "../stryker.config.ts";
import { reusable } from "./mutation-incremental.ts";
import { execIn, gitIn, linkProblem } from "./sys.ts";
import type { Exec, Git, Run } from "./sys.ts";
import { stdPrinter } from "./ui.ts";
import type { Env, Printer, Steps } from "./ui.ts";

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

export type Plan =
  | { kind: "all"; changed: string[] }
  | { kind: "none" }
  | { kind: "files"; files: string[] };

// 差分の名前は最上位からの相対パスで受け取る。消えたファイルは流せないので、通常のファイルとして在るものだけを残す
export function plan(changed: string[], isFile: (rel: string) => boolean): Plan {
  const files = changed
    .filter((f) => target.test(f) && !f.endsWith(".d.ts") && isFile(f))
    .map((f) => f.slice("apps/web/".length));
  if (changed.some((f) => fullRun.test(f))) {
    return { kind: "all", changed: files };
  }
  return files.length === 0 ? { kind: "none" } : { kind: "files", files };
}

export interface Deps {
  root: string;
  env: Env;
  git: Git;
  exec: Exec;
  printer: Printer;
  // ファイルごとの検査を起こす node に付けるフラグ（make の NODE に付けたものを引き継ぐ）
  execArgv: string[];
}

const shallow = "（浅い clone で取れていないことも）";

// 指す先が無いだけなら、rev-parse --quiet と merge-base は理由を書かずに 1 で終わる。そのときと空を返した
// ときだけ notFound の案内を出し、ほかの失敗（git が無い・リポジトリでないなど）は git の理由を見せる
function resolve(r: Run, notFound: string): { sha: string } | { problem: string } {
  if (r.ok) {
    const sha = r.out.trim();
    return sha === "" ? { problem: notFound } : { sha };
  }
  return r.status === 1 && r.said === "" ? { problem: notFound } : { problem: r.why };
}

// 手順の結果を出し、解決したコミットを返す。止めるときは undefined
function reportSha(steps: Steps, title: string, r: ReturnType<typeof resolve>): string | undefined {
  if ("problem" in r) {
    steps.report(title, [r.problem]);
    return undefined;
  }
  steps.report(title, []);
  return r.sha;
}

// 差分の一覧を返す。止めるときは undefined
function changedFiles(base: string, git: Git, steps: Steps): string[] | undefined {
  const commit = reportSha(
    steps,
    "MUTATION_BASE をコミットに解決する",
    resolve(
      git(["rev-parse", "--verify", "--quiet", "--end-of-options", `${base}^{commit}`]),
      `MUTATION_BASE がコミットを指していない${shallow}: ${base}`,
    ),
  );
  if (commit === undefined) {
    return undefined;
  }
  const forkSha = reportSha(
    steps,
    "HEAD との分かれ目を探す",
    resolve(
      git(["merge-base", commit, "HEAD"]),
      `MUTATION_BASE と HEAD の分かれ目が無い${shallow}: ${base}`,
    ),
  );
  if (forkSha === undefined) {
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
  const link = linkProblem(root, reportDir);
  if (link !== undefined) {
    return [link];
  }
  try {
    rmSync(path.join(root, reportDir), { recursive: true, force: true });
  } catch (error) {
    return [`${reportDir} を消せない: ${(error as Error).message}`];
  }
  return [];
}

const resultsFile = `apps/web/${incrementalFile}`;

// 前の結果を、diff では使えるものだけにし、all では混ざらないよう消す
function prepareResults(root: string, reuse: boolean): string[] {
  const link = linkProblem(root, resultsFile);
  if (link !== undefined) {
    return [link];
  }
  const p = path.join(root, resultsFile);
  try {
    const kept =
      reuse && isFileAt(p)
        ? reusable(readFileSync(p, "utf8"), (name) => {
            const source = path.join(root, "apps/web", name);
            return isFileAt(source) ? readFileSync(source, "utf8") : undefined;
          })
        : undefined;
    if (kept === undefined) {
      rmSync(p, { force: true });
    } else {
      writeFileSync(p, kept);
    }
  } catch (error) {
    return [`${resultsFile} を整えられない: ${(error as Error).message}`];
  }
  return [];
}

interface StrykerRun {
  npm: string[];
  // 渡したときはその一覧だけを、渡さなければ web 全体を流す
  files?: string[];
  // web 全体を流す差分版で変えた src。流す範囲は変えず、ファイルごとの検査だけに渡す
  changed?: string[];
  ignoreStatic: boolean;
  incremental: boolean;
  steps: Steps;
}

function runStryker(
  { npm, files, changed = [], ignoreStatic, incremental, steps }: StrykerRun,
  d: Deps,
): number {
  // 前のレポートが残っていると今回のものと取り違えるので、流す前に消す
  if (!steps.report("前のレポートを消す", removeReport(d.root))) {
    return 1;
  }
  if (incremental) {
    const title = ignoreStatic ? "前の結果のうち使えるものを残す" : "前の結果を消す";
    if (!steps.report(title, prepareResults(d.root, ignoreStatic))) {
      return 1;
    }
  }
  // 外から渡ると流す範囲が変わるので、ここで置くとき以外は外す。
  // Stryker と、流した一覧を確かめるファイルごとの検査の両方に同じものを渡す
  const env = { ...d.env };
  delete env.STRYKER_MUTATE;
  if (files !== undefined) {
    env.STRYKER_MUTATE = files.join("\n");
  }
  delete env.STRYKER_IGNORE_STATIC;
  if (ignoreStatic) {
    env.STRYKER_IGNORE_STATIC = "true";
  }
  delete env.STRYKER_INCREMENTAL;
  if (incremental) {
    env.STRYKER_INCREMENTAL = ignoreStatic ? "reuse" : "fresh";
  }
  const stryker = d.exec([...npm, "run", "mutation", "--prefix", "./apps/web"], env);
  if (!steps.report("Stryker を流す", stryker.ok ? [] : [stryker.why])) {
    return 1;
  }
  // 前の Makefile の $(NODE) と同じく、親に付けたフラグは選ばずに子にも付ける（デバッグのフラグなら子も止めたいとみなす）
  const perFile = d.exec(
    [process.execPath, ...d.execArgv, "apps/web/scripts/mutation-per-file.ts", ...changed],
    env,
  );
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

// Stryker を流す手順の数（前のレポートを消す・Stryker・ファイルごとの点）。MUTATION_INCREMENTAL なら、前の結果を整える手順が増える
const strykerSteps = 3;

// 差分を読む手順の数（MUTATION_BASE の解決・分かれ目・差分のファイル）
const diffSteps = 3;

// 無いとき（ENOENT）と途中が通常のファイルのとき（ENOTDIR）はファイルとしては無い。ほかの失敗
// （EACCES・ELOOP など）を無いとみなすと差分のファイルが黙って抜けるので、投げて止める
function isFileAt(p: string): boolean {
  try {
    return statSync(p).isFile();
  } catch (error) {
    const { code } = error as NodeJS.ErrnoException;
    if (code === "ENOENT" || code === "ENOTDIR") {
      return false;
    }
    throw error;
  }
}

// flag と同じく、使い方の誤りは 2 で終わる
const exitUsage = 2;

export function main(args: string[], d: Deps): number {
  const [mode, ...npm] = args;
  if ((mode !== "all" && mode !== "diff") || npm.length === 0) {
    d.printer.fail("使い方: node apps/web/scripts/web-mutation.ts <all|diff> <npm のコマンド...>");
    return exitUsage;
  }
  const wanted = d.env.MUTATION_INCREMENTAL ?? "";
  if (wanted !== "" && wanted !== "true") {
    d.printer.fail(`MUTATION_INCREMENTAL は true だけを受け付ける: ${JSON.stringify(wanted)}`);
    return 1;
  }
  const incremental = wanted === "true";
  const stryker = strykerSteps + (incremental ? 1 : 0);
  if (mode === "all") {
    const steps = d.printer.steps(stryker);
    return runStryker({ npm, ignoreStatic: false, incremental, steps }, d);
  }
  const base = d.env.MUTATION_BASE ?? "";
  if (base === "") {
    d.printer.fail("MUTATION_BASE が空");
    return 1;
  }
  const steps = d.printer.steps(diffSteps + stryker);
  const changed = changedFiles(base, d.git, steps);
  if (changed === undefined) {
    return 1;
  }
  let p: Plan;
  try {
    p = plan(changed, (rel) => isFileAt(path.join(d.root, rel)));
  } catch (error) {
    d.printer.fail(`差分のファイルを調べられない: ${(error as Error).message}`);
    return 1;
  }
  switch (p.kind) {
    case "all": {
      // web 全体の glob も . で始まる名前を拾わない。変えたファイルだけを流すときに Stryker の設定が止める名前は、ここで止める
      try {
        mutateFrom(p.changed.length > 0 ? p.changed.join("\n") : undefined);
      } catch (error) {
        d.printer.fail((error as Error).message);
        return 1;
      }
      d.printer.say("テスト・設定・流し方を変えたので web 全体を流す");
      return runStryker({ npm, changed: p.changed, ignoreStatic: true, incremental, steps }, d);
    }
    case "none": {
      // 途中で落ちたように見えないよう、省いた手順を言う
      d.printer.succeed(
        `差分に変異の対象の web のファイルがないので、残りの手順（${diffSteps + 1}〜${diffSteps + stryker}: Stryker）は流さない`,
      );
      return 0;
    }
    default: {
      for (const f of p.files) {
        d.printer.say(`流す: ${f}`);
      }
      return runStryker({ npm, files: p.files, ignoreStatic: true, incremental, steps }, d);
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
    execArgv: process.execArgv,
  });
}
