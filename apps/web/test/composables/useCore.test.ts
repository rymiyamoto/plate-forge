import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import type { MockInstance } from "vitest";
import { effectScope } from "vue";

import { useCore } from "../../src/composables/useCore";
import type { WorkerRequest, WorkerResponse } from "../../src/core/protocol";
import { loadInputs } from "../../src/files/savedInputs";
import { saveFile } from "../../src/files/saveFile";
import type { PlateParams } from "../../src/model/plate";
import { lines } from "../support/message-lines.ts";

vi.mock(import("../../src/files/saveFile"), async (importOriginal) => ({
  ...(await importOriginal()),
  saveFile: vi.fn<typeof saveFile>(),
}));

class FakeWorker {
  static instances: FakeWorker[] = [];
  onmessage?: (ev: { data: WorkerResponse }) => void;
  // 読み込みの失敗では message の無い Event が届く
  onerror?: (ev: { message?: string; preventDefault: () => void }) => void;
  onmessageerror?: () => void;
  posted: WorkerRequest[] = [];
  terminated = false;
  url: string;
  constructor(url: URL | string) {
    this.url = String(url);
    FakeWorker.instances.push(this);
  }
  postMessage(msg: WorkerRequest) {
    this.posted.push(msg);
  }
  terminate() {
    this.terminated = true;
  }
  emit(msg: WorkerResponse) {
    this.onmessage?.({ data: msg });
  }
}

const params = (widthMm: number | string, text = ""): PlateParams =>
  ({ widthMm, heightMm: 100, text, textMm: 10 }) as PlateParams;
// 文字がなければ、文字の大きさもコアに渡さない
const textless = (widthMm: number | string) => JSON.stringify({ widthMm, heightMm: 100 });
const result = { parts: [], warnings: ["exceeds_bed"] };
// 作り直さない大きさ
const memoryBytes = 32 * 1024 * 1024;
const workers = () => FakeWorker.instances;

function must<T>(v: T | undefined, what: string): T {
  if (v === undefined) {
    throw new Error(`${what}が無い`);
  }
  return v;
}

const last = () => must(workers().at(-1), "Worker ");
const lastSent = () => must(last().posted.at(-1), "送った要求");
const started = () => last().emit({ kind: "started", id: lastSent().id });

function setup() {
  const scope = effectScope();
  const core = must(
    scope.run(() => useCore()),
    "useCore の戻り値",
  );
  return { core, scope };
}

function failThenFatal() {
  const s = setup();
  last().emit({ kind: "ready", version: "v" });
  s.core.generate(params(200));
  last().emit({ kind: "result", id: lastSent().id, result, memoryBytes });
  s.core.generate(params(""));
  last().emit({ kind: "input-error", id: lastSent().id, message: "bad", memoryBytes });
  last().onerror?.({ message: "boom", preventDefault() {} });
  return s.core;
}

function retryBeforeReady() {
  const s = setup();
  last().emit({ kind: "ready", version: "v" });
  s.core.generate(params(1));
  last().emit({ kind: "panic", id: lastSent().id, message: "x" });
  s.core.retry();
  expect(s.core.retrying.value).toBe(true);
  return s;
}

// コアの文が、直し方を決めていないものだったとき
const undecided = "うまく処理できませんでした\n画像・文字・サイズのいずれかを変更してください";
const broken = "うまく処理できませんでした\n入力内容を変更するか、再試行してください";
const halted = "処理が停止しました\n再試行するか、ページを再読み込みしてください";

const inputError = () =>
  last().emit({
    kind: "input-error",
    id: lastSent().id,
    message: "generate: invalid params: widthMm is out of range",
    memoryBytes,
  });
const succeed = () => last().emit({ kind: "result", id: lastSent().id, result, memoryBytes });
const panicThenReady = () => {
  last().emit({ kind: "panic", id: lastSent().id, message: "x" });
  last().emit({ kind: "ready", version: "v" });
};

let logged: MockInstance<typeof console.error>;

beforeEach(() => {
  logged = vi.spyOn(console, "error").mockImplementation(() => {});
  FakeWorker.instances = [];
  vi.stubGlobal("Worker", FakeWorker);
  vi.useFakeTimers();
});

afterEach(() => {
  vi.restoreAllMocks();
  vi.mocked(saveFile).mockReset();
  vi.useRealTimers();
  vi.unstubAllGlobals();
});

describe("終わらなかった生成の回数", () => {
  let stored: Map<string, string>;

  beforeEach(() => {
    // 前に開いたときに 1 回残っている
    stored = new Map([["unfinished", "1"]]);
    vi.stubGlobal("sessionStorage", {
      getItem: (key: string) => stored.get(key) ?? null,
      setItem: (key: string, value: string) => stored.set(key, value),
      removeItem: (key: string) => stored.delete(key),
    });
  });

  const count = () => stored.get("unfinished");

  it("準備中は数えず、送るときに数える", () => {
    const { core } = setup();
    core.generate(params(1));
    last().emit({ kind: "progress", loaded: 1 });
    expect(count()).toBe("1");
    last().emit({ kind: "ready", version: "v" });
    expect(count()).toBe("2");
    started();
    // 待たせているだけの分は数えない
    core.generate(params(2));
    expect(count()).toBe("2");
    last().emit({ kind: "result", id: lastSent().id, result, memoryBytes });
    expect(lastSent().id).toBe(2);
    expect(count()).toBe("1");
  });

  it.each<{ name: string; end: (scope: ReturnType<typeof setup>["scope"]) => void }>([
    {
      name: "結果が届いた",
      end: () => last().emit({ kind: "result", id: lastSent().id, result, memoryBytes }),
    },
    { name: "入力のエラー", end: inputError },
    { name: "panic", end: () => last().emit({ kind: "panic", id: lastSent().id, message: "x" }) },
    { name: "Worker が落ちた", end: () => last().onerror?.({ message: "x", preventDefault() {} }) },
    { name: "始まらずに時間切れ", end: () => vi.advanceTimersByTime(5000) },
    {
      name: "終わらずに時間切れ",
      end: () => {
        started();
        vi.advanceTimersByTime(10_000);
      },
    },
    { name: "画面を閉じた", end: (scope) => scope.stop() },
  ])("$nameら消す", ({ end }) => {
    const { core, scope } = setup();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(1));
    expect(count()).toBe("2");
    end(scope);
    expect(count()).toBeUndefined();
  });

  describe("文字を抜いた生成", () => {
    const logo = new Uint8Array([1]);
    const font = new Uint8Array([2]);
    const ends = [
      { name: "結果が届いた", end: succeed },
      { name: "入力のエラー", end: inputError },
      { name: "コアが落ちた", end: panicThenReady },
    ];

    // 画像と文字を戻し、フォントより先にコアの準備が終わったところ
    function open() {
      const { core } = setup();
      core.generate(params(1, "あ"), logo);
      last().emit({ kind: "ready", version: "v" });
      return core;
    }

    beforeEach(() => {
      stored.set("inputs", JSON.stringify({ logoName: "a.svg" }));
      stored.set("logo", "\u0001");
    });

    it.each(ends)("$nameあと、文字を入れた生成の途中で開き直すと、画像を外す", ({ end }) => {
      const core = open();
      expect(count()).toBe("2");
      end();
      expect(count()).toBe("1");
      core.generate(params(1, "あ"), logo, font);
      expect(count()).toBe("2");
      expect(loadInputs().logo).toStrictEqual({ name: "a.svg", lost: "halted" });
    });

    it("終わる前にフォントが届いても、同じように数える", () => {
      const core = open();
      core.generate(params(1, "あ"), logo, font);
      succeed();
      expect(lastSent()).toMatchObject({ id: 2, font });
      expect(count()).toBe("2");
    });

    it.each(ends)("フォントが届かないまま何度$nameときも、外さない", ({ end }) => {
      for (let i = 0; i < 3; i++) {
        const core = open();
        end();
        core.generate(params(2, "あ"), logo);
        end();
        expect(count()).toBe("1");
        expect(loadInputs().logo).toStrictEqual({ name: "a.svg", bytes: logo });
      }
    });

    it("文字を入れた結果が届いたら消す", () => {
      const core = open();
      succeed();
      core.generate(params(1, "あ"), logo, font);
      succeed();
      expect(count()).toBeUndefined();
    });
  });

  it("送れずに止まったら消す", () => {
    const { core } = setup();
    vi.spyOn(last(), "postMessage").mockImplementation(() => {
      throw new Error("memory");
    });
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(1));
    expect(count()).toBeUndefined();
  });

  it("準備に失敗して止まったら消す", () => {
    const { core } = setup();
    last().emit({ kind: "init-error", message: "x" });
    expect(core.fatal.value).toBeDefined();
    expect(count()).toBeUndefined();
  });

  it("書き出しは数えない", () => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(1));
    last().emit({ kind: "result", id: lastSent().id, result, memoryBytes });
    core.exportFile("stl");
    expect(lastSent().kind).toBe("export");
    expect(count()).toBeUndefined();
  });
});

