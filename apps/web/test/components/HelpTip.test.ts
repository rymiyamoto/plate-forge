// @vitest-environment happy-dom

import { flushPromises, mount } from "@vue/test-utils";
import { ElPopover } from "element-plus";
import { afterEach, describe, expect, it, vi } from "vitest";

import HelpTip from "../../src/components/HelpTip.vue";
import { helpTopics } from "../../src/content/helpTopics";
import { track, unmountAll } from "../support/mounted.ts";

afterEach(() => {
  vi.restoreAllMocks();
  unmountAll();
});

async function openTip() {
  const outside = document.createElement("canvas");
  document.body.replaceChildren(outside);
  const wrapper = track(
    mount(HelpTip, {
      props: { topic: "color", label: "色" },
      slots: { default: "図" },
      attachTo: document.body,
    }),
  );
  const button = wrapper.get("button");
  const isOpen = () => button.attributes("aria-expanded") === "true";
  expect(isOpen()).toBe(false);
  const press = async (want: boolean) => {
    button.element.click();
    // ElPopover は、開け閉めを次のタイマーまで遅らせる
    await vi.waitFor(() => expect(isOpen()).toBe(want));
  };
  await press(true);
  return { wrapper, button, press, isOpen, outside };
}

const tip = () => document.querySelector<HTMLElement>(".help-tip");

const fire = async (target: EventTarget, event: Event) => {
  target.dispatchEvent(event);
  await flushPromises();
};

const down = () => new Event("pointerdown", { bubbles: true });

// Element Plus もキーを監視し続けるので、この部品のものを名前で選ぶ
const own = (listener: unknown) =>
  typeof listener === "function" && /^on(?:PointerDown|KeyDown)$/u.test(listener.name);

describe("吹き出し", () => {
  it("押すと、名前の付いた説明を 1 行ずつ出し、渡した図を添える", async () => {
    const { button } = await openTip();
    expect(button.attributes("aria-label")).toBe("色のヘルプ");
    expect(tip()?.querySelector("b")?.textContent).toBe(helpTopics.color.title);
    expect([...(tip()?.querySelectorAll("li") ?? [])].map((l) => l.textContent)).toStrictEqual(
      helpTopics.color.lines,
    );
    expect(tip()?.textContent).toContain("図");
  });

  // 3D の上では click が起きない
  it("3D など、外側を押し始めただけで閉じる", async () => {
    const { isOpen, outside } = await openTip();
    await fire(outside, down());
    expect(isOpen()).toBe(false);
  });

  it("中を押しても閉じず、もう一度ボタンを押すと閉じる", async () => {
    const { isOpen, button, press } = await openTip();
    await fire(tip()?.querySelector("li") ?? document, down());
    expect(isOpen()).toBe(true);
    await fire(button.element, down());
    expect(isOpen()).toBe(true);
    await press(false);
  });

  it.each([
    { key: "Escape", open: false },
    { key: "a", open: true },
  ])("$key を押したあと、開いているのは $open", async ({ key, open }) => {
    const { isOpen } = await openTip();
    await fire(document.body, new KeyboardEvent("keydown", { key, bubbles: true }));
    expect(isOpen()).toBe(open);
  });

  // 3D の操作は、イベントを伝播させない
  it.each([
    { name: "押し始め", event: down },
    {
      name: "Esc",
      event: () => new KeyboardEvent("keydown", { key: "Escape", bubbles: true }),
    },
  ])("伝播を止める所での$nameでも閉じる", async ({ event }) => {
    const { isOpen, outside } = await openTip();
    outside.addEventListener(event().type, (e) => e.stopPropagation());
    await fire(outside, event());
    expect(isOpen()).toBe(false);
  });

  it.each(["閉じた", "消えた"])("%sあとは、押した所もキーも監視しない", async (how) => {
    const live = new Map<unknown, string>();
    const { addEventListener, removeEventListener } = document;
    vi.spyOn(document, "addEventListener").mockImplementation((type, listener, capture) => {
      if (own(listener)) {
        live.set(listener, `${type} ${String(capture)}`);
      }
      addEventListener.call(document, type, listener, capture);
    });
    vi.spyOn(document, "removeEventListener").mockImplementation((type, listener, capture) => {
      // ブラウザと同じく、capture まで一致するリスナーだけを外す
      if (live.get(listener) === `${type} ${String(capture)}`) {
        live.delete(listener);
      }
      removeEventListener.call(document, type, listener, capture);
    });
    const { wrapper, press, outside } = await openTip();
    expect(live.size).toBe(2);
    if (how === "閉じた") {
      await press(false);
    } else {
      wrapper.unmount();
    }
    expect(live.size).toBe(0);
    const closest = vi.spyOn(outside, "closest");
    await fire(outside, down());
    expect(closest).not.toHaveBeenCalled();
  });

  it("画面の端から離して置く", async () => {
    const { wrapper } = await openTip();
    expect(wrapper.getComponent(ElPopover).props("popperOptions")).toStrictEqual({
      modifiers: [{ name: "preventOverflow", options: { padding: 12, altAxis: true } }],
    });
  });
});
