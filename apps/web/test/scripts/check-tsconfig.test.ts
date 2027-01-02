import { mkdirSync, mkdtempSync, rmSync, writeFileSync } from "node:fs";
import { tmpdir } from "node:os";
import path from "node:path";
import { fileURLToPath } from "node:url";

import { afterEach, describe, expect, it, vi } from "vitest";

import { checkTsconfig } from "../../scripts/check-tsconfig.ts";

const tsc = fileURLToPath(new URL("../../node_modules/.bin/tsc", import.meta.url));
let root: string;

afterEach(() => {
  vi.useRealTimers();
  rmSync(root, { recursive: true, force: true });
});

// キーはルートからの相対パス、値は中身
function arrange(files: Record<string, string>) {
  root = mkdtempSync(path.join(tmpdir(), "check-tsconfig-"));
  for (const [name, body] of Object.entries(files)) {
    mkdirSync(path.dirname(path.join(root, name)), { recursive: true });
    writeFileSync(path.join(root, name), body);
  }
}

const top = (...paths: unknown[]) =>
  JSON.stringify({ files: [], references: paths.map((p) => ({ path: p })) });
const app = (cfg: object): Record<string, string> => ({
  "tsconfig.json": top("./tsconfig.app.json"),
  "tsconfig.app.json": JSON.stringify(cfg),
  "src/a.ts": "export {};",
  "src/b.vue": "",
});
// 入力が無ければ tsc が TS18003 で落ちる
const noInputs = expect.stringMatching(/^\.\/tsconfig\.app\.json を読めない: .*TS18003/u);