describe("要求の送り方", () => {
  it("ready の前は送らず、同時に 1 件だけ送り、未着手は最新の 1 件だけ送る", () => {
    const { core } = setup();
    core.generate(params(1));
    expect(last().posted).toHaveLength(0);
    last().emit({ kind: "ready", version: "v" });
    expect(last().posted.map((m) => JSON.parse(m.paramsJSON).widthMm)).toStrictEqual([1]);
    core.generate(params(2));
    core.generate(params(3));
    expect(last().posted).toHaveLength(1);
    last().emit({ kind: "started", id: lastSent().id });
    last().emit({ kind: "result", id: lastSent().id, result, memoryBytes });
    expect(last().posted.map((m) => JSON.parse(m.paramsJSON).widthMm)).toStrictEqual([1, 3]);
    expect(core.busy.value).toBe(true);
  });

  // どれも受け付けなければ、始まりの期限が切れて作り直す
  it.each(
    (["started", "result", "input-error", "panic"] as const).flatMap((kind) => [
      { kind, offset: -1 },
      { kind, offset: 1 },
    ]),
  )("id が $offset ずれた $kind は捨てる", ({ kind, offset }) => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(1));
    const id = lastSent().id + offset;
    const msgs: Record<typeof kind, WorkerResponse> = {
      started: { kind: "started", id },
      result: { kind: "result", id, result, memoryBytes },
      "input-error": { kind: "input-error", id, message: "入力エラー", memoryBytes },
      panic: { kind: "panic", id, message: "panic" },
    };
    last().emit(msgs[kind]);
    expect(core.result.value).toBeUndefined();
    expect(core.error.value).toBeUndefined();
    expect(core.busy.value).toBe(true);
    expect(workers()).toHaveLength(1);
    vi.advanceTimersByTime(5000);
    expect(workers()).toHaveLength(2);
    expect(lines(core.error.value)).toContain("生成が 5 秒たっても始まらなかった");
  });

  // Worker は id を読めない要求の panic を id -1 で返すので、送る要求の id は -1 にならない
  it.each(["started", "result", "input-error", "panic"] as const)(
    "最初の要求の生成中に id -1 の %s が来ても受けない",
    (kind) => {
      const { core } = setup();
      last().emit({ kind: "ready", version: "v" });
      core.generate(params(1));
      const id = -1;
      const msgs: Record<typeof kind, WorkerResponse> = {
        started: { kind: "started", id },
        result: { kind: "result", id, result, memoryBytes },
        "input-error": { kind: "input-error", id, message: "入力エラー", memoryBytes },
        panic: { kind: "panic", id, message: "要求を読めない" },
      };
      last().emit(msgs[kind]);
      expect(workers()).toHaveLength(1);
      expect(core.error.value).toBeUndefined();
      expect(core.result.value).toBeUndefined();
      expect(core.busy.value).toBe(true);
    },
  );

  it.each([
    {
      name: "onmessage",
      fire: (w: FakeWorker) => w.emit({ kind: "init-error", message: "x" }),
    },
    {
      name: "onerror",
      fire: (w: FakeWorker) => w.onerror?.({ message: "x", preventDefault() {} }),
    },
    { name: "onmessageerror", fire: (w: FakeWorker) => w.onmessageerror?.() },
  ])("作り直したあとは前の Worker の $name を無視する", ({ fire }) => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(1));
    last().emit({ kind: "panic", id: lastSent().id, message: "boom" });
    const errorBefore = core.error.value;
    fire(must(workers()[0], "最初の Worker "));
    expect(workers()).toHaveLength(2);
    expect(core.fatal.value).toBeUndefined();
    expect(core.error.value).toBe(errorBefore);
  });
});

describe("入力エラー", () => {
  it("失敗した入力のあいだは stale、別の入力を送ったら結果が届くまで失敗の文を出す", () => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(200));
    last().emit({ kind: "result", id: lastSent().id, result, memoryBytes });
    core.generate(params(""));
    last().emit({ kind: "input-error", id: lastSent().id, message: "bad", memoryBytes });
    expect(lines(core.error.value)).toBe(undecided);
    expect(core.stale.value).toBe(true);
    expect(workers()).toHaveLength(1);

    core.generate(params(120));
    expect(core.stale.value).toBe(false);
    expect(lines(core.error.value)).toBe(undecided);
    last().emit({ kind: "result", id: lastSent().id, result, memoryBytes });
    expect(core.error.value).toBeUndefined();
  });
});

describe("作り直し", () => {
  it("panic で作り直し、落ちた入力は送り直さず、それ以外の未着手は送る", () => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(999));
    core.generate(params(5));
    const first = last();
    first.emit({ kind: "panic", id: lastSent().id, message: "RuntimeError: unreachable" });
    expect(first.terminated).toBe(true);
    expect(workers()).toHaveLength(2);
    expect(lines(core.error.value)).toBe(broken);
    expect(core.stale.value).toBe(false);
    last().emit({ kind: "ready", version: "v" });
    expect(last().posted.map((m) => JSON.parse(m.paramsJSON).widthMm)).toStrictEqual([5]);
  });

  it("Worker と型が食い違って知らない応答が来たら作り直す", () => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(1));
    const first = last();
    first.emit({ kind: "nope" } as unknown as WorkerResponse);
    expect(first.terminated).toBe(true);
    expect(workers()).toHaveLength(2);
    expect(lines(core.error.value)).toBe(broken);
  });

  it("落ちた入力と同じ未着手の要求は送らない", () => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(999));
    last().emit({ kind: "panic", id: lastSent().id, message: "x" });
    core.generate(params(999));
    last().emit({ kind: "ready", version: "v" });
    expect(last().posted).toHaveLength(0);
    expect(core.stale.value).toBe(true);
  });

  it("生成していないときに落ちたら作り直さず fatal にし、retry で 1 回だけ作り直す", () => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    last().onerror?.({ message: "boom", preventDefault() {} });
    expect(workers()).toHaveLength(1);
    expect(lines(core.fatal.value)).toBe(halted);
    core.retry();
    expect(workers()).toHaveLength(2);
  });
});

describe.each([
  {
    name: "started を待つ 5 秒",
    ms: 5000,
    arrange: (core: ReturnType<typeof useCore>) => {
      last().emit({ kind: "ready", version: "v" });
      core.generate(params(1));
    },
    advance: (ms: number) => vi.advanceTimersByTime(ms),
    expired: (core: ReturnType<typeof useCore>) =>
      workers().length === 2 &&
      Boolean(lines(core.error.value)?.includes("5 秒たっても始まらなかった")),
  },
  {
    name: "生成の 10 秒",
    ms: 10_000,
    arrange: (core: ReturnType<typeof useCore>) => {
      last().emit({ kind: "ready", version: "v" });
      core.generate(params(1));
      vi.advanceTimersByTime(4000);
      last().emit({ kind: "started", id: lastSent().id });
    },
    advance: (ms: number) => vi.advanceTimersByTime(ms),
    expired: (core: ReturnType<typeof useCore>) =>
      workers().length === 2 &&
      Boolean(lines(core.error.value)?.includes("10 秒以内に終わらなかった")),
  },
  {
    name: "書き出しの 20 秒",
    ms: 20_000,
    arrange: (core: ReturnType<typeof useCore>) => {
      last().emit({ kind: "ready", version: "v" });
      core.generate(params(1));
      last().emit({ kind: "result", id: lastSent().id, result, memoryBytes });
      core.exportFile("3mf");
      vi.advanceTimersByTime(4000);
      last().emit({ kind: "started", id: lastSent().id });
    },
    advance: (ms: number) => vi.advanceTimersByTime(ms),
    expired: (core: ReturnType<typeof useCore>) =>
      workers().length === 2 &&
      Boolean(lines(core.exportError.value)?.includes("書き出しが 20 秒以内に終わらなかった")),
  },
  {
    name: "初期化の無通信の 15 秒",
    ms: 15_000,
    arrange: () => {},
    advance: (ms: number) => vi.advanceTimersByTime(ms),
    expired: (core: ReturnType<typeof useCore>) =>
      Boolean(lines(core.fatal.value)?.includes("15 秒間進まなかった")) && last().terminated,
  },
  {
    name: "初期化の全体の 5 分",
    ms: 5 * 60_000,
    arrange: () => {},
    // 無通信の期限に先に掛からないよう、10 秒ごとに progress を送る
    advance: (ms: number) => {
      for (let left = ms; left > 0; left -= 10_000) {
        vi.advanceTimersByTime(Math.min(left, 10_000));
        last().emit({ kind: "progress", loaded: 1 });
      }
    },
    expired: (core: ReturnType<typeof useCore>) =>
      Boolean(lines(core.fatal.value)?.includes("5 分")) && last().terminated,
  },
])("$name", ({ ms, arrange, advance, expired }) => {
  it.each([
    { at: "0", elapsed: 0, want: false },
    { at: "中ほど", elapsed: ms / 2, want: false },
    { at: "直前", elapsed: ms - 1, want: false },
    { at: "ちょうど", elapsed: ms, want: true },
    { at: "直後", elapsed: ms + 1, want: true },
  ])("$at（$elapsed ms）で期限切れになるのは $want", ({ elapsed, want }) => {
    const { core } = setup();
    arrange(core);
    advance(elapsed);
    expect(expired(core)).toBe(want);
  });
});

