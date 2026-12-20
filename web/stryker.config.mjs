// @ts-check
// 差分版は make web-mutation-diff が STRYKER_MUTATE に 1 行 1 ファイルで渡す。
// mutate は glob として読まれるので、ファイル名の記号は逃がす
const files = process.env.STRYKER_MUTATE;
const escape = (f) => f.replace(/[\\*?[\]{}()!+@]/g, "\\$&");
const listed = files?.split("\n").filter(Boolean);
// 空の一覧で流すと何も変異させずに通るので止める
if (listed?.length === 0) throw new Error("STRYKER_MUTATE が空");

/** @type {import("@stryker-mutator/api/core").PartialStrykerOptions} */
export default {
  testRunner: "vitest",
  vitest: {
    configFile: "vitest.config.ts",
    // Worker は文字列の動的 import で読むので、import をたどって選ばせると Worker のテストが流れない
    related: false,
  },
  mutate:
    listed === undefined ? ["src/**/*.ts", "src/**/*.vue", "!src/**/*.d.ts"] : listed.map(escape),
  coverageAnalysis: "perTest",
  concurrency: 4,
  reporters: ["clear-text", "progress", "html", "json"],
  clearTextReporter: { allowEmojis: false, logTests: false },
  thresholds: { high: 90, low: 85, break: 80 },
  tempDirName: ".stryker-tmp",
  cleanTempDir: "always",
};
