// @vitest-environment happy-dom

import { config, flushPromises, mount } from "@vue/test-utils";
import { ElDrawer } from "element-plus";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { nextTick } from "vue";

import NumberPicker from "../../src/components/NumberPicker.vue";
import { rangeOf } from "../../src/model/plateRange";
import type { NumberKey } from "../../src/model/plateRange";

const rowPx = 44;

function get<T extends HTMLElement>(selector: string): T {
  const el = document.querySelector<T>(selector);
  if (!el) {
    throw new Error(`${selector} がない`);
  }
  return el;
}

const wheel = () => get("[role=listbox]");
const options = () => [...wheel().querySelectorAll<HTMLElement>("[role=option]")];
const selected = () =>
  options()
    .filter((o) => o.getAttribute("aria-selected") === "true")
    .map((o) => o.textContent?.trim());
const input = () => get<HTMLInputElement>(".typing input");

async function click(text: string) {
  const button = [...document.querySelectorAll("button")].find(
    (b) => b.textContent?.trim() === text,
  );
  if (!button) {
    throw new Error(`「${text}」のボタンがない`);
  }
  button.click();
  await flushPromises();
}

async function type(text: string) {
  input().value = text;
  input().dispatchEvent(new Event("input"));
  await flushPromises();
}

function scroll(row: number) {
  wheel().scrollTop = row * rowPx;
  wheel().dispatchEvent(new Event("scroll"));
}

// 指でスクロールする
function swipe(row: number) {
  wheel().dispatchEvent(new Event("touchstart"));
  scroll(row);
}

// 押した行へは、ブラウザがなめらかにスクロールする。通り過ぎる行の位置で止めて見る
function glide(row: number) {
  scroll(row);
  vi.advanceTimersByTime(200);
}

async function key(name: string) {
  const event = new KeyboardEvent("keydown", { key: name, cancelable: true });
  wheel().dispatchEvent(event);
  await nextTick();
  return event.defaultPrevented;
}

async function setup(modelValue: number, of: NumberKey = "baseMm", tab = false) {
  const wrapper = mount(NumberPicker, {
    props: {
      modelValue,
      label: "土台の厚さ",
      range: rangeOf(of, tab),
      tip: "おすすめ 2.4〜3.0",
      "onUpdate:modelValue": (mm: number) => wrapper.setProps({ modelValue: mm }),
    },
    attachTo: document.body,
  });
  const drawer = wrapper.getComponent(ElDrawer);
  const opener = wrapper.get("button");
  await opener.trigger("click");
  await flushPromises();
  drawer.vm.$emit("open");
  await flushPromises();
  const changes = () => (wrapper.emitted("update:modelValue") ?? []).flat();
  // 開く動きが終わった
  const settleOpen = async () => {
    drawer.vm.$emit("opened");
    await flushPromises();
  };
  return { wrapper, drawer, opener, changes, settleOpen, isOpen: () => drawer.props("modelValue") };
}

beforeEach(() => vi.useFakeTimers({ toFake: ["setTimeout", "clearTimeout"] }));

afterEach(() => {
  config.global.stubs.transition = true;
  document.body.innerHTML = "";
  vi.useRealTimers();
});

