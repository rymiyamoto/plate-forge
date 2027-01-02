// @vitest-environment happy-dom

import { mount } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";

import LogoPicker from "../../src/components/LogoPicker.vue";
import type { Message } from "../../src/model/message";
import type { LogoArea } from "../../src/model/plate";

interface Props {
  name?: string | undefined;
  reading?: string | undefined;
  error?: Message | undefined;
  area?: LogoArea | undefined;
}

function setup({ name, reading, error, area }: Props = {}) {
  return mount(LogoPicker, { props: { name, reading, error, area }, attachTo: document.body });
}

describe("表示", () => {
  it.each([
    { props: {}, status: "", buttons: ["ファイルを選択（SVG・PNG・JPG）"] },
    { props: { name: "a.svg" }, status: "a.svg", buttons: ["変更", "削除"] },
    {
      props: { reading: "b.svg" },
      status: "b.svg を読み込んでいます…",
      buttons: ["変更", "削除"],
    },
    {
      props: { name: "a.svg", reading: "b.svg" },
      status: "b.svg を読み込んでいます…",
      buttons: ["変更", "削除"],
    },
  ])("$props なら「$status」と $buttons", ({ props, status, buttons }) => {
    const wrapper = setup(props);
    expect(wrapper.get("h2").text()).toBe("画像");
    expect(wrapper.get("[role=status]").text()).toBe(status);
    expect(wrapper.findAll("button").map((b) => b.text())).toStrictEqual(buttons);
    expect(wrapper.findAll("button").map((b) => b.attributes("aria-label"))).toStrictEqual(
      buttons.length === 2 ? ["画像を変更", "画像を削除"] : [undefined],
    );
    expect(wrapper.find("[role=alert]").exists()).toBe(false);
    wrapper.unmount();
  });

  it("エラーと直し方を出す", () => {
    const wrapper = setup({ error: { title: "読めません", details: ["選び直してください"] } });
    expect(wrapper.get("[role=alert]").text()).toMatch(/^読めません/u);
    expect(wrapper.findAll("[role=alert] p").map((p) => p.text())).toStrictEqual([
      "選び直してください",
    ]);
    wrapper.unmount();
  });

  it("選んだあとも同じボタンのままで、フォーカスを失わない", async () => {
    const wrapper = setup();
    const { element } = wrapper.get("button");
    element.focus();
    await wrapper.setProps({ name: "a.svg" });
    expect(wrapper.get("button").element).toBe(element);
    expect(document.activeElement).toBe(element);
    wrapper.unmount();
  });
});

describe("操作", () => {
  it("ボタンで、読める形式のファイルの選択を開く", async () => {
    const wrapper = setup();
    const input = wrapper.get<HTMLInputElement>("input[type=file]");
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
    const input = wrapper.get<HTMLInputElement>("input[type=file]");
    Object.defineProperty(input.element, "files", { value: files });
    const setValue = vi.spyOn(input.element, "value", "set");
    await input.trigger("change");
    expect(wrapper.emitted("select") ?? []).toStrictEqual(count ? [[files?.[0]]] : []);
    expect(setValue).toHaveBeenCalledWith("");
    wrapper.unmount();
  });

  it("外すと知らせ、消えるボタンの代わりに選ぶボタンへフォーカスを移す", async () => {
    const wrapper = setup({ name: "a.svg" });
    const [choose, clear] = wrapper.findAll("button");
    clear?.element.focus();
    await clear?.trigger("click");
    expect(wrapper.emitted("clear")).toHaveLength(1);
    expect(document.activeElement).toBe(choose?.element);
    wrapper.unmount();
  });

  it.each([{ name: undefined }, { name: "a.svg" }])(
    "ロゴが $name のときにお知らせを閉じると、選ぶボタンへフォーカスを移し、次のエラーはまた出す",
    async ({ name }) => {
      const error = { title: "読めません", details: [] };
      const wrapper = setup({ name, error });
      const close = wrapper.get<HTMLElement>("[role=alert] button");
      expect(close.attributes()).toMatchObject({
        "aria-label": "お知らせを閉じる",
        title: "お知らせを閉じる",
      });
      close.element.focus();
      await close.trigger("click");
      expect(wrapper.emitted("dismiss")).toHaveLength(1);
      expect(wrapper.emitted("clear")).toBeUndefined();
      await wrapper.setProps({ error: undefined });
      expect(wrapper.find("[role=alert]").exists()).toBe(false);
      expect(document.activeElement).toBe(wrapper.get("button").element);
      await wrapper.setProps({ error });
      expect(wrapper.get("[role=alert]").isVisible()).toBe(true);
      wrapper.unmount();
    },
  );
});

describe("ロゴにする部分", () => {
  it("選べないロゴなら出さない", () => {
    const wrapper = setup({ name: "a.svg" });
    expect(wrapper.find("[role=radiogroup]").exists()).toBe(false);
    wrapper.unmount();
  });

  it.each([
    { area: "auto", index: 0, next: "dark", to: 1 },
    { area: "dark", index: 1, next: "different", to: 2 },
    { area: "different", index: 2, next: "auto", to: 0 },
  ] as const)("今の $area を出し、$next を選ぶと知らせる", async ({ area, index, next, to }) => {
    const wrapper = setup({ name: "a.png", area });
    const group = wrapper.get("[role=radiogroup]");
    expect(group.attributes("aria-label")).toBe("ロゴにする部分");
    expect(group.findAll("label").map((l) => l.text())).toStrictEqual([
      "自動",
      "濃い部分",
      "背景以外",
    ]);
    const radios = group.findAll<HTMLInputElement>("input");
    expect(radios.findIndex((r) => r.element.checked)).toBe(index);
    await radios[to]?.setValue();
    expect(wrapper.emitted("update:area")).toStrictEqual([[next]]);
    wrapper.unmount();
  });
});
