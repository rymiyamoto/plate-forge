import { describe, expect, it, test } from "vitest";

import { defaultFont, fonts } from "../../src/model/font";
import type { FontId } from "../../src/model/font";
import { findRepoFiles, readRepoBytes, readRepoFile } from "../support/repo-root.ts";

const publicPath = (url: string) => `apps/web/public${url}`;

// 名前にバージョンを入れて長くキャッシュさせるので、名前を変えずに中身が変わったら落とす
describe.each<{ id: FontId; label: string; sha256: string; copyright: string }>([
  {
    id: "mplusRounded1c",
    label: "M PLUS Rounded 1c",
    sha256: "c698330e24aadd0da80cab1f321eee9c052d41b66ef84e7e5379e81fb084a890",
    copyright: "Copyright 2016 The Rounded M+ Project Authors.",
  },
  {
    id: "zenMaruGothic",
    label: "Zen Maru Gothic",
    sha256: "fe24426b9c8b5523a0146a8235c8674eccf0493af354a53ec895c3596d9eb745",
    copyright: "Copyright 2021 The Zen Maru Gothic Project Authors",
  },
  {
    id: "notoSansJp",
    label: "Noto Sans JP",
    sha256: "1b0edfb500b73a4fa8a4fcaae1bbbd403994e08e73e3e0da37e70d3853f42c5f",
    copyright: "© 2014-2021 Adobe (http://www.adobe.com/).",
  },
])("$label", ({ id, label, sha256, copyright }) => {
  const font = fonts[id];

  it("配るファイルの大きさと中身が決めたもの", async () => {
    const bytes = readRepoBytes(publicPath(font.url));
    expect(font.label).toBe(label);
    expect(bytes).toHaveLength(font.size);
    const digest = await crypto.subtle.digest("SHA-256", bytes);
    expect(Buffer.from(digest).toString("hex")).toBe(sha256);
  });

  it("著作権と OFL の全文を並べて配る", () => {
    const text = readRepoFile(publicPath(font.url.replace(/\.\w+$/u, "-OFL.txt")));
    expect(text.startsWith(copyright)).toBe(true);
    for (const part of ["PREAMBLE", "PERMISSION & CONDITIONS", "TERMINATION", "DISCLAIMER"]) {
      expect(text).toContain(part);
    }
  });
});

test("置いてあるフォントは、選べるものだけ", () => {
  const files = findRepoFiles("apps/web/public/fonts/*.{ttf,otf}");
  expect(new Set(files)).toStrictEqual(
    new Set(Object.values(fonts).map(({ url }) => publicPath(url))),
  );
});

test("初めに選んであるのは M PLUS Rounded 1c", () => {
  expect(defaultFont).toBe("mplusRounded1c");
});

test("フォントだけを長くキャッシュさせる", () => {
  const rules = readRepoFile("apps/web/public/_headers").split(/^(?=\/)/mu);
  const cached = rules.filter((rule) => rule.includes("Cache-Control"));
  expect(cached).toStrictEqual([
    "/fonts/*\n  Cache-Control: public, max-age=31536000, immutable\n",
  ]);
});
