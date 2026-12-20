// @vitest-environment happy-dom
import { describe, expect, it, vi } from "vitest";

import type App from "../src/App.vue";

vi.mock(import("../src/App.vue"), async () => {
  const { defineComponent, h } = await import("vue");
  return { default: defineComponent(() => () => h("p", "app")) as unknown as typeof App };
});

describe("main", () => {
  it("#app の要素に App を載せる", async () => {
    document.body.innerHTML = '<div id="app"></div>';
    await import("../src/main");
    expect(document.querySelector("#app")?.innerHTML).toBe("<p>app</p>");
  });
});