describe("時間切れの文", () => {
  const crashHint = "入力内容を変更するか、再試行してください";

  it.each([
    {
      name: "ロゴがない生成",
      logo: undefined,
      arrange: started,
      want: `生成が 10 秒以内に終わらなかったため、停止しました\n${crashHint}`,
    },
    {
      name: "ロゴがある生成",
      logo: new Uint8Array([1]),
      arrange: started,
      want: "生成が 10 秒以内に終わらなかったため、停止しました\nロゴが複雑すぎる可能性があります\n単純な形のロゴに変更するか、画像を削除してください",
    },
    {
      name: "ロゴがあっても、生成が始まらないとき",
      logo: new Uint8Array([1]),
      arrange: () => {},
      want: `生成が 5 秒たっても始まらなかったため、停止しました\n${crashHint}`,
    },
    {
      name: "文字だけの生成",
      logo: undefined,
      font: new Uint8Array([2]),
      arrange: started,
      want: `生成が 10 秒以内に終わらなかったため、停止しました\n${crashHint}`,
    },
  ])("$name", ({ logo, font, arrange, want }) => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(1, font && "あ"), logo, font);
    arrange();
    vi.advanceTimersByTime(10_000);
    expect(lines(core.error.value)).toBe(want);
    last().emit({ kind: "ready", version: "v" });
    expect(core.retryable.value).toBe(true);
  });
});

describe("メインスレッドが塞がったときのタイマー", () => {
  // 遅れが lateThresholdMs（50 ms）を超えたときだけ見直す。
  // タイマーを進めずに時計だけ進め、メインスレッドがその分だけ塞がったことにする
  it.each([
    { delay: 0, reviewed: false },
    { delay: 25, reviewed: false },
    { delay: 50, reviewed: false },
    { delay: 51, reviewed: true },
    { delay: 100, reviewed: true },
    { delay: 7000, reviewed: true },
  ])(
    "$delay ms 遅れたとき、見直しのあいだに届いた started を受け付けるのは $reviewed",
    ({ delay, reviewed }) => {
      const { core } = setup();
      last().emit({ kind: "ready", version: "v" });
      core.generate(params(1));
      vi.setSystemTime(Date.now() + delay);
      vi.advanceTimersByTime(5000);
      expect(workers()).toHaveLength(reviewed ? 1 : 2);
      if (!reviewed) {
        return;
      }
      last().emit({ kind: "started", id: lastSent().id });
      vi.advanceTimersByTime(1000);
      expect(workers()).toHaveLength(1);
      expect(core.busy.value).toBe(true);
    },
  );

  it.each([
    { wait: 0, cut: false },
    { wait: 100, cut: false },
    { wait: 199, cut: false },
    { wait: 200, cut: true },
    { wait: 201, cut: true },
  ])("見直しを $wait ms 待って応答がなければ打ち切るのは $cut", ({ wait, cut }) => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(1));
    vi.setSystemTime(Date.now() + 7000);
    vi.advanceTimersByTime(5000);
    vi.advanceTimersByTime(wait);
    expect(workers()).toHaveLength(cut ? 2 : 1);
  });
});

describe("初期化", () => {
  it("起動した直後は生成中でも再試行中でもない", () => {
    const { core } = setup();
    expect(core.busy.value).toBe(false);
    expect(core.retrying.value).toBe(false);
    expect(core.retryable.value).toBe(false);
    expect(core.stale.value).toBe(false);
  });

  it("progress が届くたびに無通信の期限を数え直す", () => {
    const { core } = setup();
    vi.advanceTimersByTime(14_000);
    last().emit({ kind: "progress", loaded: 1024 });
    expect(core.loadedBytes.value).toBe(1024);
    vi.advanceTimersByTime(14_000);
    expect(core.fatal.value).toBeUndefined();
    vi.advanceTimersByTime(1000);
    expect(lines(core.fatal.value)).toContain("15 秒間進まなかった");
    expect(last().terminated).toBe(true);
  });

  it.each([
    { name: "ある", message: "Unexpected token '<'", want: "Unexpected token '<'" },
    { name: "前後に空白がある", message: " x ", want: "x" },
    { name: "空", message: "", want: "Worker の読み込みか実行に失敗しました" },
    { name: "空白だけ", message: " ", want: "Worker の読み込みか実行に失敗しました" },
    {
      name: "無い（ただの Event）",
      message: undefined,
      want: "Worker の読み込みか実行に失敗しました",
    },
  ])(
    "ready の前の onerror で文が $name なら、文はコンソールだけに残し、再読み込みを勧める",
    ({ message, want }) => {
      const { core } = setup();
      let prevented = false;
      last().onerror?.({
        ...(message === undefined ? {} : { message }),
        preventDefault() {
          prevented = true;
        },
      });
      expect(prevented).toBe(true);
      expect(lines(core.fatal.value)).toBe(
        "準備に失敗しました\nしばらく待ってから再試行するか、ページを再読み込みしてください",
      );
      expect(logged.mock.calls).toStrictEqual([["コアの読み込みに失敗しました:", want]]);
    },
  );
});

describe("fatal のあいだの表示", () => {
  it.each([
    {
      name: "失敗した入力のままなら失敗の文と stale を出す",
      next: undefined,
      error: undecided,
      stale: true,
    },
    {
      name: "結果の入力へ戻すと stale も失敗の文も消える",
      next: 200,
      error: undefined,
      stale: false,
    },
    {
      name: "第 3 の入力では stale だが、前の失敗の文は出さない",
      next: 120,
      error: undefined,
      stale: true,
    },
  ])("$name", ({ next, error, stale }) => {
    const core = failThenFatal();
    if (next !== undefined) {
      core.generate(params(next));
    }
    expect(core.fatal.value).toBeDefined();
    expect(lines(core.error.value)).toBe(error);
    expect(core.stale.value).toBe(stale);
  });

  it("生成していないときに落ちただけなら stale にしない", () => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(200));
    last().emit({ kind: "result", id: lastSent().id, result, memoryBytes });
    last().onerror?.({ message: "boom", preventDefault() {} });
    expect(core.fatal.value).toBeDefined();
    expect(core.stale.value).toBe(false);
  });

  it("ready のあとに落ちて止まったら、生成を頼んでも Worker に送らず、生成中にしない", () => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    last().onerror?.({ message: "boom", preventDefault() {} });
    core.generate(params(1));
    expect(core.fatal.value).toBeDefined();
    expect(workers().map((w) => w.posted)).toStrictEqual([[]]);
    expect(core.busy.value).toBe(false);
  });
});

describe("済んだタイマー", () => {
  it("ready→started→result のあと 60 秒進めても fatal にならず作り直さない", () => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(1));
    last().emit({ kind: "started", id: lastSent().id });
    last().emit({ kind: "result", id: lastSent().id, result, memoryBytes });
    vi.advanceTimersByTime(60_000);
    expect(core.fatal.value).toBeUndefined();
    expect(core.error.value).toBeUndefined();
    expect(workers()).toHaveLength(1);
  });

  it("panic で作り直して ready のあと 60 秒進めても fatal にならず、Worker は 2 つ", () => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(1));
    last().emit({ kind: "started", id: lastSent().id });
    last().emit({ kind: "panic", id: lastSent().id, message: "x" });
    last().emit({ kind: "ready", version: "v" });
    vi.advanceTimersByTime(60_000);
    expect(core.fatal.value).toBeUndefined();
    expect(workers()).toHaveLength(2);
  });
});

describe("そのほかの応答", () => {
  it("init-error のあと retry して ready になれば、5 分進めても前の起動の監視で fatal にならない", () => {
    const { core } = setup();
    last().emit({ kind: "init-error", message: "読めない" });
    core.retry();
    last().emit({ kind: "ready", version: "v" });
    vi.advanceTimersByTime(5 * 60_000);
    expect(core.fatal.value).toBeUndefined();
    expect(workers()).toHaveLength(2);
  });

  it("init-error を受けたら fatal にして Worker を止める", () => {
    const { core } = setup();
    last().emit({ kind: "init-error", message: "読めない" });
    expect(lines(core.fatal.value)).toBe(
      "準備に失敗しました\nしばらく待ってから再試行するか、ページを再読み込みしてください",
    );
    expect(logged.mock.calls).toStrictEqual([["コアの読み込みに失敗しました:", "読めない"]]);
    expect(last().terminated).toBe(true);
  });

  it("ready のあとの progress は無視する", () => {
    const { core } = setup();
    last().emit({ kind: "progress", loaded: 10 });
    last().emit({ kind: "ready", version: "v" });
    expect(core.loadedBytes.value).toBeUndefined();
    last().emit({ kind: "progress", loaded: 20 });
    expect(core.loadedBytes.value).toBeUndefined();
  });

  it.each([
    {
      name: "panic",
      fail: () =>
        last().emit({ kind: "panic", id: lastSent().id, message: "RuntimeError: unreachable" }),
      cause: "RuntimeError: unreachable",
    },
    {
      name: "Worker のエラー",
      fail: () => last().onerror?.({ message: "Uncaught boom", preventDefault() {} }),
      cause: "Uncaught boom",
    },
  ])("$name の文は画面に出さず、コンソールに 1 回だけ残す", ({ fail, cause }) => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(1));
    fail();
    expect(lines(core.error.value)).toBe(broken);
    last().emit({ kind: "ready", version: "v" });
    expect(logged.mock.calls).toStrictEqual([["コアが止まりました:", cause]]);
  });

  it("止まる前の失敗と、止まった知らせは、見出しが違う", () => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(1));
    panicThenReady();
    last().onmessageerror?.();
    expect(lines(core.error.value)).toBe(broken);
    expect(lines(core.fatal.value)).toBe(halted);
  });

  it("処理できない応答は生成中なら作り直す", () => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(1));
    last().onmessage?.({ data: null as unknown as WorkerResponse });
    expect(workers()).toHaveLength(2);
    expect(lines(core.error.value)).toBe(broken);
  });

  it.each([
    {
      name: "生成中なら作り直す",
      generating: true,
      workers: 2,
      error: broken,
      fatal: undefined,
    },
    {
      name: "生成していなければ作り直さず fatal にする",
      generating: false,
      workers: 1,
      error: undefined,
      fatal: halted,
    },
  ])("知らない kind の応答は$name", ({ generating, workers: n, error, fatal }) => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    if (generating) {
      core.generate(params(1));
    }
    // 応答は入力の中身を含みうるので、種類だけを残す
    last().emit({ kind: "unknown", data: "中身" } as unknown as WorkerResponse);
    expect(logged.mock.calls).toStrictEqual([
      ["コアが止まりました:", new Error("知らない応答: unknown")],
    ]);
    expect(workers()).toHaveLength(n);
    expect(lines(core.error.value)).toStrictEqual(error);
    expect(lines(core.fatal.value)).toStrictEqual(fatal);
  });

  it("onmessageerror は生成中なら作り直す", () => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(1));
    last().onmessageerror?.();
    expect(workers()).toHaveLength(2);
    expect(lines(core.error.value)).toBe(broken);
    expect(logged.mock.calls).toStrictEqual([
      ["コアが止まりました:", "Worker からの応答を受け取れませんでした"],
    ]);
  });

  it("スコープを閉じたら Worker を止める", () => {
    const { scope } = setup();
    scope.stop();
    expect(last().terminated).toBe(true);
  });
});

