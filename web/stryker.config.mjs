// @ts-check
// 差分版は make web-mutation-diff が STRYKER_MUTATE に 1 行 1 ファイルで渡す
const listed = process.env.STRYKER_MUTATE?.split("\n").filter(Boolean);
// 空の一覧で流すと何も変異させずに通るので止める
if (listed?.length === 0) throw new Error("STRYKER_MUTATE が空");
// mutate は glob として読まれ、Stryker がバックスラッシュを / に変えるので逃がせない。
// 記号や . で始まる名前（Stryker は隠しファイルを合わせない）があると、黙って 0 件で通る
const unsafe = listed?.find((f) => /[\\*?[\]{}()!+@]|(^|\/)\./.test(f));
if (unsafe !== undefined)
  throw new Error(`glob の記号か . で始まる名前を含むファイルは扱えない: ${unsafe}`);

/** @type {import("@stryker-mutator/api/core").PartialStrykerOptions} */
export default {
  testRunner: "vitest",
  vitest: {
    configFile: "vitest.config.ts",
    // Worker は文字列の動的 import で読むので、import をたどって選ばせると Worker のテストが流れない
    related: false,
  },
  mutate: listed === undefined ? ["src/**/*.ts", "src/**/*.vue", "!src/**/*.d.ts"] : listed,
  coverageAnalysis: "perTest",
  concurrency: 4,
  reporters: ["clear-text", "progress", "html", "json"],
  clearTextReporter: { allowEmojis: false, logTests: false },
  thresholds: { high: 90, low: 85, break: 80 },
  tempDirName: ".stryker-tmp",
  cleanTempDir: "always",
};
