import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { dirname, join } from "node:path";
import { afterEach, describe, expect, it } from "vitest";
import { checkTsconfig } from "../scripts/check-tsconfig.ts";

let root: string;

afterEach(() => {
  rmSync(root, { recursive: true, force: true });
});

const ok = JSON.stringify({ include: ["src/**/*.ts"] });

// files はルートからの相対パスと中身
function arrange(files: Record<string, string>) {
  root = mkdtempSync(join(tmpdir(), "check-tsconfig-"));
  for (const [name, body] of Object.entries(files)) {
    mkdirSync(dirname(join(root, name)), { recursive: true });
    writeFileSync(join(root, name), body);
  }
}

describe("checkTsconfig", () => {
  it.each<{ name: string; files: Record<string, string>; want: unknown[] }>([
    {
      name: "参照先がそろっていれば通す",
      files: {
        "tsconfig.json": JSON.stringify({
          files: [],
          references: [{ path: "./tsconfig.app.json" }],
        }),
        "tsconfig.app.json": ok,
        "src/a.ts": "",
      },
      want: [],
    },
    {
      name: "複数行に書いた参照も読む",
      files: {
        "tsconfig.json":
          '{\n  "references": [\n    {\n      "path":\n        "./tsconfig.app.json"\n    }\n  ]\n}',
        "tsconfig.app.json": ok,
        "src/a.ts": "",
      },
      want: [],
    },
    {
      name: "ディレクトリの参照はその中の tsconfig.json を読む",
      files: {
        "tsconfig.json": JSON.stringify({ references: [{ path: "./sub" }] }),
        "sub/tsconfig.json": ok,
        "sub/src/a.ts": "",
      },
      want: [],
    },
    {
      name: "tsconfig.json が壊れていれば止める",
      files: { "tsconfig.json": "{" },
      want: [expect.stringContaining("tsconfig.json を JSON として読めない")],
    },
    {
      name: "コメントがあれば止める",
      files: {
        "tsconfig.json": '{\n  // x\n  "references": [{ "path": "./tsconfig.app.json" }]\n}',
        "tsconfig.app.json": ok,
        "src/a.ts": "",
      },
      want: [expect.stringContaining("tsconfig.json を JSON として読めない")],
    },
    {
      name: "references が無ければ止める",
      files: { "tsconfig.json": JSON.stringify({ files: [] }) },
      want: ["tsconfig.json に references が無い"],
    },
    {
      name: "references が空なら止める",
      files: { "tsconfig.json": JSON.stringify({ references: [] }) },
      want: ["tsconfig.json に references が無い"],
    },
    {
      name: "参照の打ち間違いは止める",
      files: {
        "tsconfig.json": JSON.stringify({ references: [{ path: "./tsconfig.tset.json" }] }),
      },
      want: ["references の先が無い: ./tsconfig.tset.json"],
    },
    {
      name: "複数行に書いた参照の打ち間違いも止める",
      files: {
        "tsconfig.json":
          '{\n  "references": [\n    {\n      "path":\n        "./tsconfig.tset.json"\n    }\n  ]\n}',
      },
      want: ["references の先が無い: ./tsconfig.tset.json"],
    },
    {
      name: "tsconfig.json の無いディレクトリの参照は止める",
      files: {
        "tsconfig.json": JSON.stringify({ references: [{ path: "./sub" }] }),
        "sub/a.ts": "",
      },
      want: ["references の先が無い: ./sub"],
    },
    {
      name: "path の無い参照は止める",
      files: { "tsconfig.json": JSON.stringify({ references: [{}] }) },
      want: ["references の path が文字列でない: {}"],
    },
    {
      name: "参照先が壊れていれば止める",
      files: {
        "tsconfig.json": JSON.stringify({ references: [{ path: "./tsconfig.app.json" }] }),
        "tsconfig.app.json": "{",
      },
      want: [expect.stringContaining("./tsconfig.app.json を JSON として読めない")],
    },
    {
      name: "参照先の include が無ければ止める",
      files: {
        "tsconfig.json": JSON.stringify({ references: [{ path: "./tsconfig.app.json" }] }),
        "tsconfig.app.json": JSON.stringify({ compilerOptions: {} }),
      },
      want: ["./tsconfig.app.json の include が空"],
    },
    {
      name: "参照先の include の打ち間違いは止める",
      files: {
        "tsconfig.json": JSON.stringify({ references: [{ path: "./tsconfig.app.json" }] }),
        "tsconfig.app.json": JSON.stringify({ include: ["src/**/*.ts", "tset/**/*.ts"] }),
        "src/a.ts": "",
      },
      want: ['./tsconfig.app.json の include が何にも当たらない: "tset/**/*.ts"'],
    },
    {
      name: "問題はまとめて出す",
      files: {
        "tsconfig.json": JSON.stringify({
          references: [{ path: "./a.json" }, { path: "./tsconfig.app.json" }],
        }),
        "tsconfig.app.json": JSON.stringify({ include: [] }),
      },
      want: ["references の先が無い: ./a.json", "./tsconfig.app.json の include が空"],
    },
  ])("$name", ({ files, want }) => {
    arrange(files);
    expect(checkTsconfig(root)).toEqual(want);
  });
});