describe("panic やタイムアウトのあとの再試行", () => {
  it("panic のあと、再試行で同じ入力を一度だけ送る", () => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(1));
    const json = lastSent().paramsJSON;
    last().emit({ kind: "started", id: lastSent().id });
    last().emit({ kind: "panic", id: lastSent().id, message: "x" });
    expect(lines(core.error.value)).toMatch(/入力内容を変更するか、再試行してください$/u);
    last().emit({ kind: "ready", version: "v" });
    expect(last().posted).toHaveLength(0);
    expect(core.retryable.value).toBe(true);
    core.retry();
    core.retry();
    expect(last().posted.map((m) => m.paramsJSON)).toStrictEqual([json]);
    expect(core.retryable.value).toBe(false);
    expect(workers()).toHaveLength(2);
  });

  it("作り直しの ready の前に押しても、ready のあとで送る", () => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(1));
    last().emit({ kind: "started", id: lastSent().id });
    vi.advanceTimersByTime(10_000);
    expect(lines(core.error.value)).toContain("10 秒以内に終わらなかった");
    expect(core.retryable.value).toBe(true);
    core.retry();
    expect(last().posted).toHaveLength(0);
    expect(core.retryable.value).toBe(false);
    expect(core.retrying.value).toBe(true);
    expect(core.error.value).toBeUndefined();
    expect(core.stale.value).toBe(true);
    last().emit({ kind: "ready", version: "v" });
    expect(last().posted).toHaveLength(1);
    expect(core.retrying.value).toBe(true);
    last().emit({ kind: "result", id: lastSent().id, result, memoryBytes });
    expect(core.retrying.value).toBe(false);
  });

  it("再試行のあと作り直しの初期化が止まったら、再試行中を解除し、fatal と前の失敗の文を出す", () => {
    const { core } = retryBeforeReady();
    vi.advanceTimersByTime(15_000);
    expect(lines(core.fatal.value)).toContain("15 秒間進まなかった");
    expect(core.retrying.value).toBe(false);
    expect(lines(core.error.value)).toBe(broken);
  });

  it("再試行のあと ready の前に入力を変えたら、再試行中を解除する", () => {
    const { core } = retryBeforeReady();
    core.generate(params(2));
    expect(core.retrying.value).toBe(false);
    last().emit({ kind: "ready", version: "v" });
    expect(last().posted.map((m) => JSON.parse(m.paramsJSON).widthMm)).toStrictEqual([2]);
  });

  it("再試行がまた panic になったら、再試行中を解除してまた再試行を出す", () => {
    const { core } = retryBeforeReady();
    last().emit({ kind: "ready", version: "v" });
    last().emit({ kind: "panic", id: lastSent().id, message: "y" });
    expect(core.retrying.value).toBe(false);
    expect(lines(core.error.value)).toContain("再試行してください");
    last().emit({ kind: "ready", version: "v" });
    expect(core.retryable.value).toBe(true);
  });

  it("再試行が入力エラーになったら、再試行中を解除する", () => {
    const { core } = retryBeforeReady();
    last().emit({ kind: "ready", version: "v" });
    last().emit({
      kind: "input-error",
      id: lastSent().id,
      message: "generate: invalid params: widthMm is out of range",
      memoryBytes,
    });
    expect(core.retrying.value).toBe(false);
    expect(lines(core.error.value)).toBe(undecided);
  });

  it("fatal の retry は Worker を作り直すだけで、panic で止めた入力は送らない", () => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(1));
    last().emit({ kind: "panic", id: lastSent().id, message: "x" });
    last().onmessageerror?.();
    expect(core.fatal.value).toBeDefined();
    core.retry();
    last().emit({ kind: "ready", version: "v" });
    expect(workers()).toHaveLength(3);
    expect(last().posted).toHaveLength(0);
  });

  it("成功したら再試行を出さない", () => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(1));
    last().emit({ kind: "panic", id: lastSent().id, message: "x" });
    last().emit({ kind: "ready", version: "v" });
    core.retry();
    last().emit({ kind: "result", id: lastSent().id, result, memoryBytes });
    expect(core.error.value).toBeUndefined();
    expect(core.retryable.value).toBe(false);
  });

  it.each([
    {
      name: "入力エラーのあと",
      busy: false,
      arrange: (core: ReturnType<typeof useCore>) => {
        core.generate(params(1));
        inputError();
      },
    },
    {
      name: "panic のあとの入力が入力エラーになったあと",
      busy: false,
      arrange: (core: ReturnType<typeof useCore>) => {
        core.generate(params(1));
        panicThenReady();
        core.generate(params(2));
        inputError();
      },
    },
    {
      name: "panic のあと作り直しの ready の前に入力を変えたあと",
      busy: false,
      arrange: (core: ReturnType<typeof useCore>) => {
        core.generate(params(1));
        last().emit({ kind: "panic", id: lastSent().id, message: "x" });
        core.generate(params(2));
      },
    },
    {
      name: "panic のあと作り直してから入力を変え、生成中のあいだ",
      busy: true,
      arrange: (core: ReturnType<typeof useCore>) => {
        core.generate(params(1));
        panicThenReady();
        core.generate(params(2));
      },
    },
  ])("$name は再試行を出さず、retry しても送らない（生成中は $busy）", ({ arrange, busy }) => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    arrange(core);
    expect(core.busy.value).toBe(busy);
    expect(core.retryable.value).toBe(false);
    const sent = workers().map((w) => w.posted.length);
    core.retry();
    expect(workers().map((w) => w.posted.length)).toStrictEqual(sent);
    expect(core.retrying.value).toBe(false);
  });
});

const sent = () => last().posted.map((m) => [JSON.parse(m.paramsJSON).widthMm, m.logo]);

function ready() {
  const s = setup();
  last().emit({ kind: "ready", version: "v" });
  return s.core;
}

describe("ロゴを含む入力", () => {
  const logoA = new Uint8Array([1]);
  // 中身が同じでも、選び直したファイルは別の入力
  const logoA2 = new Uint8Array([1]);

  it("渡した配列をそのまま送り、転送しない", () => {
    const post = vi.spyOn(FakeWorker.prototype, "postMessage");
    const core = ready();
    core.generate(params(1), logoA);
    expect(lastSent().logo).toBe(logoA);
    // 2 つ目の引数（transfer）を渡すと、元の配列が空になる
    expect(post.mock.lastCall).toHaveLength(1);
  });

  it.each([
    { name: "ロゴを足した", from: undefined, to: logoA, width: 1, same: false },
    { name: "ロゴを外した", from: logoA, to: undefined, width: 1, same: false },
    { name: "ロゴを選び直した", from: logoA, to: logoA2, width: 1, same: false },
    { name: "寸法だけ変えた", from: logoA, to: logoA, width: 2, same: false },
    { name: "何も変えない", from: logoA, to: logoA, width: 1, same: true },
  ])("落ちたあと、作り直しの ready の前に$name なら、同じ入力とみなすのは $same", (c) => {
    const core = ready();
    core.generate(params(1), c.from);
    last().emit({ kind: "panic", id: lastSent().id, message: "x" });
    expect(core.retryable.value).toBe(true);
    core.generate(params(c.width), c.to);
    expect(core.stale.value).toBe(c.same);
    expect(core.retryable.value).toBe(c.same);
    last().emit({ kind: "ready", version: "v" });
    expect(sent()).toStrictEqual(c.same ? [] : [[c.width, c.to]]);
  });

  it("ロゴの入力エラーのあと、ロゴだけ替えると古い結果の扱いでなくなる", () => {
    const core = ready();
    core.generate(params(1));
    last().emit({ kind: "result", id: lastSent().id, result, memoryBytes });
    core.generate(params(1), logoA);
    inputError();
    expect(core.stale.value).toBe(true);
    core.generate(params(1), logoA2);
    expect(core.stale.value).toBe(false);
    expect(lastSent().logo).toBe(logoA2);
    last().emit({ kind: "result", id: lastSent().id, result, memoryBytes });
    expect(core.error.value).toBeUndefined();
  });

  it("fatal のあいだにロゴだけ替えると古い結果の扱いになり、結果のロゴに戻すとそうでなくなる", () => {
    const core = ready();
    core.generate(params(1), logoA);
    last().emit({ kind: "result", id: lastSent().id, result, memoryBytes });
    last().onmessageerror?.();
    expect(core.stale.value).toBe(false);
    core.generate(params(1), logoA2);
    expect(core.stale.value).toBe(true);
    core.generate(params(1), logoA);
    expect(core.stale.value).toBe(false);
  });

  it("待たせるのは 1 件だけで、ロゴごと新しい要求で上書きする", () => {
    const core = ready();
    core.generate(params(1));
    core.generate(params(1), logoA);
    core.generate(params(1), logoA2);
    core.generate(params(2), logoA2);
    last().emit({ kind: "result", id: lastSent().id, result, memoryBytes });
    expect(sent()).toStrictEqual([
      [1, undefined],
      [2, logoA2],
    ]);
    expect(lastSent().logo).toBe(logoA2);
  });

  it("Worker を作り直したあとの再試行でも、同じロゴを送る", () => {
    const core = ready();
    core.generate(params(1), logoA);
    last().emit({ kind: "panic", id: lastSent().id, message: "x" });
    last().emit({ kind: "ready", version: "v" });
    expect(last().posted).toHaveLength(0);
    core.retry();
    expect(workers()).toHaveLength(2);
    expect(lastSent().logo).toBe(logoA);
  });
});

