// Stryker の break は対象の範囲の合計で判定し、変異が 0 件だとスコアが NaN のまま通るので、
// 0 件でないこと・ファイルごとにも break を下回らないことを確かめる。
// スコアの式は Stryker と同じ（検出 / (検出 + 生き残り + 未到達)、Ignored と型・実行のエラーは数えない）
import { readFileSync, readdirSync, realpathSync } from "node:fs";
import path from "node:path";

import { canary, ignoreStatic, incremental, listed, minScore } from "../stryker.config.ts";

interface Mutant {
  status?: string;
  statusReason?: string;
  // モジュールの読み込み時に動いた変異。テスト中にも動いたものも含む
  static?: boolean;
}

export interface Report {
  files: Record<string, { mutants: Mutant[] }>;
}

export interface Checked {
  errors: string[];
  // 落とさずに知らせるもの
  notes: string[];
}

// 変異が無くてよいファイル。Stryker は変異が 0 件のファイルをレポートに載せず、対象から抜けたのと見分けられないので、
// ここに無いものがレポートに無ければ落とす。足すときは理由を書く
export const noMutants = [
  // Worker とやり取りする型だけ
  "src/core/protocol.ts",
  // 知らせの型だけ
  "src/model/message.ts",
  // 変異の対象にならないテンプレートと型だけ（ShapeFields は as const の定数も持ち、Stryker は変えない）
  "src/components/ClosableAlert.vue",
  "src/components/NoticeActions.vue",
  "src/components/NumberFold.vue",
  "src/components/SchemeSwitch.vue",
  "src/components/SettingsPanel.vue",
  "src/components/ShapeFields.vue",
  "src/components/TextEditor.vue",
];

// 引数の先頭に渡すと、STRYKER_MUTATE の一覧を、web 全体をシャードに分けたうちの担当とみなす
export const wholeFlag = "--whole";

// ゲートの対象になるはずのファイル（web からの相対パス）。mutate の glob の書き間違いや、Stryker が . で始まる名前を
// 対象にしないことで抜けたのに気づけるよう、どちらも使わずに自分でたどる
export function sourcesIn(web: string): string[] {
  const files = ["src", "scripts"]
    .flatMap((dir) => readdirSync(path.join(web, dir), { recursive: true, withFileTypes: true }))
    .filter((e) => !e.isDirectory() && /\.(?:ts|vue)$/u.test(e.name) && !e.name.endsWith(".d.ts"))
    .map((e) => path.relative(web, path.join(e.parentPath, e.name)));
  files.sort();
  return files;
}

const detectedStatuses = ["Killed", "Timeout"];
const undetectedStatuses = ["Survived", "NoCoverage"];
// スコアに数えない状態。バージョンアップで知らない状態が増えたら、数え方を決めるまで落とす
const invalidStatuses = ["Ignored", "CompileError", "RuntimeError"];

// ignoreStatic で実行されなかった変異に Stryker が付ける理由（@stryker-mutator/core の mutant-test-planner.js）。
// 無効化コメントで外した変異も状態は同じ Ignored なので、理由で見分ける。
// バージョンアップで文言が変わると、static だけのファイルを変えた差分版が落ちて気づく
const staticReason = 'Static mutant (and "ignoreStatic" was enabled)';

// ignoreStatic のときにスコアに数えない変異。static でもテスト中にも動いたものは、そのテストだけで実行される。
// 読み込み時の動きを確かめるテストが実行されずに生き残ることがあり、殺せたものだけ数えるとスコアが甘くなるので、結果によらず外す
function uncountedStatic(m: Mutant): boolean {
  return (
    m.static === true &&
    (m.status === "Ignored"
      ? m.statusReason === staticReason
      : [...detectedStatuses, ...undetectedStatuses].includes(m.status ?? ""))
  );
}

// 丸め上げて break ちょうどに見えないよう、小数 2 桁で切り捨てる。浮動小数の誤差を避けて件数の整数で割る
function floor2(detected: number, valid: number): string {
  const hundredths = Math.floor((detected * 10_000) / valid);
  return `${Math.floor(hundredths / 100)}.${String(hundredths % 100).padStart(2, "0")}`;
}

interface Counts {
  detected: number;
  valid: number;
}

function belowMin(name: string, { detected, valid }: Counts, min: number): string[] {
  return valid > 0 && (detected / valid) * 100 < min
    ? [`${name}: ${floor2(detected, valid)}（${detected}/${valid}）が break の ${min} を下回る`]
    : [];
}

const sum = (ns: number[]): number => ns.reduce((a, b) => a + b, 0);

