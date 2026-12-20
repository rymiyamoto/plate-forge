// vize check は references の打ち間違いや、参照先が壊れているか何も含まないことを黙って読み飛ばし、
// 残りだけを検査して通るので、型検査の前にここで止める。tsconfig はコメントを書かない JSON として読む
import { existsSync, globSync, readFileSync, statSync } from "node:fs";
import { dirname, join, resolve } from "node:path";
import { fileURLToPath } from "node:url";

function readJson(
  file: string,
  label: string,
  errors: string[],
): Record<string, unknown> | undefined {
  let v: unknown;
  try {
    v = JSON.parse(readFileSync(file, "utf8"));
  } catch (e) {
    errors.push(`${label} を JSON として読めない: ${e instanceof Error ? e.message : String(e)}`);
    return undefined;
  }
  if (typeof v !== "object" || v === null || Array.isArray(v)) {
    errors.push(`${label} がオブジェクトでない`);
    return undefined;
  }
  return v as Record<string, unknown>;
}

// 問題をすべて返す。空なら通す
export function checkTsconfig(root: string): string[] {
  const errors: string[] = [];
  const top = readJson(join(root, "tsconfig.json"), "tsconfig.json", errors);
  if (!top) return errors;
  const refs = top.references;
  if (!Array.isArray(refs) || refs.length === 0) {
    errors.push("tsconfig.json に references が無い");
    return errors;
  }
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
    const cfg = readJson(file, p, errors);
    if (!cfg) continue;
    const include = cfg.include;
    if (!Array.isArray(include) || include.length === 0) {
      errors.push(`${p} の include が空`);
      continue;
    }
    for (const pat of include as unknown[]) {
      if (typeof pat !== "string" || globSync(pat, { cwd: dirname(file) }).length === 0) {
        errors.push(`${p} の include が何にも当たらない: ${JSON.stringify(pat)}`);
      }
    }
  }
  return errors;
}

if (process.argv[1] && resolve(process.argv[1]) === fileURLToPath(import.meta.url)) {
  const errors = checkTsconfig(process.argv[2] ?? ".");
  for (const e of errors) console.error(e);
  process.exitCode = errors.length > 0 ? 1 : 0;
}
