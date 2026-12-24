// @vitest-environment happy-dom

import { mount } from "@vue/test-utils";
import { describe, expect, it, test } from "vitest";

import TextEditor from "../src/components/TextEditor.vue";
import { fonts } from "../src/model/font";

function setup({ loading = false, error }: { loading?: boolean; error?: string } = {}) {
  return mount(TextEditor, {
    props: { text: "あ", textMm: 10, font: "mplusRounded1c", loading, error },
  });
}

describe("入力", () => {
  it("今の値を出す", () => {
    const wrapper = setup();
    expect(wrapper.get("legend").text()).toBe("文字入れ");
    expect(wrapper.get("textarea").element.value).toBe("あ");
    expect(wrapper.get("input").element.value).toBe("10");
    expect(wrapper.get("select").element.value).toBe("mplusRounded1c");
    expect(wrapper.findAll("option").map((o) => [o.element.value, o.text()])).toStrictEqual([
      ["mplusRounded1c", "M PLUS Rounded 1c"],
      ["zenMaruGothic", "Zen Maru Gothic"],
      ["notoSansJp", "Noto Sans JP"],
    ]);
  });

  it.each([
    { field: "textarea", value: "あ\nい", event: "update:text", want: "あ\nい" },
    { field: "input", value: "6.5", event: "update:textMm", want: 6.5 },
    { field: "input", value: "", event: "update:textMm", want: "" },
    { field: "select", value: "notoSansJp", event: "update:font", want: "notoSansJp" },
  ])("$field を「$value」にすると $event で知らせる", async ({ field, value, event, want }) => {
    const wrapper = setup();
    await wrapper.get(field).setValue(value);
    expect(wrapper.emitted(event)).toStrictEqual([[want]]);
  });

  it("渡された値が変わったら、欄も変える", async () => {
    const wrapper = setup();
    await wrapper.setProps({ text: "い", textMm: 6.5, font: "notoSansJp" });
    expect(wrapper.get("textarea").element.value).toBe("い");
    expect(wrapper.get("input").element.value).toBe("6.5");
    expect(wrapper.get("select").element.value).toBe("notoSansJp");
  });

  it("変換を確定するまでは知らせない", async () => {
    const wrapper = setup();
    const area = wrapper.get("textarea");
    await area.trigger("compositionstart");
    area.element.value = "にほん";
    await area.trigger("input");
    expect(wrapper.emitted("update:text")).toBeUndefined();
    area.element.value = "日本";
    await area.trigger("compositionend");
    expect(wrapper.emitted("update:text")).toStrictEqual([["日本"]]);
  });
});

test("どのフォントのライセンスも、別のタブで開ける", () => {
  const links = setup().findAll("a");
  expect(links.map((a) => [a.text(), a.attributes("href"), a.attributes("target")])).toStrictEqual(
    Object.values(fonts).map(({ label, url }) => [
      label,
      url.replace(/\.\w+$/u, "-OFL.txt"),
      "_blank",
    ]),
  );
});

describe("フォントの読み込み", () => {
  it.each([
    { props: {}, status: "" },
    { props: { loading: true }, status: "フォントを読み込んでいます…" },
  ])("$props なら「$status」", ({ props, status }) => {
    const wrapper = setup(props);
    expect(wrapper.get("[aria-live=polite]").text()).toBe(status);
    expect(wrapper.find("[role=alert]").exists()).toBe(false);
  });

  it("失敗したら理由と、文字を消せば保存できることを出し、再試行を頼める", async () => {
    const wrapper = setup({ error: "読めません" });
    const alert = wrapper.get("[role=alert]");
    expect(alert.findAll("p").map((p) => p.text())).toStrictEqual([
      "読めません",
      "読み込めるまで、文字は入らず、保存もできません。文字を消すと、文字なしで保存できます。",
    ]);
    await alert.get("button").trigger("click");
    expect(wrapper.emitted("retry")).toHaveLength(1);
  });
});
