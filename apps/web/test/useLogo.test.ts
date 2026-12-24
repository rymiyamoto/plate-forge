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

const utf8 = (text: string) => new TextEncoder().encode(text);
const le = (text: string) => new Uint8Array(Buffer.from(text, "utf16le"));
const be = (text: string) => new Uint8Array(Buffer.from(le(text)).swap16());
const selectOverOld = async (bytes: Uint8Array<ArrayBuffer>) => {
  const picker = await withLogo("old.svg");
  await picker.select(new File([bytes], "a.svg"));
  return picker;
};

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
        "a.svg は大きすぎます（上限は 10 MiB）。埋め込んだ画像を小さくするか、編集用のデータを除いて書き出してください",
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

describe("文字コード", () => {
  const svg = "<svg><title>幅😀</title></svg>";
  const declared = `<?xml version="1.0" encoding="UTF-16"?>${svg}`;

  it.each([
    { name: "UTF-16 LE、BOM あり", bytes: le(`\uFEFF${svg}`), want: utf8(svg) },
    { name: "UTF-16 BE、BOM あり", bytes: be(`\uFEFF${svg}`), want: utf8(svg) },
    { name: "UTF-16 LE、BOM と宣言あり", bytes: le(`\uFEFF${declared}`), want: utf8(declared) },
    { name: "UTF-16 BE、BOM と宣言あり", bytes: be(`\uFEFF${declared}`), want: utf8(declared) },
    { name: "UTF-16 LE、BOM なし", bytes: le(declared), want: utf8(declared) },
    { name: "UTF-16 BE、BOM なし", bytes: be(declared), want: utf8(declared) },
    { name: "BOM の後ろが 1 文字", bytes: le("\uFEFFa"), want: utf8("a") },
    // ここから下は手を加えない
    { name: "UTF-8、BOM なし", bytes: utf8(svg), want: utf8(svg) },
    { name: "UTF-8、BOM あり", bytes: utf8(`\uFEFF${svg}`), want: utf8(`\uFEFF${svg}`) },
    { name: "UTF-8 で宣言は UTF-16", bytes: utf8(declared), want: utf8(declared) },
    { name: "< だけ", bytes: new Uint8Array([0x3c]), want: new Uint8Array([0x3c]) },
    { name: "BOM の 1 バイト目だけ", bytes: new Uint8Array([0xff]), want: new Uint8Array([0xff]) },
    { name: "< で始まらない", bytes: new Uint8Array([0, 0x20]), want: new Uint8Array([0, 0x20]) },
  ])("$name なら UTF-8 で渡す", async ({ bytes, want }) => {
    const { logo, error, reading } = await selectOverOld(bytes);
    expect(error.value).toBeUndefined();
    expect(reading.value).toBeUndefined();
    expect(logo.value).toStrictEqual({ name: "a.svg", bytes: want });
  });

  const broken =
    "a.svg の文字（UTF-16）を読めません。ファイルが壊れているか、途中で切れています。書き出し直してから選んでください";
  const empty = "a.svg は空のファイルです。書き出し直してから選んでください";

  it.each([
    { name: "LE で奇数バイト", bytes: le(`\uFEFF${svg}`).slice(0, -1), want: broken },
    { name: "BE で奇数バイト", bytes: be(`\uFEFF${svg}`).slice(0, -1), want: broken },
    { name: "BOM と 1 バイト", bytes: new Uint8Array([0xff, 0xfe, 0x3c]), want: broken },
    { name: "サロゲートの片方だけ", bytes: le("\uFEFF<\uD83D>"), want: broken },
    { name: "LE の BOM だけ", bytes: new Uint8Array([0xff, 0xfe]), want: empty },
    { name: "BE の BOM だけ", bytes: new Uint8Array([0xfe, 0xff]), want: empty },
  ])("$name なら理由を出し、前のロゴを残す", async ({ bytes, want }) => {
    const { logo, error, reading } = await selectOverOld(bytes);
    expect(error.value).toBe(want);
    expect(reading.value).toBeUndefined();
    expect(logo.value?.name).toBe("old.svg");
  });

  // UTF-8 で 3 バイトになる文字で上限をまたぐ。変換の前は 7 MiB ほどで、どれも上限に収まる
  it.each([
    { name: "上限より 1 バイト小さい", size: maxSvgBytes - 1, tooLarge: false },
    { name: "上限ちょうど", size: maxSvgBytes, tooLarge: false },
    { name: "上限を 1 バイト超える", size: maxSvgBytes + 1, tooLarge: true },
  ])("UTF-8 に直して$name なら、断るのは $tooLarge", async ({ size, tooLarge }) => {
    const rest = size - "<".length;
    const text = `<${"あ".repeat(Math.floor(rest / 3))}${"a".repeat(rest % 3)}`;
    const { logo, error } = await selectOverOld(le(text));
    expect(error.value?.startsWith("a.svg は大きすぎます") ?? false).toBe(tooLarge);
    expect(logo.value?.bytes.byteLength).toBe(tooLarge ? 1 : size);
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
