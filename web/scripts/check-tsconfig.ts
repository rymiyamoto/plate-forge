// vize check は references の打ち間違いや、参照先が壊れているか何も含まないことを黙って読み飛ばし、
// 残りだけを検査して通るので、型検査の前にここで止める。
// 設定の読み方（JSONC・extends・exclude・include の書き方）は tsc に任せ、その結果だけを見る
import { spawnSync } from "node:child_process";
import { existsSync, globSync, realpathSync, statSync } from "node:fs";
import { dirname, join, matchesGlob, relative, resolve } from "node:path";
import { fileURLToPath } from "node:url";

type Run = { ok: true; out: string } | { ok: false; why: string };

function runTsc(tsc: string, args: string[], timeoutMs: number): Run {
  const r = spawnSync(tsc, args, { encoding: "utf8", timeout: timeoutMs });
  if ((r.error as NodeJS.ErrnoException | undefined)?.code === "ETIMEDOUT") {
    return { ok: false, why: `tsc が ${timeoutMs / 1000} 秒で終わらなかった` };
  }
  if (r.error) return { ok: false, why: r.error.message };
  if (r.status !== 0) return { ok: false, why: (r.stdout + r.stderr).trim().split("\n")[0] ?? "" };
  return { ok: true, out: r.stdout };
}

// 形の崩れた設定（オブジェクトでない、path や include が文字列でない）は tsc が先に落とし、
// null の参照は tsc が読み飛ばすので、通ったものはこの形で読む
type Config = { references?: { path: string }[]; include?: string[] };

function showConfig(tsc: string, file: string, timeoutMs: number): Config | string {
  const r = runTsc(tsc, ["-p", file, "--showConfig"], timeoutMs);
  if (!r.ok) return r.why;
  return JSON.parse(r.out) as Config;
}

const inNodeModules = (f: string) => f.split(/[\\/]/).includes("node_modules");

// tsc は拡張子もワイルドカードもない include をディレクトリとして中をすべて読む
function asGlob(pattern: string): string {
  const p = pattern.replace(/^\.\//, "");
  if (/[*?]/.test(p) || /\.[^/]+$/.test(p)) return p;
  return `${p.replace(/\/$/, "")}/**/*`;
}

// 問題をすべて返す。空なら通す
export function checkTsconfig(
  root: string,
  tsc = join(root, "node_modules/.bin/tsc"),
  timeoutMs = 60_000,
): string[] {
  const errors: string[] = [];
  const top = showConfig(tsc, join(root, "tsconfig.json"), timeoutMs);
  if (typeof top === "string") return [`tsconfig.json を読めない: ${top}`];
  const refs = top.references ?? [];
  if (refs.length === 0) return ["tsconfig.json に references が無い"];
  for (const { path: p } of refs) {
    let file = resolve(root, p);
    if (existsSync(file) && statSync(file).isDirectory()) file = join(file, "tsconfig.json");
    if (!existsSync(file)) {
      errors.push(`references の先が無い: ${p}`);
      continue;
    }
    const cfg = showConfig(tsc, file, timeoutMs);
    if (typeof cfg === "string") {
      errors.push(`${p} を読めない: ${cfg}`);
      continue;
    }
    // 入力が無いと tsc は TS18003 で落ちる。exclude で全部外れたときや、{a,b} の書き方（tsc は展開しない）もここで止まる
    const listed = runTsc(tsc, ["-p", file, "--listFilesOnly"], timeoutMs);
    if (!listed.ok) {
      errors.push(`${p} の検査する ts のファイルを集められない: ${listed.why}`);
      continue;
    }
    const files = listed.out.split("\n").filter((f) => /\.[cm]?tsx?$/.test(f) && !inNodeModules(f));
    if (files.length === 0) {
      errors.push(`${p} に検査する ts のファイルが無い`);
      continue;
    }
    // ほかのパターンで 1 つでも当たれば tsc は落ちないので、パターンごとに確かめる。
    // .vue は tsc が集めない（型は vize が見る）ので、ディスク上のファイルに当てる
    const dir = dirname(file);
    const rel = files.map((f) => relative(dir, f));
    for (const pat of cfg.include ?? []) {
      const g = asGlob(pat);
      const hit = pat.endsWith(".vue")
        ? globSync(g, { cwd: dir }).some((f) => !inNodeModules(f))
        : rel.some((f) => matchesGlob(f, g));
      if (!hit) {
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
