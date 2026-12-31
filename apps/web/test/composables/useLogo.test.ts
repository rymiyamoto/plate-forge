import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { MockInstance } from "vitest";

import { maxFileBytes, useLogo } from "../../src/composables/useLogo";
import { fakeCanvas } from "../support/fake-canvas";
import { frame, jpegOf, pngOf } from "../support/image-bytes";
import { lines } from "../support/message-lines.ts";
import { readRepoFile } from "../support/repo-root.ts";

let logged: MockInstance<typeof console.error>;

beforeEach(() => {
  logged = vi.spyOn(console, "error").mockImplementation(() => {});
});

afterEach(() => {
  logged.mockRestore();
  vi.unstubAllGlobals();
});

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

describe("再読み込みの前のロゴ", () => {
  const bytes = new Uint8Array([1]);

  it.each([
    { name: "無い", saved: undefined, logo: undefined, error: undefined },
    {
      name: "残っている",
      saved: { name: "a.svg", bytes },
      logo: { name: "a.svg", bytes },
      error: undefined,
    },
    {
      name: "大きくて残せなかった",
      saved: { name: "a.svg", lost: "large" },
      logo: undefined,
      error:
        "a.svg を復元できませんでした\n画像のファイルサイズが大きいと、ページの再読み込み後に復元できません\nもう一度選択してください",
    },
    {
      name: "処理の途中で止まって外した",
      saved: { name: "a.svg", lost: "halted" },
      logo: undefined,
      error:
        "a.svg の処理が完了しなかったため、画像の選択を解除しました\n画像が複雑すぎるか、大きすぎる可能性があります\nもう一度選択しても解決しない場合は、別の画像を選択してください",
    },
  ] as const)("$nameなら、エラーは $error", ({ saved, logo, error }) => {
    const picker = useLogo(saved);
    expect(picker.logo.value).toStrictEqual(logo);
    expect(lines(picker.error.value)).toBe(error);
    picker.clear();
    expect(picker.logo.value).toBeUndefined();
    expect(picker.error.value).toBeUndefined();
  });
});

