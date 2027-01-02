// @vitest-environment happy-dom

import { flushPromises, mount } from "@vue/test-utils";
import type { DOMWrapper } from "@vue/test-utils";
import { describe, expect, it, vi } from "vitest";

import PlateNotice from "../../src/components/PlateNotice.vue";
import {
  noTowerSpace,
  notRaised,
  unknownWarning,
  warningMessages,
} from "../../src/content/warningMessages";
import type { Message } from "../../src/model/message";
import { defaultParams } from "../../src/model/plate";
import type { PlateParams } from "../../src/model/plate";

interface Props {
  failures?: { message: Message; retry: (() => void) | undefined }[];
  warnings?: string[] | undefined;
  params?: Partial<PlateParams>;
  filled?: boolean;
  ams?: boolean;
}

// 記号だけのボタンは、読み上げの名前で見分ける
function nameOf(button: DOMWrapper<Element>) {
  return button.text() || button.attributes("aria-label");
}

function setup({ failures = [], warnings, params, filled = true, ams = false }: Props = {}) {
  const wrapper = mount(PlateNotice, {
    props: { failures, warnings, params: { ...defaultParams, ...params }, filled, ams },
    attachTo: document.body,
    // モックだと、ElAlert に渡した role が中の要素に付かない
    global: { stubs: { transition: false } },
  });
  const titles = () => wrapper.findAll("li").map((li) => li.text());
  const button = (text: string) => {
    const found = wrapper.findAll("button").find((b) => nameOf(b) === text);
    if (!found) {
      throw new Error(`「${text}」のボタンがない`);
    }
    return found;
  };
  const buttons = () => wrapper.findAll("button").map((b) => nameOf(b));
  return { wrapper, titles, button, buttons };
}

describe("注意", () => {
  it.each<{ name: string; props: Props; want: string[] }>([
    { name: "まだ結果がない", props: {}, want: [] },
    { name: "注意がない", props: { warnings: [] }, want: [] },
    {
      name: "コアの警告",
      props: { warnings: ["base_too_thin", "svg_text"] },
      want: ["土台の厚さが推奨の 2.4〜3.0 mm より薄いです", "SVG の中の文字は除外しました"],
    },
    {
      name: "盛り上げが 0",
      props: { warnings: ["svg_text"], params: { raiseMm: 0 } },
      want: ["SVG の中の文字は除外しました", notRaised.title],
    },
    { name: "盛り上げが 0 のすぐ上", props: { warnings: [], params: { raiseMm: 0.1 } }, want: [] },
    {
      name: "盛り上げが 0 でも、ロゴも文字もない",
      props: { warnings: [], params: { raiseMm: 0 }, filled: false },
      want: [],
    },
    { name: "盛り上げが 0 でも、まだ結果がない", props: { params: { raiseMm: 0 } }, want: [] },
    { name: "単色の大", props: { warnings: [] }, want: [] },
    { name: "多色の大", props: { warnings: [], ams: true }, want: [noTowerSpace.title] },
    {
      name: "多色の大でも、ロゴも文字もない",
      props: { warnings: [], ams: true, filled: false },
      want: [],
    },
    { name: "多色の大でも、まだ結果がない", props: { ams: true }, want: [] },
    {
      name: "多色で、短い辺が 131 mm",
      props: { warnings: [], ams: true, params: { heightMm: 131 } },
      want: [],
    },
    {
      name: "多色で、短い辺が 132 mm",
      props: { warnings: [], ams: true, params: { heightMm: 132 } },
      want: [noTowerSpace.title],
    },
    {
      name: "多色で、タブを足すと 131 mm を超える",
      props: { warnings: [], ams: true, params: { heightMm: 131, tab: true } },
      want: [noTowerSpace.title],
    },
    {
      name: "多色の大で、コアの警告もあり、盛り上げが 0",
      props: { warnings: ["svg_text"], ams: true, params: { raiseMm: 0 } },
      want: ["SVG の中の文字は除外しました", notRaised.title, noTowerSpace.title],
    },
  ])("$name なら $want を出す", ({ props, want }) => {
    const { wrapper, titles } = setup(props);
    expect(titles()).toStrictEqual(want);
    expect(wrapper.findAll("[role=status]")).toHaveLength(want.length > 0 ? 1 : 0);
    expect(wrapper.find("[role=alert]").exists()).toBe(false);
    wrapper.unmount();
  });

  it("詳細を表示すると直し方を 1 行ずつ出し、閉じられる", async () => {
    const { wrapper, button, buttons } = setup({ warnings: ["base_too_thin", "base_off_layers"] });
    const details = () => wrapper.findAll("li p").map((p) => p.text());
    expect(details()).toStrictEqual([]);
    expect(button("詳細を表示").attributes("aria-expanded")).toBe("false");
    await button("詳細を表示").trigger("click");
    expect(details()).toStrictEqual(warningMessages["base_off_layers"]?.details);
    expect(button("詳細を閉じる").attributes("aria-expanded")).toBe("true");
    await button("詳細を閉じる").trigger("click");
    expect(details()).toStrictEqual([]);
    expect(buttons()).toContain("詳細を表示");
    wrapper.unmount();
  });

  it.each([
    { code: "base_too_thin", want: ["土台を 2.6 mm に変更", "注意を閉じる"], actions: true },
    { code: "svg_text", want: ["詳細を表示", "注意を閉じる"], actions: true },
    {
      code: "svg_text",
      ams: true,
      want: ["サイズを 130 × 130 mm に変更", "詳細を表示", "注意を閉じる"],
      actions: true,
    },
    { code: "unknown_code", want: ["詳細を表示", "注意を閉じる"], actions: true },
    {
      // 層の境目にそろう厚さがないので、直すボタンも出ない
      code: "base_too_thin",
      params: { firstLayerMm: 0.08, layerMm: 0.6 },
      want: ["注意を閉じる"],
      actions: false,
    },
  ])(
    "$code（$params、多色 $ams）の注意に出すボタン",
    ({ code, params = {}, ams = false, want, actions }) => {
      const logged = vi.spyOn(console, "error").mockImplementation(() => {});
      const { wrapper, buttons } = setup({ warnings: [code], params, ams });
      logged.mockRestore();
      expect(buttons()).toStrictEqual(want);
      expect(wrapper.find(".actions").exists()).toBe(actions);
      wrapper.unmount();
    },
  );

  it("すぐ直すを押すと変える値を知らせ、消えるボタンから外側の要素へフォーカスを移す", async () => {
    const { wrapper, button } = setup({ warnings: ["base_too_thin"] });
    button("土台を 2.6 mm に変更").element.focus();
    await button("土台を 2.6 mm に変更").trigger("click");
    expect(wrapper.emitted("fix")).toStrictEqual([[{ baseMm: 2.6 }]]);
    expect(document.activeElement).toBe(wrapper.element);
    wrapper.unmount();
  });
});

