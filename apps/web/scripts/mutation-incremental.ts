// Stryker の incremental が読む前の結果から、当てにできないものを落とす。
// Stryker はファイルの中でも変わった場所だけを見分け、変異の場所の外（呼び出し元の条件など）や、テストの間の
// beforeEach・ファイルの先頭の準備が変わっても前の結果を使う。ファイルごとに見て、中身が違えば丸ごと落とす
import { canary } from "../stryker.config.ts";

interface Mutated {
  source?: unknown;
  mutants: { status?: unknown }[];
}

interface Results {
  files: Record<string, Mutated>;
  testFiles?: Record<string, { source?: unknown }>;
}

// 前の結果で済ませてよい状態。Timeout は、検出したテストが消えたり変わったりしても Stryker が使い回すので入れない
// （同じテストが残っているかを見るのは Killed だけ）。エラーで確かめられなかった変異も流し直す
const settled = new Set<unknown>(["Killed", "Survived", "NoCoverage"]);

const isObject = (v: unknown): v is Record<string, unknown> =>
  typeof v === "object" && v !== null && !Array.isArray(v);

function isResults(v: unknown): v is Results {
  return (
    isObject(v) &&
    isObject(v.files) &&
    Object.values(v.files).every(
      (f) => isObject(f) && Array.isArray(f.mutants) && f.mutants.every((m) => isObject(m)),
    ) &&
    (v.testFiles === undefined ||
      (isObject(v.testFiles) && Object.values(v.testFiles).every((f) => isObject(f))))
  );
}

function parse(raw: string): unknown {
  try {
    return JSON.parse(raw);
  } catch {
    // 形の検査で落とす
    return null;
  }
}

// 使える結果だけの JSON を返す。読めない・形が違うなら undefined。
// read は今のファイルの中身を返す（無ければ undefined）
export function reusable(
  raw: string,
  read: (name: string) => string | undefined,
): string | undefined {
  const results = parse(raw);
  if (!isResults(results)) {
    return undefined;
  }
  const unchanged = ([name, { source }]: [string, { source?: unknown }]) =>
    typeof source === "string" && source === read(name);
  // canary の結果が残っていると、どのファイルにも当たらずに流れたときも、前の結果で当たったように見える
  const files = Object.entries(results.files)
    .filter((entry) => entry[0] !== canary && unchanged(entry))
    .map(([name, f]) => [name, { ...f, mutants: f.mutants.filter((m) => settled.has(m.status)) }]);
  const testFiles = Object.entries(results.testFiles ?? {}).filter((entry) => unchanged(entry));
  return JSON.stringify({
    ...results,
    files: Object.fromEntries(files),
    testFiles: Object.fromEntries(testFiles),
  });
}
