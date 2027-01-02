import { afterEach, describe, expect, it, vi } from "vitest";

import { decorated, printer, stdPrinter } from "../../scripts/ui.ts";

describe(decorated, () => {
  it.each([
    { name: "端末で NO_COLOR なし", terminal: true, noColor: undefined, want: true },
    { name: "端末で NO_COLOR が空", terminal: true, noColor: "", want: true },
    { name: "端末で NO_COLOR=1", terminal: true, noColor: "1", want: false },
    { name: "端末で NO_COLOR=0 も値があれば外す", terminal: true, noColor: "0", want: false },
    { name: "端末でない", terminal: false, noColor: undefined, want: false },
    { name: "端末でなく NO_COLOR あり", terminal: false, noColor: "1", want: false },
  ])("$name なら $want", ({ terminal, noColor, want }) => {
    expect(decorated(terminal, { NO_COLOR: noColor })).toBe(want);
  });
});

function capture(deco: boolean) {
  const out: string[] = [];
  const err: string[] = [];
  const p = printer(
    (s) => out.push(s),
    (s) => err.push(s),
    deco,
  );
  return { p, out, err };
}

describe(printer, () => {
  it.each([
    {
      name: "飾りなし",
      deco: false,
      out: ["[1/3] OK 通る\n", "[2/3] NG 落ちる\n", "[3/3] OK 空の一覧は通る\n"],
      err: ["      1 行\n", "      2 行目の前\n", "      2 行目の後\n"],
    },
    {
      name: "飾り付き",
      deco: true,
      out: [
        "[1/3] \u001B[32m✅\u001B[0m 通る\n",
        "[2/3] \u001B[31m❌\u001B[0m 落ちる\n",
        "[3/3] \u001B[32m✅\u001B[0m 空の一覧は通る\n",
      ],
      err: [
        "      \u001B[2m1 行\u001B[0m\n",
        "      \u001B[2m2 行目の前\u001B[0m\n",
        "      \u001B[2m2 行目の後\u001B[0m\n",
      ],
    },
  ])(
    "$name の手順は番号とマークを付け、理由を行ごとに字下げして標準エラーに出す",
    ({ deco, out, err }) => {
      const c = capture(deco);
      const steps = c.p.steps(3);
      expect([
        steps.report("通る", []),
        steps.report("落ちる", ["1 行", "2 行目の前\n2 行目の後"]),
        steps.report("空の一覧は通る", []),
      ]).toStrictEqual([true, false, true]);
      expect(c.out).toStrictEqual(out);
      expect(c.err).toStrictEqual(err);
    },
  );

  it.each([
    { deco: false, ok: "OK 済んだ\n", ng: "NG 止めた\n" },
    { deco: true, ok: "\u001B[32m✅\u001B[0m 済んだ\n", ng: "\u001B[31m❌\u001B[0m 止めた\n" },
  ])(
    "飾りが $deco なら、成功は標準出力に、失敗は標準エラーにマークを付けて出す",
    ({ deco, ok, ng }) => {
      const c = capture(deco);
      c.p.succeed("済んだ");
      c.p.fail("止めた");
      c.p.say("知らせ");
      expect(c.out).toStrictEqual([ok, "知らせ\n"]);
      expect(c.err).toStrictEqual([ng]);
    },
  );
});

describe(stdPrinter, () => {
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  // 端末でないストリームの isTTY は undefined
  it.each([
    { out: true, err: true, noColor: undefined, deco: true },
    { out: true, err: true, noColor: "1", deco: false },
    { out: true, err: undefined, noColor: undefined, deco: false },
    { out: undefined, err: true, noColor: undefined, deco: false },
    { out: undefined, err: undefined, noColor: undefined, deco: false },
  ])(
    "端末かが標準出力 $out・標準エラー $err、NO_COLOR が $noColor なら、飾りは $deco で書き分ける",
    ({ out, err, noColor, deco }) => {
      const wrote: string[] = [];
      const stream = (name: string, isTTY: boolean | undefined) => ({
        isTTY,
        write: (s: string) => wrote.push(`${name}: ${s}`),
      });
      vi.stubGlobal("process", { stdout: stream("out", out), stderr: stream("err", err) });
      const p = stdPrinter({ NO_COLOR: noColor });
      p.succeed("済んだ");
      p.fail("止めた");
      expect(wrote).toStrictEqual(
        deco
          ? ["out: \u001B[32m✅\u001B[0m 済んだ\n", "err: \u001B[31m❌\u001B[0m 止めた\n"]
          : ["out: OK 済んだ\n", "err: NG 止めた\n"],
      );
    },
  );
});
