import type { PartialStrykerOptions } from "@stryker-mutator/api/core";

// mutate は glob として読まれ、Stryker がバックスラッシュを / に変えるのでエスケープできない。
// glob の記号を含む名前や . で始まる名前（Stryker は隠しファイルを対象にしない）があると、黙って 0 件で通る
const unsafeName = /[\\*?[\]{}()!+@]|(?:^|\/)\./u;

// 置き場所のパスに glob の記号があると、Stryker はどのファイルにも当たらず黙って通る。
// 一覧を渡して実行するときもこれを足す。レポートにこれがあれば、glob が当たる場所で実行されたと分かる。
// そのうえで一覧のファイルがレポートに無ければ、変異が 0 件のファイルだと分かる
export const canary = "src/main.ts";

// 差分版と、シャードに分けたときは、web-mutation.ts が 1 行 1 ファイルで渡す。渡されなければ全体を実行する
export function mutateFrom(raw: string | undefined): string[] | undefined {
  if (raw === undefined) {
    return undefined;
  }
  const listed = raw.split("\n").filter(Boolean);
  // 空の一覧で実行すると何も変異させずに通るので止める
  if (listed.length === 0) {
    throw new Error("STRYKER_MUTATE が空");
  }
  const unsafe = listed.find((f) => unsafeName.test(f));
  if (unsafe !== undefined) {
    throw new Error(`glob の記号か . で始まる名前を含むファイルは扱えない: ${unsafe}`);
  }
  return listed;
}

// oxlint-disable-next-line node/no-process-env -- 差分版の対象は make から環境変数で受け取るしかない
export const listed = mutateFrom(process.env.STRYKER_MUTATE);

// 読み込み時にだけ動くコードの変異は 1 件ごとにすべてのテストを再実行して遅いので、
// make web-mutation-diff では実行せず、毎晩の make web-mutation で確かめる
export function ignoreStaticFrom(raw: string | undefined): boolean {
  if (raw !== undefined && raw !== "true") {
    throw new Error(`STRYKER_IGNORE_STATIC は true だけを受け付ける: ${JSON.stringify(raw)}`);
  }
  return raw === "true";
}

// oxlint-disable-next-line node/no-process-env -- STRYKER_MUTATE と同じく、環境変数で受け取るしかない
export const ignoreStatic = ignoreStaticFrom(process.env.STRYKER_IGNORE_STATIC);

// 前の結果を使うか。reuse は変わっていない分を実行せず、fresh はすべて実行して次に使う結果だけを残す
export function incrementalFrom(raw: string | undefined): "reuse" | "fresh" | undefined {
  if (raw !== undefined && raw !== "reuse" && raw !== "fresh") {
    throw new Error(
      `STRYKER_INCREMENTAL は reuse か fresh だけを受け付ける: ${JSON.stringify(raw)}`,
    );
  }
  return raw;
}

// oxlint-disable-next-line node/no-process-env -- STRYKER_MUTATE と同じく、環境変数で受け取るしかない
export const incremental = incrementalFrom(process.env.STRYKER_INCREMENTAL);

export const incrementalFile = "reports/stryker-incremental.json";

// スコアの下限（%）。core の gomu（tools/cmd/mutation/gomu.go の threshold）に揃える。今の実測（全体で 98 台、いちばん低いファイルでも 96 台）より下げてあるのは、
// 少ない変異しか持たない新しいファイルや、等価で殺せない変異が 1〜2 件残っただけで止めないため。
// mutation-per-file.ts がファイルごとにも当てる
export const minScore = 85;

export default {
  testRunner: "vitest",
  vitest: {
    configFile: "vitest.config.ts",
    // Worker は文字列の動的 import で読むので、import をたどって選ばせると Worker のテストが実行されない
    related: false,
  },
  mutate:
    listed === undefined
      ? ["src/**/*.ts", "src/**/*.vue", "!src/**/*.d.ts", "scripts/**/*.ts"]
      : [...new Set([...listed, canary])],
  coverageAnalysis: "perTest",
  ignoreStatic,
  incremental: incremental !== undefined,
  force: incremental === "fresh",
  incrementalFile,
  concurrency: 4,
  reporters: ["clear-text", "progress", "html", "json"],
  clearTextReporter: { allowEmojis: false, logTests: false },
  // low・high は報告の色分けで、実測が緑に入る値にしている。
  // ignoreStatic でも、テスト中にも動く static な変異は一部のテストだけで実行されて合計に入るので、
  // Stryker には判定させず、それを除いた合計を mutation-per-file.ts が確かめる
  thresholds: { high: 95, low: 90, break: ignoreStatic ? null : minScore },
  tempDirName: ".stryker-tmp",
  cleanTempDir: "always",
} satisfies PartialStrykerOptions;
