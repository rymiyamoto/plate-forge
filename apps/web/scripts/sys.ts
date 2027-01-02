// make のレシピから移したスクリプトが共通で使う、プロセスとファイルの扱い
import { spawnSync } from "node:child_process";
import { lstatSync, readdirSync, rmdirSync, statSync } from "node:fs";
import path from "node:path";

import type { Env } from "./ui.ts";

// 落ちたときの said は git が標準エラーに書いた理由（無ければ空）、status は終了コード（起動できなかったときは無い）
export type Run =
  | { ok: true; out: string }
  | { ok: false; why: string; status?: number; said?: string };
// 引数の先頭がコマンド。結果は Run で返し、中身の出力はそのまま端末に流す
export type Exec = (argv: string[], env: Env) => Run;
export type Git = (args: string[]) => Run;

// git は hook に GIT_DIR・GIT_INDEX_FILE などを渡す（linked worktree では GIT_DIR が worktree の管理用の
// ディレクトリを指す）。引き継ぐと今いる場所でなくそのリポジトリを読み、GIT_DIR だけがあると今いる
// ディレクトリを最上位と取り違えるので外す。どれが効くかは git のバージョンで増えるので GIT_ で始まるものはすべて外す
export function withoutGitEnv(env: Env): Env {
  return Object.fromEntries(Object.entries(env).filter(([k]) => !k.startsWith("GIT_")));
}

function failure(cmd: string, r: ReturnType<typeof spawnSync>): string | undefined {
  if (r.error) {
    return (r.error as NodeJS.ErrnoException).code === "ENOENT"
      ? `${cmd} が見つからない`
      : r.error.message;
  }
  if (r.signal !== null) {
    return `${cmd} が ${r.signal} で止まった`;
  }
  if (r.status !== 0) {
    return `${cmd} が終了コード ${r.status} で終わった`;
  }
  return undefined;
}

// ASCII 以外の名前を読み違えないよう、UTF-8 として読めない出力は止める
const utf8 = new TextDecoder("utf-8", { fatal: true });
// 既定の 1 MiB では、差分のファイルが多いと git の出力が収まらずに落ちる。単位はバイト
const gitMaxBuffer = 1024 ** 3;

// テストで見つからないときや読めない出力を作れるよう、起動する git を差し替えられるようにする
export function gitIn(root: string, env: Env, git = "git"): Git {
  const clean = withoutGitEnv(env);
  return (args) => {
    const r = spawnSync(git, args, { cwd: root, env: clean, maxBuffer: gitMaxBuffer });
    const why = failure(git, r);
    if (why !== undefined) {
      const said = r.stderr?.toString().trim() ?? "";
      return {
        ok: false,
        why: said === "" ? why : `${why}: ${said}`,
        ...(r.status === null ? {} : { status: r.status }),
        said,
      };
    }
    try {
      return { ok: true, out: utf8.decode(r.stdout) };
    } catch {
      return { ok: false, why: "git の出力が UTF-8 として読めない" };
    }
  };
}

export function execIn(root: string): Exec {
  return (argv, env) => {
    const [cmd = "", ...args] = argv;
    const why = failure(cmd, spawnSync(cmd, args, { cwd: root, env, stdio: "inherit" }));
    return why === undefined ? { ok: true, out: "" } : { ok: false, why };
  };
}

// root から rel までの途中（rel 自身も）にシンボリックリンクがあれば、その問題を返す。
// 消したり書いたりする先がリンクだと、リンクの先（リポジトリの外のこともある）を変えてしまうため。
// 途中が通常のファイルなどで調べられないときも、その先を消せないので問題として返す
export function linkProblem(root: string, rel: string): string | undefined {
  let p = "";
  for (const c of rel.split("/")) {
    p = p === "" ? c : `${p}/${c}`;
    try {
      if (lstatSync(path.join(root, p), { throwIfNoEntry: false })?.isSymbolicLink()) {
        return `${p} がシンボリックリンク`;
      }
    } catch (error) {
      return `${p} を調べられない: ${(error as Error).message}`;
    }
  }
  return undefined;
}

// mkdir -p で作った途中のディレクトリは前からあったものと区別できないので、空のときだけ消す。
// 並べた順に見るので、深いものを先に並べる
export function removeEmptyDirs(root: string, rels: string[]): void {
  for (const rel of rels) {
    const p = path.join(root, rel);
    if (statSync(p, { throwIfNoEntry: false })?.isDirectory() && readdirSync(p).length === 0) {
      rmdirSync(p);
    }
  }
}
