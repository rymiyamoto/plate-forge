// @vitest-environment happy-dom
import { expect, it, vi } from "vitest";

vi.mock("../src/App.vue", async () => {
  const { defineComponent, h } = await import("vue");
  return { default: defineComponent(() => () => h("p", "app")) };
});

it("index.html の #app に App を載せる", async () => {
  document.body.innerHTML = '<div id="app"></div>';
  await import("../src/main");
  expect(document.getElementById("app")!.innerHTML).toBe("<p>app</p>");
});
