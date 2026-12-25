// @vitest-environment happy-dom

import { mount } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";

import LogoPicker from "../src/components/LogoPicker.vue";
import type { LogoArea } from "../src/model/plate";

interface Props {
  name?: string | undefined;
  reading?: string | undefined;
  error?: string | undefined;
  area?: LogoArea | undefined;
}

function setup({ name, reading, error, area }: Props = {}) {
  return mount(LogoPicker, { props: { name, reading, error, area }, attachTo: document.body });
}

describe("表示", () => {
  it.each([
    { props: {}, status: "選んでいません", clear: false },
    { props: { name: "a.svg" }, status: "a.svg", clear: true },
    { props: { reading: "b.svg" }, status: "b.svg を読み込んでいます…", clear: true },
    {
      props: { name: "a.svg", reading: "b.svg" },
      status: "b.svg を読み込んでいます…",
      clear: true,
    },
  ])("$props なら「$status」、外すボタンは $clear", ({ props, status, clear }) => {
    const wrapper = setup(props);
    expect(wrapper.get("legend").text()).toBe("ロゴ（SVG・PNG・JPG）");
    expect(wrapper.get("[role=status]").text()).toBe(status);
    expect(wrapper.findAll("button").map((b) => b.text())).toStrictEqual(
      clear ? ["ファイルを選ぶ", "ロゴを外す"] : ["ファイルを選ぶ"],
    );
    expect(wrapper.find("[role=alert]").exists()).toBe(false);
    wrapper.unmount();
  });

  it("エラーを出す", () => {
    const wrapper = setup({ error: "読めません" });
    expect(wrapper.get("[role=alert]").text()).toBe("読めません");
    wrapper.unmount();
  });

  it("選ぶボタンの説明に、選んだファイルの名前を使う", () => {
    const wrapper = setup({ name: "a.svg" });
    const id = wrapper.get("button").attributes("aria-describedby");
    expect(wrapper.get("[role=status]").attributes("id")).toBe(id);
    wrapper.unmount();
  });
});

describe("操作", () => {
  it("ボタンで、読める形式のファイルの選択を開く", async () => {
    const wrapper = setup();
    const input = wrapper.get("input");
    expect(input.attributes("accept")).toBe(
      ".svg,.png,.jpg,.jpeg,image/svg+xml,image/png,image/jpeg",
    );
    const open = vi.spyOn(input.element, "click").mockImplementation(() => {});
    await wrapper.get("button").trigger("click");
    expect(open).toHaveBeenCalledTimes(1);
    wrapper.unmount();
  });

  it.each([
    { name: "選んだら渡す", files: [new File(["<svg/>"], "a.svg")], count: 1 },
    { name: "選ばなければ渡さない", files: [], count: 0 },
    { name: "ファイルの一覧が無くても落ちずに、渡さない", files: null, count: 0 },
  ])("$name。欄は空に戻し、同じファイルを選び直せるようにする", async ({ files, count }) => {
    const wrapper = setup();
    const input = wrapper.get("input");
    Object.defineProperty(input.element, "files", { value: files });
    const setValue = vi.spyOn(input.element, "value", "set");
    await input.trigger("change");
    expect(wrapper.emitted("select") ?? []).toStrictEqual(count ? [[files?.[0]]] : []);
    expect(setValue).toHaveBeenCalledWith("");
    wrapper.unmount();
  });

  it("外すと知らせ、消えるボタンの代わりに選ぶボタンへ位置を移す", async () => {
    const wrapper = setup({ name: "a.svg" });
    const [choose, clear] = wrapper.findAll("button");
    clear?.element.focus();
    await clear?.trigger("click");
    expect(wrapper.emitted("clear")).toHaveLength(1);
    expect(document.activeElement).toBe(choose?.element);
    wrapper.unmount();
  });
});

describe("盛り上げる所", () => {
  it("選べないロゴなら出さない", () => {
    const wrapper = setup({ name: "a.svg" });
    expect(wrapper.find("select").exists()).toBe(false);
    wrapper.unmount();
  });

  it.each([
    { area: "auto", next: "dark" },
    { area: "dark", next: "different" },
    { area: "different", next: "auto" },
  ] as const)("今の $area を出し、$next を選ぶと知らせる", async ({ area, next }) => {
    const wrapper = setup({ name: "a.png", area });
    const select = wrapper.get("select");
    expect(select.element.value).toBe(area);
    expect(wrapper.get("label").text()).toContain("盛り上げる所");
    expect(select.findAll("option").map((o) => [o.element.value, o.text()])).toStrictEqual([
      ["auto", "自動"],
      ["dark", "濃い所"],
      ["different", "背景と違う色"],
    ]);
    await select.setValue(next);
    expect(wrapper.emitted("update:area")).toStrictEqual([[next]]);
    wrapper.unmount();
  });
});