describe(checkTsconfig, () => {
  it.each<{ name: string; files: Record<string, string>; want: unknown[] }>([
    {
      name: "参照先がそろっていれば通す",
      files: app({ include: ["src/**/*.ts", "src/**/*.vue"] }),
      want: [],
    },
    {
      name: "コメントと末尾のカンマがあっても通す",
      files: {
        ...app({ include: ["src/**/*.ts"] }),
        "tsconfig.json": '{\n  // x\n  "references": [{ "path": "./tsconfig.app.json" },],\n}',
      },
      want: [],
    },
    {
      name: "ディレクトリの参照はその中の tsconfig.json を読む",
      files: {
        "tsconfig.json": top("./sub"),
        "sub/tsconfig.json": JSON.stringify({ include: ["src"] }),
        "sub/src/a.ts": "export {};",
      },
      want: [],
    },
    {
      name: "include を extends から引き継いでも読む",
      files: {
        ...app({ extends: "./tsconfig.base.json" }),
        "tsconfig.base.json": JSON.stringify({ include: ["src/**/*.ts"] }),
      },
      want: [],
    },
    {
      name: "tsconfig.json が壊れていれば止める",
      files: { "tsconfig.json": "{" },
      want: [expect.stringContaining("tsconfig.json を読めない")],
    },
    {
      name: "tsconfig.json が配列なら止める",
      files: { "tsconfig.json": "[]" },
      want: [expect.stringMatching(/^tsconfig\.json を読めない: .*TS5092/u)],
    },
    {
      name: "references が無ければ止める",
      files: { ...app({}), "tsconfig.json": JSON.stringify({ include: ["src/**/*.ts"] }) },
      want: ["tsconfig.json に references が無い"],
    },
    {
      name: "references が空なら止める（files も空なので tsc が TS18002 で落ちる）",
      files: { "tsconfig.json": top() },
      want: [expect.stringMatching(/^tsconfig\.json を読めない: .*TS18002/u)],
    },
    {
      name: "参照の打ち間違いは止める",
      files: { ...app({ include: ["src/**/*.ts"] }), "tsconfig.json": top("./tsconfig.tset.json") },
      want: [expect.stringContaining("./tsconfig.tset.json")],
    },
    {
      name: "tsconfig.json の無いディレクトリの参照は止める",
      files: { "tsconfig.json": top("./sub"), "sub/a.ts": "export {};" },
      want: [expect.stringContaining("./sub")],
    },
    {
      name: "path が文字列でない参照は tsc の文で止める",
      files: {
        ...app({}),
        "tsconfig.json": JSON.stringify({ include: ["src/**/*.ts"], references: [{}] }),
      },
      want: [expect.stringMatching(/^tsconfig\.json を読めない: .*TS5024/u)],
    },
    {
      name: "null だけの参照は tsc が読み飛ばすので references が無いとして止める",
      files: {
        ...app({}),
        "tsconfig.json": JSON.stringify({ include: ["src/**/*.ts"], references: [null] }),
      },
      want: ["tsconfig.json に references が無い"],
    },
    {
      name: "参照先が壊れていれば止める",
      files: { ...app({}), "tsconfig.app.json": "{" },
      want: [expect.stringContaining("./tsconfig.app.json")],
    },
    {
      name: "参照先の include が何にも当たらなければ止める",
      files: app({ include: ["tset/**/*.ts"] }),
      want: [noInputs],
    },
    {
      name: "include の 1 つだけの打ち間違いも止める",
      files: app({ include: ["src/**/*.ts", "tset/**/*.ts"] }),
      want: ['./tsconfig.app.json の include が何にも当たらない: "tset/**/*.ts"'],
    },
    {
      name: "exclude で全部外れたら止める",
      files: app({ include: ["src/**/*.ts"], exclude: ["src/**"] }),
      want: [noInputs],
    },
    {
      name: "tsc が展開しない {a,b} の書き方は止める",
      files: app({ include: ["{src,lib}/**/*.ts"] }),
      want: [noInputs],
    },
    {
      name: ".vue だけに当たる include は止める（tsc が集めない）",
      files: app({ include: ["src/**/*.vue"] }),
      want: [noInputs],
    },
    {
      name: "ts でないファイルだけに当たる include は止める",
      files: { ...app({ include: ["src/**/*.js"] }), "src/c.js": "" },
      want: [noInputs],
    },
    {
      name: ".vue の include の打ち間違いはディスク上のファイルに当てて止める",
      files: app({ include: ["src/**/*.ts", "scr/**/*.vue"] }),
      want: ['./tsconfig.app.json の include が何にも当たらない: "scr/**/*.vue"'],
    },
    {
      name: "exclude で全部外れる .vue の include は止める",
      files: app({ include: ["src/**/*.ts", "src/**/*.vue"], exclude: ["src/**/*.vue"] }),
      want: ['./tsconfig.app.json の include が何にも当たらない: "src/**/*.vue"'],
    },
    {
      name: "exclude にディレクトリで書いても .vue を外す",
      files: {
        ...app({ include: ["src/**/*.ts", "lib/**/*.vue"], exclude: ["lib"] }),
        "lib/c.vue": "",
      },
      want: ['./tsconfig.app.json の include が何にも当たらない: "lib/**/*.vue"'],
    },
    {
      name: "node_modules の中だけに当たる .vue の include は止める",
      files: {
        ...app({ include: ["src/**/*.ts", "node_modules/x/*.vue"] }),
        "node_modules/x/a.vue": "",
      },
      want: ['./tsconfig.app.json の include が何にも当たらない: "node_modules/x/*.vue"'],
    },
    {
      name: "allowJs で js だけに当たる include は止める",
      files: {
        ...app({ compilerOptions: { allowJs: true, noEmit: true }, include: ["src/**/*.js"] }),
        "src/c.js": "",
      },
      want: ["./tsconfig.app.json に検査する ts のファイルが無い"],
    },
    {
      name: "node_modules の中だけに当たる include は止める",
      files: {
        ...app({ include: ["node_modules/x/*.ts"] }),
        "node_modules/x/a.ts": "export {};",
      },
      want: ["./tsconfig.app.json に検査する ts のファイルが無い"],
    },
    {
      name: "include に文字列でないものがあれば止める",
      files: app({ include: ["src/**/*.ts", 1] }),
      want: [expect.stringMatching(/^\.\/tsconfig\.app\.json を読めない: .*TS5024/u)],
    },
    ...[
      { name: "./ で始まる", include: "./src/*.ts", file: "src/a.ts" },
      { name: "名前が . で終わるディレクトリの", include: "src./*.ts", file: "src./a.ts" },
      { name: "ファイルを名指しした", include: "src/a.ts", file: "src/a.ts" },
      { name: "ディレクトリの", include: "src", file: "src/sub/a.ts" },
      { name: "/ で終わる", include: "pkg/src/", file: "pkg/src/a.ts" },
      { name: "途中の名前に . があるディレクトリの", include: "v1.x/src", file: "v1.x/src/a.ts" },
      { name: ".tsx の", include: "src/*.tsx", file: "src/a.tsx" },
      { name: ".mts の", include: "src/*.mts", file: "src/a.mts" },
      { name: ".cts の", include: "src/*.cts", file: "src/a.cts" },
    ].map(({ name, include, file }) => ({
      name: `${name} include が当たれば通す（${include}）`,
      files: {
        "tsconfig.json": top("./tsconfig.app.json"),
        "tsconfig.app.json": JSON.stringify({ include: [include] }),
        [file]: "export {};",
      },
      want: [],
    })),
    {
      name: "include ごとに別のファイルに当たれば通す",
      files: { ...app({ include: ["src/**/*.ts", "lib/**/*.ts"] }), "lib/c.ts": "export {};" },
      want: [],
    },
    {
      name: "include が無く files で名指ししていれば通す",
      files: app({ files: ["src/a.ts"] }),
      want: [],
    },
    {
      name: ".vue の include は設定のあるディレクトリから探す",
      files: { ...app({ include: ["src/**/*.ts", "only-here/*.vue"] }), "only-here/c.vue": "" },
      want: [],
    },
    {
      name: "ts の無いディレクトリの include は止める",
      files: { ...app({ include: ["src/**/*.ts", "assets"] }), "assets/a.png": "" },
      want: ['./tsconfig.app.json の include が何にも当たらない: "assets"'],
    },
    {
      name: "allowJs で .ts.js だけに当たる include は止める",
      files: {
        ...app({ compilerOptions: { allowJs: true, noEmit: true }, include: ["src/*.js"] }),
        "src/c.ts.js": "",
      },
      want: ["./tsconfig.app.json に検査する ts のファイルが無い"],
    },
    {
      name: "問題はまとめて出す",
      files: {
        ...app({ include: ["src/**/*.ts"], exclude: ["src/**"] }),
        "tsconfig.json": top("./a.json", "./tsconfig.app.json"),
      },
      want: ["references の先が無い: ./a.json", noInputs],
    },
  ])(
    "$name",
    ({ files, want }) => {
      arrange(files);
      expect(checkTsconfig(root, tsc)).toStrictEqual(want);
    },
    // 1 行で tsc を 3 回まで実行するので、既定の 5 秒では足りないことがある
    30_000,
  );

  it("tsc が時間内に終わらなければ理由を出して止める", () => {
    arrange(app({ include: ["src/**/*.ts"] }));
    const slow = path.join(root, "slow-tsc");
    writeFileSync(slow, "#!/bin/sh\nsleep 5\n", { mode: 0o755 });
    expect(checkTsconfig(root, slow, 100)).toStrictEqual([
      "tsconfig.json を読めない: tsc が全体の期限（0.1 秒）までに終わらなかった",
    ]);
  });

  // 0 は spawnSync では期限なしの意味になるので、ちょうど 0 も実行せずに止める
  it.each([-1, 0])("残りの時間が %d ミリ秒なら tsc を実行せずに止める", (budgetMs) => {
    vi.useFakeTimers({ toFake: ["Date"] });
    arrange(app({ include: ["src/**/*.ts"] }));
    expect(checkTsconfig(root, tsc, budgetMs)).toStrictEqual([
      `tsconfig.json を読めない: tsc が全体の期限（${budgetMs / 1000} 秒）までに終わらなかった`,
    ]);
  });

  it("tsc を起動できなければ理由を出して止める", () => {
    arrange(app({ include: ["src/**/*.ts"] }));
    expect(checkTsconfig(root, path.join(root, "no-tsc"))).toStrictEqual([
      expect.stringMatching(/^tsconfig\.json を読めない: .*ENOENT/u),
    ]);
  });

  it("tsc が空行の後に理由を書いても、理由の最初の行を出す", () => {
    arrange(app({ include: ["src/**/*.ts"] }));
    const noisy = path.join(root, "noisy-tsc");
    writeFileSync(noisy, "#!/bin/sh\nprintf '\\n\\nerror TS1\\nerror TS2\\n'\nexit 1\n", {
      mode: 0o755,
    });
    expect(checkTsconfig(root, noisy)).toStrictEqual(["tsconfig.json を読めない: error TS1"]);
  });

  it("設定は読めてもファイルを集められなければ tsc の文で止める", () => {
    arrange(app({ include: ["src/**/*.ts"] }));
    // --showConfig は本物に任せ、--listFilesOnly だけ落とす
    const flaky = path.join(root, "flaky-tsc");
    writeFileSync(
      flaky,
      `#!/bin/sh\ncase " $* " in *" --listFilesOnly "*) echo "error TS9999: 集められない"; exit 1;; esac\nexec "${tsc}" "$@"\n`,
      { mode: 0o755 },
    );
    expect(checkTsconfig(root, flaky)).toStrictEqual([
      "./tsconfig.app.json の検査する ts のファイルを集められない: error TS9999: 集められない",
    ]);
  });
});
