// make web-mutation・web-mutation-diff の中身。Stryker を実行し、mutation-per-file.ts でファイルごとのスコアを確かめる。
// 使い方: node apps/web/scripts/web-mutation.ts <all|diff> <npm のコマンド...>（リポジトリの最上位で実行する）。
// 環境変数 MUTATION_SHARD=1/6 のように渡すと、分けた 1 シャード分だけを実行する。MUTATION_OUT にシャードごとの結果を書かせると、
// merge（make web-mutation-merge）が突き合わせる。merge は CI で依存を入れずに実行するので、npm のパッケージを読まない。
// diff を渡すと、環境変数 MUTATION_BASE と HEAD の分かれ目から HEAD までのコミット済みの差分にある apps/web/src の
// .ts・.vue だけを変異の対象にする（MUTATION_BASE が進んでもその変更は入らず、コミットしていない変更は見ない）。
// diff では、web 全体を実行するときも static な変異を外す（理由は stryker.config.ts の ignoreStaticFrom）。
// 環境変数 MUTATION_INCREMENTAL=true を渡したときだけ、diff は前の結果（Stryker の incremental）を使って
// 変わった分だけを実行し、all はすべて実行して次に使う結果を残す
import { readFileSync, realpathSync, rmSync, statSync, writeFileSync } from "node:fs";
import path from "node:path";

import { incrementalFile, mutateFrom } from "../stryker.config.ts";
import { reusable } from "./mutation-incremental.ts";
import { sourcesIn, wholeFlag } from "./mutation-per-file.ts";
import {
  assign,
  checkShards,
  parseShard,
  readShards,
  shardName,
  writeShard,
} from "./mutation-shard.ts";
import type { Shard } from "./mutation-shard.ts";
import { execIn, gitIn, linkProblem } from "./sys.ts";
import type { Exec, Git, Run } from "./sys.ts";
import { stdPrinter } from "./ui.ts";
import type { Env, Printer, Steps } from "./ui.ts";

// 差分を見る範囲。web の下と、web の実行方法を決めるファイル
export const diffPaths = [
  "apps/web",
  "Makefile",
  "mise.lock",
  ".github/workflows/web-mutation.yml",
  ".github/workflows/actions.lock",
];

// テスト・Vitest と Stryker の設定・実行方法（このスクリプトと、ファイルごとの検査などの scripts）・package の json・
// Makefile・mise.lock（Node のバージョンが決まる）・web-mutation.yml・actions.lock を変えた差分は、弱めたテストや実行方法の変更が
// 通ってしまわないよう web 全体を実行する
export const fullRun =
  /^apps\/web\/(?:test\/|scripts\/|vitest\.config\.ts$|stryker\.config\.ts$|package(?:-lock)?\.json$)|^(?:Makefile|mise\.lock|\.github\/workflows\/(?:web-mutation\.yml|actions\.lock))$/u;
const target = /^apps\/web\/src\/.*\.(?:ts|vue)$/u;

// Stryker には 1 行 1 ファイルで渡すので改行を含む名前は渡せない。git が引用するほかの文字（制御文字・DEL・
// " と \）も、\ は Stryker が / に変え、残りはログで見分けにくいので、含む名前はすべて止める
export function unsafeName(name: string): boolean {
  return [...name].some((c) => {
    const code = c.codePointAt(0) ?? 0;
    return code < 0x20 || code === 0x7f || c === '"' || c === "\\";
  });
}

const unsafeNameProblem = (f: string): string =>
  `改行や引用符を含むファイル名は扱えない: ${JSON.stringify(f)}`;

export type Plan =
  | { kind: "all"; changed: string[] }
  | { kind: "none" }
  | { kind: "files"; files: string[] };

// 差分の名前は最上位からの相対パスで受け取る。消えたファイルは変異の対象にできないので、通常のファイルとして在るものだけを残す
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
  // ファイルごとの検査を起動する node に付けるフラグ（make の NODE に付けたものを引き継ぐ）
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
      bad.map((f) => unsafeNameProblem(f)),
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
  // 渡したときはその一覧だけを、渡さなければ web 全体を変異の対象にする
  files?: string[] | undefined;
  // files が、web 全体をシャードに分けたうちの担当
  whole?: boolean;
  // web 全体を実行する差分版で変えた src。対象の範囲は変えず、ファイルごとの検査だけに渡す
  changed?: string[];
  passed: string;
  ignoreStatic: boolean;
  incremental: boolean;
  steps: Steps;
}