describe("一覧", () => {
  it("押すといまの値を真ん中にして開き、おすすめを目立たせる", async () => {
    const { opener, changes } = await setup(2.6);
    expect(opener.text()).toBe("2.6");
    expect(opener.attributes("aria-label")).toBe("土台の厚さ 2.6 mm を変更");
    expect(wheel().getAttribute("aria-label")).toBe("土台の厚さ (mm)");
    expect(options()).toHaveLength(26);
    expect(selected()).toStrictEqual(["2.6"]);
    expect(wheel().getAttribute("aria-activedescendant")).toBe(options()[8]?.id);
    expect(wheel().scrollTop).toBe(8 * rowPx);
    expect(
      options()
        .filter((o) => o.classList.contains("good"))
        .map((o) => o.textContent?.trim()),
    ).toStrictEqual(["2.4", "2.6", "2.8", "3.0"]);
    expect(get(".el-drawer__header").textContent).toContain("おすすめ 2.4〜3.0");
    expect(changes()).toStrictEqual([]);
  });

  it("開く動きの途中に触れずに動いたスクロールは、値にせず、開ききったら戻す", async () => {
    const { changes, settleOpen } = await setup(2.6);
    glide(0);
    expect(changes()).toStrictEqual([]);
    await settleOpen();
    expect(wheel().scrollTop).toBe(8 * rowPx);
  });

  it.each(["touchstart", "wheel"])(
    "開ききる前に %s のあとにスクロールしたら、開ききっても位置を戻さず、止まった所の値にする",
    async (event) => {
      const { changes, settleOpen } = await setup(2.6);
      wheel().dispatchEvent(new Event(event));
      scroll(4);
      await settleOpen();
      expect(wheel().scrollTop).toBe(4 * rowPx);
      scroll(3);
      vi.advanceTimersByTime(120);
      expect(changes()).toStrictEqual([1.6]);
    },
  );

  it("スクロールが止まったら、真ん中に近い値を知らせる", async () => {
    const { changes, settleOpen } = await setup(2.6);
    await settleOpen();
    swipe(3);
    vi.advanceTimersByTime(119);
    swipe(9.4);
    vi.advanceTimersByTime(119);
    expect(changes()).toStrictEqual([]);
    vi.advanceTimersByTime(1);
    expect(changes()).toStrictEqual([2.8]);
    await nextTick();
    swipe(9);
    vi.advanceTimersByTime(120);
    expect(changes()).toStrictEqual([2.8]);
  });

  it.each([
    { key: "ArrowUp", want: 2.4 },
    { key: "ArrowDown", want: 2.8 },
    { key: "PageUp", want: 1.6 },
    { key: "PageDown", want: 3.6 },
    { key: "Home", want: 1 },
    { key: "End", want: 6 },
  ])("$key で $want にし、ページは動かさない", async ({ key: name, want }) => {
    const { changes } = await setup(2.6);
    const scrollTo = vi.spyOn(wheel(), "scrollTo");
    await expect(key(name)).resolves.toBe(true);
    expect(changes()).toStrictEqual([want]);
    expect(selected()).toStrictEqual([want.toFixed(1)]);
    expect(scrollTo).toHaveBeenCalledWith({
      top: Math.round((want - 1) / 0.2) * rowPx,
      behavior: "instant",
    });
  });

  it.each([
    { from: 1, key: "PageUp", want: 1 },
    { from: 1.2, key: "PageUp", want: 1 },
    { from: 5.8, key: "PageDown", want: 6 },
    { from: 6, key: "ArrowDown", want: 6 },
  ])("$from で $key を押しても、端の $want で止まる", async ({ from, key: name, want }) => {
    const { wrapper } = await setup(from);
    await key(name);
    expect(wrapper.props("modelValue")).toBe(want);
  });

  it("ほかのキーは、ブラウザに任せる", async () => {
    const { changes } = await setup(2.6);
    await expect(key("Tab")).resolves.toBe(false);
    expect(changes()).toStrictEqual([]);
  });

  it("値を押すと選び、すき間を押しても変えない", async () => {
    const { changes, settleOpen } = await setup(2.6);
    await settleOpen();
    const scrollTo = vi.spyOn(wheel(), "scrollTo");
    wheel().click();
    expect(changes()).toStrictEqual([]);
    options()[2]?.click();
    expect(changes()).toStrictEqual([1.4]);
    expect(scrollTo).toHaveBeenCalledWith({ top: 2 * rowPx, behavior: "smooth" });
  });

  it("開ききる前に押した値は、なめらかにスクロールさせず、開ききっても残る", async () => {
    const { changes, settleOpen } = await setup(2.6);
    const scrollTo = vi.spyOn(wheel(), "scrollTo").mockReturnValue();
    options()[10]?.click();
    expect(scrollTo).toHaveBeenCalledWith({ top: 10 * rowPx, behavior: "instant" });
    await settleOpen();
    expect(wheel().scrollTop).toBe(10 * rowPx);
    expect(changes()).toStrictEqual([3]);
    expect(selected()).toStrictEqual(["3.0"]);
  });

  it.each([
    { name: "開いた直後", act: () => Promise.resolve(), row: 8, want: [] },
    {
      name: "行を押したあと",
      act: () => Promise.resolve(options()[20]?.click()),
      row: 20,
      want: [5],
    },
    {
      name: "いまの行を押したあと",
      act: () => Promise.resolve(options()[8]?.click()),
      row: 8,
      want: [2.6],
    },
    { name: "キーのあと", act: () => key("End"), row: 25, want: [6] },
  ])("$name、行き過ぎて止まっても値は変えず、位置を合わせ直す", async ({ act, row, want }) => {
    const { changes, settleOpen } = await setup(2.6);
    await settleOpen();
    vi.spyOn(wheel(), "scrollTo").mockReturnValue();
    await act();
    await nextTick();
    glide(12);
    expect(wheel().scrollTop).toBe(row * rowPx);
    // 合わせ直したあとも、触れるまでは値にしない
    glide(row - 2);
    expect(wheel().scrollTop).toBe(row * rowPx);
    expect(changes()).toStrictEqual(want);
    swipe(3);
    vi.advanceTimersByTime(120);
    expect(changes()).toStrictEqual([...want, 1.6]);
  });

  it("1 画素に満たないずれは、合わせ直さない", async () => {
    const { settleOpen } = await setup(2.6);
    await settleOpen();
    glide(8 + 0.9 / rowPx);
    expect(wheel().scrollTop).toBeCloseTo(8 * rowPx + 0.9);
    glide(8 + 1 / rowPx);
    expect(wheel().scrollTop).toBe(8 * rowPx);
  });

  it.each(["完了", "キーボードで入力"])(
    "押した行へスクロールしている途中に「%s」を押しても、押した値のまま",
    async (text) => {
      const { changes, settleOpen, drawer } = await setup(2.6);
      await settleOpen();
      vi.spyOn(wheel(), "scrollTo").mockReturnValue();
      // 指でスクロールした勢いが残っているうちに押す
      swipe(7);
      options()[20]?.click();
      await nextTick();
      expect(vi.getTimerCount()).toBe(0);
      scroll(15);
      await click(text);
      drawer.vm.$emit("close");
      vi.advanceTimersByTime(1000);
      expect(changes()).toStrictEqual([5]);
    },
  );

  it.each(["touchstart", "wheel"])(
    "スクロールしている途中でも、%s のあとは止まった所を選ぶ",
    async (event) => {
      const { changes, settleOpen } = await setup(2.6);
      await settleOpen();
      vi.spyOn(wheel(), "scrollTo").mockReturnValue();
      options()[20]?.click();
      await nextTick();
      scroll(15);
      wheel().dispatchEvent(new Event(event));
      glide(3);
      expect(changes()).toStrictEqual([5, 1.6]);
    },
  );

  it("開き直すと、変えた値を真ん中にし、開く途中のスクロールは値にしない", async () => {
    const { changes, settleOpen, opener, drawer, wrapper } = await setup(2.5);
    await settleOpen();
    await wrapper.setProps({ modelValue: 3.3 });
    await click("完了");
    await opener.trigger("click");
    drawer.vm.$emit("open");
    await flushPromises();
    // 刻みから外れた前の値は消え、いまの値が混ざる
    expect(options().map((o) => o.textContent?.trim())).not.toContain("2.5");
    expect(selected()).toStrictEqual(["3.3"]);
    expect(wheel().scrollTop).toBe(12 * rowPx);
    glide(0);
    expect(changes()).toStrictEqual([]);
    await settleOpen();
    expect(wheel().scrollTop).toBe(12 * rowPx);
  });

  it.each([
    { name: "刻みから外れた値", value: 2.5, of: "baseMm" as const, want: "2.5" },
    { name: "上限を超えた値", value: 180, of: "heightMm" as const, want: "180" },
  ])("$name も、開いて閉じただけでは変えない", async ({ value, of, want }) => {
    const { changes, settleOpen, isOpen } = await setup(value, of, true);
    await settleOpen();
    expect(selected()).toStrictEqual([want]);
    await click("完了");
    expect(isOpen()).toBe(false);
    expect(changes()).toStrictEqual([]);
  });

  it("止まりきる前に閉じても、真ん中の値にする", async () => {
    const { changes, settleOpen, drawer } = await setup(2.6);
    await settleOpen();
    swipe(0);
    drawer.vm.$emit("close");
    expect(changes()).toStrictEqual([1]);
    vi.advanceTimersByTime(1000);
    expect(changes()).toStrictEqual([1]);
  });

  it.each([
    { name: "完了", close: () => click("完了") },
    {
      name: "外側",
      close: () => {
        const mask = get(".number-sheet");
        for (const name of ["mousedown", "mouseup", "click"]) {
          mask.dispatchEvent(new MouseEvent(name, { bubbles: true }));
        }
        return flushPromises();
      },
    },
    {
      name: "Esc",
      close: () => {
        document.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", code: "Escape" }));
        return flushPromises();
      },
    },
  ])("$name で閉じ始めたあとは、スクロールしても、触れても、値を変えない", async ({ close }) => {
    // 閉じる動きのイベントは、transition を差し替えたままだと起きない
    config.global.stubs.transition = false;
    const { changes, settleOpen, drawer } = await setup(2.6);
    await settleOpen();
    swipe(13);
    await close();
    expect(drawer.emitted("close")).toHaveLength(1);
    expect(changes()).toStrictEqual([3.6]);
    glide(0);
    swipe(0);
    vi.advanceTimersByTime(1000);
    expect(changes()).toStrictEqual([3.6]);
  });
});

