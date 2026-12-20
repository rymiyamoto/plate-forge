// vize check は references の打ち間違いや、参照先が壊れているか何も含まないことを黙って読み飛ばし、
// 残りだけを検査して通るので、型検査の前にここで止める。
// 設定の読み方（JSONC・extends・exclude・include の書き方）は tsc に任せ、その結果だけを見る
import { spawnSync } from "node:child_process";
import { existsSync, realpathSync, statSync } from "node:fs";
import { dirname, join, matchesGlob, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

type Run = { ok: true; out: string } | { ok: false; why: string };

function runTsc(tsc: string, args: string[]): Run {
  const r = spawnSync(tsc, args, { encoding: "utf8" });
  if (r.error) return { ok: false, why: r.error.message };
  if (r.status !== 0) return { ok: false, why: (r.stdout + r.stderr).trim().split("\n")[0] ?? "" };
  return { ok: true, out: r.stdout };
}

function showConfig(tsc: string, file: string): Record<string, unknown> | string {
  const r = runTsc(tsc, ["-p", file, "--showConfig"]);
  if (!r.ok) return r.why;
  const v: unknown = JSON.parse(r.out);
  if (typeof v !== "object" || v === null || Array.isArray(v)) return "設定がオブジェクトでない";
  return v as Record<string, unknown>;
}

// tsc は拡張子もワイルドカードもない include をディレクトリとして中をすべて読む
function asGlob(pattern: string): string {
  const p = pattern.replace(/^\.\//, "");
  if (/[*?]/.test(p) || /\.[^/]+$/.test(p)) return p;
  return `${p.replace(/\/$/, "")}/**/*`;
}

// 問題をすべて返す。空なら通す
export function checkTsconfig(root: string, tsc = join(root, "node_modules/.bin/tsc")): string[] {
  const errors: string[] = [];
  const top = showConfig(tsc, join(root, "tsconfig.json"));
  if (typeof top === "string") return [`tsconfig.json を読めない: ${top}`];
  const refs = top.references;
  if (!Array.isArray(refs) || refs.length === 0) return ["tsconfig.json に references が無い"];
  for (const ref of refs as unknown[]) {
    const p = (ref as { path?: unknown } | null)?.path;
    if (typeof p !== "string" || p === "") {
      errors.push(`references の path が文字列でない: ${JSON.stringify(ref)}`);
      continue;
    }
    let file = resolve(root, p);
    if (existsSync(file) && statSync(file).isDirectory()) file = join(file, "tsconfig.json");
    if (!existsSync(file)) {
      errors.push(`references の先が無い: ${p}`);
      continue;
    }
    const cfg = showConfig(tsc, file);
    if (typeof cfg === "string") {
      errors.push(`${p} を読めない: ${cfg}`);
      continue;
    }
    // 入力が無いと tsc は TS18003 で落ちる。exclude で全部外れたときや、{a,b} の書き方（tsc は展開しない）もここで止まる
    const listed = runTsc(tsc, ["-p", file, "--listFilesOnly"]);
    if (!listed.ok) {
      errors.push(`${p} の検査する ts のファイルを集められない: ${listed.why}`);
      continue;
    }
    const files = listed.out
      .split("\n")
      .filter((f) => /\.[cm]?tsx?$/.test(f) && !f.split(/[\\/]/).includes("node_modules"));
    if (files.length === 0) {
      errors.push(`${p} に検査する ts のファイルが無い`);
      continue;
    }
    // ほかのパターンで 1 つでも当たれば tsc は落ちないので、パターンごとに確かめる。
    // .vue は tsc が集めないので、ここでは見ない（vize に任せる）
    const include = Array.isArray(cfg.include) ? (cfg.include as unknown[]) : [];
    const rel = files.map((f) => relative(dirname(file), f));
    for (const pat of include) {
      if (typeof pat !== "string") {
        errors.push(`${p} の include に文字列でないものがある: ${JSON.stringify(pat)}`);
        continue;
      }
      if (pat.endsWith(".vue")) continue;
      const g = asGlob(pat);
      if (!rel.some((f) => matchesGlob(f, g))) {
        errors.push(`${p} の include が何にも当たらない: ${JSON.stringify(pat)}`);
      }
    }
  }
  return errors;
}

// シンボリックリンク越しに呼ばれても入口と分かるよう、実体のパスで比べる
const entry = process.argv[1];
if (entry && realpathSync(entry) === realpathSync(fileURLToPath(import.meta.url))) {
  const errors = checkTsconfig(process.argv[2] ?? ".");
  for (const e of errors) console.error(e);
  process.exitCode = errors.length > 0 ? 1 : 0;
}
