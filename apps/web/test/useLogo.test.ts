import { describe, expect, it } from "vitest";

import { maxSvgBytes, useLogo } from "../src/composables/useLogo";
import { readRepoFile } from "./repo-root.ts";

// 読み終わりをテストが決める。大きさだけを偽れるので、大きなファイルを作らずに済む
function fakeFile(name: string, size = 1) {
  const { promise, resolve, reject } = Promise.withResolvers<ArrayBuffer>();
  let reads = 0;
  const file = {
    name,
    size,
    arrayBuffer: () => {
      reads++;
      return promise;
    },
  } as File;
  return {
    file,
    reads: () => reads,
    finish: (byte = 0) => resolve(new Uint8Array([byte]).buffer),
    fail: (error: unknown) => reject(error),
  };
}

async function withLogo(name: string) {
  const picker = useLogo();
  const f = fakeFile(name);
  f.finish(9);
  await picker.select(f.file);
  return picker;
}

describe("大きさの検査", () => {
  it("上限はコアの上限と同じ", () => {
    const shifted = /maxBytes\s*=\s*(?<n>\d+) << 20\n/u.exec(
      readRepoFile("packages/core/adapter/svg/svg.go"),
    );
    expect(Number(shifted?.groups?.n) * 2 ** 20).toBe(maxSvgBytes);
  });

  it.each([
    { size: 0, error: "a.svg は空のファイルです。書き出し直してから選んでください" },
    { size: 1, error: undefined },
    { size: 5 * 1024 * 1024, error: undefined },
    { size: 10 * 1024 * 1024, error: undefined },
    {
      size: 10 * 1024 * 1024 + 1,
      error:
        "a.svg は大きすぎます（上限は 10 MiB）。埋め込んだ画像や編集用のデータを除いて書き出してください",
    },
  ])("$size バイトなら、エラーは $error", async ({ size, error }) => {
    const { select, logo, error: shown, reading } = useLogo();
    const f = fakeFile("a.svg", size);
    f.finish(7);
    await select(f.file);
    expect(shown.value).toBe(error);
    expect(reading.value).toBeUndefined();
    // 断るファイルは読まない
    expect(f.reads()).toBe(error ? 0 : 1);
    expect(logo.value).toStrictEqual(
      error ? undefined : { name: "a.svg", bytes: new Uint8Array([7]) },
    );
  });
});

describe("読み込み", () => {
  it.each([{ size: 0 }, { size: maxSvgBytes + 1 }])(
    "$size バイトのファイルを断っても、前のロゴを残す",
    async ({ size }) => {
      const { select, logo, error } = await withLogo("old.svg");
      const before = logo.value;
      await select(fakeFile("new.svg", size).file);
      expect(error.value).toContain("new.svg");
      expect(before?.name).toBe("old.svg");
      expect(logo.value).toBe(before);
    },
  );

  it("読んでいるあいだは名前を出し、前のロゴを使い続ける", async () => {
    const { select, logo, reading } = await withLogo("old.svg");
    const f = fakeFile("new.svg");
    const done = select(f.file);
    expect(reading.value).toBe("new.svg");
    expect(logo.value?.name).toBe("old.svg");
    f.finish();
    await done;
    expect(reading.value).toBeUndefined();
    expect(logo.value?.name).toBe("new.svg");
  });

  it("読めなければ理由を出して前のロゴを残し、次に読めたら消す", async () => {
    const { select, logo, reading, error } = await withLogo("old.svg");
    const gone = fakeFile("gone.svg");
    gone.fail(new DOMException("見つかりません", "NotFoundError"));
    await select(gone.file);
    expect(error.value).toBe(
      "gone.svg を読み込めませんでした。移動や削除をしていないかを確かめて、選び直してください（NotFoundError: 見つかりません）",
    );
    expect(reading.value).toBeUndefined();
    expect(logo.value?.name).toBe("old.svg");

    const ok = fakeFile("ok.svg");
    ok.finish();
    await select(ok.file);
    expect(error.value).toBeUndefined();
    expect(logo.value?.name).toBe("ok.svg");
  });

  it("外すとロゴもエラーも消える", async () => {
    const { select, clear, logo, error } = await withLogo("old.svg");
    await select(fakeFile("empty.svg", 0).file);
    expect(error.value).toBeDefined();
    clear();
    expect(logo.value).toBeUndefined();
    expect(error.value).toBeUndefined();
  });
});

describe("追い越し", () => {
  const ways = [
    { how: "読み終わって", settle: (f: ReturnType<typeof fakeFile>) => f.finish(1) },
    { how: "失敗して", settle: (f: ReturnType<typeof fakeFile>) => f.fail(new Error("x")) },
  ];

  it.each(ways)("先のファイルが後から$how も、後のファイルのまま", async ({ settle }) => {
    const { select, logo, error, reading } = useLogo();
    const slow = fakeFile("slow.svg");
    const fast = fakeFile("fast.svg");
    const slowDone = select(slow.file);
    const fastDone = select(fast.file);
    fast.finish(2);
    await fastDone;
    settle(slow);
    await slowDone;
    expect(logo.value).toStrictEqual({ name: "fast.svg", bytes: new Uint8Array([2]) });
    expect(error.value).toBeUndefined();
    expect(reading.value).toBeUndefined();
  });

  it.each(ways)("先のファイルが先に$how も、後のファイルを読んでいる表示のまま", async (c) => {
    const { select, logo, error, reading } = useLogo();
    const first = fakeFile("first.svg");
    const second = fakeFile("second.svg");
    const firstDone = select(first.file);
    const secondDone = select(second.file);
    c.settle(first);
    await firstDone;
    expect(logo.value).toBeUndefined();
    expect(error.value).toBeUndefined();
    expect(reading.value).toBe("second.svg");
    second.finish();
    await secondDone;
    expect(logo.value?.name).toBe("second.svg");
  });

  it.each(ways)("読んでいるあいだに外したら、後から$how もロゴは付かない", async ({ settle }) => {
    const { select, clear, logo, error, reading } = useLogo();
    const f = fakeFile("a.svg");
    const done = select(f.file);
    clear();
    expect(reading.value).toBeUndefined();
    settle(f);
    await done;
    expect(logo.value).toBeUndefined();
    expect(error.value).toBeUndefined();
  });

  it("読んでいるあいだに大きすぎるファイルを選んだら、先のファイルも付けずに理由を出す", async () => {
    const { select, logo, error, reading } = useLogo();
    const f = fakeFile("a.svg");
    const done = select(f.file);
    await select(fakeFile("big.svg", maxSvgBytes + 1).file);
    expect(reading.value).toBeUndefined();
    f.finish();
    await done;
    expect(logo.value).toBeUndefined();
    expect(error.value).toContain("big.svg は大きすぎます");
  });
});
