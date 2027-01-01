// @vitest-environment happy-dom

import { flushPromises, mount } from "@vue/test-utils";
import { ElDrawer } from "element-plus";
import { afterEach, describe, expect, it } from "vitest";

import HelpDrawer from "../../src/components/HelpDrawer.vue";
import { helpTopics } from "../../src/content/helpTopics";
import { fonts } from "../../src/model/font";
import { track, unmountAll } from "../support/mounted.ts";
import { readRepoFile } from "../support/repo-root.ts";

const topics = Object.values(helpTopics);

afterEach(() => {
  unmountAll();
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