// times 回だけ投げる
function failPost(times: number) {
  const post = vi.spyOn(FakeWorker.prototype, "postMessage");
  for (let i = 0; i < times; i++) {
    post.mockImplementationOnce(() => {
      throw new DOMException("コピーを作れません", "DataCloneError");
    });
  }
  return post;
}

describe("要求を渡すところで投げたとき", () => {
  const logo = new Uint8Array([1]);

  it("1 回だけなら、作り直してエラーと再試行を出し、再試行で同じ入力を送る", () => {
    const core = ready();
    failPost(1);
    core.generate(params(1), logo);
    expect(core.busy.value).toBe(false);
    expect(lines(core.error.value)).toBe(broken);
    expect(core.stale.value).toBe(true);
    expect(core.retryable.value).toBe(true);
    expect(workers().map((w) => w.terminated)).toStrictEqual([true, false]);
    last().emit({ kind: "ready", version: "v" });
    expect(sent()).toStrictEqual([]);

    core.retry();
    expect(sent()).toStrictEqual([[1, logo]]);
    last().emit({ kind: "result", id: lastSent().id, result, memoryBytes });
    expect(core.error.value).toBeUndefined();
    // 渡せなかった要求の期限が残っていない
    vi.advanceTimersByTime(60_000);
    expect(workers()).toHaveLength(2);
  });

  it("別の入力に変えれば、作り直しのあとで送る", () => {
    const core = ready();
    failPost(1);
    core.generate(params(1), logo);
    core.generate(params(1));
    last().emit({ kind: "ready", version: "v" });
    expect(sent()).toStrictEqual([[1, undefined]]);
    last().emit({ kind: "result", id: lastSent().id, result, memoryBytes });
    expect(core.error.value).toBeUndefined();
  });

  it("待たせていた要求で投げても、作り直す", () => {
    const core = ready();
    core.generate(params(1));
    core.generate(params(1), logo);
    failPost(1);
    last().emit({ kind: "result", id: lastSent().id, result, memoryBytes });
    expect(core.busy.value).toBe(false);
    expect(lines(core.error.value)).toBe(broken);
    expect(core.retryable.value).toBe(true);
  });

  it("投げ続けても、作り直すのは操作 1 回につき 1 回だけ", () => {
    const core = ready();
    const post = failPost(100);
    core.generate(params(1), logo);
    for (const count of [2, 3, 4]) {
      last().emit({ kind: "ready", version: "v" });
      vi.advanceTimersByTime(60_000);
      expect(workers()).toHaveLength(count);
      expect(post).toHaveBeenCalledTimes(count - 1);
      expect(core.busy.value).toBe(false);
      expect(core.retrying.value).toBe(false);
      expect(lines(core.error.value)).toBe(broken);
      expect(core.retryable.value).toBe(true);
      core.retry();
    }
  });
});

describe("送る要求と捨てる応答", () => {
  it("Worker は core.worker.ts から作り、generate の要求を送る", () => {
    const { core } = setup();
    expect(last().url).toMatch(/\/worker\/core\.worker\.ts$/u);
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(1));
    expect(lastSent()).toStrictEqual({
      kind: "generate",
      id: lastSent().id,
      paramsJSON: textless(1),
    });
  });

  it.each([{ kind: "result" }, { kind: "input-error" }] as const)(
    "未着手が無ければ $kind で生成中を解除する",
    ({ kind }) => {
      const { core } = setup();
      last().emit({ kind: "ready", version: "v" });
      core.generate(params(1));
      expect(core.busy.value).toBe(true);
      const { id } = lastSent();
      last().emit(
        kind === "result"
          ? { kind, id, result, memoryBytes }
          : { kind, id, message: "入力エラー", memoryBytes },
      );
      expect(core.busy.value).toBe(false);
    },
  );

  it("入力エラーのあとは未着手の要求を送る", () => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(1));
    core.generate(params(2));
    last().emit({ kind: "input-error", id: lastSent().id, message: "入力エラー", memoryBytes });
    expect(last().posted.map((m) => JSON.parse(m.paramsJSON).widthMm)).toStrictEqual([1, 2]);
  });

  // 済んだ要求の応答がもう一度届いても、処理できない応答として作り直さない
  it.each([{ kind: "result" }, { kind: "input-error" }] as const)(
    "済んだあとに届いた $kind は捨てる",
    ({ kind }) => {
      const { core } = setup();
      last().emit({ kind: "ready", version: "v" });
      core.generate(params(1));
      const { id } = lastSent();
      last().emit({ kind: "result", id, result, memoryBytes });
      last().emit(
        kind === "result"
          ? { kind, id, result: { parts: [], warnings: [] }, memoryBytes }
          : { kind, id, message: "入力エラー", memoryBytes },
      );
      expect(workers()).toHaveLength(1);
      expect(core.fatal.value).toBeUndefined();
      expect(core.error.value).toBeUndefined();
      expect(core.result.value).toBe(result);
    },
  );

  it("再試行を出していないときの retry は何もしない", () => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(1));
    last().emit({ kind: "result", id: lastSent().id, result, memoryBytes });
    core.retry();
    expect(core.retrying.value).toBe(false);
    expect(last().posted).toHaveLength(1);
    expect(workers()).toHaveLength(1);
  });
});

const widths = () => sent().map(([widthMm]) => widthMm);