describe("大きさの検査", () => {
  it("上限はコアの上限と同じ", () => {
    const shifted = /maxBytes\s*=\s*(?<n>\d+) << 20\n/u.exec(
      readRepoFile("packages/core/adapter/svg/svg.go"),
    );
    expect(Number(shifted?.groups?.n) * 2 ** 20).toBe(maxFileBytes);
  });

  it.each([
    { size: 0, error: "a.svg は空のファイルです\nもう一度書き出してから選択してください" },
    { size: 1, error: undefined },
    { size: 5 * 1024 * 1024, error: undefined },
    { size: 10 * 1024 * 1024, error: undefined },
    {
      size: 10 * 1024 * 1024 + 1,
      error:
        "a.svg は大きすぎます（上限は 10 MiB）\n画像（SVG に埋め込んだ画像を含む）を縮小するか、編集用のデータを除いて書き出してください",
    },
  ])("$size バイトなら、エラーは $error", async ({ size, error }) => {
    const { select, logo, error: shown, reading } = useLogo();
    const f = fakeFile("a.svg", size);
    f.finish(7);
    await select(f.file);
    expect(lines(shown.value)).toBe(error);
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
    "a.svg の文字コード（UTF-16）を読み込めません\nファイルが破損している可能性があります\nもう一度書き出してから選択してください";
  const empty = "a.svg は空のファイルです\nもう一度書き出してから選択してください";

  it.each([
    { name: "LE で奇数バイト", bytes: le(`\uFEFF${svg}`).slice(0, -1), want: broken },
    { name: "BE で奇数バイト", bytes: be(`\uFEFF${svg}`).slice(0, -1), want: broken },
    { name: "BOM と 1 バイト", bytes: new Uint8Array([0xff, 0xfe, 0x3c]), want: broken },
    { name: "サロゲートの片方だけ", bytes: le("\uFEFF<\uD83D>"), want: broken },
    { name: "LE の BOM だけ", bytes: new Uint8Array([0xff, 0xfe]), want: empty },
    { name: "BE の BOM だけ", bytes: new Uint8Array([0xfe, 0xff]), want: empty },
  ])("$name なら理由を出し、前のロゴを残す", async ({ bytes, want }) => {
    const { logo, error, reading } = await selectOverOld(bytes);
    expect(lines(error.value)).toBe(want);
    expect(reading.value).toBeUndefined();
    expect(logo.value?.name).toBe("old.svg");
  });

  // UTF-8 で 3 バイトになる文字で上限をまたぐ。変換の前は 7 MiB ほどで、どれも上限に収まる
  it.each([
    { name: "上限より 1 バイト小さい", size: maxFileBytes - 1, tooLarge: false },
    { name: "上限ちょうど", size: maxFileBytes, tooLarge: false },
    { name: "上限を 1 バイト超える", size: maxFileBytes + 1, tooLarge: true },
  ])("UTF-8 に直して$name なら、断るのは $tooLarge", async ({ size, tooLarge }) => {
    const rest = size - "<".length;
    const text = `<${"あ".repeat(Math.floor(rest / 3))}${"a".repeat(rest % 3)}`;
    const { logo, error } = await selectOverOld(le(text));
    expect(error.value?.title.startsWith("a.svg は大きすぎます") ?? false).toBe(tooLarge);
    expect(logo.value?.bytes.byteLength).toBe(tooLarge ? 1 : size);
  });
});

const jpeg = jpegOf(frame(300, 200));
const decoded = (calls: unknown[][]) => calls.filter(([name]) => name === "decode");

const tooLarge = (size: string) =>
  `a.svg の画像は大きすぎます（${size} ピクセル）\n上限は 8192 × 8192 ピクセル相当です\n縮小してから選択してください`;

describe("画像", () => {
  const converted = new Uint8Array([5, 6]);

  it.each([
    { name: "小さい PNG", bytes: pngOf(300, 200), type: undefined },
    { name: "画素数が上限の PNG", bytes: pngOf(4096, 1024), type: undefined },
    { name: "寸法が切れた PNG", bytes: pngOf(4096, 4096).slice(0, 23), type: undefined },
    { name: "画素数が上限を超える PNG", bytes: pngOf(4096, 1025), type: "image/png" },
    { name: "先頭が IHDR でない PNG", bytes: pngOf(4096, 4096, "CgBI"), type: undefined },
    { name: "幅が 0 の PNG", bytes: pngOf(0, 4096), type: undefined },
    { name: "展開の上限ちょうどの PNG", bytes: pngOf(8192, 8192), type: "image/png" },
    { name: "JPEG", bytes: jpeg, type: "image/jpeg" },
    { name: "展開の上限ちょうどの JPEG", bytes: jpegOf(frame(8192, 8192)), type: "image/jpeg" },
    { name: "progressive の JPEG", bytes: jpegOf(frame(300, 200, 0xc2)), type: "image/jpeg" },
    { name: "細長い JPEG", bytes: jpegOf(frame(65_535, 1)), type: "image/jpeg" },
  ])("$name を変換するなら $type として読む", async ({ bytes, type }) => {
    const calls = fakeCanvas({ width: 30, height: 20, png: converted });
    // 名前の拡張子は見ない
    const { logo, error, reading } = await selectOverOld(bytes);
    expect(error.value).toBeUndefined();
    expect(reading.value).toBeUndefined();
    expect(logo.value).toStrictEqual({ name: "a.svg", bytes: type ? converted : bytes });
    expect(decoded(calls).map(([, got, data]) => [got, data])).toStrictEqual(
      type ? [[type, [...bytes]]] : [],
    );
  });

  const noSize =
    "a.svg の画像を読み込めませんでした\nファイルが破損しているか、画像が大きすぎます\nもう一度書き出すか、縮小してから選択してください";

  it.each([
    {
      name: "上限を 1 画素超える PNG",
      bytes: pngOf(67_108_865, 1),
      want: tooLarge("67108865 × 1"),
    },
    { name: "数億画素の PNG", bytes: pngOf(30_000, 20_000), want: tooLarge("30000 × 20000") },
    { name: "上限を超える JPEG", bytes: jpegOf(frame(8193, 8192)), want: tooLarge("8193 × 8192") },
    {
      name: "一辺が最大の JPEG",
      bytes: jpegOf(frame(65_535, 65_535)),
      want: tooLarge("65535 × 65535"),
    },
    { name: "SOF のない JPEG", bytes: jpegOf(), want: noSize },
    { name: "高さが 0 の JPEG", bytes: jpegOf(frame(300, 0)), want: noSize },
  ])("$name は展開せずに断り、前のロゴを残す", async ({ bytes, want }) => {
    const calls = fakeCanvas({ width: 30, height: 20 });
    const { logo, error, reading } = await selectOverOld(bytes);
    expect(lines(error.value)).toBe(want);
    // 画面に出さなかった理由だけを残す
    expect(logged.mock.calls).toStrictEqual(
      want === noSize ? [["画像を読み込めませんでした:", "寸法を読めません"]] : [],
    );
    expect(reading.value).toBeUndefined();
    expect(logo.value?.name).toBe("old.svg");
    expect(calls).toStrictEqual([]);
  });

  it("変換した PNG は、ファイルの上限を超えても渡す", async () => {
    const png = new Uint8Array(maxFileBytes + 1);
    fakeCanvas({ width: 30, height: 20, png });
    const { logo, error } = await selectOverOld(jpeg);
    expect(error.value).toBeUndefined();
    expect(logo.value?.bytes.byteLength).toBe(png.byteLength);
  });

  it("変換できなければ知らせ、理由はコンソールに残し、前のロゴを残す", async () => {
    fakeCanvas({ width: 30, height: 20, fail: "decode" });
    const { logo, error, reading } = await selectOverOld(jpeg);
    expect(logged.mock.calls.map(([what, cause]) => [what, String(cause)])).toStrictEqual([
      ["画像を読み込めませんでした:", "InvalidStateError: 壊れている"],
    ]);
    expect(lines(error.value)).toBe(
      "a.svg の画像を読み込めませんでした\nファイルが破損しているか、画像が大きすぎます\nもう一度書き出すか、縮小してから選択してください",
    );
    expect(reading.value).toBeUndefined();
    expect(logo.value?.name).toBe("old.svg");
  });

  it("読めない形式なら対応する形式を示し、前のロゴを残す", async () => {
    const { logo, error, reading } = await selectOverOld(utf8("GIF89a"));
    expect(lines(error.value)).toBe(
      "a.svg は対応していない形式です\nSVG・PNG・JPG のいずれかのファイルを選択してください",
    );
    expect(reading.value).toBeUndefined();
    expect(logo.value?.name).toBe("old.svg");
  });
});

// 画像を読み終えるところで待たせる
async function converting() {
  const { promise, resolve, reject } = Promise.withResolvers<unknown>();
  const started = Promise.withResolvers<true>();
  fakeCanvas({ width: 30, height: 20 });
  vi.stubGlobal("createImageBitmap", () => {
    started.resolve(true);
    return promise;
  });
  const picker = await withLogo("old.svg");
  const done = picker.select(new File([jpeg], "photo.jpg"));
  await started.promise;
  return {
    ...picker,
    done,
    finish: () => resolve({ width: 30, height: 20, close: () => {} }),
    fail: () => reject(new Error("x")),
  };
}

describe("変換中の追い越し", () => {
  it("変換しているあいだも、読んでいる名前を出し、前のロゴを使い続ける", async () => {
    const { reading, logo, done, finish } = await converting();
    expect(reading.value).toBe("photo.jpg");
    expect(logo.value?.name).toBe("old.svg");
    finish();
    await done;
    expect(reading.value).toBeUndefined();
    expect(logo.value?.name).toBe("photo.jpg");
  });

  it.each(["finish", "fail"] as const)(
    "後のファイルを読んでいるあいだに変換が終わっても（%s）、後のファイルを待つ",
    async (settle) => {
      const c = await converting();
      const next = fakeFile("next.svg");
      const nextDone = c.select(next.file);
      c[settle]();
      await c.done;
      expect(c.reading.value).toBe("next.svg");
      expect(c.error.value).toBeUndefined();
      expect(c.logo.value?.name).toBe("old.svg");
      next.finish();
      await nextDone;
      expect(c.logo.value?.name).toBe("next.svg");
    },
  );

  it.each(["finish", "fail"] as const)(
    "変換しているあいだに外したら、終わっても（%s）ロゴは付かない",
    async (settle) => {
      const { clear, done, logo, error, reading, ...c } = await converting();
      clear();
      c[settle]();
      await done;
      expect(logo.value).toBeUndefined();
      expect(error.value).toBeUndefined();
      expect(reading.value).toBeUndefined();
    },
  );

  it("読んでいるあいだに追い越されたら、変換を始めない", async () => {
    const calls = fakeCanvas({ width: 30, height: 20 });
    const { select, clear, logo } = useLogo();
    const f = fakeFile("photo.jpg");
    const done = select({
      ...f.file,
      arrayBuffer: async () => {
        await f.file.arrayBuffer();
        return jpeg.buffer;
      },
    });
    clear();
    f.finish();
    await done;
    expect(decoded(calls)).toStrictEqual([]);
    expect(logo.value).toBeUndefined();
  });
});

describe("読み込み", () => {
  it.each([{ size: 0 }, { size: maxFileBytes + 1 }])(
    "$size バイトのファイルを断っても、前のロゴを残す",
    async ({ size }) => {
      const { select, logo, error } = await withLogo("old.svg");
      const before = logo.value;
      await select(fakeFile("new.svg", size).file);
      expect(lines(error.value)).toContain("new.svg");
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

  it("読めなければ知らせ、理由はコンソールに残し、前のロゴを残し、次に読めたら消す", async () => {
    const { select, logo, reading, error } = await withLogo("old.svg");
    const gone = fakeFile("gone.svg");
    const cause = new DOMException("見つかりません", "NotFoundError");
    gone.fail(cause);
    await select(gone.file);
    expect(lines(error.value)).toBe(
      "gone.svg を読み込めませんでした\nファイルが移動・削除されていないか確認して、もう一度選択してください",
    );
    // ファイル名は残さない
    expect(logged.mock.calls).toStrictEqual([["ファイルを読み込めませんでした:", cause]]);
    expect(reading.value).toBeUndefined();
    expect(logo.value?.name).toBe("old.svg");

    const ok = fakeFile("ok.svg");
    ok.finish();
    await select(ok.file);
    expect(error.value).toBeUndefined();
    expect(logo.value?.name).toBe("ok.svg");
  });

  it("閉じるとエラーだけが消えて前のロゴを残し、次に読めなければまた出す", async () => {
    const { select, dismiss, logo, error } = await withLogo("old.svg");
    const before = logo.value;
    await select(fakeFile("empty.svg", 0).file);
    expect(error.value).toBeDefined();
    dismiss();
    expect(error.value).toBeUndefined();
    expect(before?.name).toBe("old.svg");
    expect(logo.value).toBe(before);
    await select(fakeFile("empty.svg", 0).file);
    expect(lines(error.value)).toContain("empty.svg");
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
    await select(fakeFile("big.svg", maxFileBytes + 1).file);
    expect(reading.value).toBeUndefined();
    f.finish();
    await done;
    expect(logo.value).toBeUndefined();
    expect(lines(error.value)).toContain("big.svg は大きすぎます");
  });
});