export interface Mode {
  // 差分版で対象にしたファイルの一覧。全体を実行したときは渡さない
  files?: string[] | undefined;
  // files は web 全体をシャードに分けたうちの担当。無効化した変異や一覧の扱いは、全体を実行したときと同じにする
  whole?: boolean;
  // web 全体を実行した差分版で変えた src。変異をすべて外したら files と同じく落とす
  changed?: string[];
  // ゲートの対象になるはずのファイル（sourcesIn）。全体を実行したときに、レポートに無いものを探す
  sources?: string[];
  // 変異が無くてよいファイル（noMutants）
  exempt?: string[];
  // Stryker に渡した ignoreStatic
  ignoreStatic?: boolean;
  // 前の結果を使って実行した
  reused?: boolean;
}

function missingCanary(report: Report): string[] {
  return canary in report.files
    ? []
    : [
        `${canary} がレポートに無い。どのファイルにも当たっていないか、${canary} が消えた・名前が変わった・変異が 0 件になった。` +
          "除外の設定、置き場所のパスの glob の記号、stryker.config.ts の canary を確かめる",
      ];
}

const hasMutants = (report: Report, f: string): boolean =>
  (report.files[f]?.mutants.length ?? 0) > 0;

const withoutMutants = (report: Report, files: string[]): string[] =>
  files.filter((f) => !hasMutants(report, f)).map((f) => `${f}: 変異が 0 件`);

function checkScope(report: Report, expected: string[], exempt: string[]): string[] {
  const missing = expected.filter((f) => !hasMutants(report, f) && !exempt.includes(f));
  const errors = exempt
    .filter((f) => hasMutants(report, f))
    .map((f) => `${f}: 変異があるので、scripts/mutation-per-file.ts の noMutants から外す`);
  if (missing.length > 0) {
    errors.push(
      `変異が 0 件のファイルがある:\n${missing.map((f) => `  ${f}`).join("\n")}\n` +
        "対象から抜けたのなら、stryker.config.ts の mutate・除外の設定と、ファイルの名前（. で始まるものは対象にならない）を直す。" +
        "型だけのファイルなら、scripts/mutation-per-file.ts の noMutants に理由を付けて足す",
    );
  }
  return errors;
}

interface FileChecked extends Checked, Counts {
  skipped: boolean;
}

function checkFile(
  file: string,
  mutants: Mutant[],
  { min, withoutStatic, mayBeOff }: { min: number; withoutStatic: boolean; mayBeOff: boolean },
): FileChecked {
  const unknown = mutants
    .map((m) => m.status ?? "（状態なし）")
    .filter((s) => ![...detectedStatuses, ...undetectedStatuses, ...invalidStatuses].includes(s));
  if (unknown.length > 0) {
    const error = `${file}: 知らない状態 ${[...new Set(unknown)].join("・")} があり、数え方が決まらない`;
    return { errors: [error], notes: [], detected: 0, valid: 0, skipped: true };
  }
  const counted = withoutStatic ? mutants.filter((m) => !uncountedStatic(m)) : mutants;
  const statics = mutants.length - counted.length;
  const count = (statuses: string[]) =>
    counted.filter((m) => statuses.includes(m.status ?? "")).length;
  const detected = count(detectedStatuses);
  const valid = detected + count(undetectedStatuses);
  const notes =
    statics > 0
      ? [
          `${file}: static な変異 ${statics} 件はスコアに数えない（毎晩の全体で確かめる）。ほかの有効な変異は ${valid} 件`,
        ]
      : [];
  const counts = { detected, valid, skipped: false };
  if (valid > 0) {
    return { errors: belowMin(file, counts, min), notes, ...counts };
  }
  // static は毎晩の全体では数えるのでゲートの対象から外れていない。レポートに載っているので、canary でも当たったと分かる。
  // ほかの変異をコメントで外していれば、static があっても外したファイルとして扱う
  if (statics > 0 && count(["Ignored"]) === 0) {
    return { errors: [], notes, ...counts };
  }
  const off = checkOff(file, mayBeOff);
  return { errors: off.errors, notes: [...notes, ...off.notes], ...counts };
}

// 無効化のコメントなどで、変異をすべて外したファイル。
// 無効化の書式そのものをコメントの先頭に書くと、Stryker が指示とみなし、このファイルの変異が外れる
function checkOff(file: string, mayBeOff: boolean): Checked {
  const invalid = `${file}: 変異が 0 件（すべて無効）`;
  if (mayBeOff) {
    return { errors: [], notes: [invalid] };
  }
  const reason =
    file === canary
      ? "canary は変異を持っていないと当たったか確かめられないので、stryker.config.ts の canary を確かめる"
      : "差分のファイルの変異をすべて外すとゲートの対象から外れるので、外す理由を見直す";
  return { errors: [`${invalid}。${reason}`], notes: [] };
}

interface Scope {
  expected: string[];
  exempt: string[];
}