describe("メモリを空けるための作り直し", () => {
  const limit = 512 * 1024 * 1024;

  // 横 1 mm の要求を memoryBytes が over の応答で終え、作り直しを始める。waiting は終わる前から待たせておく入力
  function recycle(over: number, { kind = "result", waiting }: RecycleOptions = {}) {
    const s = setup();
    last().emit({ kind: "ready", version: "v" });
    s.core.generate(params(1));
    const { id } = lastSent();
    last().emit({ kind: "started", id });
    if (waiting !== undefined) {
      s.core.generate(params(waiting));
    }
    last().emit(
      kind === "result"
        ? { kind, id, result, memoryBytes: over }
        : { kind, id, message: "入力エラー", memoryBytes: over },
    );
    return s;
  }

  interface RecycleOptions {
    kind?: "result" | "input-error";
    waiting?: number;
  }

  it.each(
    (["result", "input-error"] as const).flatMap((kind) =>
      [undefined, 2].flatMap((waiting) => [
        { kind, waiting, bytes: 0, recycled: false },
        { kind, waiting, bytes: limit / 2, recycled: false },
        { kind, waiting, bytes: limit - 1, recycled: false },
        { kind, waiting, bytes: limit, recycled: false },
        { kind, waiting, bytes: limit + 1, recycled: true },
        { kind, waiting, bytes: limit * 2, recycled: true },
      ]),
    ),
  )(
    "$kind のメモリが $bytes バイトで、待ちが $waiting なら、作り直すのは $recycled",
    ({ kind, waiting, bytes, recycled }) => {
      const { core } = recycle(bytes, { kind, waiting });
      expect(workers().map((w) => w.terminated)).toStrictEqual(recycled ? [true, false] : [false]);
      expect(core.result.value).toBe(kind === "result" ? result : undefined);
      expect(lines(core.error.value)).toBe(kind === "result" ? undefined : undecided);
      expect(core.fatal.value).toBeUndefined();
      expect(core.retryable.value).toBe(false);
      expect(core.version.value).toBe("v");
      expect(core.busy.value).toBe(waiting !== undefined);

      // 作り直していなければ、待ちはもう送ってある
      const next = waiting === undefined ? [] : [waiting];
      expect(widths()).toStrictEqual(recycled ? [] : [1, ...next]);
      last().emit({ kind: "ready", version: "v" });
      expect(widths()).toStrictEqual(recycled ? next : [1, ...next]);
      expect(core.busy.value).toBe(waiting !== undefined);
    },
  );

  // 作り直しの原因になった入力（横 1 mm）も、落ちた入力ではないので送る
  it.each([
    { name: "変えない", waiting: undefined, next: [], want: [] },
    { name: "1 回変える", waiting: undefined, next: [2], want: [2] },
    { name: "続けて変える", waiting: undefined, next: [2, 3, 4], want: [4] },
    { name: "待ちを上書きする", waiting: 2, next: [3], want: [3] },
    { name: "同じ入力をもう一度送る", waiting: undefined, next: [1], want: [1] },
  ])("作り直し中に入力を$nameと、準備ができたら $want を送る", ({ waiting, next, want }) => {
    const { core } = recycle(limit + 1, { waiting });
    for (const w of next) {
      core.generate(params(w));
      expect(core.busy.value).toBe(true);
    }
    expect(widths()).toStrictEqual([]);
    expect(core.stale.value).toBe(false);
    last().emit({ kind: "ready", version: "v" });
    expect(widths()).toStrictEqual(want);
    expect(core.busy.value).toBe(want.length > 0);

    for (const { id } of last().posted) {
      last().emit({ kind: "started", id });
      last().emit({ kind: "result", id, result, memoryBytes });
    }
    expect(core.busy.value).toBe(false);
    // 前の Worker と作り直しの期限が残っていない
    vi.advanceTimersByTime(5 * 60_000);
    expect(workers()).toHaveLength(2);
    expect(core.fatal.value).toBeUndefined();
    expect(core.error.value).toBeUndefined();
  });

  it("何回か生成したあとでも、作り直したあとでも、超えるたびに作り直し、待ちはロゴごと送る", () => {
    const logo = new Uint8Array([1]);
    const finish = (bytes: number) =>
      last().emit({ kind: "result", id: lastSent().id, result, memoryBytes: bytes });
    const core = ready();
    for (const w of [1, 2, 3]) {
      core.generate(params(w));
      finish(memoryBytes);
    }
    expect(workers()).toHaveLength(1);

    core.generate(params(4));
    core.generate(params(5), logo);
    finish(limit + 1);
    expect(workers()).toHaveLength(2);
    last().emit({ kind: "ready", version: "v" });
    expect(sent()).toStrictEqual([[5, logo]]);
    expect(lastSent().logo).toBe(logo);

    finish(limit + 1);
    expect(workers()).toHaveLength(3);
    core.generate(params(6), logo);
    last().emit({ kind: "ready", version: "v" });
    expect(sent()).toStrictEqual([[6, logo]]);
    expect(core.error.value).toBeUndefined();
    expect(core.fatal.value).toBeUndefined();
  });

  const startFailures = [
    {
      name: "init-error",
      fail: () => last().emit({ kind: "init-error", message: "読めない" }),
      want: "準備に失敗しました",
    },
    {
      name: "onerror",
      fail: () => last().onerror?.({ message: "404", preventDefault() {} }),
      want: "準備に失敗しました",
    },
    {
      name: "15 秒の無通信",
      fail: () => vi.advanceTimersByTime(15_000),
      want: "15 秒間進まなかった",
    },
  ];

  it.each(
    startFailures.flatMap((f) => [
      { ...f, waiting: undefined },
      { ...f, waiting: 2 },
    ]),
  )(
    "作り直しの起動が $name で失敗したら（待ちは $waiting）、結果を残して fatal にし、再試行で戻る",
    ({ fail, want, waiting }) => {
      const { core } = recycle(limit + 1, { waiting });
      fail();
      expect(lines(core.fatal.value)).toContain(want);
      expect(core.busy.value).toBe(false);
      expect(core.result.value).toBe(result);
      expect(core.error.value).toBeUndefined();
      expect(core.stale.value).toBe(waiting !== undefined);
      expect(workers().map((w) => w.terminated)).toStrictEqual([true, true]);
      // 止まっているあいだは生成中にしない
      core.generate(params(3));
      expect(core.busy.value).toBe(false);

      core.retry();
      last().emit({ kind: "ready", version: "v" });
      expect(core.fatal.value).toBeUndefined();
      expect(widths()).toStrictEqual([3]);
    },
  );

  it("作り直したあとの panic は、いつもどおり失敗を出して作り直す", () => {
    const { core } = recycle(limit + 1, { waiting: 2 });
    last().emit({ kind: "ready", version: "v" });
    last().emit({ kind: "panic", id: lastSent().id, message: "x" });
    expect(workers()).toHaveLength(3);
    expect(lines(core.error.value)).toBe(broken);
    expect(core.busy.value).toBe(false);
    // 落ちたあとの作り直しでは、待たせても生成中にしない
    core.generate(params(3));
    expect(core.busy.value).toBe(false);
  });

  it("作り直しのあいだにスコープを閉じたら、新しい Worker も止める", () => {
    const { core, scope } = recycle(limit + 1);
    scope.stop();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(2));
    vi.advanceTimersByTime(5 * 60_000);
    expect(workers().map((w) => [w.terminated, w.posted.length])).toStrictEqual([
      [true, 1],
      [true, 0],
    ]);
    expect(core.busy.value).toBe(false);
    expect(core.fatal.value).toBeUndefined();
  });

  it("スコープを閉じたあとに大きいメモリの結果が届いても作り直さない", () => {
    const { core, scope } = setup();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(1));
    scope.stop();
    last().emit({ kind: "result", id: lastSent().id, result, memoryBytes: limit + 1 });
    expect(workers()).toHaveLength(1);
    expect(core.result.value).toBeUndefined();
  });
});

const kinds = () => last().posted.map((m) => m.kind);

const finish = (bytes = memoryBytes) =>
  last().emit({ kind: "result", id: lastSent().id, result, memoryBytes: bytes });

