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
    { name: "終わらない", code: "while :; do :; done" },
    { name: "SIGTERM を無視する", code: "trap '' TERM; while :; do :; done" },
  ])("$name なら、期限で止めて理由を投げる", ({ code }) => {
    expect(() => runChild("/bin/sh", ["-c", code], { timeout: 200 })).toThrow(
      `/bin/sh -c ${code} が 0.2 秒で終わらないので止めた`,
    );
  });

  it("起こせなければ、その理由を投げる", () => {
    expect(() => runChild("/no-such-command", [])).toThrow(/ENOENT/u);
  });
});