// シャードに分けると、担当が型や static だけになりうるので、担当を渡したときは canary だけで見分ける
function unmatchedInWhole(
  report: Report,
  { empty, sharded, reused }: { empty: boolean; sharded: boolean; reused: boolean },
): string[] {
  const errors =
    empty && !sharded
      ? ["変異が 0 件。mutate や除外の設定と、置き場所のパスの glob の記号を確かめる"]
      : [];
  // 前の結果を使うと、どのファイルにも当たらなくてもそれが載って 0 件にならないので、必ず再実行する canary で見分ける。
  // 担当を渡して実行したときは、差分版と同じく canary を足している
  return reused || sharded ? [...errors, ...missingCanary(report)] : errors;
}

function checkWholeScope(
  report: Report,
  { expected, exempt }: Scope,
  { unmatched, changed, gone }: { unmatched: string[]; changed: string[]; gone: string[] },
): Checked {
  return {
    errors: [
      // どのファイルにも当たっていなければ、すべての名前を並べても原因は分からない
      ...(unmatched.length > 0 ? unmatched : checkScope(report, expected, exempt)),
      ...gone.map(
        (f) => `${f}: ファイルが無いので、scripts/mutation-per-file.ts の noMutants から外す`,
      ),
    ],
    notes: withoutMutants(
      report,
      changed.filter((f) => exempt.includes(f)),
    ),
  };
}

function checkDiffScope(report: Report, { expected, exempt }: Scope): Checked {
  // Stryker は変異が 0 件のファイルをレポートに載せないので、当たらなかったのと見分けるために canary を足して実行している
  const missing = missingCanary(report);
  return missing.length > 0
    ? { errors: missing, notes: [] }
    : {
        errors: checkScope(report, expected, exempt),
        notes: withoutMutants(report, exempt),
      };
}

export function check(
  report: Report,
  min: number,
  {
    files,
    whole = files === undefined,
    changed = [],
    sources = [],
    exempt = [],
    ignoreStatic: withoutStatic = false,
    reused = false,
  }: Mode = {},
): Checked {
  // 前の結果を使うと、対象の一覧に無いファイルの前の結果もレポートに載る
  const inScope = files && new Set([...files, canary]);
  // 前に有効だったかは分からないので、変異をすべて外したファイルは、差分版で対象にしたものだけ落とす。
  // 担当を渡して実行したときの canary は、当たったかを見分けるのに使うので、差分版と同じく落とす
  const mayBeOff = (file: string) =>
    whole && !changed.includes(file) && !(file === canary && files !== undefined);
  const checked = Object.entries(report.files)
    .filter(([file]) => inScope?.has(file) !== false)
    .map(([file, { mutants }]) =>
      checkFile(file, mutants, { min, withoutStatic, mayBeOff: mayBeOff(file) }),
    );
  const total = {
    detected: sum(checked.map((c) => c.detected)),
    valid: sum(checked.map((c) => c.valid)),
  };
  const skipped = checked.some((c) => c.skipped);

  const expected = files ?? sources;
  const scope = { expected, exempt: exempt.filter((f) => expected.includes(f)) };
  const scoped = whole
    ? checkWholeScope(report, scope, {
        unmatched: unmatchedInWhole(report, {
          // 知らない状態で飛ばしたファイルがあれば、0 件はそのせいなので設定の案内は出さない
          empty: total.valid === 0 && !skipped,
          sharded: files !== undefined,
          reused,
        }),
        changed,
        gone: exempt.filter((f) => !sources.includes(f)),
      })
    : checkDiffScope(report, scope);

  return {
    errors: [
      ...checked.flatMap((c) => c.errors),
      // Stryker の break を切っているので、合計もここで確かめる
      ...(withoutStatic && !skipped ? belowMin("合計", total, min) : []),
      ...scoped.errors,
    ],
    notes: [...checked.flatMap((c) => c.notes), ...scoped.notes],
  };
}

// シンボリックリンク越しに呼ばれても入口と分かるよう、実体のパスで比べる
const [, entry, ...args] = process.argv;
if (entry && realpathSync(entry) === realpathSync(import.meta.filename)) {
  const report = JSON.parse(
    readFileSync(new URL("../reports/mutation/mutation.json", import.meta.url), "utf8"),
  ) as Report;
  const { errors, notes } = check(report, minScore, {
    files: listed,
    whole: args[0] === wholeFlag || listed === undefined,
    // wholeFlag が混ざっても、どのファイルの名前とも合わない
    changed: args,
    sources: sourcesIn(path.join(import.meta.dirname, "..")),
    exempt: noMutants,
    ignoreStatic,
    reused: incremental === "reuse",
  });
  for (const line of [...notes, ...errors]) {
    console.error(line);
  }
  process.exitCode = errors.length > 0 ? 1 : 0;
}
