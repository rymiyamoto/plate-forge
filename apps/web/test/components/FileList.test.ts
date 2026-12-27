// @vitest-environment happy-dom

import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import FileList from "../../src/components/FileList.vue";
import type { Message } from "../../src/model/message";

const plate = { format: "stl", name: "a.stl", what: "プレート" } as const;
const stand = { format: "stand", name: "stand.stl", what: "スタンド（別印刷）" } as const;

function setup({
  files = [plate],
  ready = true,
  exporting,
  error,
  towerHint = false,
}: {
  files?: (typeof plate | typeof stand)[];
  ready?: boolean;
  exporting?: string;
  error?: Message;
  towerHint?: boolean;
} = {}) {
  return mount(FileList, {
    props: { files, ready, exporting, error, towerHint },
    attachTo: document.body,
  });
}

const saves = (wrapper: ReturnType<typeof setup>) => wrapper.findAll(".output button");

describe("保存", () => {
  it.each([
    { index: 0, name: "a.stl", what: "プレート", format: "stl", primary: true },
    { index: 1, name: "stand.stl", what: "スタンド（別印刷）", format: "stand", primary: false },
  ])("$name の保存を押すと $format を頼む", async ({ index, name, what, format, primary }) => {
    const wrapper = setup({ files: [plate, stand] });
    expect(wrapper.findAll(".output > span")[index]?.text()).toBe(`${name} ${what}`);
    const button = saves(wrapper)[index];
    expect(button?.text()).toBe("保存");
    expect(button?.attributes("aria-label")).toBe(`${name} を保存`);
    expect(button?.attributes("aria-disabled")).toBe("false");
    expect(button?.classes("el-button--primary")).toBe(primary);
    await button?.trigger("click");
    expect(wrapper.emitted("export")).toStrictEqual([[format]]);
    wrapper.unmount();
  });

  it("書き出せないあいだは、押しても頼まず、キーボードの位置も失わない", async () => {
    const wrapper = setup();
    const button = wrapper.get<HTMLButtonElement>(".output button");
    button.element.focus();
    await wrapper.setProps({ ready: false });
    expect(button.attributes("aria-disabled")).toBe("true");
    expect(document.activeElement).toBe(button.element);
    await button.trigger("click");
    expect(wrapper.emitted("export")).toBeUndefined();
    wrapper.unmount();
  });

  it.each([
    { files: [plate], help: false },
    { files: [plate, stand], help: true },
  ])("$files.length 個なら、スタンドのヘルプは $help", ({ files, help }) => {
    const wrapper = setup({ files });
    expect(wrapper.find("[aria-label=スタンドのヘルプ]").exists()).toBe(help);
    wrapper.unmount();
  });
});

describe("プライムタワーから離す案内", () => {
  it.each([
    { towerHint: false, want: [] },
    {
      towerHint: true,
      want: [
        "Bambu Studio で開いたら、A キー（全てをレイアウト）でプレートをプライムタワーから離してください",
      ],
    },
  ])("$towerHint なら $want", ({ towerHint, want }) => {
    const wrapper = setup({ towerHint });
    expect(wrapper.findAll(".hint:not([role=status])").map((p) => p.text())).toStrictEqual(want);
    wrapper.unmount();
  });
});

describe("進み具合と失敗", () => {
  it.each([
    { props: {}, status: "", alerts: [] },
    { props: { exporting: "a.stl" }, status: "a.stl を書き出しています…", alerts: [] },
    {
      props: { error: { title: "止めました", details: ["もう一度保存してください"] } },
      status: "",
      alerts: ["止めました もう一度保存してください"],
    },
  ])("$props なら「$status」と失敗 $alerts を出す", ({ props, status, alerts }) => {
    const wrapper = setup(props);
    expect(wrapper.get("[role=status]").text()).toBe(status);
    expect(
      wrapper.findAll("[role=alert]").map((e) => e.text().replaceAll(/\s+/gu, " ")),
    ).toStrictEqual(alerts);
    wrapper.unmount();
  });
});
