// @vitest-environment happy-dom

import { describe, expect, it } from "vitest";

import { pngSize } from "../src/composables/logoImage";
import { readRepoBytes, readRepoFile } from "./repo-root.ts";

const { head } = new DOMParser().parseFromString(readRepoFile("apps/web/index.html"), "text/html");

const attribute = (selector: string, name: string) =>
  head.querySelector(selector)?.getAttribute(name) ?? "";
const og = (name: string) => attribute(`meta[property="og:${name}"]`, "content");
const publicFile = (url: string) =>
  readRepoBytes(`apps/web/public${new URL(url, og("url")).pathname}`);

const linked = [...head.querySelectorAll("[href], [src]")].map(
  (e) => e.getAttribute("href") ?? e.getAttribute("src") ?? "",
);

describe("head が指すファイル", () => {
  it("アイコンを 3 つとも指す", () => {
    expect(linked).toStrictEqual([
      "/color-scheme.js",
      "/favicon.ico",
      "/favicon.png",
      "/apple-touch-icon.png",
    ]);
  });

  it.each(linked)("%s が public にある", (url) => {
    expect(publicFile(url).length).toBeGreaterThan(0);
  });

  it.each([
    {
      name: "og:image",
      url: og("image"),
      size: { width: Number(og("image:width")), height: Number(og("image:height")) },
    },
    {
      name: "favicon.png",
      url: attribute('link[rel="icon"][type="image/png"]', "href"),
      size: { width: 192, height: 192 },
    },
    {
      name: "apple-touch-icon",
      url: attribute('link[rel="apple-touch-icon"]', "href"),
      size: { width: 180, height: 180 },
    },
  ])("$name の実寸が合う", ({ url, size }) => {
    expect(pngSize(publicFile(url))).toStrictEqual(size);
  });
});

describe("共有したときの表示", () => {
  it.each(["image", "url"])("og:%s は https の絶対 URL", (name) => {
    expect(og(name)).toMatch(/^https:\/\/[^/]+\//u);
  });

  it("og:description は description と同じ文", () => {
    const description = attribute('meta[name="description"]', "content");
    expect(description).not.toBe("");
    expect(og("description")).toBe(description);
  });
});
