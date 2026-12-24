import { describe, expect, it } from "vitest";

import { reusable } from "../scripts/mutation-incremental.ts";
import { canary } from "../stryker.config.ts";

const now: Record<string, string> = {
  "src/a.ts": "a",
  "src/b.ts": "b",
  [canary]: "main",
  "test/a.test.ts": "ta",
  "test/b.test.ts": "tb",
};

const mutants = (...statuses: unknown[]) => ({
  mutants: statuses.map((status) => ({ status, id: "1" })),
});
const same = (name: string, ...statuses: unknown[]) => ({
  source: now[name],
  ...mutants(...statuses),
});

function run(results: unknown): unknown {
  const kept = reusable(JSON.stringify(results), (name) => now[name]);
  return kept === undefined ? undefined : JSON.parse(kept);
}

describe(reusable, () => {
  it.each([
    {
      name: "中身が同じファイル",
      files: { "src/a.ts": same("src/a.ts", "Killed") },
      want: { "src/a.ts": same("src/a.ts", "Killed") },
    },
    {
      name: "中身が違うファイルだけ落とす",
      files: {
        "src/a.ts": { ...same("src/a.ts", "Killed"), source: "old" },
        "src/b.ts": same("src/b.ts", "Killed"),
      },
      want: { "src/b.ts": same("src/b.ts", "Killed") },
    },
    { name: "消えたファイル", files: { "src/gone.ts": { source: "x", ...mutants("Killed") } } },
    { name: "消えたファイルで、中身の記録も無い", files: { "src/gone.ts": mutants("Killed") } },
    { name: "canary は中身が同じでも落とす", files: { [canary]: same(canary, "Killed") } },
    {
      name: "テストで確かめられた変異だけ残す",
      files: {
        "src/a.ts": same(
          "src/a.ts",
          "Killed",
          "Timeout",
          "Survived",
          "NoCoverage",
          "RuntimeError",
          "CompileError",
          "Ignored",
          "Pending",
          undefined,
        ),
      },
      want: { "src/a.ts": same("src/a.ts", "Killed", "Timeout", "Survived", "NoCoverage") },
    },
  ])("$name", ({ files, want = {} }) => {
    expect(run({ schemaVersion: "1.0", files })).toStrictEqual({
      schemaVersion: "1.0",
      files: want,
      testFiles: {},
    });
  });

  it("テストのファイルも、中身が違う・消えた・中身の記録が無いものを落とす", () => {
    const kept = { source: "ta", tests: [{ id: "1", name: "x" }] };
    const testFiles = {
      "test/a.test.ts": kept,
      "test/b.test.ts": { source: "old", tests: [] },
      "test/gone.test.ts": { source: "x", tests: [] },
      "": { tests: [] },
    };
    expect(run({ files: {}, testFiles })).toStrictEqual({
      files: {},
      testFiles: { "test/a.test.ts": kept },
    });
  });

  it.each([
    { name: "空", raw: "" },
    { name: "途中で切れた JSON", raw: '{"files":{' },
    { name: "null", raw: "null" },
    { name: "配列", raw: "[]" },
    { name: "files が無い", raw: "{}" },
    { name: "files が配列", raw: '{"files":[]}' },
    { name: "ファイルが null", raw: '{"files":{"src/a.ts":null}}' },
    { name: "mutants が無い", raw: '{"files":{"src/a.ts":{"source":"a"}}}' },
    { name: "testFiles が文字列", raw: '{"files":{},"testFiles":"x"}' },
    { name: "テストのファイルが null", raw: '{"files":{},"testFiles":{"test/a.test.ts":null}}' },
    { name: "変異が null", raw: '{"files":{"src/a.ts":{"source":"a","mutants":[null]}}}' },
  ])("$name なら無いものとする", ({ raw }) => {
    expect(reusable(raw, (name) => now[name])).toBeUndefined();
  });
});