function runStryker(
  { npm, files, whole = false, changed = [], passed, ignoreStatic, incremental, steps }: StrykerRun,
  d: Deps,
): number {
  // 前のレポートが残っていると今回のものと取り違えるので、実行する前に消す
  if (!steps.report("前のレポートを消す", removeReport(d.root))) {
    return 1;
  }
  if (incremental) {
    const title = ignoreStatic ? "前の結果のうち使えるものを残す" : "前の結果を消す";
    if (!steps.report(title, prepareResults(d.root, ignoreStatic))) {
      return 1;
    }
  }
  // 外から渡ると対象の範囲が変わるので、ここで置くとき以外は外す。
  // Stryker と、対象の一覧を確かめるファイルごとの検査の両方に同じものを渡す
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
  if (!steps.report("Stryker を実行する", stryker.ok ? [] : [stryker.why])) {
    return 1;
  }
  // 前の Makefile の $(NODE) と同じく、親に付けたフラグは選ばずに子にも付ける（デバッグのフラグなら子も止めたいとみなす）
  const perFile = d.exec(
    [
      process.execPath,
      ...d.execArgv,
      "apps/web/scripts/mutation-per-file.ts",
      ...(whole ? [wholeFlag] : []),
      ...changed,
    ],
    env,
  );
  if (!steps.report("ファイルごとのスコアを確かめる", perFile.ok ? [] : [perFile.why])) {
    return 1;
  }
  d.printer.succeed(passed);
  return 0;
}

// Stryker を実行する手順の数（前のレポートを消す・Stryker・ファイルごとのスコア）。MUTATION_INCREMENTAL なら、前の結果を整える手順が増える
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

// シャードに分けて実行するときの、このシャードの担当
interface Division {
  shard: Shard;
  // 分ける前の対象のすべて
  all: Set<string>;
  mine: Set<string>;
}

// 差分だけを対象にするときも、いつも web の対象のすべてから割り当てる。対象の大きさが変わらなければ同じシャードに入り、
// シャードごとに残した前の結果が効く。大きさが変わって別のシャードに移ったファイルの変異は再実行する
function divide(shard: Shard, out: string, d: Deps): Division | { problems: string[] } {
  try {
    const web = path.join(d.root, "apps/web");
    const names = sourcesIn(web);
    const bad = names.filter((f) => unsafeName(f));
    if (bad.length > 0) {
      return { problems: bad.map((f) => unsafeNameProblem(f)) };
    }
    // 担当は glob でなく名前で渡すので、Stryker の設定が止める名前は、どのシャードでもここで止める
    mutateFrom(names.join("\n"));
    // 実行するまで時間はわからないので、ファイルの大きさで見積もる
    const targets = Object.fromEntries(
      names.map((f) => [f, readFileSync(path.join(web, f), "utf8").length]),
    );
    const parts = assign(targets, shard.total);
    const mine = parts[shard.index - 1]?.files ?? [];
    d.printer.say(
      `対象は ${names.length} ファイル。シャードごとの文字数: ${parts.map((p) => p.load).join("・")}`,
    );
    d.printer.say(`シャード ${shardName(shard)} の担当は ${mine.length} ファイル`);
    for (const f of mine) {
      d.printer.say(`  ${f} (${targets[f]})`);
    }
    if (out !== "") {
      writeShard(out, { ...shard, targets, mine });
    }
    return { shard, all: new Set(names), mine: new Set(mine) };
  } catch (error) {
    return { problems: [(error as Error).message] };
  }
}

// 全シャードの結果から、対象の各ファイルを、ちょうど 1 つのシャードが担当したかを確かめる。担当が通ったかは各シャードが決める
function merge(out: string, { printer }: Deps): number {
  if (out === "") {
    printer.fail(
      "MUTATION_OUT が空（make web-mutation-merge MUTATION_OUT=<シャードの結果を集めたディレクトリ>）",
    );
    return 1;
  }
  const steps = printer.steps(2);
  const { shards, problems } = readShards(out);
  const read = steps.report("シャードの結果を読む", problems);
  const crossed = steps.report("シャードどうしの対象と担当を突き合わせる", checkShards(shards));
  if (!read || !crossed) {
    printer.fail("どのシャードも担当していないファイルがありうる");
    return 1;
  }
  const files = shards.flatMap((s) => s.mine).length;
  printer.succeed(`${shards.length} シャードの担当を合わせると、対象の ${files} ファイルになる`);
  return 0;
}

interface Settings {
  shard: Shard;
  // シャードごとの結果を書き、merge が読むディレクトリ。空なら書かない
  out: string;
  incremental: boolean;
}