async function folded() {
  const mounted = setup({ warnings: ["base_too_thin", "svg_text"] });
  await mounted.button("注意を閉じる").trigger("click");
  await flushPromises();
  return mounted;
}

describe("たたむ", () => {
  it("件数だけを残し、押すと開く。フォーカスは代わりのボタンに移す", async () => {
    const { wrapper, titles, button, buttons } = await folded();
    expect(titles()).toStrictEqual([]);
    expect(buttons()).toStrictEqual(["!注意 2 件"]);
    const chip = button("!注意 2 件");
    expect(chip.attributes("aria-label")).toBe("注意 2 件を開く");
    expect(document.activeElement).toBe(chip.element);
    await chip.trigger("click");
    await flushPromises();
    expect(titles()).toHaveLength(2);
    expect(document.activeElement).toBe(button("注意を閉じる").element);
    expect(button("注意を閉じる").attributes("title")).toBe("注意を閉じる");
    wrapper.unmount();
  });

  it.each([
    { name: "同じ注意なら、たたんだまま", warnings: ["base_too_thin", "svg_text"], shown: 0 },
    { name: "増えたら開く", warnings: ["base_too_thin", "svg_text", "svg_use"], shown: 3 },
    { name: "減っても開く", warnings: ["svg_text"], shown: 1 },
    { name: "数が同じでも、別の注意なら開く", warnings: ["base_too_thin", "svg_use"], shown: 2 },
  ])("$name", async ({ warnings, shown }) => {
    const { wrapper, titles } = await folded();
    await wrapper.setProps({ warnings });
    expect(titles()).toHaveLength(shown);
    wrapper.unmount();
  });

  it("多色に切り替えて注意が増えても開く", async () => {
    const { wrapper, titles } = await folded();
    await wrapper.setProps({ ams: true });
    expect(titles()).toHaveLength(3);
    wrapper.unmount();
  });

  it.each([
    { name: "同じ注意なら、たたんだまま", warnings: ["base_too_thin", "svg_text"], shown: 0 },
    { name: "違う注意なら開く", warnings: ["svg_text"], shown: 1 },
  ])("結果を待つ間を挟んで、$name", async ({ warnings, shown }) => {
    const { wrapper, titles, buttons } = await folded();
    await wrapper.setProps({ warnings: undefined });
    expect(buttons()).toStrictEqual([]);
    await wrapper.setProps({ warnings });
    expect(titles()).toHaveLength(shown);
    wrapper.unmount();
  });

  it("たたんだ直後に注意が消えても、エラーにしない", async () => {
    const failed = vi.fn<(error: unknown) => void>();
    const { wrapper, button, buttons } = setup({ warnings: ["base_too_thin"] });
    wrapper.vm.$.appContext.config.errorHandler = failed;
    button("注意を閉じる").element.click();
    await wrapper.setProps({ warnings: [] });
    await flushPromises();
    expect(buttons()).toStrictEqual([]);
    expect(failed).not.toHaveBeenCalled();
    wrapper.unmount();
  });

  it.each([
    { name: "すぐに", steps: [[]] },
    { name: "結果を待つ間を挟んで", steps: [undefined, []] },
  ])("$name直ってからまた出たら、開いて見せる", async ({ steps }) => {
    const { wrapper, titles } = await folded();
    for (const warnings of [...steps, ["base_too_thin", "svg_text"]]) {
      // oxlint-disable-next-line eslint/no-await-in-loop -- 1 つずつ描き直させる
      await wrapper.setProps({ warnings });
    }
    expect(titles()).toHaveLength(2);
    wrapper.unmount();
  });
});

