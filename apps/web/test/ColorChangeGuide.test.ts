// @vitest-environment happy-dom

import { flushPromises, mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";

import ColorChangeGuide from "../src/components/ColorChangeGuide.vue";

const gcode = "{if layer_z > 2.7 and layer_z < 2.9}M400 U1{endif}";
const failed = "コピーできませんでした。選んである行を、キーボードか右クリックでコピーしてください";
const writeText = vi.fn<(text: string) => Promise<void>>();

function setup(ready = true, thin = false) {
  return mount(ColorChangeGuide, {
    props: { heightMm: 2.8, thin, gcode, ready },
    attachTo: document.body,
  });
}

const status = (wrapper: ReturnType<typeof setup>) => wrapper.get("[aria-live=polite]").text();

beforeEach(() => {
  writeText.mockReset().mockResolvedValue();
  vi.stubGlobal("navigator", { clipboard: { writeText } });
});

afterEach(() => {
  vi.unstubAllGlobals();
});

describe("案内", () => {
  it("高さと行、足す場所、合わせる設定を出す", () => {
    const wrapper = setup();
    const line = wrapper.get("textarea");
    expect(line.element.value).toBe(gcode);
    expect(line.element.readOnly).toBe(true);
    for (const text of [
      "単色機（STL）での色替え",
      "「Layer change G-code」の末尾",
      "既にある内容は消さずに",
      "次の造形でも同じ高さで止まります。刷り終わったら、足した行だけを消してください",
      "積層ピッチと初層の高さは、Bambu Studio の設定に合わせてください",
    ]) {
      expect(wrapper.text()).toContain(text);
    }
    wrapper.unmount();
  });

  it.each([
    { thin: false, want: /^盛り上げは、上の面が高さ 2\.8 mm の層から始まります。/u },
    {
      thin: true,
      want: /^盛り上げが積層ピッチより薄いので、盛り上げが 1 層も刷られず、次の行でも止まらないことがあります。刷られるときは、上の面が高さ 2\.8 mm の層から始まります。/u,
    },
  ])("盛り上げが薄いか（$thin）で、始まる層の言い方を変える", ({ thin, want }) => {
    const wrapper = setup(true, thin);
    expect(wrapper.get("p").text()).toMatch(want);
    wrapper.unmount();
  });

  it("見出しと説明を、読み上げで結び付ける", () => {
    const wrapper = setup();
    const title = wrapper.get("section").attributes("aria-labelledby");
    const help = wrapper.get("textarea").attributes("aria-describedby");
    expect(wrapper.get("h2").attributes("id")).toBe(title);
    expect(wrapper.get("p").attributes("id")).toBe(help);
    expect(title).not.toBe(help);
    wrapper.unmount();
  });
});

describe("コピー", () => {
  it("行を写して知らせ、行が変わったら知らせを消す", async () => {
    const wrapper = setup();
    expect(status(wrapper)).toBe("");
    await wrapper.get("button").trigger("click");
    await flushPromises();
    expect(writeText.mock.calls).toStrictEqual([[gcode]]);
    expect(status(wrapper)).toBe("コピーしました");
    await wrapper.setProps({ gcode: "b" });
    expect(status(wrapper)).toBe("");
    wrapper.unmount();
  });

  it.each([
    { name: "断られた", arrange: () => writeText.mockRejectedValue(new Error("denied")) },
    { name: "使えない", arrange: () => vi.stubGlobal("navigator", {}) },
  ])("$name ときは、行を選んで手で写せるようにする", async ({ arrange }) => {
    arrange();
    const wrapper = setup();
    await wrapper.get("button").trigger("click");
    await flushPromises();
    expect(status(wrapper)).toBe(failed);
    const { element } = wrapper.get("textarea");
    expect(document.activeElement).toBe(element);
    expect([element.selectionStart, element.selectionEnd]).toStrictEqual([0, gcode.length]);
    wrapper.unmount();
  });

  it("結果が古いあいだは写さない", async () => {
    const wrapper = setup(false);
    const button = wrapper.get("button");
    expect(button.attributes("aria-disabled")).toBe("true");
    await button.trigger("click");
    await flushPromises();
    expect(writeText).not.toHaveBeenCalled();
    expect(status(wrapper)).toBe("");
    wrapper.unmount();
  });

  it("写し終わる前に行が変わったら、コピーしたとは言わない", async () => {
    const { promise, resolve } = Promise.withResolvers<string>();
    writeText.mockImplementation(async () => {
      await promise;
    });
    const wrapper = setup();
    await wrapper.get("button").trigger("click");
    await wrapper.setProps({ gcode: "b" });
    resolve("");
    await flushPromises();
    expect(status(wrapper)).toBe("");
    wrapper.unmount();
  });
});