function settingsFrom(env: Env): Settings {
  const incremental = env.MUTATION_INCREMENTAL ?? "";
  if (incremental !== "" && incremental !== "true") {
    throw new Error(
      `MUTATION_INCREMENTAL は true だけを受け付ける: ${JSON.stringify(incremental)}`,
    );
  }
  const out = env.MUTATION_OUT ?? "";
  if (out !== "" && !path.isAbsolute(out)) {
    throw new Error(`MUTATION_OUT は絶対パスで渡す（渡された値は ${JSON.stringify(out)}）`);
  }
  return {
    shard: parseShard(env.MUTATION_SHARD ?? ""),
    out,
    incremental: incremental === "true",
  };
}

// flag と同じく、使い方の誤りは 2 で終わる
const exitUsage = 2;

export function main(args: string[], d: Deps): number {
  const [mode, ...npm] = args;
  const known = mode === "merge" ? npm.length === 0 : npm.length > 0;
  if ((mode !== "all" && mode !== "diff" && mode !== "merge") || !known) {
    d.printer.fail(
      "使い方: node apps/web/scripts/web-mutation.ts <all|diff> <npm のコマンド...>、または merge",
    );
    return exitUsage;
  }
  let settings: Settings;
  try {
    settings = settingsFrom(d.env);
  } catch (error) {
    d.printer.fail((error as Error).message);
    return 1;
  }
  const { shard, out, incremental } = settings;
  if (mode === "merge") {
    return merge(out, d);
  }
  const split = shard.total > 1;
  if (out !== "" && !split) {
    d.printer.fail("MUTATION_OUT は、MUTATION_SHARD で 2 シャード以上に分けたときだけ使える");
    return 1;
  }
  const base = d.env.MUTATION_BASE ?? "";
  if (mode === "diff" && base === "") {
    d.printer.fail("MUTATION_BASE が空");
    return 1;
  }
  const stryker = strykerSteps + (incremental ? 1 : 0);
  const total = (split ? 1 : 0) + (mode === "diff" ? diffSteps : 0) + stryker;
  const steps = d.printer.steps(total);
  let division: Division | undefined;
  if (split) {
    const divided = divide(shard, out, d);
    const problems = "problems" in divided ? divided.problems : [];
    if (!steps.report("対象のファイルをシャードに分ける", problems) || "problems" in divided) {
      return 1;
    }
    division = divided;
  }
  // 途中で落ちたように見えないよう、省いた手順を言う
  const skip = (why: string): number => {
    d.printer.succeed(
      `${why}ので、残りの手順（${total - stryker + 1}〜${total}: Stryker）は実行しない`,
    );
    return 0;
  };
  const run = (
    r: Pick<StrykerRun, "files" | "whole" | "changed" | "ignoreStatic">,
    what: string,
  ): number => {
    if (r.files?.length === 0) {
      return skip(`シャード ${shardName(shard)} の担当に変異の対象のファイルがない`);
    }
    const passed = `${what}${split ? `（シャード ${shardName(shard)} の担当）` : ""}のミューテーションテストが通った`;
    return runStryker({ npm, passed, incremental, steps, ...r }, d);
  };
  const runWhole = (r: Pick<StrykerRun, "changed" | "ignoreStatic">): number =>
    run({ ...r, files: division && [...division.mine], whole: split }, "web 全体");
  if (mode === "all") {
    return runWhole({ ignoreStatic: false });
  }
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
      // web 全体の glob も . で始まる名前を対象にしない。変えたファイルだけを対象にするときに Stryker の設定が止める名前は、ここで止める
      try {
        mutateFrom(p.changed.length > 0 ? p.changed.join("\n") : undefined);
      } catch (error) {
        d.printer.fail((error as Error).message);
        return 1;
      }
      d.printer.say("テスト・設定・実行方法を変えたので web 全体を実行する");
      return runWhole({ changed: p.changed, ignoreStatic: true });
    }
    case "none": {
      return skip("差分に変異の対象の web のファイルがない");
    }
    default: {
      const lost = division ? p.files.filter((f) => !division.all.has(f)) : [];
      if (lost.length > 0) {
        d.printer.fail(`差分のファイルが、シャードに分けた対象に無い: ${lost.join("・")}`);
        return 1;
      }
      const files = division ? p.files.filter((f) => division.mine.has(f)) : p.files;
      for (const f of files) {
        d.printer.say(`実行対象: ${f}`);
      }
      return run({ files, ignoreStatic: true }, "差分");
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