describe("打ち込み", () => {
  it.each([
    { of: "baseMm" as const, value: 2.6, mode: "decimal", range: "1〜6 mm" },
    { of: "widthMm" as const, value: 160, mode: "numeric", range: "20〜180 mm" },
  ])("$of はいまの値から始め、範囲を出す", async ({ of, value, mode, range }) => {
    await setup(value, of);
    await click("キーボードで入力");
    expect(input().value).toBe(String(value));
    expect(input().inputMode).toBe(mode);
    expect(input().getAttribute("aria-label")).toBe("土台の厚さ (mm)");
    expect(get(".typing p").textContent?.trim()).toBe(range);
    expect(document.querySelector("[role=listbox]")).toBeNull();
  });

  it("完了で決め、それまでは知らせない", async () => {
    const { changes, isOpen, opener } = await setup(2.6);
    await click("キーボードで入力");
    await type("３．１");
    expect(changes()).toStrictEqual([]);
    await click("完了");
    expect(changes()).toStrictEqual([3.1]);
    expect(isOpen()).toBe(false);
    expect(opener.text()).toBe("3.1");
  });

  it("Enter でも決める", async () => {
    const { changes, isOpen } = await setup(2.6);
    await click("キーボードで入力");
    await type("4");
    input().dispatchEvent(new KeyboardEvent("keyup", { key: "Enter" }));
    await flushPromises();
    expect(changes()).toStrictEqual([4]);
    expect(isOpen()).toBe(false);
  });

  it("受け付けない値なら理由を出し、完了では閉じず、外を押して閉じたら元の値のまま", async () => {
    const { changes, isOpen, drawer, opener } = await setup(2.6);
    await click("キーボードで入力");
    await type("9");
    const problem = get(".typing p");
    expect(problem.textContent?.trim()).toBe("1〜6 mm で入力してください");
    expect(problem.classList.contains("bad")).toBe(true);
    expect(input().getAttribute("aria-invalid")).toBe("true");
    expect(input().getAttribute("aria-describedby")).toBe(problem.id);
    await click("完了");
    expect(isOpen()).toBe(true);
    drawer.vm.$emit("close");
    drawer.vm.$emit("update:modelValue", false);
    await flushPromises();
    expect(changes()).toStrictEqual([]);
    expect(opener.text()).toBe("2.6");
    // 開き直すと、一覧から始まる
    await opener.trigger("click");
    expect(selected()).toStrictEqual(["2.6"]);
  });

  it.each([
    { typed: "3.3", changed: [3.3], shown: "3.3" },
    { typed: "99", changed: [], shown: "2.6" },
  ])("$typed と打って一覧に戻ると $shown を選んでいる", async ({ typed, changed, shown }) => {
    const { changes } = await setup(2.6);
    await click("キーボードで入力");
    await type(typed);
    await click("一覧から選択");
    expect(changes()).toStrictEqual(changed);
    expect(selected()).toStrictEqual([shown]);
    expect(wheel().scrollTop).toBe(
      options().findIndex((o) => o.getAttribute("aria-selected") === "true") * rowPx,
    );
  });

  it("止まりきる前に切り替えたら、真ん中の値から打つ", async () => {
    const { changes, settleOpen } = await setup(2.6);
    await settleOpen();
    swipe(1);
    await click("キーボードで入力");
    expect(changes()).toStrictEqual([1.2]);
    expect(input().value).toBe("1.2");
  });
});
