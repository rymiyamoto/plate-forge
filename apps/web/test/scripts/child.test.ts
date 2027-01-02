import { describe, expect, it } from "vitest";

import { runChild } from "./child.ts";

describe(runChild, () => {
  it.each([
    { name: "0 で終わる", code: "echo out; echo err >&2", status: 0 },
    { name: "0 でない終了コードで終わる", code: "echo out; echo err >&2; exit 3", status: 3 },
  ])("$name なら、終了コードと出力を返す", ({ code, status }) => {
    expect(runChild("/bin/sh", ["-c", code])).toMatchObject({
      status,
      stdout: "out\n",
      stderr: "err\n",
    });
  });

  it.each([
    { name: "何も書かない", before: ":", said: "" },
    { name: "SIGTERM を無視した", before: "trap '' TERM", said: "" },
    { name: "標準出力にだけ書いた", before: "echo out", said: "" },
    { name: "標準エラーに空行だけを書いた", before: "echo >&2", said: "" },
    { name: "標準エラーに書いた", before: "echo a >&2; echo b >&2", said: ": a\nb" },
    {
      name: "標準エラーに 1000 文字を書いた",
      before: "printf 'x%0999d' 0 >&2",
      said: `: x${"0".repeat(999)}`,
    },
    {
      name: "標準エラーに 1001 文字を書いた",
      before: "printf 'x%01000d' 0 >&2",
      said: `: ${"0".repeat(1000)}`,
    },
  ])("$name まま固まったら、期限で止めて理由を投げる", ({ before, said }) => {
    const code = `${before}; while :; do :; done`;
    expect(() => runChild("/bin/sh", ["-c", code], { timeout: 500 })).toThrow(
      new Error(`/bin/sh -c ${code} が 0.5 秒で終わらないので止めた${said}`),
    );
  });

  it("起動できなければ、その理由を投げる", () => {
    expect(() => runChild("/no-such-command", [])).toThrow(/ENOENT/u);
  });
});