describe("文言のない警告", () => {
  it.each([
    { name: "1 つ", steps: [["new_a"]], titles: [unknownWarning.title], logs: ["new_a"] },
    {
      name: "2 つ",
      steps: [["new_a", "new_b"]],
      titles: [unknownWarning.title],
      logs: ["new_a", "new_b"],
    },
    {
      name: "知っている警告と一緒",
      steps: [["svg_text", "new_a"]],
      titles: ["SVG の中の文字は除外しました", unknownWarning.title],
      logs: ["new_a"],
    },
    {
      name: "生成のたびに同じもの",
      steps: [["new_a"], ["new_a"], ["new_a", "new_b"]],
      titles: [unknownWarning.title],
      logs: ["new_a", "new_b"],
    },
    { name: "まだ結果がない", steps: [undefined], titles: [], logs: [] },
  ])("$name なら、コードは画面に出さず、コンソールに 1 度だけ残す", async (c) => {
    const logged = vi.spyOn(console, "error").mockImplementation(() => {});
    const { wrapper, titles } = setup({ warnings: c.steps[0] });
    for (const warnings of c.steps.slice(1)) {
      // oxlint-disable-next-line eslint/no-await-in-loop -- 1 つずつ描き直させる
      await wrapper.setProps({ warnings });
    }
    expect(titles()).toStrictEqual(c.titles);
    expect(logged.mock.calls).toStrictEqual(c.logs.map((code) => ["文言のない警告です:", code]));
    logged.mockRestore();
    wrapper.unmount();
  });
});

describe("失敗", () => {
  it("見出しと直し方を出し、たためない。試し直せるものだけに再試行を付ける", async () => {
    const retry = vi.fn<() => void>();
    const { wrapper, button, buttons } = setup({
      failures: [
        {
          message: {
            title: "止まりました",
            details: ["待ってください", "続くときは再読み込みしてください"],
          },
          retry,
        },
        { message: { title: "読めませんでした", details: [] }, retry: undefined },
      ],
    });
    const alerts = wrapper.findAll("[role=alert]");
    expect(alerts.map((a) => a.findAll("p").map((p) => p.text()))).toStrictEqual([
      ["待ってください", "続くときは再読み込みしてください"],
      [],
    ]);
    expect(alerts[0]?.text()).toMatch(/^止まりました/u);
    expect(alerts[1]?.text()).toBe("読めませんでした");
    expect(buttons()).toStrictEqual(["再試行"]);
    await button("再試行").trigger("click");
    expect(retry).toHaveBeenCalledTimes(1);
    expect(document.activeElement).toBe(wrapper.element);
    wrapper.unmount();
  });
});
