import { flushPromises } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, test, vi } from "vitest";
import type { MockInstance } from "vitest";
import { effectScope, nextTick, ref } from "vue";
import type { EffectScope } from "vue";

import { useFont } from "../../src/composables/useFont";
import { fetchFont } from "../../src/files/fontFile";
import { fonts } from "../../src/model/font";
import type { FontId } from "../../src/model/font";
import { lines } from "../support/message-lines.ts";

vi.mock(import("../../src/files/fontFile"), () => ({ fetchFont: vi.fn<typeof fetchFont>() }));

const fetched = vi.mocked(fetchFont);
let replies: PromiseWithResolvers<Uint8Array>[];
let scope: EffectScope;
let logged: MockInstance<typeof console.error>;

beforeEach(() => {
  logged = vi.spyOn(console, "error").mockImplementation(() => {});
  replies = [];
  fetched.mockReset().mockImplementation(() => {
    const pending = Promise.withResolvers<Uint8Array>();
    replies.push(pending);
    return pending.promise;
  });
});

afterEach(() => {
  scope.stop();
  logged.mockRestore();
});

function setup(first?: FontId) {
  scope = effectScope();
  const wanted = ref(first);
  const loader = scope.run(() => useFont(() => wanted.value));
  if (!loader) {
    throw new Error("useFont の戻り値が無い");
  }
  const state = () => [loader.font.value, loader.loading.value, lines(loader.error.value)];
  const choose = async (id?: FontId) => {
    wanted.value = id;
    await nextTick();
  };
  return { loader, state, choose };
}

async function reply(i: number, result: Uint8Array | Error) {
  if (result instanceof Error) {
    replies[i]?.reject(result);
  } else {
    replies[i]?.resolve(result);
  }
  await flushPromises();
}

const calls = () => fetched.mock.calls.map(([font, cache]) => [font, cache]);
const causes = () => logged.mock.calls.map(([, cause]) => cause as unknown);
const failure = (label: string) =>
  [
    `${label} を読み込めませんでした`,
    "読み込みが完了するまで、文字は表示されず、保存もできません",
    "通信を確認して再試行してください",
    "解決しない場合は、ページを再読み込みするか、別のフォントを選択してください",
    "文字を削除すると、文字なしで保存できます",
  ].join("\n");
const { mplusRounded1c: mplus, zenMaruGothic: zen } = fonts;
const [a, b] = [new Uint8Array([1]), new Uint8Array([2])];
const idle = [undefined, false, undefined];
const waiting = [undefined, true, undefined];

describe("読み込み", () => {
  it("要るようになるまで取りに行かず、要らなくなっても、読んだものは使い回す", async () => {
    const { loader, state, choose } = setup();
    expect(state()).toStrictEqual(idle);
    loader.retry();
    expect(calls()).toStrictEqual([]);
    await choose("mplusRounded1c");
    expect(calls()).toStrictEqual([[mplus, "default"]]);
    expect(state()).toStrictEqual(waiting);
    await reply(0, a);
    expect(state()).toStrictEqual([a, false, undefined]);
    expect(loader.font.value).toBe(a);

    await choose();
    expect(state()).toStrictEqual(idle);
    await choose("mplusRounded1c");
    expect(loader.font.value).toBe(a);
    loader.retry();
    expect(calls()).toHaveLength(1);
  });

  it("読んでいるあいだに要らなくなって戻っても、もう一度は取りに行かない", async () => {
    const { loader, state, choose } = setup("mplusRounded1c");
    await choose();
    expect(state()).toStrictEqual(idle);
    await choose("mplusRounded1c");
    expect(state()).toStrictEqual(waiting);
    loader.retry();
    expect(calls()).toHaveLength(1);
  });

  it.each([
    { name: "成功", late: a, back: [a, false, undefined] },
    {
      name: "失敗",
      late: new Error("offline"),
      back: [undefined, false, failure("M PLUS Rounded 1c")],
    },
  ])("先に選んだフォントの$nameが後から届いても、今の選択に混ぜない", async ({ late, back }) => {
    const { state, choose } = setup("mplusRounded1c");
    await choose("zenMaruGothic");
    expect(calls()).toStrictEqual([
      [mplus, "default"],
      [zen, "default"],
    ]);
    await reply(1, b);
    expect(state()).toStrictEqual([b, false, undefined]);
    await reply(0, late);
    expect(state()).toStrictEqual([b, false, undefined]);
    // 取り直すのは画面の更新のとき
    const chosen = choose("mplusRounded1c");
    expect(state()).toStrictEqual(back);
    await chosen;
  });
});

describe("失敗", () => {
  it("理由はコンソールに残し、再試行ではキャッシュを読まない", async () => {
    const { loader, state } = setup("zenMaruGothic");
    await reply(0, new TypeError("Failed to fetch"));
    expect(state()).toStrictEqual([undefined, false, failure("Zen Maru Gothic")]);
    loader.retry();
    expect(state()).toStrictEqual(waiting);
    // oxlint-disable-next-line eslint/prefer-promise-reject-errors -- Error でない失敗の扱いを確かめる
    replies[1]?.reject("offline");
    await flushPromises();
    expect(state()[2]).toBe(failure("Zen Maru Gothic"));
    expect(causes()).toStrictEqual([new TypeError("Failed to fetch"), "offline"]);
    loader.retry();
    await reply(2, b);
    expect(state()).toStrictEqual([b, false, undefined]);
    expect(calls()).toStrictEqual([
      [zen, "default"],
      [zen, "reload"],
      [zen, "reload"],
    ]);
  });

  it.each([{ via: undefined }, { via: "notoSansJp" as const }])(
    "$via に変えてから選び直すと、取り直す",
    async ({ via }) => {
      const { state, choose } = setup("mplusRounded1c");
      await reply(0, new Error("HTTP 404"));
      await choose(via);
      expect(state()[2]).toBeUndefined();
      await choose("mplusRounded1c");
      expect(state()).toStrictEqual(waiting);
      expect(calls().at(-1)).toStrictEqual([mplus, "reload"]);
    },
  );

  it("止めたときは、投げられたものでなく止めた理由を残す", async () => {
    const { state } = setup("mplusRounded1c");
    fetched.mock.calls[0]?.[2].abort(new Error("15 秒"));
    await reply(0, new Error("AbortError"));
    expect(state()[2]).toBe(failure("M PLUS Rounded 1c"));
    expect(causes()).toStrictEqual([new Error("15 秒")]);
  });
});

test("画面を閉じたら、読んでいるものを止める", async () => {
  const { choose } = setup("mplusRounded1c");
  await reply(0, a);
  await choose("zenMaruGothic");
  scope.stop();
  expect(fetched.mock.calls.map((c) => c[2].signal.aborted)).toStrictEqual([false, true]);
});
