// @vitest-environment happy-dom

import { mount } from "@vue/test-utils";
import { afterEach, beforeEach, describe, expect, it, vi } from "vitest";
import { defineComponent } from "vue";

import SmoothHeight from "../../src/components/SmoothHeight.vue";

interface Move {
  target: string;
  frames: Keyframe[];
  timing: unknown;
  cancel: () => void;
}

let moves: Move[];
let calm: boolean;
// 動いている途中の高さ。undefined なら、行の数で決まる
let seen: number | undefined;

const Host = defineComponent({
  components: { SmoothHeight },
  props: { rows: { type: Array<string>, required: true } },
  template: `<SmoothHeight><p v-for="row in rows" :key="row" :id="row">{{ row }}</p></SmoothHeight>`,
});

beforeEach(() => {
  moves = [];
  calm = false;
  seen = undefined;
  vi.stubGlobal("matchMedia", (query: string) => ({
    matches: calm && query === "(prefers-reduced-motion: reduce)",
  }));
  vi.spyOn(Element.prototype, "getBoundingClientRect").mockImplementation(function rect(
    this: Element,
  ) {
    return new DOMRect(0, 0, 100, seen ?? this.querySelectorAll("p").length * 20);
  });
  vi.spyOn(Element.prototype, "animate").mockImplementation(function animate(
    this: Element,
    frames,
    timing,
  ) {
    const cancel = vi.fn<() => void>(() => (seen = undefined));
    moves.push({
      target: this.id || this.className,
      frames: frames as Keyframe[],
      timing,
      cancel,
    });
    return { cancel } as unknown as Animation;
  });
});

afterEach(() => {
  vi.unstubAllGlobals();
  vi.restoreAllMocks();
});

const heights = () =>
  moves.filter((m) => m.target === "smooth").map((m) => m.frames.map((f) => f["height"]));
const faded = () => moves.filter((m) => m.target !== "smooth").map((m) => m.target);

describe("中身の増減", () => {
  it.each([
    { what: "増える", from: ["a"], to: ["a", "b"], height: [["20px", "40px"]], fades: ["b"] },
    { what: "減る", from: ["a", "b"], to: ["a"], height: [["40px", "20px"]], fades: [] },
    { what: "空になる", from: ["a"], to: [], height: [["20px", "0px"]], fades: [] },
    { what: "空から出る", from: [], to: ["a"], height: [["0px", "20px"]], fades: ["a"] },
    { what: "同じ高さで入れ替わる", from: ["a"], to: ["b"], height: [], fades: ["b"] },
    { what: "変わらない", from: ["a"], to: ["a"], height: [], fades: [] },
  ])("$what とき、高さは $height、薄く出すのは $fades", async ({ from, to, height, fades }) => {
    const wrapper = mount(Host, { props: { rows: from } });
    expect(moves).toStrictEqual([]);
    await wrapper.setProps({ rows: [...to] });
    expect(heights()).toStrictEqual(height);
    expect(faded()).toStrictEqual(fades);
  });

  it("高さも中身も、220 ms かけて、終わりをゆるやかに動かす", async () => {
    const wrapper = mount(Host, { props: { rows: ["a"] } });
    await wrapper.setProps({ rows: ["a", "b"] });
    const timing = { duration: 220, easing: "ease-out" };
    expect(moves.map((m) => [m.target, m.timing])).toStrictEqual([
      ["smooth", timing],
      ["b", timing],
    ]);
  });

  it("動いているあいだだけ、はみ出しを切る", async () => {
    const wrapper = mount(Host, { props: { rows: ["a"] } });
    await wrapper.setProps({ rows: ["a", "b"] });
    expect(moves[0]?.frames.map((f) => f["overflow"])).toStrictEqual(["clip", "clip"]);
    expect(moves[1]?.frames).toStrictEqual([{ opacity: 0 }, { opacity: 1 }]);
  });

  it("途中でまた変わったら、前の動きを止め、見えている高さから続ける", async () => {
    const wrapper = mount(Host, { props: { rows: ["a"] } });
    await wrapper.setProps({ rows: ["a", "b"] });
    const [first] = moves;
    seen = 33;
    await wrapper.setProps({ rows: ["a", "b", "c"] });
    expect(first?.cancel).toHaveBeenCalledTimes(1);
    expect(heights()).toStrictEqual([
      ["20px", "40px"],
      ["33px", "60px"],
    ]);
  });

  it("動きを減らす設定なら、動かさない", async () => {
    calm = true;
    const wrapper = mount(Host, { props: { rows: ["a"] } });
    await wrapper.setProps({ rows: ["b", "c"] });
    expect(moves).toStrictEqual([]);
  });
});
