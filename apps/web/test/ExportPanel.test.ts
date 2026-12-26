// @vitest-environment happy-dom

import { mount } from "@vue/test-utils";
import { describe, expect, it } from "vitest";

import ExportPanel from "../src/components/ExportPanel.vue";

function setup(
  props: {
    ready?: boolean;
    raised?: boolean;
    hasTab?: boolean;
    exporting?: string;
    error?: string;
  } = {},
) {
  const { ready = true, raised = false, hasTab = false, exporting, error } = props;
  return mount(ExportPanel, {
    props: { ready, raised, hasTab, exporting, error },
    attachTo: document.body,
  });
}

describe("ボタン", () => {
  it.each([
    { index: 0, label: "STL をダウンロード（単色機向け）", format: "stl" },
    { index: 1, label: "3MF をダウンロード（AMS 向け）", format: "3mf" },
    { index: 2, label: "台座の STL をダウンロード", format: "stand" },
  ])("「$label」を押すと $format を頼む", async ({ index, label, format }) => {
    const wrapper = setup({ hasTab: true });
    const button = wrapper.findAll("button")[index];
    expect(button?.text()).toBe(label);
    expect(button?.attributes("aria-disabled")).toBe("false");
    await button?.trigger("click");
    expect(wrapper.emitted("export")).toStrictEqual([[format]]);
    wrapper.unmount();
  });

  it("書き出せないあいだは、押しても頼まず、キーボードの位置も失わない", async () => {
    const wrapper = setup();
    const button = wrapper.get("button");
    button.element.focus();
    await wrapper.setProps({ ready: false });
    expect(wrapper.findAll("button").map((b) => b.attributes("aria-disabled"))).toStrictEqual([
      "true",
      "true",
    ]);
    expect(document.activeElement).toBe(button.element);
    await button.trigger("click");
    expect(wrapper.emitted("export")).toBeUndefined();
    wrapper.unmount();
  });
});

describe("プライムタワーの案内", () => {
  it("ロゴがあれば出し、3MF のボタンだけの説明にする", () => {
    const wrapper = setup({ raised: true });
    const tower = wrapper.get(".tower");
    expect(tower.text()).toBe(
      "3MF を開いて「プライムタワーが近すぎる」と出たら、A キー（自動レイアウト）で離してください。離れないときは、プレートを中か小くらいまで小さくしてください（大は空きが足りません）。",
    );
    expect(tower.attributes("id")).toMatch(/./u);
    expect(wrapper.findAll("button").map((b) => b.attributes("aria-describedby"))).toStrictEqual([
      undefined,
      tower.attributes("id"),
    ]);
    wrapper.unmount();
  });

  it("ロゴがなければ出さない", () => {
    const wrapper = setup();
    expect(wrapper.find(".tower").exists()).toBe(false);
    expect(wrapper.findAll("[aria-describedby]")).toHaveLength(0);
    wrapper.unmount();
  });
});

describe("台座", () => {
  it("タブを付けるなら出し、案内を台座のボタンだけの説明にする", () => {
    const wrapper = setup({ hasTab: true });
    const stand = wrapper.get(".stand");
    expect(stand.text()).toBe(
      "台座は、プレートとは別に刷ってください。すその短い側が手前です。単色機で色替えの行を足したときは、台座を刷る前にその行を消してください。",
    );
    expect(stand.attributes("id")).toMatch(/./u);
    expect(wrapper.findAll("button").map((b) => b.attributes("aria-describedby"))).toStrictEqual([
      undefined,
      undefined,
      stand.attributes("id"),
    ]);
    wrapper.unmount();
  });

  it("タブを付けないなら、ボタンも案内も出さない", () => {
    const wrapper = setup({ raised: true });
    expect(wrapper.findAll("button").map((b) => b.text())).toStrictEqual([
      "STL をダウンロード（単色機向け）",
      "3MF をダウンロード（AMS 向け）",
    ]);
    expect(wrapper.find(".stand").exists()).toBe(false);
    wrapper.unmount();
  });

  it("ロゴもあれば、案内を別々のボタンに付ける", () => {
    const wrapper = setup({ raised: true, hasTab: true });
    const ids = [".tower", ".stand"].map((c) => wrapper.get(c).attributes("id"));
    expect(ids[0]).not.toBe(ids[1]);
    expect(wrapper.findAll("button").map((b) => b.attributes("aria-describedby"))).toStrictEqual([
      undefined,
      ...ids,
    ]);
    wrapper.unmount();
  });
});

describe("進み具合と失敗", () => {
  it.each([
    { props: {}, status: "", error: undefined },
    { props: { exporting: "a.stl" }, status: "a.stl を書き出しています…", error: undefined },
    { props: { error: "止めました" }, status: "", error: "止めました" },
  ])("$props なら「$status」と失敗 $error を出す", ({ props, status, error }) => {
    const wrapper = setup(props);
    expect(wrapper.get("[aria-live=polite]").text()).toBe(status);
    expect(wrapper.findAll("[role=alert]").map((e) => e.text())).toStrictEqual(
      error === undefined ? [] : [error],
    );
    wrapper.unmount();
  });
});
