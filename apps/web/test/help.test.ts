// @vitest-environment happy-dom

import { flushPromises, mount } from "@vue/test-utils";
import { ElDrawer, ElPopover } from "element-plus";
import { afterEach, describe, expect, it, vi } from "vitest";

import HelpDrawer from "../src/components/HelpDrawer.vue";
import HelpTip from "../src/components/HelpTip.vue";
import { helpTopics } from "../src/content/helpTopics";
import { fonts } from "../src/model/font";
import { track, unmountAll } from "./support/mounted.ts";
import { readRepoFile } from "./support/repo-root.ts";

const topics = Object.values(helpTopics);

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

// Element Plus もキーを見張り続けるので、この部品のものを名前で選ぶ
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

  // 3D の操作は、出来事をほかへ伝えない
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

  it.each(["閉じた", "消えた"])("%sあとは、押した所もキーも見張らない", async (how) => {
    const live = new Map<unknown, string>();
    const { addEventListener, removeEventListener } = document;
    vi.spyOn(document, "addEventListener").mockImplementation((type, listener, capture) => {
      if (own(listener)) {
        live.set(listener, `${type} ${String(capture)}`);
      }
      addEventListener.call(document, type, listener, capture);
    });
    vi.spyOn(document, "removeEventListener").mockImplementation((type, listener, capture) => {
      // ブラウザと同じく、capture まで同じものだけを外す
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

async function openDrawer() {
  const wrapper = track(mount(HelpDrawer, { props: { open: true }, attachTo: document.body }));
  await flushPromises();
  const sections = [...document.querySelectorAll<HTMLElement>(".el-collapse-item")];
  const heads = sections.map((s) => s.querySelector<HTMLElement>("[role=button]"));
  const opened = () =>
    heads.filter((h) => h?.getAttribute("aria-expanded") === "true").map((h) => h?.textContent);
  const press = (title: string) => heads.find((h) => h?.textContent === title)?.click();
  return { wrapper, sections, heads, opened, press };
}

describe("ヘルプの引き出し", () => {
  it("すべての項目を畳んで並べ、このツールについてだけを開いておく", async () => {
    const { sections, heads, opened } = await openDrawer();
    expect(heads.map((h) => h?.textContent)).toStrictEqual(topics.map(({ title }) => title));
    expect(opened()).toStrictEqual([helpTopics.about.title]);
    expect(
      [...(sections[0]?.querySelectorAll("li") ?? [])].map((l) => l.textContent),
    ).toStrictEqual(helpTopics.gcode.lines);
  });

  const { about, color, size } = helpTopics;

  it.each([
    { name: "別の項目を押すと、前の項目を閉じる", presses: [color], want: [color] },
    { name: "続けて押しても、開くのは 1 つだけ", presses: [color, size], want: [size] },
    { name: "最初の項目をもう一度押すと、すべて閉じる", presses: [about], want: [] },
    { name: "開いた項目をもう一度押すと、すべて閉じる", presses: [color, color], want: [] },
    { name: "閉じた項目も、また開ける", presses: [about, about], want: [about] },
  ])("$name。引き出しを閉じて開き直しても変わらない", async ({ presses, want }) => {
    const { wrapper, opened, press } = await openDrawer();
    for (const { title } of presses) {
      press(title);
    }
    await flushPromises();
    const titles = want.map(({ title }) => title);
    expect(opened()).toStrictEqual(titles);
    await wrapper.setProps({ open: false });
    await flushPromises();
    await wrapper.setProps({ open: true });
    await flushPromises();
    expect(opened()).toStrictEqual(titles);
  });

  it("ライセンスは最後の項目の中、問い合わせ先は外に置き、どれも別のタブで開ける", async () => {
    const { sections } = await openDrawer();
    expect(
      [...document.querySelectorAll("a")].map((a) => [
        a.closest(".el-collapse-item"),
        a.textContent?.trim(),
        a.getAttribute("href"),
        a.target,
      ]),
    ).toStrictEqual([
      [
        sections.at(-1),
        "使用しているソフトウェアのライセンス",
        "/THIRD_PARTY_LICENSES.txt",
        "_blank",
      ],
      ...Object.values(fonts).map(({ label, url }) => [
        sections.at(-1),
        `${label} のライセンス`,
        url.replace(/\.\w+$/u, "-OFL.txt"),
        "_blank",
      ]),
      [null, "X（@rymiyamoto129）", "https://x.com/rymiyamoto129", "_blank"],
      [
        null,
        "不具合の報告・要望（GitHub）",
        "https://github.com/rymiyamoto/plate-forge/issues/new/choose?build=2026-12-27%EF%BC%88e6c5879%EF%BC%89",
        "_blank",
      ],
      [null, "ソースコード（GitHub）", "https://github.com/rymiyamoto/plate-forge", "_blank"],
    ]);
  });

  it("問い合わせ先は、見出しを付けて項目の下に、更新の日とコミットは一番下に置く", async () => {
    await openDrawer();
    const contact = document.querySelector(".el-collapse")?.nextElementSibling;
    expect(contact?.querySelector("h3")?.textContent).toBe("お問い合わせ");
    expect([...(contact?.querySelectorAll("a") ?? [])].map((a) => a.rel)).toStrictEqual(
      Array.from({ length: 3 }, () => "noopener noreferrer"),
    );
    const updated = contact?.nextElementSibling;
    expect(updated?.textContent).toBe("更新 2026-12-27（e6c5879）");
    expect(updated?.nextElementSibling).toBeNull();
  });

  it("不具合の報告のリンクが値を渡す欄は、どれも書式にある", async () => {
    await openDrawer();
    const link = document.querySelector<HTMLAnchorElement>('a[href*="/issues/new/"]');
    const names = [...new URL(link?.href ?? "").searchParams.keys()];
    const form = readRepoFile(".github/ISSUE_TEMPLATE/bug_report.yml");
    const ids = [...form.matchAll(/^ {4}id: (?<id>\S+)$/gmu)].map((m) => m.groups?.["id"]);
    expect(names).not.toStrictEqual([]);
    expect(ids).toStrictEqual(expect.arrayContaining(names));
  });

  it("閉じるよう頼まれたら知らせる", async () => {
    const { wrapper } = await openDrawer();
    wrapper.getComponent(ElDrawer).vm.$emit("update:modelValue", false);
    expect(wrapper.emitted("close")).toHaveLength(1);
  });
});

describe("ヘルプの中身", () => {
  // 前の画面にあった案内を落とさない
  it.each([
    {
      topic: "gcode",
      words: ["積層変更時のG-code", "末尾", "削除せずに", "追加した行だけを削除する"],
    },
    { topic: "gcode", words: ["積層ピッチと1層目の高さは、Bambu Studio の設定と同じ"] },
    { topic: "stand", words: ["別に印刷する", "短い側を手前", "印刷の前に削除する"] },
    { topic: "printer", words: ["AMS での実際の印刷は、まだ確認していない"] },
    { topic: "printer", words: ["サイズを変えていなければ中になる"] },
    { topic: "printer", words: ["A キー（全てをレイアウト）", "プライムタワー"] },
    { topic: "printer", words: ["「その他」タブ", "「有効化」をオフ", "中か小", "仕上がりが少し"] },
    { topic: "size", words: ["A1 mini で印刷できるほぼ最大のサイズ", "180 mm 四方", "170 mm"] },
    { topic: "size", words: ["多色（AMS）の最初のサイズは中", "プライムタワーをオフにする"] },
    { topic: "color", words: ["STL・3MF）には含まれない"] },
    { topic: "area", words: ["自動", "濃い部分", "背景以外"] },
  ] as const)("$topic に $words がある", ({ topic, words }) => {
    for (const word of words) {
      expect(helpTopics[topic].lines.join("\n")).toContain(word);
    }
  });

  it.each(topics)("「$title」は、1 行に 1 つのことを句点なしで書く", ({ title, lines }) => {
    expect(title).not.toBe("");
    expect(lines).not.toStrictEqual([]);
    expect(lines).not.toContain("");
    expect(lines.join("")).not.toContain("。");
  });
});