describe("書き出し", () => {
  const ring = new Uint8Array([1]);
  const data = new Uint8Array([7, 8, 9]);
  const limit = 512 * 1024 * 1024;
  const exportHint = "もう一度保存するか、入力内容を変更してください";
  const exported = (bytes = memoryBytes) =>
    last().emit({ kind: "exported", id: lastSent().id, data, memoryBytes: bytes });

  // 横 1 mm の結果が出ている
  function shown(logo?: Uint8Array) {
    const s = setup();
    last().emit({ kind: "ready", version: "v" });
    s.core.generate(params(1), logo);
    finish();
    return s;
  }

  function exporting(logo?: Uint8Array) {
    const s = shown(logo);
    s.core.exportFile("stl", "ring.svg");
    return s;
  }

  it.each([
    { format: "stl", logo: ring, name: "ring.svg", want: "ring.stl" },
    { format: "3mf", logo: undefined, name: undefined, want: "plate.3mf" },
  ] as const)("$format を頼み、届いたバイト列を $want に保存する", (c) => {
    const { core } = shown(c.logo);
    expect(core.exportable.value).toBe(true);
    core.exportFile(c.format, c.name);
    expect(lastSent()).toStrictEqual({
      kind: "export",
      id: lastSent().id,
      format: c.format,
      paramsJSON: textless(1),
      ...(c.logo && { logo: c.logo }),
    });
    expect(core.exporting.value).toBe(c.want);
    expect(core.exportable.value).toBe(false);
    expect(core.busy.value).toBe(false);
    expect(core.current.value).toBe(true);
    started();
    expect(saveFile).not.toHaveBeenCalled();
    exported();
    expect(vi.mocked(saveFile).mock.calls).toStrictEqual([[c.want, data]]);
    expect(core.exporting.value).toBeUndefined();
    expect(core.exportError.value).toBeUndefined();
    expect(core.exportable.value).toBe(true);
    expect(core.result.value).toBe(result);
    // 期限が残っていない
    vi.advanceTimersByTime(60_000);
    expect(workers()).toHaveLength(1);
  });

  it.each([
    { name: "まだ結果がない", arrange: () => {} },
    {
      name: "最初の生成中",
      arrange: (core: ReturnType<typeof useCore>) => core.generate(params(1)),
    },
    {
      name: "別の入力の生成中",
      arrange: (core: ReturnType<typeof useCore>) => {
        core.generate(params(1));
        finish();
        core.generate(params(2));
      },
    },
    {
      name: "同じ入力に戻した生成中",
      arrange: (core: ReturnType<typeof useCore>) => {
        core.generate(params(1));
        finish();
        core.generate(params(1));
      },
    },
    {
      name: "入力エラーで古い結果を出している",
      arrange: (core: ReturnType<typeof useCore>) => {
        core.generate(params(1));
        finish();
        core.generate(params(2));
        inputError();
      },
    },
    {
      name: "同じ入力の生成が落ちた",
      arrange: (core: ReturnType<typeof useCore>) => {
        core.generate(params(1));
        finish();
        core.generate(params(1));
        panicThenReady();
      },
    },
    {
      name: "コアが止まっている",
      arrange: (core: ReturnType<typeof useCore>) => {
        core.generate(params(1));
        finish();
        last().onmessageerror?.();
      },
    },
    {
      name: "ほかの書き出しの途中",
      arrange: (core: ReturnType<typeof useCore>) => {
        core.generate(params(1));
        finish();
        core.exportFile("stl");
      },
    },
  ])("$name なら、頼んでも送らない", ({ arrange }) => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    arrange(core);
    expect(core.exportable.value).toBe(false);
    const before = { posted: last().posted.length, exporting: core.exporting.value };
    core.exportFile("3mf");
    expect({ posted: last().posted.length, exporting: core.exporting.value }).toStrictEqual(before);
    expect(core.exportError.value).toBeUndefined();
  });

  it("書き出し中に入力を変えても、押した時点の入力で書き出し、後で最新の入力だけを生成する", () => {
    const { core } = exporting(ring);
    core.generate(params(2), ring);
    core.generate(params(3));
    expect(core.busy.value).toBe(true);
    expect(core.current.value).toBe(false);
    expect(core.exporting.value).toBe("ring.stl");
    expect(kinds()).toStrictEqual(["generate", "export"]);
    exported();
    expect(vi.mocked(saveFile).mock.calls).toStrictEqual([["ring.stl", data]]);
    expect(sent()).toStrictEqual([
      [1, ring],
      [1, ring],
      [3, undefined],
    ]);
    expect(core.exportable.value).toBe(false);
    finish();
    expect(core.busy.value).toBe(false);
    expect(core.exportable.value).toBe(true);
  });

  it.each([
    {
      name: "panic",
      logo: undefined,
      fail: () => last().emit({ kind: "panic", id: lastSent().id, message: "x" }),
      want: `ファイルを書き出せませんでした\n${exportHint}`,
    },
    {
      name: "始まらない",
      logo: ring,
      fail: () => vi.advanceTimersByTime(5000),
      want: `書き出しが 5 秒たっても始まらなかったため、停止しました\n${exportHint}`,
    },
    {
      name: "ロゴがなくて終わらない",
      logo: undefined,
      fail: () => {
        started();
        vi.advanceTimersByTime(20_000);
      },
      want: `書き出しが 20 秒以内に終わらなかったため、停止しました\n${exportHint}`,
    },
    {
      name: "ロゴがあって終わらない",
      logo: ring,
      fail: () => {
        started();
        vi.advanceTimersByTime(20_000);
      },
      want: "書き出しが 20 秒以内に終わらなかったため、停止しました\nロゴが複雑すぎる可能性があります\n単純な形のロゴに変更するか、画像を削除してください",
    },
    {
      name: "Worker のエラー",
      logo: undefined,
      fail: () => last().onerror?.({ message: "boom", preventDefault() {} }),
      want: `ファイルを書き出せませんでした\n${exportHint}`,
    },
  ])("$name なら、結果を残して作り直し、また書き出せる", ({ logo, fail, want }) => {
    const { core } = exporting(logo);
    fail();
    expect(lines(core.exportError.value)).toBe(want);
    expect(core.exporting.value).toBeUndefined();
    expect(workers().map((w) => w.terminated)).toStrictEqual([true, false]);
    // 生成の失敗にはしない
    expect(core.error.value).toBeUndefined();
    expect(core.fatal.value).toBeUndefined();
    expect(core.stale.value).toBe(false);
    expect(core.retryable.value).toBe(false);
    expect(core.busy.value).toBe(false);
    expect(core.result.value).toBe(result);

    // 準備ができる前に押しても、できてから送る
    expect(core.exportable.value).toBe(true);
    core.exportFile("3mf");
    expect(core.exportError.value).toBeUndefined();
    expect(kinds()).toStrictEqual([]);
    last().emit({ kind: "ready", version: "v" });
    expect(sent()).toStrictEqual([[1, logo]]);
    exported();
    expect(vi.mocked(saveFile).mock.calls).toStrictEqual([["plate.3mf", data]]);
    vi.advanceTimersByTime(5 * 60_000);
    expect(workers()).toHaveLength(2);
    expect(core.fatal.value).toBeUndefined();
  });

  // 落ちた書き出しと同じ入力に戻していても、生成は前に通っているので送る
  it.each([
    { name: "別の入力", width: 2 },
    { name: "同じ入力", width: 1 },
  ])("落ちる前に頼んだ$nameの生成は、作り直したあとで送る", ({ width }) => {
    const { core } = exporting();
    core.generate(params(5));
    core.generate(params(width));
    last().emit({ kind: "panic", id: lastSent().id, message: "x" });
    expect(core.busy.value).toBe(true);
    expect(lines(core.exportError.value)).toContain("ファイルを書き出せませんでした");
    last().emit({ kind: "ready", version: "v" });
    expect(sent()).toStrictEqual([[width, undefined]]);
    finish();
    expect(core.busy.value).toBe(false);
    expect(core.exportable.value).toBe(true);
    // 失敗は、次に入力を変えるまで出しておく
    expect(lines(core.exportError.value)).toContain("ファイルを書き出せませんでした");
    core.generate(params(3));
    expect(core.exportError.value).toBeUndefined();
  });

  // 落ちた入力の生成は送らずに捨てるので、書き出しを待つあいだに出した「生成中」を残さない
  describe.each([
    { name: "落ちた入力に戻す", inputs: [2] },
    { name: "別の入力を挟んで、落ちた入力に戻す", inputs: [3, 2] },
  ])("生成が落ちて作り直すあいだに書き出しを頼み、$name", ({ inputs }) => {
    it.each([
      { name: "成功", end: () => exported(), saved: 1 },
      {
        name: "入力エラー",
        end: () =>
          last().emit({ kind: "input-error", id: lastSent().id, message: "bad", memoryBytes }),
        saved: 0,
      },
      {
        name: "panic",
        end: () => last().emit({ kind: "panic", id: lastSent().id, message: "y" }),
        saved: 0,
      },
    ])("書き出しの終わり方が $name でも、生成中を残さず再試行を出す", ({ end, saved }) => {
      const { core } = shown();
      core.generate(params(2));
      last().emit({ kind: "panic", id: lastSent().id, message: "x" });
      core.generate(params(1));
      core.exportFile("stl");
      for (const width of inputs) {
        core.generate(params(width));
      }
      last().emit({ kind: "ready", version: "v" });
      expect(kinds()).toStrictEqual(["export"]);
      expect(core.busy.value).toBe(false);
      end();
      expect(saveFile).toHaveBeenCalledTimes(saved);
      expect(core.exporting.value).toBeUndefined();
      expect(core.busy.value).toBe(false);
      expect(lines(core.error.value)).toBe(broken);
      expect(core.retryable.value).toBe(true);
      core.retry();
      if (kinds().length === 0) {
        last().emit({ kind: "ready", version: "v" });
      }
      expect(sent().at(-1)).toStrictEqual([2, undefined]);
      finish();
      expect(core.busy.value).toBe(false);
      expect(core.exportable.value).toBe(true);
    });
  });

  it("落ちたあとの作り直しのあいだに入力を変えたら、生成中にする", () => {
    const { core } = exporting();
    last().emit({ kind: "panic", id: lastSent().id, message: "x" });
    core.generate(params(2));
    expect(core.busy.value).toBe(true);
    last().emit({ kind: "ready", version: "v" });
    expect(sent()).toStrictEqual([[2, undefined]]);
  });

  it("入力エラーが返ったら失敗を出し、作り直さずに待ちの生成を送る", () => {
    const { core } = exporting();
    core.generate(params(2));
    last().emit({ kind: "input-error", id: lastSent().id, message: "bad", memoryBytes });
    expect(lines(core.exportError.value)).toBe(undecided);
    expect(core.exporting.value).toBeUndefined();
    expect(core.error.value).toBeUndefined();
    expect(workers()).toHaveLength(1);
    expect(kinds()).toStrictEqual(["generate", "export", "generate"]);
  });

  it.each([
    { name: "上限ちょうどなら作り直さない", bytes: limit, count: 1 },
    { name: "上限を超えたら作り直す", bytes: limit + 1, count: 2 },
  ])("書き出しのあとのメモリが$name", ({ bytes, count }) => {
    const { core } = exporting();
    exported(bytes);
    expect(workers()).toHaveLength(count);
    expect(saveFile).toHaveBeenCalledTimes(1);
    expect(core.fatal.value).toBeUndefined();
    expect(core.exportable.value).toBe(true);
  });

  it("メモリを空ける作り直しのあいだに頼んだ書き出しは、後から来た生成より先に送る", () => {
    const { core } = setup();
    last().emit({ kind: "ready", version: "v" });
    core.generate(params(1));
    finish(limit + 1);
    core.exportFile("stl");
    core.generate(params(2));
    expect(core.exporting.value).toBe("plate.stl");
    expect(core.busy.value).toBe(true);
    last().emit({ kind: "ready", version: "v" });
    expect(kinds()).toStrictEqual(["export"]);
    exported();
    expect(kinds()).toStrictEqual(["export", "generate"]);
  });

  it("待たせている書き出しは、作り直しの起動が失敗したら失敗にし、再試行のあとに送らない", () => {
    const { core } = exporting();
    last().emit({ kind: "panic", id: lastSent().id, message: "x" });
    core.exportFile("stl");
    vi.advanceTimersByTime(15_000);
    expect(lines(core.fatal.value)).toContain("15 秒間進まなかった");
    expect(core.exporting.value).toBeUndefined();
    expect(lines(core.exportError.value)).toBe(
      "ファイルを書き出せませんでした\n再試行してから、もう一度保存してください",
    );
    expect(core.exportable.value).toBe(false);
    core.retry();
    last().emit({ kind: "ready", version: "v" });
    expect(kinds()).toStrictEqual([]);
    expect(core.exportable.value).toBe(true);
  });

  it("要求を渡すところで投げたら、失敗を出して作り直す", () => {
    const { core } = shown(ring);
    failPost(1);
    core.exportFile("stl");
    expect(lines(core.exportError.value)).toBe(`ファイルを書き出せませんでした\n${exportHint}`);
    expect(core.exporting.value).toBeUndefined();
    expect(core.stale.value).toBe(false);
    expect(workers()).toHaveLength(2);
  });

  it("保存で投げても、コアは止めずに失敗を出す", () => {
    const thrown = new Error("容量がありません");
    const { core } = exporting();
    vi.mocked(saveFile).mockImplementationOnce(() => {
      throw thrown;
    });
    exported();
    expect(lines(core.exportError.value)).toBe(
      "ファイルを保存できませんでした\nもう一度保存してください",
    );
    expect(logged.mock.calls).toStrictEqual([["ファイルを保存できませんでした:", thrown]]);
    expect(core.exporting.value).toBeUndefined();
    expect(core.fatal.value).toBeUndefined();
    expect(core.exportable.value).toBe(true);
  });

  // 受けずに期限で作り直すので、待ちが残らない
  it.each([
    {
      name: "書き出し中の result",
      start: exporting,
      emit: finish,
      error: "書き出しが 5 秒たっても始まらなかった",
    },
    {
      name: "生成中の exported",
      start: () => {
        const s = shown();
        s.core.generate(params(2));
        return s;
      },
      emit: exported,
      error: "生成が 5 秒たっても始まらなかった",
    },
  ])("種類の違う応答（$name）は捨てる", ({ start, emit, error }) => {
    const { core } = start();
    emit();
    expect(saveFile).not.toHaveBeenCalled();
    expect(workers()).toHaveLength(1);
    vi.advanceTimersByTime(5000);
    expect(workers()).toHaveLength(2);
    expect(lines(core.exportError.value ?? core.error.value)).toContain(error);
    expect(core.exporting.value).toBeUndefined();
  });

  it("id の違う exported は捨てる", () => {
    const { core } = exporting();
    last().emit({ kind: "exported", id: lastSent().id - 1, data, memoryBytes });
    expect(saveFile).not.toHaveBeenCalled();
    expect(core.exporting.value).toBe("ring.stl");
    exported();
    expect(saveFile).toHaveBeenCalledTimes(1);
  });
});

