import type { PartialStrykerOptions } from "@stryker-mutator/api/core";

// mutate は glob として読まれ、Stryker がバックスラッシュを / に変えるので逃がせない。
// 記号や . で始まる名前（Stryker は隠しファイルを合わせない）があると、黙って 0 件で通る
const unsafeName = /[\\*?[\]{}()!+@]|(?:^|\/)\./u;

// 差分版は make web-mutation-diff が 1 行 1 ファイルで渡す。渡されなければ全体を流す
export function mutateFrom(raw: string | undefined): string[] | undefined {
  if (raw === undefined) {
    return undefined;
  }
  const listed = raw.split("\n").filter(Boolean);
  // 空の一覧で流すと何も変異させずに通るので止める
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
const listed = mutateFrom(process.env.STRYKER_MUTATE);

export default {
  testRunner: "vitest",
  vitest: {
    configFile: "vitest.config.ts",
    // Worker は文字列の動的 import で読むので、import をたどって選ばせると Worker のテストが流れない
    related: false,
  },
  mutate: listed ?? ["src/**/*.ts", "src/**/*.vue", "!src/**/*.d.ts"],
  coverageAnalysis: "perTest",
  concurrency: 4,
  reporters: ["clear-text", "progress", "html", "json"],
  clearTextReporter: { allowEmojis: false, logTests: false },
  // break は core の gomu と同じ 85。今の実測（全体 97.5、いちばん低いファイル 95.5）より下げてあるのは、
  // 少ない変異しか持たない新しいファイルや、等価で殺せない変異が 1〜2 件残っただけで止めないため。
  // break は mutation-per-file.ts がファイルごとにも当てる。low・high は報告の色分けで、実測が緑に入る値にしている
  thresholds: { high: 95, low: 90, break: 85 },
  tempDirName: ".stryker-tmp",
  cleanTempDir: "always",
} satisfies PartialStrykerOptions;
