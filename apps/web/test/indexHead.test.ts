// @vitest-environment happy-dom

import { describe, expect, it } from "vitest";

import { pngSize } from "../src/files/logoImage";
import { readRepoBytes, readRepoFile } from "./support/repo-root.ts";

const { head } = new DOMParser().parseFromString(readRepoFile("apps/web/index.html"), "text/html");

const site = "https://plate-forge.pandam.dev/";

const attribute = (selector: string, name: string) =>
  head.querySelector(selector)?.getAttribute(name) ?? "";
const og = (name: string) => attribute(`meta[property="og:${name}"]`, "content");
const publicFile = (url: string) =>
  readRepoBytes(`apps/web/public${new URL(url, og("url")).pathname}`);

const linked = [...head.querySelectorAll("[href], [src]")].map(
  (e) => e.getAttribute("href") ?? e.getAttribute("src") ?? "",
);

const icons = [...head.querySelectorAll('link[rel*="icon"]')].map((e) => e.getAttribute("href"));
const typedLinks = [...head.querySelectorAll("link[type]")].map((e) => ({
  href: e.getAttribute("href") ?? "",
  type: e.getAttribute("type"),
}));

interface IcoImage {
  width: number;
  height: number;
  inFile: boolean;
}

// ICO でないか、画像の一覧の途中で切れていれば undefined
function icoImages(ico: Uint8Array<ArrayBuffer>): IcoImage[] | undefined {
  const [headerSize, entrySize] = [6, 16];
  const view = new DataView(ico.buffer, ico.byteOffset, ico.byteLength);
  if (view.byteLength < headerSize || view.getUint16(0) !== 0 || view.getUint16(2, true) !== 1) {
    return undefined;
  }
  const count = view.getUint16(4, true);
  if (view.byteLength < headerSize + count * entrySize) {
    return undefined;
  }
  return Array.from({ length: count }, (_, i) => {
    const at = headerSize + i * entrySize;
    const length = view.getUint32(at + 8, true);
    const offset = view.getUint32(at + 12, true);
    return {
      width: view.getUint8(at),
      height: view.getUint8(at + 1),
      inFile: length > 0 && offset + length <= view.byteLength,
    };
  });
}

const imageTypes = [
  { extension: ".png", type: "image/png", read: pngSize },
  { extension: ".ico", type: "image/x-icon", read: icoImages },
];
const imageType = (url: string) =>
  imageTypes.find(
    ({ extension, read }) => url.endsWith(extension) && read(publicFile(url)) !== undefined,
  )?.type;

describe("head が指すファイル", () => {
  it("アイコンを 3 つとも指す", () => {
    expect(icons).toStrictEqual(["/favicon.ico", "/favicon.png", "/apple-touch-icon.png"]);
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

  it("favicon.ico に 16 と 32 の画像が欠けずに入っている", () => {
    expect(icoImages(publicFile("/favicon.ico"))).toStrictEqual([
      { width: 16, height: 16, inFile: true },
      { width: 32, height: 32, inFile: true },
    ]);
  });

  it.each(typedLinks)("$href の type が拡張子・中身と合う", ({ href, type }) => {
    expect(type).toBe(imageType(href));
  });
});

describe("共有したときの表示", () => {
  it("og:url は公開先", () => {
    expect(og("url")).toBe(site);
  });

  it("og:image は公開先と同じ origin の絶対 URL", () => {
    expect(URL.parse(og("image"))?.origin).toBe(new URL(site).origin);
  });

  it("og:description は description と同じ文", () => {
    const description = attribute('meta[name="description"]', "content");
    expect(description).not.toBe("");
    expect(og("description")).toBe(description);
  });
});