const withText = (text: string, textMm = 10) => ({ ...params(1), text, textMm });
const fontSet = (offset = 0) => last().emit({ kind: "font-set", id: lastSent().id + offset });
const sentFonts = () => last().posted.map((m) => m.font);

describe("文字とフォント", () => {
  const [fontA, fontB, ring] = [new Uint8Array([1]), new Uint8Array([1]), new Uint8Array([2])];
  // フォント A を渡して、結果まで受け取った
  function shown() {
    const core = ready();
    core.generate(withText("あ"), undefined, fontA);
    fontSet();
    finish();
    return core;
  }

  it.each([
    {
      name: "文字とフォントがあれば、どちらも渡す",
      text: "か\u3099",
      font: fontA,
      json: { text: "\u304C", textMm: 10 },
      wantFont: fontA,
      omitted: false,
    },
    {
      name: "文字があってフォントがなければ、文字を抜く",
      text: "あ",
      font: undefined,
      json: {},
      wantFont: undefined,
      omitted: true,
    },
    {
      name: "空白だけなら、フォントも渡さない",
      text: " \n",
      font: fontA,
      json: {},
      wantFont: undefined,
      omitted: false,
    },
    { name: "文字もフォントもない", text: "", font: undefined, json: {}, omitted: false },
  ])("$name", ({ text, font, json, wantFont, omitted }) => {
    const core = ready();
    expect(core.textOmitted.value).toBe(false);
    core.generate(withText(text), ring, font);
    expect(JSON.parse(lastSent().paramsJSON)).toStrictEqual({ widthMm: 1, heightMm: 100, ...json });
    expect(lastSent().logo).toBe(ring);
    expect(lastSent().font).toBe(wantFont);
    expect(core.textOmitted.value).toBe(omitted);
    finish();
    expect(core.result.value).toBe(result);
    // 文字を抜いたファイルは保存させない
    expect(core.current.value).toBe(!omitted);
    expect(core.exportable.value).toBe(!omitted);
    core.exportFile("stl");
    expect(core.exporting.value).toBe(omitted ? undefined : "plate.stl");
  });

  it("フォントが届くか文字を消すと、書き出せるように戻る", () => {
    const core = ready();
    core.generate(withText("あ"));
    finish();
    core.generate(withText("あ"), undefined, fontA);
    expect(core.exportable.value).toBe(false);
    finish();
    expect(core.exportable.value).toBe(true);
    core.generate(withText("あ"));
    finish();
    expect(core.exportable.value).toBe(false);
    core.generate(withText(""));
    finish();
    expect(core.exportable.value).toBe(true);
  });

  it("渡し済みのフォントは付けず、替えたときと、書き出しも同じに扱う", () => {
    const core = shown();
    core.generate(withText("い"), undefined, fontA);
    finish();
    core.exportFile("stl");
    last().emit({ kind: "exported", id: lastSent().id, data: new Uint8Array(1), memoryBytes });
    expect(sentFonts()).toStrictEqual([fontA, undefined, undefined]);
    expect(last().posted.every((m) => JSON.parse(m.paramsJSON).text)).toBe(true);

    // 中身が同じでも、別の配列なら別のフォント
    core.generate(withText("い"), undefined, fontB);
    expect(core.current.value).toBe(false);
    expect(lastSent().font).toBe(fontB);
    fontSet();
    finish();
    core.generate(withText("い"), undefined, fontA);
    expect(lastSent().font).toBe(fontA);
  });

  it("文字を消してから戻しても、渡し済みのフォントは付けない", () => {
    const core = shown();
    core.generate(withText(""));
    finish();
    core.generate(withText("い"), undefined, fontA);
    expect(sentFonts()).toStrictEqual([fontA, undefined, undefined]);
  });

  it("コアが受け取らなければ、前のフォントを渡し済みのままにし、次も付ける", () => {
    const core = shown();
    core.generate(withText("あ"), undefined, fontB);
    inputError();
    core.generate(withText("い"), undefined, fontB);
    expect(lastSent().font).toBe(fontB);
    inputError();
    core.generate(withText("い"), undefined, fontA);
    expect(lastSent().font).toBeUndefined();
  });

  it("受け取ったあとの入力エラーなら、次は付けない", () => {
    const core = ready();
    core.generate(withText("あ", 0), undefined, fontA);
    fontSet();
    inputError();
    core.generate(withText("あ"), undefined, fontA);
    expect(lastSent().font).toBeUndefined();
  });

  it.each([-1, 1])("id が %i ずれた知らせでは、渡し済みにしない", (offset) => {
    const core = ready();
    core.generate(withText("あ"), undefined, fontA);
    fontSet(offset);
    finish();
    core.generate(withText("い"), undefined, fontA);
    expect(lastSent().font).toBe(fontA);
  });

  it("要求を終えたあとの知らせは捨てる", () => {
    const core = ready();
    core.generate(withText("あ"), undefined, fontA);
    finish();
    fontSet();
    expect(core.fatal.value).toBeUndefined();
    core.generate(withText("い"), undefined, fontA);
    expect(lastSent().font).toBe(fontA);
  });

  it.each([
    {
      name: "panic",
      restart: (core: ReturnType<typeof useCore>) => {
        core.generate(withText("い"), undefined, fontA);
        last().emit({ kind: "panic", id: lastSent().id, message: "x" });
      },
    },
    {
      name: "時間切れ",
      restart: (core: ReturnType<typeof useCore>) => {
        core.generate(withText("い"), undefined, fontA);
        started();
        vi.advanceTimersByTime(10_000);
      },
    },
    {
      name: "メモリの上限",
      restart: (core: ReturnType<typeof useCore>) => {
        core.generate(withText("い"), undefined, fontA);
        finish(512 * 1024 * 1024 + 1);
      },
    },
    {
      name: "書き出しの失敗",
      restart: (core: ReturnType<typeof useCore>) => {
        core.exportFile("stl");
        last().emit({ kind: "panic", id: lastSent().id, message: "x" });
      },
    },
  ])("$name で作り直したら、また付ける", ({ restart }) => {
    const core = shown();
    restart(core);
    expect(workers()).toHaveLength(2);
    last().emit({ kind: "ready", version: "v" });
    core.generate(withText("う"), undefined, fontA);
    expect(sentFonts()).toStrictEqual([fontA]);
  });

  it.each([
    { name: "同じフォントなら送らない", font: fontA, want: [] },
    { name: "フォントを替えたら送る", font: fontB, want: [true] },
  ])("落ちたあと、作り直しを待つあいだに$name", ({ font, want }) => {
    const core = ready();
    core.generate(withText("あ"), undefined, fontA);
    last().emit({ kind: "panic", id: lastSent().id, message: "x" });
    core.generate(withText("あ"), undefined, font);
    last().emit({ kind: "ready", version: "v" });
    // 中身は同じなので、配列そのもので見分ける
    expect(sentFonts().map((f) => f === font)).toStrictEqual(want);
  });

  it("書き出し中にフォントを替えても、押した時点のフォントで作る", () => {
    const core = shown();
    core.generate(withText("い"), undefined, fontB);
    fontSet();
    finish();
    core.exportFile("stl");
    core.generate(withText("い"), undefined, fontA);
    expect(lastSent()).toMatchObject({ kind: "export" });
    expect(lastSent().font).toBeUndefined();
    last().emit({ kind: "exported", id: lastSent().id, data: new Uint8Array(1), memoryBytes });
    expect(lastSent()).toMatchObject({ kind: "generate" });
    expect(lastSent().font).toBe(fontA);
  });
});
